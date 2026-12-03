import { Box, Text } from "@chakra-ui/react"
import type { ComponentProps, ReactNode } from "react"
import {
  chartColorVar,
  DayChart,
  type ChartColor,
  type DayChartKind,
  type DaySeries,
} from "../day-chart/DayChart"
import { LineChart } from "../day-chart/LineChart"
import { Card } from "../card/Card"
import { exactCount, shortCount } from "./format"

interface StatCardProps {
  title: string
  days: string[]
  series: DaySeries[]
  chart?: DayChartKind | "line"
  // Series folded into another one: listed in the hover tooltip, never drawn or counted.
  folded?: ComponentProps<typeof DayChart>["folded"]
  // Overrides for the special cards; the defaults are the sum and the daily average over days with data.
  headline?: ReactNode
  small?: ReactNode
  // Overrides the "some day has no data" rule for the "partial" badge.
  partial?: boolean
  // Rendered under the legend.
  footer?: ReactNode
  // For a single-series card whose title already names the series.
  hideLegend?: boolean
  // For a card whose colors do not stand for its series; the default lists the series.
  legend?: { label: string; color: ChartColor }[]
  // Per-day bar styles and colors, tooltip notes and extra tooltip rows; see DayChart.
  dayStyles?: ComponentProps<typeof DayChart>["dayStyles"]
  dayColors?: ComponentProps<typeof DayChart>["dayColors"]
  dayNotes?: ComponentProps<typeof DayChart>["dayNotes"]
  extraRows?: ComponentProps<typeof DayChart>["extraRows"]
  formatValue?: ComponentProps<typeof DayChart>["formatValue"]
}

export function StatCard({
  title,
  days,
  series,
  chart = "bars",
  folded,
  headline,
  small,
  partial: partialOverride,
  footer,
  hideLegend,
  legend = series,
  dayStyles,
  dayColors,
  dayNotes,
  extraRows,
  formatValue = exactCount,
}: StatCardProps) {
  const hasData = (i: number) => series.some((s) => s.values[i] !== null)
  const dataDays = days.filter((_, i) => hasData(i)).length
  const partial = partialOverride ?? dataDays < days.length
  const total = series.reduce((a, s) => a + s.values.reduce<number>((b, v) => b + (v ?? 0), 0), 0)
  const average = dataDays === 0 ? 0 : total / dataDays

  return (
    <Card title={title}>
      <Box display="flex" alignItems="baseline" gap="2">
        <Text fontSize="2xl" fontWeight="semibold">
          {headline ?? shortCount(total)}
        </Text>
        {partial && (
          <Text as="span" fontSize="xs" color="text.dim">
            partial
          </Text>
        )}
      </Box>
      <Text fontSize="xs" color="text.muted" mb="2">
        {small ?? `${shortCount(average)}/day`}
      </Text>
      {chart === "line" ? (
        <LineChart days={days} color={series[0].color} values={series[0].values} />
      ) : (
        <DayChart
          days={days}
          series={series}
          kind={chart}
          folded={folded}
          dayStyles={dayStyles}
          dayColors={dayColors}
          dayNotes={dayNotes}
          extraRows={extraRows}
          formatValue={formatValue}
        />
      )}
      {!hideLegend && (
        <Box
          as="ul"
          display="flex"
          gap="3"
          flexWrap="wrap"
          mt="2"
          fontSize="xs"
          listStyleType="none"
          aria-label="Legend"
        >
          {legend.map((entry) => (
            <li key={entry.label}>
              <Box
                as="span"
                display="inline-block"
                w="8px"
                h="8px"
                borderRadius="tiny"
                mr="1"
                style={{ background: chartColorVar(entry.color) }}
              />
              {entry.label}
            </li>
          ))}
        </Box>
      )}
      {footer}
    </Card>
  )
}
