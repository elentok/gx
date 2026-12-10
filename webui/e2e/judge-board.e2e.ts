import { expect, landed, section, test } from "./fixture"
import type { Page } from "@playwright/test"
import { detail, results } from "./judgeHelpers"
import { frameButton } from "./sidebarKit"

// The Follow-ups board over the `judge` scenario's `board` shape: the page, its Ready epic button,
// the sidebar rows, the Epics card and the One-offs list. Layout at two widths, live updates from
// the CLI and the pages that share one store need a real server and browser; the single components
// are pinned by vitest and Go tests.

const goto = async (page: Page, hash: string, url: RegExp, heading: string) => {
  await page.evaluate((h) => (window.location.hash = h), hash)
  await landed(page, url, heading)
}

const group = (page: Page, name: string) => page.getByRole("region", { name, exact: true })
const readyEpic = (page: Page) => page.locator('[data-mock-part="ready-epic"]')

test("245. Judge board: page and Ready epic button", async ({ page, start }) => {
  const fixture = await start("judge", { shape: "board" })
  await goto(page, "#/follow-ups", /\/follow-ups/, "Follow-ups")

  // Groups, header counts and a result's detail.
  await expect(page.getByText("2 questions · 1 failed · 5 in progress")).toBeVisible()
  for (const [name, count] of [
    ["Needs you", 2],
    ["Failed", 1],
    ["Judging", 2],
    ["Waiting", 3],
    ["Results", 5],
  ] as const)
    await expect(group(page, name).getByRole("button")).toHaveCount(count)
  await results(page)
    .getByRole("button", { name: /^Toast covers the Send button/ })
    .click()
  await expect(detail(page)).toContainText("Fixed in the toast layout change.")

  // The detail of the other groups. Nothing is sent or retried.
  const open = (name: string, title: RegExp) =>
    group(page, name).getByRole("button", { name: title }).click()
  const openFollowUp = detail(page).getByRole("link", { name: "Open follow-up" })
  await open("Needs you", /^Stats page counts/)
  await expect(detail(page)).toContainText("Should the Stats totals count cancelled tickets?")
  await expect(detail(page).getByRole("button", { name: "Send answer" })).toBeVisible()
  await open("Failed", /^Archive page loses/)
  await expect(detail(page)).toContainText("Seeded pause: retry-exhausted")
  await expect(detail(page).getByRole("button", { name: "Retry" })).toBeVisible()
  await open("Judging", /^Question card loses/)
  await expect(detail(page).getByRole("link", { name: "Open the judge" })).toBeVisible()
  await expect(openFollowUp).toBeVisible()
  await open("Waiting", /^Retry on a Schedule run/)
  await expect(detail(page)).toContainText("Waits for gx:web-perf")
  await expect(openFollowUp).toBeVisible()

  // One epic: the button opens it.
  await expect(readyEpic(page)).toHaveText("Ready epic · 6")
  await readyEpic(page).click()
  await landed(page, /\/e\/gx:ready-follow-ups/, "ready-follow-ups")

  // Two projects: the total, and a menu with one line per project.
  await goto(page, "#/follow-ups", /\/follow-ups/, "Follow-ups")
  await fixture.addReadyEpic("dotfiles")
  await expect(readyEpic(page)).toHaveText("Ready epic · 12")
  await readyEpic(page).click()
  await expect(page.getByRole("menuitem", { name: /^gx/ })).toHaveText(/^gx\D*6$/)
  const dotfilesLine = page.getByRole("menuitem", { name: /^dotfiles/ })
  await expect(dotfilesLine).toHaveText(/^dotfiles\D*6$/)
  await dotfilesLine.click()
  await landed(page, /\/e\/dotfiles:ready-follow-ups/, "ready-follow-ups")

  // Filtered to one project, the rows follow and the button opens that project's epic.
  await goto(page, "#/follow-ups", /\/follow-ups/, "Follow-ups")
  await page.getByRole("button", { name: "Project", exact: true }).click()
  const dotfilesBox = page
    .getByRole("dialog", { name: "Projects" })
    .getByRole("checkbox", { name: "dotfiles" })
  // Not `check()`: the box is driven by the URL, which the router applies after the click returns.
  await dotfilesBox.click()
  await expect(dotfilesBox).toBeChecked()
  await expect(page).toHaveURL(/project=dotfiles/)
  await expect(group(page, "Judging").getByRole("button")).toHaveText([/^Backup script skips/])
  await expect(group(page, "Needs you")).toHaveCount(0)
  await expect(readyEpic(page)).toHaveText("Ready epic · 6")
  await expect(readyEpic(page)).toHaveAttribute("href", /dotfiles:ready-follow-ups/)
  await dotfilesBox.click()
  await expect(dotfilesBox).not.toBeChecked()
  await expect(page).not.toHaveURL(/project=/)
  await expect(group(page, "Needs you").getByRole("button")).toHaveCount(2)
  await expect(readyEpic(page)).toHaveText("Ready epic · 12")
  await page.keyboard.press("Escape")

  // "Show 50 more" appears with more results than the page holds.
  await fixture.addResults(60)
  const more = page.getByRole("button", { name: "Show 50 more" })
  await expect(more).toBeVisible()
  await expect(results(page).getByRole("button")).toHaveCount(51)
  await more.click()
  await expect(results(page).getByRole("button")).toHaveCount(65)
  await expect(more).toHaveCount(0)

  // A phone shows the list or the detail, one at a time, and the button sits in the filter row.
  await page.setViewportSize({ width: 390, height: 800 })
  await goto(page, "#/follow-ups", /\/follow-ups/, "Follow-ups")
  await expect(
    page.locator('[data-mock-part="filters"]').locator('[data-mock-part="ready-epic"]'),
  ).toBeVisible()
  await expect(detail(page)).toHaveCount(0)
  await group(page, "Waiting").getByRole("button").first().click()
  await expect(detail(page)).toBeVisible()
  await expect(group(page, "Waiting")).toHaveCount(0)
  await page.getByRole("button", { name: "‹ All follow-ups" }).click()
  await expect(group(page, "Waiting")).toBeVisible()
  await expect(detail(page)).toHaveCount(0)
})

test("245. Judge board: sidebar, Epics and One-offs", async ({ page, start }) => {
  const fixture = await start("judge", { shape: "board" })
  await goto(page, "#/epics", /\/epics/, "Epics")
  const sidebar = page.getByRole("complementary", { name: "Sidebar" })

  // Failed and judging rows precede the queued summary.
  const judgeRows = sidebar.getByRole("link", { name: /^Judge / })
  await expect(judgeRows).toHaveText([
    /Archive page loses.*Failed·gx$/,
    /Backup script skips.*Judging·dotfiles$/,
    /Question card loses.*Judging·gx$/,
    /3 follow-ups waiting for web-perf.*Queued·gx$/,
  ])
  // Every judge row's frame is 46px high and has no menu.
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

  // The footer menu has a line per project and no Triage line.
  await footer.click()
  await expect(page.getByRole("menuitem", { name: /^gx/ })).toBeVisible()
  await expect(page.getByRole("menu").getByText("Triage")).toHaveCount(0)
  await page.keyboard.press("Escape")

  const questions = group(page, "Needs you").getByRole("button", { name: /^Stats page counts/ })
  await sidebar.getByRole("link", { name: /3 follow-ups waiting for web-perf/ }).click()
  await landed(page, /\/follow-ups\?project=gx/, "Follow-ups")
  await expect(questions).toBeVisible()
  await goto(page, "#/epics", /\/epics/, "Epics")

  // The Epics page: the follow-ups card under "Needs you" with its line and button.
  const card = page.getByRole("region", { name: "Needs you" })
  await expect(card).toContainText("2 questions · 1 failed")
  await card.getByRole("button", { name: "Follow-ups" }).click()
  await landed(page, /\/follow-ups\?project=gx/, "Follow-ups")
  await questions.click()
  await expect(detail(page).getByRole("button", { name: "Send answer" })).toBeVisible()
  await goto(page, "#/epics", /\/epics/, "Epics")
  await expect(page.getByText(/^judge-\d+$/)).toHaveCount(0)

  // Finished holds the done research one-off, and none of the done judges.
  const finished = await section(page, "Finished")
  await expect(finished.getByText("Why does the TUI redraw while idle?")).toBeVisible()
  await expect(finished.getByText(/^judge-\d+$/)).toHaveCount(0)

  // One-offs lists the judges.
  await goto(page, "#/one-offs", /\/one-offs/, "One-offs")
  await expect(page.getByText("judge-1056")).toBeVisible()
  await expect(page.getByText("judge-2001")).toBeVisible()

  // State changes last. A Fix agent is a non-judge row that puts the "Other" section on the board,
  // and it is the only row there: the held judge sessions stay in the main list as judge rows.
  await fixture.cli("agents", "fix", "gx:one-offs/04")
  const otherToggle = page.getByRole("button", { name: "Other", exact: true })
  const other = sidebar.getByRole("listitem").filter({ has: otherToggle })
  await expect(otherToggle).toBeVisible()
  if ((await otherToggle.getAttribute("aria-expanded")) === "false") await otherToggle.click()
  await expect(otherToggle).toHaveAttribute("aria-expanded", "true")
  await expect(other.getByRole("link")).toHaveText([/fix-gx_cone-offs_s04/])
  await expect(judgeRows).toHaveCount(4)

  // Closing an asking follow-up updates the count on the Epics card.
  await fixture.cli("tickets", "close", "gx:follow-ups/1052", "--reason", "fixed")
  await goto(page, "#/epics", /\/epics/, "Epics")
  await expect(page.getByText("1 question · 1 failed")).toBeVisible()
})

test("245. Judge board: empty page", async ({ page, start }) => {
  await start("judge", { shape: "empty" })
  await goto(page, "#/follow-ups", /\/follow-ups/, "Follow-ups")
  await expect(page.getByText("No follow-ups yet.")).toBeVisible()
  await expect(page.getByText("A judge starts as soon as someone files one.")).toBeVisible()
  await expect(readyEpic(page)).toHaveCount(0)
})
