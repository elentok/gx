import { useCallback, useEffect, useRef, useState } from "react"
import { apiFetch } from "../apiFetch"
import {
  AttachEventBlocked,
  AttachEventOwner,
  type SessionAttachEvent,
  type SessionAttachRequest,
} from "../generated/server"
import { randomId } from "../connection"
import { useLatest } from "../hooks"
import { readWrite } from "./open"

/** `gx-typing` is gx holding the input: the holder then ignores a take-over. */
export type InputOwner = "self" | "other" | "gx" | "gx-typing"

export const OWNER_TEXT: Record<InputOwner, string> = {
  self: "Input: this client",
  other: "Input: another client",
  gx: "Input: gx",
  "gx-typing": "Input: gx is typing",
}

/** Why Take over is disabled. */
export const TYPING_REASON = "gx is typing. Take over when it is done."

/**
 * Opens the attach event stream for one client; returns the function that closes it. `enableTyping` says the
 * person confirmed Enable typing, which a Queue agent requires.
 */
export type SubscribeOwner = (
  target: string,
  client: string,
  onEvent: (ev: SessionAttachEvent) => void,
  enableTyping?: boolean,
) => () => void
export type TakeOver = (target: string, client: string, enableTyping?: boolean) => Promise<unknown>

export const subscribeOwner: SubscribeOwner = (target, client, onEvent, enableTyping) => {
  if (typeof EventSource === "undefined") return () => {}
  const q = new URLSearchParams({ id: target, client })
  if (enableTyping) q.set("enable_typing", "true")
  const es = new EventSource(`/v1/sessions/attach/events/?${q}`)
  const listen = (type: string) =>
    es.addEventListener(type, (e) => {
      try {
        onEvent({ ...JSON.parse((e as MessageEvent<string>).data), type })
      } catch {
        // A malformed event is dropped; the next owner report corrects the state.
      }
    })
  listen(AttachEventOwner)
  listen(AttachEventBlocked)
  return () => es.close()
}

export const postTakeOver: TakeOver = async (target, client, enableTyping) => {
  const body: SessionAttachRequest = { id: target, client, enable_typing: enableTyping }
  const res = await apiFetch("/v1/sessions/attach/takeover", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  })
  return readWrite(res)
}

export const BLOCKED_HINT_MS = 4000

let tabClient: string | undefined
/** One attach client id per browser tab, made on first use so a disabled hook makes none. */
export function tabClientId(): string {
  tabClient ??= `web-${randomId()}`
  return tabClient
}

/** Who owns the session's input, and whether this client's last key was blocked. */
export function useInputOwner(opts: {
  target: string
  enabled: boolean
  subscribe: SubscribeOwner
  takeOver: TakeOver
  enableTyping?: boolean
  hintMs?: number
}) {
  const [owner, setOwner] = useState<InputOwner>()
  const [blocked, setBlocked] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const latest = useLatest(opts)
  const { target, enabled, subscribe, enableTyping } = opts

  const clearHint = useCallback(() => {
    clearTimeout(timer.current)
    setBlocked(false)
  }, [])

  useEffect(() => {
    if (!enabled) return
    const onEvent = (ev: SessionAttachEvent) => {
      if (ev.type === AttachEventOwner) {
        setOwner(ev.self ? "self" : ev.held ? "gx-typing" : ev.gx ? "gx" : "other")
        if (ev.self) clearHint()
      } else if (ev.type === AttachEventBlocked) {
        setBlocked(true)
        clearTimeout(timer.current)
        timer.current = setTimeout(
          () => setBlocked(false),
          latest.current.hintMs ?? BLOCKED_HINT_MS,
        )
      }
    }
    const close = subscribe(target, tabClientId(), onEvent, enableTyping)
    return () => {
      close()
      clearTimeout(timer.current)
    }
  }, [target, enabled, subscribe, enableTyping, clearHint])

  const takeOver = useCallback(async () => {
    clearHint()
    const { takeOver: post, target, enableTyping } = latest.current
    await post(target, tabClientId(), enableTyping)
  }, [clearHint])

  return { owner, blocked, takeOver }
}
