import { expect, landed, test } from "./fixture"
import type { Page } from "@playwright/test"
import { results } from "./judgeHelpers"
import { frameButton } from "./sidebarKit"

// The Follow-ups board over the `judge` scenario's `board` shape. Layout and live updates from the
// CLI need a real server and browser; the single components are pinned by vitest and Go tests.

const goto = async (page: Page, hash: string, url: RegExp, heading: string) => {
  await page.evaluate((h) => (window.location.hash = h), hash)
  await landed(page, url, heading)
}

const readyEpic = (page: Page) => page.locator('[data-mock-part="ready-epic"]')

// Unique fact: the 46 px judge row frame, the badge colour compare and the live CLI changes.
test("245. Judge board: sidebar, Epics and One-offs", async ({ page, start }) => {
  const fixture = await start("judge", { shape: "board" })
  await goto(page, "#/epics", /\/epics/, "Epics")
  const sidebar = page.getByRole("complementary", { name: "Sidebar" })
  const judgeRows = sidebar.getByRole("link", { name: /^Judge / })

  // Every judge row's frame is 46px high and has no menu. The failed follow-up has no row of its own:
  // it counts in its project's waiting row.
  await expect(judgeRows).toHaveCount(3)
  for (const link of await judgeRows.all()) {
    const frame = link.locator("xpath=..")
    expect((await frame.boundingBox())!.height).toBe(46)
    await expect(frameButton(link)).toHaveCount(0)
  }

  // The footer button's badge is not the amber one that the Epics button wears.
  const footer = page.getByRole("button", { name: /^Follow-ups · \d+ open$/ })
  const badge = footer.locator('[data-part="badge"]')
  const amberBadge = page
    .getByRole("button", { name: /^Epics · \d+ needs? you$/ })
    .locator('[data-part="badge"]')
  await expect(amberBadge).toBeVisible()
  const amber = await amberBadge.evaluate((el) => getComputedStyle(el).backgroundColor)
  await expect(badge).toBeVisible()
  await expect(badge).not.toHaveCSS("background-color", amber)

  // A second project's Ready epic raises the total live, and 60 more results hit the page cap.
  await goto(page, "#/follow-ups", /\/follow-ups/, "Follow-ups")
  await expect(readyEpic(page)).toHaveText("Ready epic · 6")
  await fixture.addReadyEpic("dotfiles")
  await expect(readyEpic(page)).toHaveText("Ready epic · 12")
  await fixture.addResults(60)
  await expect(page.getByRole("button", { name: "Show 50 more" })).toBeVisible()
  await expect(results(page).getByRole("button")).toHaveCount(51)
  await goto(page, "#/epics", /\/epics/, "Epics")

  // State changes last. A Fix agent is a non-judge row that puts the "Other" section on the board,
  // and it is the only row there: the held judge sessions stay in the main list as judge rows.
  await fixture.cli("agents", "fix", "gx:one-offs/04")
  const otherToggle = page.getByRole("button", { name: "Other", exact: true })
  const other = sidebar.getByRole("listitem").filter({ has: otherToggle })
  await expect(otherToggle).toBeVisible()
  if ((await otherToggle.getAttribute("aria-expanded")) === "false") await otherToggle.click()
  await expect(otherToggle).toHaveAttribute("aria-expanded", "true")
  await expect(other.getByRole("link")).toHaveText([/fix-gx_cone-offs_s04/])
  await expect(judgeRows).toHaveCount(3)

  // Closing an asking follow-up updates the count on the Epics card.
  await fixture.cli("tickets", "close", "gx:follow-ups/1052", "--reason", "fixed")
  await goto(page, "#/epics", /\/epics/, "Epics")
  await expect(page.getByText("1 question · 1 failed")).toBeVisible()
})
