import type { Page } from "@playwright/test"
import { expect, sessionRows, test, type Fixture } from "./fixture"

// Flows for the migration the server runs when it starts (no flag, no command code). They run on the
// migrate-* scenarios: the real `gx server` runs on the store, and `fixture.serverCtl` kills and starts
// a bare `gx server` process the way launchd does (see testutil/gxfixture/migrate.go).

/** Waits until the handshake no longer says migrating. */
const migrated = (fixture: Fixture) =>
  expect
    .poll(async () => JSON.parse(await fixture.cli("server", "status", "--json")).migrating, {
      timeout: 30_000,
    })
    .toBeFalsy()

/** The server log (server.log, which the bare process appends to across restarts). */
const serverLog = (fixture: Fixture) => fixture.cli("server", "logs")

/** Restarts the bare server and waits for its migration to end. */
const restartBare = async (fixture: Fixture) => {
  await fixture.serverCtl("kill")
  await fixture.serverCtl("start")
  await expect
    .poll(
      () =>
        fixture
          .cli("server", "status", "--json")
          .then((s) => JSON.parse(s).running)
          .catch(() => false),
      { timeout: 30_000 },
    )
    .toBe(true)
  await migrated(fixture)
}

/** The startup steps the server log holds, in order. */
const startupSteps = async (fixture: Fixture) =>
  (await serverLog(fixture))
    .split("\n")
    .map((l) => /startup step.*step=(\S+)/.exec(l)?.[1])
    .filter(Boolean)

const ready = "demo:ready-epic/01"
const stuckEpic = "demo:stuck-epic"
const mergeEpic = "demo:merge-epic"
const mergeLast = "demo:merge-epic/02"
const manual = "manual-agent"
const agentLines = (fixture: Fixture, slug: string) => sessionRows(fixture, slug)
const oldTicket = "demo/old-epic/issues/01-broken-shape.md"

test("169. Migrating state holds scheduling", async ({ start, page }) => {
  const fixture = await start("migrate-held")

  await test.step("the handshake says migrating and the page shows the line", async () => {
    expect(JSON.parse(await fixture.cli("server", "status", "--json")).migrating).toBe(true)
    await expect(page.getByText(/^Migrating tickets/)).toBeVisible()
  })

  await test.step("the server says migrating, and `gx server start` returns fast with exit 0", async () => {
    expect(await fixture.cli("server", "status")).toMatch(/migrating/i)
    const began = Date.now()
    await fixture.cli("server", "start")
    expect(Date.now() - began).toBeLessThan(10_000)
  })

  await test.step("a manual agent is not blocked by the hold", async () => {
    await fixture.cli(
      "agents",
      "create",
      "--project",
      "demo",
      "--name",
      manual,
      "--prompt",
      "hello",
    )
    await expect.poll(() => agentLines(fixture, manual), { timeout: 30_000 }).not.toHaveLength(0)
  })

  await test.step("nothing is claimed, no recovery or merge starts, and no start-up step ran", async () => {
    // "Held for a while" is proven in server/lifecycle/migrate_gate_test.go (TestMigrate_SchedulerHoldsUntilTheRunEnds);
    // here the state right after the manual agent ran is read, with no wait.
    expect(await fixture.cli("tickets", "show", ready)).not.toContain("claimed")
    expect(await fixture.cli("tickets", "show", mergeLast)).not.toContain("claimed")
    expect(await fixture.cli("tickets", "show", stuckEpic)).not.toMatch(/^02 /m)
    expect(await startupSteps(fixture)).toEqual([])
    expect(await fixture.readStoreFile(oldTicket)).not.toContain("status: paused")
  })

  await test.step("when the hold ends the line goes, each step runs once and the ticket is claimed", async () => {
    await fixture.releaseMigration()
    await expect(page.getByText(/^Migrating tickets/)).toBeHidden({
      timeout: 30_000,
    })
    await migrated(fixture)
    await expect
      .poll(() => startupSteps(fixture), { timeout: 30_000 })
      .toEqual(["finish-promotes", "first-rescan", "recover-merges", "reclaim-runs"])
    expect(await fixture.readStoreFile(oldTicket)).toContain("status: paused")
    await expect
      .poll(() => fixture.cli("tickets", "show", ready), { timeout: 30_000 })
      .toContain("claimed")
  })

  await test.step("the recovery starts, the last ticket of merge-epic is claimed and the manual agent still runs", async () => {
    await expect
      .poll(() => fixture.cli("tickets", "show", stuckEpic), { timeout: 30_000 })
      .toMatch(/^02 /m)
    await expect
      .poll(() => fixture.cli("tickets", "show", mergeLast), { timeout: 30_000 })
      .toContain("claimed")
    expect(await agentLines(fixture, manual)).not.toHaveLength(0)
  })

  await test.step("the merge starts when the held worker finishes, and the manual agent is still running", async () => {
    await fixture.release()
    await expect
      .poll(() => fixture.cli("tickets", "show", mergeEpic), { timeout: 30_000 })
      .toContain("merged")
    expect(await agentLines(fixture, manual)).not.toHaveLength(0)
  })
})

const strip = (page: Page) => page.getByRole("status").filter({ hasText: "Migration blocked" })

const brokenTicket = "broken/broken-epic/issues/90-bad.md"
const goodTicket = '---\nid: "90"\nstatus: open\ntype: implement\n---\n# Bad\n'
const brokenStrip = (page: Page) => strip(page).filter({ hasText: "broken:" })
const pidOf = (fixture: Fixture) => fixture.serverCtl("pid")

/** Makes the next start fail on a new step (applied steps are not run again) and waits for the strip. */
const breakAgain = async (fixture: Fixture, page: Page, n: number) => {
  await fixture.setInject([{ name: `e2e-fails-again-${n}`, fail: `e2e step failed again ${n}` }])
  await restartBare(fixture)
  await expect(brokenStrip(page)).toContainText(`e2e step failed again ${n}`)
  await fixture.setInject([])
}

/** Fixes the project, ends the block the way `end` says (no restart), and checks the server kept its pid. */
const endsBlock = async (name: string, page: Page, fixture: Fixture, end: () => Promise<void>) => {
  const pid = await pidOf(fixture)
  await fixture.writeStoreFile(brokenTicket, goodTicket)
  await end()
  await expect(brokenStrip(page), name).toHaveCount(0, { timeout: 30_000 })
  expect(await pidOf(fixture), `${name}: pid`).toBe(pid)
}

const migrateDir = async (page: Page) =>
  (await brokenStrip(page).locator("code").textContent())!.match(/gx tickets migrate '(.+)'/)![1]

// Covers 170 (rescan after the migration), 174 (Retry button) and 176 (Fix agent route). The command
// by hand (175) and the stale record (177) are Go tests: TestMigrate_PassingRunClearsTheProjectsFailure
// and TestMigrate_StartRunsPendingStepsAndRecords. Each step ends the block, then a new failing step
// brings it back for the next one.
test("173. Failed start and Migration block", async ({ start, page }) => {
  const fixture = await start("migrate-broken")
  await migrated(fixture)

  await test.step("the failed project is rescanned after the migration (170)", async () => {
    await expect
      .poll(() => startupSteps(fixture), { timeout: 30_000 })
      .toEqual(["finish-promotes", "first-rescan", "recover-merges", "reclaim-runs"])
    expect(await fixture.cli("tickets", "show", "broken:broken-epic/01")).toContain("first")
  })

  await test.step("the server runs and the other project works", async () => {
    expect(JSON.parse(await fixture.cli("server", "status", "--json")).running).toBe(true)
    await expect
      .poll(() => fixture.cli("tickets", "show", "demo:demo-epic/01"), { timeout: 30_000 })
      .toContain("claimed")
  })

  await test.step("the broken project's ready ticket is not claimed", async () => {
    expect(await fixture.cli("tickets", "show", "broken:broken-epic/01")).not.toContain("claimed")
  })

  await test.step("the strip says Migration blocked with the error, the command and both buttons", async () => {
    await expect(brokenStrip(page)).toBeVisible()
    await expect(brokenStrip(page)).toContainText("broken: Migration blocked")
    await expect(brokenStrip(page).locator("code")).toContainText("gx tickets migrate")
    await expect(brokenStrip(page).locator("p").nth(1)).not.toBeEmpty()
    await expect(brokenStrip(page).getByRole("button", { name: "Retry migration" })).toBeVisible()
    await expect(brokenStrip(page).getByRole("button", { name: "Fix agent" })).toBeVisible()
    await expect(page.getByRole("status").getByText("Paused")).toHaveCount(0)
    await expect(page.getByRole("status").getByText("Missing trunk")).toHaveCount(0)
  })

  await test.step("the Retry migration button ends the block and the ticket is claimed (174)", async () => {
    await endsBlock("retry", page, fixture, async () => {
      await brokenStrip(page).getByRole("button", { name: "Retry migration" }).click()
    })
    await expect
      .poll(() => fixture.cli("tickets", "show", "broken:broken-epic/01"), { timeout: 30_000 })
      .toContain("claimed")
  })

  await test.step("the Fix agent route ends the block (176)", async () => {
    await breakAgain(fixture, page, 1)
    await endsBlock("fix agent", page, fixture, async () => {
      const dir = await migrateDir(page)
      await brokenStrip(page).getByRole("button", { name: "Fix agent" }).click()
      await page.getByRole("dialog").getByRole("button", { name: "Start gx agent" }).click()
      await expect(page).toHaveURL(/#\/agents\//)
      // The fake agent runs no command: run the one the session is told to run.
      await fixture.cli("tickets", "migrate", dir)
    })
  })
})
