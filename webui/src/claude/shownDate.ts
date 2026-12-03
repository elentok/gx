// "2026-12-26" as "Dec 26". The date is the gx computer's, so both ends use UTC to
// keep the browser's time zone from moving it.
export function formatShownDate(date: string): string {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  })
}
