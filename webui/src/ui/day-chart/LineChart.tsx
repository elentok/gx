import { Box } from "@chakra-ui/react"
import { DayLabels, WeekBand } from "./axis"
import { chartColorVar, type ChartColor } from "./colors"
import { Baseline, CHART_HEIGHT, NoDataMark, slotCenter, Slots } from "./slots"

const RADIUS = 2.5
// Room under a zero point, which sits on the baseline.
const BASE_Y = CHART_HEIGHT - RADIUS

interface LineChartProps {
  days: string[]
  color: ChartColor
  // One value per day; null means no data for that day and leaves a gap in the line.
  values: (number | null)[]
  range?: number
  comingDays?: string[]
}

export function LineChart({ days, color, values, range, comingDays = [] }: LineChartProps) {
  const places = days.length + comingDays.length
  const max = Math.max(1, ...values.map((v) => v ?? 0))
  const y = (v: number) => BASE_Y - (v / max) * (BASE_Y - RADIUS)
  const x = (i: number) => slotCenter(i, places)

  return (
    <Box w="full" minW="0">
      <Box role="img" aria-label="Trend line" position="relative" h={`${CHART_HEIGHT}px`}>
        <WeekBand places={places} range={range} />
        <Baseline y={BASE_Y} />
        <Slots places={places} range={range}>
          {(i) => (values[i] === null ? <NoDataMark day={i} baseY={BASE_Y} /> : null)}
        </Slots>
        {/* Percent coordinates, one segment per pair: a polyline takes no percentages. */}
        <svg
          aria-hidden
          width="100%"
          height={CHART_HEIGHT}
          style={{ position: "absolute", inset: 0, overflow: "visible" }}
        >
          {values.map((v, i) => {
            const prev = values[i - 1]
            if (v === null || prev === null || prev === undefined) return null
            return (
              <line
                key={days[i]}
                data-segment={i}
                x1={x(i - 1)}
                y1={y(prev)}
                x2={x(i)}
                y2={y(v)}
                stroke={chartColorVar(color)}
                strokeWidth="1.5"
              />
            )
          })}
          {values.map((v, i) =>
            v === null ? null : (
              <circle
                key={days[i]}
                data-point={i}
                cx={x(i)}
                cy={y(v)}
                r={RADIUS}
                fill={chartColorVar(color)}
              />
            ),
          )}
        </svg>
      </Box>
      <DayLabels days={days} comingDays={comingDays} range={range} />
    </Box>
  )
}
