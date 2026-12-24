import { act, cleanup, fireEvent, renderHook, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { useDefaultHarness } from "../agents/useDefaultHarness"
import type { DefaultHarnesses } from "../agents/newSession"
import type { ClaudeLoginState } from "../generated/claudelogin"
import { renderThemed } from "../ui/render"
import { ClaudeGateNote } from "../page/claude/ClaudeGateNote"
import { loginConnection as connection } from "./claudeTestKit"
import { closeClaudeSignIn, useClaudeSignInOpen } from "./signInOpen"
import { useClaudeGate, useProjectClaudeGate } from "./useClaudeGate"

afterEach(() => {
  cleanup()
  closeClaudeSignIn()
})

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
  await waitFor(() => expect(conn.refresh).toHaveBeenCalled())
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

test("the default harness is read only once a login blocks Claude", async () => {
  const conn = connection("logged-in")
  const read = vi.fn(async () => defaults)
  const hook = renderHook(() => useProjectClaudeGate("gx", read), { wrapper: conn.wrapper })
  expect(read).not.toHaveBeenCalled()
  conn.set("logged-out")
  await act(async () => {})
  expect(read).toHaveBeenCalledTimes(1)
  expect(hook.result.current?.fix).toBe("login")
})

test("an unfinished or failed default read means Claude", async () => {
  expect(await harnessOf("gx", () => new Promise(() => {}))).toBe("claude")
  expect(await harnessOf("blog", () => Promise.reject(new Error("no")))).toBe("claude")
})
