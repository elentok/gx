import { apiFetch } from "../apiFetch"
import { formatDuration } from "../epic/rows"
import {
  OneOffListStatusCancelled,
  OneOffListStatusDone,
  OneOffListStatusRunning,
  type OneOffList,
  type OneOffListRow,
} from "../generated/oneofflist"

/** `query` is the search and picks as a URL query; "" selects everything. */
export type FetchOneOffs = (limit: number, query: string) => Promise<OneOffList>

export const fetchOneOffs: FetchOneOffs = async (limit, query) => {
  const res = await apiFetch(`/v1/one-offs?limit=${limit}${query && `&${query}`}`)
  if (!res.ok) throw new Error(`one-offs: HTTP ${res.status}`)
  return res.json()
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]
const DAY_MS = 86_400_000

const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()
const pad = (n: number) => String(n).padStart(2, "0")

// Empty for today, so only older rows carry a day.
function dayLabel(created: Date, now: Date): string {
  // Rounded, since a day with a clock change is not 24 hours long.
  const days = Math.round((startOfDay(now) - startOfDay(created)) / DAY_MS)
  if (days === 0) return ""
  if (days === 1) return "Yesterday"
  const date = `${created.getDate()} ${MONTHS[created.getMonth()]}`
  return created.getFullYear() === now.getFullYear() ? date : `${date} ${created.getFullYear()}`
}

function duration(row: OneOffListRow, now: number): string {
  if (row.status === OneOffListStatusRunning) {
    return row.claimed_at
      ? formatDuration(Math.max(0, (now - Date.parse(row.claimed_at)) / 1000))
      : ""
  }
  const recorded = row.status === OneOffListStatusDone || row.status === OneOffListStatusCancelled
  return recorded && row.elapsed_time !== undefined ? formatDuration(row.elapsed_time) : ""
}

export const joinDot = (...parts: string[]) => parts.filter(Boolean).join(" · ")

/** The creation day and time, then the run time where the row has one. */
export function timeLine(row: OneOffListRow, now: number): string {
  const created = row.created_at ? new Date(row.created_at) : undefined
  return joinDot(
    created ? dayLabel(created, new Date(now)) : "",
    created ? `${pad(created.getHours())}:${pad(created.getMinutes())}` : "",
    duration(row, now),
  )
}
