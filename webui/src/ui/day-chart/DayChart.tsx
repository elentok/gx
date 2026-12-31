import { Box, chakra, Text } from "@chakra-ui/react"
import { useRef, useState, type CSSProperties, type ReactNode } from "react"
import { DayLabels, WeekBand } from "./axis"
import { chartColorVar, type ChartColor } from "./colors"
import type { DayAxis } from "./dayAxis"
import { Baseline, CHART_HEIGHT, NoDataMark, slotRow, Slots } from "./slots"

export { CHART_COLORS, chartColorVar, type ChartColor } from "./colors"

export interface DaySeries {
  key: string
  label: string
  color: ChartColor
  // One value per day; null means no data for that day.
  values: (number | null)[]
  // Per day, the popup's own text for this series and lines under it. A day without one is not listed.
  tips?: ({ label?: string; value: string; lines: string[] } | undefined)[]
}

// "dim" draws a lighter bar with an outline in the full color; "dot" marks the day under its label.
export type DayStyle = "dim" | "dot"

export interface ExtraRow {
  label: string
  value: string
}

// "stacked" and "side-by-side" share one scale; "diverging" draws the second series below the baseline.
export type DayChartKind = "bars" | "stacked" | "side-by-side" | "diverging"

interface DayChartProps {
  axis: DayAxis
  series: DaySeries[]
  kind?: DayChartKind
  // Series the chart folded into "other": listed in the tooltip, never drawn.
  folded?: Omit<DaySeries, "color">[]
  // Per-day extras, indexed like `axis.days`: a bar style and color, tooltip notes and extra tooltip rows.
  dayStyles?: (DayStyle | undefined)[]
  // A day's color wins over the series color, for cards that judge each day on its own.
  dayColors?: (ChartColor | undefined)[]
  dayNotes?: (string[] | undefined)[]
  extraRows?: (ExtraRow[] | undefined)[]
  formatValue?: (value: number) => string
  // Draws a scale with gridlines, its labels written by this. For "bars" and "stacked" only.
  scaleFormat?: (value: number) => string
}

const MIN_BAR = 2
const DIM_OPACITY = 0.45
// Left free above and below a refitted chart, so that float rounding cannot push a bar outside.
const FIT_SLACK = 0.01
const FIT_STEPS = 40
// The room left of the plot for the scale's labels.
const SCALE_GUTTER = 36
const SCALE_STEPS = 4

// Round steps from 0 to the first one that holds `max`.
function scaleTicks(max: number) {
  const raw = (max || 1) / SCALE_STEPS
  const unit = 10 ** Math.floor(Math.log10(raw))
  const step = unit * [1, 2, 5, 10].find((m) => m * unit >= raw)!
  return Array.from({ length: Math.ceil((max || 1) / step) + 1 }, (_, i) => i * step)
}

const heightAt = (value: number, scale: number) =>
  value > 0 ? Math.max(MIN_BAR, value * scale) : 0
const sum = (values: number[]) => values.reduce((a, v) => a + v, 0)

// MIN_BAR makes small bars taller than their value, so the larger bars have to give that room back.
// One lower scale for all days keeps the days comparable.
function fitScale(upStacks: number[][], downStacks: number[][]) {
  const up = Math.max(1, ...upStacks.map(sum))
  const down = Math.max(0, ...downStacks.map(sum))
  const extent = (stacks: number[][], tallest: number, scale: number) =>
    Math.max(tallest * scale, ...stacks.map((st) => sum(st.map((v) => heightAt(v, scale)))))
  const height = (scale: number) => extent(upStacks, up, scale) + extent(downStacks, down, scale)

  const natural = CHART_HEIGHT / (up + down)
  if (height(natural) <= CHART_HEIGHT + FIT_SLACK)
    return { scale: natural, baseY: (CHART_HEIGHT * up) / (up + down) }
  let low = 0
  let high = natural
  for (let step = 0; step < FIT_STEPS; step++) {
    const mid = (low + high) / 2
    if (height(mid) <= CHART_HEIGHT - FIT_SLACK) low = mid
    else high = mid
  }
  return { scale: low, baseY: extent(upStacks, up, low) + FIT_SLACK / 2 }
}

// How far the popup may reach left of the chart, into the card's padding and the page's margin.
const POPUP_SPILL = 24

// The popup sits beside the hovered place, so it never hides that day's bar. The first places have
// no room before them. "safe" keeps a popup that is too wide at the spill limit, not off the page.
function popupPlace(i: number, places: number): CSSProperties {
  if (i < places / 4) return { left: `${((i + 1) / places) * 100}%` }
  return {
    left: -POPUP_SPILL,
    width: `calc(${(i / places) * 100}% + ${POPUP_SPILL}px)`,
    justifyContent: "safe flex-end",
  }
}

// Share of the day's slot and the widest a column of bars gets.
function columnSize(kind: DayChartKind, count: number) {
  if (kind !== "side-by-side") return { w: "70%", maxW: "22px" }
  return { w: count > 2 ? "28%" : "40%", maxW: "11px" }
}

export function DayChart({
  axis,
  series,
  kind = "bars",
  folded = [],
  dayStyles,
  dayColors,
  dayNotes,
  extraRows,
  formatValue = String,
  scaleFormat,
}: DayChartProps) {
  const [hover, setHover] = useState<number | null>(null)
  // A tap sends pointerdown, mouseenter and then click, so the click must not close what the same
  // tap's mouseenter opened.
  const openAtPress = useRef<boolean | null>(null)
  const { days, comingDays, gap, zeroText } = axis
  const places = days.length + comingDays.length
  const noData = (i: number) => series.every((s) => s.values[i] === null)
  const val = (s: DaySeries, i: number) => s.values[i] ?? 0

  // Each day's segment values on one side of the baseline.
  const upStacks = days.map((_, i) => {
    if (kind === "stacked") return series.map((s) => val(s, i))
    if (kind === "diverging") return [val(series[0], i)]
    return [Math.max(...series.map((s) => val(s, i)))]
  })
  const downStacks = kind === "diverging" ? days.map((_, i) => [val(series[1], i)]) : []
  const ticks = scaleFormat ? scaleTicks(Math.max(0, ...upStacks.map(sum))) : []
  const { scale, baseY } = scaleFormat
    ? { scale: CHART_HEIGHT / ticks[ticks.length - 1], baseY: CHART_HEIGHT }
    : fitScale(upStacks, downStacks)
  const barHeight = (s: DaySeries, i: number) => {
    if (!scaleFormat) return heightAt(val(s, i), scale)
    // Exact heights meet the gridlines. Only a whole day too small to see is drawn taller.
    const value = val(s, i)
    return value > 0 ? value * Math.max(scale, MIN_BAR / sum(upStacks[i])) : 0
  }

  const bar = (s: DaySeries, i: number, y: number, below = false) => {
    const h = barHeight(s, i)
    if (h === 0) return null
    const color = chartColorVar(dayColors?.[i] ?? s.color)
    const dim = dayStyles?.[i] === "dim"
    return (
      <rect
        key={s.key}
        data-bar={i}
        data-series={s.key}
        data-below={below || undefined}
        data-style={dayStyles?.[i]}
        x="0"
        y={y}
        width="100%"
        height={h}
        fill={color}
        fillOpacity={dim ? DIM_OPACITY : undefined}
        stroke={dim ? color : undefined}
        // Half of the stroke is clipped away, which leaves 1px inside the bar. Without
        // fill-box, an SVG shape is clipped to its stroke box, which cuts nothing off.
        strokeWidth={dim ? 2 : undefined}
        style={dim ? { clipPath: "inset(0) fill-box" } : undefined}
      />
    )
  }

  // Each column is its own unscaled SVG, so CSS sets the bar width and nothing stretches.
  const column = (key: string, bars: ReactNode) => (
    <Box key={key} {...columnSize(kind, series.length)}>
      <svg
        aria-hidden
        width="100%"
        height={CHART_HEIGHT}
        style={{ display: "block", overflow: "visible" }}
      >
        {bars}
      </svg>
    </Box>
  )

  const drawDay = (i: number) => {
    if (i >= days.length) return null
    if (noData(i)) return <NoDataMark day={i} baseY={baseY} />
    if (zeroText && series.every((s) => s.values[i] === 0)) {
      return (
        <Text
          data-zero={i}
          position="absolute"
          fontSize="10px"
          lineHeight="1.2"
          color="text.dim"
          style={{ bottom: CHART_HEIGHT - baseY }}
        >
          0
        </Text>
      )
    }
    if (kind === "side-by-side")
      return series.map((s) => column(s.key, bar(s, i, baseY - barHeight(s, i))))
    if (kind === "diverging") {
      const [add, rem] = series
      return column("both", [bar(add, i, baseY - barHeight(add, i)), bar(rem, i, baseY, true)])
    }
    let y = baseY
    return column(
      "stack",
      series.map((s) => {
        y -= barHeight(s, i)
        return bar(s, i, y)
      }),
    )
  }

  const rows =
    hover === null
      ? []
      : [
          ...series
            .filter((s) => !s.tips || s.tips[hover])
            .map((s) => ({ ...s, color: dayColors?.[hover] ?? s.color })),
          ...folded.map((f) => ({ ...f, color: "gray" as const })),
        ]
  const fmtValue = (v: number | null | undefined) =>
    v === null || v === undefined ? "no data" : formatValue(v)

  return (
    <Box
      position="relative"
      minW="0"
      ml={scaleFormat ? `${SCALE_GUTTER}px` : undefined}
      onMouseLeave={() => setHover(null)}
    >
      {ticks.map((t) => (
        <Text
          key={t}
          data-tick={t}
          position="absolute"
          right="100%"
          pr="1"
          fontSize="10px"
          lineHeight="14px"
          whiteSpace="nowrap"
          color="text.dim"
          style={{ top: baseY - t * scale - 7 }}
        >
          {scaleFormat?.(t)}
        </Text>
      ))}
      <Box
        role="img"
        aria-label={series.map((s) => s.label).join(", ")}
        position="relative"
        h={`${CHART_HEIGHT}px`}
      >
        <WeekBand axis={axis} />
        {ticks.length > 0 && (
          <svg
            aria-hidden
            width="100%"
            height={CHART_HEIGHT}
            style={{ position: "absolute", inset: 0, overflow: "visible" }}
          >
            {ticks.slice(1).map((t) => (
              <line
                key={t}
                data-gridline={t}
                x1="0"
                x2="100%"
                y1={baseY - t * scale}
                y2={baseY - t * scale}
                stroke="var(--chakra-colors-border)"
              />
            ))}
          </svg>
        )}
        <Baseline y={baseY} />
        <Slots places={places} gap={gap}>
          {drawDay}
        </Slots>
      </Box>
      <DayLabels axis={axis} />
      {dayStyles?.includes("dot") && (
        <Box aria-hidden mt="2px" style={slotRow(places, gap)}>
          {days.map((d, i) => (
            <Box key={d} display="flex" justifyContent="center" minW="0" h="5px">
              {dayStyles[i] === "dot" && (
                <Box
                  data-dot={i}
                  w="5px"
                  maxW="100%"
                  h="5px"
                  borderRadius="full"
                  style={{ background: chartColorVar("amber") }}
                />
              )}
            </Box>
          ))}
        </Box>
      )}
      {/* Native buttons: an SVG rect cannot be a real control. They sit over the bars, one per data day; coming places get none. */}
      <Box
        position="absolute"
        top="0"
        insetX="0"
        h={`${CHART_HEIGHT}px`}
        style={slotRow(places, gap)}
      >
        {days.map((d, i) => (
          <chakra.button
            type="button"
            key={d}
            minW="0"
            aria-pressed={hover === i}
            aria-label={d}
            data-hit={i}
            bg={hover === i ? "surface.hover" : "transparent"}
            onMouseEnter={() => setHover(i)}
            onPointerDown={() => {
              openAtPress.current = hover === i
            }}
            onClick={() => {
              setHover((openAtPress.current ?? hover === i) ? null : i)
              openAtPress.current = null
            }}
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
          position="absolute"
          top="0"
          display="flex"
          pointerEvents="none"
          zIndex={1}
          style={popupPlace(hover, places)}
        >
          <Box
            role="tooltip"
            flexShrink={0}
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            px="2"
            py="1"
            fontSize="xs"
          >
            <Text color="text.muted">{days[hover]}</Text>
            {noData(hover) ? (
              <Text color="text.dim">no data</Text>
            ) : (
              rows.map((s) => {
                const tip = "tips" in s ? s.tips?.[hover] : undefined
                return (
                  <Box key={s.key} whiteSpace="nowrap">
                    <Text>
                      <Box
                        as="span"
                        display="inline-block"
                        w="8px"
                        h="8px"
                        borderRadius="tiny"
                        mr="1"
                        style={{ background: chartColorVar(s.color) }}
                      />
                      {tip?.label ?? s.label}: {tip?.value ?? fmtValue(s.values[hover])}
                    </Text>
                    {tip?.lines.map((line) => (
                      <Text key={line} pl="3" color="text.muted">
                        {line}
                      </Text>
                    ))}
                  </Box>
                )
              })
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
        </Box>
      )}
    </Box>
  )
}
