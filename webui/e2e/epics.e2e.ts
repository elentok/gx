import { createECDH, randomBytes } from "node:crypto"
import { readFile } from "node:fs/promises"
import type { Locator, Page } from "@playwright/test"
import {
  blockEvents,
  card,
  clickPastToasts,
  expect,
  holdRoute,
  nav,
  openEpics,
  section,
  test,
  toasts,
} from "./fixture"
import { expectOption } from "./question"
import { CACHE_PREFIX } from "../src/pwa/workerCore"

// The PWA steps of flow 283 need a registered worker, which only registers with the fixture's untrusted root ignored.
test.use({ serviceWorkers: "allow", launchOptions: { args: ["--ignore-certificate-errors"] } })

// The step of flow 284 that needs feature branches.
async function rebaseOnMainMenus(page: Page) {
  const menu = page.getByRole("menu", nav("More actions"))
  const open = async (address: string) => {
    await page.evaluate((hash) => (location.hash = hash), `#/e/${address}`)
    await expect(page.locator("[data-main-heading]")).toHaveText(new RegExp(address.split(":")[1]))
    await page.getByTestId("page-header-actions").getByRole("button", nav("More actions")).click()
    await expect(menu.getByRole("menuitem", nav("Copy ID"))).toBeVisible()
  }
  const close = async () => {
    // Escape pressed before the menu takes focus is lost.
    await expect(menu).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(menu).toHaveCount(0)
  }
  const rebase = menu.getByRole("menuitem", { name: /^Rebase on main/ })

  await open("gx:slow-tests")
  // The epic is queued and has an open PR, so Hold is greyed and the PR items show.
  await expect(menu.getByRole("menuitem")).toHaveText([
    "Open PR",
    /^Move to workspace/,
    "Star",
    /^Hold/,
    "Rebase on main",
    "Mark as merged",
    "Archive",
    "Copy ID",
  ])
  await expect(rebase).toBeEnabled()
  await close()
  for (const address of ["demo:merging", "demo:stacked"]) {
    await open(address)
    await expect(rebase).toBeDisabled()
    // The reason line follows the label.
    await expect(rebase).toHaveText(/^Rebase on main.+/)
    await close()
  }
  await open("demo:no-branch")
  await expect(rebase).toHaveCount(0)
  await close()

  const dialog = page.getByRole("alertdialog")
  const confirms = async (address: string, text: string | RegExp, forcePushes: boolean) => {
    await open(address)
    await rebase.click()
    await expect(dialog).toContainText(text)
    await expect(dialog.getByText(/force-pushes origin\//)).toHaveCount(forcePushes ? 1 : 0)
    await page.keyboard.press("n")
    await expect(dialog).toHaveCount(0)
  }
  await confirms(
    "demo:running",
    /stops 2 agents.*3 ticket branches.*01.*\(running\).*02.*\(running\).*03/s,
    false,
  )
  await confirms("demo:pr", "stops 2 agents", true)
  await confirms("demo:pushed-no-pr", "No agents are running.", true)
  await confirms("demo:idle", "No agents are running.", false)
  // The two screens of the stored mock: agents and a PR, then one idle ticket branch.
  await confirms("gx:slow-tests", /stops 2 agents.*3 ticket branches.*which updates the PR/s, true)
  await confirms("gx-idle:slow-tests", "1 ticket branch on main", false)
}

async function startRebase(page: Page, address: string) {
  await page.evaluate((hash) => (location.hash = hash), `#/e/${address}`)
  await expect(page.locator("[data-main-heading]")).toHaveText(new RegExp(address.split(":")[1]))
  await page.getByTestId("page-header-actions").getByRole("button", nav("More actions")).click()
  await page.getByRole("menuitem", { name: /^Rebase on main/ }).click()
  // A click waits out the preview: the `y` key is ignored while the confirm is still preparing.
  await page
    .getByRole("alertdialog")
    .getByRole("button", { name: /^Rebase on main/ })
    .click()
}

// The fixture holds the conflict agent of both epics, so each rebase stays at its step.
async function rebaseOnMainRuns(page: Page) {
  const status = page.locator('[data-mock-part="status"]')
  const panel = page.locator('[data-mock-part="panel"]')
  const start = async (address: string, step: number) => {
    await startRebase(page, address)
    await expect(status).toHaveText(`Rebasing on main · step ${step} of 4`)
  }

  await start("demo:running", 3)
  await expect(panel.getByRole("listitem")).toHaveText([
    /✓.*Stopped 2 agents, saved their edits/,
    /✓.*Rebased running on main/,
    /●.*Rebasing ticket branches · 1 of 3.*A conflict agent is fixing a conflict/,
    /○.*Resume agents/,
  ])
  await start("demo:conflict-feature", 2)
  await expect(panel.getByRole("listitem")).toHaveText([
    /✓.*Stopped .*saved (its|their) edits/,
    /●.*Rebasing conflict-feature on main.*A conflict agent is fixing a conflict/,
    /○.*Rebase ticket branches/,
    /○.*Resume agents/,
  ])
}

// The stored mock's screens: a running card, a failed card and a finished page
// with one ticket left on the old base.
async function rebaseOnMainOutcomes(page: Page) {
  const epicCard = (project: string) =>
    page.locator(`[data-kind][data-page-item="${project}:slow-tests"]`)
  const onEpics = () => page.evaluate(() => (location.hash = "#/epics"))

  await startRebase(page, "gx-rebasing:slow-tests")
  await onEpics()
  const running = epicCard("gx-rebasing")
  await expect(running.getByTestId("status")).toHaveText("Rebasing on main · step 3 of 4")
  await expect(running.getByTestId("footer")).toHaveCount(0)

  await startRebase(page, "gx-failed:slow-tests")
  await onEpics()
  const failed = epicCard("gx-failed")
  await expect(failed.getByTestId("status")).toHaveText("Rebase on main failed")
  await expect(failed.getByTestId("footer").getByRole("button")).toHaveText([
    "Try again",
    "Resume without rebasing",
  ])

  const panel = page.locator('[data-mock-part="panel"]')
  await page.evaluate(() => (location.hash = "#/e/gx-failed:slow-tests"))
  await expect(page.locator('[data-mock-part="status"]')).toHaveText("Rebase on main failed")
  await expect(panel).toContainText("Restored every branch")
  await panel.getByRole("button", { name: "Resume without rebasing" }).click()
  await page
    .getByRole("alertdialog")
    .getByRole("button", { name: "Resume without rebasing" })
    .click()
  await expect(panel).toContainText("Last rebase on main")
  await expect(panel).toContainText("Not rebased: the epic kept the old code")
  await expect(panel.getByRole("button")).toHaveCount(0)

  await startRebase(page, "gx-old-base:slow-tests")
  // Both pages have a panel titled "Last rebase on main", so wait for the new page first.
  await expect(panel).toContainText("Rebased ticket branches · 2 of 3")
  await expect(panel).toContainText("Last rebase on main")
  await expect(panel).toContainText("Rebased ticket branches · 2 of 3")
  await expect(panel).toContainText("06 Add soak run is still on the old base")
  await expect(page.getByText("running · old base")).toBeVisible()
}

test("2. Epic looks right", async ({ page, start, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"])
  // Several fixtures and real merges, each waiting out the server's finish debounce.
  test.setTimeout(240_000)
  // Recovery would fork an investigation off the failed ticket and turn it into a waiting parent.
  await start("mixed", { config: { "recovery.enabled": "false" } })
  const mixed = card(page, "mixed-epic")
  await expect(mixed.getByText("2/7")).toBeVisible()
  await expect(mixed.getByText("demo", { exact: true })).toBeVisible()
  await mixed.getByRole("link", { name: "mixed-epic" }).click()

  await expect(page.getByText("2/7")).toBeVisible()
  await expect(page.getByRole("img", { name: "Implementation" })).toBeVisible()
  await expect(page.getByTestId("page-header-actions").getByTestId("comet")).toHaveCount(0)
  await expect(page.getByTestId("stats-line")).toHaveText("Not queued · $0.00 · 0s agent time")
  // mixed-epic has no summary, so the header draws no description line.
  await expect(page.getByTestId("page-header-line")).toHaveCount(0)
  // The ⋯ menu holds Move to workspace, Star, Hold, Archive and Copy ID, and the copy is <project>:<name>.
  await page.getByTestId("page-header-actions").getByRole("button", nav("More actions")).click()
  const menu = page.getByRole("menu", nav("More actions"))
  await expect(menu.getByRole("menuitem")).toHaveText([
    /^Move to workspace/,
    "Star",
    "Hold",
    "Archive",
    "Copy ID",
  ])
  // Hold and Archive are neutral: they share Copy ID's color, so nothing here is danger-colored.
  const colorOf = (name: string) =>
    menu.getByRole("menuitem", nav(name)).evaluate((el) => getComputedStyle(el).color)
  const neutral = await colorOf("Copy ID")
  expect(await colorOf("Hold")).toBe(neutral)
  expect(await colorOf("Archive")).toBe(neutral)
  await menu.getByRole("menuitem", nav("Copy ID")).click()
  await expect(menu).toHaveCount(0)
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("demo:mixed-epic")
  // One list: the done and cancelled tickets show in place, with no done divider or reveal button.
  for (const id of ["01", "05"]) {
    await expect(page.locator(`a[href$="/t/demo:mixed-epic/${id}"]`)).toBeVisible()
  }
  await expect(page.getByText(/\d+ done/)).toHaveCount(0)
  await expect(page.getByRole("button", { name: /^Show \d+ more/ })).toHaveCount(0)
  // A ticket card's ⋯ holds Copy ID only, and copies the ticket address.
  const ticket02 = page
    .locator("[data-indent]")
    .filter({ has: page.locator('a[href$="/t/demo:mixed-epic/02"]') })
  await ticket02.getByRole("button", nav("More actions")).click()
  const ticketMenu = page.getByRole("menu", nav("More actions"))
  await expect(ticketMenu.getByRole("menuitem")).toHaveText(["Copy ID"])
  await ticketMenu.getByRole("menuitem", nav("Copy ID")).click()
  await expect(ticketMenu).toHaveCount(0)
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("demo:mixed-epic/02")
  await expect(page.getByRole("link", { name: "02 open ready" })).toBeVisible()
  await expect(page.getByRole("link", { name: "03 blocked after 02" })).toBeVisible()
  await expect(page.getByRole("link", { name: "04 drafted draft" })).toBeVisible()
  await expect(page.getByRole("link", { name: "06 asks ready" })).toBeVisible()
  await expect(page.getByRole("link", { name: "07 fails ready" })).toBeVisible()
  await expect(page.getByRole("link", { name: "05 dropped cancelled" })).toBeVisible()
  // The Not started line sits under the started tickets and above the first open one.
  const line = page.locator('[data-mock-part="not-started-line"]')
  await expect(line).toHaveText("Not started")
  const boxOf = async (locator: Locator) => (await locator.boundingBox())!
  const ticketLink = (id: string) => page.locator(`a[href$="/t/demo:mixed-epic/${id}"]`)
  await expect
    .poll(async () => {
      const [own, done, dropped, open] = await Promise.all(
        [line, ticketLink("01"), ticketLink("05"), ticketLink("02")].map(boxOf),
      )
      return [done, dropped].every((b) => b.y + b.height <= own.y) && own.y + own.height <= open.y
    })
    .toBe(true)
  // The epic has no stats until work merges, so there is no More stats card yet.
  await expect(page.getByRole("button", { name: /^More stats/ })).toHaveCount(0)

  // The worker settles with 02 and 03 merged, 06 asking and 07 failing.
  await page.getByRole("button", nav("Queue")).click()
  await expect(page.getByText("2/7")).toBeVisible()
  await expect(page.getByTestId("stats-line")).toHaveText(/^Running · /, { timeout: 30_000 })
  await expect(page.getByTestId("page-header-actions").getByTestId("comet")).toBeVisible()
  // A running card's chip reads the model, tier and effort, with the harness dot.
  const chip = page.locator("[data-chips]").first()
  await expect(chip).toHaveText("Claude Sonnet · Worker · medium", { timeout: 45_000 })
  await expect(chip.locator("i")).toHaveCount(1)
  // 02 then 03 merge one after the other, and every merge waits out the server's 3s finish debounce.
  await expect(page.getByText("4/7")).toBeVisible({ timeout: 120_000 })
  // The innermost block holding both the 06 link and the Answer button is its card.
  const asking = page
    .locator("div")
    .filter({ has: page.locator('a[href$="/t/demo:mixed-epic/06"]') })
    .filter({ has: page.getByRole("button", nav("Answer")) })
    .last()
  await expect(asking.getByText("needs answer")).toBeVisible({ timeout: 45_000 })
  await expect(asking.getByText("Which option should the fake worker take?")).toBeVisible()
  const answer = asking.getByRole("button", nav("Answer"))
  await expect(answer).toBeVisible()
  const title = (await asking.locator('a[href$="/t/demo:mixed-epic/06"]').boundingBox())!
  const answerBox = (await answer.boundingBox())!
  expect(answerBox.x).toBeGreaterThanOrEqual(title.x + title.width)
  const failed = page
    .locator('[data-tone="deadlocked"]')
    .filter({ has: page.getByRole("link", { name: "fails" }) })
  await expect(failed.getByText("needs-repair · Run failed")).toBeVisible({ timeout: 45_000 })

  // 50, 51, 52: the ticket page's question lists each option with letter, id and consequence, and offers Huh? and a Note.
  await test.step("agent question: options, Huh? and Note at both widths", async () => {
    await page.evaluate((hash) => (location.hash = hash), "#/answer/demo:mixed-epic/06")
    const form = page.getByRole("form", { name: "Answer" })
    const send = form.getByRole("button", { name: "Send answer" })
    for (const width of [1440, 375]) {
      await page.setViewportSize({ width, height: 900 })
      await expectOption(form, {
        letter: "A",
        label: "Keep the cache",
        id: "a",
        consequence: "Reuses the warm cache and finishes sooner.",
      })
      await expectOption(form, {
        letter: "B",
        label: "Rebuild it",
        id: "b",
        consequence: "Starts clean and takes longer.",
      })
      await expect(form.getByRole("button", { name: "Huh?" })).toBeVisible()
      await expect(form.getByRole("button", { name: /^Note on question/ })).toBeVisible()
      await expect(send).toBeDisabled()
    }

    await page.setViewportSize({ width: 1440, height: 900 })
  })

  await openEpics(page)
  await expect(mixed.getByText("4/7")).toBeVisible()
  await expect(mixed.getByTestId("pill")).toBeVisible()
  await expect(mixed.getByTestId("reason")).toBeVisible()

  // 55, 56: a note alone answers a choice question and the history reads "no option picked". The fake agent
  // asks once per ticket, so this answers 06 after the Epics-page checks above, which count it as asking.
  await test.step("agent question: note-only answer", async () => {
    await page.evaluate((hash) => (location.hash = hash), "#/answer/demo:mixed-epic/06")
    const form = page.getByRole("form", { name: "Answer" })
    const send = form.getByRole("button", { name: "Send answer" })
    await form.getByRole("button", { name: /^Note on question/ }).click()
    await expect(send).toBeDisabled()
    await form
      .getByRole("textbox", { name: /^Note text for question/ })
      .fill("Ask me again tomorrow")
    await expect(send).toBeEnabled()
    await send.click()
    const result = page.getByRole("group", { name: "Answered question" })
    await expect(result.getByText("no option picked")).toBeVisible()
    await expect(result.getByText("Ask me again tomorrow")).toBeVisible()
    await expect(
      result.getByRole("status", { name: "Answer result" }).getByText("Delivered"),
    ).toBeVisible()
  })

  // 40: answering an agent that is gone queues the ticket; the card's status line says so.
  await test.step("agent question: answer to a gone agent reads Queued", async () => {
    const queued = await start("answer-queued")
    await queued.waitAgentGone()
    await page.evaluate((hash) => (location.hash = hash), "#/answer/demo:queued-answer-epic/01")
    const form = page.getByRole("form", { name: "Answer" })
    await form.getByRole("textbox").fill("go on")
    await form.getByRole("button", { name: "Send answer" }).click({ timeout: 60_000 })
    const result = page.getByRole("group", { name: "Answered question" })
    await expect(result.getByRole("status", { name: "Answer result" })).toContainText("Queued")
    await expect(result.getByRole("status", { name: "Answer result" })).toContainText("in queue")
  })

  // 43: the form of an ask is still open when the ticket moves on and its agent finishes late; the answer finds it adopted.
  await test.step("agent question: answer from a stale form reads The agent had already finished", async () => {
    // Recovery would fork an investigation off the zero-commit pause.
    const finished = await start("answer-finished", { config: { "recovery.enabled": "false" } })
    const addr = "demo:finished-answer-epic/01"
    await page.evaluate((hash) => (location.hash = hash), `#/answer/${addr}`)
    const form = page.getByRole("form", { name: "Answer" })
    await form.getByRole("textbox").fill("go on", { timeout: 60_000 })
    // Cut the page off from the server so the form stays on screen while the ticket moves on.
    const unblock = await blockEvents(page)
    await context.setOffline(true)
    await finished.waitAgentGone()
    await finished.cli("server", "tickets", "resume", addr)
    await expect
      .poll(
        async () =>
          (await finished.cli("server", "tickets", "history", addr)).split("\tpaused\t").length - 1,
        { timeout: 90_000 },
      )
      .toBe(2)
    await context.setOffline(false)
    // A refused answer refreshes the page and drops the form, so there is one Send: its request waits
    // until the late finish is on the ticket, and the server adopts that a moment later.
    const ticketPath = /^path: (.+)$/m.exec(await finished.cli("tickets", "show", addr))?.[1] ?? ""
    const finishedAt = async () =>
      /^iteration_finished_at: (.+)$/m.exec(await readFile(ticketPath, "utf8"))?.[1]
    const emptyFinishAt = await finishedAt()
    expect(emptyFinishAt).toBeTruthy()
    let lateFinish!: () => void
    const landed = new Promise<void>((resolve) => (lateFinish = resolve))
    await page.route("**/v1/tickets/answer", async (route) => {
      await landed
      await route.continue()
    })
    await form.getByRole("button", { name: "Send answer" }).click()
    await finished.release()
    await expect.poll(finishedAt, { timeout: 60_000, intervals: [50] }).not.toBe(emptyFinishAt)
    lateFinish()
    const result = page.getByRole("group", { name: "Answered question" })
    await expect(result.getByRole("status", { name: "Answer result" })).toContainText("Sent")
    await expect(result.getByRole("status", { name: "Answer result" })).toContainText(
      "The agent had already finished",
    )
    await expect(result.getByText("go on")).toBeVisible()
    await unblock()
    await page.unroute("**/v1/tickets/answer")
  })

  // 55: Huh? sends the fixed message. The wire side is TestAnswer_HuhDeliversTheMessageAndMarksTheLog,
  // the click is AnswerForm's "Huh? posts the huh flag", and the card is AnswerResult's Huh? test.

  // 49: the ticket detail shows the Latest summary block; the Epics-page card carries none of it.
  await test.step("ticket detail shows Latest summary, the Epics card does not", async () => {
    await start("summary-notes")
    await page.evaluate((hash) => (location.hash = hash), "#/t/demo:summary-epic/01")
    const summary = page.getByRole("region", { name: "Latest summary" })
    await expect(summary).toBeVisible({ timeout: 90_000 })
    // The agent's four parts, then gx's own entry.
    await expect(summary.getByRole("term")).toHaveText([
      "Did:",
      "Went wrong:",
      "Decisions:",
      "Left:",
      "Did:",
      "Went wrong:",
      "Decisions:",
      "Left:",
    ])
    await expect(summary.getByRole("definition").first()).toHaveText("Verified the fake story.")
    await expect(summary.getByRole("definition").nth(4)).toHaveText(
      "launched the agent and settled the run",
    )
    await openEpics(page)
    const finished = await section(page, "Finished")
    await expect(finished.getByRole("link", { name: "summary-epic" })).toBeVisible()
    await expect(card(page, "summary-epic").getByText("Latest summary")).toHaveCount(0)
  })

  // 63: the evolve ticket of a closed design map is a top-level one-off, like a queue epic's evolve.
  await test.step("evolve ticket of a closed map shows as a one-off", async () => {
    await start("map-evolve")
    await expect(page.getByRole("heading", { name: "Epics", level: 1 })).toBeVisible()
    // The evolve one-off is its own top-level card that links to the ticket, beside the closed map's.
    const evolve = page.locator('a[href$="/t/demo:one-offs/01"]')
    await expect(evolve.first()).toBeVisible({ timeout: 60_000 })
    await expect(evolve.first()).toHaveText("evolve-closed-map")
  })

  // 14: a holder that drops its status dials while the run waits shows a retrying card, then clears.
  await test.step("ticket card shows holder unreachable, retrying, then clears", async () => {
    await start("slow-holder", { config: { "recovery.enabled": "false" } })
    await page.evaluate((hash) => (location.hash = hash), "#/e/demo:slow-holder-epic")
    const retrying = page.getByText("holder unreachable, retrying")
    await expect(retrying).toBeVisible({ timeout: 60_000 })
    await expect(retrying).toHaveCount(0, { timeout: 60_000 })
  })
})

// Its own flow: with these steps flow 2 ran over the 45 s limit.
test("284. Rebase on main: menus, running and outcome screens", async ({ page, start }) => {
  await test.step("Rebase on main: offered, greyed with a reason, or absent", async () => {
    await start("rebase-on-main")
    await rebaseOnMainMenus(page)
  })

  await test.step("Rebase on main: status line and steps panel while it runs", async () => {
    await rebaseOnMainRuns(page)
  })

  await test.step("Rebase on main: running and failed cards, finished old-base page", async () => {
    await rebaseOnMainOutcomes(page)
  })
})

// Its own flow: with the other steps it ran close to the 45 s limit.
// On a fresh `mixed` fixture: Force refresh reloads the page once, and the cold open stops the server.
test("283. Epic PWA: Force refresh and cold open", async ({ page, start, context }) => {
  await test.step("PWA: manifest, worker, Force refresh, offline cold open", async () => {
    const fixture = await start("mixed", { config: { "recovery.enabled": "false" }, reloads: 1 })
    await expect(card(page, "mixed-epic")).toBeVisible()

    const href = await page.locator('link[rel="manifest"]').getAttribute("href")
    expect(href).toBeTruthy()
    const manifestURL = new URL(href!, page.url())
    const manifestResponse = await page.request.get(manifestURL.href)
    expect(manifestResponse.status()).toBe(200)
    const manifest = await manifestResponse.json()
    expect(manifest).toMatchObject({
      name: "gx",
      short_name: "gx",
      id: "/",
      start_url: "/",
      scope: "/",
      display: "standalone",
      theme_color: "#0a0d11",
      background_color: "#0a0d11",
    })
    for (const icon of manifest.icons as Array<{ src: string }>) {
      const response = await page.request.get(new URL(icon.src, manifestURL).href)
      expect(response.status(), icon.src).toBe(200)
      expect(response.headers()["content-type"], icon.src).toBe("image/png")
    }

    const workerState = () =>
      page.evaluate(
        async () => (await navigator.serviceWorker.getRegistration())?.active?.state ?? "none",
      )
    await expect.poll(workerState).toBe("activated")

    // With the worker active, a change made outside the page still reaches it through the event stream.
    await fixture.cli(
      "tickets",
      "add",
      "demo:mixed-epic",
      "--slug",
      "pwa-outside",
      // The fixture epic has no checkout for the claim lint to read.
      "--allow-claim-misses",
      "--body",
      "# pwa outside\n\n## What to build\n\nx",
    )
    await page.evaluate((hash) => (location.hash = hash), "#/e/demo:mixed-epic")
    await expect(page.getByRole("link", { name: /pwa outside/ })).toBeVisible({ timeout: 60_000 })

    // Force refresh: no confirmation; the registration and a planted shell-cache entry go, and the page reloads once.
    const planted = `${CACHE_PREFIX}planted`
    await page.evaluate(
      async (name) => (await caches.open(name)).put("/planted", new Response("x")),
      planted,
    )
    expect(await page.evaluate(() => caches.keys())).toContain(planted)
    await page.getByRole("button", nav("Menu")).click()
    await page.getByRole("menuitem", { name: "Force refresh" }).click()
    // The toast goes away with the reload, so it is not asserted here (forceRefresh.test.ts does).
    // A poll that lands mid-navigation throws "Execution context was destroyed"; retry it.
    await expect
      .poll(() =>
        page.evaluate((key) => sessionStorage.getItem(key), "__gxE2eLoads").catch(() => undefined),
      )
      .toBe("1")
    await expect.poll(() => page.evaluate(() => caches.keys())).not.toContain(planted)
    // The fresh page registers a new worker as at start-up.
    await expect.poll(workerState).toBe("activated")

    // Notifications, on a second page so the main page keeps its one reload. It fakes the platform's
    // permission, push manager and app badge; the server, the stored subscription and the fake push
    // service are real.
    const ecdh = createECDH("prime256v1")
    ecdh.generateKeys()
    const subscription = {
      endpoint: `${fixture.pushServiceURL}/push/1`,
      p256dh: ecdh.getPublicKey().toString("base64url"),
      auth: randomBytes(16).toString("base64url"),
    }
    const notif = await context.newPage()
    await notif.setViewportSize({ width: 390, height: 844 })
    await notif.addInitScript((sub) => {
      const state = {
        permissionRequests: 0,
        applied: null as number | null,
        cleared: 0,
      }
      Object.assign(window, { __push: state })
      let permission: NotificationPermission = "default"
      Object.defineProperty(Notification, "permission", {
        get: () => permission,
        configurable: true,
      })
      Notification.requestPermission = async () => {
        state.permissionRequests++
        permission = "granted"
        return "granted"
      }
      let current: unknown = null
      const manager = {
        getSubscription: async () => current,
        subscribe: async (options: { applicationServerKey: BufferSource }) => {
          const key = new Uint8Array(options.applicationServerKey as ArrayBuffer).slice().buffer
          current = {
            endpoint: sub.endpoint,
            options: { applicationServerKey: key },
            toJSON: () => ({
              endpoint: sub.endpoint,
              keys: { p256dh: sub.p256dh, auth: sub.auth },
            }),
            unsubscribe: async () => {
              current = null
              return true
            },
          }
          return current
        },
      }
      Object.defineProperty(ServiceWorkerRegistration.prototype, "pushManager", {
        get: () => manager,
        configurable: true,
      })
      Object.defineProperty(navigator, "setAppBadge", {
        value: async (n: number) => {
          state.applied = n
        },
        configurable: true,
      })
      Object.defineProperty(navigator, "clearAppBadge", {
        value: async () => {
          state.applied = 0
          state.cleared++
        },
        configurable: true,
      })
    }, subscription)
    const pushState = () =>
      notif.evaluate(
        () =>
          (
            window as unknown as {
              __push: { permissionRequests: number; applied: number | null; cleared: number }
            }
          ).__push,
      )
    const go = (hash: string) => notif.evaluate((h) => (location.hash = h), hash)
    await notif.goto(new URL("#/settings", page.url()).href)

    // Story 4: the Account rows no longer hold Notifications; the push card sits in the Notifications section.
    const account = notif.locator('[data-mock-part="account-group"]')
    await expect(account.getByRole("link", { name: /^Notifications/ })).toHaveCount(0)

    // Story 2: opening the page asks for nothing, and the test row waits for the switch.
    await go("#/settings/s/push")
    const toggle = notif.getByRole("switch", { name: "Notifications on this device" })
    await expect(toggle).toHaveAttribute("aria-checked", "false")
    const testRow = notif.getByRole("button", { name: /Send test push/ })
    await expect(testRow).toBeDisabled()
    await expect(testRow).toContainText("Turn notifications on first.")
    expect((await pushState()).permissionRequests).toBe(0)

    // Stories 1, 3: the tap asks once, the switch reads On for the login, and the login row says Push on.
    await toggle.click()
    await expect(toggle).toHaveAttribute("aria-checked", "true")
    await expect(notif.getByText(/^On for “.+”\.$/)).toBeVisible()
    expect((await pushState()).permissionRequests).toBe(1)
    await go("#/settings/logins")
    const loginRow = notif
      .locator('a[href^="#/settings/logins/"]')
      .filter({ hasText: "This device" })
    await expect(loginRow).toContainText("Push on")

    // Stories 13, 15: a test push is sent, a failing fixture shows the failure, a healthy one clears it.
    await go("#/settings/s/push")
    await expect(toggle).toHaveAttribute("aria-checked", "true")
    await expect(testRow).toBeEnabled()
    await testRow.click()
    const result = notif.locator('[data-mock-part="test-result"]')
    await expect(result).toContainText("Sent.")
    const sent = await fixture.pushRequests()
    expect(sent.filter((r) => r.path === "/push/1")).toHaveLength(1)
    expect(sent[0]).toMatchObject({ ttl: "60", authorization: true })
    await fixture.failPush()
    await testRow.click()
    await expect(result).not.toContainText("Sent.")
    await expect(notif.getByText(/^Last push failed: /)).toBeVisible()
    await fixture.pushOk()
    await testRow.click()
    await expect(result).toContainText("Sent.")
    await expect(notif.getByText(/^Last push failed: /)).toHaveCount(0)

    // Story 35: the badge on the app icon is the snapshot's count. A zero badge is left out of the
    // snapshot and the page clears the icon then, so a paused ticket makes the count real.
    const snapshotBadge = async () => {
      const snapshot = await context.request.get(new URL("/v1/snapshot", page.url()).href)
      return ((await snapshot.json()) as { badge?: number }).badge ?? 0
    }
    const applied = async () => (await pushState()).applied
    // The fixture's fake agent asks on ticket 06 and fails on ticket 07, and each ends paused.
    const pauseTicket = (id: string) =>
      fixture.cli("server", "queue", "add", `demo:mixed-epic/${id}`)
    await pauseTicket("06")
    await expect.poll(snapshotBadge).toBeGreaterThan(0)
    const count = await snapshotBadge()
    await expect.poll(applied).toBe(count)

    // Stories 46, 47, 50: the Push server switch off disables the device switch and the test row,
    // and the device is still On when the server switch comes back.
    const serverSwitch = notif.getByRole("switch", { name: "Server-wide Push", exact: true })
    await clickPastToasts(notif, serverSwitch)
    await expect(toggle).toBeDisabled()
    await expect(testRow).toBeDisabled()
    await clickPastToasts(notif, serverSwitch)
    await expect(toggle).toBeEnabled()
    await expect(toggle).toHaveAttribute("aria-checked", "true")

    // Story 6: switching off drops the row's chip and clears the badge. The page gets no new
    // snapshot when the server switch comes back on, so another change puts a badge back first.
    await pauseTicket("07")
    await expect.poll(applied).toBe(count + 1)
    const clearedBefore = (await pushState()).cleared
    await clickPastToasts(notif, toggle)
    await expect(toggle).toHaveAttribute("aria-checked", "false")
    await expect.poll(async () => (await pushState()).cleared).toBeGreaterThan(clearedBefore)
    expect(await applied()).toBe(0)
    await go("#/settings/logins")
    await expect(loginRow).toBeVisible()
    await expect(loginRow).not.toContainText("Push on")

    // Story 18: Remove on the login's page keeps the login and drops the push.
    await go("#/settings/s/push")
    await clickPastToasts(notif, toggle)
    await expect(toggle).toHaveAttribute("aria-checked", "true")
    await go("#/settings/logins")
    await clickPastToasts(notif, loginRow)
    await expect(notif).toHaveURL(/#\/settings\/logins\/.+/)
    await expect(notif.locator('[data-mock-part="push-row"]')).toBeVisible()
    await clickPastToasts(notif, notif.getByRole("button", { name: "Remove" }))
    await expect(notif.locator('[data-mock-part="push-row"]')).toHaveCount(0)
    await go("#/settings/logins")
    await expect(loginRow).toBeVisible()
    await expect(loginRow).not.toContainText("Push on")
    await go("#/settings/s/push")
    await expect(toggle).toHaveAttribute("aria-checked", "false")
    await notif.close()

    // Cold open, last: no per-tab copy exists in a new page, and nothing runs after the server stop.
    await fixture.stopServer()
    const cold = await context.newPage()
    await cold.goto(page.url())
    await expect(cold.getByText("Offline, reconnecting…")).toBeVisible({ timeout: 30_000 })
    await expect(cold.getByText("Can't reach gx. Retrying…")).toBeVisible()
    await expect(cold.getByText("mixed-epic")).toHaveCount(0)
    await expect(cold.getByText("pwa outside")).toHaveCount(0)
  })
})

test("7. Epic completion", async ({ page, start }) => {
  const fixture = await start("finishing", { hold: true })
  const progress = await section(page, "Implementing")
  await expect(progress.getByRole("link", { name: "finishing-epic" })).toBeVisible()
  await expect(card(page, "finishing-epic").getByText("1/2")).toBeVisible()

  // While held, the running ticket's card meta starts with "running · ".
  await card(page, "finishing-epic").getByRole("link", { name: "finishing-epic" }).click()
  await expect(page.locator('a[href$="/t/demo:finishing-epic/02"] [data-meta]')).toHaveText(
    /^running · /,
  )
  await openEpics(page)

  await fixture.release()

  // The last ticket merges; the epic leaves Implementing for Finished.
  await expect(progress.getByRole("link", { name: "finishing-epic" })).toHaveCount(0)
  const finished = await section(page, "Finished")
  await expect(finished.getByRole("link", { name: "finishing-epic" })).toBeVisible()
  await expect(card(page, "finishing-epic").getByText("2/2")).toBeVisible()
  await card(page, "finishing-epic").getByRole("link", { name: "finishing-epic" }).click()
  await expect(page.getByText("Merged · $0.00 · 0s agent time")).toBeVisible()
  for (const id of ["01", "02"]) {
    await expect(page.locator(`a[href$="/t/demo:finishing-epic/${id}"]`)).toBeVisible()
  }
  await expect(page.getByText("2 done", { exact: true })).toHaveCount(0)
  await expect(page.getByText("2/2")).toBeVisible()
  await expect(page.getByTestId("page-header-actions").getByTestId("comet")).toHaveCount(0)
  const more = page.getByRole("button", { name: /^More stats/ })
  await expect(more).toHaveAttribute("aria-expanded", "false")
  // More stats comes after the last card.
  const moreBox = (await more.boundingBox())!
  const lastCard = (await page.locator('a[href*="/t/demo:finishing-epic/"]').last().boundingBox())!
  expect(moreBox.y).toBeGreaterThan(lastCard.y + lastCard.height - 1)
  await more.click()
  await expect(more).toHaveAttribute("aria-expanded", "true")
})

test("6. Queue an epic, and outside changes show up", async ({ page, start }) => {
  const fixture = await start("ready")
  const ready = await section(page, "Ready to queue")
  await expect(ready.getByRole("link", { name: "ready-epic" })).toBeVisible()

  const release = await holdRoute(page, "**/v1/queue/add")
  await card(page, "ready-epic").getByRole("button", nav("Queue")).click()
  await expect(card(page, "ready-epic").getByRole("button", nav("Queueing…"))).toBeDisabled()
  release()

  await expect(ready.getByRole("link", { name: "ready-epic" })).toHaveCount(0)
  const progress = await section(page, "Implementing")
  await expect(progress.getByRole("link", { name: "ready-epic" })).toBeVisible()
  // The card moving is the feedback: no success toast.
  await expect(toasts(page)).toHaveCount(0)

  // A change made outside the page (CLI) moves the card too.
  await fixture.cli("server", "queue", "remove", "demo:ready-epic")
  await expect(ready.getByRole("link", { name: "ready-epic" })).toBeVisible()
  await fixture.cli("server", "queue", "add", "demo:ready-epic")

  await expect(progress.getByRole("link", { name: "ready-epic" })).toBeVisible()
  await expect(ready.getByRole("link", { name: "ready-epic" })).toHaveCount(0)
})

// Borderline keep: the one fact only this flow checks is that the picker's add and remove write
// `blocked_by` in the ticket file, a CLI change reaches the page, and a hand-edited stale ref shows an error chip.
test("276. Waiting epic", async ({ page, start }) => {
  const fixture = await start("epic-waiting", { shape: "cycle-refusal" })
  const waiting = "notification-alignment-impl"
  const queued = "notification-alignment-queued-impl"
  const deliver = "deliver-primitive-impl"
  const push = "push-notifications-impl"
  const store = `demo:${waiting}`
  const blockedBy = async () =>
    (await fixture.cli("tickets", "show", store)).match(/blocked_by:.*(\n[ \t]+.*)*/)?.[0] ?? ""

  // 1. Cards: the words stay when the epic moves, and no pill or blocker control comes with them.
  const ready = await section(page, "Ready to queue")
  await expect(card(page, waiting).getByTestId("status")).toHaveText(`Waiting on ${deliver}`)
  await expect(ready.getByRole("link", { name: waiting, exact: true })).toBeVisible()
  const implementing = await section(page, "Implementing")
  await expect(implementing.getByRole("link", { name: queued, exact: true })).toBeVisible()
  await expect(card(page, queued).getByTestId("status")).toHaveText(`Waiting on ${deliver}`)
  await card(page, waiting).getByRole("button", nav("Queue")).click()
  await expect(implementing.getByRole("link", { name: waiting, exact: true })).toBeVisible()
  await expect(ready.getByRole("link", { name: waiting, exact: true })).toHaveCount(0)
  await expect(card(page, waiting).getByTestId("status")).toHaveText(`Waiting on ${deliver}`)
  await expect(card(page, waiting).getByText(/Paused|Deadlocked|Needs you/)).toHaveCount(0)
  await card(page, waiting).getByRole("button", nav("More actions")).click()
  const menu = page.getByRole("menu", nav("More actions"))
  await expect(menu).toBeVisible()
  await expect(menu.getByRole("menuitem", { name: /blocker/i })).toHaveCount(0)
  await page.keyboard.press("Escape")

  // 2. Sidebar.
  const row = page.getByTestId("sidebar-body").locator(`a[href="#/e/${store}"]`)
  await expect(row).toContainText("Waiting")
  await expect(row.getByTitle(`Waiting on ${deliver}`)).toHaveText("Waiting")

  // 3. Header and rows.
  await card(page, waiting).getByRole("link", { name: waiting, exact: true }).click()
  await expect(page.getByTestId("stats-line")).toContainText(`Waiting on ${deliver}`)
  await expect(page.getByText("after 03")).toBeVisible()
  await expect(page.getByText(/after .*deliver-primitive/)).toHaveCount(0)

  // 4. Chip link: another epic's page with no reload.
  await page.getByTestId("blocker-chip").getByRole("link", { name: deliver }).click()
  await expect(page).toHaveURL(new RegExp(`#/e/demo:${deliver}$`))
  await expect(page.getByTestId("stats-line")).not.toContainText("Waiting on")
  await page.goBack()
  await expect(page).toHaveURL(new RegExp(`#/e/${store}$`))

  // 5. Picker: list, greyed self, no merged or archived epic, add, untick, remove.
  await page.getByRole("button", nav("+ Blocker")).click()
  const picker = page.getByTestId("blocker-picker")
  await expect(picker.getByRole("searchbox", nav("Search epics"))).toBeVisible()
  for (const name of [push, "notification-polish", "notifications-ui", queued])
    await expect(picker.getByRole("button", { name: new RegExp(name) })).toBeVisible()
  await expect(picker.getByText(`${waiting}: this epic`)).toBeVisible()
  await expect(
    picker.getByRole("button", { name: /notification-shipped-impl|notification-old-impl/ }),
  ).toHaveCount(0)
  await picker.getByRole("button", { name: new RegExp(push) }).click()
  await expect(page.getByTestId("blocker-chip").getByRole("link", { name: push })).toBeVisible()
  await expect(page.getByTestId("stats-line")).toContainText(`Waiting on ${push} and 1 more`)
  await expect(page.getByTestId("blocked-by-hint")).toHaveText(
    `${push} is not queued. This epic stays put until it is merged.`,
  )
  await expect.poll(blockedBy).toContain(push)
  await picker.getByRole("button", { name: new RegExp(push) }).click()
  await expect(page.getByTestId("blocker-chip").getByRole("link", { name: push })).toHaveCount(0)
  await expect.poll(blockedBy).not.toContain(push)
  await picker.getByRole("button", { name: /notification-polish/ }).click()
  await picker.getByRole("button", { name: /notifications-ui/ }).click()
  await expect(page.getByTestId("blocker-chip")).toHaveCount(3)
  await page.getByRole("button", { name: "Remove notification-polish" }).click()
  await expect(page.getByTestId("blocker-chip")).toHaveCount(2)
  await expect.poll(blockedBy).not.toContain("notification-polish")
  await expect.poll(blockedBy).toContain("notifications-ui")

  // 6. CLI to page.
  await fixture.cli("tickets", "epic", "set", store, "--blocked-by", push)
  await expect(page.getByTestId("blocker-chip").getByRole("link", { name: push })).toBeVisible()
  await expect.poll(blockedBy).toContain(push)

  // 7. A stale ticket ref shows as an error chip that × clears.
  const path = `demo/${waiting}/ticket.md`
  const text = await fixture.readStoreFile(path)
  const ticketRef = `${waiting}/03`
  expect(text).toMatch(/^blocked_by:[ \t]*\n[ \t]+- /m)
  await fixture.writeStoreFile(
    path,
    text.replace(/^blocked_by:[ \t]*\n([ \t]+)/m, `blocked_by:\n$1- ${ticketRef}\n$1`),
  )
  const stale = page.getByTestId("blocker-chip-error")
  await expect(stale).toBeVisible()
  await expect(stale.getByRole("link")).toHaveCount(0)
  await stale.getByRole("button").click()
  await expect(stale).toHaveCount(0)
  await expect.poll(blockedBy).not.toContain(ticketRef)

  // 8. Refusal inside the open picker, nothing written.
  const before = await blockedBy()
  await picker.getByRole("button", { name: /waits-on-alignment-impl/ }).click()
  await expect(picker.getByRole("alert")).toHaveText(
    `Can’t add waits-on-alignment-impl: it already waits on ${waiting}. That would be a cycle.`,
  )
  await expect(picker.getByRole("button", { name: /☐ waits-on-alignment-impl/ })).toBeVisible()
  expect(await blockedBy()).toBe(before)
})

test("280. Rebase on main: confirm, rebase, fail, try again, resume without rebasing", async ({
  page,
  start,
}) => {
  const fixture = await start("rebase-on-main")
  const status = page.locator('[data-mock-part="status"]')
  const panel = page.locator('[data-mock-part="panel"]')
  const dialog = page.getByRole("alertdialog")
  const rebaseState = (epic: string) => async () => {
    const shown = await fixture.cli("tickets", "show", `demo:${epic}`)
    return /^rebase_state: (\S+)/m.exec(shown)?.[1] ?? ""
  }
  const open = async (epic: string) => {
    await page.evaluate((hash) => (location.hash = hash), `#/e/demo:${epic}`)
    await expect(page.locator("[data-main-heading]")).toHaveText(new RegExp(epic))
  }

  await open("running")
  await page.getByTestId("page-header-actions").getByRole("button", nav("More actions")).click()
  const items = page.getByRole("menu", nav("More actions")).getByRole("menuitem")
  const rebase = items.filter({ hasText: /^Rebase on main/ })
  await expect(rebase).toBeEnabled()
  await expect
    .poll(async () => {
      const texts = await items.allInnerTexts()
      return texts[texts.findIndex((t) => t.startsWith("Hold")) + 1]
    })
    .toBe("Rebase on main")
  await rebase.click()
  await expect(dialog).toContainText("Rebase running on main?")
  await expect(dialog).toContainText(/01.*\(running\).*02.*\(running\).*03/s)
  await dialog.getByRole("button", { name: /^Rebase on main/ }).click()

  await expect(status).toHaveText("Rebasing on main · step 3 of 4")
  await expect(panel.getByRole("listitem")).toHaveCount(4)
  await expect.poll(rebaseState("running")).toBe("rebasing")
  await fixture.release()
  await expect(panel).toContainText("Last rebase on main")
  await expect.poll(rebaseState("running")).toBe("")
  await expect(status.filter({ hasText: /Rebas/ })).toHaveCount(0)

  const failures = async () => {
    const log = await fixture.cli("tickets", "filter-run-log", "demo:failed")
    return log.match(/rebase-failed/g)?.length ?? 0
  }
  const expectFailed = async (times: number) => {
    await expect.poll(failures).toBe(times)
    await expect(status).toHaveText("Rebase on main failed")
    await expect.poll(rebaseState("failed")).toBe("failed")
    await expect(panel).toContainText("Not started")
    await expect(panel).toContainText("Restored every branch")
  }
  await startRebase(page, "demo:failed")
  await expectFailed(1)
  await page.getByRole("button", nav("Try again")).click()
  await expectFailed(2)

  await page.getByRole("button", nav("Resume without rebasing")).click()
  await dialog.getByRole("button", { name: /^Resume without rebasing/ }).click()
  await expect(panel).toContainText("Not rebased: the epic kept the old code")
  await expect(panel).toContainText("Last rebase on main")
  await expect.poll(rebaseState("failed")).toBe("")
  await expect(status.filter({ hasText: /failed/ })).toHaveCount(0)
})
