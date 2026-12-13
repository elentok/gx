import { cleanup, screen } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { DayCoverage, Window } from "../generated/server"
import { limitLine } from "./SpendPage"
import type { FetchSpend } from "./spend"
import {
  byContent,
  dayKey,
  renderSpend,
  spendOf as sharedSpendOf,
  spendWindow,
} from "./spend.testutil"

afterEach(() => {
  cleanup()
  sessionStorage.clear()
})

const DAY = 86_400_000
const midnight = (offset: number) => {
  const d = new Date()
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + offset).getTime()
}

// A window from yesterday's midnight to tomorrow's, so "now" is inside it.
const win = (harness: string, bar_minutes: number, over: Partial<Window> = {}): Window =>
  spendWindow({
    harness,
    limit_id: `${harness}-${bar_minutes}`,
    start: new Date(midnight(-1)).toISOString(),
    end: new Date(midnight(-1) + 2 * DAY).toISOString(),
    bar_minutes,
    outages: [
      {
        from: new Date(midnight(0)).toISOString(),
        to: new Date(midnight(0) + 3600_000).toISOString(),
      },
    ],
    ...over,
  })

const days = (yesterday: string, today: string): DayCoverage[] => [
  { day: dayKey(-1), claude: yesterday, codex: yesterday },
  { day: dayKey(0), claude: today, codex: today },
]

const spendOf = (windows: Window[], coverage: DayCoverage[], group = "") =>
  sharedSpendOf(windows, { coverage, group })

test.each([
  ["15-minute", 15],
  ["hourly", 60],
])("an unavailable day shows the No spend data band in the %s card", async (_, size) => {
  renderSpend(async () => spendOf([win("Claude", size)], days("unavailable", "observed")))
  await screen.findAllByText(/window$/)
  expect(screen.getAllByTestId("spend-no-data")).toHaveLength(1)
  expect(screen.getByText("No spend data")).toBeTruthy()
  expect(screen.queryByText("No spend data for this window")).toBeNull()
})

test("the No spend data band and the No limit reading band use different hatches", async () => {
  renderSpend(async () => spendOf([win("Claude", 15)], days("unavailable", "observed")))
  await screen.findByTestId("spend-no-data")
  const patterns = [...document.querySelectorAll("pattern")].map((p) => p.innerHTML)
  expect(new Set(patterns).size).toBe(2)
})

test("a real $0 window has no band and no overlay", async () => {
  renderSpend(async () => spendOf([win("Claude", 15, { total: 0 })], days("observed", "observed")))
  await screen.findByText("Claude · 5-hour window")
  expect(screen.queryByTestId("spend-no-data")).toBeNull()
  expect(screen.queryByTestId("spend-partial-overlay")).toBeNull()
  expect(screen.queryByText(/at least/)).toBeNull()
})

test("a partial day keeps the overlay and shows the incomplete note", async () => {
  renderSpend(async () => spendOf([win("Claude", 15)], days("observed", "partial")))
  await screen.findByTestId("spend-partial-overlay")
  expect(screen.getByText(/Spend may be incomplete on .+\./)).toBeTruthy()
  expect(screen.getByText(byContent("at least $12.50"))).toBeTruthy()
  expect(screen.getByText(/Includes 1 partial day/)).toBeTruthy()
})

test("a gap reads at least in the total, the gap line and per point; no gap reads as before", async () => {
  renderSpend(async () => spendOf([win("Claude", 15)], days("unavailable", "partial")))
  await screen.findByText(byContent("at least $12.50"))
  expect(screen.getByText(/Includes 1 partial day and 24 hours with no data/)).toBeTruthy()
  expect(screen.getByText(/· at least \$0\.31 per limit point$/)).toBeTruthy()
  cleanup()
  renderSpend(async () => spendOf([win("Claude", 15)], days("observed", "observed")))
  await screen.findByText("$12.50")
  expect(screen.queryByText(/at least/)).toBeNull()
  expect(screen.getByText(/· \$0\.31 per limit point$/)).toBeTruthy()
})

test("a window with no spend data at all shows the band and the notice", async () => {
  const w = win("Claude", 15, { start: new Date(midnight(0)).toISOString() })
  renderSpend(async () =>
    spendOf([w], [{ day: dayKey(0), claude: "unavailable", codex: "unavailable" }]),
  )
  await screen.findByText(/No spend data for this window/)
  expect(screen.getByTestId("spend-no-data")).toBeTruthy()
})

test("the marks stay under a group filter", async () => {
  renderSpend(async () => spendOf([win("Claude", 15)], days("unavailable", "partial"), "Reviews"))
  await screen.findByTestId("spend-no-data")
  expect(screen.getByTestId("spend-partial-overlay")).toBeTruthy()
  expect(screen.getByText(byContent("at least $12.50"))).toBeTruthy()
})

test.each([
  ["Claude", 15, "The next 5-hour window starts with your next message"],
  ["Claude", 60, "The next weekly window starts with your next message"],
  ["Codex", 15, "The next 5-hour window starts with your next Codex message"],
  ["Codex", 60, "The next weekly window starts with your next Codex message"],
])("a not-open %s %i-minute window shows only its line", async (harness, size, line) => {
  renderSpend(async () =>
    spendOf([win(harness, size, { open: false, bars: [], segments: [] })], []),
  )
  await screen.findByText("No open window yet")
  expect(screen.getByText(line)).toBeTruthy()
  expect(screen.queryByTestId("spend-chart")).toBeNull()
  expect(screen.queryByText(/estimated spend/)).toBeNull()
  expect(screen.queryByText(/^Limit at/)).toBeNull()
  expect(screen.queryByText(/per limit point/)).toBeNull()
})

test("the window shows with its spend once the next reading arrives", async () => {
  let open = false
  const fetchSpend: FetchSpend = async () =>
    spendOf([win("Claude", 15, { open })], days("observed", "observed"))
  const { emit } = renderSpend(fetchSpend)
  await screen.findByText("No open window yet")
  open = true
  vi.useFakeTimers({ toFake: ["Date"], now: Date.now() + 6 * 60_000 })
  emit()
  vi.useRealTimers()
  await screen.findByText("$12.50")
  expect(screen.queryByText("No open window yet")).toBeNull()
})

test("limitLine puts at least before the per-point figure", () => {
  expect(limitLine(win("Claude", 15), Date.now(), true)).toMatch(
    /· at least \$0\.31 per limit point$/,
  )
})
