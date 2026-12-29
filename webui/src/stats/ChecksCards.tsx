import { Text } from "@chakra-ui/react"
import type { StatsCheckGroup } from "../generated/server"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import type { ChartCard } from "../ui/stat-card/StatCard"
import { exactCount, shortCount } from "../ui/stat-card/format"
import type { Tone } from "../ui/tone"
import type { Stats } from "./stats"

export const CHECK_BLOCKS: { key: "changed" | "auto" | "full"; title: string; tone: Tone }[] = [
  { key: "changed", title: "Changed files", tone: "running" },
  { key: "auto", title: "Auto", tone: "waiting" },
  { key: "full", title: "Full", tone: "done" },
]

const runTime = (ms: number) => {
  const secs = Math.round(ms / 1000)
  return secs < 60 ? `${secs}s` : `${Math.floor(secs / 60)}m ${secs % 60}s`
}

function blockCards(id: string, { days, range }: StatsCheckGroup, axis: DayAxis): ChartCard[] {
  const card = (name: string, rest: Omit<ChartCard, "id" | "data-mock-part" | "axis">) => ({
    id: `${id}-${name}`,
    "data-mock-part": `${id}-${name}`,
    axis,
    ...rest,
  })
  const runs = range.passed + range.failed
  return [
    card("time", {
      title: "Run time",
      headline: range.run_ms === undefined ? "—" : runTime(range.run_ms),
      small: "median run",
      series: [
        {
          key: "median",
          label: "Median",
          color: "blue",
          values: days.map((d) => (d.run_ms === undefined ? null : d.run_ms / 1000)),
        },
      ],
      formatValue: (secs) => runTime(secs * 1000),
    }),
    card("runs", {
      title: "Runs",
      chart: "stacked",
      headline: shortCount(runs),
      small: `${shortCount(range.failed)} failed · ${runs === 0 ? 0 : Math.round((range.failed / runs) * 100)}%`,
      series: [
        { key: "passed", label: "Passed", color: "green", values: days.map((d) => d.passed) },
        { key: "failed", label: "Failed", color: "red", values: days.map((d) => d.failed) },
      ],
    }),
    card("tests-failed", {
      title: "Failed tests",
      headline: shortCount(range.failed_tests),
      series: [
        {
          key: "failed-tests",
          label: "Failed tests",
          color: "red",
          values: days.map((d) => d.failed_tests),
        },
      ],
    }),
  ]
}

function testsRunCard({ days, range }: StatsCheckGroup, axis: DayAxis): ChartCard {
  const share = range.share_pct === undefined ? "" : ` · about ${range.share_pct}% of all tests`
  return {
    id: "checks-auto-tests-run",
    "data-mock-part": "checks-auto-tests-run",
    title: "Tests per run",
    axis,
    headline: range.tests_run === undefined ? "—" : shortCount(range.tests_run),
    // Empty, not undefined: StatCard would fill in its "N/day".
    small: range.tests_run === undefined ? "" : `median run${share}`,
    series: [
      {
        key: "tests",
        label: "Tests",
        color: "purple",
        values: days.map((d) => d.tests_run ?? null),
      },
    ],
    extraRows: days.map((d) =>
      d.share_pct === undefined
        ? undefined
        : [{ label: "Share of all tests", value: `${exactCount(d.share_pct)}%` }],
    ),
  }
}

export const hasCountedRuns = ({ checks: { changed, auto, full } }: Stats) =>
  [changed, auto, full].some(({ range }) => range.passed + range.failed > 0)

export function OldRunsNote({ stats }: { stats: Stats }) {
  const { oldest_run: oldest, oldest_timed_run: timed } = stats.checks
  if (!oldest || !timed || Date.parse(oldest) >= Date.parse(timed)) return null
  // Only the date part, read and written as UTC, so the browser's zone cannot move the server's day.
  const day = new Date(timed.slice(0, 10))
  const month = day.toLocaleDateString("en-US", { month: "short", timeZone: "UTC" })
  return (
    <Text data-mock-part="old-runs-note" mt="4" fontSize="sm" color="text.muted">
      Run time and test counts start on {day.getUTCDate()} {month}. Older runs have neither.
    </Text>
  )
}

// Every card exists also with no runs, so that a pinned one never disappears.
export function checksCards({ checks }: Stats, axis: DayAxis) {
  const cards = {
    changed: blockCards("checks-changed", checks.changed, axis),
    auto: [...blockCards("checks-auto", checks.auto, axis), testsRunCard(checks.auto, axis)],
    full: blockCards("checks-full", checks.full, axis),
  }
  const named = (key: keyof typeof cards) => {
    const block = CHECK_BLOCKS.find((b) => b.key === key)!.title
    return cards[key].map((card) => ({ ...card, block }))
  }
  return { changed: named("changed"), auto: named("auto"), full: named("full") }
}
