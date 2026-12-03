import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import type { SignInApi } from "../claude/api"
import { SignInHost } from "../claude/SignInHost"
import { closeClaudeSignIn } from "../claude/signInOpen"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ClaudeLogin, ClaudeWarning } from "../generated/claudelogin"
import { renderThemed } from "../ui/render"
import { ClaudeGroup } from "./ClaudeSettings"

afterEach(() => {
  closeClaudeSignIn()
  cleanup()
  vi.restoreAllMocks()
})

const answer = () => Promise.resolve({ sign_in: { id: "a", state: "starting" as const } })

const account = { email: "person@example.com", plan: "max" }

const warning = (phase: ClaudeWarning["phase"]): ClaudeWarning => ({
  phase,
  days_left: phase === "before" ? 3 : 0,
  shown_date: "2026-12-26",
  shown_date_text: "Dec 26",
  shown_date_starts_at: "2026-12-26T00:00:00Z",
})

function setup(login?: Partial<ClaudeLogin>, { noSnapshot = false } = {}) {
  const state = {
    snapshot: noSnapshot
      ? undefined
      : { claude_login: login && { state: "logged-in", email: "", plan: "", ...login } },
    connected: true,
  } as unknown as ConnectionState
  const refresh = vi.fn()
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
    refresh,
  } as unknown as Connection
  const check = vi.fn<SignInApi["check"]>()
  const start = vi.fn(answer)
  const api: SignInApi = { start, cancel: answer, read: answer, code: answer, check }
  const view = renderThemed(
    <ConnectionContext.Provider value={conn}>
      <ClaudeGroup check={check} />
      <SignInHost api={api} />
    </ConnectionContext.Provider>,
  )
  const group = () => view.container.querySelector('[data-mock-part="claude-group"]')
  return { check, refresh, group }
}

const locked =
  "On the gx Mac, open Keychain Access and choose “Unlock Keychain “login”…”. The keychain may still use an old Mac password."
const who = "person@example.com · Max plan"

function expectRow(
  group: Element | null,
  chip: string,
  tone: string,
  detail: string,
  button: string,
  emphasis = "main",
) {
  expect(group?.textContent).toBe(`Claude login${chip}${detail}${button}`)
  expect(group?.querySelector("[data-tone]")?.textContent).toBe(chip)
  expect(group?.querySelector("[data-tone]")?.getAttribute("data-tone")).toBe(tone)
  expect(screen.getByRole("button", { name: button }).getAttribute("data-emphasis")).toBe(emphasis)
}

describe("one row per state", () => {
  const rows = [
    {
      name: "keychain locked",
      login: { state: "keychain-locked" },
      want: ["Keychain locked", "paused", locked, "Check again"],
    },
    {
      name: "a sign-in is open",
      login: { sign_in_open: true },
      want: ["Signing in", "running", "A sign-in is open.", "Continue sign-in"],
    },
    {
      name: "logged out",
      login: { state: "logged-out" },
      want: ["Logged out", "paused", "Claude tickets are paused.", "Log in to Claude"],
    },
    {
      name: "a warning before the date",
      login: { ...account, warning: warning("before") },
      want: ["May end Dec 26", "waiting", who, "Log in again"],
    },
    {
      name: "a warning on the date",
      login: { ...account, warning: warning("today") },
      want: ["May end Dec 26", "waiting", who, "Log in again"],
    },
    {
      name: "a warning after the date",
      login: { ...account, warning: warning("passed") },
      want: ["May have ended", "waiting", who, "Log in again"],
    },
    {
      name: "logged in",
      login: account,
      want: ["Logged in", "done", who, "Log in again", "secondary"],
    },
  ] as const
  for (const { name, login, want } of rows) {
    test(name, () => {
      const { group } = setup(login)
      const [chip, tone, detail, button, emphasis] = want
      expectRow(group(), chip, tone, detail, button, emphasis)
    })
  }
})

describe("the first match wins", () => {
  const cases = [
    [
      "locked beats an open sign-in",
      { state: "keychain-locked", sign_in_open: true },
      "Keychain locked",
    ],
    ["an open sign-in beats logged out", { state: "logged-out", sign_in_open: true }, "Signing in"],
    [
      "logged out beats a warning",
      { state: "logged-out", warning: warning("before") },
      "Logged out",
    ],
    [
      "unclear with a warning shows the warning",
      { state: "unclear", warning: warning("before") },
      "May end Dec 26",
    ],
    ["unclear shows as logged in", { state: "unclear" }, "Logged in"],
  ] as const
  for (const [name, login, chip] of cases) {
    test(name, () => {
      const { group } = setup(login)
      expect(group()?.querySelector("[data-tone]")?.textContent).toBe(chip)
    })
  }
})

describe("the detail shows the part of the account that exists", () => {
  for (const [login, detail] of [
    [{ email: "person@example.com" }, "person@example.com"],
    [{ plan: "max" }, "Max plan"],
    [{}, ""],
  ] as const) {
    test(detail || "neither", () => {
      const { group } = setup(login)
      expect(group()?.textContent).toBe(`Claude loginLogged in${detail}Log in again`)
    })
  }
})

for (const [button, login] of [
  ["Continue sign-in", { sign_in_open: true }],
  ["Log in to Claude", { state: "logged-out" }],
  ["Log in again", { warning: warning("before") }],
  ["Log in again", {}],
] as const) {
  test(`${button} opens the sign-in dialog (${Object.keys(login)[0] ?? "logged in"})`, async () => {
    setup(login)
    expect(screen.queryByRole("dialog")).toBeNull()
    await act(async () => void fireEvent.click(screen.getByRole("button", { name: button })))
    expect(screen.getByRole("dialog")).toBeTruthy()
  })
}

for (const [result, message] of [
  ["still-locked", "Still locked."],
  ["unknown", "Could not check the login. gx tries again."],
] as const) {
  test(`Check again shows the ${result} message under the detail and refreshes`, async () => {
    const { check, refresh, group } = setup({ state: "keychain-locked" })
    check.mockResolvedValue({ result, message })
    expect(screen.queryByRole("alert")).toBeNull()
    await act(async () => void fireEvent.click(screen.getByRole("button", { name: "Check again" })))
    expect(screen.getByRole("alert").textContent).toBe(message)
    expect(group()?.textContent).toContain(`${locked}${message}`)
    expect(refresh).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole("dialog")).toBeNull()
  })
}

test("Check again is disabled while it runs", async () => {
  const { check } = setup({ state: "keychain-locked" })
  check.mockReturnValue(new Promise(() => {}))
  const button = screen.getByRole<HTMLButtonElement>("button", { name: /Check again/ })
  await act(async () => void fireEvent.click(button))
  expect(button.disabled).toBe(true)
})

describe("nothing is drawn", () => {
  test("without claude_login", () => {
    const { group } = setup()
    expect(group()).toBeNull()
    expect(screen.queryByText("Claude")).toBeNull()
  })

  test("before the first snapshot", () => {
    const { group } = setup(undefined, { noSnapshot: true })
    expect(group()).toBeNull()
    expect(screen.queryByText("Claude")).toBeNull()
  })
})
