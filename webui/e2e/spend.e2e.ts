import type { Locator, Page } from "@playwright/test"
import { expect, type Fixture, test } from "./fixture"

// The spend fill runs at server start and the page does not refresh itself, so a page opened
// before the migration ends shows empty windows.
const settled = async (fx: Fixture) => {
  await expect
    .poll(async () => Boolean(JSON.parse(await fx.cli("server", "status", "--json")).migrating))
    .toBe(false)
}

// The Spend page over a real server and browser: the real read, the URL and reload, and the layout at 390 px.
// What each component renders for given props lives in the vitest tests of webui/src/stats.

const MONEY = /\$[\d,]+\.\d{2}/
const LIMIT_LINE = /Limit at \d+% · resets in .+ · (at least )?\$[\d,]+\.\d{2} per limit point/
const NO_CODEX_5H = "Codex has no 5-hour limit on this account, so only the weekly window shows."

const toSpend = async (page: Page, query = "") => {
  await page.evaluate((h) => (window.location.hash = h), `#/stats/spend${query}`)
  await expect(page.getByRole("heading", { name: "Spend", exact: true })).toBeVisible()
}

const card = (page: Page, title: string) =>
  page.locator("[data-mock-part$=-card]").filter({ hasText: title })
const legend = (c: Locator) => c.getByTestId("spend-legend")
const pickerButton = (page: Page) =>
  page.locator("[data-mock-part=group-filter]").getByRole("button")

const noSideways = (page: Page) =>
  expect
    .poll(() =>
      page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      ),
    )
    .toBeLessThanOrEqual(0)

test("254. Spend page: cards, bars, limit line, group picker and phone", async ({
  page,
  start,
}) => {
  await settled(await start("spend-page", { shape: "desktop", reloads: 1 }))

  await test.step("Stats section switcher opens Spend", async () => {
    await page.evaluate(() => (window.location.hash = "#/stats"))
    await page
      .getByRole("navigation", { name: "Sections", exact: true })
      .getByRole("link", { name: "Spend", exact: true })
      .click()
    await expect(page.getByRole("heading", { name: "Spend", exact: true })).toBeVisible()
  })

  const header = page.locator("[data-mock-part=header]")
  await expect(header).toContainText("Estimated dollars · all projects · times on your local clock")
  await expect(
    page
      .getByRole("navigation", { name: "Sections", exact: true })
      .getByRole("link", { name: "Spend", exact: true }),
  ).toHaveAttribute("aria-current", "page")

  const claude5h = card(page, "Claude · 5-hour window")
  const claudeWeek = card(page, "Claude · weekly window")
  const codexWeek = card(page, "Codex · weekly window")
  await test.step("cards, bars and totals", async () => {
    await expect(claude5h).toContainText("15-minute bars")
    await expect(claudeWeek).toContainText("Hourly bars")
    await expect(codexWeek).toContainText("Hourly bars")
    for (const c of [claude5h, claudeWeek, codexWeek]) {
      await expect(c).toContainText(MONEY)
      await expect(c).toContainText("estimated spend in this window")
    }
    // The 5-hour window ends at 0% after the early reset, so it has no per-point figure.
    await expect(claude5h).toContainText("Limit at 0%")
    await expect(claudeWeek).toContainText(LIMIT_LINE)
    await expect(codexWeek).toContainText(LIMIT_LINE)
    await expect(page.getByText(NO_CODEX_5H, { exact: true })).toBeVisible()
    await expect(card(page, "Codex · 5-hour window")).toHaveCount(0)
  })

  await test.step("legend groups", async () => {
    const l = legend(claudeWeek)
    await expect(l).toContainText("Design")
    await expect(l).toContainText("Judge")
    await expect(l).not.toContainText("Interactive")
    await expect(l).not.toContainText("Triage")
    await expect(legend(codexWeek)).toContainText("Outside gx")
  })

  await test.step("limit line, marks and tooltip", async () => {
    await expect(claude5h.getByTestId("spend-limit-line").first()).toBeVisible()
    await expect(claude5h.getByTestId("spend-reset-early").first()).toBeVisible()
    await expect(claude5h).toContainText("Reset early")
    await expect(claudeWeek.getByTestId("spend-gap-mark").first()).toBeAttached()
    await expect(claudeWeek).toContainText("No limit reading")
    // Slot 20 is before the no-data overlay, which covers the slots behind it at this width.
    const slot = claudeWeek.getByTestId("spend-bar-slot").nth(20)
    // The slots are 2px wide and overlap their neighbours, so the pointer lands on the one the layout decides.
    await slot.hover({ force: true })
    const tip = claudeWeek.getByRole("tooltip")
    await expect(tip).toContainText("Total $")
    await expect(tip).toContainText("Limit ")
  })

  await test.step("group picker", async () => {
    const button = pickerButton(page)
    await expect(button).toContainText("All")
    await button.click()
    const menu = page.getByRole("menu")
    await expect(menu.getByRole("menuitem", { name: "Judge", exact: true })).toHaveCount(1)
    // Escape reaches the menu only once it holds focus. Pressed earlier it is lost, the menu stays open and the
    // click that reopens the picker later closes it.
    await expect(menu).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(menu).toHaveCount(0)

    await toSpend(page, "?group=Judge")
    await expect(pickerButton(page)).toContainText("Judge")
    await expect(claudeWeek).toContainText(
      "Showing Judge only. The limit line still counts every group.",
    )

    await pickerButton(page).click()
    await page.getByRole("menuitem", { name: "Design", exact: true }).click()
    await expect(page).toHaveURL(/#\/stats\/spend\?group=Design$/)
    await expect(codexWeek).toContainText("No Design spend in this window")

    await page.reload()
    await expect(pickerButton(page)).toContainText("Design")

    await pickerButton(page).click()
    await page.getByRole("menuitem", { name: "Judge", exact: true }).click()
    await expect(page).toHaveURL(/group=Judge$/)

    await pickerButton(page).click()
    await page.getByRole("menuitem", { name: "All", exact: true }).click()
    await expect(page).not.toHaveURL(/group=/)
    await expect(pickerButton(page)).toContainText("All")
  })

  await test.step("phone at 390 px", async () => {
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(claude5h).toBeVisible()
    await expect(header).toContainText(
      "Estimated dollars · all projects · times on your local clock",
    )
    await expect(claude5h).toContainText("Reset early")
    // The phone drops "No reading" when the outage band is narrower than the text.
    await expect(claudeWeek).toBeVisible()
    await noSideways(page)
    await expect
      .poll(async () => {
        const label = await page.locator("[data-mock-part=group-filter] > p").boundingBox()
        const button = await pickerButton(page).boundingBox()
        return !!label && !!button && Math.abs(label.y - button.y) < button.height
      })
      .toBe(true)
  })
})

test("255. Spend page: Codex 5-hour window", async ({ page, start }) => {
  await settled(await start("spend-page", { shape: "codex-5h" }))
  await toSpend(page)
  const c = card(page, "Codex · 5-hour window")
  await expect(c).toContainText("15-minute bars")
  await expect(page.getByText("has no 5-hour limit on this account")).toHaveCount(0)
})

test("256. Spend page: lost 5-hour limit", async ({ page, start }) => {
  await settled(await start("spend-page", { shape: "lost-limit" }))
  await toSpend(page)
  await expect(card(page, "Codex · weekly window")).toBeVisible()
  await expect(card(page, "Codex · 5-hour window")).toHaveCount(0)
  await expect(page.getByText(NO_CODEX_5H, { exact: true })).toBeVisible()
})

test("257. Spend page: fresh machine", async ({ page, start }) => {
  await settled(await start("spend-page", { shape: "fresh-machine" }))
  await toSpend(page)
  await expect(page.getByText("No limit readings yet for Claude")).toBeVisible()
  await expect(page.getByText("No limit readings yet for Codex")).toBeVisible()
  await expect(page.locator("[data-mock-part$=-card]")).toHaveCount(0)
})

test("258. Spend page: windows not open yet", async ({ page, start }) => {
  await settled(await start("spend-page", { shape: "not-open" }))
  await toSpend(page)
  const titles = [
    "Claude · 5-hour window",
    "Claude · weekly window",
    "Codex · 5-hour window",
    "Codex · weekly window",
  ]
  for (const t of titles) {
    const c = card(page, t)
    await expect(c).toContainText("No open window yet")
    await expect(c).toContainText(/The next (5-hour|weekly) window starts with your next/)
    await expect(c.getByTestId("spend-chart")).toHaveCount(0)
    await expect(c).not.toContainText("Limit at")
    await expect(c).not.toContainText("per limit point")
    await expect(c).not.toContainText("estimated spend")
  }
  await expect(card(page, "Codex · weekly window")).toContainText("Codex message")
})

test("259. Spend page: coverage gaps", async ({ page, start }) => {
  await settled(await start("spend-page", { shape: "gaps" }))
  await toSpend(page)
  const week = card(page, "Claude · weekly window")
  await expect(week.getByTestId("spend-no-data").first()).toBeVisible()
  await expect(week).toContainText("No spend data")
  await expect(week.getByTestId("spend-partial-overlay").first()).toBeVisible()
  await expect(week).toContainText(/Spend may be incomplete on .+\./)
  await expect(week).toContainText("at least $")
  await expect(week).toContainText(/Includes .*(partial day|with no data)/)

  const fiveHour = card(page, "Codex · 5-hour window")
  // The unreadable Codex rollout makes today partial, so the window that opened before any Codex spend
  // is a lower bound of $0, not a window with no data.
  await expect(fiveHour).toContainText("at least $0.00")
  await expect(fiveHour).toContainText("Includes 1 partial day")
  await expect(fiveHour).not.toContainText("No spend data for this window")

  await toSpend(page, "?group=Judge")
  await expect(
    card(page, "Claude · weekly window").getByTestId("spend-no-data").first(),
  ).toBeVisible()
  await expect(
    card(page, "Claude · weekly window").getByTestId("spend-partial-overlay").first(),
  ).toBeVisible()
})

const STEP_URL = /step=claude-5h(@|%40)\d+/
const prev = (c: Locator) => c.getByRole("button", { name: "Previous", exact: true })
const next = (c: Locator) => c.getByRole("button", { name: "Next", exact: true })
const current = (c: Locator) => c.getByRole("button", { name: "Current", exact: true })

test("262. Spend page: previous windows", async ({ page, start }) => {
  const fx = await start("spend-page", { shape: "history", reloads: 1 })
  await settled(fx)
  // The first spend day of a limit, by the same step the Previous button takes: walking it with clicks
  // races the card's reload, and the 5-hour card has about thirty windows to cross.
  const oldest = async (id: string) => {
    let start = 0
    for (;;) {
      const args = ["server", "stats", "spend", "--json"]
      if (start) args.push("--step", `${id}@${start}`)
      const w = JSON.parse(await fx.cli(...args)).windows.find(
        (x: { limit_id: string }) => x.limit_id === id,
      )
      if (!w.has_previous) return start
      start = w.previous_start
    }
  }
  await toSpend(page)
  const five = card(page, "Claude · 5-hour window")
  const week = card(page, "Claude · weekly window")

  await test.step("the current window has Next and Current disabled", async () => {
    await expect(next(five)).toBeDisabled()
    await expect(current(five)).toBeDisabled()
    await expect(prev(five)).toBeEnabled()
    await expect(five.getByText("Now", { exact: true })).toBeVisible()
  })

  await test.step("a window cut by an early reset", async () => {
    await prev(five).click() // the window of group B
    await expect(page).toHaveURL(STEP_URL)
    await prev(five).click() // group A, cut at B's start
    await expect(five).toContainText("Reset early")
    await expect(five.getByTestId("spend-reset-early").first()).toBeVisible()
    await expect(five.getByText("Now", { exact: true })).toHaveCount(0)
    await expect(five.getByTestId("spend-after-now")).toHaveCount(0)
    await expect(five).not.toContainText("resets in")
  })

  const url = page.url()
  await test.step("a reload keeps the previous window", async () => {
    await page.reload()
    await expect(page).toHaveURL(url)
    await expect(five).toContainText("Reset early")
    await expect(next(five)).toBeEnabled()
  })

  await test.step("the group picker keeps the step", async () => {
    await pickerButton(page).click()
    await page.getByRole("menuitem", { name: "Judge", exact: true }).click()
    await expect(page).toHaveURL(/group=Judge/)
    await expect(page).toHaveURL(STEP_URL)
    await expect(five).toContainText("Reset early")
  })

  await test.step("back-to-back windows with no reading, to the first spend day", async () => {
    await toSpend(page, `?step=claude-5h@${await oldest("claude-5h")}`)
    await expect(prev(five)).toBeDisabled()
    await expect(next(five)).toBeEnabled()
    await expect(five.getByTestId("spend-no-reading")).toBeVisible()
    await expect(five).toContainText("No limit reading")
    await expect(five).not.toContainText("per limit point")
  })

  await test.step("Next and Current come back", async () => {
    await next(five).click()
    await expect(prev(five)).toBeEnabled()
    await current(five).click()
    await expect(page).not.toHaveURL(/step=/)
    await expect(next(five)).toBeDisabled()
    await expect(five.getByText("Now", { exact: true })).toBeVisible()
  })

  await test.step("the weekly card steps to its first spend day", async () => {
    await prev(week).click()
    await expect(week).toContainText(MONEY)
    await expect(week.getByText("Now", { exact: true })).toHaveCount(0)
    await expect(next(week)).toBeEnabled()
    await toSpend(page, `?step=claude-weekly@${await oldest("claude-weekly")}`)
    await expect(prev(week)).toBeDisabled()
    await expect(next(week)).toBeEnabled()
  })
})

const dayAgo = (n: number) => {
  const d = new Date()
  d.setDate(d.getDate() - n)
  const p = (x: number) => String(x).padStart(2, "0")
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}
const rangeQuery = (from: number, to: number) => `?from=${dayAgo(from)}&to=${dayAgo(to)}`

test("261. Spend page: custom range", async ({ page, start }) => {
  await settled(await start("spend-page", { shape: "range", reloads: 1 }))
  await toSpend(page)
  const claude = card(page, "Claude · custom range")
  const codex = card(page, "Codex · custom range")
  const error = page.getByTestId("spend-range-error")

  await test.step("From and To in the URL, and a reload shows the same range", async () => {
    await expect(card(page, "Claude · weekly window")).toBeVisible()
    await page.getByLabel("From", { exact: true }).fill(dayAgo(30))
    await page.getByLabel("To", { exact: true }).fill(dayAgo(0))
    await expect(page).toHaveURL(new RegExp(`from=${dayAgo(30)}.*to=${dayAgo(0)}`))
    await expect(claude).toBeVisible()
    await page.reload()
    await expect(page.getByLabel("From", { exact: true })).toHaveValue(dayAgo(30))
    await expect(page.getByLabel("To", { exact: true })).toHaveValue(dayAgo(0))
    await expect(claude).toBeVisible()
  })

  await test.step("a range ending today: Now marker, partial last bar, nothing shaded after it", async () => {
    await expect(claude.getByText("Now", { exact: true })).toBeVisible()
    await expect(claude.getByTestId("spend-after-now")).toHaveCount(0)
  })

  await test.step("gaps: no data, partial day, at least and the gap line", async () => {
    await expect(claude.getByText("Daily bars")).toBeVisible()
    await expect(claude.getByTestId("spend-no-data").first()).toBeVisible()
    await expect(claude.getByTestId("spend-partial-overlay").first()).toBeVisible()
    await expect(claude).toContainText("at least $")
    await expect(claude).toContainText(/Claude spend is missing or incomplete on \d+ of \d+ days/)
    // The range starts before the first Codex day.
    await expect(codex).toContainText("at least $")
  })

  await test.step("a range with no Codex spend", async () => {
    await toSpend(page, rangeQuery(40, 20))
    await expect(codex).toContainText("No Codex spend in this range")
  })

  await test.step("bar size follows the number of dates", async () => {
    await toSpend(page, rangeQuery(1, 1))
    await expect(claude.getByText("15-minute bars")).toBeVisible()
    await toSpend(page, rangeQuery(8, 0))
    await expect(claude.getByText("Hourly bars")).toBeVisible()
    await toSpend(page, rangeQuery(20, 0))
    await expect(claude.getByText("Daily bars")).toBeVisible()
  })

  await test.step("the group picker keeps From and To", async () => {
    await pickerButton(page).click()
    await page.getByRole("menuitem", { name: "Judge", exact: true }).click()
    await expect(page).toHaveURL(/group=Judge/)
    await expect(page).toHaveURL(new RegExp(`from=${dayAgo(20)}.*to=${dayAgo(0)}`))
    await expect(claude).toContainText("Showing Judge only")
  })

  await test.step("three inline errors draw no chart", async () => {
    for (const [query, text] of [
      [rangeQuery(100, 0), "longer than 90 days"],
      [rangeQuery(1, 3), "To is before From"],
      [`?from=${dayAgo(1)}&to=${dayAgo(-1)}`, "To is after today"],
    ]) {
      await toSpend(page, query)
      await expect(error).toContainText(text)
      await expect(page.getByTestId("spend-chart")).toHaveCount(0)
    }
  })

  await test.step("Current returns to the windows", async () => {
    await page.getByTestId("spend-range").getByRole("button", { name: "Current" }).click()
    await expect(page).not.toHaveURL(/from=|to=/)
    await expect(card(page, "Claude · weekly window")).toBeVisible()
    await expect(claude).toHaveCount(0)
  })
})
