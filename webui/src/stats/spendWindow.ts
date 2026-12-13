import type { Window } from "../generated/server"

export const ms = (t: unknown) => new Date(t as string).getTime()

const FIVE_HOUR_BAR_MINUTES = 15

export const isFiveHour = (w: Window) => w.bar_minutes === FIVE_HOUR_BAR_MINUTES

export const windowLength = (w: Window): "5-hour" | "weekly" =>
  isFiveHour(w) ? "5-hour" : "weekly"

const day = new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric" })
const time = new Intl.DateTimeFormat(undefined, { hour: "numeric", minute: "2-digit" })

/** "Mon 7, 2:30 PM" ("Mon 7, 9 AM" on the hour): the day number tells the two ends of a weekly range apart. */
export const clockOf = (t: unknown) => {
  const d = new Date(t as string)
  const parts = day.formatToParts(d)
  const get = (type: string) => parts.find((p) => p.type === type)?.value ?? ""
  const clock = time.format(d).replace(/:00(?=\s| |$)/, "")
  return `${get("weekday")} ${get("day")}, ${clock}`
}
