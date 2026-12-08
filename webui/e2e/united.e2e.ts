import type { Page } from "@playwright/test"
import { sidebar } from "./agentsKit"
import { card, expect, menu, menuButton, nav, openEpics, section, test } from "./fixture"

const NEEDS_YOU = [
  "paused-epic",
  "question-epic",
  "perm-epic",
  "deadlock-epic",
  "blocked-merge-epic",
  "dirty-trunk-epic",
  "awaiting-epic",
  "design-question",
  "paused", // the one-off ticket
]

// A card's action buttons, without the round "More actions" button every card carries.
const actions = (page: Page, name: string) =>
  card(page, name).locator('button:not([aria-label="More actions"])')

const afkItem = (page: Page) => menu(page).getByRole("menuitemcheckbox", nav("AFK"))
const viModeItem = (page: Page) => menu(page).getByRole("menuitemcheckbox", nav("Vi mode"))

// Also covers 63 (card times: queue round trip), 28 (menu AFK / Vi mode over SSE, Paused chip), 29 (grid
// columns at desktop width) and 30 (Open epic on a deadlock card). Flows 15, 17, 19, 31, 32, 33, 51 and 52
// moved to vitest (routes.test, EpicCard.test, TopBar.test, EpicsPage.test, EpicPage.test).
test("16. Needs you (+63, 28, 29, 30)", async ({ page, start }) => {
  await page.setViewportSize({ width: 1400, height: 900 })
  const fixture = await start("united")
  await expect(page.getByRole("heading", { level: 2 })).toHaveCount(6)
  const titles = await page.getByRole("heading", { level: 2 }).allTextContents()
  expect(titles.map((t) => t.replace(/[▾▸\d]/g, "").trim())).toEqual([
    "Needs you",
    "Implementing",
    "Ready to queue",
    "Designing",
    "Ready to design",
    "Finished",
  ])

  // 29: two cards share a row at desktop width.
  const firstCard = await card(page, "paused-epic").boundingBox()
  const secondCard = await card(page, "question-epic").boundingBox()
  expect(secondCard!.y).toBe(firstCard!.y)
  expect(secondCard!.x).toBeGreaterThan(firstCard!.x)

  // Ready to design and Finished start collapsed.
  const design = page.getByRole("region", { name: /^Ready to design/ })
  const designHeader = design.getByRole("button", { name: /^Ready to design/ })
  const finishedHeader = page
    .getByRole("region", { name: /^Finished/ })
    .getByRole("button", { name: /^Finished/ })
  await expect(designHeader).toHaveAttribute("aria-expanded", "false")
  await expect(finishedHeader).toHaveAttribute("aria-expanded", "false")
  await designHeader.click()
  await expect(designHeader).toHaveAttribute("aria-expanded", "true")
  await expect(design.getByRole("link", { name: "draft-epic", exact: true })).toBeVisible()
  await designHeader.click()
  await expect(designHeader).toHaveAttribute("aria-expanded", "false")

  // Each title counts its cards; Finished counts the cards on screen.
  const needs = await section(page, "Needs you")
  // The permission card joins Needs you only once its held worker asks.
  await expect(needs.locator("[data-section]")).toHaveCount(NEEDS_YOU.length, { timeout: 60_000 })
  await expect(
    needs.getByRole("button", { name: new RegExp(`${NEEDS_YOU.length}$`) }),
  ).toBeVisible()
  const fin = await section(page, "Finished")
  const shown = await fin.locator("[data-section]").count()
  await expect(fin.getByRole("button", { name: new RegExp(`${shown}$`) })).toBeVisible()

  // Every Needs-you reason sits in Needs you; pills and reasons show only there.
  // A stopped Design waits on no one, so it sits in Designing with Continue.
  for (const name of NEEDS_YOU) {
    await expect(needs.getByRole("link", { name, exact: true })).toBeVisible()
    await expect(card(page, name).getByTestId("pill")).toBeVisible()
  }
  await expect(page.getByTestId("pill")).toHaveCount(NEEDS_YOU.length)
  // The One-off card has a ⋯ holding Copy ID only; the footer-button counts above exclude it.
  await card(page, "paused").getByRole("button", nav("More actions")).click()
  await expect(page.getByRole("menu", nav("More actions")).getByRole("menuitem")).toHaveText([
    "Copy ID",
  ])
  await page.keyboard.press("Escape")
  const progress = await section(page, "Designing")
  await expect(progress.getByTestId("pill")).toHaveCount(0)
  await expect(progress.getByRole("link", { name: "design-stopped", exact: true })).toBeVisible()
  await expect(actions(page, "design-stopped")).toHaveText(["Continue"])
  const queue = await section(page, "Ready to queue")
  await expect(queue.getByTestId("pill")).toHaveCount(0)

  // A click outside the title does not navigate; the title does.
  await card(page, "paused-epic").getByText("demo", { exact: true }).click()
  await expect(page).toHaveURL(/#\/epics$/)
  await card(page, "paused-epic").getByRole("link", { name: "paused-epic", exact: true }).click()
  await expect(page).toHaveURL(/#\/e\/demo:paused-epic$/)
  await openEpics(page)
  await expect(page).toHaveURL(/#\/epics$/)

  // Only merge-blocked and awaiting-merge cards offer Merge; an awaiting epic also offers Create PR.
  await expect(actions(page, "blocked-merge-epic")).toHaveText(["Merge"])
  await expect(actions(page, "awaiting-epic")).toHaveText(["Create PR", "Merge"])
  // A dirty trunk offers both ways out and names the cause, but lists no files on the card.
  const dirty = card(page, "dirty-trunk-epic")
  await expect(actions(page, "dirty-trunk-epic")).toHaveText([
    "Stash, merge and restore",
    "Merge again",
  ])
  await expect(dirty.getByTestId("pill")).toHaveText("Merge blocked")
  await expect(dirty.getByTestId("reason")).toHaveText("Trunk has local changes")
  await expect(dirty.getByTestId("merge-block-files")).toHaveCount(0)
  for (const name of ["running-epic", "queued-epic"]) {
    await expect(actions(page, name)).toHaveCount(0)
  }
  await expect(actions(page, "finished-a")).toHaveCount(0)
  const ready = await section(page, "Ready to design")
  await expect(
    ready
      .locator("[data-kind]")
      .filter({ has: page.getByRole("link", { name: "draft-epic", exact: true }) })
      .locator('button:not([aria-label="More actions"])'),
  ).toHaveCount(0)

  // The filter matches names across sections, and says so when nothing matches.
  const filter = page.getByRole("searchbox", { name: "Filter epics" })
  await filter.fill("perm-epic")
  await expect(card(page, "perm-epic")).toBeVisible()
  await expect(card(page, "paused-epic")).toHaveCount(0)
  await filter.fill("nothing-like-this")
  await expect(page.getByText("No match")).toBeVisible()
  await filter.fill("")

  // 63: a queued epic times from its latest queueing. Format logic is unit-tested (cardTime.test).
  const queuedTime = card(page, "queued-epic").getByTestId("time")
  await fixture.cli("server", "queue", "remove", "demo:queued-epic")
  await fixture.cli("server", "queue", "add", "demo:queued-epic")
  await expect(queuedTime).toHaveText("<1m")

  // A held card that would need you is in neither the Epics badge nor Needs you.
  const epicsWithCount = (n: number) => page.getByRole("button", nav(`Epics · ${n} need you`))
  await expect(epicsWithCount(NEEDS_YOU.length)).toBeVisible()
  await fixture.cli("server", "hold", "demo:paused-epic")
  await expect(epicsWithCount(NEEDS_YOU.length - 1)).toBeVisible()
  await expect(needs.locator("[data-section]")).toHaveCount(NEEDS_YOU.length - 1)
  await expect(needs.getByRole("link", { name: "paused-epic", exact: true })).toHaveCount(0)

  // 28: AFK flips over SSE, Vi mode in the browser; the footer's paused state follows `queue pause`.
  // Regex: the status button's name lists every active state.
  const paused = page.getByRole("button", { name: /Server queue is paused/ })
  await expect(paused).toHaveCount(0)
  await menuButton(page).click()
  await expect(afkItem(page)).toHaveAttribute("aria-checked", "false")
  await afkItem(page).click()
  await expect(afkItem(page)).toHaveAttribute("aria-checked", "true")
  await expect(menu(page)).toBeVisible()
  // `gx afk` with no argument flips the server state, so "afk off" shows the click turned it on.
  expect(await fixture.cli("afk")).toContain("afk off")
  await expect(afkItem(page)).toHaveAttribute("aria-checked", "false")
  await expect(viModeItem(page)).toHaveAttribute("aria-checked", "false")
  await viModeItem(page).click()
  await expect(viModeItem(page)).toHaveAttribute("aria-checked", "true")
  await viModeItem(page).click()
  await expect(viModeItem(page)).toHaveAttribute("aria-checked", "false")
  await page.keyboard.press("Escape")
  await expect(menu(page)).toHaveCount(0)
  await fixture.cli("server", "queue", "pause")
  await expect(paused).toBeVisible()

  // 30: Open epic on a deadlock card navigates to its page.
  await card(page, "deadlock-epic").getByRole("button", nav("Open epic")).click()
  await expect(page).toHaveURL(/#\/e\/demo:deadlock-epic$/)

  // PR flow: a CI-failing epic needs you with its reason; Try again starts a fix ticket against the fake gh.
  // Last step: a second start() moves the page to the new fixture's origin.
  const pr = await start("pr-flow-ci-failing")
  const prCard = card(page, "ticket-search")
  await expect(prCard.getByTestId("pill")).toHaveText("CI failing")
  await expect(prCard.getByTestId("reason")).toContainText("go-test failed 3 times")
  const tryAgain = prCard.getByRole("button", { name: "Try again" })
  await expect(tryAgain).toBeEnabled()
  await tryAgain.click()
  await expect(prCard.getByText("Fixing CI")).toBeVisible()
  await expect(prCard.getByTestId("pill")).toHaveCount(0)
  // A working Implementation is blue, not the Design purple: the card and the sidebar row run the comet on the plain
  // running arc. The sidebar word has no attempt count, the card keeps it and has no "...".
  const fixingRow = sidebar(page).getByRole("link", { name: /ticket-search/ })
  for (const ring of [
    prCard.locator("[data-kind='implementation']").first(),
    fixingRow.locator("[data-kind='implementation']"),
  ]) {
    await expect(ring).toHaveAttribute("data-tone", "running")
    await expect(ring).not.toHaveAttribute("data-arc", /.+/)
    await expect(ring.getByTestId("comet")).toBeVisible()
  }
  await expect(prCard.getByTestId("status")).toContainText(/Fixing CI \(attempt \d+ of \d+\)/)
  await expect(prCard.getByTestId("status")).not.toContainText("...")
  await expect(fixingRow).toContainText("Fixing CI")
  await expect(fixingRow).not.toContainText(/attempt|\.\.\./)
  expect(await pr.cli("server", "epics")).toContain("412")
})

test("18. Joined card", async ({ page, start }) => {
  const fixture = await start("design-joined", { hold: true })
  const joined = card(page, "design-epic")
  await expect(page.getByRole("link", { name: "design-epic", exact: true })).toHaveCount(1)
  await expect(page.getByRole("link", { name: "design-epic-impl", exact: true })).toHaveCount(0)
  await expect(joined.getByTestId("status")).toHaveText("Designing")
  await expect(joined.getByTestId("workspace")).toHaveText("Default workspace")
  await expect(joined.getByText(/%$/)).toBeVisible()
  const bare = /^(<1m|\d+[mhdw]( \d+[mhd])?)$/
  await expect(joined.getByTestId("time")).toHaveText(bare)
  await expect(joined.getByRole("link", { name: "design-epic", exact: true })).toHaveAttribute(
    "href",
    "#/e/demo:design-epic",
  )
  const offersViewMap = async () => {
    const more = joined.getByRole("button", { name: "More actions", exact: true })
    await more.click()
    await expect(page.getByRole("menuitem", { name: "View map", exact: true })).toBeVisible()
    await more.click()
    await expect(page.getByRole("menu")).toHaveCount(0)
  }
  await offersViewMap()

  await fixture.cli("tickets", "set", "demo:design-epic", "--design-step", "create-tickets")
  await expect(joined.getByTestId("status")).toHaveText(/^Creating tickets/)
  await expect(joined.getByText("…")).toBeVisible()

  await fixture.cli("tickets", "set", "demo:design-epic", "--design-step", "branch")
  await expect(joined.getByTestId("status")).toHaveText("Not started")
  await expect(joined.getByTestId("time")).toHaveText(/^created .+ ago$/)
  await fixture.cli("server", "queue", "add", "demo:design-epic-impl")
  await expect(joined.getByTestId("status")).toHaveText("Implementing...")
  await expect(joined.getByTestId("time")).toHaveText(bare)
  await expect(joined.getByText(/^\d+\/\d+$/)).toBeVisible()
  await expect(joined.getByRole("link", { name: "design-epic", exact: true })).toHaveAttribute(
    "href",
    "#/e/demo:design-epic-impl",
  )
  await offersViewMap()

  // The two epic pages link to each other.
  await joined.getByRole("link", { name: "design-epic", exact: true }).click()
  await expect(page).toHaveURL(/#\/e\/demo:design-epic-impl$/)
  await page.getByRole("button", { name: "Open design", exact: true }).click()
  await expect(page).toHaveURL(/#\/e\/demo:design-epic$/)
  await page.getByRole("button", { name: "Open implementation epic", exact: true }).click()
  await expect(page).toHaveURL(/#\/e\/demo:design-epic-impl$/)
  // A one-Slice Design has no Slice line.
  await expect(page.getByRole("button", { name: "Open design", exact: true })).toBeVisible()
  await expect(page.getByTestId("stats-line")).toBeVisible()
  await expect(page.getByTestId("slice-line")).toHaveCount(0)
})
