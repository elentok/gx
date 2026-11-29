import { useEffect, useState } from "react"
import { apiFetchSide } from "../apiFetch"
import type { SessionCommandEntry, SessionCommandsResponse } from "../generated/server"
import { useLatest } from "../hooks"

export type SessionTarget = { sessionId: string }
/** The folder and harness of a First prompt. `harness` is a plain string so a saved value passes as is. */
export type ProjectTarget = { project: string; dir: string; harness: string }
export type CommandTarget = SessionTarget | ProjectTarget
/** A project target whose folder the caller does not know yet. It keeps the harness, so `$` still opens the menu. */
export type PendingTarget = { harness: string; pending: "loading" | "failed" }

export type FetchCommands = (
  target: CommandTarget,
  kind: "/" | "$",
) => Promise<SessionCommandsResponse>

export const fetchCommands: FetchCommands = async (target, kind) => {
  const q = new URLSearchParams({ kind })
  if ("sessionId" in target) q.set("session", target.sessionId)
  else {
    q.set("project", target.project)
    q.set("dir", target.dir)
    q.set("harness", target.harness)
  }
  const res = await apiFetchSide(`/v1/sessions/commands?${q}`)
  if (!res.ok) throw new Error(`session commands: HTTP ${res.status}`)
  return res.json()
}

export const COMMAND_LIST_MAX_AGE_MS = 60_000

export interface CommandList {
  entries: SessionCommandEntry[]
  status: "loading" | "ready" | "failed"
  /** The harness did not answer: entries are only the built-ins. */
  degraded: boolean
}

interface Cached {
  entries: SessionCommandEntry[]
  degraded: boolean
  at: number
}

// The last list per key, in memory only: it is never persisted.
const cache = new Map<string, Cached>()

export const clearCommandListCache = () => cache.clear()

const keyOf = (target: CommandTarget | PendingTarget, kind: string) => {
  if ("sessionId" in target) return `${kind}|s|${target.sessionId}`
  if ("pending" in target) return `${kind}|pending`
  return `${kind}|p|${target.harness}|${target.project}|${target.dir}`
}

const fromCache = (c: Cached | undefined): CommandList =>
  c
    ? { entries: c.entries, status: "ready", degraded: c.degraded }
    : { entries: [], status: "loading", degraded: false }

/** Shows the last list at once and re-reads it when it is older than a minute, each time `enabled` turns on (a menu opens). A failed refresh keeps the last list. A pending target reads nothing. */
export function useCommandList(
  target: CommandTarget | PendingTarget,
  kind: "/" | "$",
  fetcher: FetchCommands = fetchCommands,
  enabled = true,
): CommandList {
  const key = keyOf(target, kind)
  // Callers rebuild `target` each render; `key` is its identity, so the effect reads the latest one.
  const targetRef = useLatest(target)
  const [state, setState] = useState<{ key: string; list: CommandList }>(() => ({
    key,
    list: fromCache(cache.get(key)),
  }))
  // Switching key shows that key's cache on the same render, not one render late.
  const list = state.key === key ? state.list : fromCache(cache.get(key))

  useEffect(() => {
    const cached = cache.get(key)
    setState({ key, list: fromCache(cached) })
    const current = targetRef.current
    if (!enabled || "pending" in current) return
    if (cached && Date.now() - cached.at < COMMAND_LIST_MAX_AGE_MS) return
    let live = true
    fetcher(current, kind).then(
      (res) => {
        const entry = { entries: res.entries ?? [], degraded: res.degraded, at: Date.now() }
        cache.set(key, entry)
        if (live) setState({ key, list: fromCache(entry) })
      },
      () => {
        if (live && !cached)
          setState({ key, list: { entries: [], status: "failed", degraded: false } })
      },
    )
    return () => {
      live = false
    }
  }, [key, kind, fetcher, enabled])

  if ("pending" in target) return { entries: [], status: target.pending, degraded: false }
  return list
}
