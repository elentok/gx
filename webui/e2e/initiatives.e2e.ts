import type { Page } from "@playwright/test"
import { sessions } from "./agentsKit"
import { card, epicsButton, expect, section, test, type Fixture } from "./fixture"
import { goto } from "./sidebarKit"

// Titled "N. " flat (no describe) so `gx brief playwright` can filter by number.
// Render details (wording, colours, empty states) are pinned in InitiativePage.test.tsx and InitiativesPage.test.tsx;
// these flows only add the server payload, the CLI agreeing with the page, and navigation across pages.

const ADDRESS = "demo:ship-sync"

type CliSlice = { address: string; exists: boolean; archived: boolean; retro?: unknown }
type CliMilestone = { number: number; slug: string; state: string; slices: CliSlice[] }
type CliPage = { state: string; milestones: CliMilestone[] }

const region = (page: Page, name: string) => page.getByRole("region", { name, exact: true })

async function cliPage(fixture: Fixture, address: string): Promise<CliPage> {
  return JSON.parse(await fixture.cli("server", "initiative", address, "--json"))
}

/** The Initiative page is one centred column about 860px wide at 1280px (read in one poll, like flow 24). */
async function expectOneColumn(page: Page) {
  const column = region(page, "Milestones")
  await expect
    .poll(async () => {
      const box = await column.boundingBox()
      return box ? Math.round(box.width) : 0
    })
    .toBeGreaterThan(780)
  await expect
    .poll(async () => {
      const box = await column.boundingBox()
      return box ? Math.round(box.width) : 0
    })
    .toBeLessThanOrEqual(880)
}

/** The page's pill and the Milestone pills equal what the CLI read verb prints for the same server. */
async function expectPageMatchesCli(page: Page, fixture: Fixture, address: string, pill: string) {
  const cli = await cliPage(fixture, address)
  await expect(page.getByText(pill, { exact: true }).first()).toBeVisible()
  expect(cli.state).toBe(pill.toLowerCase())
  const milestones = region(page, "Milestones")
  for (const m of cli.milestones) {
    await expect(milestones.getByText(`${m.number}. `).first()).toBeVisible()
    await expect(milestones.getByText(m.state, { exact: true }).first()).toBeVisible()
  }
  return cli
}

test("210. Initiatives journey", async ({ page, start }) => {
  const fixture = await start("initiative-list")

  // Nav: the Epics menu opens Initiatives with no reload.
  await epicsButton(page).click()
  await page.getByRole("menuitem", { name: "Initiatives", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives$/)

  // List: Active and Stopped rows, no button, and the CLI list agrees.
  await expect(page.getByRole("heading", { name: "Initiatives", level: 1 })).toBeVisible()
  const project = region(page, "demo")
  const active = project
    .getByRole("row")
    .filter({ has: page.getByRole("link", { name: "ship-sync", exact: true }) })
  const stopped = project
    .getByRole("row")
    .filter({ has: page.getByRole("link", { name: "stopped-sync", exact: true }) })
  await expect(active).toContainText("Active")
  await expect(active).toContainText("1 of 3 done")
  await expect(active).toContainText("Milestone 2: retry (designing)")
  await expect(stopped).toContainText("Stopped")
  await expect(stopped).toContainText("Stopped at Milestone 1 gate")
  await expect(page.getByRole("button", { name: /start/i })).toHaveCount(0)
  const list = await fixture.cli("server", "initiatives")
  expect(list).toContain("demo:ship-sync\tactive\t1 of 3 done")
  expect(list).toContain("demo:stopped-sync\tstopped at Milestone 1 gate\t1 of 3 done")

  // Gated Active page, reached from its row; back returns to the list.
  await page.getByRole("link", { name: "ship-sync", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives\/demo:ship-sync$/)
  await expect(page.getByRole("heading", { name: "ship-sync", level: 1 })).toBeVisible()
  const gated = await expectPageMatchesCli(page, fixture, ADDRESS, "Active")
  expect(gated.milestones.map((m) => m.state)).toEqual(["gated", "designing", "sketch"])
  await expectOneColumn(page)
  const milestones = region(page, "Milestones")
  await expect(milestones.getByRole("link", { name: "Design: sync-core" })).toBeVisible()
  await expect(milestones.getByRole("link", { name: "Impl epic: sync-core-impl" })).toBeVisible()
  await expect(milestones.getByRole("link", { name: "Design: sync-retry" })).toBeVisible()
  await expect(milestones.getByRole("link")).toHaveCount(3)
  await expect(region(page, "Gate notes")).toContainText("core · outcome continue")
  await page.goBack()
  await expect(page).toHaveURL(/#\/initiatives$/)

  // Stopped page, reached from its row.
  await page.getByRole("link", { name: "stopped-sync", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives\/demo:stopped-sync$/)
  const stoppedPage = await expectPageMatchesCli(page, fixture, "demo:stopped-sync", "Stopped")
  expect(stoppedPage.milestones.map((m) => m.state)).toEqual(["gated", "sketch", "sketch"])
  await expectOneColumn(page)
  await expect(region(page, "Gate notes")).toContainText("outcome stop")
  await expect(region(page, "Deferred")).toContainText("dropped")

  // Finished page on a fresh server (no nav needed: the journey was checked above).
  const finished = await start("initiative-finished")
  await goto(page, `#/initiatives/${ADDRESS}`)
  await expect(page.getByRole("heading", { name: "ship-sync", level: 1 })).toBeVisible()
  const done = await expectPageMatchesCli(page, finished, ADDRESS, "Finished")
  expect(done.milestones.map((m) => m.state)).toEqual(["gated", "gated"])
  await expectOneColumn(page)
  await expect(region(page, "Deferred")).toContainText("Nothing deferred.")
  await expect(region(page, "Gate notes")).toContainText("outcome continue")
  await expect(region(page, "Gate notes")).toContainText("outcome done")

  // Unshaped page on a fresh server: Start session opens the one new session.
  const fresh = await start("initiative-fresh")
  await goto(page, `#/initiatives/${ADDRESS}`)
  const startButton = page.getByRole("button", { name: "Start session", exact: true })
  const openLink = page.getByRole("link", { name: "Open session", exact: true })
  await expect(page.getByText("Not shaped yet.")).toBeVisible()
  await startButton.click()
  await expect(page).toHaveURL(/#\/agents\/[^/]+$/)
  const started = await sessions(fresh)
  expect(started).toHaveLength(1)
  const { id } = started[0]!
  const sessionUrl = new RegExp(`#/agents/${id}$`)
  await expect(page).toHaveURL(sessionUrl)

  // While it runs, the page links to it in place of the button.
  await goto(page, `#/initiatives/${ADDRESS}`)
  await expect(openLink).toBeVisible()
  await expect(startButton).toHaveCount(0)
  await openLink.click()
  await expect(page).toHaveURL(sessionUrl)

  // A stop brings the button back on the open page.
  await goto(page, `#/initiatives/${ADDRESS}`)
  await expect(openLink).toBeVisible()
  await expect.poll(async () => (await sessions(fresh))[0]?.status.state).toBe("idle")
  await fresh.cli("agents", "stop", id)
  await expect(startButton).toBeVisible()
  await expect(openLink).toHaveCount(0)
})

test("251. Slices on the wire and the web", async ({ page, start }) => {
  const fixture = await start("initiative-two-slice")
  const address = "demo:two-trip"
  const slices = ["demo:two-impl", "demo:two-part-2"]

  // Wire: only the Design with Slices sends them, in list order; the Slices point back with slice_of.
  const cli = await cliPage(fixture, address)
  expect(cli.milestones.map((m) => m.slices.map((s) => s.address))).toEqual([[], [], [], slices])
  expect(cli.milestones[3].state).toBe("implementing")
  const detail = JSON.parse(await fixture.cli("server", "epics", "detail", "demo:two", "--json"))
  expect(detail.slices).toEqual(slices.map((a) => ({ address: a, exists: true, archived: false })))
  expect(Object.keys(detail).filter((k) => k.startsWith("impl_") || k === "slice_of")).toEqual([])
  for (const slice of slices) {
    const sliceDetail = JSON.parse(await fixture.cli("server", "epics", "detail", slice, "--json"))
    expect(sliceDetail.slice_of).toBe("demo:two")
  }
  const { epics: rows }: { epics: { address: string; slices?: string[] }[] } = JSON.parse(
    await fixture.cli("server", "epics", "--json"),
  )
  expect(rows.filter((r) => r.address === "demo:two").map((r) => r.slices)).toEqual([slices])
  expect(rows.filter((r) => slices.includes(r.address))).toEqual([])

  // Initiative page: only the Milestone with Slices links an implementation epic, the first one.
  await goto(page, `#/initiatives/${address}`)
  const milestones = region(page, "Milestones")
  await expect(milestones.getByRole("link", { name: /^Impl epic:/ })).toHaveCount(1)
  const link = milestones.getByRole("link", { name: "Impl epic: two-impl" })
  await expect(link).toHaveAttribute("href", "#/e/demo:two-impl")
  await link.click()
  await expect(page).toHaveURL(/#\/e\/demo:two-impl$/)

  // Blocker picker on a plain epic lists both Slices.
  await goto(page, "#/e/demo:plain-epic")
  await page.getByRole("button", { name: "+ Blocker", exact: true }).click()
  const picker = page.getByTestId("blocker-picker")
  await expect(picker.getByRole("button", { name: /two-impl/ })).toBeVisible()
  await expect(picker.getByRole("button", { name: /two-part-2/ })).toBeVisible()

  // Single-slot pages link only the first Slice.
  await goto(page, "#/d/demo:two")
  const designLink = page.getByRole("link", { name: "Open implementation epic →" })
  await expect(designLink).toHaveCount(1)
  await expect(designLink).toHaveAttribute("href", "#/e/demo:two-impl")
  await goto(page, "#/map/demo:two")
  const mapButton = page.getByRole("button", { name: "Open implementation epic" })
  await expect(mapButton).toHaveCount(1)
  await mapButton.click()
  await expect(page).toHaveURL(/#\/e\/demo:two-impl$/)

  // Ticket event: a ticket of the second Slice changes the open Design page with no reload.
  await goto(page, "#/d/demo:two")
  await expect(designLink).toBeVisible()
  // No visible text depends on a second-Slice ticket, so the check is that the page survives the event:
  // a window marker proves no reload, and the link still points at the first Slice.
  await page.evaluate(() => ((window as unknown as { noReload: boolean }).noReload = true))
  await fixture.cli("tickets", "set", "demo:two-part-2/01", "--status", "draft")
  await fixture.cli("tickets", "set", "demo:two-part-2/01", "--status", "open")
  await expect(designLink).toHaveAttribute("href", "#/e/demo:two-impl")
  await expect(page.getByRole("region", { name: "Progress" })).toContainText("Branch")
  expect(await page.evaluate(() => (window as unknown as { noReload?: boolean }).noReload)).toBe(
    true,
  )
})

test("211. Initiative on the Epics page", async ({ page, start }) => {
  const fixture = await start("initiative-epics-cards")
  await goto(page, "#/epics")

  // Cards: the line sits inside the Implementation and Design cards, a plain Design card has none, no Initiative card.
  const impl = card(page, "sync-core")
  await expect(impl).toContainText("Milestone 1 of")
  await expect(impl.getByRole("link", { name: "ship-sync", exact: true })).toHaveAttribute(
    "href",
    `#/initiatives/${ADDRESS}`,
  )
  await section(page, "Ready to design")
  const design = card(page, "sync-retry")
  await expect(design).toContainText("Milestone 2 of")
  await expect(design.getByRole("link", { name: "ship-sync", exact: true })).toBeVisible()
  await expect(card(page, "plain-design")).toBeVisible()
  await expect(card(page, "plain-design")).not.toContainText("Milestone")
  // The Initiative has no card of its own: its slug appears only as the two back-links.
  await expect(page.getByRole("link", { name: "ship-sync", exact: true })).toHaveCount(2)
  // The grid: the Implementation card's line is inside the card box, and the cards share a row layout.
  await expect
    .poll(async () => {
      const outer = await impl.boundingBox()
      const line = await impl.getByRole("link", { name: "ship-sync", exact: true }).boundingBox()
      return (
        !!outer && !!line && line.x >= outer.x && line.x + line.width <= outer.x + outer.width + 1
      )
    })
    .toBe(true)

  // The card's link opens the Initiative page, implementing, and the CLI agrees.
  await impl.getByRole("link", { name: "ship-sync", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives\/demo:ship-sync$/)
  const cli = await expectPageMatchesCli(page, fixture, ADDRESS, "Active")
  expect(cli.milestones[0].state).toBe("implementing")
  await expectOneColumn(page)
  await expect(region(page, "Gate notes")).toContainText("/gx-initiative demo:ship-sync")

  // The Milestone links lead to the epic and Design headers, which show the same line and lead back.
  await region(page, "Milestones").getByRole("link", { name: "Impl epic: sync-core-impl" }).click()
  await expect(page).toHaveURL(/#\/e\/demo:sync-core-impl$/)
  await expect(page.getByText("Milestone 1 of")).toBeVisible()
  await page.getByRole("link", { name: "ship-sync", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives\/demo:ship-sync$/)
  await region(page, "Milestones").getByRole("link", { name: "Design: sync-retry" }).click()
  await expect(page).toHaveURL(/#\/d\/demo:sync-retry$/)
  await expect(page.getByText("Milestone 2 of")).toBeVisible()
  await page.getByRole("link", { name: "ship-sync", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives\/demo:ship-sync$/)
})
