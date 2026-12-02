import { useEffect, useRef } from "react"
import type { Connection } from "./connection"

export const REFETCH_DEBOUNCE_MS = 500

// Calls `refetch` once the server events settle, and on a reconnect.
// With `minIntervalMs`, `refetch` also runs at most once per interval: an event inside it waits for the
// interval's end, a later event does not push that back, and a hidden document refetches nothing. Returning
// to the tab sends an event (see `resync` in connection.ts), which then refetches under the same limit.
export function useRefetchOnEvents(
  conn: Connection | undefined,
  refetch: () => void,
  debounceMs = REFETCH_DEBOUNCE_MS,
  minIntervalMs?: number,
) {
  // Starts at mount: the page has just fetched. Survives `conn` changes.
  const lastRun = useRef(Date.now())
  useEffect(() => {
    if (!conn) return
    let timer: ReturnType<typeof setTimeout> | undefined
    const run = () => {
      timer = undefined
      if (minIntervalMs !== undefined) {
        if (document.visibilityState === "hidden") return
        lastRun.current = Date.now()
      }
      refetch()
    }
    const schedule = () => {
      if (minIntervalMs === undefined) {
        clearTimeout(timer)
        timer = setTimeout(run, debounceMs)
        return
      }
      if (timer !== undefined || document.visibilityState === "hidden") return
      const wait = lastRun.current + minIntervalMs - Date.now()
      timer = setTimeout(run, Math.max(debounceMs, wait))
    }
    const off = conn.onEvent(schedule)
    // A reconnect takes a new snapshot without notifying event listeners, so watch `connected` itself.
    let wasConnected = conn.getState().connected
    const offState = conn.subscribe(() => {
      const { connected } = conn.getState()
      if (connected && !wasConnected) {
        if (minIntervalMs === undefined) refetch()
        else schedule()
      }
      wasConnected = connected
    })
    return () => {
      off()
      offState()
      clearTimeout(timer)
    }
  }, [conn, refetch, debounceMs, minIntervalMs])
}
