import { expect, test } from "vitest"
import {
  LoginHoldError,
  LoginHoldKeychainLocked,
  LoginHoldLoggedOut,
  type LoginHold,
} from "../generated/claudelogin"
import { sessionStatus } from "../workspaces/sidebarModel"
import { session } from "./agentsTestKit"
import { actionableCount, stateLabel, statusMark } from "./rules"

test("actionableCount ignores Design and Queue sessions and counts a Fix agent", () => {
  const asks = { actionable: { reason: "Pick one" } }
  const sessions = [
    session("own", "p", asks),
    session("fix", "p", { ...asks, ticket: "gx:m/07" }),
    session("design", "p", { ...asks, design: true }),
    session("queue", "p", { ...asks, queue: true, status: { state: "blocked" } }),
    session("triage", "p", {
      ...asks,
      flow: "triage",
      flow_key: "p",
      status: { state: "blocked" },
    }),
  ]
  expect(actionableCount(sessions)).toBe(2)
})

test("statusMark gives Rate-limited its own glyph and tone", () => {
  const limited = statusMark(session("1", "p", { status: { state: "rate-limited" } }))
  const starting = statusMark(session("2", "p", { status: { state: "starting" } }))
  expect(limited.glyph).not.toBe(starting.glyph)
  expect(limited.tone).toBe("paused")
})

test.each<[LoginHold, string]>([
  [LoginHoldLoggedOut, "Logged out"],
  [LoginHoldKeychainLocked, "Keychain locked"],
  [LoginHoldError, "Claude login error"],
])("a %s hold wins over the state with the rate-limit mark", (login_hold, label) => {
  const limited = statusMark(session("1", "p", { status: { state: "rate-limited" } }))
  for (const state of ["idle", "working", "exited"] as const) {
    const held = session("2", "p", { queue: true, login_hold, status: { state } })
    expect(stateLabel(held)).toBe(label)
    expect(statusMark(held)).toEqual(limited)
    expect(sessionStatus(held)).toEqual({ words: label, tone: "muted" })
  }
})
