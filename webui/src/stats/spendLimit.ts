import type { Window } from "../generated/server"
import { ms } from "./spendWindow"

export type LimitPoint = { at: number; percent: number }
export type LimitSegment = { points: LimitPoint[]; end: number }

export type LimitLine = {
  segments: LimitSegment[]
  outages: { from: number; to: number }[]
  resets: number[]
  /** First reading was above 5%: the line starts there with a gap mark. */
  gapMark: boolean
  /** Receive time of the window's first reading; nothing is drawn before it. */
  firstAt: number | undefined
}

/** Turns the route's limit-line data into times in ms. The server already decided every break. */
export function limitModel(w: Window): LimitLine {
  const segments = (w.segments ?? []).map((s) => ({
    points: s.points.map((p) => ({ at: ms(p.at), percent: p.percent })),
    end: ms(s.end),
  }))
  return {
    segments,
    outages: (w.outages ?? []).map((o) => ({ from: ms(o.from), to: ms(o.to) })),
    resets: (w.reset_early ?? []).map(ms),
    gapMark: w.gap_mark,
    firstAt: segments[0]?.points[0]?.at,
  }
}

/** The step path of one segment as [time, percent] corners: rise at each reading, hold to the end. */
export function stepCorners(s: LimitSegment): [number, number][] {
  const out: [number, number][] = []
  let prev: number | undefined
  for (const p of s.points) {
    if (prev !== undefined) out.push([p.at, prev])
    out.push([p.at, p.percent])
    prev = p.percent
  }
  if (prev !== undefined) out.push([s.end, prev])
  return out
}

/** The reading in force at time t, or undefined before the first reading and inside a break. */
export function percentAt(line: LimitLine, t: number): number | undefined {
  for (const s of line.segments) {
    if (t > s.end) continue
    let found: number | undefined
    for (const p of s.points) if (p.at <= t) found = p.percent
    if (found !== undefined) return found
  }
  return undefined
}
