import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import type { StatsCheckGroup, StatsCheckPoint } from "../generated/server"
import { clearPageCache, writePageCache } from "../pageCache"
import { chartColorVar } from "../ui/day-chart/DayChart"
import { toaster } from "../ui/toaster"
import type { Stats } from "./stats"
import { pinsOf, renderStats, statsOf } from "./StatsPage.testutil"

afterEach(() => {
  cleanup()
  clearPageCache()
  toaster.remove()
})

const point = (over: Partial<StatsCheckPoint> = {}): StatsCheckPoint => ({
  passed: 0,
  failed: 0,
  failed_tests: 0,
  ...over,
})

const group = (
  range: Partial<StatsCheckPoint> = {},
  days: Partial<StatsCheckPoint>[] = [{}, {}, {}],
): StatsCheckGroup => ({ range: point(range), days: days.map(point) })

// Every block has a counted run, so that the cards are drawn whichever block a test overrides.
const statsWith = (checks: Partial<Stats["checks"]> = {}) => {
  const ran = group({ passed: 1 })
  return statsOf({}, { checks: { changed: ran, auto: ran, full: ran, ...checks } })
}

const noRuns = () => statsWith({ changed: group(), auto: group(), full: group() })

const NOTE = /^Run time and test counts start on/

const open = async (stats: Stats, pins: string[] = [], path = "/stats/checks?range=30") => {
  renderStats(async () => stats, path, undefined, { statsPins: pinsOf(...pins) })
  return screen.findByRole("region", { name: "Checks" })
}

const card = async (block: string, title: string) => {
  const region = await screen.findByRole("region", { name: block })
  return within(region).getByText(title, { selector: "p" }).closest<HTMLElement>("[data-tone]")!
}

// A card's texts above its chart: the headline, the "partial" badge and the small line.
const texts = (el: HTMLElement) => {
  const small = el.querySelector("[role='img']")!.parentElement!.previousElementSibling!
  return {
    headline: small.previousElementSibling!.firstElementChild!.textContent,
    partial: within(el).queryByText("partial") !== null,
    small: small.textContent,
  }
}

const tooltip = (el: HTMLElement, day: number) => {
  fireEvent.mouseEnter(el.querySelector(`[data-hit='${day}']`)!)
  return within(el).getByRole("tooltip").textContent
}

const fills = (el: HTMLElement) =>
  [...el.querySelectorAll("rect[data-series]")].map((r) => r.getAttribute("fill"))

test("with no counted runs the Checks region says so and draws no card", async () => {
  const region = await open(noRuns())
  expect(region.textContent).toBe("No check runs in this range.")
  expect(screen.getByRole("combobox", { name: "Project" })).toBeTruthy()
  expect(screen.getByRole("combobox", { name: "Range" })).toBeTruthy()
})

test.each([
  ["2026-12-20T08:00:00+02:00", "2026-12-25T00:30:00+02:00", "25 Dec"],
  ["2026-09-01T08:00:00-07:00", "2026-09-03T23:30:00-07:00", "3 Sep"],
])(
  "runs from %s with run times from %s get a note above the cards",
  async (oldest_run, oldest_timed_run, day) => {
    const region = await open(statsWith({ oldest_run, oldest_timed_run }))
    const note = within(region).getByText(NOTE)
    expect(note.textContent).toBe(
      `Run time and test counts start on ${day}. Older runs have neither.`,
    )
    expect(region.firstElementChild).toBe(note)
  },
)

test.each([
  ["every run has a run time", "2026-12-25T08:00:00+02:00", "2026-12-25T08:00:00+02:00"],
  ["no run has a run time", "2026-12-20T08:00:00+02:00", undefined],
])("when %s there is no note", async (_, oldest_run, oldest_timed_run) => {
  const region = await open(statsWith({ oldest_run, oldest_timed_run }))
  expect(within(region).queryByText(NOTE)).toBeNull()
  expect(within(region).getAllByRole("region")).toHaveLength(3)
})

test("with runs the Checks region holds the three blocks and their cards, and no heading of its own", async () => {
  const region = await open(statsWith({ full: group() }))
  const blocks = within(region).getAllByRole("region")
  expect(blocks.map((b) => within(b).getByRole("heading").textContent)).toEqual([
    "Changed files",
    "Auto",
    "Full",
  ])
  expect(within(region).getAllByRole("heading")).toHaveLength(3)
  const titles = blocks.map((b) =>
    [...b.querySelectorAll("[data-mock-part]")].map((c) => c.getAttribute("data-mock-part")),
  )
  expect(titles).toEqual([
    ["checks-changed-time", "checks-changed-runs", "checks-changed-tests-failed"],
    ["checks-auto-time", "checks-auto-runs", "checks-auto-tests-failed", "checks-auto-tests-run"],
    ["checks-full-time", "checks-full-runs", "checks-full-tests-failed"],
  ])
  expect(texts(await card("Full", "Run time"))).toMatchObject({
    headline: "—",
    small: "median run",
  })
  expect(texts(await card("Full", "Runs"))).toEqual({
    headline: "0",
    partial: false,
    small: "0 failed · 0%",
  })
})

test.each([
  [59_499, "59s"],
  [59_500, "1m 0s"],
  [670_000, "11m 10s"],
  [3_600_000, "60m 0s"],
])("a median run time of %s ms reads %s", async (run_ms, text) => {
  await open(statsWith({ full: group({ run_ms }) }))
  expect(texts(await card("Full", "Run time")).headline).toBe(text)
})

test("Run time draws the daily medians in blue, headlines the range's runs and is partial", async () => {
  await open(
    statsWith({ changed: group({ run_ms: 20_000 }, [{ run_ms: 90_000 }, {}, { run_ms: 5_000 }]) }),
  )
  const el = await card("Changed files", "Run time")
  expect(texts(el)).toEqual({ headline: "20s", partial: true, small: "median run" })
  expect(fills(el)).toEqual([chartColorVar("blue"), chartColorVar("blue")])
  expect(tooltip(el, 0)).toContain("Median: 1m 30s")
})

test("Runs stacks passed and failed and gives the failed share as a whole percent", async () => {
  await open(
    statsWith({ auto: group({ passed: 2, failed: 1 }, [{ passed: 2, failed: 1 }, {}, {}]) }),
  )
  const el = await card("Auto", "Runs")
  expect(texts(el)).toEqual({ headline: "3", partial: false, small: "1 failed · 33%" })
  expect(fills(el)).toEqual([chartColorVar("green"), chartColorVar("red")])
  expect(within(el).getByLabelText("Legend").textContent).toBe("PassedFailed")
})

test("Failed tests totals the range and averages over every day of it", async () => {
  await open(
    statsWith({
      full: group({ failed_tests: 7 }, [{ failed_tests: 3 }, {}, { failed_tests: 4 }]),
    }),
  )
  const el = await card("Full", "Failed tests")
  expect(texts(el)).toEqual({ headline: "7", partial: false, small: "2.3/day" })
  expect(fills(el)).toEqual([chartColorVar("red"), chartColorVar("red")])
  expect(tooltip(el, 0)).toContain("Failed tests: 3")
})

test("Tests per run headlines the range's median with its share, also in the tooltip", async () => {
  await open(
    statsWith({
      auto: group({ tests_run: 120, share_pct: 8 }, [{ tests_run: 100, share_pct: 7 }, {}, {}]),
    }),
  )
  const el = await card("Auto", "Tests per run")
  expect(texts(el)).toEqual({
    headline: "120",
    partial: true,
    small: "median run · about 8% of all tests",
  })
  expect(fills(el)).toEqual([chartColorVar("purple")])
  const tip = tooltip(el, 0)
  expect(tip).toContain("Tests: 100")
  expect(tip).toContain("Share of all tests: 7%")
})

test("Tests per run with counted runs and no share says only median run", async () => {
  await open(statsWith({ auto: group({ tests_run: 120 }) }))
  const el = await card("Auto", "Tests per run")
  expect(texts(el)).toMatchObject({ headline: "120", small: "median run" })
})

test("Tests per run with no counted run shows a partial dash and no small line", async () => {
  await open(statsWith({ auto: group({ passed: 1 }, [{ passed: 1 }, {}, {}]) }))
  const el = await card("Auto", "Tests per run")
  expect(texts(el)).toEqual({ headline: "—", partial: true, small: "" })
  expect(el.textContent).not.toContain("/day")
})

test("a pinned Checks card with no runs stays on Pinned", async () => {
  renderStats(async () => noRuns(), "/stats/pinned", undefined, {
    statsPins: pinsOf("checks-auto-tests-run", "checks-full-time"),
  })
  const pinned = await screen.findByRole("region", { name: "Pinned" })
  expect(await within(pinned).findByText("Tests per run · Auto")).toBeTruthy()
  expect(within(pinned).getByText("Run time · Full")).toBeTruthy()
})

test("a pinned Checks card leaves its block", async () => {
  await open(statsWith(), ["checks-full-time"])
  const full = screen.getByRole("region", { name: "Full" })
  expect(within(full).queryByText("Run time")).toBeNull()
})

test.each([
  ["friction", "/stats/checks?project=gx&range=90"],
  ["spend", "/stats/checks"],
])("the Checks link from %s carries what it should", async (from, href) => {
  renderStats(async () => statsOf(), `/stats/${from}?project=gx&range=90`)
  const link = await screen.findByRole("link", { name: "Checks" })
  expect(link.getAttribute("href")).toBe(href)
})

test.each([
  ["Friction", "/stats/friction?project=gx&range=90"],
  ["Spend", "/stats/spend"],
])("from Checks the %s link carries what it should", async (name, href) => {
  await open(statsOf(), [], "/stats/checks?project=gx&range=90")
  expect(screen.getByRole("link", { name }).getAttribute("href")).toBe(href)
  expect(screen.getByRole("combobox", { name: "Project" })).toBeTruthy()
  expect(screen.getByRole("combobox", { name: "Range" })).toBeTruthy()
})

test("a saved payload without Checks numbers is not used", async () => {
  const old: Partial<Stats> = statsOf()
  delete old.checks
  writePageCache("stats", old, "30::false")
  let resolve!: (s: Stats) => void
  renderStats(() => new Promise<Stats>((r) => (resolve = r)), "/stats/checks?range=30")
  await act(async () => {})
  expect(screen.getByRole("status", { name: "Loading stats" })).toBeTruthy()
  await act(async () => resolve(statsWith({ full: group({ passed: 4 }) })))
  expect(texts(await card("Full", "Runs")).headline).toBe("4")
})
