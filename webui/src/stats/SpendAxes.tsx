import type { Window } from "../generated/server"
import { shortMoney } from "../ui/stat-card/format"
import { FONT, type Geometry, SvgText } from "./spendGeometry"
import { dayLabel } from "./SpendTooltip"
import { isFiveHour } from "./spendWindow"

export const TICKS = 4

const hourLabel = new Intl.DateTimeFormat(undefined, { hour: "numeric" })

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

/** The dollar and percent grid with its labels, then the time ticks. */
export function Axes({
  geo,
  w,
  start,
  end,
  max,
  right,
  range,
  labelled,
}: {
  geo: Geometry
  w: Window
  start: number
  end: number
  max: number
  right: number
  range: boolean
  labelled: Set<number>
}) {
  const { x, TOP, LEFT, W, plotH, phone } = geo
  return (
    <>
      {Array.from({ length: TICKS + 1 }, (_, i) => {
        const py = TOP + (plotH * (TICKS - i)) / TICKS
        return (
          <g key={`tick-${py}`}>
            <line x1={LEFT} x2={W - right} y1={py} y2={py} stroke="var(--chakra-colors-border)" />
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
                    x={W - right + 6}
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
              : x(t) > W - right - 14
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
                {(hourly ? hourLabel : dayLabel).format(t)}
              </SvgText>
            </g>
          )
        })}
    </>
  )
}
