import { StatsRangeMonth, StatsRangeQuarter, StatsRangeTwoWeeks } from "../../generated/server"

export type DayLabelKind = "day-of-month" | "weekly-dates" | "30-day-dates"

interface RangeLook {
  // No kind draws no labels.
  labels?: DayLabelKind
  gap: string
  weekBand: boolean
  // Writes "0" on a zero day.
  zeroText: boolean
}

// What a day chart draws along its days: one place per data day, then one per coming day.
export interface DayAxis extends RangeLook {
  days: string[]
  // Days after `days` that get an empty place.
  comingDays: string[]
}

const PLAIN: RangeLook = { gap: "0px", weekBand: false, zeroText: false }

const LOOKS: Record<number, RangeLook> = {
  // No gap, so that the week background can be one block.
  [StatsRangeTwoWeeks]: { labels: "day-of-month", gap: "0px", weekBand: true, zeroText: true },
  [StatsRangeMonth]: { ...PLAIN, labels: "weekly-dates", gap: "1px" },
  [StatsRangeQuarter]: { ...PLAIN, labels: "30-day-dates" },
}

export const dayAxis = (
  range: number | undefined,
  days: string[],
  comingDays: string[] = [],
): DayAxis => ({ ...((range !== undefined && LOOKS[range]) || PLAIN), days, comingDays })
