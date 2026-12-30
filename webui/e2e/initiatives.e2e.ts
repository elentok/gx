import type { Page } from "@playwright/test"
import { sessions } from "./agentsKit"
import { card, epicsButton, expect, nav, section, test } from "./fixture"
import { goto, sidebarKit } from "./sidebarKit"

// Titled "N. " flat (no describe) so `gx brief playwright` can filter by number.
// Render details (wording, colours, empty states) are pinned in InitiativePage.test.tsx and InitiativesPage.test.tsx;
// the CLI agreeing with the pages and the wire are Go tests in testutil/gxfixture/initiativeflows.
// These flows keep only navigation, the Start session round trip and what changes live.

const ADDRESS = "demo:ship-sync"

const region = (page: Page, name: string) => page.getByRole("region", { name, exact: true })

test("210. Initiatives journey", async ({ page, start }) => {
  await start("initiative-list")

  // Nav: the Epics menu opens Initiatives with no reload.
  await epicsButton(page).click()
  await page.getByRole("menuitem", { name: "Initiatives", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives$/)
  await expect(page.getByRole("heading", { name: "Initiatives", level: 1 })).toBeVisible()
  await expect(page.getByRole("button", { name: /start/i })).toHaveCount(0)

  // Gated Active page, reached from its row; back returns to the list.
  await page.getByRole("link", { name: "ship-sync", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives\/demo:ship-sync$/)
  await expect(page.getByRole("heading", { name: "ship-sync", level: 1 })).toBeVisible()
  const milestones = region(page, "Milestones")
  await expect(milestones.getByRole("link", { name: "Design: sync-core" })).toBeVisible()
  await expect(
    milestones.getByRole("link", { name: "Implementation epic: sync-core-impl" }),
  ).toBeVisible()
  await expect(milestones.getByRole("link", { name: "Design: sync-retry" })).toBeVisible()
  await expect(milestones.getByRole("link")).toHaveCount(3)
  await expect(region(page, "Gate notes")).toContainText("core · outcome continue")
  await page.goBack()
  await expect(page).toHaveURL(/#\/initiatives$/)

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
  test.setTimeout(120_000) // four server starts
  const fixture = await start("initiative-two-slice")
  const noReload = () => page.evaluate(() => (window as unknown as { noReload?: boolean }).noReload)

  // Ticket event: a ticket of the second Slice changes the open Design page with no reload.
  // A Design's Slices sit behind their segment of the view switch.
  const openSlices = async (hash: string) => {
    await goto(page, hash)
    await page.getByRole("button", { name: /^Slices \(\d+\)$/ }).click()
  }
  await openSlices("#/d/demo:two")
  const twoRows = page.getByRole("list", { name: "Slices" }).getByRole("listitem")
  await expect(twoRows).toHaveCount(2)
  await expect(twoRows.nth(1)).toContainText("0/2")
  await page.evaluate(() => ((window as unknown as { noReload: boolean }).noReload = true))
  await fixture.cli("server", "tickets", "cancel", "demo:two-part-2/01")
  await expect(twoRows.nth(1)).toContainText("1/2")
  expect(await noReload()).toBe(true)

  // A six-Slice Design: no sideways scroll and a live state change.
  const big = await start("slice-pages", { shape: "list" })
  const { rowMenu, closeMenus } = sidebarKit(page)
  await openSlices("#/d/demo:big")
  const rows = page.getByRole("list", { name: "Slices" }).getByRole("listitem")
  await expect(rows).toHaveCount(6)
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 })
    await expect(rows).toHaveCount(6)
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth))
      .toBeLessThanOrEqual(0)
  }
  await page.setViewportSize({ width: 1440, height: 900 })

  await expect(rows.nth(2).getByText("queued", { exact: true })).toBeVisible()
  await page.evaluate(() => ((window as unknown as { noReload: boolean }).noReload = true))
  await big.cli("server", "queue", "remove", "demo:big-impl-3")
  await expect(rows.nth(2).getByText("waiting", { exact: true })).toBeVisible()
  expect(await noReload()).toBe(true)

  // The Slice after it greys Queue and names it, and goes live once it is queued again.
  await goto(page, "#/e/demo:big-impl-4")
  const queue = page.getByRole("button", { name: "Queue", exact: true })
  await expect(page.getByTestId("queue-reason")).toContainText("big-impl-3")
  await expect(queue).toBeDisabled()
  await page.evaluate(() => ((window as unknown as { noReload: boolean }).noReload = true))
  await big.cli("server", "queue", "add", "demo:big-impl-3")
  await expect(queue).toBeEnabled()
  await expect(page.getByTestId("queue-reason")).toHaveCount(0)
  expect(await noReload()).toBe(true)

  // A Slice two places on names the Slice before it too.
  await goto(page, "#/e/demo:big-impl-5")
  await expect(page.getByTestId("queue-reason")).toContainText("big-impl-4")
  await expect(queue).toBeDisabled()

  // A queued Slice with a later one queued greys Remove from queue and names that one,
  // then goes live when the later Slice is removed from the command line.
  await goto(page, "#/e/demo:big-impl-2")
  const remove = page.getByRole("button", { name: "Remove from queue", exact: true })
  await expect(page.getByTestId("remove-reason")).toContainText("big-impl-3")
  await expect(remove).toBeDisabled()
  await page.evaluate(() => ((window as unknown as { noReload: boolean }).noReload = true))
  await big.cli("server", "queue", "remove", "demo:big-impl-3")
  await expect(remove).toBeEnabled()
  await expect(page.getByTestId("remove-reason")).toHaveCount(0)
  expect(await noReload()).toBe(true)
  await big.cli("server", "queue", "add", "demo:big-impl-3")

  // The Design card names the queued Slice after the current one, and Hold is greyed in both menus.
  await goto(page, "#/epics")
  const bigCard = card(page, "big")
  const line = bigCard.getByTestId("queued-line")
  await expect(line.getByRole("link", { name: "big-impl-3" })).toBeVisible()
  const hold = page.getByRole("menuitem", { name: /^Hold/ })
  const expectHoldGreyed = async () => {
    await expect(hold).toHaveAttribute("aria-disabled", "true")
    await expect(hold).toContainText("big-impl-3")
    await closeMenus()
  }
  await bigCard.getByRole("button", nav("More actions")).click()
  await expectHoldGreyed()
  await rowMenu("big").click()
  await expectHoldGreyed()
  await line.getByRole("link", { name: "big-impl-3" }).click()
  await expect(page).toHaveURL(/#\/e\/demo:big-impl-3$/)

  // An epic that is not queued has no Remove from queue; the queued plain epic has it and loses it on press.
  await goto(page, "#/e/demo:big-impl-4")
  await expect(page.getByRole("link", { name: "Costs" })).toBeVisible()
  await expect(page.getByRole("button", { name: "Remove from queue" })).toHaveCount(0)
  await goto(page, "#/e/demo:fix-login")
  await page.getByRole("button", nav("Remove from queue")).click()
  await expect(page.getByRole("button", { name: "Remove from queue" })).toHaveCount(0)

  // Slice arrows: rows 1 and 2 have none; the edges and the started rows are greyed.
  await openSlices("#/d/demo:big")
  await expect(rows).toHaveCount(6)
  const move = (n: number, dir: "up" | "down") =>
    rows.nth(n - 1).getByRole("button", { name: `Move big-impl-${n} ${dir}` })
  for (const n of [1, 2]) await expect(rows.nth(n - 1).getByRole("button")).toHaveCount(0)
  await expect(move(3, "up")).toBeDisabled()
  await expect(move(6, "down")).toBeDisabled()

  // A refused move says why at its row and leaves the order alone.
  await move(4, "up").click()
  await expect(rows.nth(3).getByRole("alert")).toContainText("big-impl-3")
  await expect(rows.nth(2)).toContainText("big-impl-3")
  await expect(rows.nth(3)).toContainText("big-impl-4")

  // A needs refusal and a base refusal name both sides at the pressed row; the older reason goes.
  await move(5, "up").click()
  await expect(rows.nth(4).getByRole("alert")).toContainText("big-impl-5")
  await expect(rows.nth(4).getByRole("alert")).toContainText("big-impl-4")
  await move(6, "up").click()
  await expect(rows.nth(5).getByRole("alert")).toContainText("big-impl-6/02")
  await expect(rows.nth(5).getByRole("alert")).toContainText("big-impl-5/01")
  await expect(rows.nth(4).getByRole("alert")).toHaveCount(0)
  await expect(rows.nth(4)).toContainText("big-impl-5")
  await expect(rows.nth(5)).toContainText("big-impl-6")
  await expect(rows.nth(5).getByRole("alert")).not.toContainText("gx ")

  // Once big-impl-3 leaves the queue the same press swaps the rows with no reload.
  await big.cli("server", "queue", "remove", "demo:big-impl-3")
  await page.evaluate(() => ((window as unknown as { noReload: boolean }).noReload = true))
  await move(4, "up").click()
  await expect(rows.nth(2)).toContainText("big-impl-4")
  await expect(rows.nth(3)).toContainText("big-impl-3")
  expect(await noReload()).toBe(true)

  // A stopping epic: the Epics page keeps the card with running work, names the tickets and has no Queue button.
  const stopping = await start("slice-pages", { shape: "stopping" })
  const implementing = await section(page, "Implementing")
  const stoppingCard = card(page, "big")
  await expect(implementing.getByRole("link", { name: "big", exact: true })).toBeVisible()
  await expect(stoppingCard.getByTestId("status")).toContainText(/topping/)
  await expect(stoppingCard.getByTestId("status")).toContainText("04")
  await expect(stoppingCard.getByTestId("status")).toContainText("05")
  await expect(stoppingCard.getByRole("button", nav("Queue"))).toHaveCount(0)

  await goto(page, "#/e/demo:big-impl-2")
  const running = page.getByRole("img", { name: "Running" })
  await expect(page.getByTestId("stats-line")).toHaveText(/^Stopping/)
  const note = page.getByTestId("stopping-note")
  await expect(note).toContainText("04 Rename an item")
  await expect(note).toContainText("05 Delete an item")
  await expect(page.getByRole("button", { name: "Remove from queue" })).toHaveCount(0)
  await expect(running).toHaveCount(2)

  // Queue cancels the stop with no reload.
  await page.getByRole("button", nav("Queue")).click()
  await expect(page.getByTestId("stopping-note")).toHaveCount(0)
  await expect(page.getByTestId("stats-line")).not.toHaveText(/^Stopping/)
  await expect(page.getByRole("button", { name: "Remove from queue" })).toBeVisible()

  // Once the held tickets finish, the later ticket 06 runs.
  await stopping.release()
  await expect(running).toHaveCount(1)

  // A removed finished epic waits in Needs you, and its page offers Merge, never Queue.
  await start("slice-pages", { shape: "removed-done" })
  const needsYou = await section(page, "Needs you")
  await expect(needsYou.getByRole("link", { name: "big", exact: true })).toBeVisible()
  await expect(card(page, "big").getByTestId("pill")).toHaveCount(0)
  await goto(page, "#/e/demo:big-impl-2")
  await expect(page.getByTestId("stats-line")).toHaveText(/^Not queued/)
  await expect(page.getByRole("button", { name: "Queue" })).toHaveCount(0)
  await page.getByRole("button", nav("Merge")).click()
  await expect(page.getByTestId("stats-line")).toHaveText(/^Merged/)
  await expect(page.getByRole("button", { name: "Merge" })).toHaveCount(0)
})
