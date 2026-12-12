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
  Interactive: "green",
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
  if (secs < 3600) return `${Math.round(secs / 60)}m`
  return `${Math.floor(secs / 3600)}h ${Math.round((secs % 3600) / 60)}m`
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

export function costCardProps(
  stats: Stats,
  axis: DayAxis,
  title: string,
  pick: (g: StatsCostGroup) => StatsAmount[],
  share: (h: StatsHarnessAmount) => number,
  fmt: { short: (n: number) => string; exact: (n: number) => string },
  note: (stampDays: boolean) => string,
): CardProps {
  const { days } = axis
  const { cost: c } = stats
  // The server marks only the groups that stamps cover (Queue, Design); the other groups read 0 that day. One no-data group makes the whole day no-data.
  const noData = days.map((_, i) => c.groups.some((g) => pick(g)[i]?.no_data))
  const series: DaySeries[] = c.groups.map((g) => ({
    key: g.group,
    label: g.group,
    color: GROUP_COLORS[g.group] ?? "gray",
    values: amounts(pick(g)).map((v, i) => (noData[i] ? null : v)),
  }))
  const total = sum(series.map((s) => sumNullable(s.values)))
  const dataDays = days.filter((_, i) => series.some((s) => s.values[i] !== null)).length
  // Rebuilt and stamp-only days are drawn lighter; a stamp day with no data gets the no-data mark through the null values.
  const dayStyles = days.map((_, i) =>
    c.sources[i] === "live" || c.sources[i] === undefined ? undefined : ("dim" as const),
  )
  const dayNotes = days.map((_, i) =>
    c.sources[i] === "rebuilt"
      ? ["rebuilt from transcripts"]
      : c.sources[i] === "stamp"
        ? ["ticket stamps only"]
        : undefined,
  )
  const extraRows = days.map((_, i) => {
    const split = (harness: string) =>
      c.groups.reduce((a, g) => a + (g.harness[i]?.[harness] ? share(g.harness[i][harness]) : 0), 0)
    const claude = split("claude")
    const codex = split("codex")
    const rows = [{ label: "Total", value: fmt.exact(sumNullable(series.map((s) => s.values[i]))) }]
    if (claude !== 0 || codex !== 0) {
      rows.push(
        { label: "Claude", value: fmt.exact(claude) },
        { label: "Codex", value: fmt.exact(codex) },
      )
    }
    return rows
  })
  return {
    title,
    axis,
    chart: "stacked",
    series,
    headline: fmt.short(total),
    small: `${fmt.short(dataDays === 0 ? 0 : total / dataDays)}/day${note(c.sources.includes("stamp"))}`,
    partial: c.partial || dataDays < days.length,
    dayStyles,
    dayNotes,
    extraRows,
    formatValue: fmt.exact,
  }
}
