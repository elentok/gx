/** The longest custom range, counted in calendar dates with both ends. */
export const MAX_RANGE_DATES = 90

export type DateRange = { from: string; to: string }

const DAY_MS = 86_400_000

const utcOf = (day: string) => {
  const [y, m, d] = day.split("-").map(Number)
  return Date.UTC(y, m - 1, d)
}

/** The local "YYYY-MM-DD" of `now`. */
export function localDay(now: number): string {
  const d = new Date(now)
  const p = (n: number) => String(n).padStart(2, "0")
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

/** How many calendar dates the range holds, both ends included. */
export const rangeDates = (r: DateRange) => Math.round((utcOf(r.to) - utcOf(r.from)) / DAY_MS) + 1

/** The inline error of a range the page will not fetch, or "" when it can be drawn. */
export function rangeError(r: DateRange, today: string): string {
  if (r.to < r.from) return "To is before From"
  if (r.to > today) return "To is after today"
  if (rangeDates(r) > MAX_RANGE_DATES) return `The range is longer than ${MAX_RANGE_DATES} days`
  return ""
}
