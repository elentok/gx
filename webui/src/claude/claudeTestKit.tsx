import { act } from "@testing-library/react"
import type { ReactNode } from "react"
import { vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ClaudeLoginState } from "../generated/claudelogin"

/** A connection that only knows the Claude login state, which `set` changes. */
export function loginConnection(login?: ClaudeLoginState) {
  const listeners = new Set<() => void>()
  const snap = (next?: ClaudeLoginState) =>
    ({ snapshot: next ? { claude_login: { state: next } } : {} }) as ConnectionState
  let state = snap(login)
  const refresh = vi.fn()
  const conn = {
    refresh,
    getState: () => state,
    subscribe: (l: () => void) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    onEvent: () => () => {},
  } as unknown as Connection
  const set = (next?: ClaudeLoginState) =>
    act(() => {
      state = snap(next)
      for (const l of listeners) l()
    })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ConnectionContext.Provider value={conn}>{children}</ConnectionContext.Provider>
  )
  return { wrapper, set, refresh }
}

/** The blocking login states, each with the title and fix button a start control shows. */
export const BLOCKED_LOGINS = [
  ["logged-out", "Claude is logged out", "Log in to Claude"],
  ["keychain-locked", "The keychain on the gx Mac is locked", "Check again"],
] as const

/** `undefined` is a snapshot with no Claude login: it does not apply. */
export const OPEN_LOGINS = ["logged-in", "unclear", undefined] as const

export const claudeDefaults = async () => ({ default: "claude", projects: [] })
export const codexDefaults = async () => ({ default: "codex", projects: [] })
