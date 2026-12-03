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

test("nothing of the sign-in is stored in the browser", async () => {
  vi.useFakeTimers()
  const write = vi.spyOn(Storage.prototype, "setItem")
  const { api, emit } = setup()
  await open()
  api.read.mockResolvedValue(result("a", "link"))
  await emit()
  expect(spinner()).toBeNull()
  expect(write).not.toHaveBeenCalled()
  expect(sessionStorage.length + localStorage.length).toBe(0)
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
