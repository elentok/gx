import { chakra, Text } from "@chakra-ui/react"
import { chartColorVar, type ChartColor } from "../ui/day-chart/colors"
import { TipPopup } from "../ui/info-tip/TipPopup"
import { exactMoney, exactPercent } from "../ui/stat-card/format"

export interface Slice {
  name: string
  color: ChartColor
  dollars: number
  percent: number
}

const SIZE = 96
const R = SIZE / 2

function slicePath(from: number, to: number) {
  // An arc cannot end where it starts, so a whole pie is two halves.
  if (to - from >= 1) return `M${R} 0 A${R} ${R} 0 1 1 ${R} ${SIZE} A${R} ${R} 0 1 1 ${R} 0 Z`
  const point = (f: number) => {
    const a = 2 * Math.PI * f - Math.PI / 2
    return `${R + R * Math.cos(a)} ${R + R * Math.sin(a)}`
  }
  return `M${R} ${R} L${point(from)} A${R} ${R} 0 ${to - from > 0.5 ? 1 : 0} 1 ${point(to)} Z`
}

/** With `tips`, each slice shows its details on hover, tap and keyboard focus. */
export function Pie({ slices, label, tips }: { slices: Slice[]; label: string; tips?: boolean }) {
  const total = slices.reduce((a, s) => a + s.dollars, 0)
  let acc = 0
  return (
    <svg
      // The slices of an "img" would be hidden from screen readers.
      role={tips ? "group" : "img"}
      aria-label={label}
      width={SIZE}
      height={SIZE}
      viewBox={`0 0 ${SIZE} ${SIZE}`}
      style={{ flexShrink: 0, overflow: "visible" }}
    >
      {slices.length === 0 && (
        <circle cx={R} cy={R} r={R - 1} fill="none" stroke="currentColor" strokeOpacity={0.3} />
      )}
      {slices.map((s) => {
        const from = acc
        acc += s.dollars / total
        const shape = { d: slicePath(from, acc), style: { fill: chartColorVar(s.color) } }
        if (!tips) return <path key={s.name} {...shape} />
        const amount = `${exactMoney(s.dollars)} (${exactPercent(s.percent)})`
        return (
          <TipPopup
            key={s.name}
            content={
              <>
                <Text fontWeight="600">{s.name}</Text>
                <Text>{amount}</Text>
              </>
            }
          >
            {(tip) => (
              <chakra.path
                {...shape}
                {...tip}
                role="button"
                tabIndex={0}
                aria-label={`${s.name}: ${amount}`}
                onKeyDown={(e) => {
                  if (e.key !== "Enter" && e.key !== " ") return
                  e.preventDefault()
                  tip.onClick()
                }}
                cursor="pointer"
                outline="none"
                _hover={{ opacity: 0.8 }}
                _focusVisible={{ stroke: "text", strokeWidth: "2px" }}
              />
            )}
          </TipPopup>
        )
      })}
    </svg>
  )
}
