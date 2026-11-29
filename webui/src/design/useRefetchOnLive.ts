import { useEffect, useRef } from "react"
import type { SessionInfo } from "../generated/server"

/**
 * Reads the Design's detail again when its live sessions change: `deletable` depends on them, and a
 * session stop is no ticket event. The header ring reads the detail's `working` flag, which follows
 * each session's state and background mark.
 */
export function useRefetchOnLive(live: SessionInfo[], refetch: () => void) {
  const liveKey = live
    .map((s) => `${s.id}:${s.status.state}:${s.status.background ? "bg" : ""}`)
    .join(",")
  const seen = useRef(liveKey)
  useEffect(() => {
    if (seen.current === liveKey) return
    seen.current = liveKey
    refetch()
  }, [liveKey, refetch])
}
