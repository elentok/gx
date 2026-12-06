import { cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import type { SpendForecast, StatsSpend, StatsSpendDay } from "../generated/server"
import { dayAxis } from "../ui/day-chart/dayAxis"
import { renderThemed } from "../ui/render"
import { StatCard } from "../ui/stat-card/StatCard"
import { spendCards } from "./SpendCards"

afterEach(cleanup)

const dates = Array.from({ length: 8 }, (_, i) => `2026-10-${String(10 + i).padStart(2, "0")}`)
const day = (date: string, amount: number, no_data = false): StatsSpendDay => ({
  date,
  amount,
  no_data,
})

const spendOf = (over: Partial<StatsSpend> = {}): StatsSpend => ({
  has_samples: true,
  currency: "$",
  days: dates.map((d) => day(d, 10)),
  sum: 80,
  average: 10,
  week_average: 10.09,
  ...over,
})

const render = (spend: StatsSpend, project = "") =>
  renderThemed(
    <div>
      {spendCards({ axis: dayAxis(undefined, dates), spend, project }).map((c) => (
        <StatCard key={c.id} {...c} />
      ))}
    </div>,
  )

const card = () => screen.getByText("Claude spend").closest("[data-tone]")!

test("shows the range total, the daily average and the 7-day average", () => {
  render(spendOf())
  const text = card().textContent ?? ""
  expect(text).toContain("$80.00")
  expect(text).toContain("$10.00/day")
  expect(text).toContain("7-day average: $10.09 a day")
  expect(text).not.toContain("partial")
})

test("the 7-day average shows without a forecast, and hides when the server sends none", () => {
  const { unmount } = render(spendOf())
  expect(card().textContent).not.toContain("at reset")
  expect(card().textContent).toContain("7-day average")
  unmount()
  render(spendOf({ week_average: undefined }))
  expect(card().textContent).not.toContain("7-day average")
})

const forecast = (over: Partial<SpendForecast>): SpendForecast => ({
  status: "projected",
  pace: 10,
  at_reset: 0,
  ...over,
})

test.each([
  ["a projection below the limit", forecast({ at_reset: 72 }), "~72% at reset"],
  ["needs data", forecast({ status: "needs_data" }), "Forecast needs 3 days of data"],
  [
    "a run-out",
    forecast({ at_reset: 120, runs_out_at: Date.UTC(2026, 9, 25, 12) / 1000 }),
    "Runs out ~Sun, Oct 25, before the reset",
  ],
  ["no forecast", undefined, ""],
])("forecast form: %s", (_, f, text) => {
  render(spendOf({ forecast: f }))
  const t = card().textContent ?? ""
  if (text) expect(t).toContain(text)
  else expect(t).not.toMatch(/at reset|Runs out|Forecast needs/)
})

test("uses the printed currency symbol, with a code spelled out", () => {
  render(spendOf({ currency: "€" }))
  expect(card().textContent).toContain("€80.00")
  expect(card().textContent).toContain("7-day average: €10.09 a day")
  cleanup()
  render(spendOf({ currency: "CHF" }))
  expect(card().textContent).toContain("CHF 80.00")
})

test("days before the first sample are hatched, and the card says partial and the start day", () => {
  render(
    spendOf({
      days: dates.map((d, i) => day(d, 10, i < 2)),
      sum: 60,
      average: 10,
      start_day: "2026-10-12",
    }),
  )
  const text = card().textContent ?? ""
  expect(text).toContain("partial")
  expect(text).toContain("starts Oct 12")
})

test("the tooltip shows the day's amount with the symbol", () => {
  render(spendOf({ currency: "€" }))
  const slot = card().querySelector("[data-day]") ?? card().querySelectorAll("[role]")[0]
  fireEvent.mouseEnter(slot!)
  expect(card().textContent).toContain("€10.00")
})

test("under a project filter the card is marked All projects", () => {
  render(spendOf(), "gx")
  expect(card().textContent).toContain("All projects")
  expect(card().textContent).toContain("The limit counts all use on your account")
  expect(card().textContent).toContain("$80.00")
})

test("without a project filter there is no mark", () => {
  render(spendOf())
  expect(card().textContent).not.toContain("All projects")
})

test("no card without spend data", () => {
  expect(
    spendCards({
      axis: dayAxis(undefined, dates),
      spend: spendOf({ has_samples: false, days: [], sum: 0, average: 0, currency: "" }),
      project: "",
    }),
  ).toEqual([])
})

test("with samples and no Spend limit the card still shows", () => {
  const cards = spendCards({
    axis: dayAxis(undefined, dates),
    spend: spendOf({ limit: undefined, forecast: undefined }),
    project: "",
  })
  expect(cards.map((c) => c.title)).toEqual(["Claude spend"])
})
