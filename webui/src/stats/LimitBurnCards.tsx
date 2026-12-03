import { Box, Text } from "@chakra-ui/react"
import {
  LimitForecastProjected,
  type StatsLimitBurn,
  type StatsLimitBurns,
} from "../generated/server"
import { forecastLine } from "../usage/format"
import { dayLabel } from "../ui/day-chart/dayLabel"
import { StatCard } from "../ui/stat-card/StatCard"

const points = (n: number) => String(Math.round(n))

function LimitBurnCard({
  title,
  color,
  burn,
  days,
  range,
  comingDays,
  weekly,
  project,
}: {
  range?: number
  comingDays?: string[]
  title: string
  color: "blue" | "purple"
  burn: StatsLimitBurn
  days: string[]
  weekly: boolean
  project: string
}) {
  const values = burn.days.map((d) => (d.no_data ? null : d.burn))
  const showPace = weekly && burn.forecast?.status === LimitForecastProjected
  const forecast = weekly ? forecastLine(burn.forecast) : undefined
  const dayNotes = burn.days.map((d) => (d.reset_day ? ["↺ window reset"] : undefined))
  const partial = burn.start_day !== undefined

  return (
    <StatCard
      title={title}
      days={days}
      range={range}
      comingDays={comingDays}
      partial={partial}
      headline={
        <>
          {points(burn.sum)}{" "}
          <Text as="span" fontSize="xs" fontWeight="normal" color="text.muted">
            quota percentage points
          </Text>
        </>
      }
      small={`${points(burn.average)} quota percentage points/day${partial ? ` · starts ${dayLabel(burn.start_day!)}` : ""}`}
      series={[{ key: "burn", label: "Quota percentage points", color, values }]}
      dayNotes={dayNotes}
      // Quota points stay raw; the StatCard default would round and group them.
      formatValue={String}
      footer={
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
      }
    />
  )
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
}) {
  const card = (title: string, color: "blue" | "purple", burn: StatsLimitBurn, weekly: boolean) => (
    <LimitBurnCard
      title={title}
      color={color}
      burn={burn}
      days={days}
      range={range}
      comingDays={comingDays}
      weekly={weekly}
      project={project}
    />
  )
  return (
    <>
      {card("Claude weekly burn", "blue", burns.claude_weekly, true)}
      {card("Codex weekly burn", "purple", burns.codex_weekly, true)}
      {card("Claude 5-hour burn", "blue", burns.claude_5h, false)}
      {card("Codex 5-hour burn", "purple", burns.codex_5h, false)}
    </>
  )
}
