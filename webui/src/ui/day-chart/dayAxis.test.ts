import { expect, it } from "vitest"
import { StatsRangeMonth, StatsRangeQuarter, StatsRangeTwoWeeks } from "../../generated/server"
import { dayAxis } from "./dayAxis"

it.each([
  [StatsRangeTwoWeeks, "day-of-month", "0px", true, true],
  // The two-week range has no gap, so that the week background can be one block.
  [StatsRangeMonth, "weekly-dates", "1px", false, false],
  [StatsRangeQuarter, "30-day-dates", "0px", false, false],
  [undefined, undefined, "0px", false, false],
])("builds the axis of range %s", (range, labels, gap, weekBand, zeroText) => {
  const axis = dayAxis(range, ["a"], ["b"])
  expect(axis).toEqual({ days: ["a"], comingDays: ["b"], labels, gap, weekBand, zeroText })
})
