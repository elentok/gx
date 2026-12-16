import { DAYS, MONTHS } from "../history/historyTime"

export type ChatTime = {
  /** 24-hour clock in the local zone, "17:42". */
  clock: string
  /** Tooltip form with seconds, "Tue 15 Dec 2026, 17:42:08". */
  full: string
  /** Local calendar-day key, "2026-12-15". */
  dayKey: string
  /** "Today", "Yesterday", "Mon 14 Dec" or "Mon 14 Dec 2025". */
  dayLabel: string
}

const pad = (n: number) => String(n).padStart(2, "0")
const dayKeyOf = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
const dated = (d: Date) => `${DAYS[d.getDay()]} ${d.getDate()} ${MONTHS[d.getMonth()]}`

/** Formats a message's `at` for chat views, or undefined when it is unparsable, the epoch or earlier. */
export function formatChatTime(at: string, now: Date): ChatTime | undefined {
  const ms = Date.parse(at)
  if (Number.isNaN(ms) || ms <= 0) return undefined
  const d = new Date(ms)
  const clock = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  const dayKey = dayKeyOf(d)
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1)
  const sameYear = d.getFullYear() === now.getFullYear()
  let dayLabel: string
  if (dayKey === dayKeyOf(now)) dayLabel = "Today"
  else if (dayKey === dayKeyOf(yesterday)) dayLabel = "Yesterday"
  else dayLabel = sameYear ? dated(d) : `${dated(d)} ${d.getFullYear()}`
  return {
    clock,
    full: `${dated(d)} ${d.getFullYear()}, ${clock}:${pad(d.getSeconds())}`,
    dayKey,
    dayLabel,
  }
}
