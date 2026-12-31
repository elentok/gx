import { chakra } from "@chakra-ui/react"
import { isTicked, tickable, type CleanupRow, type Ticks } from "./cleanup"

export type SetTicks = (rows: CleanupRow[], on: boolean) => void

/** One tick for the rows it covers: one row, or a whole card. */
export function TickBox({
  rows,
  ticks,
  onTick,
  label,
}: {
  rows: CleanupRow[]
  ticks: Ticks
  onTick: SetTicks
  label: string
}) {
  const can = rows.filter(tickable)
  const on = can.filter((r) => isTicked(r, ticks)).length
  const disabled = can.length === 0
  return (
    <chakra.label
      display="grid"
      placeItems="center"
      boxSize="32px"
      flex="none"
      cursor={disabled ? "not-allowed" : "pointer"}
      opacity={disabled ? 0.4 : 1}
    >
      <chakra.input
        type="checkbox"
        aria-label={label}
        disabled={disabled}
        boxSize="18px"
        accentColor="var(--chakra-colors-tone-running-fg)"
        checked={on > 0 && on === can.length}
        ref={(el: HTMLInputElement | null) => {
          if (el) el.indeterminate = on > 0 && on < can.length
        }}
        onChange={(e) => onTick(can, e.target.checked)}
      />
    </chakra.label>
  )
}
