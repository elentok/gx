import { useEffect, useState } from "react"
import { RESYNC_EVENT, type Connection } from "../connection"
import {
  EventBudgetChanged,
  EventLimitsChanged,
  EventLimitsReadEnded,
  EventLimitsReadStarted,
  type UsageSummary,
} from "../generated/server"
import { fetchJson } from "../ticket/detail"

const REFETCH_EVENTS: string[] = [
  RESYNC_EVENT,
  EventLimitsChanged,
  EventBudgetChanged,
  EventLimitsReadStarted,
  EventLimitsReadEnded,
]

export type FetchSummary = () => Promise<UsageSummary>

export const REFRESH_MS = 60_000

// A bad status and not-found both count as a failed fetch.
export const fetchSummary: FetchSummary = async () => {
  const r = await fetchJson<UsageSummary>("/v1/usage/summary", "usage summary")
  if (r.kind !== "ok") throw new Error("usage summary: not found")
  return r.detail
}

export interface UsageSummaryState {
  summary: UsageSummary
  /** Date.now() when the summary arrived, or later when a read time stopped being "just now". */
  now: number
}

// The first moment after `now` at which a shown "just now" has to become an age. It must match
// readTime, which shows no "just now" for a failed provider.
function nextJustNowEnd({ summary, now }: UsageSummaryState): number | undefined {
  const ends = [summary.limits, summary.codex].flatMap((l) =>
    l?.read_at === undefined || l.failed ? [] : [l.read_at * 1000 + 60_000],
  )
  const pending = ends.filter((end) => end > now)
  return pending.length ? Math.min(...pending) : undefined
}

// Not useFetched: a failed refresh must clear the data, and nothing is cached across reloads.
// Returns null until the first fetch succeeds and again after any failed refresh.
export function useUsageSummary(
  conn: Connection,
  fetcher: FetchSummary = fetchSummary,
): UsageSummaryState | null {
  const [state, setState] = useState<UsageSummaryState | null>(null)

  useEffect(() => {
    let latest = 0
    const refetch = () => {
      const n = ++latest
      fetcher().then(
        (summary) => {
          if (n === latest) setState({ summary, now: Date.now() })
        },
        () => {
          if (n === latest) setState(null)
        },
      )
    }
    refetch()
    const timer = setInterval(refetch, REFRESH_MS)
    const off = conn.onEvent((_address, type) => {
      if (REFETCH_EVENTS.includes(type)) refetch()
    })
    return () => {
      clearInterval(timer)
      off()
      latest++
    }
  }, [conn, fetcher])

  // The refresh interval alone can leave "just now" up for almost two intervals. One timeout for
  // that moment costs less when idle than a faster tick.
  useEffect(() => {
    const end = state && nextJustNowEnd(state)
    if (!end) return
    const timer = setTimeout(() => setState({ ...state, now: Date.now() }), end - Date.now())
    return () => clearTimeout(timer)
  }, [state])

  return state
}
