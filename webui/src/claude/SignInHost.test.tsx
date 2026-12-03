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

test("a phone draws a bottom sheet with its grab handle", async () => {
  setup("phone")
  await open()
  expect(screen.getByTestId("grab-handle")).toBeTruthy()
})
