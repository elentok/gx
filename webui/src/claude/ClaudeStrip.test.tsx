import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type {
  ClaudeCheckResult,
  ClaudeLogin,
  ClaudeLoginState,
  ClaudeWarningPhase,
} from "../generated/claudelogin"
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
  vi.useRealTimers()
})

const answer = () => Promise.resolve({ sign_in: { id: "a", state: "starting" as const } })

type Expiry = Pick<ClaudeLogin, "expires_at" | "warning">

function setup(login?: ClaudeLoginState, expiry?: Expiry) {
  const stateFor = (next?: ClaudeLoginState, ends?: Expiry) =>
    ({
      snapshot: next ? { claude_login: { state: next, ...ends } } : {},
      connected: true,
    }) as unknown as ConnectionState
  let state = stateFor(login, expiry)
  const listeners = new Set<() => void>()
  const publish = (next: ClaudeLoginState, ends?: Expiry) => {
    state = stateFor(next, ends)
    for (const fn of listeners) fn()
  }
  const setLogin = (next: ClaudeLoginState, ends?: Expiry) => act(async () => publish(next, ends))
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

describe("a login that ends soon", () => {
  const END = "2026-12-29T09:00:00Z"
  const HOUR = 60 * 60 * 1000

  const expiry = (phase: ClaudeWarningPhase = "before", days = 7, end = END): Expiry => ({
    expires_at: end,
    warning: {
      phase,
      days_left: days,
      shown_date: "2026-12-26",
      shown_date_text: "Dec 26",
      shown_date_starts_at: "2026-12-26T00:00:00Z",
    },
  })

  const close = () => screen.queryByRole("button", { name: "Close" })
  const row = () => screen.queryByRole("status")
  const pass = (ms: number) => act(async () => void vi.advanceTimersByTime(ms))
  const hideNow = () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date("2026-12-19T12:00:00Z"))
    const page = setup("logged-in", expiry())
    fireEvent.click(close()!)
    return page
  }

  for (const [phase, days, title, detail, closes] of [
    [
      "before",
      7,
      "Claude login may end in 7 days",
      "Log in again before Dec 26 so agents keep running.",
      true,
    ],
    [
      "before",
      1,
      "Claude login may end in 1 day",
      "Log in again before Dec 26 so agents keep running.",
      true,
    ],
    ["today", 0, "Claude login may end today", "Log in again now so agents keep running.", false],
    ["passed", 0, "Claude login may have ended", "Log in again so agents keep running.", false],
  ] as const) {
    test(`${phase}, ${days} days: the amber row says "${title}"`, () => {
      setup("logged-in", expiry(phase, days))
      expect(row()?.getAttribute("data-tone")).toBe("waiting")
      expect(row()?.getAttribute("data-mock-part")).toBe("strip-expires")
      expect(screen.getByText(title)).toBeTruthy()
      expect(screen.getByText(detail)).toBeTruthy()
      const button = screen.getByRole("button", { name: "Log in again" })
      expect(button.getAttribute("data-tone")).toBe("waiting")
      expect(button.parentElement?.getAttribute("data-mock-part")).toBe("actions-expires")
      expect(close()?.getAttribute("data-mock-part")).toBe(closes ? "close-expires" : undefined)
    })
  }

  test("an unclear state warns too", () => {
    setup("unclear", expiry())
    expect(row()?.getAttribute("data-mock-part")).toBe("strip-expires")
  })

  test("Log in again opens the sign-in dialog", async () => {
    setup("logged-in", expiry())
    fireEvent.click(screen.getByRole("button", { name: "Log in again" }))
    expect(await screen.findByRole("dialog", { name: "Log in to Claude" })).toBeTruthy()
  })

  test("Close hides the row for one day, then it returns on the open page", async () => {
    hideNow()
    expect(row()).toBeNull()
    await pass(24 * HOUR - 1)
    expect(row()).toBeNull()
    await pass(1)
    expect(row()?.getAttribute("data-mock-part")).toBe("strip-expires")
  })

  test("a remount stays hidden until the stored day ends", async () => {
    hideNow()
    cleanup()
    await pass(23 * HOUR)
    setup("logged-in", expiry())
    expect(row()).toBeNull()
    await pass(HOUR)
    expect(row()).toBeTruthy()
  })

  for (const phase of ["today", "passed"] as const) {
    test(`a stored hide is ignored in the ${phase} phase`, () => {
      hideNow()
      cleanup()
      setup("logged-in", expiry(phase, 0))
      expect(row()?.getAttribute("data-mock-part")).toBe("strip-expires")
    })
  }

  test("a new end date cancels the hide", async () => {
    const { setLogin } = hideNow()
    await setLogin("logged-in", expiry("before", 7, "2027-01-29T09:00:00Z"))
    expect(row()?.getAttribute("data-mock-part")).toBe("strip-expires")
  })

  for (const blocking of ["logged-out", "keychain-locked"] as const) {
    test(`${blocking} shows its own row instead of the warning`, () => {
      setup(blocking, expiry())
      const parts = screen.getAllByRole("status").map((r) => r.getAttribute("data-mock-part"))
      expect(parts).toEqual([blocking === "logged-out" ? "strip-logged-out" : "strip-keychain"])
    })
  }

  test("the row still hides when the browser refuses storage", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("denied")
    })
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("denied")
    })
    setup("logged-in", expiry())
    fireEvent.click(close()!)
    expect(row()).toBeNull()
  })
})

test("the button opens the sign-in dialog", async () => {
  setup("logged-out")
  expect(screen.queryByRole("dialog")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Log in to Claude" }))
  expect(await screen.findByRole("dialog", { name: "Log in to Claude" })).toBeTruthy()
})
