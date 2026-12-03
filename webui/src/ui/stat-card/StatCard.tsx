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

// A StatCard as data, so a page can move it by id.
export type ChartCard = { id: string } & ComponentProps<typeof StatCard>

interface StatCardProps {
  title: string
  titleControl?: ComponentProps<typeof Card>["titleControl"]
  "data-mock-part"?: ComponentProps<typeof Card>["data-mock-part"]
  // The data days only; coming days stay out of the series, the "partial" badge and the average.
  days: string[]
  series: DaySeries[]
  range?: ComponentProps<typeof DayChart>["range"]
  comingDays?: ComponentProps<typeof DayChart>["comingDays"]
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
  titleControl,
  "data-mock-part": mockPart,
  days,
  series,
  chart = "bars",
  folded,
  headline,
  small,
  partial: partialOverride,
  footer,
  range,
  comingDays,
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
    <Card title={title} titleControl={titleControl} tightTitle data-mock-part={mockPart}>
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
        <LineChart
          days={days}
          range={range}
          comingDays={comingDays}
          color={series[0].color}
          values={series[0].values}
        />
      ) : (
        <DayChart
          days={days}
          series={series}
          range={range}
          comingDays={comingDays}
          kind={chart}
          folded={folded}
          dayStyles={dayStyles}
          dayColors={dayColors}
          dayNotes={dayNotes}
          extraRows={extraRows}
          formatValue={formatValue}
        />
      )}
      {legend.length > 1 && (
        <Box
          as="ul"
          display="flex"
          columnGap="3"
          rowGap="0"
          flexWrap="wrap"
          mt="1"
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
