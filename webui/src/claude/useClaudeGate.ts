import type { FetchDefaultHarnesses } from "../agents/newSession"
import { useDefaultHarness } from "../agents/useDefaultHarness"
import { useSnapshotField } from "../connection"
import { ClaudeLoginStateKeychainLocked, ClaudeLoginStateLoggedOut } from "../generated/claudelogin"
import { LOCKED_TITLE } from "./copy"

export type ClaudeFix = "login" | "check"

export interface ClaudeGate {
  title: string
  fix: ClaudeFix
}

const LOGGED_OUT: ClaudeGate = { title: "Claude is logged out", fix: "login" }
const LOCKED: ClaudeGate = { title: LOCKED_TITLE, fix: "check" }

/** Why a start with this harness cannot run now, if it cannot. Only Claude is ever blocked. */
export function useClaudeGate(harness: string): ClaudeGate | undefined {
  const state = useSnapshotField((s) => s.claude_login?.state)
  if (harness !== "claude") return undefined
  if (state === ClaudeLoginStateLoggedOut) return LOGGED_OUT
  if (state === ClaudeLoginStateKeychainLocked) return LOCKED
  return undefined
}

/**
 * The gate for a start with the project's default harness. The default is read only while Claude
 * is blocked, so a page full of start buttons costs no request in the normal state.
 */
export function useProjectClaudeGate(
  project: string,
  fetchDefaults?: FetchDefaultHarnesses,
  override?: string,
): ClaudeGate | undefined {
  const claude = useClaudeGate("claude")
  const harness = useDefaultHarness(project, fetchDefaults, !override && claude !== undefined)
  return (override || harness) === "claude" ? claude : undefined
}
