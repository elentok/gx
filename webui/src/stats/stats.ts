import { useRef } from "react"
import { apiFetch } from "../apiFetch"
import type { Connection } from "../connection"
import {
  StatsDefaultRange,
  StatsRangeMonth,
  StatsRangeQuarter,
  StatsRangeTwoWeeks,
  type Stats,
} from "../generated/server"
import { dayAxis } from "../ui/day-chart/dayAxis"
import { useFetched, type FetchedState } from "../useFetched"

export type { Stats }

// The day axis every stat card draws.
export const axisOf = ({ range, days, coming_days }: Stats) => dayAxis(range, days, coming_days)

export const RANGES = [StatsRangeTwoWeeks, StatsRangeMonth, StatsRangeQuarter]
export const DEFAULT_RANGE = StatsDefaultRange

// The two-week window runs from a week start, so it is not "the last 14 days".
export const rangeOptionLabel = (range: number) =>
  range === StatsRangeTwoWeeks ? "2 weeks" : `${range}d`
export const rangeSubtitle = (range: number) =>
  range === StatsRangeTwoWeeks ? "last week and this week" : `last ${range} days`

// Stats move slowly, and each read walks the whole store: events refetch at most this often, visible tab only.
export const STATS_REFETCH_INTERVAL_MS = 5 * 60 * 1000

export interface StatsQuery {
  range: number
  /** Empty means every project. */
  project: string
  /** Web performance counts dev samples too. */
  includeDev: boolean
}

export type FetchStats = (query: StatsQuery) => Promise<Stats>

export const fetchStats: FetchStats = async ({ range, project, includeDev }) => {
  const params = new URLSearchParams({ range: String(range) })
  if (project) params.set("project", project)
  if (includeDev) params.set("include_dev", "true")
  const res = await apiFetch(`/v1/stats?${params}`)
  if (!res.ok) throw new Error(`stats: HTTP ${res.status}`)
  return res.json()
}

// A bad range falls back to the default instead of showing an error.
export const parseRange = (raw: string | null) =>
  RANGES.find((r) => String(r) === raw) ?? DEFAULT_RANGE

export interface StatsState {
  stats: Stats | null
  /** The first fetch failed and nothing is on screen. */
  failed: boolean
  /** `stats` are from an earlier query and the current one is still loading. */
  stale: boolean
  /** `stats` are from an earlier query and the current one failed. */
  refetchFailed: boolean
  source: FetchedState<Stats>["source"]
  retry: () => void
}

export function useStats(
  query: StatsQuery,
  fetcher: FetchStats = fetchStats,
  conn?: Connection,
): StatsState {
  const { range, project, includeDev } = query
  const { data, failed, source, retry } = useFetched(
    // A new name whenever Stats gains a field: an older saved payload lacks it.
    "stats-v2",
    () => fetcher({ range, project, includeDev }),
    conn,
    {
      id: `${range}:${project}:${includeDev}`,
      minRefetchIntervalMs: STATS_REFETCH_INTERVAL_MS,
    },
  )
  // useFetched never shows another id's data, so a filter change reads as
  // "no data". Keep the last loaded stats here instead of changing that contract.
  const last = useRef<Stats | null>(null)
  if (data) last.current = data
  const stats = data ?? last.current
  // useFetched reports `failed` while its own data is null, which includes a failed filter change.
  const refetchFailed = failed && !data && !!stats
  return {
    stats,
    failed: failed && !stats,
    stale: !data && !!stats && !failed,
    refetchFailed,
    source,
    retry,
  }
}
