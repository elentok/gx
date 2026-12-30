import { useCallback, useEffect, useRef, useState } from "react"
import type { RestartBlocker } from "../generated/ops"
import { useLatest } from "../hooks"
import type { FetchRestartBlockers } from "./api"

export const BLOCKERS_POLL_MS = 3000

/** The work that keeps Restart off, fetched on mount and polled while `active`. */
export function useRestartBlockers(fetchBlockers: FetchRestartBlockers, active: boolean) {
  const [blockers, setBlockers] = useState<RestartBlocker[]>([])
  const fetcher = useLatest(fetchBlockers)
  // An answer older than the one on screen is dropped; a slow one still counts.
  const sent = useRef(0)
  const applied = useRef(0)

  const refresh = useCallback(() => {
    const n = ++sent.current
    const apply = (next: RestartBlocker[]) => {
      if (n < applied.current) return
      applied.current = n
      setBlockers(next)
    }
    fetcher.current().then(
      (r) => apply(r.blockers),
      // A failed read must not lock the button: the server refuses a blocked restart itself.
      () => apply([]),
    )
  }, [])

  useEffect(() => {
    if (!active) return
    refresh()
    const id = setInterval(refresh, BLOCKERS_POLL_MS)
    return () => clearInterval(id)
  }, [active, refresh])

  return { blockers, refresh }
}
