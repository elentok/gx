import { Box, chakra } from "@chakra-ui/react"
import { useState, type ComponentProps, type ReactNode } from "react"
import type { DaySeries } from "../ui/day-chart/DayChart"
import { dayAxis, type DayAxis } from "../ui/day-chart/dayAxis"
import { exactMoney, shortMoney } from "../ui/stat-card/format"
import { StatCard } from "../ui/stat-card/StatCard"
import type { Day } from "../generated/claudeusage"
import { GROUP_COLORS, orderedGroups } from "./costCards"
import { ClaudeShareSection } from "./ClaudeShare"
import type { Stats } from "./stats"

const ONE_DAY = 24 * 60 * 60 * 1000

const toUtc = (key: string) => {
  const [y, m, d] = key.split("-").map(Number)
  return Date.UTC(y, m - 1, d)
}
// Stats day keys are local calendar dates, so the week start is computed on the key itself.
export const weekStart = (key: string) => {
  const t = toUtc(key)
  return new Date(t - new Date(t).getUTCDay() * ONE_DAY).toISOString().slice(0, 10)
}

interface Bucket {
  key: string
  values: Map<string, number>
  // A bucket with every date unavailable has no data at all.
  available: boolean
  incomplete: boolean
  unavailableDates: number
}

function buckets(days: Day[], by: (day: string) => string): Bucket[] {
  const out = new Map<string, Bucket>()
  for (const d of days) {
    const key = by(d.day)
    const b = out.get(key) ?? {
      key,
      values: new Map(),
      available: false,
      incomplete: false,
      unavailableDates: 0,
    }
    out.set(key, b)
    if (d.coverage === "unavailable") {
      b.incomplete = true
      b.unavailableDates++
      continue
    }
    b.available = true
    if (d.coverage === "partial") b.incomplete = true
    for (const g of d.groups) b.values.set(g.group, (b.values.get(g.group) ?? 0) + g.dollars)
  }
  return [...out.values()]
}

const noteFor = (b: Bucket, week: boolean) => {
  if (!b.incomplete) return []
  if (!b.available) return ["Usage unavailable"]
  if (week && b.unavailableDates > 0) return ["Incomplete coverage: some dates unavailable"]
  return ["Incomplete coverage"]
}

type Granularity = "day" | "week"

export function claudeGroupCardProps(
  usage: Day[],
  axis: DayAxis,
  granularity: Granularity,
): Pick<
  ComponentProps<typeof StatCard>,
  "axis" | "series" | "headline" | "small" | "partial" | "dayStyles" | "dayNotes" | "chart"
> {
  const week = granularity === "week"
  const all = buckets(usage, week ? weekStart : (d) => d)
  const names = orderedGroups(
    usage.flatMap((d) => d.groups.filter((x) => x.dollars > 0).map((x) => x.group)),
  )
  const series: DaySeries[] = names.map((g) => ({
    key: g,
    label: g,
    color: GROUP_COLORS[g] ?? "gray",
    values: all.map((b) => (b.available ? (b.values.get(g) ?? 0) : null)),
  }))
  // With no group spend a single series still keeps zero days and gaps apart.
  if (series.length === 0)
    series.push({
      key: "Other",
      label: "Other",
      color: "gray",
      values: all.map((b) => (b.available ? 0 : null)),
    })
  const total = all.reduce((a, b) => a + [...b.values.values()].reduce((x, v) => x + v, 0), 0)
  const shown: DayAxis = week
    ? {
        ...dayAxis(
          undefined,
          all.map((b) => b.key),
        ),
        comingDays: [],
      }
    : { ...axis, days: all.map((b) => b.key) }
  return {
    axis: shown,
    series,
    chart: "stacked",
    headline: shortMoney(total),
    small: `Estimated USD · ${week ? "weekly, Sunday start" : "daily"}`,
    partial: all.some((b) => b.incomplete),
    dayStyles: all.map((b) => (b.incomplete ? ("dim" as const) : undefined)),
    dayNotes: all.map((b, i) => [
      ...(week ? [`Week of ${shown.days[i]}`] : []),
      ...noteFor(b, week),
    ]),
  }
}

const OPTIONS: { id: Granularity; label: string }[] = [
  { id: "day", label: "Day" },
  { id: "week", label: "Week" },
]

export function ClaudeGroupCard({
  stats,
  axis,
  titleControl,
}: {
  stats: Stats
  axis: DayAxis
  titleControl: ReactNode
}) {
  const [granularity, setGranularity] = useState<Granularity>("day")
  const usage = stats.claude_usage.days
  const props = claudeGroupCardProps(usage, axis, granularity)
  return (
    <StatCard
      {...props}
      title="Claude Agent groups (est. USD)"
      data-mock-part="claude-agent-groups"
      titleControl={titleControl}
      formatValue={exactMoney}
      footer={
        <>
          <Box display="flex" gap="1" mt="2" role="group" aria-label="Granularity">
            {OPTIONS.map((o) => (
              <chakra.button
                key={o.id}
                type="button"
                aria-pressed={granularity === o.id}
                onClick={() => setGranularity(o.id)}
                px="2"
                fontSize="xs"
                borderRadius="control"
                borderWidth="1px"
                bg={granularity === o.id ? "surface.hover" : "transparent"}
              >
                {o.label}
              </chakra.button>
            ))}
          </Box>
          <ClaudeShareSection days={usage} />
        </>
      }
    />
  )
}
