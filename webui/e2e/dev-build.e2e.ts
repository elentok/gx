import type { Locator, Page } from "@playwright/test"
import { readFile } from "node:fs/promises"
import { expect, nav, test, type Fixture } from "./fixture"
import { dialog, openDialog, passing, pidLine, restartButton } from "./restart-helpers"

const buildButton = (page: Page) => dialog(page).getByRole("button", { name: "Build", exact: true })
const title = (page: Page) => dialog(page).getByText("Dev build", { exact: true })

const buildState = async (fixture: Fixture) =>
  JSON.parse(await fixture.cli("server", "build", "status", "--json")).state

/** Clicks Build, waits until the server runs it, then lets the fake `make` succeed. */
async function runBuild(page: Page, fixture: Fixture) {
  await buildButton(page).click()
  await expect.poll(() => buildState(fixture)).toBe("running")
  await fixture.setBuildControl("make.exit", "0")
  await expect.poll(() => buildState(fixture)).toBe("done")
  // Absent again, so the next build holds and reads as running.
  await fixture.clearBuildControl("make.exit")
  await expect(buildButton(page)).toBeEnabled()
}

async function closeDialog(page: Page) {
  await page.keyboard.press("Escape")
  await expect(dialog(page)).toHaveCount(0)
}

const box = async (l: Locator) => (await l.boundingBox())!

const buildingLine = (page: Page) => dialog(page).getByText(/Building\.\.\. \d+:\d\d$/)

/** The seconds the running line shows. */
async function buildingSeconds(page: Page) {
  await expect(buildingLine(page)).toBeVisible()
  const [, m, s] = (await buildingLine(page).textContent())!.match(/(\d+):(\d\d)/)!
  return Number(m) * 60 + Number(s)
}

async function expectRunning(page: Page) {
  await expect(buildingLine(page)).toBeVisible()
  await expect(restartButton(page)).toBeDisabled()
  await expect(dialog(page).getByRole("button", nav("Close"))).toBeVisible()
}

async function expectEnded(page: Page) {
  await expect(buildingLine(page)).toHaveCount(0)
  await expect(dialog(page).getByRole("button", nav("Cancel"))).toBeVisible()
  await expect(restartButton(page)).toBeEnabled()
}

// Needs the real routes, events and fake `make` behind the dialog and a browser's layout at phone width;
// RestartDialog.test.tsx covers each card rule alone.
test("223. Dev build card", async ({ page, start }) => {
  const fixture = await start("dev-build")

  await test.step("the card sits under the check text and above the buttons", async () => {
    await openDialog(page)
    await expect(title(page)).toBeVisible()
    await expect(
      dialog(page).getByText(`${fixture.devBuildDir}/checkout`, { exact: true }),
    ).toBeVisible()
    await expect(buildButton(page)).toBeEnabled()
    const next = dialog(page).getByText(/^Next version:/)
    await expect(next).toBeVisible()
    await expect
      .poll(async () => {
        const [above, heading, build, below] = await Promise.all(
          [next, title(page), buildButton(page), restartButton(page)].map(box),
        )
        return above!.y + above!.height <= heading!.y && build!.y + build!.height <= below!.y
      })
      .toBe(true)
  })

  await test.step("on a phone nothing scrolls sideways", async () => {
    const desktop = page.viewportSize()!
    await page.setViewportSize({ width: 390, height: 844 })
    const noSideScroll = (el: Element) => el.scrollWidth <= el.clientWidth
    await expect.poll(() => dialog(page).evaluate(noSideScroll)).toBe(true)
    await expect.poll(() => page.locator("html").evaluate(noSideScroll)).toBe(true)
    const card = dialog(page).locator('[data-mock-part="build-card"]')
    await expect(card).toBeInViewport({ ratio: 1 })
    await expect(buildButton(page)).toBeInViewport({ ratio: 1 })
    await page.setViewportSize(desktop)
    await closeDialog(page)
  })

  await test.step("Build works while the first check is slow", async () => {
    await fixture.setRestartControl("hold", "")
    await openDialog(page)
    await expect(dialog(page).getByText("Checking...")).toBeVisible()
    await expect(title(page)).toBeVisible()
    await buildButton(page).click()
    await expect.poll(() => buildState(fixture)).toBe("running")
    await fixture.setBuildControl("make.exit", "0")
    const checking = dialog(page).getByText("Checking the new version...")
    await expect(checking).toBeVisible()
    await fixture.clearBuildControl("make.exit")
    await expect.poll(() => fixture.heldChecks()).toHaveLength(2)
    await fixture.clearRestartControl("hold")
    for (const n of await fixture.heldChecks()) await fixture.clearRestartControl(`held/${n}`)
    await expect(checking).toHaveCount(0)
    await closeDialog(page)
  })

  await test.step("Build works after a failed check, and shows with a bad config", async () => {
    await fixture.clearRestartControl("check.json")
    await openDialog(page)
    await expect(dialog(page).getByRole("alert")).toContainText(/check\.json/)
    await expect(title(page)).toBeVisible()
    await runBuild(page, fixture)
    await closeDialog(page)

    await fixture.setRestartControl(
      "check.json",
      passing("fixture-next", { ok: false, error: "bad toml in config" }),
    )
    await openDialog(page)
    await expect(dialog(page).getByRole("alert")).toContainText("bad toml in config")
    await expect(title(page)).toBeVisible()
    await expect(buildButton(page)).toBeEnabled()
    await closeDialog(page)
  })

  await test.step("Dev mode on changes nothing", async () => {
    await fixture.setRestartControl("check.json", passing("fixture-next"))
    await fixture.cli("server", "settings-set", "--set", "server.web.dev-frontend=true")
    await openDialog(page)
    await expect(title(page)).toBeVisible()
    await runBuild(page, fixture)
  })

  await test.step("no card without a Dev checkout", async () => {
    const bare = await start("dev-build", { shape: "no-checkout" })
    await openDialog(page)
    await expect(restartButton(page)).toBeEnabled()
    await expect(title(page)).toHaveCount(0)
    const run = await bare.cliStart("server", "build", "--json").done
    expect(run.code).not.toBe(0)
    expect(JSON.parse(run.stdout)).toMatchObject({ refused: true, reason: "no-checkout" })
  })
})

/** The pids the fake `make` wrote for itself and its child that still run. */
async function liveBuildPids(dir: string) {
  const calls = (await readFile(`${dir}/make.calls`, "utf8")).trim().split("\n")
  const child = await readFile(`${dir}/make.child`, "utf8")
  return [...calls, child].map((line) => parseInt(line, 10)).filter(isAlive)
}

function isAlive(pid: number) {
  try {
    process.kill(pid, 0)
    return true
  } catch {
    return false
  }
}

// A real server stops a real process group and its event moves the open dialog; RestartDialog.test.tsx
// covers each status line alone.
test("227. Dev build cancel", async ({ page, start }) => {
  const fixture = await start("dev-build")
  // A child that ignores SIGTERM, so the stop takes until SIGKILL.
  await fixture.setBuildControl("make.stubborn", "")
  const button = (name: string) => dialog(page).getByRole("button", { name, exact: true })
  const cancelledLine = dialog(page).getByText(/^Build cancelled after \d+:\d\d\.$/)
  let line = ""

  await test.step("cancel stops the build and its processes", async () => {
    await openDialog(page)
    await button("Build").click()
    await expect(buildingLine(page)).toBeVisible()
    // `make` records its call after it has started the child.
    await expect.poll(() => liveBuildPids(fixture.devBuildDir).catch(() => [])).toHaveLength(2)
    await button("Cancel build").click()
    await expect(cancelledLine).toBeVisible()
    line = (await cancelledLine.textContent())!
    await expect(button("Build again")).toBeEnabled()
    await expectEnded(page)
    await expect.poll(() => buildState(fixture)).toBe("cancelled")
    await expect.poll(() => liveBuildPids(fixture.devBuildDir)).toEqual([])
  })

  await test.step("a reopened dialog shows the same result", async () => {
    await closeDialog(page)
    await openDialog(page)
    await expect(cancelledLine).toHaveText(line)
  })

  await test.step("Build again starts a new build", async () => {
    await fixture.clearBuildControl("make.stubborn")
    await button("Build again").click()
    await expectRunning(page)
    await expect(cancelledLine).toHaveCount(0)
    await button("Cancel build").click()
    await expect(cancelledLine).toBeVisible()
  })
})

// A real failed process, the log file path the CLI reports and a phone's layout need a real server and
// browser; RestartDialog.test.tsx covers each auto-open rule alone.
test("226. Dev build fails", async ({ page, start }) => {
  const fixture = await start("dev-build")
  const button = (name: string) => dialog(page).getByRole("button", { name, exact: true })
  const output = dialog(page).getByRole("region", { name: "Build output" })
  const failedLine = dialog(page).getByText(/^Build failed after \d+:\d\d \(exit code 2\)\.$/)
  let line = ""

  await test.step("a failed build opens its output", async () => {
    await fixture.setBuildControl("make.out", "compiling the web UI\nerror: no such target\n")
    await openDialog(page)
    await button("Build").click()
    await expect(buildingLine(page)).toBeVisible()
    await expect(button("▸ Show output")).toBeVisible()
    await expect(output).toHaveCount(0)
    await fixture.setBuildControl("make.exit", "2")
    await expect(failedLine).toBeVisible()
    line = (await failedLine.textContent())!
    await expect(output).toContainText("error: no such target")
    await expect(button("Build again")).toBeEnabled()
    await expectEnded(page)
    const { log_path } = JSON.parse(await fixture.cli("server", "build", "status", "--json"))
    await expect(dialog(page).getByText(`Full log: ${log_path}`, { exact: true })).toBeVisible()
  })

  await test.step("a reopened dialog shows the same result with its output", async () => {
    await closeDialog(page)
    await openDialog(page)
    await expect(failedLine).toHaveText(line)
    await expect(output).toContainText("error: no such target")
  })

  await test.step("it fits a phone", async () => {
    await page.setViewportSize({ width: 390, height: 844 })
    const noSideScroll = (el: Element) => el.scrollWidth <= el.clientWidth
    await expect.poll(() => dialog(page).evaluate(noSideScroll)).toBe(true)
    await expect.poll(() => page.locator("html").evaluate(noSideScroll)).toBe(true)
    await expect(dialog(page).locator('[data-mock-part="build-card"]')).toBeInViewport({ ratio: 1 })
    await expect(restartButton(page)).toBeInViewport({ ratio: 1 })
    await expect(button("Cancel")).toBeInViewport({ ratio: 1 })
  })

  await test.step("a missing make is named in the failed line", async () => {
    await fixture.setMakeMissing(true)
    await button("Build again").click()
    await expect(
      dialog(page).getByText(/^Build failed after \d+:\d\d \(make not found\)\.$/),
    ).toBeVisible()
  })
})

// The real check route runs the binary again after a real build, and the real server stays up until
// the click; RestartDialog.test.tsx covers the ordering rules alone.
test("225. Dev build succeeds", async ({ page, start }) => {
  const fixture = await start("dev-build")
  // The click at the end then leaves the server down, so "Restarting..." stays on screen.
  await fixture.clearRestartControl("start")
  const nextVersion = (v: string) => dialog(page).getByText(`Next version: ${v}`, { exact: true })
  const checking = dialog(page).getByText("Checking the new version...")
  const doneLine = dialog(page).getByText(/^Build done in \d+:\d\d\.$/)
  const answers = (version: string) => fixture.setRestartControl("check.json", passing(version))
  const release = (n: number) => fixture.clearRestartControl(`held/${n}`)
  /** Waits until `count` checks are held and returns them, the oldest first. */
  const held = async (count: number) => {
    await expect.poll(() => fixture.heldChecks()).toHaveLength(count)
    return fixture.heldChecks()
  }
  /** Clicks Build, then lets the held `make` succeed once `meanwhile` has run. */
  const build = async (meanwhile: () => Promise<void>) => {
    await buildButton(page).click()
    await expect(buildingLine(page)).toBeVisible()
    await meanwhile()
    await fixture.setBuildControl("make.exit", "0")
  }
  let pid = ""

  await test.step("a good build runs the check again", async () => {
    await answers("v-first")
    pid = await pidLine(fixture)
    await openDialog(page)
    await expect(nextVersion("v-first")).toBeVisible()
    await build(async () => {
      await answers("v-built")
      await fixture.setRestartControl("hold", "")
    })
    await expect(checking).toBeVisible()
    await expect(doneLine).toBeVisible()
    await expect(nextVersion("...")).toBeVisible()
    await expect(restartButton(page)).toBeDisabled()
    await expect(buildButton(page)).toBeDisabled()
  })

  await test.step("the new version waits for the click", async () => {
    const [second] = await held(1)
    await fixture.clearRestartControl("hold")
    await release(second!)
    await expect(nextVersion("v-built")).toBeVisible()
    await expect(checking).toHaveCount(0)
    await expect(restartButton(page)).toBeEnabled()
    await expect(buildButton(page)).toBeEnabled()
    expect(await pidLine(fixture)).toBe(pid)
  })

  await test.step("a reopened dialog does not check twice", async () => {
    await closeDialog(page)
    await openDialog(page)
    await expect(doneLine).toBeVisible()
    await expect(nextVersion("v-built")).toBeVisible()
    await expect(checking).toHaveCount(0)
    await closeDialog(page)
  })

  await test.step("an older answer that arrives last is dropped", async () => {
    await fixture.clearBuildControl("make.exit")
    await answers("v-old")
    await fixture.setRestartControl("hold", "")
    await openDialog(page)
    const [first] = await held(1)
    await build(() => answers("v-new"))
    const [, second] = await held(2)
    await fixture.clearRestartControl("hold")
    await release(second!)
    await expect(nextVersion("v-new")).toBeVisible()
    const older = page.waitForResponse((r) => r.url().endsWith("/v1/restart/check"))
    await release(first!)
    const response = await older
    expect(await response.text()).toContain("v-old")
    await expect(nextVersion("v-new")).toBeVisible()
    await expect(restartButton(page)).toBeEnabled()
  })

  await test.step("the click restarts, and the card is gone", async () => {
    expect(await pidLine(fixture)).toBe(pid)
    await restartButton(page).click()
    await expect(dialog(page).getByText("Restarting...")).toBeVisible()
    await expect(title(page)).toHaveCount(0)
  })
})

// The server runs a real `go list` call (the fixture's fake `go`) for the target check;
// DevBuildOff.test.tsx covers the texts alone.
test("228. Dev build off", async ({ page, start }) => {
  const offLine = () => dialog(page).getByRole("alert").filter({ hasText: "Build is off." })

  await test.step("a differing target names both paths and keeps Build off", async () => {
    const fixture = await start("dev-build", { shape: "mismatch" })
    await openDialog(page)
    const status = JSON.parse(await fixture.cli("server", "build", "status", "--json"))
    expect(status.install_target).not.toBe(status.restart_binary)
    await expect(offLine()).toHaveText(
      `Build is off. make install writes to ${status.install_target}, but a restart starts ${status.restart_binary}.`,
    )
    await expect(buildButton(page)).toBeDisabled()
    await expect(restartButton(page)).toBeEnabled()
    const run = await fixture.cliStart("server", "build", "--json").done
    expect(JSON.parse(run.stdout)).toMatchObject({ refused: true, reason: "target-mismatch" })
  })

  await test.step("an unknown target keeps the failed build readable below the reason", async () => {
    const fixture = await start("dev-build")
    await fixture.setBuildControl("make.out", "compile boom")
    await openDialog(page)
    await buildButton(page).click()
    await expect.poll(() => buildState(fixture)).toBe("running")
    await fixture.setBuildControl("make.exit", "2")
    const failed = dialog(page).getByText(/^Build failed after .*\(exit code 2\)\.$/)
    await expect(failed).toBeVisible()
    await closeDialog(page)

    // The break sends no event, so the dialog learns it when it reads on open.
    await fixture.setBuildControl("go.fail", "go: broken go.mod")
    await openDialog(page)
    await expect(offLine()).toContainText("gx cannot find where make install writes")
    await expect(offLine()).toContainText("go: broken go.mod")
    await expect(dialog(page).getByRole("button", nav("Build again"))).toBeDisabled()
    await expect(failed).toBeVisible()
    await expect(dialog(page).getByRole("region", { name: "Build output" })).toContainText(
      "compile boom",
    )
  })
})

// A real settings reload and its events move an open dialog during a real build; the vitest tests
// cover each read alone.
test("229. Dev build changed checkout", async ({ page, start }) => {
  const fixture = await start("dev-build")
  await fixture.setBuildControl("make.out", "compiling the web UI\n")
  const first = `${fixture.devBuildDir}/checkout`
  const second = `${fixture.devBuildDir}/checkout-2`
  const path = (dir: string) => dialog(page).getByText(dir, { exact: true })
  const button = (name: string) => dialog(page).getByRole("button", { name, exact: true })
  const cancelledLine = dialog(page).getByText(/^Build cancelled after \d+:\d\d\.$/)
  const showOutput = button("▸ Show output")
  /** Sets or removes the Dev checkout and returns once the dialog has read the build again. */
  const setCheckout = async (dir?: string) => {
    const reread = page.waitForResponse((r) => r.url().endsWith("/v1/dev-build"))
    const change = dir ? ["--set", `server.web.dev-dir=${dir}`] : ["--remove", "server.web.dev-dir"]
    await fixture.cli("server", "settings-set", ...change)
    await (await reread).finished()
  }
  const expectBuilding = async () => {
    await expect(buildingLine(page)).toBeVisible()
    await expect(path(first)).toBeVisible()
    await expect(button("Cancel build")).toBeEnabled()
  }

  await test.step("a running build keeps its card and path", async () => {
    await openDialog(page)
    await buildButton(page).click()
    await expect(showOutput).toBeVisible()
    await setCheckout()
    await expectBuilding()
    await setCheckout(second)
    await expectBuilding()
  })

  await test.step("cancel shows the new checkout with nothing of the old build", async () => {
    await button("Cancel build").click()
    await expect(path(second)).toBeVisible()
    await expect(buildButton(page)).toBeEnabled()
    await expect(buildingLine(page)).toHaveCount(0)
    await expect(path(first)).toHaveCount(0)
    await expect(cancelledLine).toHaveCount(0)
    await expect(showOutput).toHaveCount(0)
    await expect.poll(() => buildState(fixture)).not.toBe("running")
  })

  await test.step("the result returns with its checkout", async () => {
    await setCheckout(first)
    await expect(path(first)).toBeVisible()
    await expect(cancelledLine).toBeVisible()
    await expect(showOutput).toBeVisible()
  })

  await test.step("with no checkout the card goes away with the build", async () => {
    await button("Build again").click()
    await expectBuilding()
    await setCheckout()
    await expectBuilding()
    await button("Cancel build").click()
    await expect(title(page)).toHaveCount(0)
    await expect(cancelledLine).toHaveCount(0)
    await expect(restartButton(page)).toBeEnabled()

    await setCheckout(first)
    await expect(title(page)).toBeVisible()
    await expect(path(first)).toBeVisible()
    await expect(cancelledLine).toBeVisible()
  })
})

// The server owns the build across a closed dialog, a reload and a second page that follows it over
// SSE; RestartDialog.test.tsx covers each label alone.
test("224. Dev build runs", async ({ page, context, start }) => {
  const fixture = await start("dev-build", { reloads: 1 })
  const second = await context.newPage()
  await second.goto(new URL(page.url()).origin)
  let seen = 0

  await test.step("both pages follow a build started on one", async () => {
    await openDialog(page)
    await openDialog(second)
    await expect(buildButton(second)).toBeEnabled()
    await buildButton(page).click()
    await expectRunning(page)
    await expectRunning(second)
    const first = await buildingSeconds(page)
    await expect.poll(() => buildingSeconds(page)).toBeGreaterThan(first)
    seen = await buildingSeconds(page)
  })

  await test.step("the build survives a closed dialog and a reload", async () => {
    await dialog(page).getByRole("button", nav("Close")).click()
    await expect(dialog(page)).toHaveCount(0)
    await openDialog(page)
    await expectRunning(page)
    expect(await buildingSeconds(page)).toBeGreaterThanOrEqual(seen)
    seen = await buildingSeconds(page)

    await page.reload()
    await openDialog(page)
    await expectRunning(page)
    expect(await buildingSeconds(page)).toBeGreaterThanOrEqual(seen)
    expect(await buildState(fixture)).toBe("running")
    const run = await fixture.cliStart("server", "build", "--json").done
    expect(JSON.parse(run.stdout)).toMatchObject({ refused: true, reason: "build-running" })
  })

  await test.step("Restart anyway stays off too", async () => {
    const check = JSON.parse(passing("fixture-next"))
    Object.assign(check.projects[0], { ok: false, error: "boom" })
    await closeDialog(page)
    await fixture.setRestartControl("check.json", JSON.stringify(check))
    await openDialog(page)
    await expect(dialog(page).getByRole("button", nav("Restart anyway"))).toBeDisabled()
    await expectRunning(page)
  })

  const output = dialog(page).getByRole("region", { name: "Build output" })
  let printed = 0
  /** Lets the held `make` print `n` more lines and returns the last one. */
  const print = async (n: number) => {
    printed += n
    const lines = Array.from({ length: printed }, (_, i) => `output line ${i + 1}.`)
    await fixture.setBuildControl("make.out", lines.join("\n"))
    return lines.at(-1)!
  }
  const atBottom = async () => {
    await expect(output).toBeVisible()
    return output.evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight <= 1)
  }
  /** A real wheel over the box. Returns once the box is there and the page has handled the scroll. */
  const scrollOutput = async (to: "top" | "bottom") => {
    await output.hover()
    await page.mouse.wheel(0, to === "top" ? -100_000 : 100_000)
    if (to === "bottom") await expect.poll(atBottom).toBe(true)
    else await expect.poll(() => output.evaluate((el) => el.scrollTop)).toBe(0)
    await output.evaluate(
      () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))),
    )
  }

  await test.step("the output opens at the newest line and follows it", async () => {
    const first = await print(40)
    await dialog(page)
      .getByRole("button", { name: /Show output/ })
      .click()
    await expect(output).toContainText(first)
    await expect.poll(atBottom).toBe(true)
    expect((await box(output)).height).toBe(180)
    await expect(output).toContainText(await print(20))
    await expect.poll(atBottom).toBe(true)
  })

  await test.step("a scrolled-up reader keeps the place, until back at the bottom", async () => {
    await scrollOutput("top")
    await expect(output).toContainText(await print(20))
    await expect.poll(() => output.evaluate((el) => el.scrollTop)).toBe(0)
    await scrollOutput("bottom")
    await expect(output).toContainText(await print(20))
    await expect.poll(atBottom).toBe(true)
  })

  await test.step("both pages change when the build ends", async () => {
    await fixture.setBuildControl("make.exit", "0")
    await expectEnded(page)
    await expectEnded(second)
  })

  await test.step("a new build shows on the other page", async () => {
    await fixture.clearBuildControl("make.exit")
    await buildButton(second).click()
    await expectRunning(page)
    await expectRunning(second)
    await fixture.setBuildControl("make.exit", "0")
    await expectEnded(page)
  })
})
