import { useCallback, useEffect, useRef, useState } from "react"
import { apiFetch } from "../apiFetch"
import { RESYNC_EVENT, type Connection } from "../connection"
import type { TicketDetail } from "../generated/server"
import { useLatest } from "../hooks"
import { readPageCache, writePageCache } from "../pageCache"

export type { TicketDetail }

export type DetailResult<T = TicketDetail> =
  | { kind: "ok"; detail: T }
  | { kind: "not-found"; message?: string }

export type FetchDetail = (address: string) => Promise<DetailResult>

export async function fetchJson<T>(url: string, label: string): Promise<DetailResult<T>> {
  const res = await apiFetch(url)
  if (res.status === 404 || res.status === 400) return { kind: "not-found" }
  if (!res.ok) throw new Error(`${label}: HTTP ${res.status}`)
  return { kind: "ok", detail: await res.json() }
}

/** Like `DetailResult`, but a 404 keeps the server's message for the page to show. */
export type MessageResult<T> = { kind: "ok"; detail: T } | { kind: "not-found"; message: string }

export async function fetchJsonWithMessage<T>(
  url: string,
  label: string,
): Promise<MessageResult<T>> {
  const res = await apiFetch(url)
  if (res.status === 404) return { kind: "not-found", message: (await res.text()).trim() }
  if (!res.ok) throw new Error(`${label}: HTTP ${res.status}`)
  return { kind: "ok", detail: await res.json() }
}

export const fetchDetail: FetchDetail = (address) =>
  fetchJson(`/v1/tickets/detail?address=${encodeURIComponent(address)}`, "detail")

export interface DetailState<T = TicketDetail> {
  detail: T | null
  notFound: boolean
  /** What the not-found result said, if its fetcher keeps one. */
  message?: string
  /** Where the shown detail came from: the page cache seed, or a fetch. */
  source: "cache" | "network"
  /** Re-reads the detail; call it after each POST. */
  refetch: () => void
}

// A ticket address is <project>:<epic>/<id>; the page refetches for any ticket of its epic.
export const epicOfTicket = (address: string) =>
  address.slice(0, Math.max(0, address.lastIndexOf("/")))

export function useTicketDetail(
  address: string,
  conn: Connection,
  fetcher: FetchDetail = fetchDetail,
): DetailState {
  return useDetail(address, conn, fetcher, {
    watchPrefix: `${epicOfTicket(address)}/`,
    cacheKey: "ticket",
  })
}

export interface DetailOptions<T = TicketDetail> {
  /** The page also goes stale on an event whose address starts with this: an epic's tickets, a ticket's epic-mates. */
  watchPrefix?: string
  /** Names the sessionStorage entry that repaints this page after a reload. */
  cacheKey?: string
  /**
   * Also stale on an event this accepts, for a page whose key is not the event's address. The
   * last argument is the detail shown for this address, or null. Read through a ref, so a new
   * closure on each render is fine and never fetches.
   */
  accepts?: (
    address: string | undefined,
    type: string,
    data: Record<string, unknown>,
    shown: T | null,
  ) => boolean
  /**
   * Names what the shown detail lacks, or "". The page refetches once for each distinct
   * non-empty key.
   */
  missing?: (shown: T) => string
}

// A failed fetch keeps the last detail on screen: the Offline strip says why it may be stale.
export function useDetail<T>(
  address: string,
  conn: Connection,
  fetcher: (address: string) => Promise<DetailResult<T>>,
  // Callers pass a new object on every render, so hooks depend on its fields, never on the object.
  { watchPrefix, cacheKey, accepts, missing }: DetailOptions<T> = {},
): DetailState<T> {
  const [state, setState] = useState<{
    address: string
    detail: T | null
    notFound: boolean
    message?: string
    source: "cache" | "network"
  }>(() => ({
    address,
    detail: cacheKey ? readPageCache<T>(cacheKey, address) : null,
    notFound: false,
    source: "cache",
  }))
  const latest = useRef(0)
  const current = useLatest(address)
  // Another ticket's detail must never show under this address while it loads.
  const mine = state.address === address
  const shown = mine ? state.detail : null
  const shownRef = useLatest(shown)
  const acceptsRef = useLatest(accepts)

  const refetch = useCallback(() => {
    // A callback kept from an earlier address (a POST that returns after the person moved on) must not bump
    // the counter: that would drop the fetch of the page now shown and leave it blank.
    if (address !== current.current) return
    const n = ++latest.current
    fetcher(address).then(
      (r) => {
        if (n !== latest.current) return
        if (cacheKey && r.kind === "ok") writePageCache(cacheKey, r.detail, address)
        setState(
          r.kind === "ok"
            ? { address, detail: r.detail, notFound: false, source: "network" }
            : { address, detail: null, notFound: true, message: r.message, source: "network" },
        )
      },
      () => {},
    )
  }, [address, fetcher, cacheKey])

  useEffect(() => {
    refetch()
    const off = conn.onEvent((a, type, data) => {
      if (
        type === RESYNC_EVENT ||
        a === address ||
        (watchPrefix && a?.startsWith(watchPrefix)) ||
        acceptsRef.current?.(a, type, data, shownRef.current)
      )
        refetch()
    })
    // Events sent while the stream was down never reach `onEvent`, so a reopened stream refetches.
    // The first stream replays from the snapshot, so it misses nothing.
    let streams = conn.getState().streams
    const offState = conn.subscribe(() => {
      const next = conn.getState().streams
      if (streams > 0 && next > streams) refetch()
      streams = next
    })
    return () => {
      off()
      offState()
      latest.current++
    }
  }, [address, conn, refetch, watchPrefix])

  // Declared after the first-fetch effect, so a page seeded from the cache keeps its fetch order.
  const refetched = useRef("")
  const lacks = shown && missing ? missing(shown) : ""
  useEffect(() => {
    if (!lacks || refetched.current === lacks) return
    refetched.current = lacks
    refetch()
  }, [lacks, refetch])

  return {
    detail: shown,
    notFound: mine && state.notFound,
    message: mine ? state.message : undefined,
    source: state.source,
    refetch,
  }
}
