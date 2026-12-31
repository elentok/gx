import { Box } from "@chakra-ui/react"
import { modelStatsName } from "../modelName"
import { chartColorVar, type ChartColor } from "../ui/day-chart/colors"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import {
  exactCount,
  exactMoney,
  exactPercent,
  shortCount,
  shortMoney,
} from "../ui/stat-card/format"
import type { ChartCard } from "../ui/stat-card/StatCard"
import { Pie, type Slice } from "./Pie"
import type { Stats } from "./stats"

const sum = (values: Iterable<number>) => [...values].reduce((a, v) => a + v, 0)

type Harness = "claude" | "codex"
// Tier, then model name, to dollars.
type Tiers = Map<string, Map<string, number>>

const UNKNOWN = "Unknown"
// In the order the bars stack and the lists read.
const TIERS: Record<Harness, [string, ChartColor][]> = {
  claude: [
    ["Fable", "pink"],
    ["Opus", "blue"],
    ["Sonnet", "purple"],
    ["Haiku", "cyan"],
  ],
  codex: [
    ["Astra", "pink"],
    ["Sol", "blue"],
    ["Terra", "sand"],
    ["Luna", "purple"],
    ["Mini", "cyan"],
  ],
}
const REST: [string, ChartColor][] = [
  ["Other", "blue-green"],
  [UNKNOWN, "gray"],
]

function tierOf(name: string, harness: Harness) {
  if (name === UNKNOWN) return UNKNOWN
  // Any case, so that an ID that could not be prettified still finds its tier.
  const tier = TIERS[harness].find(([t]) => new RegExp(`\\b${t}\\b`, "i").test(name))
  return tier?.[0] ?? "Other"
}

// Under its tier a version needs no tier name: "Opus 5.6" reads "5.6".
const versionLabel = (name: string, tier: string) =>
  name.replace(new RegExp(`\\b${tier}\\b`), "").trim() || name

// A tier's version rows, biggest first. Unknown is no model, so it has none.
const versions = (tiers: Tiers, tier: string) =>
  tier === UNKNOWN ? [] : [...(tiers.get(tier) ?? [])].sort(([, a], [, b]) => b - a)

const tierDollars = (tiers: Tiers, tier: string) => sum(tiers.get(tier)?.values() ?? [])

function addSpend(tiers: Tiers, harness: Harness, name: string, dollars: number) {
  const tier = tierOf(name, harness)
  const models = tiers.get(tier) ?? new Map<string, number>()
  tiers.set(tier, models.set(name, (models.get(name) ?? 0) + dollars))
}

/** One harness's estimated dollars per day and model tier. No card when the range has none. */
export function modelCard(
  stats: Stats,
  axis: DayAxis,
  harness: Harness,
  harnessName: string,
): ChartCard[] {
  const range: Tiers = new Map()
  const days = axis.days.map((_, i) => {
    const day = stats.tokens_spend.days[i]
    const tiers: Tiers = new Map()
    let total = 0
    for (const [id, dollars] of Object.entries(day?.models?.[harness] ?? {})) {
      if (dollars <= 0) continue
      const name = modelStatsName(id, harness)
      addSpend(tiers, harness, name, dollars)
      addSpend(range, harness, name, dollars)
      total += dollars
    }
    return { tiers, total, coverage: day?.[harness] ?? "unavailable" }
  })
  const total = sum(days.map((d) => d.total))
  if (total === 0) return []

  const share = (dollars: number) => exactPercent((dollars / total) * 100)
  const shown = (dollars: number) => share(dollars) !== "0.0%"
  const slices: Slice[] = [...TIERS[harness], ...REST]
    .filter(([tier]) => range.has(tier))
    .map(([name, color]) => {
      const dollars = tierDollars(range, name)
      return { name, color, dollars, percent: (dollars / total) * 100 }
    })
  const hasData = days.map((d) => d.total > 0 || d.coverage !== "unavailable")
  const incomplete = days.map((d) => d.coverage !== "observed")
  const dotted = incomplete.map((is, i) => is && hasData[i])
  const dotNote = dotted.includes(true) ? " · a dot under a day means its cost is partial" : ""
  const title = `${harnessName} models (est. USD)`
  return [
    {
      id: `${harness}-models`,
      "data-mock-part": `${harness}-models`,
      title,
      axis,
      chart: "stacked",
      scaleFormat: (v) => `$${v < 1000 ? exactCount(v) : shortCount(v)}`,
      series: slices.map(({ name: tier, color }) => ({
        key: tier,
        label: tier,
        color,
        values: days.map((d, i) => (hasData[i] ? tierDollars(d.tiers, tier) : null)),
        tips: days.map((d) => {
          if (!d.tiers.has(tier)) return undefined
          const dollars = tierDollars(d.tiers, tier)
          const list = versions(d.tiers, tier)
          // A lone version is named on the tier's own line, with nothing under it.
          const only = list.length === 1
          return {
            label: only ? list[0][0] : tier,
            value: `${exactMoney(dollars)} (${exactPercent((dollars / d.total) * 100)})`,
            lines: only
              ? []
              : list.map(([name, v]) => `${versionLabel(name, tier)}: ${exactMoney(v)}`),
          }
        }),
      })),
      headline: shortMoney(total),
      small: `Estimated USD per day, by tier${dotNote}`,
      partial: incomplete.includes(true),
      dayStyles: dotted.map((is) => (is ? ("dot" as const) : undefined)),
      dayNotes: days.map((_, i) => {
        if (!incomplete[i]) return undefined
        return [hasData[i] ? "Incomplete coverage" : "Usage unavailable"]
      }),
      extraRows: days.map((d) => [{ label: "Total", value: exactMoney(d.total) }]),
      formatValue: exactMoney,
      // The pie's list below names the colors of both charts.
      legend: [],
      footer: (
        <Box display="flex" flexWrap="wrap" gap="3" alignItems="center" mt="3">
          <Pie slices={slices} label={`${title}, whole range`} tips />
          <Box as="ul" listStyleType="none" fontSize="sm" aria-label="Legend">
            {slices
              .filter((s) => shown(s.dollars))
              .map((s) => {
                const list = versions(range, s.name).filter(([, dollars]) => shown(dollars))
                const only = list.length === 1
                return (
                  <li key={s.name}>
                    <Box display="flex" justifyContent="space-between" gap="4">
                      <span>
                        <Box
                          as="span"
                          display="inline-block"
                          w="8px"
                          h="8px"
                          borderRadius="tiny"
                          mr="1"
                          style={{ background: chartColorVar(s.color) }}
                        />
                        {only ? list[0][0] : s.name}
                      </span>{" "}
                      <span>{share(s.dollars)}</span>
                    </Box>
                    {!only && list.length > 0 && (
                      // Indented past the swatch, so versions start under the tier's name.
                      <Box as="ul" listStyleType="none" pl="3" color="text.muted">
                        {list.map(([name, dollars]) => (
                          <Box as="li" key={name} display="flex" justifyContent="space-between">
                            <span>{versionLabel(name, s.name)}</span> <span>{share(dollars)}</span>
                          </Box>
                        ))}
                      </Box>
                    )}
                  </li>
                )
              })}
          </Box>
        </Box>
      ),
    },
  ]
}
