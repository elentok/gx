import type { Locator, Page } from "@playwright/test"
import { expect, type Fixture, test } from "./fixture"

// The gateway period card in the Spend section over a real server: one fixture start per shape,
// the real read, the URL and the layout at 390 px. What the card renders for given props lives in
// the vitest tests of webui/src/stats.

const settled = async (fx: Fixture) => {
  await expect
    .poll(async () => Boolean(JSON.parse(await fx.cli("server", "status", "--json")).migrating))
    .toBe(false)
}

const toSpend = async (page: Page, query = "") => {
  await page.evaluate((h) => (window.location.hash = h), `#/stats/spend${query}`)
  await expect(page.getByRole("heading", { name: "Spend", exact: true })).toBeVisible()
}

const card = (page: Page, title: string) =>
  page.locator("[data-mock-part$=-card]").filter({ hasText: title })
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

const COUNTED = /gx counted (at least )?\$[\d,]+\.\d{2}/
const SHARE = /gx counted (at least )?\$[\d,]+\.\d{2} · (at least |about )?\d+%/
const RANGE = /\w{3} \d+, .+ to \w{3} \d+, /

type Start = (scenario: string, opts?: { shape?: string }) => Promise<Fixture>

// Each shape is its own server; start opens the page on it.
const open = async (page: Page, start: Start, shape: string, query = "") => {
  await settled(await start("spend-limit", { shape }))
  await toSpend(page, query)
}

test("263. Spend gateway: card, head, share and phone", async ({ page, start }) => {
  await test.step("monthly card: title, start and end, bar size, head and share", async () => {
    await open(page, start, "gateway-monthly")
    const c = card(page, "Claude · monthly gateway period")
    await expect(c).toBeVisible()
    await expect(c).toContainText("Daily")
    await expect(c).toContainText(RANGE)
    await expect(c).toContainText(/\$[\d,]+\.\d{2} of \$[\d,]+\.\d{2}/)
    await expect(c).toContainText(COUNTED)
  })

  await test.step("daily card: 15-minute bars", async () => {
    await open(page, start, "gateway-daily")
    const c = card(page, "Claude · daily gateway period")
    await expect(c).toContainText("15-minute")
    await expect(c).toContainText("$5.00 of $10.00 at ")
    await expect(c).toContainText(RANGE)
  })

  await test.step("weekly card with an early reset", async () => {
    await open(page, start, "gateway-early-reset")
    const c = card(page, "Claude · weekly gateway period")
    await expect(c).toContainText("$20.00 of $50.00 at ")
    await expect(c).toContainText("Hourly")
    await expect(c).toContainText(RANGE)
    await expect(c).toContainText("since early reset")
    await expect(c).toContainText("Reset early")
  })

  await test.step("non-dollar currency: own symbol, no share", async () => {
    await open(page, start, "gateway-euro")
    const c = card(page, "Claude · daily gateway period")
    await expect(c).toContainText("€5.00 of €10.00")
    await expect(c).toContainText(COUNTED)
    await expect(c).not.toContainText(SHARE)
  })

  await test.step("gateway amount 0: no share", async () => {
    await open(page, start, "gateway-used-zero")
    const c = card(page, "Claude · weekly gateway period")
    await expect(c).toContainText("$0.00 of $50.00")
    await expect(c).toContainText(COUNTED)
    await expect(c).not.toContainText(SHARE)
  })

  await test.step("past its reset with no new reading", async () => {
    await open(page, start, "gateway-past-reset-no-reading")
    await expect(page.getByText("No open period yet")).toBeVisible()
  })

  // One server (Claude records plus Codex rollouts) serves the share, the picker and the phone step:
  // each start costs several seconds and the whole flow has a 60 s limit.
  await open(page, start, "gateway-codex")
  const c = card(page, "Claude · weekly gateway period")

  await test.step("Codex records are ignored", async () => {
    await expect(c).toContainText(SHARE)
    await expect(card(page, "Codex")).toHaveCount(0)
  })

  await test.step("group picker keeps the head total and share", async () => {
    const counted = (await c.textContent())?.match(SHARE)?.[0] ?? ""
    expect(counted).not.toBe("")

    await pickerButton(page).click()
    const items = page.getByRole("menuitem")
    await expect(items.first()).toBeVisible()
    const names = (await items.allTextContents()).map((n) => n.trim())
    expect(names.join(" ")).not.toContain("Outside gx")
    const group = names.find((n) => n !== "All")
    expect(group).toBeTruthy()
    await page.getByRole("menuitem", { name: group!, exact: true }).click()
    await expect(page).toHaveURL(new RegExp(`group=${group}`))
    await expect(c).toContainText(
      `Showing ${group} only. The head numbers still count every group.`,
    )
    await expect(c).toContainText(counted)
  })

  await test.step("phone at 390 px: one column, no sideways scroll", async () => {
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(c).toBeVisible()
    await noSideways(page)
    const boxes = await page
      .locator("[data-mock-part$=-card]")
      .evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().left)))
    expect(new Set(boxes).size).toBe(1)
  })
})

const STEP_URL = /step=[\w-]+(@|%40)\d+/
const prev = (c: Locator) => c.getByRole("button", { name: "Previous", exact: true })
const next = (c: Locator) => c.getByRole("button", { name: "Next", exact: true })
const current = (c: Locator) => c.getByRole("button", { name: "Current", exact: true })
const gatewayCards = (page: Page) => card(page, "gateway period")

// The browser side of stepping and the no-card shapes: the URL step, the reload and the disabled
// buttons. Gaps, the 31st, DST months and the monthly to weekly switch are vitest and Go tests.
test("264. Spend gateway: previous periods and no card", async ({ page, start }) => {
  await test.step("Previous, reload, Next and Current on a past period", async () => {
    await open(page, start, "gateway-monthly-past")
    const c = card(page, "Claude · monthly gateway period")
    await expect(next(c)).toBeDisabled()
    await expect(current(c)).toBeDisabled()
    await expect(c).not.toContainText("No limit readings yet")
    await prev(c).click()
    await expect(page).toHaveURL(STEP_URL)
    await expect(next(c)).toBeEnabled()
    const url = page.url()
    await page.reload()
    await expect(page).toHaveURL(url)
    await expect(next(c)).toBeEnabled()
    await next(c).click()
    await expect(next(c)).toBeDisabled()
    await prev(c).click()
    await current(c).click()
    await expect(page).not.toHaveURL(STEP_URL)
    await expect(current(c)).toBeDisabled()
  })

  await test.step("a cut-short period shows the early reset", async () => {
    await open(page, start, "gateway-monthly-cut-short")
    const c = card(page, "Claude · monthly gateway period")
    const startOf = async () =>
      ((await c.textContent())?.match(/bars · (.+?) to (.+?)\$/) ?? []).slice(1)
    const [currentStart] = await startOf()
    await prev(c).click()
    await expect(page).toHaveURL(STEP_URL)
    // The cut-short period ends where the current one starts, not a month after its own start.
    await expect.poll(async () => (await startOf())[1]).toBe(currentStart)
  })

  await test.step("a single reading and no earlier spend: Previous is off", async () => {
    await open(page, start, "gateway-monthly-before-first-sample")
    const c = card(page, "Claude · monthly gateway period")
    await expect(c).toContainText(/\$[\d,]+\.\d{2} of \$[\d,]+\.\d{2}/)
    await expect(prev(c)).toBeDisabled()
  })

  for (const shape of ["gateway-no-limit", "gateway-period-no-reset", "gateway-reset-no-period"]) {
    await test.step(`${shape}: no gateway card`, async () => {
      await open(page, start, shape)
      await expect(gatewayCards(page)).toHaveCount(0)
      await expect(page.getByRole("heading", { name: "Spend", exact: true })).toBeVisible()
      await expect(page.getByText("No limit readings yet for Claude.")).toBeVisible()
    })
  }
})
