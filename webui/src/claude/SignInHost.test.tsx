import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ClaudeSignInResult, ClaudeSignInState } from "../generated/claudelogin"
import { REFETCH_DEBOUNCE_MS } from "../refetch"
import { renderThemed } from "../ui/render"
import { DeviceContext, type Device } from "../useWide"
import { SignInHost } from "./SignInHost"
import { closeClaudeSignIn, openClaudeSignIn } from "./signInOpen"

afterEach(() => {
  closeClaudeSignIn()
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const result = (id: string, state: ClaudeSignInState): ClaudeSignInResult => ({
  sign_in: { id, state, link: "https://claude.example/sign-in" },
})

function setup(device: Device = "desktop") {
  const api = {
    start: vi.fn(() => Promise.resolve(result("a", "starting"))),
    cancel: vi.fn(() => Promise.resolve(result("a", "cancelled"))),
    read: vi.fn(() => Promise.resolve(result("a", "starting"))),
    code: vi.fn<(code: string) => Promise<ClaudeSignInResult>>(() =>
      Promise.resolve(result("a", "checking")),
    ),
  }
  const events = new Set<() => void>()
  const state = { connected: true } as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: (fn: () => void) => {
      events.add(fn)
      return () => events.delete(fn)
    },
  } as unknown as Connection
  renderThemed(
    <DeviceContext.Provider value={device}>
      <ConnectionContext.Provider value={conn}>
        <SignInHost api={api} />
      </ConnectionContext.Provider>
    </DeviceContext.Provider>,
  )
  const emit = () =>
    act(async () => {
      events.forEach((fn) => {
        fn()
      })
      await vi.advanceTimersByTimeAsync(REFETCH_DEBOUNCE_MS)
    })
  return { api, emit }
}

const open = () => act(async () => openClaudeSignIn())
const dialog = () => screen.queryByRole("dialog", { name: "Log in to Claude" })
const spinner = () => screen.queryByRole("status", { name: "Starting sign-in" })
const button = (name: string) => screen.getByRole("button", { name })

test("opening starts once and shows the starting spinner and Cancel sign-in", async () => {
  const { api } = setup()
  expect(dialog()).toBeNull()
  await open()
  expect(dialog()).toBeTruthy()
  expect(spinner()).toBeTruthy()
  expect(button("Cancel sign-in")).toBeTruthy()
  expect(api.start).toHaveBeenCalledTimes(1)
  expect(api.cancel).not.toHaveBeenCalled()
})

test("Cancel sign-in cancels and closes", async () => {
  const { api } = setup()
  await open()
  fireEvent.click(button("Cancel sign-in"))
  await waitFor(() => expect(dialog()).toBeNull())
  expect(api.cancel).toHaveBeenCalledTimes(1)
})

describe("hiding keeps the sign-in", () => {
  const ways = {
    "by the close button": () => fireEvent.click(button("Close")),
    "by Escape": () => fireEvent.keyDown(window, { key: "Escape" }),
  }
  for (const [name, hide] of Object.entries(ways)) {
    test(name, async () => {
      const { api } = setup()
      await open()
      act(() => {
        hide()
      })
      expect(dialog()).toBeNull()
      expect(api.cancel).not.toHaveBeenCalled()
      await open()
      expect(api.start).toHaveBeenCalledTimes(2)
      expect(spinner()).toBeTruthy()
    })
  }
})

test("a server event re-reads, and only the watched sign-in's state counts", async () => {
  vi.useFakeTimers()
  const { api, emit } = setup()
  await open()
  api.read.mockResolvedValue(result("other", "link"))
  await emit()
  expect(api.read).toHaveBeenCalledTimes(1)
  expect(spinner()).toBeTruthy()
  api.read.mockResolvedValue(result("a", "link"))
  await emit()
  expect(spinner()).toBeNull()
  expect(button("Cancel sign-in")).toBeTruthy()
})

const LINK = "https://claude.example/sign-in"
const pageLink = () => screen.getByRole("link", { name: "Open sign-in page" })
const codeBox = () => screen.getByRole<HTMLInputElement>("textbox", { name: "Code" })

async function openAtLink(device?: Device) {
  const made = setup(device)
  made.api.start.mockResolvedValue(result("a", "link"))
  await open()
  return made
}

function stubClipboard(writeText: (text: string) => Promise<void>) {
  vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } })
}

test.each<Device>(["desktop", "phone"])(
  "on a %s the link state shows both steps",
  async (device) => {
    await openAtLink(device)
    const text = dialog()?.textContent
    expect(text).toContain("Sign in on Claude's page")
    expect(text).toContain("You can do this on any device.")
    expect(text).toContain("Paste the code that page shows")
    expect(pageLink().getAttribute("href")).toBe(LINK)
    expect(pageLink().getAttribute("target")).toBe("_blank")
    expect(pageLink().getAttribute("rel")).toBe("noopener noreferrer")
    expect(button("Copy link")).toBeTruthy()
    expect(codeBox().placeholder).toBe("Paste the code here")
    expect(button("Cancel sign-in")).toBeTruthy()
    expect(spinner()).toBeNull()
  },
)

test("Copy link copies the sign-in link", async () => {
  const writeText = vi.fn(() => Promise.resolve())
  stubClipboard(writeText)
  await openAtLink()
  await act(async () => {
    fireEvent.click(button("Copy link"))
  })
  expect(writeText).toHaveBeenCalledWith(LINK)
  expect(screen.queryByText(LINK)).toBeNull()
})

test("a failed copy shows the link and selects it", async () => {
  stubClipboard(() => Promise.reject(new Error("denied")))
  await openAtLink()
  await act(async () => {
    fireEvent.click(button("Copy link"))
  })
  expect(screen.getByText(LINK)).toBeTruthy()
  expect(window.getSelection()?.toString()).toBe(LINK)
})

test("Log in is disabled while the code field is empty", async () => {
  await openAtLink()
  const logIn = () => screen.getByRole<HTMLButtonElement>("button", { name: "Log in" })
  expect(logIn().disabled).toBe(true)
  fireEvent.change(codeBox(), { target: { value: "abc" } })
  expect(logIn().disabled).toBe(false)
  fireEvent.change(codeBox(), { target: { value: "" } })
  expect(logIn().disabled).toBe(true)
})

test("reopening a hidden dialog shows the same link", async () => {
  await openAtLink()
  act(() => {
    fireEvent.click(button("Close"))
  })
  await open()
  expect(pageLink().getAttribute("href")).toBe(LINK)
})

test("nothing of the sign-in is stored in the browser", async () => {
  vi.useFakeTimers()
  const write = vi.spyOn(Storage.prototype, "setItem")
  stubClipboard(() => Promise.resolve())
  const { api, emit } = setup()
  await open()
  expect(spinner()).toBeTruthy()
  api.read.mockResolvedValue(result("a", "link"))
  await emit()
  expect(pageLink().getAttribute("href")).toBe(LINK)
  fireEvent.change(codeBox(), { target: { value: "abc" } })
  await act(async () => {
    fireEvent.click(button("Copy link"))
  })
  await act(async () => {
    fireEvent.click(button("Log in"))
  })
  expect(api.code).toHaveBeenCalledWith("abc")
  expect(write).not.toHaveBeenCalled()
  expect(sessionStorage.length + localStorage.length).toBe(0)
  expect(window.location.href).not.toContain("claude.example")
})

test("a failed start shows the error, and Start again retries", async () => {
  const { api } = setup()
  api.start.mockRejectedValueOnce(new Error("Request failed (HTTP 500)."))
  await open()
  expect(screen.getByRole("alert").textContent).toBe("Request failed (HTTP 500).")
  expect(spinner()).toBeNull()
  await act(async () => {
    fireEvent.click(button("Start again"))
  })
  expect(api.start).toHaveBeenCalledTimes(2)
  expect(screen.queryByRole("alert")).toBeNull()
  expect(spinner()).toBeTruthy()
})

test("a failed cancel keeps the dialog and shows the error", async () => {
  const { api } = setup()
  api.cancel.mockRejectedValueOnce(new Error("Request failed (HTTP 500)."))
  await open()
  await act(async () => {
    fireEvent.click(button("Cancel sign-in"))
  })
  expect(dialog()).toBeTruthy()
  expect(screen.getByRole("alert").textContent).toBe("Request failed (HTTP 500).")
})

type SignIn = NonNullable<ClaudeSignInResult["sign_in"]>

const answer = (state: ClaudeSignInState, rest: Partial<SignIn> = {}): ClaudeSignInResult => ({
  sign_in: { ...result("a", state).sign_in!, ...rest },
})
const type = (value: string) => fireEvent.change(codeBox(), { target: { value } })
const press = (name: string) =>
  act(async () => {
    fireEvent.click(button(name))
  })
const pressEnter = () =>
  act(async () => {
    fireEvent.keyDown(codeBox(), { key: "Enter" })
  })
const disabled = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name }).disabled

/** Opens at the link, types a code and sends it; `res` is the code route's answer. */
async function sendCode(res: ClaudeSignInResult, code = "abc#def") {
  const made = await openAtLink()
  made.api.code.mockResolvedValue(res)
  type(code)
  await press("Log in")
  return made
}

describe("the code is sent trimmed, once", () => {
  const ways = { "by Log in": () => press("Log in"), "by Enter": pressEnter }
  for (const [name, send] of Object.entries(ways)) {
    test(name, async () => {
      const { api } = await openAtLink()
      api.code.mockReturnValue(new Promise(() => {}))
      type("  abc#def \n")
      await send()
      expect(disabled("Log in")).toBe(true)
      await pressEnter()
      expect(api.code.mock.calls).toEqual([["abc#def"]])
    })
  }
})

test("a code of only spaces is not sent", async () => {
  const { api } = await openAtLink()
  type("   ")
  expect(disabled("Log in")).toBe(true)
  await pressEnter()
  expect(api.code).not.toHaveBeenCalled()
})

test("checking keeps both steps, with the field and the button off", async () => {
  const { api } = await sendCode(answer("checking"))
  expect(pageLink().getAttribute("href")).toBe(LINK)
  expect(codeBox().disabled).toBe(true)
  expect(codeBox().value).toBe("abc#def")
  expect(disabled("Logging in…")).toBe(true)
  await press("Cancel sign-in")
  expect(api.cancel).toHaveBeenCalledTimes(1)
  expect(dialog()).toBeNull()
})

test("a bad code shows Claude's text unchanged and can be sent again", async () => {
  const problem = `That doesn't look like "the full code".  Include the # in the middle.`
  const { api } = await sendCode(answer("bad-code", { problem }))
  expect(screen.getByRole("alert").textContent).toBe(problem)
  expect(codeBox().getAttribute("aria-invalid")).toBe("true")
  expect(codeBox().value).toBe("abc#def")
  expect(pageLink().getAttribute("href")).toBe(LINK)
  await press("Log in")
  expect(api.code).toHaveBeenCalledTimes(2)
})

describe("success", () => {
  const account = { email: "person@example.com", plan: "max" }
  const paused = "Paused tickets start again by themselves."

  for (const waiting of [true, false]) {
    test(`with tickets_waiting ${waiting}`, async () => {
      await sendCode(answer("success", { ...account, tickets_waiting: waiting }))
      const shown = screen.getByRole("dialog", { name: "Logged in to Claude" })
      expect(shown.textContent).toContain("Accountperson@example.com")
      expect(shown.textContent).toContain("PlanMax")
      expect(screen.queryByText(paused) !== null).toBe(waiting)
      expect(screen.queryByRole("textbox")).toBeNull()
      expect(screen.queryByRole("button", { name: "Cancel sign-in" })).toBeNull()
      await press("Done")
      expect(screen.queryByRole("dialog")).toBeNull()
    })
  }
})

describe("failed", () => {
  const reason = `Couldn't log in: "That code" wasn't accepted.  Get # a new one.`
  const failed = () => sendCode(answer("failed", { reason }))
  // The head's X carries the same name.
  const closeAction = () => screen.getAllByRole("button", { name: "Close" }).at(-1)!

  test("shows Claude's reason unchanged, and Close closes", async () => {
    await failed()
    expect(screen.getByRole("dialog", { name: "Login failed" })).toBeTruthy()
    expect(screen.getByRole("alert").textContent).toBe(reason)
    expect(screen.queryByRole("textbox")).toBeNull()
    expect(closeAction().textContent).toBe("Close")
    act(() => {
      fireEvent.click(closeAction())
    })
    expect(screen.queryByRole("dialog")).toBeNull()
  })

  test("Start again starts and shows the new sign-in", async () => {
    const { api } = await failed()
    api.start.mockResolvedValue(result("b", "starting"))
    await press("Start again")
    expect(api.start).toHaveBeenCalledTimes(2)
    expect(dialog()).toBeTruthy()
    expect(spinner()).toBeTruthy()
    expect(screen.queryByRole("alert")).toBeNull()
  })

  test("the new sign-in is the watched one, with an empty code", async () => {
    vi.useFakeTimers()
    const { api, emit } = await failed()
    api.start.mockResolvedValue(result("b", "link"))
    await press("Start again")
    expect(codeBox().value).toBe("")
    api.read.mockResolvedValue(result("b", "checking"))
    await emit()
    expect(codeBox().disabled).toBe(true)
  })
})

describe("a refused code re-reads the sign-in", () => {
  for (const reason of ["claude-keychain-locked", "sign-in-checking", "no-sign-in"]) {
    test(reason, async () => {
      const { api } = await openAtLink()
      api.code.mockResolvedValue({ refused: true, reason })
      api.read.mockResolvedValue(answer("checking"))
      type("abc")
      await press("Log in")
      expect(api.read).toHaveBeenCalledTimes(1)
      expect(disabled("Logging in…")).toBe(true)
      expect(dialog()?.textContent).not.toContain(reason)
    })
  }

  test("with no sign-in for the watched id, it failed with the reason", async () => {
    const { api } = await openAtLink()
    api.code.mockResolvedValue({ refused: true, reason: "no-sign-in" })
    api.read.mockResolvedValue({})
    type("abc")
    await press("Log in")
    expect(screen.getByRole("dialog", { name: "Login failed" })).toBeTruthy()
    expect(screen.getByRole("alert").textContent).toBe("no-sign-in")
    expect(button("Start again")).toBeTruthy()
  })
})

test("a failed code request shows its text and keeps the code", async () => {
  const { api } = await openAtLink()
  api.code.mockRejectedValueOnce(new Error("Request failed (HTTP 500)."))
  type("abc")
  await press("Log in")
  expect(screen.getByRole("alert").textContent).toBe("Request failed (HTTP 500).")
  expect(codeBox().value).toBe("abc")
  expect(disabled("Log in")).toBe(false)
  expect(screen.queryByRole("button", { name: "Start again" })).toBeNull()
})

test("a phone draws a bottom sheet with its grab handle", async () => {
  setup("phone")
  await open()
  expect(screen.getByTestId("grab-handle")).toBeTruthy()
})
