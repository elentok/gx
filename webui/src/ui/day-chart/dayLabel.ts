const monthDay = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric" })
const weekdayMonthDay = new Intl.DateTimeFormat("en-US", {
  weekday: "short",
  month: "short",
  day: "numeric",
})

// Built from its parts: parsing the key reads it as UTC, which is the day before west of UTC.
function localDay(dayKey: string): Date {
  const [y, m, d] = dayKey.split("-").map(Number)
  return new Date(y, m - 1, d)
}

// "2026-11-02" as "Nov 2".
export const dayLabel = (dayKey: string): string => monthDay.format(localDay(dayKey))

// "2026-11-02" as "Mon, Nov 2".
export const weekdayLabel = (dayKey: string): string => weekdayMonthDay.format(localDay(dayKey))
