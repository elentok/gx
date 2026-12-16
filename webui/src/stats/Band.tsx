import { FONT, type Geometry, SvgText } from "./spendGeometry"

/** A full-height band between two times, with an optional centred label. */
export function Band({
  geo,
  from,
  to,
  fill,
  opacity,
  label,
  labelTo = to,
  labelY,
  testId,
}: {
  geo: Geometry
  from: number
  to: number
  fill: string
  opacity?: number
  label?: string
  /** Where the label's centring span ends, when that is short of `to`. */
  labelTo?: number
  labelY?: number
  testId?: string
}) {
  const { x, TOP, plotH } = geo
  return (
    <>
      <rect
        data-testid={testId}
        x={x(from)}
        y={TOP}
        width={Math.max(1, x(to) - x(from))}
        height={plotH}
        fill={fill}
        opacity={opacity}
      />
      {label && (
        <SvgText
          x={(x(from) + x(labelTo)) / 2}
          y={labelY}
          fontSize={FONT}
          textAnchor="middle"
          fill="var(--chakra-colors-text-dim)"
        >
          {label}
        </SvgText>
      )}
    </>
  )
}
