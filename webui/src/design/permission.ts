import { useEffect, useState } from "react"
import type { SessionPermissionResponse } from "../generated/server"
import { useLatest } from "../hooks"
import { fetchJson } from "../ticket/detail"

export type FetchPermission = (sessionId: string) => Promise<SessionPermissionResponse | undefined>

/** The dialog a Blocked session waits on. Undefined when it cannot be read: the caller falls back to a plain notice. */
export const fetchPermission: FetchPermission = async (sessionId) => {
  const res = await fetchJson<SessionPermissionResponse>(
    `/v1/sessions/permission?session=${encodeURIComponent(sessionId)}`,
    "session permission",
  )
  return res.kind === "ok" ? res.detail : undefined
}

type Read = { sessionId: string; round: number; value?: SessionPermissionResponse }

// The generated file is imported for types only: its tygo constants are not runtime values.
const UNREADABLE = "unreadable"

/** Bounded, because some dialogs never parse. */
const RETRY_DELAYS_MS = [500, 1000, 2000, 4000, 8000]

/**
 * Reads the prompt until it is readable, then keeps it: it is the text the person answers, so it
 * must not change under them. Only `reread` replaces it, once the server says it is stale. The
 * retries are there because Claude can report Blocked before it draws the dialog.
 */
export function usePermission(sessionId: string, enabled: boolean, read: FetchPermission) {
  const [done, setDone] = useState<Read>()
  const [round, setRound] = useState(0)
  // `read` is a prop that tests stub; a new identity must not re-read.
  const latestRead = useLatest(read)
  useEffect(() => {
    if (!enabled) return
    let live = true
    let timer: ReturnType<typeof setTimeout> | undefined
    const attempt = (retries: number) => {
      const settle = (value?: SessionPermissionResponse) => {
        if (!live) return
        setDone({ sessionId, round, value })
        const readable = value && value.kind !== UNREADABLE
        if (!readable && retries < RETRY_DELAYS_MS.length)
          timer = setTimeout(attempt, RETRY_DELAYS_MS[retries], retries + 1)
      }
      latestRead.current(sessionId).then(settle, () => settle())
    }
    attempt(0)
    return () => {
      live = false
      clearTimeout(timer)
    }
  }, [sessionId, enabled, round])
  const current = done?.sessionId === sessionId && done.round === round
  return {
    permission: current ? done.value : undefined,
    reread: () => setRound((n) => n + 1),
  }
}
