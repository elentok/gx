import { cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import type { SpendForecast, SpendLimit, StatsSpend, StatsSpendDay } from "../generated/server"
import { dayAxis } from "../ui/day-chart/dayAxis"
import { renderThemed } from "../ui/render"
import { StatCard } from "../ui/stat-card/StatCard"
import { SpendLimitCard, spendCards } from "./SpendCards"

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

const sec = (y: number, m: number, d: number, h = 0) => new Date(y, m - 1, d, h).getTime() / 1000
const DEC1 = sec(2026, 12, 1)
const JAN1 = sec(2027, 1, 1)
const NOW = sec(2026, 12, 11)

const limitOf = (over: Partial<SpendLimit> = {}): SpendLimit => ({
  used: 100,
  limit: 250,
  symbol: "$",
  percent: 40,
  period: "monthly",
  resets_at: JAN1,
  received_at: NOW,
  period_key: 1,
  ...over,
})

const periodSpend = (over: Partial<StatsSpend> = {}): StatsSpend =>
  spendOf({
    limit: limitOf(),
    samples: [
      { received_at: sec(2026, 12, 6), used: 60 },
      { received_at: sec(2026, 12, 11), used: 100 },
    ],
    axis_start: DEC1,
    axis_end: JAN1,
    ...over,
  })

const renderLimit = (spend: StatsSpend, project = "", now = NOW) =>
  renderThemed(<SpendLimitCard spend={spend} project={project} now={now} />)

const limitCard = () => screen.getByText("Claude spend limit").closest("[data-tone]")!
const part = (name: string) => limitCard().querySelector(`[data-part="${name}"]`)
const parts = (name: string) => [...limitCard().querySelectorAll(`[data-part="${name}"]`)]
const pct = (at: number, start = DEC1, end = JAN1) => `${((at - start) / (end - start)) * 100}%`

test.each([
  ["monthly", "of $250.00 this month"],
  ["weekly", "of $250.00 this week"],
  ["daily", "of $250.00 today"],
  [undefined, "of $250.00"],
] as const)("headline for period %s", (period, text) => {
  renderLimit(periodSpend({ limit: limitOf({ period }) }))
  expect(part("headline")?.textContent).toBe("$100.00")
  expect(limitCard().textContent).toContain(text)
  if (!period) expect(limitCard().textContent).not.toMatch(/of \$250\.00 (this|today)/)
})

test("axis runs from the server start to the reset with three labels", () => {
  renderLimit(periodSpend())
  const text = limitCard().textContent ?? ""
  expect(text).toContain("Dec 1")
  expect(text).toContain("limit $250.00")
  expect(text).toContain("resets Jan 1")
})

test("a monthly reset on Mar 31 starts the axis on the last day of February", () => {
  const mar31 = sec(2027, 3, 31)
  renderLimit(periodSpend({ axis_start: sec(2027, 2, 28), axis_end: mar31 }))
  expect(limitCard().textContent).toContain("Feb 28")
  expect(limitCard().textContent).toContain("resets Mar 31")
})

test("with no period or reset time the axis runs from the first sample to now, with no dashed line", () => {
  const first = sec(2026, 12, 6)
  renderLimit(
    periodSpend({
      limit: limitOf({ period: undefined, resets_at: undefined }),
      axis_start: first,
      axis_end: undefined,
      forecast: forecast({ at_reset: 120, runs_out_at: sec(2026, 12, 20) }),
    }),
  )
  expect(limitCard().textContent).toContain("Dec 6")
  expect(limitCard().textContent).not.toContain("resets")
  expect(part("forecast")).toBeNull()
  // The spent line goes from the left edge (first sample) to the right edge (now).
  const seg = part("spent")!
  expect(seg.getAttribute("x1")).toBe("0%")
  expect(seg.getAttribute("x2")).toBe("100%")
})

test("the spent line starts at the first sample, not at zero", () => {
  renderLimit(periodSpend())
  const segs = parts("spent")
  expect(segs).toHaveLength(1)
  expect(segs[0].getAttribute("x1")).toBe(pct(sec(2026, 12, 6)))
  expect(Number(segs[0].getAttribute("y1"))).toBeLessThan(109)
})

test("a single sample is a dot with no line", () => {
  renderLimit(periodSpend({ samples: [{ received_at: sec(2026, 12, 6), used: 60 }] }))
  expect(parts("spent")).toHaveLength(0)
  expect(part("dot")?.getAttribute("cx")).toBe(pct(sec(2026, 12, 6)))
})

test("the limit line sits at the current limit and a used amount above it stays inside", () => {
  renderLimit(
    periodSpend({
      limit: limitOf({ used: 300 }),
      samples: [
        { received_at: sec(2026, 12, 6), used: 60 },
        { received_at: sec(2026, 12, 11), used: 300 },
      ],
    }),
  )
  const limitY = Number(part("limit")?.getAttribute("y1"))
  const dotY = Number(part("dot")?.getAttribute("cy"))
  expect(dotY).toBeGreaterThan(0)
  expect(dotY).toBeLessThan(limitY)
})

test("the dashed line starts at the last sample and ends on the limit line at the run-out time", () => {
  const out = sec(2026, 12, 20)
  renderLimit(periodSpend({ forecast: forecast({ at_reset: 130, runs_out_at: out }) }))
  const dash = part("forecast")!
  expect(dash.getAttribute("x1")).toBe(pct(sec(2026, 12, 11)))
  expect(dash.getAttribute("x2")).toBe(pct(out))
  expect(dash.getAttribute("y2")).toBe(part("limit")?.getAttribute("y1"))
  expect(part("forecast-text")?.textContent).toContain("Runs out")
})

test("the dashed line ends at the reset at the forecast value", () => {
  renderLimit(periodSpend({ forecast: forecast({ at_reset: 72 }) }))
  const dash = part("forecast")!
  expect(dash.getAttribute("x2")).toBe("100%")
  expect(Number(dash.getAttribute("y2"))).toBeGreaterThan(Number(part("limit")?.getAttribute("y1")))
  expect(part("forecast-text")?.textContent).toBe("~72% at reset")
})

test("no dashed line with no forecast or when it needs data", () => {
  renderLimit(periodSpend())
  expect(part("forecast")).toBeNull()
  cleanup()
  renderLimit(periodSpend({ forecast: forecast({ status: "needs_data" }) }))
  expect(part("forecast")).toBeNull()
  expect(part("forecast-text")?.textContent).toBe("Forecast needs 3 days of data")
})

test("past the reset time the history and axis stay, with no forecast text or dashed line", () => {
  renderLimit(periodSpend({ forecast: forecast({ at_reset: 72 }) }), "", JAN1 + 60)
  expect(part("forecast")).toBeNull()
  expect(part("forecast-text")).toBeNull()
  expect(parts("spent")).toHaveLength(1)
  expect(limitCard().textContent).toContain("resets Jan 1")
})

test("no limit card without a stored Spend limit, even with samples", () => {
  const { container } = renderLimit(periodSpend({ limit: undefined }))
  expect(container.textContent).not.toContain("Claude spend limit")
})

test("under a project filter the limit card says All projects and keeps its numbers", () => {
  renderLimit(periodSpend(), "gx")
  expect(limitCard().textContent).toContain("All projects")
  expect(limitCard().textContent).toContain("The limit counts all use on your account")
  expect(part("headline")?.textContent).toBe("$100.00")
})

test("with samples and no Spend limit the card still shows", () => {
  const cards = spendCards({
    axis: dayAxis(undefined, dates),
    spend: spendOf({ limit: undefined, forecast: undefined }),
    project: "",
  })
  expect(cards.map((c) => c.title)).toEqual(["Claude spend"])
})
