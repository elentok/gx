import { realpath } from "node:fs/promises"
import type { Page } from "@playwright/test"
import { composer, messageBox, sessions } from "./agentsKit"
import { expect, nav, test, type Fixture } from "./fixture"
import {
  buildText,
  dialog,
  expectReloaded,
  openDialog,
  passing,
  pidLine,
  restartButton,
} from "./restart-helpers"

// Flows that run a restart for real: the fake gx binary hands `server restart --continue` to a real
// gx (see testutil/gxfixture/restart.go), so the migration of every project in the store runs.

const brokenTicket = "broken/broken-epic/issues/90-bad.md"
const badTicket = '---\nid: "90"\nstatus: bogus\ntype: implement\n---\n# Bad\n'
const goodTicket = '---\nid: "90"\nstatus: open\ntype: implement\n---\n# Bad\n'
// The migration renames this legacy epic key to destination_unconfirmed.
const demoEpic = "demo/demo-epic/ticket.md"
const legacyKey = "provisional_destination"

/** Applied steps are not run again: empty the lists so the next server start runs them all on both projects. */
const forgetApplied = async (fixture: Fixture) => {
  for (const project of ["demo", "broken"])
    await fixture.writeStoreFile(`${project}/applied-migrations.txt`, "")
}

/** Puts the bad ticket in `broken` and makes the next server start try to migrate it. */
const breakBroken = async (fixture: Fixture) => {
  await fixture.writeStoreFile(brokenTicket, badTicket)
  await forgetApplied(fixture)
}

/** The step names demo has applied. */
const appliedList = async (fixture: Fixture) =>
  (await fixture.readStoreFile("demo/applied-migrations.txt")).split("\n").filter(Boolean)

/** A restart-projects fixture ready to restart through the real gx, with `broken` unable to migrate. `full` is demo's applied list before it is emptied. */
const startBroken = async (
  start: (scenario: string, opts?: { reloads?: number }) => Promise<Fixture>,
  reloads: number,
) => {
  const fixture = await start("restart-projects", { reloads })
  await fixture.setRestartControl("check.json", passing("fixture-next"))
  await fixture.setRestartControl("start", "up")
  const full = await appliedList(fixture)
  await breakBroken(fixture)
  const epic = await fixture.readStoreFile(demoEpic)
  await fixture.writeStoreFile(demoEpic, epic.replace(/^---\n/, `---\n${legacyKey}: main\n`))
  return { fixture, full }
}

const restartNow = async (page: Page) => {
  await openDialog(page)
  await restartButton(page).click()
  await expectReloaded(page)
}

const strip = (page: Page) =>
  page.getByRole("status").filter({ hasText: "broken: Migration blocked" })

const fixDialog = (page: Page) => page.getByRole("dialog", nav("Fix it with an agent"))

// Also covers 140 (the Fix agent dialog and route) and 179 (the web restart applies pending steps).
test("139. Restart with a failed migration", async ({ page, context, start }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"])
  const { fixture, full } = await startBroken(start, 4)
  expect(full.length).toBeGreaterThan(0)
  const before = await pidLine(fixture)

  await test.step("the server comes back although broken fails", async () => {
    await restartNow(page)
    expect(await pidLine(fixture)).not.toBe(before)
    expect(await fixture.cli("server", "status")).toMatch(/running/i)
  })

  await test.step("the other project is migrated and its applied list is full again (179)", async () => {
    const epic = await fixture.readStoreFile(demoEpic)
    expect(epic).toContain("destination_unconfirmed: main")
    expect(epic).not.toContain(legacyKey)
    await expect.poll(() => appliedList(fixture), { timeout: 30_000 }).toEqual(full)
  })

  await test.step("the strip shows on two pages, with Retry migration", async () => {
    await expect(strip(page)).toBeVisible({ timeout: 30_000 })
    await expect(strip(page)).toContainText("status")
    await expect(strip(page).locator("code")).toContainText("gx tickets migrate")
    await expect(strip(page).getByRole("button", nav("Retry migration"))).toBeVisible()
    await page.getByRole("link", { name: "demo-epic" }).first().click()
    await expect(strip(page)).toBeVisible()
    await expect(strip(page).locator("code")).toContainText("gx tickets migrate")
  })

  await test.step("the Fix agent dialog has the prompt and Copy, Start runs the strongest tier in the trunk checkout (140)", async () => {
    const error = (await strip(page).locator("p").nth(1).textContent())!
    const sessionsBefore = (await sessions(fixture)).length
    await strip(page).getByRole("button", nav("Fix agent")).click()
    await expect(fixDialog(page)).toBeVisible()
    await expect(fixDialog(page)).toContainText("The migration of project broken failed with:")
    await expect(fixDialog(page)).toContainText(error)
    await fixDialog(page).getByRole("button", nav("Copy")).click()
    await expect(fixDialog(page).getByRole("button", nav("Copied"))).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toContain(
      "The migration of project broken failed with:",
    )

    await fixDialog(page).getByRole("button", nav("Start gx agent")).click()
    await expect(page).toHaveURL(/#\/agents\//)
    await expect(fixDialog(page)).toHaveCount(0)
    await expect.poll(async () => (await sessions(fixture)).length).toBe(sessionsBefore + 1)
    const started = (await sessions(fixture)).at(-1)!
    const path = (await fixture.cli("tickets", "show", "broken:broken-epic/01")).match(
      /^path: (.+)$/m,
    )![1]
    expect(await realpath(started.dir)).toBe(
      await realpath(`${path.split("/data/gx/tickets")[0]}/broken-repo`),
    )
    expect(started.tier).toBe("strongest")
    expect(started.project).toBe("broken")
    await expect
      .poll(async () => ((await fixture.launches()).at(-1) ?? []).join(" "))
      .toContain("--model opus --effort high")

    // A hash change keeps the page: a reload would fail the test.
    await page.evaluate(() => (location.hash = "#/agents"))
    // The session is a one-off, so its row sits in the sidebar's collapsed Other section.
    const other = page
      .getByRole("complementary", { name: "Sidebar", exact: true })
      .getByRole("button", nav("Other"))
    await expect(other).toBeVisible()
    if ((await other.getAttribute("aria-expanded")) === "false") await other.click()
    await expect(page.locator(`a[href$="/agents/${started.id}"]`)).toBeVisible()

    const second = await context.newPage()
    await second.goto(new URL(page.url()).origin)
    await strip(second).getByRole("button", nav("Fix agent")).click()
    await fixDialog(second).getByRole("button", nav("Start gx agent")).click()
    // The refusal stays in the dialog.
    await expect(fixDialog(second).getByRole("alert")).toContainText(
      "an agent is already fixing broken",
    )
    expect((await sessions(fixture)).length).toBe(sessionsBefore + 1)
    await second.close()
    await page.goBack()
    await expect(strip(page)).toBeVisible()
  })

  await test.step("fixing the project and Retry migration clears the strip", async () => {
    await fixture.writeStoreFile(brokenTicket, goodTicket)
    await strip(page).getByRole("button", nav("Retry migration")).click()
    await expect(strip(page)).toHaveCount(0, { timeout: 30_000 })
  })

  await test.step("the command by hand clears it too", async () => {
    await breakBroken(fixture)
    await restartNow(page)
    await expect(strip(page)).toBeVisible({ timeout: 30_000 })
    const dir = (await strip(page).locator("code").textContent())!.match(
      /gx tickets migrate '(.+)'/,
    )![1]
    await fixture.writeStoreFile(brokenTicket, goodTicket)
    await fixture.cli("tickets", "migrate", dir)
    await expect(strip(page)).toHaveCount(0, { timeout: 30_000 })
  })

  await test.step("a passing restart clears it too", async () => {
    await breakBroken(fixture)
    await restartNow(page)
    await expect(strip(page)).toBeVisible({ timeout: 30_000 })
    await fixture.writeStoreFile(brokenTicket, goodTicket)
    await restartNow(page)
    await expect(strip(page)).toHaveCount(0, { timeout: 30_000 })
  })
})

// Also covers 130 (Escape keeps the pid, confirm changes it) and 142 (the other tab shows "New version"
// and keeps its unsent text). One restart for both: tab 1 stays on the old build, tab 2 restarts.
test("141. Restart server, tab reloads (+130, +142)", async ({ page, context, start }) => {
  const fixture = await start("restart-projects", { reloads: 2 })
  await fixture.setRestartControl("check.json", passing("fixture-next"))
  await fixture.setRestartControl("start", "up")
  await fixture.setRestartControl("gx", process.env.GX_E2E_GX_NEXT!)
  await fixture.cli("agents", "create", "--project", "demo", "--prompt", "hello")
  const session = (await sessions(fixture)).at(-1)!
  expect(await buildText(page)).not.toContain("fixture-next")
  const before = await pidLine(fixture)

  await page.evaluate((h) => (location.hash = h), `#/agents/${session.id}`)
  await messageBox(page).fill("unsent words")
  await expect(composer(page)).toBeVisible()

  const other = await context.newPage()
  await other.goto(new URL(page.url()).origin)

  await openDialog(other)
  await expect(restartButton(other)).toBeEnabled()
  await other.keyboard.press("Escape")
  await expect(dialog(other)).toHaveCount(0)
  expect(await pidLine(fixture)).toBe(before)

  await openDialog(other)
  await restartButton(other).click()
  await expect(dialog(other)).toContainText("Restarting...")
  await expect(dialog(other)).toHaveCount(0, { timeout: 45_000 })
  await expect.poll(() => pidLine(fixture)).not.toBe(before)
  // A fresh page can show the menu button before React attaches its handler, which drops a click.
  await expect(async () => expect(await buildText(other)).toContain("fixture-next")).toPass({
    timeout: 30_000,
  })

  const newVersion = page.getByRole("status").filter({ hasText: "New version, reload" })
  await expect(newVersion).toBeVisible({ timeout: 30_000 })
  await expect(messageBox(page)).toHaveValue("unsent words")
  await newVersion.getByRole("button", nav("Reload")).click()
  await expect(newVersion).toHaveCount(0, { timeout: 30_000 })
})
