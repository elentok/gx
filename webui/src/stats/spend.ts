import { apiFetch } from "../apiFetch"
import type { Connection } from "../connection"
import type { Spend } from "../generated/server"
import { useFetched } from "../useFetched"
import { STATS_REFETCH_INTERVAL_MS } from "./stats"

export type { Spend }

/** `group` is an exact Agent group name; empty or absent reads every group. */
export type FetchSpend = (group?: string) => Promise<Spend>

export const fetchSpend: FetchSpend = async (group) => {
  const query = group ? `?group=${encodeURIComponent(group)}` : ""
  const res = await apiFetch(`/v1/stats/spend${query}`)
  if (!res.ok) throw new Error(`spend: HTTP ${res.status}`)
  return res.json()
}

// Same refetch pace as the Stats page: the read walks the spend store.
export function useSpend(fetcher: FetchSpend = fetchSpend, conn?: Connection, group = "") {
  const { data, failed, source, retry } = useFetched("spend", () => fetcher(group), conn, {
    id: `spend:${group}`,
    minRefetchIntervalMs: STATS_REFETCH_INTERVAL_MS,
  })
  return { spend: data, failed, source, retry }
}
