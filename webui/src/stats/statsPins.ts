import { useRef, useState } from "react"
import { apiFetch } from "../apiFetch"
import type { Connection } from "../connection"
import type { StatsPinRequest, StatsPins } from "../generated/ops"
import { showToast } from "../ui/toaster"
import { useFetched, type FetchedState } from "../useFetched"
import { WriteError, writeErrorText } from "../useWrite"

export type FetchStatsPins = () => Promise<StatsPins>
export type PostStatsPin = (req: StatsPinRequest) => Promise<void>

export const fetchStatsPins: FetchStatsPins = async () => {
  const res = await apiFetch("/v1/stats/pins")
  if (!res.ok) throw new Error(`stats pins: HTTP ${res.status}`)
  return res.json()
}

export const postStatsPin: PostStatsPin = async (req) => {
  const res = await apiFetch("/v1/stats/pins", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(req),
  })
  if (!res.ok)
    throw new WriteError((await res.text().catch(() => "")).trim() || `HTTP ${res.status}`)
}

// A choice the fetched ids may not hold yet. `saved` numbers the successful writes.
type PinOp = StatsPinRequest & { saved?: number }

const applyOp = (ids: string[], { id, pinned }: PinOp) => {
  if (!pinned) return ids.filter((other) => other !== id)
  return ids.includes(id) ? ids : [...ids, id]
}

export interface StatsPinsState {
  /** The pinned chart ids in pin order; null until the first read. */
  pins: string[] | null
  failed: boolean
  source: FetchedState<StatsPins>["source"]
  retry: () => void
  /** `onRevert` runs when the save fails, before the card moves back. */
  toggle: (id: string, pinned: boolean, onRevert?: () => void) => void
}

export function useStatsPins(
  fetcher: FetchStatsPins = fetchStatsPins,
  post: PostStatsPin = postStatsPin,
  conn?: Connection,
): StatsPinsState {
  const [ops, setOps] = useState<PinOp[]>([])
  const saves = useRef(0)
  // One chain, so the server gets the clicks in click order and none is dropped.
  const writes = useRef(Promise.resolve())
  const { data, failed, source, retry } = useFetched(
    "stats-pins",
    async () => {
      // Read before the request: only these writes are surely in the answer.
      const seen = saves.current
      const { ids } = await fetcher()
      return { ids, seen }
    },
    conn,
    // Another device's pins are not announced to a page that was in the background.
    { refetchOnFocus: true },
  )

  const toggle = (id: string, pinned: boolean, onRevert?: () => void) => {
    const op: PinOp = { id, pinned }
    setOps((all) => [...all, op])
    writes.current = writes.current
      .then(() => post({ id, pinned }))
      .then(
        () => {
          const saved = ++saves.current
          setOps((all) => all.map((o) => (o === op ? { ...o, saved } : o)))
          void retry()
        },
        // Only this click's op goes, so the newest read and the other choices stay.
        (err) => {
          onRevert?.()
          setOps((all) => all.filter((o) => o !== op))
          showToast({ type: "error", title: writeErrorText(err) })
        },
      )
  }

  // A cached `seen` counts the writes of an older page session.
  const unseen = ops.filter(
    (o) => source !== "network" || o.saved === undefined || o.saved > data!.seen,
  )
  const pins = data ? unseen.reduce(applyOp, data.ids) : null

  return { pins, failed, source, retry, toggle }
}
