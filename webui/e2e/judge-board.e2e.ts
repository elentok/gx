import { expect, landed, test } from "./fixture"
import type { Page } from "@playwright/test"
import { detail, results } from "./judgeHelpers"
import { frameButton } from "./sidebarKit"

// The Follow-ups board over the `judge` scenario's `board` shape. Layout and live updates from the
// CLI need a real server and browser; the single components are pinned by vitest and Go tests.

const goto = async (page: Page, hash: string, url: RegExp, heading: string) => {
  await page.evaluate((h) => (window.location.hash = h), hash)
  await landed(page, url, heading)
}

const readyEpic = (page: Page) => page.locator('[data-mock-part="ready-epic"]')

const group = (page: Page, name: string) => page.getByRole("region", { name })
const rows = (page: Page, name: string) => group(page, name).getByRole("button")
const part = (page: Page, name: string) => detail(page).locator(`[data-mock-part="${name}"]`)

const WEB_PERF_ROW = "Retry on a Schedule run does nothing"
const NORMAL_ROW = "Sidebar swipe fights the diff page scroll"
const ASKING_ROW = "Stats page counts cancelled tickets in the cost"
const FAILED_ROW = "Archive page loses its filter on Back"
const JUDGING_ROW = "Question card loses its note after a reconnect"
const RESULT_ROW = "Toast covers the Send button on a phone"

// The row's second line: the tag stands before the project.
const TAGGED = /Urgent\s*gx · /

const select = async (page: Page, name: string, row: string) => {
  await rows(page, name).filter({ hasText: row }).click()
  await expect(detail(page)).toContainText(row)
}

async function seededUrgentLook(page: Page) {
  await expect(page.locator('[data-mock-part="header"]')).toContainText(
    "2 questions · 1 failed · 7 in progress",
  )
  await expect(page.locator('[data-mock-part="header"]')).not.toContainText(/urgent/i)
  await expect(rows(page, "Needs you")).toHaveCount(2)
  await expect(rows(page, "Failed")).toHaveCount(1)
  await expect(rows(page, "Judging")).toHaveCount(2)
  await expect(rows(page, "Waiting")).toContainText([
    TAGGED,
    TAGGED,
    TAGGED,
    "Sidebar swipe",
    "Disk strip",
  ])
  await expect(rows(page, "Waiting").first()).toContainText(WEB_PERF_ROW)
  await expect(rows(page, "Waiting").first()).toContainText("waits for gx:web-perf")
  await expect(rows(page, "Needs you").filter({ hasText: "A Waiting epic" })).toContainText(TAGGED)
  await expect(rows(page, "Failed")).toContainText(TAGGED)
  await expect(rows(page, "Judging").filter({ hasText: JUDGING_ROW })).toContainText(TAGGED)
  await expect(rows(page, "Judging").filter({ hasText: "Backup script" })).toContainText(
    /Urgent\s*dotfiles · /,
  )
  await expect(results(page)).not.toContainText("Urgent")

  await select(page, "Judging", JUDGING_ROW)
  await expect(part(page, "detail-urgent-tag")).toBeVisible()
  await expect(part(page, "urgent-button")).toHaveCount(0)
  await select(page, "Results", RESULT_ROW)
  await expect(part(page, "urgent-button")).toHaveCount(0)
}

async function toggleUrgent(page: Page) {
  const button = part(page, "urgent-button")
  const first = rows(page, "Waiting").first()

  // The agent's mark.
  await select(page, "Waiting", WEB_PERF_ROW)
  await expect(detail(page)).toContainText(/Waiting\s*Urgent\s*gx · /)
  await expect(detail(page)).toContainText("Waits for gx:web-perf")
  await expect(part(page, "mark-line")).toContainText("Marked urgent by the filing agent")
  await expect(part(page, "mark-line")).toContainText(
    "A failed Schedule run cannot be started again in any other way.",
  )
  await expect(button).toHaveText("Remove urgent")
  await button.click()
  await expect(button).toHaveText("Mark urgent")
  await expect(part(page, "detail-urgent-tag")).toHaveCount(0)
  await expect(part(page, "mark-line")).toHaveCount(0)
  await expect(first).not.toContainText(WEB_PERF_ROW)
  await expect(rows(page, "Waiting").filter({ hasText: WEB_PERF_ROW })).not.toContainText("Urgent")
  await expect(detail(page).getByRole("alert")).toHaveCount(0)

  // The Person's mark, then removed and set again.
  await select(page, "Waiting", NORMAL_ROW)
  await button.click()
  await expect(button).toHaveText("Remove urgent")
  await expect(detail(page)).toContainText(/Waiting\s*Urgent\s*gx · /)
  await expect(part(page, "mark-line")).toHaveText("Marked urgent by you")
  await expect(first).toContainText(NORMAL_ROW)
  await expect(first).toContainText(TAGGED)
  await button.click()
  await expect(button).toHaveText("Mark urgent")
  await expect(first).not.toContainText(NORMAL_ROW)
  await button.click()
  await expect(button).toHaveText("Remove urgent")
  await expect(first).toContainText(NORMAL_ROW)
}

async function urgentButtonPlace(page: Page) {
  await select(page, "Needs you", ASKING_ROW)
  await expect(part(page, "urgent-button")).toHaveText("Mark urgent")
  await expect(detail(page).locator('[data-mock-part="urgent-button"] + a')).toHaveText(
    "Open follow-up",
  )
  const send = await detail(page).getByRole("button", { name: "Send answer" }).boundingBox()
  const mark = await part(page, "urgent-button").boundingBox()
  expect(mark!.y).toBeGreaterThan(send!.y)

  await select(page, "Failed", FAILED_ROW)
  await expect(
    detail(page).locator('button:text-is("Retry") + [data-mock-part="urgent-button"]'),
  ).toHaveText("Remove urgent")
}

async function urgentOnPhone(page: Page) {
  const wide = page.viewportSize()!
  await page.setViewportSize({ width: 390, height: 844 })
  await goto(page, "#/follow-ups", /\/follow-ups/, "Follow-ups")
  const row = rows(page, "Waiting").filter({ hasText: NORMAL_ROW })
  await expect(row).toContainText(TAGGED)
  await row.click()
  await expect(part(page, "detail-urgent-tag")).toBeVisible()
  await expect(part(page, "mark-line")).toHaveText("Marked urgent by you")
  const line = await part(page, "mark-line").boundingBox()
  const button = await part(page, "urgent-button").boundingBox()
  expect(button!.y).toBeGreaterThanOrEqual(line!.y + line!.height)
  await page.getByRole("button", { name: "‹ All follow-ups" }).click()
  await expect(row).toBeVisible()
  await expect(detail(page)).toHaveCount(0)
  await page.setViewportSize(wide)
}

// Both Judge slots are held, so a reopened follow-up stays in Waiting.
async function reopenOffersMark(page: Page) {
  await select(page, "Results", RESULT_ROW)
  await detail(page).getByRole("button", { name: "Reopen" }).click()
  await page.getByRole("dialog").getByRole("button", { name: "Reopen" }).click()
  await expect(rows(page, "Waiting").filter({ hasText: RESULT_ROW })).toBeVisible()
  await expect(detail(page)).toContainText(RESULT_ROW)
  await expect(part(page, "urgent-button")).toHaveText("Mark urgent")
}

// Unique fact: the 46 px judge row frame, the badge colour compare and the live CLI changes.
test("273. Judge board: sidebar, Epics and One-offs", async ({ page, start }) => {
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

  // A second project's Ready epic raises the total live, and 60 more results hit the page cap.
  await goto(page, "#/follow-ups", /\/follow-ups/, "Follow-ups")
  await expect(readyEpic(page)).toHaveText("Ready epic · 6")
  await expect(judgeRows.filter({ hasText: /urgent/i })).toHaveCount(0)
  await seededUrgentLook(page)
  await toggleUrgent(page)
  await urgentButtonPlace(page)
  await urgentOnPhone(page)
  await reopenOffersMark(page)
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
