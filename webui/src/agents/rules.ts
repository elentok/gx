import {
  LoginHoldError,
  LoginHoldKeychainLocked,
  LoginHoldLoggedOut,
  type LoginHold,
} from "../generated/claudelogin"
import {
  SessionBlocked,
  SessionExitCrashed,
  SessionExited,
  SessionIdle,
  SessionRateLimited,
  SessionWorking,
  VerdictClaudeKeychainLocked,
  VerdictClaudeLoggedOut,
  VerdictClaudeLoginError,
  type SessionInfo,
} from "../generated/server"
import { isTriage } from "../design/view"
import type { Tone } from "../ui/tone"

/** Queue, Design and Triage agents carry only a status mark: no Actionable, no count. */
export const hasAttentionMarks = (s: SessionInfo) => !s.queue && !s.design && !isTriage(s)

/** Chats and Design sessions show Unread; Queue and Triage agents do not. */
export const hasUnreadMark = (s: SessionInfo) => !s.queue && !isTriage(s)

export const isUnread = (s: SessionInfo) => hasUnreadMark(s) && s.unread.unread

/**
 * A Blocked session always waits on the person, with or without a recorded reason.
 * Must match SessionInfo.IsActionable in server/wire (the app icon badge and the
 * TUI). Both run the cases in server/wire/testdata/badge_cases.json.
 */
export const isActionable = (s: SessionInfo) =>
  hasAttentionMarks(s) && (!!s.actionable.reason || s.status.state === SessionBlocked)

const loginHolds: Record<LoginHold, { label: string; line: string }> = {
  [LoginHoldLoggedOut]: { label: "Logged out", line: VerdictClaudeLoggedOut },
  [LoginHoldKeychainLocked]: { label: "Keychain locked", line: VerdictClaudeKeychainLocked },
  [LoginHoldError]: { label: "Claude login error", line: VerdictClaudeLoginError },
}

/** Why a held Queue agent takes no message; undefined when it is not held. */
export const loginHoldLine = (s: SessionInfo) => s.login_hold && loginHolds[s.login_hold].line

export const stateLabel = (s: SessionInfo) =>
  s.login_hold
    ? loginHolds[s.login_hold].label
    : s.status.state.charAt(0).toUpperCase() + s.status.state.slice(1).replace("-", " ")

/** A login hold wins over the reported state: a held agent does no work. */
export const isWorking = (s: SessionInfo) => !s.login_hold && s.status.state === SessionWorking

// Ports of statusIcon in ui/agents/sidebar.go; Working is the animated glyph there.
export function statusMark(s: SessionInfo): { glyph: string; tone: Tone; faded?: boolean } {
  switch (s.login_hold ? SessionRateLimited : s.status.state) {
    case SessionWorking:
      return { glyph: "●", tone: "running" }
    case SessionIdle:
      return { glyph: "○", tone: "done" }
    case SessionBlocked:
      return { glyph: "?", tone: "waiting" }
    case SessionRateLimited:
      return { glyph: "⏸", tone: "paused" }
    case SessionExited:
      return s.exit === SessionExitCrashed
        ? { glyph: "✕", tone: "deadlocked" }
        : { glyph: "○", tone: "muted", faded: true }
    default:
      return { glyph: "◌", tone: "paused" }
  }
}

export const actionableCount = (sessions: SessionInfo[]) => sessions.filter(isActionable).length
