import { Box, chakra, Text } from "@chakra-ui/react"
import { useId, useState } from "react"
import type { Window } from "../generated/server"
import { chartColorVar } from "../ui/day-chart/DayChart"
import { useDevice } from "../useWide"
import { exactMoney, shortMoney } from "../ui/stat-card/format"
import { barSlots, groupColor, groupLabel, groupTotals } from "./spendBars"
import type { WindowCoverage } from "./spendCoverage"
import { limitModel, percentAt, stepCorners } from "./spendLimit"
import { clockOf, isFiveHour, ms } from "./spendWindow"

const TOP = 16
const BOTTOM = 26
const TICKS = 4
const FONT = "12"

const AMBER = "var(--chakra-colors-tone-waiting-fg)"

const Svg = chakra("svg")
const SvgText = chakra("text")

const rangeClock = new Intl.DateTimeFormat(undefined, { hour: "numeric", minute: "2-digit" })
const hourLabel = new Intl.DateTimeFormat(undefined, { hour: "numeric" })
const dayParts = new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric" })

/** "Tue 8", whatever the locale's own order is. */
const dayLabel = {
  format: (t: number) => {
    const p = dayParts.formatToParts(t)
    const pick = (type: string) => p.find((x) => x.type === type)?.value ?? ""
    return `${pick("weekday")} ${pick("day")}`
  },
}

/** The top of the dollar axis: the biggest slot, rounded up to an even step so the middle label is a round number. */
function axisMax(totals: number[]) {
  const top = Math.max(...totals, 0)
  if (top <= 0) return 1
  const mag = 10 ** Math.floor(Math.log10(top))
  return ([2, 4, 6, 8, 10].find((s) => s * mag >= top) ?? 10) * mag
}

/** Local hour (5-hour window) or midnight (weekly) boundaries inside the window. */
function timeTicks(start: number, end: number, hourly: boolean): number[] {
  const d = new Date(start)
  d.setMinutes(0, 0, 0)
  if (!hourly) d.setHours(0)
  const out: number[] = []
  for (let n = 0; d.getTime() <= end && n < 400; n++) {
    if (d.getTime() >= start) out.push(d.getTime())
    if (hourly) d.setHours(d.getHours() + 1)
    else d.setDate(d.getDate() + 1)
  }
  return out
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
  range = false,
}: {
  w: Window
  now: number
  coverage?: WindowCoverage
  /** The Agent group filter; its legend entry stays even with no spend. */
  group?: string
  /** A custom range card: dollars only, no limit line, axis or reading. */
  range?: boolean
}) {
  const [hover, setHover] = useState<number | null>(null)
  const phone = useDevice() === "phone"
  // The phone viewBox matches the card's width, so the plot keeps its height instead of shrinking.
  const W = phone ? 342 : 1044
  const H = phone ? 193 : 250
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
  const spent = groupTotals(w)
  const totals: [string, number][] =
    group && !spent.some(([g]) => g === group) ? [...spent, [group, 0]] : spent
  const order = totals.map(([g]) => g)
  const max = axisMax(slots.map((s) => s.total))
  const plotW = W - LEFT - RIGHT
  const plotH = H - TOP - BOTTOM
  const x = (t: number) => LEFT + ((t - start) / (end - start)) * plotW
  const y = (d: number) => TOP + plotH - (d / max) * plotH
  const yPct = (p: number) => TOP + plotH - (Math.min(p, 100) / 100) * plotH
  const showNow = now >= start && now < end
  const slot = hover === null ? null : slots[hover]
  const reading = slot ? percentAt(line, slot.to - 1) : undefined

  const outageLabel = phone ? "No reading" : "No limit reading"
  // The label stops short of the Now line, so it never runs under the "Now" text.
  const outageLabelEnd = (o: { from: number; to: number }) =>
    showNow && now > o.from && now < o.to ? x(now) - 20 : x(o.to)
  const outageLabelFits = (o: { from: number; to: number }) =>
    outageLabelEnd(o) - x(o.from) >= outageLabel.length * 7

  return (
    <Box mt="3">
      <Box position="relative">
        <Svg
          viewBox={`0 0 ${W} ${H}`}
          width="100%"
          overflow="visible"
          role="img"
          aria-label={`${w.harness} spend by Agent group`}
          data-bar-minutes={w.bar_minutes}
          data-testid="spend-chart"
        >
          {Array.from({ length: TICKS + 1 }, (_, i) => {
            const py = TOP + (plotH * (TICKS - i)) / TICKS
            return (
              <g key={`tick-${py}`}>
                <line
                  x1={LEFT}
                  x2={W - RIGHT}
                  y1={py}
                  y2={py}
                  stroke="var(--chakra-colors-border)"
                />
                {labelled.has(i) && (
                  <>
                    {i % 2 === 0 && (
                      <SvgText
                        x={LEFT - 6}
                        y={py + 4}
                        textAnchor="end"
                        fontSize={FONT}
                        fill="var(--chakra-colors-text-dim)"
                      >
                        {shortMoney((max * i) / TICKS)}
                      </SvgText>
                    )}
                    {!range && (
                      <SvgText
                        x={W - RIGHT + 6}
                        y={py + 4}
                        fontSize={FONT}
                        fill="var(--chakra-colors-text-dim)"
                      >
                        {`${(100 * i) / TICKS}%`}
                      </SvgText>
                    )}
                  </>
                )}
              </g>
            )
          })}
          {timeTicks(start, end, isFiveHour(w))
            .filter((_, i, all) => i % Math.max(phone ? 2 : 1, Math.ceil(all.length / 14)) === 0)
            .map((t) => {
              const hourly = isFiveHour(w)
              // Day labels start at their midnight tick; hour labels centre on theirs.
              const edge = !hourly
                ? "start"
                : x(t) < LEFT + 14
                  ? "start"
                  : x(t) > W - RIGHT - 14
                    ? "end"
                    : "middle"
              return (
                <g key={`time-${t}`} data-testid="spend-time-tick">
                  <line
                    x1={x(t)}
                    x2={x(t)}
                    y1={TOP + plotH}
                    y2={TOP + plotH + 4}
                    stroke="var(--chakra-colors-text-faint)"
                  />
                  <SvgText
                    x={x(t) + (hourly ? 0 : 3)}
                    y={TOP + plotH + 20}
                    fontSize={FONT}
                    textAnchor={edge}
                    fill="var(--chakra-colors-text-dim)"
                  >
                    {(isFiveHour(w) ? hourLabel : dayLabel).format(t)}
                  </SvgText>
                </g>
              )
            })}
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
                      fill={chartColorVar(groupColor(g))}
                    />
                  )
                  top += d
                  return rect
                })}
                {/* biome-ignore lint/a11y/noStaticElementInteractions: pointer-only hover target; the legend carries the same numbers */}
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
          {coverage?.partial.map((p) => (
            <rect
              key={`partial-${p.from}`}
              data-testid="spend-partial-overlay"
              x={x(p.from)}
              y={TOP}
              width={Math.max(1, x(p.to) - x(p.from))}
              height={plotH}
              fill={`url(#${hatch}-nodata)`}
              opacity={0.25}
            />
          ))}
          {coverage?.unavailable.map((u) => (
            <g key={`nodata-${u.from}`} data-testid="spend-no-data">
              <rect
                x={x(u.from)}
                y={TOP}
                width={Math.max(1, x(u.to) - x(u.from))}
                height={plotH}
                fill="var(--chakra-colors-surface-raised)"
              />
              <rect
                x={x(u.from)}
                y={TOP}
                width={Math.max(1, x(u.to) - x(u.from))}
                height={plotH}
                fill={`url(#${hatch}-nodata)`}
                opacity={0.6}
              />
              <SvgText
                x={(x(u.from) + x(u.to)) / 2}
                y={TOP + plotH - 10}
                fontSize={FONT}
                textAnchor="middle"
                fill="var(--chakra-colors-text-dim)"
              >
                No spend data
              </SvgText>
            </g>
          ))}
          {line.outages.map((o) => (
            <g key={`outage-${o.from}`} data-testid="spend-outage">
              <rect
                x={x(o.from)}
                y={TOP}
                width={Math.max(1, x(o.to) - x(o.from))}
                height={plotH}
                fill={`url(#${hatch})`}
              />
              {outageLabelFits(o) && (
                <SvgText
                  x={(x(o.from) + outageLabelEnd(o)) / 2}
                  y={TOP + 12}
                  fontSize={FONT}
                  textAnchor="middle"
                  fill="var(--chakra-colors-text-dim)"
                >
                  {outageLabel}
                </SvgText>
              )}
            </g>
          ))}
          {w.no_reading && (
            <g data-testid="spend-no-reading">
              <rect x={LEFT} y={TOP} width={plotW} height={plotH} fill={`url(#${hatch})`} />
              <SvgText
                x={LEFT + plotW / 2}
                y={TOP + 12}
                fontSize={FONT}
                textAnchor="middle"
                fill="var(--chakra-colors-text-dim)"
              >
                No limit reading
              </SvgText>
            </g>
          )}
          {line.resets.map((r) => (
            <g key={`reset-${r}`} data-testid="spend-reset-early">
              <line
                x1={x(r)}
                x2={x(r)}
                y1={TOP}
                y2={TOP + plotH}
                stroke={AMBER}
                strokeWidth="1.5"
                strokeDasharray="4 3"
              />
              <SvgText x={x(r) + 4} y={TOP + 26} fontSize={FONT} fill={AMBER}>
                {phone ? "Reset early" : `Reset early · ${clockOf(r)}`}
              </SvgText>
            </g>
          ))}
          {line.gapMark && line.firstAt !== undefined && (
            <line
              data-testid="spend-gap-mark"
              x1={x(line.firstAt)}
              x2={x(line.firstAt)}
              y1={TOP}
              y2={TOP + plotH}
              stroke="var(--chakra-colors-text-dim)"
              strokeDasharray="2 3"
            />
          )}
          {line.segments.map((s, i, segments) => {
            const corners = stepCorners(s)
            const last = i === segments.length - 1 ? corners[corners.length - 1] : undefined
            return (
              <g key={`seg-${s.points[0]?.at}`}>
                <polyline
                  data-testid="spend-limit-line"
                  fill="none"
                  stroke="var(--chakra-colors-text)"
                  strokeWidth="2"
                  points={corners.map(([t, p]) => `${x(t)},${yPct(p)}`).join(" ")}
                />
                {last && (
                  <>
                    <circle
                      data-testid="spend-limit-end"
                      cx={x(last[0])}
                      cy={yPct(last[1])}
                      r="4"
                      fill="var(--chakra-colors-text)"
                    />
                    <SvgText
                      x={x(last[0]) - 8}
                      y={yPct(last[1]) - 8}
                      fontSize="13"
                      fontWeight="600"
                      textAnchor="end"
                      fill="var(--chakra-colors-text)"
                    >
                      {`${Math.round(last[1])}%`}
                    </SvgText>
                  </>
                )}
              </g>
            )
          })}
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
          <Box
            role="tooltip"
            position="absolute"
            top="0"
            left={`${(x(slot.from) / W) * 100}%`}
            transform={x(slot.from) > W / 2 ? "translateX(-105%)" : "translateX(8px)"}
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            p="2"
            fontSize="sm"
            pointerEvents="none"
          >
            <Text>
              {daily
                ? dayLabel.format(slot.from)
                : `${rangeClock.format(slot.from)} – ${rangeClock.format(slot.to)}`}
            </Text>
            {order
              .filter((g) => (slot.groups[g] ?? 0) > 0)
              .map((g) => (
                <Text key={g}>
                  {groupLabel(w.harness, g)} {exactMoney(slot.groups[g])}
                </Text>
              ))}
            <Text>Total {exactMoney(slot.total)}</Text>
            {!range && <Text>Limit {reading === undefined ? "—" : `${Math.round(reading)}%`}</Text>}
          </Box>
        )}
      </Box>
      <Box
        display="flex"
        flexWrap="wrap"
        gap="2px 14px"
        mt="2"
        fontSize="13px"
        data-testid="spend-legend"
      >
        {totals.map(([g, d]) => (
          <Box key={g} display="inline-flex" alignItems="center" gap="1">
            <Box w="8px" h="8px" borderRadius="tiny" bg={chartColorVar(groupColor(g))} />
            <span>{groupLabel(w.harness, g)}</span>
            <Text as="span" color="text.dim">
              {exactMoney(d)}
            </Text>
          </Box>
        ))}
        {!range && (
          <Box display="inline-flex" alignItems="center" gap="1">
            <Box w="14px" borderTopWidth="2px" borderColor="text" />
            <span>Limit used (right axis)</span>
          </Box>
        )}
      </Box>
    </Box>
  )
}
