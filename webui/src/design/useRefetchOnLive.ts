import { useEffect, useRef } from "react"
import type { Connection } from "../connection"
import type { SessionInfo } from "../generated/server"
import { EventSessionSubagentChanged } from "./chat"

/**
 * A ticket writer's progress is no ticket event, so the shown session's transcript events stand in
 * for it. No `sessionId` means nothing to follow. A subagent event counts only for this tab.
 */
export function useRefetchOnWriting(
  sessionId: string | undefined,
  conn: Connection,
  refetch: () => void,
) {
  useEffect(() => {
    if (!sessionId) return
    const off = conn.onEvent((address, type, data) => {
      if (address !== sessionId) return
      if (
        type === "session-chat-changed" ||
        (type === EventSessionSubagentChanged && data?.client === conn.clientId)
      )
        refetch()
    })
    return () => void off()
  }, [sessionId, conn, refetch])
}

/**
 * A running writer's tool call writes only its subagent file, which publishes no event while the
 * main session is quiet. The connection's `tick` bounds how stale its last activity can read.
 */
export function useRefetchOnTick(active: boolean, tick: number, refetch: () => void) {
  const seen = useRef(tick)
  useEffect(() => {
    if (seen.current === tick) return
    seen.current = tick
    if (active) refetch()
  }, [active, tick, refetch])
}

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
