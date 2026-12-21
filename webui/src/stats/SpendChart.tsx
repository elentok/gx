import { Box } from "@chakra-ui/react"
import { useEffect, useId, useRef, useState } from "react"
import type { Window } from "../generated/server"
import { chartColorVar } from "../ui/day-chart/DayChart"
import { useDevice } from "../useWide"
import { CoverageBands } from "./CoverageBands"
import { LimitLayer } from "./LimitLayer"
import { exactMoney } from "../ui/stat-card/format"
import { type BarSlot, barSlots, entryColor, groupTotals, type SplitBy } from "./spendBars"
import type { WindowCoverage } from "./spendCoverage"
import { Axes, TICKS } from "./SpendAxes"
import { FONT, type Geometry, Svg, SvgText, TOP } from "./spendGeometry"
import { Legend } from "./SpendLegend"
import { limitModel, percentAt } from "./spendLimit"
import { slotRange, Tooltip } from "./SpendTooltip"
import { ms } from "./spendWindow"

const BOTTOM = 26
/** The plot's rendered height on desktop, whatever the card width. */
const DESKTOP_PLOT_PX = 210
const DESKTOP_H = 250

/** The viewBox height that renders the plot DESKTOP_PLOT_PX tall at this card width; unmeasured keeps the fixed height. */
function desktopHeight(W: number, cardW: number) {
  if (cardW <= 0) return DESKTOP_H
  return Math.round((DESKTOP_PLOT_PX * W) / cardW) + TOP + BOTTOM
}

/** The element's content width, kept current by a ResizeObserver; 0 until measured. */
function useWidth() {
  const ref = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)
  useEffect(() => {
    const el = ref.current
    if (!el || typeof ResizeObserver === "undefined") return
    const observer = new ResizeObserver((entries) => setWidth(entries[0]?.contentRect.width ?? 0))
    observer.observe(el)
    return () => observer.disconnect()
  }, [])
  return [ref, width] as const
}

/** The top of the dollar axis: the biggest slot, rounded up to an even step so the middle label is a round number. */
function axisMax(totals: number[]) {
  const top = Math.max(...totals, 0)
  if (top <= 0) return 1
  const mag = 10 ** Math.floor(Math.log10(top))
  return ([2, 4, 6, 8, 10].find((s) => s * mag >= top) ?? 10) * mag
}

/** Which axis ticks get a label: all of them, or every other one on a phone. */
export function thinTicks(count: number, phone: boolean): Set<number> {
  const step = phone ? 2 : 1
  return new Set(Array.from({ length: count }, (_, i) => i).filter((i) => i % step === 0))
}

/** Back-slanted, against the forward slant of the "No limit reading" band. */
export const NO_DATA_HATCH = "M0 0 L6 6"

export function SpendChart({
  w,
  now,
  coverage,
  group,
  split = "group",
  labels,
  range = false,
  onActivate,
}: {
  /** Called with the bar when a bar with spend is clicked or opened by Enter or Space. */
  onActivate?: (slot: BarSlot) => void
  w: Window
  now: number
  coverage?: WindowCoverage
  /** The Agent group filter; its legend entry stays even with no spend. */
  group?: string
  /** What bars and legend are keyed by. */
  split?: SplitBy
  /** Step key to label, from the read's entries. */
  labels?: Record<string, string>
  /** A custom range card: dollars only, no limit line, axis or reading. */
  range?: boolean
}) {
  const [hover, setHover] = useState<number | null>(null)
  const phone = useDevice() === "phone"
  // The phone viewBox matches the card's width, so the plot keeps its height instead of shrinking.
  const W = phone ? 342 : 1044
  const [ref, cardW] = useWidth()
  const H = phone ? 193 : range ? 250 : desktopHeight(W, cardW)
  const LEFT = phone ? 38 : 48
  const RIGHT = range ? 12 : phone ? 36 : 44
  const daily = w.bar_minutes >= 1440
  const labelled = thinTicks(TICKS + 1, false)
  const hatch = useId()
  // A range card has no limit, so its line model is empty and draws nothing.
  const line = range
    ? { segments: [], outages: [], resets: [], gapMark: false, firstAt: undefined }
    : limitModel(w)
  const slots = barSlots(w)
  const start = ms(w.start)
  const end = ms(w.end)
  const spent = groupTotals(w, split)
  const totals: [string, number][] =
    split === "group" && group && !spent.some(([g]) => g === group) ? [...spent, [group, 0]] : spent
  const order = totals.map(([g]) => g)
  const max = axisMax(slots.map((s) => s.total))
  const plotW = W - LEFT - RIGHT
  const plotH = H - TOP - BOTTOM
  const x = (t: number) => LEFT + ((t - start) / (end - start)) * plotW
  const y = (d: number) => TOP + plotH - (d / max) * plotH
  const yPct = (p: number) => TOP + plotH - (Math.min(p, 100) / 100) * plotH
  const showNow = now >= start && now < end
  const geo: Geometry = {
    x,
    yPct,
    plotH,
    plotW,
    TOP,
    LEFT,
    W,
    phone,
    nowX: showNow ? x(now) : undefined,
  }
  const slot = hover === null ? null : slots[hover]
  const reading = slot ? percentAt(line, slot.to - 1) : undefined

  return (
    <Box mt="3">
      <Box position="relative" ref={ref}>
        <Svg
          viewBox={`0 0 ${W} ${H}`}
          width="100%"
          overflow="visible"
          role="img"
          aria-label={`${w.harness} spend by ${split === "step" ? "step" : "Agent group"}`}
          data-bar-minutes={w.bar_minutes}
          data-testid="spend-chart"
        >
          <Axes
            geo={geo}
            w={w}
            start={start}
            end={end}
            max={max}
            right={RIGHT}
            range={range}
            labelled={labelled}
          />
          {showNow && !range && (
            <rect
              data-testid="spend-after-now"
              x={x(now)}
              y={TOP}
              width={x(end) - x(now)}
              height={plotH}
              fill="var(--chakra-colors-text-dim)"
              opacity={0.12}
            />
          )}
          {slots.map((s, i) => {
            let top = 0
            const bw = Math.max(1, x(s.to) - x(s.from) - 1)
            return (
              <g key={s.from} data-partial={s.partial || undefined}>
                {order.map((g) => {
                  const d = s.groups[g] ?? 0
                  if (d <= 0) return null
                  const h = (d / max) * plotH
                  const rect = (
                    <rect
                      key={g}
                      x={x(s.from)}
                      y={y(top + d)}
                      width={bw}
                      height={h}
                      fill={chartColorVar(entryColor(split, g))}
                    />
                  )
                  top += d
                  return rect
                })}
                {s.spike && (
                  <polygon
                    data-part="spend-spike"
                    points={`${x(s.from) + bw / 2 - 4},${y(s.total) - 10} ${x(s.from) + bw / 2 + 4},${y(s.total) - 10} ${x(s.from) + bw / 2},${y(s.total) - 3}`}
                    fill="var(--chakra-colors-text)"
                  />
                )}
                {s.total > 0 && s.from <= now ? (
                  // biome-ignore lint/a11y/useSemanticElements: an SVG rect cannot be a <button>
                  <rect
                    data-testid="spend-bar-slot"
                    role="button"
                    tabIndex={0}
                    aria-label={`${slotRange(s, daily)}, ${exactMoney(s.total)}`}
                    x={x(s.from)}
                    y={TOP}
                    width={bw}
                    height={plotH}
                    fill="transparent"
                    style={{ cursor: onActivate ? "pointer" : undefined }}
                    onMouseEnter={() => setHover(i)}
                    onMouseLeave={() => setHover(null)}
                    onFocus={() => setHover(i)}
                    onBlur={() => setHover(null)}
                    onClick={() => onActivate?.(s)}
                    onKeyDown={(e) => {
                      if (e.key !== "Enter" && e.key !== " ") return
                      e.preventDefault()
                      onActivate?.(s)
                    }}
                  />
                ) : (
                  // biome-ignore lint/a11y/noStaticElementInteractions: pointer-only hover target; an empty or future bar has nothing to open
                  <rect
                    data-testid="spend-bar-slot"
                    x={x(s.from)}
                    y={TOP}
                    width={bw}
                    height={plotH}
                    fill="transparent"
                    onMouseEnter={() => setHover(i)}
                    onMouseLeave={() => setHover(null)}
                  />
                )}
              </g>
            )
          })}
          <defs>
            <pattern
              id={hatch}
              width="6"
              height="6"
              patternUnits="userSpaceOnUse"
              patternTransform="rotate(45)"
            >
              <line
                x1="0"
                y1="0"
                x2="0"
                y2="6"
                stroke="var(--chakra-colors-text-faint)"
                strokeWidth="2"
                opacity="0.35"
              />
            </pattern>
            <pattern id={`${hatch}-nodata`} width="6" height="6" patternUnits="userSpaceOnUse">
              <path d={NO_DATA_HATCH} stroke="var(--chakra-colors-text-dim)" strokeWidth="1" />
            </pattern>
          </defs>
          <CoverageBands
            geo={geo}
            hatch={hatch}
            coverage={coverage}
            outages={line.outages}
            noReading={!!w.no_reading}
            now={now}
            showNow={showNow}
          />
          <LimitLayer geo={geo} line={line} />
          {showNow && (
            <g>
              <line
                x1={x(now)}
                x2={x(now)}
                y1={TOP}
                y2={TOP + plotH}
                stroke="var(--chakra-colors-text)"
              />
              <SvgText
                x={x(now)}
                y={TOP - 4}
                fontSize={FONT}
                textAnchor="middle"
                fill="var(--chakra-colors-text-dim)"
              >
                Now
              </SvgText>
            </g>
          )}
        </Svg>
        {slot && (
          <Tooltip
            geo={geo}
            slot={slot}
            order={order}
            harness={w.harness}
            daily={daily}
            range={range}
            reading={reading}
            split={split}
            labels={labels}
            usual={w.usual_bar}
          />
        )}
      </Box>
      <Legend totals={totals} harness={w.harness} range={range} split={split} labels={labels} />
    </Box>
  )
}
