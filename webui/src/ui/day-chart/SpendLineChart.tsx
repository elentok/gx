import { Box } from "@chakra-ui/react"
import { chartColorVar } from "./colors"
import { Baseline, CHART_HEIGHT } from "./slots"

const RADIUS = 2.5
const BASE_Y = CHART_HEIGHT - 1
// Room above the higher of the limit and the amount used.
const HEADROOM = 1.1

export interface SpendPoint {
  /** Epoch seconds. */
  at: number
  value: number
}

interface SpendLineChartProps {
  /** The samples gx saw, oldest first. The line starts at the first one. */
  samples: SpendPoint[]
  limit: number
  /** Epoch seconds of the left and right edge. */
  start: number
  end: number
  /** Where the dashed forecast line ends; it starts at the last sample. */
  forecast?: SpendPoint
}

/** Total spent against a flat limit over timed samples. Coordinates are percents, so a dot stays round. */
export function SpendLineChart({ samples, limit, start, end, forecast }: SpendLineChartProps) {
  const span = Math.max(1, end - start)
  const top = Math.max(limit, ...samples.map((s) => s.value), 1) * HEADROOM
  const x = (at: number) => `${Math.min(100, Math.max(0, ((at - start) / span) * 100))}%`
  const y = (v: number) => BASE_Y - (v / top) * (BASE_Y - RADIUS)
  const last = samples[samples.length - 1]
  const color = chartColorVar("blue")

  return (
    <Box role="img" aria-label="Spend over the period" position="relative" h={`${CHART_HEIGHT}px`}>
      <Baseline y={BASE_Y} />
      <svg
        aria-hidden
        width="100%"
        height={CHART_HEIGHT}
        style={{ position: "absolute", inset: 0, overflow: "visible" }}
      >
        <line
          data-part="limit"
          x1="0%"
          x2="100%"
          y1={y(limit)}
          y2={y(limit)}
          stroke="var(--chakra-colors-tone-deadlocked-fg)"
          strokeWidth="1"
          vectorEffect="non-scaling-stroke"
          strokeDasharray="2 3"
        />
        {samples.slice(1).map((s, i) => (
          <line
            key={s.at}
            data-part="spent"
            data-segment={i}
            x1={x(samples[i].at)}
            y1={y(samples[i].value)}
            x2={x(s.at)}
            y2={y(s.value)}
            stroke={color}
            strokeWidth="1.5"
          />
        ))}
        {last && forecast && (
          <line
            data-part="forecast"
            x1={x(last.at)}
            y1={y(last.value)}
            x2={x(forecast.at)}
            y2={y(forecast.value)}
            stroke={color}
            strokeWidth="1.5"
            vectorEffect="non-scaling-stroke"
            strokeDasharray="4 4"
          />
        )}
        {last && (
          <circle data-part="dot" cx={x(last.at)} cy={y(last.value)} r={RADIUS} fill={color} />
        )}
      </svg>
    </Box>
  )
}
