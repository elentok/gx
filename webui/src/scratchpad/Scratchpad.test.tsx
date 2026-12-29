import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import type { Scratchpad } from "../generated/ops"
import { setScratchpadOpen } from "./openStore"
import { fakeScratchpad, renderShell } from "./Scratchpad.testutil"

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  act(() => setScratchpadOpen(false))
  cleanup()
  vi.clearAllTimers()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  sessionStorage.clear()
})

const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const button = () => screen.getByRole("button", { name: "Scratchpad" })
const region = () => screen.queryByRole("region", { name: "Scratchpad" })
const editor = () => screen.getByRole<HTMLTextAreaElement>("textbox", { name: "Scratchpad" })
const type = (text: string) => fireEvent.change(editor(), { target: { value: text } })
const heard = (label: string) => screen.queryByText(label)

async function click(el: HTMLElement) {
  fireEvent.click(el)
  await pass(0)
}

const close = () => click(screen.getByRole("button", { name: "Close Scratchpad" }))

async function openWindow(client = fakeScratchpad(), device: "desktop" | "tablet" = "desktop") {
  const router = renderShell(client, device)
  await click(button())
  return { client, router }
}

describe("the window", () => {
  test("is a named region with the editor and its placeholder, not a dialog", async () => {
    const client = fakeScratchpad("saved before")
    renderShell(client)
    await pass(0)
    // A page that never opens the window never reads the note.
    expect(client.read).not.toHaveBeenCalled()
    await click(button())
    expect(region()).toBeTruthy()
    expect(editor().value).toBe("saved before")
    expect(editor().placeholder).toBe("Type anything. It saves by itself.")
    expect(screen.queryByRole("dialog")).toBeNull()
    expect(region()!.querySelector(":disabled, [aria-disabled='true']")).toBeNull()
    expect(getComputedStyle(region()!).zIndex).toContain("banner")
  })

  test("stays, with its text, over a route change", async () => {
    const { router } = await openWindow()
    type("kept")
    await act(() => router.navigate("/other"))
    expect(screen.getByText("other page")).toBeTruthy()
    expect(editor().value).toBe("kept")
  })

  test.each([
    ["desktop", "28px"],
    ["tablet", "34px"],
  ] as const)("sizes the close button for a %s", async (device, size) => {
    // A tablet's sidebar starts closed, so the store opens the window.
    renderShell(fakeScratchpad(), device)
    await act(async () => setScratchpadOpen(true))
    const style = getComputedStyle(screen.getByRole("button", { name: "Close Scratchpad" }))
    expect([style.width, style.height]).toEqual([size, size])
  })
})

const spinner = () => screen.queryByRole("status", { name: "Loading the Scratchpad" })
const noEditor = () => expect(screen.queryByRole("textbox", { name: "Scratchpad" })).toBeNull()

/** A read that answers only when `answer` is called. */
function slowRead(client: ReturnType<typeof fakeScratchpad>) {
  let answer: (pad: Scratchpad) => void = () => {}
  client.read.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        answer = (draft) => resolve({ kind: "ok", draft })
      }),
  )
  return (pad: Scratchpad) => act(async () => answer(pad))
}

/** A tab reload: the page goes and comes back over the same sessionStorage. */
async function reload(client: ReturnType<typeof fakeScratchpad>) {
  cleanup()
  renderShell(client)
  await pass(0)
}

describe("loading", () => {
  test("a failed read shows the spinner, saves nothing and reads again after 5 s", async () => {
    const client = fakeScratchpad("late")
    client.read.mockRejectedValueOnce(new Error("down"))
    await openWindow(client)
    expect(spinner()).toBeTruthy()
    noEditor()
    await pass(4999)
    expect(client.read).toHaveBeenCalledTimes(1)
    await pass(1)
    expect(editor().value).toBe("late")
    expect(spinner()).toBeNull()
    expect(client.save).not.toHaveBeenCalled()
  })

  test("a slow read shows the spinner and saves nothing before it lands", async () => {
    const client = fakeScratchpad()
    const answer = slowRead(client)
    await openWindow(client)
    expect(spinner()).toBeTruthy()
    noEditor()
    await act(async () => void window.dispatchEvent(new Event("pagehide")))
    expect(client.save).not.toHaveBeenCalled()
    await answer({ text: "arrived", revision: 3 })
    expect(editor().value).toBe("arrived")
  })

  test("a reload shows the last saved text before the read and saves over its revision", async () => {
    const client = fakeScratchpad()
    await openWindow(client)
    type("milk")
    await pass(800)
    slowRead(client)
    await reload(client)
    expect(editor().value).toBe("milk")
    type("milk, eggs")
    await pass(800)
    expect(client.save).toHaveBeenLastCalledWith({ text: "milk, eggs", revision: 1 })
  })

  test.each([
    ["is still unsent", 0],
    ["was saved", 800],
  ])("a late read keeps an edit that %s", async (_name, wait) => {
    const client = fakeScratchpad("old")
    await openWindow(client)
    const answer = slowRead(client)
    await reload(client)
    type("new")
    await pass(wait)
    await answer({ text: "old", revision: 0 })
    expect(editor().value).toBe("new")
  })

  test("a reload takes newer text from the server", async () => {
    const client = fakeScratchpad("old")
    await openWindow(client)
    const answer = slowRead(client)
    await reload(client)
    expect(editor().value).toBe("old")
    await answer({ text: "from elsewhere", revision: 4 })
    expect(editor().value).toBe("from elsewhere")
  })
})

describe("open or closed", () => {
  test("is kept for the tab, and blocked storage breaks nothing", async () => {
    const client = fakeScratchpad("kept")
    await openWindow(client)
    client.read.mockClear()
    await reload(client)
    expect(region()).toBeTruthy()
    expect(client.read).toHaveBeenCalledTimes(1)

    await close()
    client.read.mockClear()
    await reload(client)
    expect(region()).toBeNull()
    expect(client.read).not.toHaveBeenCalled()

    // A new tab.
    await click(button())
    cleanup()
    sessionStorage.clear()
    await reload(client)
    expect(region()).toBeNull()

    const blocked = () => {
      throw new Error("blocked")
    }
    vi.stubGlobal("sessionStorage", { getItem: blocked, setItem: blocked, removeItem: blocked })
    await reload(client)
    await click(button())
    expect(editor().value).toBe("kept")
  })
})

describe("saving", () => {
  test("saves 800 ms after an edit, and says so", async () => {
    const { client } = await openWindow()
    let answer = () => {}
    client.save.mockImplementationOnce(
      (body) =>
        new Promise((resolve) => {
          answer = () => resolve({ kind: "ok", draft: { text: body.text, revision: 1 } })
        }),
    )
    type("milk")
    await pass(799)
    expect(client.save).not.toHaveBeenCalled()
    await pass(1)
    expect(client.save).toHaveBeenCalledWith({ text: "milk", revision: 0 })
    await pass(300)
    expect(heard("Saving the Scratchpad")).toBeTruthy()
    await act(async () => answer())
    await pass(600)
    expect(heard("Scratchpad saved")).toBeTruthy()
  })

  test("retries a failed save every 5 s, also while the window is closed", async () => {
    const { client } = await openWindow()
    client.save.mockRejectedValueOnce(new Error("down")).mockRejectedValueOnce(new Error("down"))
    type("milk")
    await pass(800)
    expect(heard("Not saved, retrying")).toBeTruthy()
    await close()
    expect(heard("Not saved, retrying")).toBeNull()
    const tries = client.save.mock.calls.length
    await pass(5000)
    expect(client.save.mock.calls.length).toBe(tries + 1)
    const done = client.save.mock.calls.length
    await pass(10000)
    expect(client.save.mock.calls.length).toBe(done)
  })

  test.each([
    ["closing", () => close()],
    ["leaving the page", () => act(async () => void window.dispatchEvent(new Event("pagehide")))],
  ])("%s saves at once", async (_name, leave) => {
    const { client } = await openWindow()
    type("milk")
    await leave()
    expect(client.save).toHaveBeenCalledWith({ text: "milk", revision: 0 })
  })
})
