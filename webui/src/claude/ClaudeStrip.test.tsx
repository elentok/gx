import { cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, test } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ClaudeLoginState } from "../generated/claudelogin"
import { renderThemed } from "../ui/render"
import type { SignInApi } from "./api"
import { ClaudeStrip } from "./ClaudeStrip"
import { SignInHost } from "./SignInHost"
import { closeClaudeSignIn } from "./signInOpen"

afterEach(() => {
  closeClaudeSignIn()
  cleanup()
})

const answer = () => Promise.resolve({ sign_in: { id: "a", state: "starting" as const } })
const check = () => Promise.resolve({ result: "ok" as const })
const api: SignInApi = { start: answer, cancel: answer, read: answer, code: answer, check }

function setup(login?: ClaudeLoginState) {
  const state = {
    snapshot: login ? { claude_login: { state: login } } : {},
    connected: true,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <ClaudeStrip />
      <SignInHost api={api} />
    </ConnectionContext.Provider>,
  )
}

test("logged out: the paused row says why and offers the log-in button", () => {
  setup("logged-out")
  const row = screen.getByRole("status")
  expect(row.getAttribute("data-tone")).toBe("paused")
  expect(row.getAttribute("data-mock-part")).toBe("strip-logged-out")
  expect(row.textContent).toContain("Claude is logged out")
  expect(row.textContent).toContain("Claude tickets are paused until you log in.")
  const button = screen.getByRole("button", { name: "Log in to Claude" })
  expect(button.getAttribute("data-tone")).toBe("paused")
  expect(button.getAttribute("data-emphasis")).toBe("main")
  expect(screen.queryByRole("button", { name: "Close" })).toBeNull()
})

describe("other states draw nothing", () => {
  for (const login of ["logged-in", "unclear", undefined] as const) {
    test(String(login), () => {
      setup(login)
      expect(screen.queryByRole("status")).toBeNull()
      expect(screen.queryByRole("button")).toBeNull()
    })
  }
})

test("the button opens the sign-in dialog", async () => {
  setup("logged-out")
  expect(screen.queryByRole("dialog")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Log in to Claude" }))
  expect(await screen.findByRole("dialog", { name: "Log in to Claude" })).toBeTruthy()
})
