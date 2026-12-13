import type { Page } from "@playwright/test"
import { expect, nav, test } from "./fixture"
import { limitRow, openLimitsPanel } from "./limitsKit"

// The spend history over a real server and browser: the popup chip, the two Stats cards and the edge shapes.
// What each card renders for given numbers lives in vitest and the Go tests.

const FORECAST = /Runs out ~[A-Z][a-z]{2}, [A-Z][a-z]{2} \d{1,2}, before the reset/
const NO_FORECAST = /Runs out|% at reset|Forecast needs/
const MONEY = /\$[\d,]+\.\d{2}/

const dailyCard = (page: Page) => page.locator("[data-mock-part=spend-daily-card]")
const periodCard = (page: Page) => page.locator("[data-mock-part=spend-period-card]")
const burnCard = (page: Page, title: RegExp) =>
  page.getByRole("region", nav("Cost and effort")).locator("[data-tone]").filter({ hasText: title })

const toStats = async (page: Page, hash = "#/stats/cost") => {
  await page.evaluate((h) => (window.location.hash = h), hash)
}

test("250. Spend history: popup, Stats and edge shapes", async ({ page, start }) => {
  await start("spend-limit", { shape: "history" })

  const panel = await openLimitsPanel(page)
  const row = limitRow(panel, "Spend limit")
  await expect(row).toContainText("▼ $8.33 vs $21.00")
  await expect(row).toContainText("today so far")
  await expect(row).toContainText(FORECAST)
  await page.keyboard.press("Escape")

  await toStats(page)
  const daily = dailyCard(page)
  const period = periodCard(page)
  await expect(daily).toContainText("Claude spend")
  await expect(daily).toContainText(MONEY)
  await expect(daily).toContainText(/\/day/)
  await expect(daily).toContainText("7-day average: $10.09 a day")
  await expect(daily).toContainText(FORECAST)
  await expect(period).toContainText("Claude spend limit")
  await expect(period).toContainText("$215.13")
  await expect(period).toContainText("of $250.00 this month")
  await expect(period).toContainText(FORECAST)
  await expect(period.locator("[data-part=limit]")).toHaveCount(1)
  await expect(period.locator("[data-part=forecast]")).toHaveCount(1)

  const pinned = page.getByRole("region", nav("Pinned"))
  await period.getByRole("button", { name: "Pin Claude spend limit" }).click()
  await toStats(page, "#/stats/pinned")
  await expect(pinned.locator("[data-mock-part=spend-period-card]")).toBeVisible()
  await pinned.getByRole("button", { name: "Unpin Claude spend limit" }).click()
  await toStats(page)
  await expect(pinned).toHaveCount(0)
  await expect(page.getByRole("region", nav("Cost and effort")).locator(period)).toBeVisible()

  await page.getByRole("combobox", nav("Range")).selectOption("30")
  await expect(daily.locator("[data-hit]")).toHaveCount(30)

  await page.getByRole("combobox", nav("Project")).selectOption("demo")
  await expect(daily).toContainText("All projects")
  await expect(period).toContainText("All projects")
  await expect(daily).toContainText("7-day average: $10.09 a day")
  await expect(period).toContainText("$215.13")

  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByRole("button", nav("Show sidebar"))).toBeVisible()
  await expect(daily).toBeVisible()
  await expect
    .poll(() =>
      page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      ),
    )
    .toBeLessThanOrEqual(0)

  await start("spend-limit", { shape: "no-period" })
  const noPeriodPanel = await openLimitsPanel(page)
  const noPeriodRow = limitRow(noPeriodPanel, "Spend limit")
  await expect(noPeriodRow).toContainText("of $250.00")
  await expect(noPeriodRow).not.toContainText(/this month|resets/i)
  await expect(noPeriodRow).not.toContainText(NO_FORECAST)
  await page.keyboard.press("Escape")
  await toStats(page)
  await expect(periodCard(page)).toContainText("Claude spend limit")
  await expect(periodCard(page)).toContainText("of $250.00")
  await expect(periodCard(page)).not.toContainText(/this month|resets/i)
  await expect(periodCard(page)).not.toContainText(NO_FORECAST)
  await expect(periodCard(page).locator("[data-part=forecast]")).toHaveCount(0)

  await start("spend-limit", { shape: "no-limit" })
  await toStats(page)
  await expect(burnCard(page, /^Claude weekly burn/)).toBeVisible()
  await expect(burnCard(page, /^Claude 5-hour burn/)).toBeVisible()
  await expect(dailyCard(page)).toHaveCount(0)
  await expect(periodCard(page)).toHaveCount(0)
})
