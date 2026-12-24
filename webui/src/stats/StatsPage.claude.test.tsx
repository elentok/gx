import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { Day, UsageGroup } from "../generated/claudeusage"
import { toaster } from "../ui/toaster"
import type { FetchStats } from "./stats"
import { cardEl, renderStats as renderStatsAt, statsOf } from "./StatsPage.testutil"

// Every card here is in the Cost and effort section.
const renderStats = (fetchStats: FetchStats) => renderStatsAt(fetchStats, "/stats/cost")

afterEach(() => {
  cleanup()
  toaster.remove()
  vi.useRealTimers()
})

const amt = (dollars: number) => ({
  dollars,
  input: 0,
  cache_write: 0,
  cache_read: 0,
  output: 0,
})

const usageDay = (
  day: string,
  coverage: Day["coverage"],
  groups: Record<string, number> = {},
): Day => ({
  day,
  coverage,
  groups: Object.entries(groups).map(
    ([group, dollars]): UsageGroup => ({ group, ...amt(dollars) }),
  ),
})

const claudeStats = (usage: Day[]) =>
  statsOf({}, { days: usage.map((d) => d.day), claude_usage: { days: usage } })

const tooltipOf = async (card: HTMLElement, date: string) => {
  fireEvent.click(within(card).getByRole("button", { name: date }))
  return within(card).getByRole("tooltip").textContent ?? ""
}

const COVERAGE_WEEK = [
  usageDay("2026-10-24", "observed", { Queue: 1.5 }),
  usageDay("2026-10-25", "observed"),
  usageDay("2026-10-26", "partial", { Queue: 2, Other: 0.5 }),
  usageDay("2026-10-27", "unavailable"),
]

test("the Claude Agent group card defaults to Day, shows USD by group and the three coverage cases", async () => {
  renderStats(async () => claudeStats(COVERAGE_WEEK))
  const card = await cardEl("Claude Agent groups (est. USD)")
  expect(within(card).getByRole("button", { name: "Day" }).getAttribute("aria-pressed")).toBe(
    "true",
  )
  expect(card.textContent).toContain("$4.00")
  expect(card.textContent).toContain("Other")
  const sat = await tooltipOf(card, "2026-10-24")
  expect(sat).toContain("$1.50")
  expect(sat).not.toContain("coverage")
  const zero = await tooltipOf(card, "2026-10-25")
  expect(zero).toContain("$0.00")
  expect(zero).not.toContain("coverage")
  const interrupted = await tooltipOf(card, "2026-10-26")
  expect(interrupted).toContain("$2.00")
  expect(interrupted).toContain("Incomplete coverage")
  const gap = await tooltipOf(card, "2026-10-27")
  expect(gap).toContain("no data")
  expect(gap).toContain("Usage unavailable")
})

test("Week sums Sunday-start buckets of the selected dates and flags incomplete weeks", async () => {
  renderStats(async () => claudeStats(COVERAGE_WEEK))
  const card = await cardEl("Claude Agent groups (est. USD)")
  fireEvent.click(within(card).getByRole("button", { name: "Week" }))
  // Saturday is in the week before Sunday's.
  const before = await tooltipOf(card, "2026-10-18")
  expect(before).toContain("$1.50")
  expect(before).not.toContain("coverage")
  const after = await tooltipOf(card, "2026-10-25")
  expect(after).toContain("$2.00")
  expect(after).toContain("$0.50")
  expect(after).toContain("some dates unavailable")
  expect(card.textContent).toContain("$4.00")
  expect(within(card).queryByRole("button", { name: "2026-10-26" })).toBeNull()
})

test("the Claude Agent group card follows the filters' payloads in both views", async () => {
  const fetchStats = vi.fn<FetchStats>(async ({ range }) =>
    claudeStats(
      range === 90
        ? [usageDay("2026-11-01", "observed", { Design: 7 }), usageDay("2026-11-02", "observed")]
        : COVERAGE_WEEK,
    ),
  )
  renderStats(fetchStats)
  const card = await cardEl("Claude Agent groups (est. USD)")
  fireEvent.click(within(card).getByRole("button", { name: "Week" }))
  fireEvent.change(screen.getByLabelText("Range"), { target: { value: "90" } })
  await waitFor(() => expect(card.textContent).toContain("$7.00"))
  expect(card.textContent).not.toContain("$4.00")
  expect(await tooltipOf(card, "2026-11-01")).toContain("$7.00")
  fireEvent.click(within(card).getByRole("button", { name: "Day" }))
  expect(await tooltipOf(card, "2026-11-02")).toContain("$0.00")
  expect(within(card).queryByRole("button", { name: "2026-10-24" })).toBeNull()
})

const SHARE_DAYS: Day[] = [
  usageDay("2026-10-24", "observed", { Queue: 3 }),
  {
    day: "2026-10-26",
    coverage: "observed",
    groups: [
      { group: "Design", ...amt(4) },
      {
        group: "Other",
        ...amt(1),
        reasons: [
          { reason: "Missing opening", ...amt(0.6) },
          { reason: "Unknown launch", ...amt(0.4) },
        ],
      },
    ],
  },
  usageDay("2026-10-27", "partial", { Queue: 2 }),
]

test("the share pie divides each group by the total and stays put when Day or Week changes", async () => {
  renderStats(async () => claudeStats(SHARE_DAYS))
  const card = await cardEl("Claude Agent groups (est. USD)")
  const share = within(card).getByRole("group", { name: "Claude Agent group share" })
  expect(share.textContent).toContain("$10.00 recovered")
  const before = within(share).getByRole("img").getAttribute("aria-label")
  expect(before).toBe("Queue 50.0%, Design 40.0%, Other 10.0%")
  expect(share.textContent).toContain("Incomplete coverage")
  fireEvent.click(within(card).getByRole("button", { name: "Week" }))
  expect(within(share).getByRole("img").getAttribute("aria-label")).toBe(before)
  expect(share.textContent).toContain("$10.00 recovered")
})

const NEW_GROUPS = [
  usageDay("2026-10-24", "observed", { Chat: 6, "Queue implement": 3 }),
  usageDay("2026-10-25", "observed", { Chat: 1 }),
]

test("the trend and the pie list the new Agent groups and the pie total adds them all", async () => {
  renderStats(async () => claudeStats(NEW_GROUPS))
  const card = await cardEl("Claude Agent groups (est. USD)")
  const share = within(card).getByRole("group", { name: "Claude Agent group share" })
  expect(share.textContent).toContain("$10.00 recovered")
  expect(within(share).getByRole("img").getAttribute("aria-label")).toBe(
    "Chat 70.0%, Queue implement 30.0%",
  )
  expect(card.textContent).toContain("$10.00")
  const tip = await tooltipOf(card, "2026-10-24")
  expect(tip).toContain("Chat")
  expect(tip).toContain("Queue implement")
  expect(share.textContent).not.toContain("No recovered usage")
})

test("a group the payload adds later still shows, after the known ones", async () => {
  renderStats(async () =>
    claudeStats([usageDay("2026-10-24", "observed", { Mystery: 1, Queue: 1 })]),
  )
  const card = await cardEl("Claude Agent groups (est. USD)")
  const share = within(card).getByRole("group", { name: "Claude Agent group share" })
  expect(within(share).getByRole("img").getAttribute("aria-label")).toBe(
    "Queue 50.0%, Mystery 50.0%",
  )
})

test("a zero denominator shows an empty share with its coverage", async () => {
  renderStats(async () =>
    claudeStats([usageDay("2026-10-24", "observed"), usageDay("2026-10-25", "unavailable")]),
  )
  const card = await cardEl("Claude Agent groups (est. USD)")
  const share = within(card).getByRole("group", { name: "Claude Agent group share" })
  expect(share.textContent).toContain("No recovered usage")
  expect(share.textContent).toContain("Incomplete coverage")
  expect(within(share).queryByRole("button")).toBeNull()
})

test("a fully observed selection says full coverage", async () => {
  renderStats(async () => claudeStats([usageDay("2026-10-24", "observed", { Queue: 1 })]))
  const card = await cardEl("Claude Agent groups (est. USD)")
  const share = within(card).getByRole("group", { name: "Claude Agent group share" })
  expect(share.textContent).toContain("Full coverage")
})

test("Other opens by keyboard into its reasons in USD", async () => {
  renderStats(async () => claudeStats(SHARE_DAYS))
  const card = await cardEl("Claude Agent groups (est. USD)")
  const other = within(card).getByRole("button", { name: "Other 10.0%" })
  expect(other.getAttribute("aria-expanded")).toBe("false")
  // user-event is not a dependency: a native button is focusable, and Enter on it is a click.
  other.focus()
  expect(document.activeElement).toBe(other)
  fireEvent.click(document.activeElement as HTMLElement)
  expect(other.getAttribute("aria-expanded")).toBe("true")
  const region = within(card).getByRole("region", { name: "Other attribution reasons" })
  expect(region.textContent).toContain("Missing opening$0.60")
  expect(region.textContent).toContain("Unknown launch$0.40")
})

test("no Claude Agent group card without recovered usage days", async () => {
  renderStats(async () => statsOf())
  await screen.findByText("Tokens")
  expect(screen.queryByText("Claude Agent groups (est. USD)")).toBeNull()
})
