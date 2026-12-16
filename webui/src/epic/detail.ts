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
  { archived = false, listedSlices }: { archived?: boolean; listedSlices?: string[] } = {},
): DetailState<EpicDetail> {
  // A Retro is a one-off ticket, and a Design's published tickets live in its Slice epics, so both
  // send events with an address outside this epic. A Slice's own record sends its bare address,
  // matched exactly so that a longer epic name does not match. The Slices come from the joined
  // list card and from the loaded detail, so an archived page works without a list.
  const project = `${address.split(":")[0]}:`
  const oneOffs = `${project}one-offs/`
  const detailSlices = (d: EpicDetail | null) => (d?.slices ?? []).map((s) => s.address)
  // The archive address can equal an active one later, so the two pages keep separate caches.
  return useDetail(
    address,
    conn,
    fetcher ?? (archived ? fetchArchivedEpicDetail : fetchEpicDetail),
    {
      watchPrefix: `${address}/`,
      cacheKey: archived ? "archived-epic" : "epic",
      accepts: (a, type, _data, shown) =>
        // A queue replace sends no address. A Slice page names a Slice of its Design to queue or
        // remove first, so it takes every queue change of its project.
        (type === "queue-changed" &&
          !!shown?.slice_of &&
          (!a || (a.startsWith(project) && !a.startsWith(oneOffs)))) ||
        (!!a &&
          ((type === "ticket-changed" && a.startsWith(oneOffs)) ||
            [...(listedSlices ?? []), ...detailSlices(shown)].some(
              (s) => a === s || a.startsWith(`${s}/`),
            ))),
      // A Slice that appears in the list after the detail loaded is missing from it: refetch once.
      missing: (d) => {
        const have = detailSlices(d)
        return (listedSlices ?? []).filter((s) => !have.includes(s)).join(",")
      },
    },
  )
}
