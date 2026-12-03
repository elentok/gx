import { act, cleanup, fireEvent, renderHook, screen } from "@testing-library/react"
import type { ReactNode } from "react"
import { afterEach, expect, test, vi } from "vitest"
import { useDefaultHarness } from "../agents/useDefaultHarness"
import type { DefaultHarnesses } from "../agents/newSession"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ClaudeLoginState } from "../generated/claudelogin"
import { renderThemed } from "../ui/render"
import { ClaudeGateNote } from "./ClaudeGateNote"
import { closeClaudeSignIn, useClaudeSignInOpen } from "./signInOpen"
import { useClaudeGate } from "./useClaudeGate"

afterEach(() => {
  cleanup()
  closeClaudeSignIn()
})

function connection(login?: ClaudeLoginState) {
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

const gateFor = (harness: string, login?: ClaudeLoginState) =>
  renderHook(() => useClaudeGate(harness), { wrapper: connection(login).wrapper }).result.current

test("only a logged-out or locked login blocks, each with its title and fix", () => {
  expect(gateFor("claude", "logged-out")).toEqual({ title: "Claude is logged out", fix: "login" })
  expect(gateFor("claude", "keychain-locked")).toEqual({
    title: "The keychain on the gx Mac is locked",
    fix: "check",
  })
  for (const login of ["logged-in", "unclear", undefined] as const)
    expect(gateFor("claude", login)).toBeUndefined()
})

test("a Codex start is never blocked", () => {
  expect(gateFor("codex", "logged-out")).toBeUndefined()
  expect(gateFor("codex", "keychain-locked")).toBeUndefined()
})

test("the gate lifts by itself when the snapshot stops blocking", () => {
  const conn = connection("logged-out")
  const { result } = renderHook(() => useClaudeGate("claude"), { wrapper: conn.wrapper })
  expect(result.current?.fix).toBe("login")
  conn.set("logged-in")
  expect(result.current).toBeUndefined()
})

test("the logged-out note shows the title, and its button opens the sign-in dialog", () => {
  const open = renderHook(() => useClaudeSignInOpen())
  const Wrapper = connection("logged-out").wrapper
  renderThemed(
    <Wrapper>
      <ClaudeGateNote gate={{ title: "Claude is logged out", fix: "login" }} />
    </Wrapper>,
  )
  expect(screen.getByText("Claude is logged out")).toBeTruthy()
  act(() => void fireEvent.click(screen.getByRole("button", { name: "Log in to Claude" })))
  expect(open.result.current).toBe(true)
})

test("Check again runs the check, shows its message and refreshes the snapshot", async () => {
  const conn = connection("keychain-locked")
  const check = vi.fn(async () => ({ message: "Still locked." }) as never)
  renderThemed(
    <conn.wrapper>
      <ClaudeGateNote
        gate={{ title: "The keychain on the gx Mac is locked", fix: "check" }}
        check={check}
      />
    </conn.wrapper>,
  )
  fireEvent.click(screen.getByRole("button", { name: "Check again" }))
  expect(await screen.findByText("Still locked.")).toBeTruthy()
  expect(check).toHaveBeenCalledTimes(1)
  expect(conn.refresh).toHaveBeenCalled()
})

const defaults: DefaultHarnesses = {
  default: "codex",
  projects: [
    { project: "gx", harness: "claude" },
    { project: "blog", harness: "" },
  ],
}

async function harnessOf(project: string, read: () => Promise<DefaultHarnesses>) {
  const hook = renderHook(() => useDefaultHarness(project, read))
  await act(async () => {})
  return hook.result.current
}

test("the default harness is the project override, else the global one", async () => {
  const read = async () => defaults
  expect(await harnessOf("gx", read)).toBe("claude")
  expect(await harnessOf("blog", read)).toBe("codex")
  expect(await harnessOf("elsewhere", read)).toBe("codex")
})

test("an unfinished or failed default read means Claude", async () => {
  expect(await harnessOf("gx", () => new Promise(() => {}))).toBe("claude")
  expect(await harnessOf("blog", () => Promise.reject(new Error("no")))).toBe("claude")
})
