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
export type ChartCard = { id: string; "data-mock-part": string } & ComponentProps<typeof StatCard>

interface StatCardProps {
  title: string
  titleControl?: ComponentProps<typeof Card>["titleControl"]
  "data-mock-part"?: ComponentProps<typeof Card>["data-mock-part"]
  // Coming days stay out of the series, the "partial" badge and the average.
  axis: ComponentProps<typeof DayChart>["axis"]
  series: DaySeries[]
  chart?: DayChartKind | "line"
  plot?: ReactNode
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
  scaleFormat?: ComponentProps<typeof DayChart>["scaleFormat"]
}

export function StatCard({
  title,
  titleControl,
  "data-mock-part": mockPart,
  axis,
  series,
  chart = "bars",
  plot,
  folded,
  headline,
  small,
  partial: partialOverride,
  footer,
  legend = series,
  dayStyles,
  dayColors,
  dayNotes,
  extraRows,
  formatValue = exactCount,
  scaleFormat,
}: StatCardProps) {
  const hasData = (i: number) => series.some((s) => s.values[i] !== null)
  const dataDays = axis.days.filter((_, i) => hasData(i)).length
  const partial = partialOverride ?? dataDays < axis.days.length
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
      {plot ??
        (chart === "line" ? (
          <LineChart axis={axis} lines={series} />
        ) : (
          <DayChart
            axis={axis}
            series={series}
            kind={chart}
            folded={folded}
            dayStyles={dayStyles}
            dayColors={dayColors}
            dayNotes={dayNotes}
            extraRows={extraRows}
            formatValue={formatValue}
            scaleFormat={scaleFormat}
          />
        ))}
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
