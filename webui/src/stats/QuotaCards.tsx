import { Box, Flex, Text } from "@chakra-ui/react"
import type { StatsLimitBurns, StatsQuotaReading } from "../generated/server"
import { DayLabels, WeekBand } from "../ui/day-chart/axis"
import { chartColorVar, type ChartColor } from "../ui/day-chart/colors"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import { CHART_HEIGHT } from "../ui/day-chart/slots"
import type { ChartCard } from "../ui/stat-card/StatCard"

const MAX_QUOTA = 100

function QuotaPlot({
  axis,
  color,
  readings,
}: {
  axis: DayAxis
  color: ChartColor
  readings: StatsQuotaReading[]
}) {
  const places = axis.days.length + axis.comingDays.length
  const path = readings
    .map((reading, i) => {
      const x = reading.day_offset
      const y = MAX_QUOTA - Math.max(0, Math.min(MAX_QUOTA, reading.used_percentage))
      const previous = readings[i - 1]
      // A gap of more than a day leaves separate observations on the chart.
      if (!previous || x - previous.day_offset > 1) return `M ${x} ${y} h 0`
      return `L ${x} ${y}`
    })
    .join(" ")

  return (
    <Flex gap="2" role="img" aria-label="Reported quota used, from 0% to 100%">
      <Flex
        direction="column"
        justify="space-between"
        h={`${CHART_HEIGHT}px`}
        fontSize="xs"
        color="text.dim"
        textAlign="right"
      >
        <Text>100%</Text>
        <Text>0%</Text>
      </Flex>
      <Box flex="1" minW="0">
        <Box
          position="relative"
          h={`${CHART_HEIGHT}px`}
          borderBlockWidth="1px"
          borderColor="border"
        >
          <WeekBand axis={axis} />
          <svg
            aria-hidden
            width="100%"
            height="100%"
            viewBox={`0 0 ${places} ${MAX_QUOTA}`}
            preserveAspectRatio="none"
            style={{ position: "absolute", inset: 0, overflow: "visible" }}
          >
            <path
              d={path}
              fill="none"
              stroke={chartColorVar(color)}
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              vectorEffect="non-scaling-stroke"
            />
          </svg>
        </Box>
        <DayLabels axis={axis} />
      </Box>
    </Flex>
  )
}

const QUOTA_CARDS = [
  ["claude_weekly", "claude-weekly-quota", "Claude weekly quota", "blue"],
  ["codex_weekly", "codex-weekly-quota", "Codex weekly quota", "purple"],
  ["claude_5h", "claude-5h-quota", "Claude 5-hour quota", "blue"],
  ["codex_5h", "codex-5h-quota", "Codex 5-hour quota", "purple"],
] as const

export function quotaCards(burns: StatsLimitBurns, axis: DayAxis, project: string): ChartCard[] {
  return QUOTA_CARDS.map(([key, id, title, color]) => {
    const readings = burns[key].readings ?? []
    const latest = readings.at(-1)
    return {
      id,
      "data-mock-part": id,
      title,
      axis,
      series: [],
      partial: false,
      headline: latest ? `${latest.used_percentage}%` : "—",
      small: latest ? "Latest reading in range" : "No readings in range",
      plot: <QuotaPlot axis={axis} color={color} readings={readings} />,
      footer: project ? (
        <Text fontSize="xs" color="text.dim">
          All projects · account-wide quota
        </Text>
      ) : undefined,
    }
  })
}
