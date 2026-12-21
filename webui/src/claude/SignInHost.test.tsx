import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { useState, type ReactNode } from "react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type {
  ClaudeCheckResult,
  ClaudeSignInResult,
  ClaudeSignInState,
} from "../generated/claudelogin"
import { REFETCH_DEBOUNCE_MS } from "../refetch"
import { renderThemed } from "../ui/render"
import * as toaster from "../ui/toaster"
import { WriteError } from "../useWrite"
import { DeviceContext, type Device } from "../useWide"
import type { SignInApi } from "./api"
import { SignInDialog, SignInHost } from "./SignInHost"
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
    check: vi.fn(() =>
      Promise.resolve<ClaudeCheckResult>({ result: "still-locked", message: "Still locked." }),
    ),
  }
  const { emit, setConnected, refresh } = render(<SignInHost api={api} />, device)
  return { api, emit, setConnected, refresh }
}

function render(ui: ReactNode, device: Device = "desktop") {
  const events = new Set<() => void>()
  const watchers = new Set<() => void>()
  let state = { connected: true } as ConnectionState
  const listen = (set: Set<() => void>) => (fn: () => void) => {
    set.add(fn)
    return () => set.delete(fn)
  }
  const refresh = vi.fn()
  const conn = {
    refresh,
    getState: () => state,
    subscribe: listen(watchers),
    onEvent: listen(events),
  } as unknown as Connection
  renderThemed(
    <DeviceContext.Provider value={device}>
      <ConnectionContext.Provider value={conn}>{ui}</ConnectionContext.Provider>
    </DeviceContext.Provider>,
  )
  const emit = () =>
    act(async () => {
      events.forEach((fn) => {
        fn()
      })
      await vi.advanceTimersByTimeAsync(REFETCH_DEBOUNCE_MS)
    })
  const setConnected = (connected: boolean) =>
    act(async () => {
      state = { ...state, connected }
      watchers.forEach((fn) => {
        fn()
      })
    })
  return { emit, setConnected, refresh }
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

test("a server event re-reads and shows the sign-in's new state", async () => {
  vi.useFakeTimers()
  const { api, emit } = setup()
  await open()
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

  test("with no sign-in left, the dialog closes", async () => {
    const { api } = await openAtLink()
    api.code.mockResolvedValue({ refused: true, reason: "no-sign-in" })
    api.read.mockResolvedValue({})
    type("abc")
    await press("Log in")
    expect(screen.queryByRole("dialog")).toBeNull()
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

/** Opens at the link under fake timers, so `emit` can run the refetch debounce. */
async function watchLink() {
  vi.useFakeTimers()
  const made = await openAtLink()
  made.api.read.mockResolvedValue(result("a", "link"))
  return made
}

const dialogNamed = (name: string) => screen.queryByRole("dialog", { name })

test("an expired sign-in says so and offers Close and Start again", async () => {
  const { api, emit } = await watchLink()
  api.read.mockResolvedValue(result("a", "expired"))
  await emit()
  const shown = dialogNamed("Sign-in expired")
  expect(shown?.textContent).toContain(
    "A sign-in stays open for 15 minutes. Your login did not change.",
  )
  expect(shown?.textContent).toContain("CloseStart again")
  expect(screen.queryByRole("button", { name: "Cancel sign-in" })).toBeNull()
  api.start.mockResolvedValue(result("b", "starting"))
  await press("Start again")
  expect(spinner()).toBeTruthy()
})

const LOCKED_TITLE = "The keychain is locked"
const locked = () => dialogNamed(LOCKED_TITLE)

async function openLocked() {
  const made = setup()
  made.api.start.mockResolvedValue(result("a", "locked"))
  await open()
  return made
}

function expectLockedView() {
  const text = locked()?.textContent
  expect(text).toContain(
    "On the gx Mac, open Keychain Access and choose “Unlock Keychain “login”…”.",
  )
  expect(text).toContain(
    "Claude cannot save a new login until then. The keychain may still use an old Mac password.",
  )
  expect(text).toContain("CloseCheck again")
  expect(screen.queryByRole("link")).toBeNull()
  expect(screen.queryByRole("textbox")).toBeNull()
  expect(screen.queryByRole("button", { name: "Cancel sign-in" })).toBeNull()
}

describe("a locked keychain", () => {
  test("at the start shows the locked view, which later reads do not change", async () => {
    vi.useFakeTimers()
    const { api, emit } = await openLocked()
    expectLockedView()
    for (const later of [result("b", "link"), {}]) {
      api.read.mockResolvedValue(later)
      await emit()
      expectLockedView()
    }
  })

  test("during a sign-in switches the dialog to the locked view", async () => {
    const { api, emit } = await watchLink()
    api.read.mockResolvedValue(result("a", "locked"))
    await emit()
    expectLockedView()
  })

  const messages = {
    "still-locked": "Still locked.",
    unknown: "Could not check the login. gx tries again.",
  } as const
  for (const [outcome, message] of Object.entries(messages)) {
    test(`a ${outcome} check shows its message`, async () => {
      const { api } = await openLocked()
      api.check.mockResolvedValue({ result: outcome as keyof typeof messages, message })
      await press("Check again")
      expect(screen.getByRole("alert").textContent).toBe(message)
      expectLockedView()
    })
  }

  test("a logged-out check starts a new sign-in and follows it", async () => {
    const { api } = await openLocked()
    api.check.mockResolvedValue({ result: "logged-out" })
    api.start.mockResolvedValue({ sign_in: { id: "b", state: "link", link: `${LINK}/b` } })
    await press("Check again")
    expect(api.start).toHaveBeenCalledTimes(2)
    expect(pageLink().getAttribute("href")).toBe(`${LINK}/b`)
    expect(dialog()).toBeTruthy()
  })

  for (const waiting of [true, false]) {
    test(`an ok check shows success, with tickets_waiting ${waiting}`, async () => {
      const { api, refresh } = await openLocked()
      api.check.mockResolvedValue({
        result: "ok",
        email: "dev@example.com",
        plan: "max",
        tickets_waiting: waiting,
      })
      await press("Check again")
      const text = dialogNamed("Logged in to Claude")?.textContent
      expect(text).toContain("dev@example.com")
      expect(text).toContain("Max")
      expect(text?.includes("Paused tickets start again by themselves.")).toBe(waiting)
      expect(button("Done")).toBeTruthy()
      expect(refresh).toHaveBeenCalledTimes(1)
    })
  }

  test("a request error shows its text", async () => {
    vi.spyOn(toaster, "showToast").mockImplementation(() => {})
    const { api } = await openLocked()
    api.check.mockRejectedValue(new WriteError("Request failed (HTTP 500)."))
    await press("Check again")
    expect(screen.getByRole("alert").textContent).toBe("Request failed (HTTP 500).")
    expectLockedView()
  })

  test("Check again is disabled while it runs", async () => {
    const { api } = await openLocked()
    let answer!: (res: ClaudeCheckResult) => void
    api.check.mockReturnValue(
      new Promise<ClaudeCheckResult>((resolve) => {
        answer = resolve
      }),
    )
    expect(disabled("Check again")).toBe(false)
    await press("Check again")
    expect(disabled("Check again")).toBe(true)
    await act(async () => answer({ result: "still-locked", message: "Still locked." }))
    expect(disabled("Check again")).toBe(false)
  })
})

describe("a shown result stays", () => {
  const titles = {
    success: "Logged in to Claude",
    failed: "Login failed",
    expired: "Sign-in expired",
  } as const
  for (const [state, title] of Object.entries(titles)) {
    test(`${state}, and a dialog opened later starts a new sign-in`, async () => {
      const { api, emit } = await watchLink()
      api.read.mockResolvedValue(result("a", state as keyof typeof titles))
      await emit()
      for (const later of [result("b", "link"), {}]) {
        api.read.mockResolvedValue(later)
        await emit()
        expect(dialogNamed(title)).toBeTruthy()
      }
      act(() => closeClaudeSignIn())
      api.start.mockResolvedValue(result("b", "starting"))
      await open()
      expect(api.start).toHaveBeenCalledTimes(2)
      expect(spinner()).toBeTruthy()
    })
  }
})

test("an unfinished sign-in replaced by another is followed, with an empty code", async () => {
  const { api, emit } = await watchLink()
  type("abc")
  api.read.mockResolvedValue({ sign_in: { id: "b", state: "link", link: `${LINK}/b` } })
  await emit()
  expect(pageLink().getAttribute("href")).toBe(`${LINK}/b`)
  expect(codeBox().value).toBe("")
})

describe("the dialog closes without a message", () => {
  const reads = { "with no sign-in left": {}, "on a cancel": result("a", "cancelled") }
  for (const [name, read] of Object.entries(reads)) {
    test(name, async () => {
      const { api, emit } = await watchLink()
      api.read.mockResolvedValue(read)
      await emit()
      expect(screen.queryByRole("dialog")).toBeNull()
    })
  }

  test("when the cancel is refused with no-sign-in", async () => {
    const { api } = await openAtLink()
    api.cancel.mockResolvedValue({ refused: true, reason: "no-sign-in" })
    await press("Cancel sign-in")
    expect(screen.queryByRole("dialog")).toBeNull()
  })

  test("when the cancel is refused with sign-in-saved the dialog stays open", async () => {
    const { api } = await openAtLink()
    api.cancel.mockResolvedValue({ refused: true, reason: "sign-in-saved" })
    await press("Cancel sign-in")
    expect(screen.queryByRole("dialog")).not.toBeNull()
  })
})

test("after a gx restart the reconnect shows why it failed, and Start again works", async () => {
  const { api, setConnected } = await openAtLink()
  const reason = "gx restarted. Your login did not change."
  api.read.mockResolvedValue(answer("failed", { reason }))
  await setConnected(false)
  expect(api.read).not.toHaveBeenCalled()
  await setConnected(true)
  expect(dialogNamed("Login failed")).toBeTruthy()
  expect(screen.getByRole("alert").textContent).toBe(reason)
  api.start.mockResolvedValue(result("b", "starting"))
  await press("Start again")
  expect(spinner()).toBeTruthy()
})

test("a slow older read does not overwrite a newer one", async () => {
  const { api, emit } = await watchLink()
  let answerOld: (res: ClaudeSignInResult) => void = () => {}
  api.read.mockReturnValueOnce(
    new Promise((resolve) => {
      answerOld = resolve
    }),
  )
  await emit()
  api.read.mockResolvedValue(result("a", "checking"))
  await emit()
  expect(codeBox().disabled).toBe(true)
  await act(async () => answerOld(result("a", "link")))
  expect(codeBox().disabled).toBe(true)
})

/** A gx server that holds one sign-in, as every device sees it. */
function fakeServer() {
  let signIn: SignIn | undefined
  let made = 0
  const now = () => Promise.resolve<ClaudeSignInResult>({ sign_in: signIn })
  return {
    start: vi.fn(() => {
      if (signIn?.state !== "link") {
        made++
        signIn = { id: `s${made}`, state: "link", link: `${LINK}/s${made}` }
      }
      return now()
    }),
    cancel: vi.fn(() => {
      signIn = signIn && { ...signIn, state: "cancelled" }
      return now()
    }),
    read: vi.fn(now),
    code: vi.fn(now),
    check: vi.fn(() => Promise.resolve<ClaudeCheckResult>({ result: "ok" })),
  }
}

// The open store is one per page, so a second device holds its own.
function OtherDevice({ api }: { api: SignInApi }) {
  const [shown, setShown] = useState(true)
  return shown ? <SignInDialog api={api} onClose={() => setShown(false)} /> : null
}

describe("two devices", () => {
  async function openBoth() {
    vi.useFakeTimers()
    const api = fakeServer()
    const { emit } = render(
      <>
        <SignInHost api={api} />
        <OtherDevice api={api} />
      </>,
    )
    await open()
    return { api, emit }
  }
  const dialogs = () => screen.queryAllByRole("dialog")
  const links = () =>
    screen
      .queryAllByRole("link", { name: "Open sign-in page" })
      .map((link) => link.getAttribute("href"))

  test("show one sign-in, and Cancel sign-in in one closes both", async () => {
    const { api, emit } = await openBoth()
    expect(links()).toEqual([`${LINK}/s1`, `${LINK}/s1`])
    await act(async () => {
      fireEvent.click(screen.getAllByRole("button", { name: "Cancel sign-in" })[0]!)
    })
    await emit()
    expect(dialogs()).toHaveLength(0)
    expect(api.cancel).toHaveBeenCalledTimes(1)
  })

  test("hiding one leaves the other and the sign-in open", async () => {
    const { api, emit } = await openBoth()
    act(() => {
      fireEvent.click(screen.getAllByRole("button", { name: "Close" })[0]!)
    })
    await emit()
    expect(links()).toEqual([`${LINK}/s1`])
    expect(api.cancel).not.toHaveBeenCalled()
  })
})

test("a phone draws a bottom sheet with its grab handle", async () => {
  setup("phone")
  await open()
  expect(screen.getByTestId("grab-handle")).toBeTruthy()
})
