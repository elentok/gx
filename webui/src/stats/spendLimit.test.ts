import { expect, test } from "vitest"
import type { Window } from "../generated/server"
import { spendWindow } from "./spend.testutil"
import { limitModel, percentAt, stepCorners } from "./spendLimit"

const MIN = 60_000
const t0 = Date.parse("2026-12-13T10:00:00Z")
const iso = (m: number) => new Date(t0 + m * MIN).toISOString()

const win = (over: Partial<Window>): Window => spendWindow(over)

const seg = (pts: [number, number][], end: number) => ({
  points: pts.map(([m, percent]) => ({ at: iso(m), percent })),
  end: iso(end),
})

test("a gap mark and the first reading come from the route", () => {
  const m = limitModel(win({ gap_mark: true, segments: [seg([[30, 12]], 120)] }))
  expect(m.gapMark).toBe(true)
  expect(m.firstAt).toBe(t0 + 30 * MIN)
})

test("a first reading of 5% has no gap mark", () => {
  const m = limitModel(win({ segments: [seg([[0, 5]], 60)] }))
  expect(m.gapMark).toBe(false)
})

test("an outage breaks the line and carries no stale value across it", () => {
  const m = limitModel(
    win({
      segments: [seg([[0, 10]], 60), seg([[200, 20]], 300)],
      outages: [{ from: iso(60), to: iso(200) }],
    }),
  )
  expect(m.outages).toEqual([{ from: t0 + 60 * MIN, to: t0 + 200 * MIN }])
  expect(percentAt(m, t0 + 30 * MIN)).toBe(10)
  expect(percentAt(m, t0 + 120 * MIN)).toBeUndefined()
  expect(percentAt(m, t0 + 250 * MIN)).toBe(20)
})

test("a gap under the break limit stays one segment", () => {
  const m = limitModel(
    win({
      segments: [
        seg(
          [
            [0, 10],
            [119, 12],
          ],
          150,
        ),
      ],
    }),
  )
  expect(m.segments).toHaveLength(1)
  expect(percentAt(m, t0 + 60 * MIN)).toBe(10)
  expect(percentAt(m, t0 + 130 * MIN)).toBe(12)
})

test("a drop with the reset time unchanged keeps the marker time", () => {
  const m = limitModel(
    win({
      segments: [seg([[0, 60]], 100), seg([[100, 3]], 200)],
      reset_early: [iso(100)],
    }),
  )
  expect(m.resets).toEqual([t0 + 100 * MIN])
  expect(m.segments).toHaveLength(2)
})

test("a reading pinned at 100% is a flat line", () => {
  const corners = stepCorners(
    limitModel(
      win({
        segments: [
          seg(
            [
              [0, 100],
              [30, 100],
            ],
            90,
          ),
        ],
      }),
    ).segments[0],
  )
  expect(corners.every(([, p]) => p === 100)).toBe(true)
})

test("a single reading runs from it to the end; steps rise at each reading", () => {
  const one = limitModel(win({ segments: [seg([[10, 8]], 90)] })).segments[0]
  expect(stepCorners(one)).toEqual([
    [t0 + 10 * MIN, 8],
    [t0 + 90 * MIN, 8],
  ])
  const two = limitModel(
    win({
      segments: [
        seg(
          [
            [0, 8],
            [20, 9],
          ],
          90,
        ),
      ],
    }),
  ).segments[0]
  expect(stepCorners(two)).toEqual([
    [t0, 8],
    [t0 + 20 * MIN, 8],
    [t0 + 20 * MIN, 9],
    [t0 + 90 * MIN, 9],
  ])
})
