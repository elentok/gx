import { FONT, type Geometry, SvgText } from "./spendGeometry"
import { type LimitLine, stepCorners } from "./spendLimit"
import { clockOf } from "./spendWindow"

const AMBER = "var(--chakra-colors-tone-waiting-fg)"

const LABEL_W = 30
const NOW_CLEAR = 14

/** Right edge of the end label: beside the dot, or left of the Now line and its text when they would collide. */
function labelX(endX: number, nowX: number | undefined) {
  const right = endX - 8
  if (nowX === undefined || nowX < right - LABEL_W - 4 || nowX > endX + 12) return right
  return Math.min(right, nowX - NOW_CLEAR)
}

/** Reset-early lines, the gap mark, the limit polylines, the end dot and its percent label. */
export function LimitLayer({ geo, line }: { geo: Geometry; line: LimitLine }) {
  const { x, yPct, TOP, plotH, phone } = geo
  return (
    <>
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
                  data-testid="spend-limit-end-label"
                  x={labelX(x(last[0]), geo.nowX)}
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
    </>
  )
}
