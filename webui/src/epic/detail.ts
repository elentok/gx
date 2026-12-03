import { useCallback } from "react"
import type { Connection } from "../connection"
import type { EpicDetail, EpicDetailRow } from "../generated/server"
import { fetchJson, useDetail, type DetailResult, type DetailState } from "../ticket/detail"

export type { EpicDetail, EpicDetailRow }

export type FetchEpicDetail = (address: string) => Promise<DetailResult<EpicDetail>>

export const fetchEpicDetail: FetchEpicDetail = (address) =>
  fetchJson(`/v1/epics/detail?address=${encodeURIComponent(address)}`, "epic detail")

export const fetchArchivedEpicDetail: FetchEpicDetail = (address) =>
  fetchJson(
    `/v1/epics/archived/detail?address=${encodeURIComponent(address)}`,
    "archived epic detail",
  )

export function useEpicDetail(
  address: string,
  conn: Connection,
  fetcher?: FetchEpicDetail,
  archived = false,
): DetailState<EpicDetail> {
  // A Retro is a one-off ticket, and a map's published tickets live in its -impl epic, so both
  // send events with an address outside this epic. The -impl epic's own record sends its bare
  // address, matched exactly so that a longer epic name does not match.
  const oneOffs = `${address.split(":")[0]}:one-offs/`
  const impl = `${address}-impl`
  const accepts = useCallback(
    (a: string | undefined, type: string) =>
      type === "ticket-changed" &&
      !!a &&
      (a.startsWith(oneOffs) || a === impl || a.startsWith(`${impl}/`)),
    [oneOffs, impl],
  )
  // The archive address can equal an active one later, so the two pages keep separate caches.
  return useDetail(
    address,
    conn,
    fetcher ?? (archived ? fetchArchivedEpicDetail : fetchEpicDetail),
    { watchPrefix: `${address}/`, cacheKey: archived ? "archived-epic" : "epic", accepts },
  )
}
