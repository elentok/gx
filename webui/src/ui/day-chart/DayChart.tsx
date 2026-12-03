import { Box, chakra, Text } from "@chakra-ui/react"
import { useId, useState, type ReactNode } from "react"

// The color tokens under `chart` in the theme.
export const CHART_COLORS = [
  "blue",
  "purple",
  "pink",
  "cyan",
  "light-gray",
  "gray",
  "green",
  "blue-green",
  "amber",
  "orange",
  "red",
  "sand",
] as const

export type ChartColor = (typeof CHART_COLORS)[number]

export const chartColorVar = (color: ChartColor) => `var(--chakra-colors-chart-${color})`

export interface DaySeries {
  key: string
  label: string
  color: ChartColor
  // One value per day; null means no data for that day.
  values: (number | null)[]
}

// "dim" draws a lighter bar; "hatch" draws it lighter with diagonal stripes over it.
export type DayStyle = "dim" | "hatch"

export interface ExtraRow {
  label: string
  value: string
}

// "stacked" and "side-by-side" share one scale; "diverging" draws the second series below the baseline.
export type DayChartKind = "bars" | "stacked" | "side-by-side" | "diverging"

interface DayChartProps {
  days: string[]
  series: DaySeries[]
  kind?: DayChartKind
  // Series the chart folded into "other": listed in the tooltip, never drawn.
  folded?: Omit<DaySeries, "color">[]
  height?: number
  // Per-day extras, indexed like `days`: a bar style and color, tooltip notes and extra tooltip rows.
  dayStyles?: (DayStyle | undefined)[]
  // A day's color wins over the series color, for cards that judge each day on its own.
  dayColors?: (ChartColor | undefined)[]
  dayNotes?: (string[] | undefined)[]
  extraRows?: (ExtraRow[] | undefined)[]
  formatValue?: (value: number) => string
}

const SLOT = 10
const BAR = 8
const DIM_OPACITY = 0.45

export function DayChart({
  days,
  series,
  kind = "bars",
  folded = [],
  height = 110,
  dayStyles,
  dayColors,
  dayNotes,
  extraRows,
  formatValue = String,
}: DayChartProps) {
  const patternId = useId()
  const [hover, setHover] = useState<number | null>(null)
  const width = days.length * SLOT
  const noData = (i: number) => series.every((s) => s.values[i] === null)
  const val = (s: DaySeries, i: number) => s.values[i] ?? 0

  let up = 1
  let down = 0
  days.forEach((_, i) => {
    if (kind === "stacked")
      up = Math.max(
        up,
        series.reduce((a, s) => a + val(s, i), 0),
      )
    else if (kind === "diverging") {
      up = Math.max(up, val(series[0], i))
      down = Math.max(down, val(series[1], i))
    } else up = Math.max(up, ...series.map((s) => val(s, i)))
  })
  const baseY = (height * up) / (up + down)
  const scale = baseY / up

  const marks: ReactNode[] = []
  days.forEach((_, i) => {
    const x = i * SLOT
    if (noData(i)) {
      marks.push(
        <rect
          key={`nd${days[i]}`}
          data-nodata={i}
          x={x}
          y={0}
          width={BAR}
          height={height}
          fill={`url(#${patternId})`}
        />,
      )
      return
    }
    const style = dayStyles?.[i]
    const bar = (s: DaySeries, bx: number, y: number, w: number, h: number, below = false) =>
      h > 0 && (
        <g key={`${days[i]}-${s.key}`}>
          <rect
            data-bar={i}
            data-series={s.key}
            data-below={below || undefined}
            data-style={style}
            x={bx}
            y={y}
            width={w}
            height={h}
            fill={chartColorVar(dayColors?.[i] ?? s.color)}
            opacity={style ? DIM_OPACITY : undefined}
          />
          {style === "hatch" && (
            <rect data-hatch={i} x={bx} y={y} width={w} height={h} fill={`url(#${patternId})`} />
          )}
        </g>
      )
    if (kind === "side-by-side") {
      const w = BAR / series.length
      series.forEach((s, si) => {
        marks.push(bar(s, x + si * w, baseY - val(s, i) * scale, w, val(s, i) * scale))
      })
    } else if (kind === "diverging") {
      const [add, rem] = series
      marks.push(bar(add, x, baseY - val(add, i) * scale, BAR, val(add, i) * scale))
      marks.push(bar(rem, x, baseY, BAR, val(rem, i) * scale, true))
    } else {
      let y = baseY
      series.forEach((s) => {
        const h = val(s, i) * scale
        y -= h
        marks.push(bar(s, x, y, BAR, h))
      })
    }
  })

  const rows =
    hover === null
      ? []
      : [
          ...series.map((s) => ({ ...s, color: dayColors?.[hover] ?? s.color })),
          ...folded.map((f) => ({ ...f, color: "gray" as const })),
        ]
  const fmtValue = (v: number | null | undefined) =>
    v === null || v === undefined ? "no data" : formatValue(v)

  return (
    <Box position="relative" w="full" minW="0" onMouseLeave={() => setHover(null)}>
      <svg
        role="img"
        aria-label={series.map((s) => s.label).join(", ")}
        viewBox={`0 0 ${width} ${height}`}
        preserveAspectRatio="none"
        width="100%"
        height={height}
        style={{ display: "block" }}
      >
        <defs>
          <pattern
            id={patternId}
            width="3"
            height="3"
            patternUnits="userSpaceOnUse"
            patternTransform="rotate(45)"
          >
            <line
              x1="0"
              y1="0"
              x2="0"
              y2="3"
              stroke="var(--chakra-colors-tone-muted-fg)"
              strokeWidth="1"
            />
          </pattern>
        </defs>
        <line
          data-baseline
          x1={0}
          x2={width}
          y1={baseY}
          y2={baseY}
          stroke="var(--chakra-colors-border)"
        />
        {marks}
      </svg>
      {/* Native buttons: an SVG rect cannot be a real control. They sit over the bars, one per day slot. */}
      <Box position="absolute" inset="0" display="flex">
        {days.map((d, i) => (
          <chakra.button
            type="button"
            key={d}
            flex="1"
            minW="0"
            aria-pressed={hover === i}
            aria-label={d}
            data-hit={i}
            bg="transparent"
            onMouseEnter={() => setHover(i)}
            onClick={() => setHover(hover === i ? null : i)}
            onKeyDown={(e) => {
              if (e.key !== "Enter" && e.key !== " ") return
              e.preventDefault()
              setHover(hover === i ? null : i)
            }}
          />
        ))}
      </Box>
      {hover !== null && (
        <Box
          role="tooltip"
          position="absolute"
          top="0"
          left={`${((hover + 0.5) / days.length) * 100}%`}
          transform={hover > days.length / 2 ? "translateX(-100%)" : undefined}
          bg="surface.raised"
          borderWidth="1px"
          borderColor="border"
          borderRadius="box"
          px="2"
          py="1"
          fontSize="xs"
          pointerEvents="none"
          zIndex={1}
        >
          <Text color="text.muted">{days[hover]}</Text>
          {noData(hover) ? (
            <Text color="text.dim">no data</Text>
          ) : (
            rows.map((s) => (
              <Text key={s.key} whiteSpace="nowrap">
                <Box
                  as="span"
                  display="inline-block"
                  w="8px"
                  h="8px"
                  borderRadius="tiny"
                  mr="1"
                  style={{ background: chartColorVar(s.color) }}
                />
                {s.label}: {fmtValue(s.values[hover])}
              </Text>
            ))
          )}
          {!noData(hover) &&
            extraRows?.[hover]?.map((r) => (
              <Text key={r.label} whiteSpace="nowrap">
                {r.label}: {r.value}
              </Text>
            ))}
          {dayNotes?.[hover]?.map((note) => (
            <Text key={note} color="text.dim" whiteSpace="nowrap">
              {note}
            </Text>
          ))}
        </Box>
      )}
    </Box>
  )
}
