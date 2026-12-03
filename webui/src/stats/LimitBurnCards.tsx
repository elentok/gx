import { Box, Text } from "@chakra-ui/react"
import {
  LimitForecastProjected,
  type StatsLimitBurn,
  type StatsLimitBurns,
} from "../generated/server"
import { forecastLine } from "../usage/format"
import { dayLabel } from "../ui/day-chart/dayLabel"
import type { ChartCard } from "../ui/stat-card/StatCard"

const points = (n: number) => String(Math.round(n))

function limitBurnCard({
  id,
  title,
  color,
  burn,
  days,
  range,
  comingDays,
  weekly,
  project,
}: {
  id: string
  range?: number
  comingDays?: string[]
  title: string
  color: "blue" | "purple"
  burn: StatsLimitBurn
  days: string[]
  weekly: boolean
  project: string
}): ChartCard {
  const values = burn.days.map((d) => (d.no_data ? null : d.burn))
  const showPace = weekly && burn.forecast?.status === LimitForecastProjected
  const forecast = weekly ? forecastLine(burn.forecast) : undefined
  const dayNotes = burn.days.map((d) => (d.reset_day ? ["↺ window reset"] : undefined))
  const partial = burn.start_day !== undefined

  return {
    id,
    title,
    days,
    range,
    comingDays,
    partial,
    headline: (
      <>
        {points(burn.sum)}{" "}
        <Text as="span" fontSize="xs" fontWeight="normal" color="text.muted">
          quota percentage points
        </Text>
      </>
    ),
    small: `${points(burn.average)} quota percentage points/day${partial ? ` · starts ${dayLabel(burn.start_day!)}` : ""}`,
    series: [{ key: "burn", label: "Quota percentage points", color, values }],
    dayNotes,
    // Quota points stay raw; the StatCard default would round and group them.
    formatValue: String,
    footer: (
      <>
        {weekly ? (
          <Box
            display="flex"
            justifyContent="space-between"
            gap="3"
            mt="1"
            fontSize="xs"
            color="text.muted"
          >
            {showPace ? (
              <span>
                7-day average: {points(burn.forecast!.pace)} quota percentage points a day
              </span>
            ) : (
              <span />
            )}
            {forecast && (
              <span
                style={
                  forecast.warn ? { color: "var(--chakra-colors-tone-deadlocked-fg)" } : undefined
                }
              >
                {forecast.text}
              </span>
            )}
          </Box>
        ) : (
          <Text fontSize="xs" color="text.muted" mt="1">
            Reset days are marked ↺ in the tooltip.
          </Text>
        )}
        {project && (
          <>
            <Text as="span" fontSize="xs" color="text.dim" display="block" mt="1">
              All projects
            </Text>
            <Text fontSize="xs" color="text.dim">
              The limit counts all use on your account
            </Text>
          </>
        )}
      </>
    ),
  }
}

export function LimitBurnCards({
  days,
  range,
  comingDays,
  burns,
  project,
}: {
  days: string[]
  range?: number
  comingDays?: string[]
  burns: StatsLimitBurns
  project: string
}): ChartCard[] {
  const card = (
    id: string,
    title: string,
    color: "blue" | "purple",
    burn: StatsLimitBurn,
    weekly: boolean,
  ) => limitBurnCard({ id, title, color, burn, days, range, comingDays, weekly, project })
  return [
    card("claude-weekly-burn", "Claude weekly burn", "blue", burns.claude_weekly, true),
    card("codex-weekly-burn", "Codex weekly burn", "purple", burns.codex_weekly, true),
    card("claude-5h-burn", "Claude 5-hour burn", "blue", burns.claude_5h, false),
    card("codex-5h-burn", "Codex 5-hour burn", "purple", burns.codex_5h, false),
  ]
}
