import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import { signOut } from "../apiFetch"
import { setScratchpadOpen } from "./openStore"
import { fakeScratchpad, renderShell } from "./Scratchpad.testutil"

const KEY = "gx.scratchpad.copy"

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
  localStorage.clear()
})

const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const editor = () => screen.getByRole<HTMLTextAreaElement>("textbox", { name: "Scratchpad" })
const type = (text: string) => fireEvent.change(editor(), { target: { value: text } })

async function click(name: string) {
  fireEvent.click(screen.getByRole("button", { name }))
  await pass(0)
}
const open = () => click("Scratchpad")
const close = () => click("Close Scratchpad")

const stored = () => JSON.parse(localStorage.getItem(KEY) ?? "null")
const keep = (text: string, revision: number) =>
  localStorage.setItem(KEY, JSON.stringify({ text, revision }))

/** Another tab of this browser writes the copy, or removes it. */
async function otherTab(text: string | null, revision = 0) {
  if (text === null) localStorage.removeItem(KEY)
  else keep(text, revision)
  await act(async () => {
    window.dispatchEvent(
      new StorageEvent("storage", { key: KEY, newValue: localStorage.getItem(KEY) }),
    )
  })
}

async function openWindow(client = fakeScratchpad()) {
  renderShell(client)
  await open()
  return client
}

describe("an unsaved edit", () => {
  test("is stored with its base revision until a save works", async () => {
    const client = await openWindow()
    client.save.mockRejectedValueOnce(new Error("down"))
    type("milk")
    expect(stored()).toEqual({ text: "milk", revision: 0 })
    await pass(800)
    expect(stored()).toEqual({ text: "milk", revision: 0 })
    await pass(5000)
    expect(stored()).toBeNull()
  })

  test("typed during a save is stored over that save's revision", async () => {
    const client = await openWindow()
    let answer = () => {}
    client.save.mockImplementationOnce(
      (body) =>
        new Promise((resolve) => {
          answer = () => resolve({ kind: "ok", draft: { text: body.text, revision: 1 } })
        }),
    )
    type("milk")
    await pass(800)
    type("milk, eggs")
    await act(async () => answer())
    expect(stored()).toEqual({ text: "milk, eggs", revision: 1 })
  })

  test("that is taken back is no longer stored", async () => {
    await openWindow()
    type("milk")
    expect(stored()).not.toBeNull()
    type("")
    await pass(800)
    expect(stored()).toBeNull()
  })

  test("is saved as before with storage blocked, and stored once storage works", async () => {
    const client = await openWindow()
    const blocked = () => {
      throw new Error("blocked")
    }
    vi.stubGlobal("localStorage", { getItem: blocked, setItem: blocked, removeItem: blocked })
    type("milk")
    await pass(800)
    expect(editor().value).toBe("milk")
    expect(client.save).toHaveBeenLastCalledWith({ text: "milk", revision: 0 })
    vi.unstubAllGlobals()
    type("milk, eggs")
    expect(stored()).toEqual({ text: "milk, eggs", revision: 1 })
  })

  test("stays stored after a sign out", async () => {
    await openWindow()
    type("milk")
    act(() => signOut())
    expect(stored()).toEqual({ text: "milk", revision: 0 })
  })
})

describe("a stored copy on load", () => {
  test("is saved when the server still has its base revision, with the window closed", async () => {
    keep("milk", 0)
    const client = fakeScratchpad("old")
    renderShell(client)
    await pass(0)
    expect(client.save).toHaveBeenCalledWith({ text: "milk", revision: 0 })
    expect(stored()).toBeNull()
    await open()
    expect(editor().value).toBe("milk")
  })

  test("is dropped when the server has the same text", async () => {
    keep("milk", 7)
    const client = fakeScratchpad("milk")
    renderShell(client)
    await pass(800)
    expect(stored()).toBeNull()
    expect(client.save).not.toHaveBeenCalled()
  })

  test("is held, with no save, when the server has other text", async () => {
    keep("mine", 3)
    const client = fakeScratchpad("theirs")
    renderShell(client)
    await pass(0)
    await open()
    expect(editor().value).toBe("mine")
    type("mine too")
    await pass(10000)
    await close()
    expect(client.save).not.toHaveBeenCalled()
    expect(stored()).toEqual({ text: "mine too", revision: 3 })
  })
})

describe("another tab's unsaved text", () => {
  test("shows in a clean tab, which saves it only on leaving, from its base revision", async () => {
    const client = await openWindow()
    client.save.mockResolvedValueOnce({ kind: "conflict" })
    await otherTab("theirs", 4)
    expect(editor().value).toBe("theirs")
    await pass(10000)
    expect(client.save).not.toHaveBeenCalled()
    await close()
    expect(client.save).toHaveBeenCalledWith({ text: "theirs", revision: 4 })
    expect(stored()).toEqual({ text: "theirs", revision: 4 })
  })

  test("never replaces this tab's own edit, which leaves it stored after a save", async () => {
    const client = await openWindow()
    type("mine")
    await otherTab("theirs", 0)
    expect(editor().value).toBe("mine")
    await pass(800)
    expect(client.save).toHaveBeenLastCalledWith({ text: "mine", revision: 0 })
    expect(stored()).toEqual({ text: "theirs", revision: 0 })
    await otherTab("theirs again", 1)
    expect(editor().value).toBe("theirs again")
  })

  test("is not sent again once the tab that wrote it saved it", async () => {
    const client = await openWindow()
    await otherTab("theirs", 0)
    expect(editor().value).toBe("theirs")
    client.read.mockResolvedValueOnce({ kind: "ok", draft: { text: "theirs", revision: 1 } })
    await otherTab(null)
    await close()
    expect(client.save).not.toHaveBeenCalled()
  })

  const selection = () => [editor().selectionStart, editor().selectionEnd]

  test("keeps the selection on the same words", async () => {
    await openWindow(fakeScratchpad("buy milk"))
    editor().setSelectionRange(4, 8)
    await otherTab("please buy milk", 0)
    expect(editor().value).toBe("please buy milk")
    expect(selection()).toEqual([11, 15])
  })

  test("that was saved there keeps the selection on the same words", async () => {
    const client = await openWindow()
    await otherTab("buy milk", 0)
    editor().setSelectionRange(4, 8)
    client.read.mockResolvedValueOnce({
      kind: "ok",
      draft: { text: "please buy milk", revision: 1 },
    })
    await otherTab(null)
    expect(editor().value).toBe("please buy milk")
    expect(selection()).toEqual([11, 15])
  })

  test("taken before the first read answers is sent on close, not by that read", async () => {
    keep("milk", 0)
    const client = fakeScratchpad()
    // Opening the window reads again, so both early reads fail.
    const down = new Error("down")
    client.read.mockRejectedValueOnce(down).mockRejectedValueOnce(down)
    await openWindow(client)
    await otherTab("theirs", 0)
    await pass(10000)
    expect(client.save).not.toHaveBeenCalled()
    await close()
    expect(client.save).toHaveBeenCalledWith({ text: "theirs", revision: 0 })
  })

  test.each(["before", "after"])(
    "taken %s this tab's save fails is sent on close, not by the retry",
    async (when) => {
      keep("milk", 0)
      const client = fakeScratchpad()
      let fail = () => {}
      client.save.mockImplementationOnce(
        () =>
          new Promise((_resolve, reject) => {
            fail = () => reject(new Error("down"))
          }),
      )
      await openWindow(client)
      if (when === "after") await act(async () => fail())
      await otherTab("theirs", 4)
      if (when === "before") await act(async () => fail())
      await pass(10000)
      expect(client.save).toHaveBeenCalledTimes(1)
      await close()
      expect(client.save).toHaveBeenLastCalledWith({ text: "theirs", revision: 4 })
    },
  )
})

test("a cleared note stays stored until the server is read, and is then saved", async () => {
  keep("", 0)
  const client = fakeScratchpad("old")
  let answer = () => {}
  client.read.mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        answer = () => resolve({ kind: "ok", draft: { text: "old", revision: 0 } })
      }),
  )
  renderShell(client)
  await act(async () => {
    window.dispatchEvent(new Event("pagehide"))
  })
  expect(stored()).toEqual({ text: "", revision: 0 })
  await act(async () => answer())
  expect(client.save).toHaveBeenCalledWith({ text: "", revision: 0 })
})
