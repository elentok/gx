import { useEffect, useRef } from "react"
import type { Connection } from "./connection"

export const REFETCH_DEBOUNCE_MS = 500

type RefetchPolicy = { onEvent: () => void; onReconnect: () => void; cancel: () => void }

// A trailing debounce: each event restarts the timer, and a reconnect refetches at once.
function debouncePolicy(refetch: () => void, debounceMs: number): RefetchPolicy {
  let timer: ReturnType<typeof setTimeout> | undefined
  const cancel = () => clearTimeout(timer)
  return {
    onEvent: () => {
      cancel()
      timer = setTimeout(refetch, debounceMs)
    },
    // A return to the tab also sends an event; this refetch covers its pending one.
    onReconnect: () => {
      cancel()
      refetch()
    },
    cancel,
  }
}

// At most one run per `minIntervalMs`: an event inside the interval waits for its end, a later event does
// not push that back, and a hidden document refetches nothing. Returning to the tab sends an event (see
// `resync` in connection.ts), which then refetches under the same limit.
function throttlePolicy(
  refetch: () => void,
  debounceMs: number,
  minIntervalMs: number,
  lastRun: { current: number },
): RefetchPolicy {
  let timer: ReturnType<typeof setTimeout> | undefined
  const run = () => {
    timer = undefined
    if (document.visibilityState === "hidden") return
    lastRun.current = Date.now()
    refetch()
  }
  const schedule = () => {
    if (timer !== undefined || document.visibilityState === "hidden") return
    const wait = lastRun.current + minIntervalMs - Date.now()
    timer = setTimeout(run, Math.max(debounceMs, wait))
  }
  return { onEvent: schedule, onReconnect: schedule, cancel: () => clearTimeout(timer) }
}

// Calls `refetch` on server events and on a reconnect: debounced by default, throttled with
// `minIntervalMs`.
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
    const policy =
      minIntervalMs === undefined
        ? debouncePolicy(refetch, debounceMs)
        : throttlePolicy(refetch, debounceMs, minIntervalMs, lastRun)
    const off = conn.onEvent(policy.onEvent)
    // A reconnect takes a new snapshot without notifying event listeners, so watch the state itself.
    // A quick one (a server restart) never turns `connected` false, so a replaced stream counts too.
    let last = conn.getState()
    const offState = conn.subscribe(() => {
      const next = conn.getState()
      const replaced = last.streams > 0 && next.streams > last.streams
      // With no stream before it, only `connected` tells that an offline page is back.
      const firstUp = !next.streams && next.connected && !last.connected
      last = next
      if (replaced || firstUp) policy.onReconnect()
    })
    return () => {
      off()
      offState()
      policy.cancel()
    }
  }, [conn, refetch, debounceMs, minIntervalMs])
}
