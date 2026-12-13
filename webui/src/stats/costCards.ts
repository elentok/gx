import type { ComponentProps } from "react"
import type { StatsAmount, StatsCostGroup, StatsHarnessAmount } from "../generated/server"
import type { ChartColor, DaySeries } from "../ui/day-chart/DayChart"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import { exactMoney, shortMoney } from "../ui/stat-card/format"
import type { ChartCard, StatCard } from "../ui/stat-card/StatCard"
import type { Stats } from "./stats"

type CardProps = ComponentProps<typeof StatCard>

const sum = (values: number[]) => values.reduce((a, v) => a + v, 0)
// A no-data day is null so the chart marks it and the card counts it as partial.
export const amounts = (a: StatsAmount[]) => a.map((d) => (d.no_data ? null : d.value))
export const sumNullable = (values: (number | null)[]) => sum(values.map((v) => v ?? 0))

export const GROUP_COLORS: Record<string, ChartColor> = {
  Queue: "blue",
  Design: "purple",
  Triage: "pink",
  Judge: "sand",
  "One-off": "cyan",
  Other: "gray",
  Chat: "green",
  "Queue implement": "blue-green",
  "Queue verify": "amber",
  "Queue CI fix": "orange",
  "Queue PR text": "light-gray",
  "Code review": "red",
  Evolve: "green",
  Initiative: "purple",
  Investigate: "cyan",
  Merge: "amber",
  "Scheduled skill": "sand",
}

// Known groups keep the order above; a group the payload adds later follows them, gray.
export const orderedGroups = (present: Iterable<string>) => {
  const seen = new Set(present)
  const known = Object.keys(GROUP_COLORS).filter((g) => seen.has(g))
  return [...known, ...[...seen].filter((g) => !(g in GROUP_COLORS))]
}

export function formatDuration(secs: number) {
  if (secs < 60) return `${secs}s`
  const mins = Math.round(secs / 60)
  if (mins < 60) return `${mins}m`
  return `${Math.floor(mins / 60)}h ${mins % 60}m`
}

export function groupSpendCard(stats: Stats, axis: DayAxis, group: "One-off" | "Judge"): ChartCard {
  const { cost } = stats
  const groupCost = cost.groups.find((entry) => entry.group === group)
  const id = `${group.toLowerCase()}-spend`
  const harnesses = [
    { key: "claude", label: "Claude", color: "orange" },
    { key: "codex", label: "Codex", color: "cyan" },
  ] as const
  const series = harnesses.map((harness) => ({
    ...harness,
    values: axis.days.map((_, i) => {
      const spend = groupCost?.spend[i]
      if (!spend || spend.no_data || cost.sources[i] === "stamp") return null
      const amount = groupCost?.harness[i]?.[harness.key]
      if (amount && amount.tokens > 0 && amount.dollars === 0) return null
      return amount?.dollars ?? 0
    }),
  }))
  const dayNotes = axis.days.map((_, i) => {
    if (cost.sources[i] === "stamp") return [`No ${group.toLowerCase()} costs in ticket stamps`]
    const notes = cost.sources[i] === "rebuilt" ? ["Rebuilt from transcripts"] : []
    for (const harness of harnesses) {
      const amount = groupCost?.harness[i]?.[harness.key]
      if (amount && amount.tokens > 0 && amount.dollars === 0) {
        notes.push(`${harness.label} usage has no recorded price`)
      }
    }
    return notes
  })
  const recorded = sum(series.map((entry) => sumNullable(entry.values)))
  const hasData =
    recorded > 0 || axis.days.some((_, i) => series.every((entry) => entry.values[i] !== null))
  return {
    id,
    "data-mock-part": id,
    title: `${group} spend (est.)`,
    axis,
    series,
    chart: "stacked",
    headline: hasData ? shortMoney(recorded) : "—",
    small: "Recorded spend · Codex subagents excluded",
    partial: cost.partial || series.some((entry) => entry.values.includes(null)),
    dayStyles: axis.days.map((_, i) => (cost.sources[i] === "rebuilt" ? "dim" : undefined)),
    dayNotes,
    formatValue: exactMoney,
  }
}

const HARNESS_NAMES: Record<string, string> = { claude: "Claude", codex: "Codex" }

/** The Tokens and Spend (est.) cards, drawn from the spend.db data in `tokens_spend`. */
export function costCardProps(
  stats: Stats,
  axis: DayAxis,
  title: string,
  pick: (g: StatsCostGroup) => StatsAmount[],
  share: (h: StatsHarnessAmount) => number,
  fmt: { short: (n: number) => string; exact: (n: number) => string },
  project: string,
): CardProps {
  const { days } = axis
  const { tokens_spend: ts } = stats
  // A day the server does not describe counts as unavailable.
  const noBar = days.map((_, i) => (ts.days[i] ? !!ts.days[i].no_bar : true))
  const incomplete = days.map((_, i) => (noBar[i] ? [] : (ts.days[i]?.incomplete ?? [])))
  const byGroup = new Map(ts.groups.map((g) => [g.group, g]))
  const series: DaySeries[] = orderedGroups(byGroup.keys()).map((name) => {
    const g = byGroup.get(name)!
    return {
      key: name,
      label: name,
      color: GROUP_COLORS[name] ?? "gray",
      values: amounts(pick(g)).map((v, i) => (noBar[i] ? null : (v ?? 0))),
    }
  })
  const total = sum(series.map((s) => sumNullable(s.values)))
  const dataDays = noBar.filter((n) => !n).length
  const unassigned = project && ts.unassigned ? share(ts.unassigned) : undefined
  const extraRows = days.map((_, i) => {
    const split = (harness: string) =>
      ts.groups.reduce(
        (a, g) => a + (g.harness[i]?.[harness] ? share(g.harness[i][harness]) : 0),
        0,
      )
    const claude = split("claude")
    const codex = split("codex")
    const rows = [{ label: "Total", value: fmt.exact(sumNullable(series.map((s) => s.values[i]))) }]
    if (claude !== 0 || codex !== 0) {
      rows.push(
        { label: "Claude", value: fmt.exact(claude) },
        { label: "Codex", value: fmt.exact(codex) },
      )
    }
    // The server sums Unassigned over the whole range, so each day's line says so.
    if (unassigned !== undefined && !noBar[i]) {
      rows.push({ label: "Unassigned (whole range)", value: fmt.exact(unassigned) })
    }
    return rows
  })
  return {
    title,
    axis,
    chart: "stacked",
    series,
    headline: fmt.short(total),
    small: `${fmt.short(dataDays === 0 ? 0 : total / dataDays)}/day${
      unassigned === undefined ? "" : ` · Unassigned ${fmt.short(unassigned)}`
    }`,
    partial: noBar.includes(true) || incomplete.some((names) => names.length > 0),
    dayStyles: incomplete.map((names) => (names.length > 0 ? ("dim" as const) : undefined)),
    dayNotes: incomplete.map((names) =>
      names.length > 0
        ? [`may be incomplete: ${names.map((n) => HARNESS_NAMES[n] ?? n).join(", ")}`]
        : undefined,
    ),
    extraRows,
    formatValue: fmt.exact,
  }
}
