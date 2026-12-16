import { expect, test } from "vitest"
import type { Window } from "../generated/server"
import { spendWindow } from "./spend.testutil"
import {
  barSizeName,
  barSlots,
  entryColor,
  entryLabel,
  groupColor,
  groupLabel,
  groupTotals,
  stepColor,
} from "./spendBars"
import { rangeDates, rangeError } from "./spendRange"

const MIN = 60_000
const t0 = Date.parse("2026-12-13T10:00:00Z")

function win(
  barMinutes: number,
  count: number,
  startOffsetMin: number,
  groups: Record<number, Record<string, number>>,
): Window {
  const unit = barMinutes * MIN
  const bars = Array.from({ length: count }, (_, i) => {
    const g = groups[i] ?? {}
    return {
      at: new Date(t0 + i * unit).toISOString(),
      dollars: Object.values(g).reduce((a, v) => a + v, 0),
      groups: g,
    }
  })
  const total = bars.reduce((a, b) => a + b.dollars, 0)
  return spendWindow({
    start: new Date(t0 + startOffsetMin * MIN).toISOString(),
    end: new Date(
      t0 + startOffsetMin * MIN + (barMinutes === 15 ? 300 : 168 * 60) * MIN,
    ).toISOString(),
    percent: 0,
    total,
    bar_minutes: barMinutes,
    bars,
    show_dollars: false,
    dollars: 0,
  })
}

test("a 5-hour window gives 20 slots and a weekly one 168", () => {
  expect(barSlots(win(15, 20, 0, {}))).toHaveLength(20)
  expect(barSlots(win(60, 168, 0, {}))).toHaveLength(168)
})

test("a window starting inside a slot clips the first slot and marks it partial", () => {
  const slots = barSlots(win(15, 21, 5, {}))
  expect(slots[0].partial).toBe(true)
  expect(slots[0].from).toBe(t0 + 5 * MIN)
  expect(slots[1].partial).toBe(false)
})

test("an empty slot has no groups and slot dollars sum to the window total", () => {
  const w = win(15, 20, 0, { 1: { Chat: 1.5, Queue: 2 }, 3: { Design: 4 } })
  const slots = barSlots(w)
  expect(slots[0].groups).toEqual({})
  expect(slots[0].total).toBe(0)
  expect(slots.reduce((a, s) => a + s.total, 0)).toBe(w.total)
  expect(groupTotals(w)).toEqual([
    ["Queue", 2],
    ["Design", 4],
    ["Chat", 1.5],
  ])
})

test("the card names its bar size: 15-minute, hourly or daily", () => {
  expect(barSizeName(15)).toBe("15-minute bars")
  expect(barSizeName(60)).toBe("Hourly bars")
  expect(barSizeName(1440)).toBe("Daily bars")
})

test("a range checks the 90-day cap, To before From and To after today", () => {
  const today = "2026-12-13"
  expect(rangeError({ from: "2026-12-13", to: "2026-12-13" }, today)).toBe("")
  expect(rangeError({ from: "2026-09-15", to: "2026-12-13" }, today)).toBe("")
  expect(rangeError({ from: "2026-09-14", to: "2026-12-13" }, today)).toMatch(/longer than 90/)
  expect(rangeError({ from: "2026-12-05", to: "2026-12-01" }, today)).toBe("To is before From")
  expect(rangeError({ from: "2026-12-01", to: "2026-12-14" }, today)).toBe("To is after today")
  expect(rangeDates({ from: "2026-03-01", to: "2026-03-02" })).toBe(2)
})

test("Codex shows Other as Outside gx and Claude keeps Other", () => {
  expect(groupLabel("Codex", "Other")).toBe("Outside gx")
  expect(groupLabel("Claude", "Other")).toBe("Other")
})

test("a step has one colour for its key and the step stack order is by key", () => {
  expect(entryColor("step", "merge")).toBe(stepColor("merge"))
  expect(stepColor("merge")).toBe(stepColor("merge"))
  expect(entryColor("group", "Design")).toBe(groupColor("Design"))
  const a = win(60, 2, 0, { 0: { b: 1, a: 2 }, 1: { a: 1 } })
  expect(groupTotals(a, "step")).toEqual([
    ["a", 3],
    ["b", 1],
  ])
  expect(barSlots(a).map((s) => s.total)).toEqual([3, 1])
  expect(entryLabel("step", "Codex", "x", { x: "Merge" })).toBe("Merge")
})
