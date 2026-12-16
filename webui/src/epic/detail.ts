import { useCallback, useEffect, useRef } from "react"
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
  listedSlices?: string[],
): DetailState<EpicDetail> {
  // A Retro is a one-off ticket, and a Design's published tickets live in its Slice epics, so both
  // send events with an address outside this epic. A Slice's own record sends its bare address,
  // matched exactly so that a longer epic name does not match. The Slices come from the joined
  // list card and from the loaded detail, so an archived page works without a list.
  const oneOffs = `${address.split(":")[0]}:one-offs/`
  const slices = useRef<string[]>([])
  // A queue replace sends no address. A Slice page names a Slice of its Design to queue or remove
  // first, so it takes every queue change of its project.
  const isSlice = useRef(false)
  const project = `${address.split(":")[0]}:`
  const accepts = useCallback(
    (a: string | undefined, type: string) =>
      (type === "queue-changed" &&
        isSlice.current &&
        (!a || (a.startsWith(project) && !a.startsWith(oneOffs)))) ||
      (!!a &&
        ((type === "ticket-changed" && a.startsWith(oneOffs)) ||
          slices.current.some((s) => a === s || a.startsWith(`${s}/`)))),
    [oneOffs, project],
  )
  // The archive address can equal an active one later, so the two pages keep separate caches.
  const state = useDetail(
    address,
    conn,
    fetcher ?? (archived ? fetchArchivedEpicDetail : fetchEpicDetail),
    { watchPrefix: `${address}/`, cacheKey: archived ? "archived-epic" : "epic", accepts },
  )
  const detailSlices = (state.detail?.slices ?? []).map((s) => s.address)
  isSlice.current = !!state.detail?.slice_of
  slices.current = [...new Set([...(listedSlices ?? []), ...detailSlices])]
  // A Slice that appears in the list after the detail loaded is missing from the detail: refetch once.
  const missing = (listedSlices ?? []).filter((s) => !detailSlices.includes(s)).join(",")
  const refetched = useRef("")
  const loaded = !!state.detail
  const { refetch } = state
  useEffect(() => {
    if (!loaded || !missing || refetched.current === missing) return
    refetched.current = missing
    refetch()
  }, [loaded, missing, refetch])
  return state
}
