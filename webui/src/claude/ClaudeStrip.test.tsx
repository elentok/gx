import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ClaudeCheckResult, ClaudeLoginState } from "../generated/claudelogin"
import { renderThemed } from "../ui/render"
import * as toaster from "../ui/toaster"
import { WriteError } from "../useWrite"
import type { SignInApi } from "./api"
import { ClaudeStrip } from "./ClaudeStrip"
import { SignInHost } from "./SignInHost"
import { closeClaudeSignIn } from "./signInOpen"

afterEach(() => {
  closeClaudeSignIn()
  cleanup()
  vi.restoreAllMocks()
})

const answer = () => Promise.resolve({ sign_in: { id: "a", state: "starting" as const } })

function setup(login?: ClaudeLoginState) {
  const stateFor = (next?: ClaudeLoginState) =>
    ({
      snapshot: next ? { claude_login: { state: next } } : {},
      connected: true,
    }) as unknown as ConnectionState
  let state = stateFor(login)
  const listeners = new Set<() => void>()
  const publish = (next: ClaudeLoginState) => {
    state = stateFor(next)
    for (const fn of listeners) fn()
  }
  const setLogin = (next: ClaudeLoginState) => act(async () => publish(next))
  const refresh = vi.fn()
  const conn = {
    getState: () => state,
    subscribe: (fn: () => void) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    onEvent: () => () => {},
    refresh,
  } as unknown as Connection
  const check = vi.fn<SignInApi["check"]>()
  const api: SignInApi = { start: answer, cancel: answer, read: answer, code: answer, check }
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <ClaudeStrip check={check} />
      <SignInHost api={api} />
    </ConnectionContext.Provider>,
  )
  return { check, refresh, publish, setLogin }
}

const checkButton = () => screen.getByRole<HTMLButtonElement>("button", { name: "Check again" })
const press = () => act(async () => void fireEvent.click(checkButton()))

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

describe("a locked keychain", () => {
  test("the red row says why and offers Check again, with no close button", () => {
    setup("keychain-locked")
    const row = screen.getByRole("status")
    expect(row.getAttribute("data-tone")).toBe("paused")
    expect(row.getAttribute("data-mock-part")).toBe("strip-keychain")
    expect(row.textContent).toContain("The keychain on the gx Mac is locked")
    expect(row.textContent).toContain(
      "gx starts no new Claude tickets. On the gx Mac, open Keychain Access and choose “Unlock Keychain “login”…”. The keychain may still use an old Mac password.",
    )
    expect(checkButton().getAttribute("data-tone")).toBe("paused")
    expect(checkButton().getAttribute("data-emphasis")).toBe("main")
    expect(checkButton().parentElement?.getAttribute("data-mock-part")).toBe("actions-keychain")
    expect(screen.queryByRole("button", { name: "Close" })).toBeNull()
    expect(screen.queryByRole("alert")).toBeNull()
  })

  for (const [result, message] of [
    ["still-locked", "Still locked."],
    ["unknown", "Could not check the login. gx tries again."],
  ] as const) {
    test(`a ${result} check keeps the row and shows its message`, async () => {
      const { check, refresh } = setup("keychain-locked")
      check.mockResolvedValue({ result, message })
      await press()
      expect(screen.getByRole("alert").textContent).toBe(message)
      expect(screen.getByRole("status").getAttribute("data-mock-part")).toBe("strip-keychain")
      expect(refresh).toHaveBeenCalledTimes(1)
    })
  }

  for (const [result, next, rows] of [
    ["logged-out", "logged-out", ["strip-logged-out"]],
    ["ok", "logged-in", []],
  ] as const) {
    test(`a ${result} check refreshes, and the new snapshot replaces the row`, async () => {
      const { check, refresh, publish } = setup("keychain-locked")
      check.mockResolvedValue({ result })
      refresh.mockImplementation(() => publish(next))
      await press()
      const shown = screen.queryAllByRole("status").map((r) => r.getAttribute("data-mock-part"))
      expect(shown).toEqual(rows)
    })
  }

  test("a failed request shows its error and enables the button again", async () => {
    vi.spyOn(toaster, "showToast").mockImplementation(() => {})
    const { check } = setup("keychain-locked")
    check.mockRejectedValue(new WriteError("Request failed (HTTP 500)."))
    await press()
    expect(screen.getByRole("alert").textContent).toBe("Request failed (HTTP 500).")
    expect(checkButton().disabled).toBe(false)
  })

  test("the button is disabled and shows the pending mark while the check runs", async () => {
    const { check } = setup("keychain-locked")
    let finish!: (res: ClaudeCheckResult) => void
    check.mockReturnValue(
      new Promise<ClaudeCheckResult>((resolve) => {
        finish = resolve
      }),
    )
    const mark = () => document.querySelector(".chakra-spinner")
    expect(mark()).toBeNull()
    await press()
    const busy = screen.getByRole<HTMLButtonElement>("button", { name: /Check again/ })
    expect(busy.disabled).toBe(true)
    expect(mark()).toBeTruthy()
    await act(async () => finish({ result: "still-locked", message: "Still locked." }))
    expect(checkButton().disabled).toBe(false)
    expect(mark()).toBeNull()
  })

  test("the message is dropped when the login state changes", async () => {
    const { check, setLogin } = setup("keychain-locked")
    check.mockResolvedValue({ result: "still-locked", message: "Still locked." })
    await press()
    expect(screen.getByRole("alert").textContent).toBe("Still locked.")
    await setLogin("logged-out")
    expect(screen.queryByText("Still locked.")).toBeNull()
    await setLogin("keychain-locked")
    expect(screen.queryByText("Still locked.")).toBeNull()
  })
})

test("the button opens the sign-in dialog", async () => {
  setup("logged-out")
  expect(screen.queryByRole("dialog")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Log in to Claude" }))
  expect(await screen.findByRole("dialog", { name: "Log in to Claude" })).toBeTruthy()
})
