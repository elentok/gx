import type { Window } from "../generated/server"
import { GROUP_COLORS, orderedGroups } from "./costCards"
import type { ChartColor } from "../ui/day-chart/DayChart"
import { ms } from "./spendWindow"

export type BarSlot = {
  /** Start and end of the slot, clipped to the window. */
  from: number
  to: number
  /** True when the window starts or ends inside the slot. */
  partial: boolean
  groups: Record<string, number>
  total: number
}

/** The bar size a card names: 15 and 60 minutes, or a day for a custom range over 14 dates. */
export function barSizeName(barMinutes: number): string {
  if (barMinutes === 15) return "15-minute bars"
  return barMinutes === 60 ? "Hourly bars" : "Daily bars"
}

/** Turns a Spend window into one slot per clock-aligned bar. */
export function barSlots(w: Window): BarSlot[] {
  const start = ms(w.start)
  const end = ms(w.end)
  const size = w.bar_minutes * 60_000
  return (w.bars ?? []).map((b) => {
    const at = ms(b.at)
    const from = Math.max(at, start)
    const to = Math.min(at + size, end)
    return {
      from,
      to,
      partial: b.partial === true || from > at || to < at + size,
      groups: b.groups ?? {},
      total: b.dollars,
    }
  })
}

/** Dollars per group over the whole window, in stacking order. */
export function groupTotals(w: Window): [string, number][] {
  const sums: Record<string, number> = {}
  for (const b of w.bars ?? []) {
    for (const [g, d] of Object.entries(b.groups ?? {})) sums[g] = (sums[g] ?? 0) + d
  }
  return orderedGroups(Object.keys(sums).filter((g) => sums[g] > 0)).map((g) => [g, sums[g]])
}

/** The stored group `Other` is spend outside gx on Codex. */
export const groupLabel = (harness: string, group: string) =>
  harness === "Codex" && group === "Other" ? "Outside gx" : group

export const groupColor = (group: string): ChartColor => GROUP_COLORS[group] ?? "gray"
