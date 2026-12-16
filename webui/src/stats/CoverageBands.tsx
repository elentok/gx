import { Band } from "./Band"
import type { WindowCoverage } from "./spendCoverage"
import { FONT, type Geometry, SvgText } from "./spendGeometry"
import type { LimitLine } from "./spendLimit"

/** The partial overlay, no-data, outage and no-reading bands. */
export function CoverageBands({
  geo,
  hatch,
  coverage,
  outages,
  noReading,
  now,
  showNow,
}: {
  geo: Geometry
  hatch: string
  coverage?: WindowCoverage
  outages: LimitLine["outages"]
  noReading: boolean
  now: number
  showNow: boolean
}) {
  const { x, TOP, LEFT, plotH, plotW, phone } = geo
  const noData = `url(#${hatch}-nodata)`
  const outageLabel = phone ? "No reading" : "No limit reading"
  // The label stops short of the Now line, so it never runs under the "Now" text.
  const outageLabelEnd = (o: { from: number; to: number }) =>
    showNow && now > o.from && now < o.to ? x(now) - 20 : x(o.to)
  const outageLabelFits = (o: { from: number; to: number }) =>
    outageLabelEnd(o) - x(o.from) >= outageLabel.length * 7
  return (
    <>
      {coverage?.partial.map((p) => (
        <Band
          key={`partial-${p.from}`}
          geo={geo}
          from={p.from}
          to={p.to}
          fill={noData}
          opacity={0.25}
          testId="spend-partial-overlay"
        />
      ))}
      {coverage?.unavailable.map((u) => (
        <g key={`nodata-${u.from}`} data-testid="spend-no-data">
          <Band geo={geo} from={u.from} to={u.to} fill="var(--chakra-colors-surface-raised)" />
          <Band
            geo={geo}
            from={u.from}
            to={u.to}
            fill={noData}
            opacity={0.6}
            label="No spend data"
            labelY={TOP + plotH - 10}
          />
        </g>
      ))}
      {outages.map((o) => (
        <g key={`outage-${o.from}`} data-testid="spend-outage">
          <Band
            geo={geo}
            from={o.from}
            to={o.to}
            fill={`url(#${hatch})`}
            label={outageLabelFits(o) ? outageLabel : undefined}
            labelTo={outageLabelEnd(o)}
            labelY={TOP + 12}
          />
        </g>
      ))}
      {noReading && (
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
    </>
  )
}
