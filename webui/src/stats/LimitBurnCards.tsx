import { Box, Text } from "@chakra-ui/react"
import {
  LimitForecastProjected,
  type StatsLimitBurn,
  type StatsLimitBurns,
} from "../generated/server"
import { forecastLine } from "../usage/format"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import { dayLabel } from "../ui/day-chart/dayLabel"
import type { ChartCard } from "../ui/stat-card/StatCard"

const points = (n: number) => String(Math.round(n))

function limitBurnCard({
  id,
  mockPart,
  title,
  color,
  burn,
  axis,
  weekly,
  project,
}: {
  id: string
  mockPart: string
  title: string
  color: "blue" | "purple"
  burn: StatsLimitBurn
  axis: DayAxis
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
    "data-mock-part": mockPart,
    title,
    axis,
    partial,
    headline: (
      <>
        {points(burn.sum)}{" "}
        <Text as="span" fontSize="xs" fontWeight="normal" color="text.muted">
          quota percentage points
        </Text>
      </>
    ),
    small: `${points(burn.average)} quota percentage points/day${startsNote(burn.start_day)}`,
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
        {project && <AllProjectsNote />}
      </>
    ),
  }
}

export function AllProjectsNote() {
  return (
    <>
      <Text as="span" fontSize="xs" color="text.dim" display="block" mt="1">
        All projects
      </Text>
      <Text fontSize="xs" color="text.dim">
        The limit counts all use on your account
      </Text>
    </>
  )
}

/** " · starts Oct 12" for a card whose history begins inside the range. */
export const startsNote = (startDay: string | undefined): string =>
  startDay === undefined ? "" : ` · starts ${dayLabel(startDay)}`

export function limitBurnCards({
  axis,
  burns,
  project,
}: {
  axis: DayAxis
  burns: StatsLimitBurns
  project: string
}): ChartCard[] {
  const card = (
    id: string,
    mockPart: string,
    title: string,
    color: "blue" | "purple",
    burn: StatsLimitBurn,
    weekly: boolean,
  ) => limitBurnCard({ id, mockPart, title, color, burn, axis, weekly, project })
  const { claude_weekly, codex_weekly, claude_5h, codex_5h } = burns
  // The ids are stored as pins; the mock spells "5-hour" out.
  return [
    card(
      "claude-weekly-burn",
      "claude-weekly-burn",
      "Claude weekly burn",
      "blue",
      claude_weekly,
      true,
    ),
    card(
      "codex-weekly-burn",
      "codex-weekly-burn",
      "Codex weekly burn",
      "purple",
      codex_weekly,
      true,
    ),
    card("claude-5h-burn", "claude-5-hour-burn", "Claude 5-hour burn", "blue", claude_5h, false),
    card("codex-5h-burn", "codex-5-hour-burn", "Codex 5-hour burn", "purple", codex_5h, false),
  ]
}
