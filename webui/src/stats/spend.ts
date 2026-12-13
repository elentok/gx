import { apiFetch } from "../apiFetch"
import type { Connection } from "../connection"
import type { Spend } from "../generated/server"
import { useFetched } from "../useFetched"
import type { DateRange } from "./spendRange"
import { STATS_REFETCH_INTERVAL_MS } from "./stats"

export type { Spend }

/**
 * `group` is an exact Agent group name; empty or absent reads every group.
 * `steps` are "<limit id>@<window start>" values: that limit shows the named past window.
 */
export type FetchSpend = (group?: string, steps?: string[], range?: DateRange) => Promise<Spend>

export const fetchSpend: FetchSpend = async (group, steps = [], range) => {
  const query = new URLSearchParams()
  if (group) query.set("group", group)
  for (const s of steps) query.append("step", s)
  if (range) {
    query.set("from", range.from)
    query.set("to", range.to)
  }
  const text = query.toString()
  const res = await apiFetch(`/v1/stats/spend${text ? `?${text}` : ""}`)
  if (!res.ok) throw new Error(`spend: HTTP ${res.status}`)
  return res.json()
}

// Same refetch pace as the Stats page: the read walks the spend store.
export function useSpend(
  fetcher: FetchSpend = fetchSpend,
  conn?: Connection,
  group = "",
  steps: string[] = [],
  range?: DateRange,
) {
  const { data, failed, source, retry } = useFetched(
    "spend",
    () => fetcher(group, steps, range),
    conn,
    {
      id: `spend:${group}:${steps.join(",")}:${range ? `${range.from}..${range.to}` : ""}`,
      minRefetchIntervalMs: STATS_REFETCH_INTERVAL_MS,
    },
  )
  return { spend: data, failed, source, retry }
}
