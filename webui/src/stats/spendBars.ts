import type { Window } from "../generated/server"
import type { Split } from "../generated/statsspend"
import { GROUP_COLORS, orderedGroups } from "./costCards"
import { CHART_COLORS, type ChartColor } from "../ui/day-chart/DayChart"
import { ms } from "./spendWindow"

export type BarSlot = {
  /** Start and end of the slot, clipped to the window. */
  from: number
  to: number
  /** The bar's own start in ms, before clipping: the key the sessions read names. */
  at: number
  /** True when the window starts or ends inside the slot. */
  partial: boolean
  groups: Record<string, number>
  total: number
  /** The server marked this bar as far above the window's usual bar. */
  spike: boolean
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
      at,
      partial: b.partial === true || from > at || to < at + size,
      groups: b.groups ?? {},
      total: b.dollars,
      spike: b.spike === true,
    }
  })
}

/** What the page's cards are filtered and keyed by. An empty `group` or `stepName` is no filter. */
export type SpendView = {
  group: string
  stepName: string
  split: Split
  /** Entry key to server label, for the step split. */
  labels: Record<string, string>
}

/** The filter as words, and one "Showing X only." line per filter set. */
export function describeFilter({ group, stepName }: SpendView) {
  const shown = (name: string, kind: "group" | "step") =>
    name ? [{ kind, line: `Showing ${name} only.` }] : []
  return {
    words: [group, stepName].filter(Boolean).join(" "),
    notes: [...shown(group, "group"), ...shown(stepName, "step")],
  }
}

/** Dollars per entry over the whole window, in stacking order (by key under the step split). */
export function groupTotals(w: Window, split: Split = "group"): [string, number][] {
  const sums: Record<string, number> = {}
  for (const b of w.bars ?? []) {
    for (const [g, d] of Object.entries(b.groups ?? {})) sums[g] = (sums[g] ?? 0) + d
  }
  const spent = Object.keys(sums).filter((g) => sums[g] > 0)
  const keys = split === "step" ? spent.sort() : orderedGroups(spent)
  return keys.map((g) => [g, sums[g]])
}

/** How many usual bars a spike bar is, rounded the same in the tooltip and the dialog chip. */
export const spikeTimes = (total: number, usual: number) => Math.round(total / usual)

/** The stored group `Other` is spend outside gx on Codex. */
export const groupLabel = (harness: string, group: string) =>
  harness === "Codex" && group === "Other" ? "Outside gx" : group

export const groupColor = (group: string): ChartColor => GROUP_COLORS[group] ?? "gray"

/** A step's colour comes from a hash of its key: the same on every card and after a reload. */
export function stepColor(key: string): ChartColor {
  let h = 0
  for (const c of key) h = (h * 31 + c.codePointAt(0)!) >>> 0
  return CHART_COLORS[h % CHART_COLORS.length]
}

export const entryColor = (split: Split, key: string): ChartColor =>
  split === "step" ? stepColor(key) : groupColor(key)

/** The legend and tooltip name of an entry: a step's server label, else the group name. */
export const entryLabel = (
  split: Split,
  harness: string,
  key: string,
  labels: Record<string, string> = {},
) => (split === "step" ? (labels[key] ?? key) : groupLabel(harness, key))
