import { useSnapshotField } from "../connection"
import { ClaudeLoginStateKeychainLocked, ClaudeLoginStateLoggedOut } from "../generated/claudelogin"

export type ClaudeFix = "login" | "check"

export interface ClaudeGate {
  title: string
  fix: ClaudeFix
}

const LOGGED_OUT: ClaudeGate = { title: "Claude is logged out", fix: "login" }
const LOCKED: ClaudeGate = { title: "The keychain on the gx Mac is locked", fix: "check" }

/** Why a start with this harness cannot run now, if it cannot. Only Claude is ever blocked. */
export function useClaudeGate(harness: string): ClaudeGate | undefined {
  const state = useSnapshotField((s) => s.claude_login?.state)
  if (harness !== "claude") return undefined
  if (state === ClaudeLoginStateLoggedOut) return LOGGED_OUT
  if (state === ClaudeLoginStateKeychainLocked) return LOCKED
  return undefined
}
