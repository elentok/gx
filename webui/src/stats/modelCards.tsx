import { Box } from "@chakra-ui/react"
import { modelStatsName } from "../modelName"
import { chartColorVar, type ChartColor } from "../ui/day-chart/colors"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import { exactMoney, exactPercent, shortMoney } from "../ui/stat-card/format"
import type { ChartCard } from "../ui/stat-card/StatCard"
import { Pie, type Slice } from "./Pie"
import type { Stats } from "./stats"

const sum = (values: number[]) => values.reduce((a, v) => a + v, 0)

const UNKNOWN = "Unknown"
// Gray is Unknown's.
const CALM: ChartColor[] = [
  "blue",
  "purple",
  "cyan",
  "pink",
  "sand",
  "blue-green",
  "orange",
  "light-gray",
]
// These read as good or bad, so they wait until the others are taken.
const JUDGING: ChartColor[] = ["green", "amber", "red"]

const version = (name: string) => name.replace(/^\D+/, "")

/**
 * A color per model, picked from its name so it stays the same in every range. When two names want
 * the same color the newer version wins it: a longer range mostly adds older models.
 */
export function modelColors(names: string[]): Map<string, ChartColor> {
  const out = new Map<string, ChartColor>()
  const newestFirst = names
    .filter((n) => n !== UNKNOWN)
    .sort(
      (a, b) => version(b).localeCompare(version(a), "en", { numeric: true }) || (a < b ? -1 : 1),
    )
  const taken = new Set<ChartColor>()
  for (const name of newestFirst) {
    const start = sum([...name].map((c) => c.charCodeAt(0))) % CALM.length
    const wanted = [...CALM.slice(start), ...CALM.slice(0, start), ...JUDGING]
    const color = wanted.find((c) => !taken.has(c)) ?? wanted[0]
    taken.add(color)
    out.set(name, color)
  }
  return out.set(UNKNOWN, "gray")
}

/** Each model's share of one harness's estimated dollars. No card when the range has none. */
export function modelCard(
  stats: Stats,
  axis: DayAxis,
  harness: "claude" | "codex",
  harnessName: string,
): ChartCard[] {
  const days = axis.days.map((_, i) => {
    const day = stats.tokens_spend.days[i]
    const byName = new Map<string, number>()
    for (const [id, dollars] of Object.entries(day?.models?.[harness] ?? {})) {
      const name = modelStatsName(id, harness)
      if (dollars > 0) byName.set(name, (byName.get(name) ?? 0) + dollars)
    }
    return { byName, coverage: day?.[harness] ?? "unavailable" }
  })
  const totals = new Map<string, number>()
  for (const { byName } of days)
    for (const [name, dollars] of byName) totals.set(name, (totals.get(name) ?? 0) + dollars)
  const total = sum([...totals.values()])
  if (total === 0) return []

  const colors = modelColors([...totals.keys()])
  const slices: Slice[] = [...totals]
    .sort(([, a], [, b]) => b - a)
    .map(([name, dollars]) => ({
      name,
      color: colors.get(name)!,
      dollars,
      percent: (dollars / total) * 100,
    }))
  const hasData = days.map((d) => d.byName.size > 0 || d.coverage !== "unavailable")
  const incomplete = days.map((d) => d.coverage !== "observed")
  const title = `${harnessName} models (est. USD)`
  return [
    {
      id: `${harness}-models`,
      "data-mock-part": `${harness}-models`,
      title,
      axis,
      chart: "share",
      series: slices.map(({ name, color }) => ({
        key: name,
        label: name,
        color,
        values: days.map((d, i) => (hasData[i] ? (d.byName.get(name) ?? 0) : null)),
      })),
      headline: shortMoney(total),
      small: "Estimated USD · each day's split by model",
      partial: incomplete.includes(true),
      dayStyles: incomplete.map((is) => (is ? ("dim" as const) : undefined)),
      dayNotes: days.map((_, i) => {
        if (!incomplete[i]) return undefined
        return [hasData[i] ? "Incomplete coverage" : "Usage unavailable"]
      }),
      extraRows: days.map((d) => [
        { label: "Total", value: exactMoney(sum([...d.byName.values()])) },
      ]),
      formatValue: exactMoney,
      // The pie's list below names the colors of both charts.
      legend: [],
      footer: (
        <Box display="flex" flexWrap="wrap" gap="3" alignItems="center" mt="3">
          <Pie slices={slices} label={`${title}, whole range`} tips />
          <Box as="ul" listStyleType="none" fontSize="sm" aria-label="Legend">
            {slices.map((s) => (
              <li key={s.name}>
                <Box
                  as="span"
                  display="inline-block"
                  w="8px"
                  h="8px"
                  borderRadius="tiny"
                  mr="1"
                  style={{ background: chartColorVar(s.color) }}
                />
                {s.name} {exactPercent(s.percent)}
              </li>
            ))}
          </Box>
        </Box>
      ),
    },
  ]
}
