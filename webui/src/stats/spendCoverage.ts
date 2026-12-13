import type { DayCoverage, Window } from "../generated/server"
import { ms, windowLength } from "./spendWindow"

export type Span = { from: number; to: number }
export type PartialDay = Span & { label: string }

export type WindowCoverage = {
  /** Stretches with no spend data, clipped to the window and to now. */
  unavailable: Span[]
  partial: PartialDay[]
  /** True when no spend data exists anywhere in the elapsed window. */
  none: boolean
  /** Whole hours with no data, for the gap line. */
  gapHours: number
  /** The total and the per-point dollars are lower bounds. */
  atLeast: boolean
}

const DAY_MS = 86_400_000
const dayLabel = new Intl.DateTimeFormat(undefined, {
  weekday: "short",
  day: "numeric",
  month: "short",
})

/** Local midnight of a "YYYY-MM-DD" day. */
function dayStart(day: string) {
  const [y, m, d] = day.split("-").map(Number)
  return new Date(y, m - 1, d).getTime()
}

/** Reads the per-day coverage of the window's harness; the group filter never changes it. */
export function windowCoverage(w: Window, days: DayCoverage[], now: number): WindowCoverage {
  const start = ms(w.start)
  const end = Math.min(ms(w.end), now)
  const key = w.harness.toLowerCase() === "codex" ? "codex" : "claude"
  const unavailable: Span[] = []
  const partial: PartialDay[] = []
  for (const c of days) {
    const from = dayStart(c.day)
    const to = new Date(from + DAY_MS / 2).setHours(24, 0, 0, 0)
    const a = Math.max(from, start)
    const b = Math.min(to, end)
    if (b <= a) continue
    if (c[key] === "unavailable") {
      const last = unavailable[unavailable.length - 1]
      if (last && last.to === a) last.to = b
      else unavailable.push({ from: a, to: b })
    } else if (c[key] === "partial") {
      partial.push({ from: a, to: b, label: dayLabel.format(from) })
    }
  }
  const gapMs = unavailable.reduce((sum, s) => sum + s.to - s.from, 0)
  const none = end > start && gapMs >= end - start
  return {
    unavailable,
    partial,
    none,
    gapHours: Math.round(gapMs / 3_600_000),
    atLeast: unavailable.length > 0 || partial.length > 0,
  }
}

const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? "" : "s"}`

/** "Includes 1 partial day and 6 hours with no data", or "" without a gap. */
export function gapLine(c: WindowCoverage): string {
  const parts: string[] = []
  if (c.partial.length > 0) parts.push(plural(c.partial.length, "partial day"))
  if (c.unavailable.length > 0)
    parts.push(`${plural(Math.max(1, c.gapHours), "hour")} with no data`)
  return parts.length > 0 ? `Includes ${parts.join(" and ")}` : ""
}

/** The one line a closed window shows under "No open window yet". */
export function notOpenLine(w: Window): string {
  const message = w.harness === "Codex" ? "Codex message" : "message"
  return `The next ${windowLength(w)} window starts with your next ${message}`
}
