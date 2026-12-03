const monthDay = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric" })

// "2026-11-02" as "Nov 2". Built from its parts: parsing the key reads it as UTC, which is the day before west of UTC.
export function dayLabel(dayKey: string): string {
  const [y, m, d] = dayKey.split("-").map(Number)
  return monthDay.format(new Date(y, m - 1, d))
}
