import { useEffect, useState } from "react"
import { apiFetch } from "../apiFetch"
import type { Connection } from "../connection"
import type { FocusReport } from "../generated/server"

export type PostFocus = (report: FocusReport) => Promise<unknown>

// Same-origin, so the browser sends the Origin header the server's CSRF guard checks.
export const postFocus: PostFocus = async (report) => {
  await apiFetch("/v1/sessions/focus", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(report),
  })
}

const visible = () => document.visibilityState === "visible"

// The server drops a report older than the last one it applied for this client. Pages share the client, so
// the count is the tab's, not one hook's: a leaving page's report must stay older than the next page's.
let seq = 0

// Reports whether the tab is visible, on any page, so the server skips a push the open tab's toast already shows.
// Only the shell mounts this, once. It shares the report counter with useFocusReport.
export function useTabVisibleReport(
  conn: Connection,
  streams: number,
  post: PostFocus = postFocus,
) {
  const [focused, setFocused] = useState(visible)
  useEffect(() => {
    const on = () => setFocused(visible())
    document.addEventListener("visibilitychange", on)
    return () => document.removeEventListener("visibilitychange", on)
  }, [])
  useEffect(() => {
    if (streams === 0) return
    void post({ client: conn.clientId, focused, tab: true, seq: ++seq }).catch(() => {})
  }, [conn, post, focused, streams])
}

let onScreen: string | undefined

/** The chat that a page shows beside its own content, where the route does not name it. */
export const chatOnScreen = () => onScreen

export function useChatOnScreen(session: string | undefined) {
  useEffect(() => {
    onScreen = session
    return () => {
      onScreen = undefined
    }
  }, [session])
}

// Reports the tab's focus (its visibility), the session on screen and whether its working card shows, again
// on every change. A new event stream also reports again: the server forgets a client when its stream closes.
export function useFocusReport(
  conn: Connection,
  session: string | undefined,
  streams: number,
  card: boolean,
  post: PostFocus = postFocus,
) {
  const [focused, setFocused] = useState(visible)
  useEffect(() => {
    const on = () => setFocused(visible())
    document.addEventListener("visibilitychange", on)
    return () => document.removeEventListener("visibilitychange", on)
  }, [])
  useEffect(() => {
    if (streams === 0) return
    void post({
      client: conn.clientId,
      focused,
      session: session ?? "",
      card: card || undefined,
      seq: ++seq,
    }).catch(() => {})
  }, [conn, post, focused, session, card, streams])
  // Keyed on conn and post only: a stream or session change must not post a transient "left" that could land after the next report.
  useEffect(
    () => () => {
      void post({ client: conn.clientId, focused: false, session: "", seq: ++seq }).catch(() => {})
    },
    [conn, post],
  )
}
