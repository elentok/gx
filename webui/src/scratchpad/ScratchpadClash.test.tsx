import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import { EventScratchpadChanged } from "../generated/server"
import { setScratchpadOpen } from "./openStore"
import { emit, fakeScratchpad, renderShell } from "./Scratchpad.testutil"

const KEY = "gx.scratchpad.copy"

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  act(() => setScratchpadOpen(false))
  cleanup()
  vi.clearAllTimers()
  vi.useRealTimers()
  sessionStorage.clear()
  localStorage.clear()
})

const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const editor = () => screen.getByRole<HTMLTextAreaElement>("textbox", { name: "Scratchpad" })
const type = (text: string) => fireEvent.change(editor(), { target: { value: text } })
const banner = () => screen.queryByRole("alert")
const stored = () => localStorage.getItem(KEY)

async function click(name: string) {
  const button = screen.queryByRole("button", { name })
  expect(button, name).not.toBeNull()
  fireEvent.click(button!)
  await pass(0)
}

/** A server that refuses a save over an old revision. */
function strictScratchpad(text = "") {
  const client = fakeScratchpad(text)
  const accept = client.save.getMockImplementation()!
  client.save.mockImplementation(async (body) => {
    const now = await client.read.getMockImplementation()!()
    if (now.kind === "ok" && now.draft.revision !== body.revision) return { kind: "conflict" }
    return accept(body)
  })
  return client
}

async function openWindow(client = strictScratchpad("start")) {
  renderShell(client)
  await click("Scratchpad")
  return client
}

/** Another device saved `theirs` before this tab's save of `mine`. */
async function clash(theirs: string, mine: string) {
  const client = await openWindow()
  client.elsewhere(theirs)
  type(mine)
  await pass(800)
  client.save.mockClear()
  client.read.mockClear()
  return client
}

describe("a refused save over other text", () => {
  test("shows the banner and its buttons, and saves nothing while it shows", async () => {
    const client = await clash("theirs", "mine")
    expect(banner()?.textContent).toContain("The Scratchpad changed on another device.")
    for (const name of ["Keep both", "Keep mine", "Load theirs"])
      expect(screen.queryByRole("button", { name })).not.toBeNull()
    type("mine, more")
    await pass(10000)
    act(() => void window.dispatchEvent(new Event("pagehide")))
    await click("Close Scratchpad")
    expect(client.save).not.toHaveBeenCalled()
  })

  test.each([
    ["theirs", "mine", "theirs\n\nmine"],
    ["theirs\n", "\nmine", "theirs\n\nmine"],
    ["", "mine", "mine"],
    ["theirs", "", "theirs"],
  ])("Keep both of %j and %j leaves %j", async (theirs, mine, both) => {
    const client = await clash(theirs, mine)
    await click("Keep both")
    expect(editor().value).toBe(both)
    expect(await client.read()).toMatchObject({ draft: { text: both } })
    expect(banner()).toBeNull()
    expect(stored()).toBeNull()
  })

  test("Keep mine saves this side's text over the server's", async () => {
    const client = await clash("theirs", "mine")
    await click("Keep mine")
    expect(client.save.mock.calls).toEqual([[{ text: "mine", revision: 1 }]])
    expect(banner()).toBeNull()
  })

  test("Keep mine saves text typed back to what this tab last loaded", async () => {
    const client = await clash("theirs", "mine")
    type("start")
    await click("Keep mine")
    expect(client.save.mock.calls).toEqual([[{ text: "start", revision: 1 }]])
  })

  test("Load theirs shows the server's text, saves nothing and drops the local copy", async () => {
    const client = await clash("theirs", "mine")
    await click("Load theirs")
    await pass(10000)
    expect(editor().value).toBe("theirs")
    expect(client.save).not.toHaveBeenCalled()
    expect(banner()).toBeNull()
    expect(stored()).toBeNull()
  })

  test("shows the banner again when Keep mine is refused too", async () => {
    const client = await clash("theirs", "mine")
    client.save.mockResolvedValueOnce({ kind: "conflict" })
    await click("Keep mine")
    expect(banner()).not.toBeNull()
  })

  test("keeps the banner and text when the server changes again", async () => {
    const client = await clash("theirs", "mine")
    type("start")
    client.elsewhere("third")
    await act(async () => emit(EventScratchpadChanged))
    expect(editor().value).toBe("start")
    expect(banner()).not.toBeNull()
  })

  test.each(["Keep both", "Keep mine", "Load theirs"])("%s runs once", async (name) => {
    const client = await clash("theirs", "mine")
    let answer = () => {}
    client.read.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          answer = () => resolve({ kind: "ok", draft: { text: "theirs", revision: 1 } })
        }),
    )
    await click(name)
    await click(name)
    await act(async () => answer())
    expect(client.read).toHaveBeenCalledTimes(1)
    expect(client.save.mock.calls.length).toBeLessThanOrEqual(1)
  })

  test("keeps the banner after a failed read, and a second click works", async () => {
    const client = await clash("theirs", "mine")
    client.read.mockRejectedValueOnce(new Error("down"))
    await click("Keep mine")
    expect(banner()).not.toBeNull()
    expect(client.save).not.toHaveBeenCalled()
    await click("Keep mine")
    expect(client.save).toHaveBeenCalledWith({ text: "mine", revision: 1 })
  })
})

describe("a refused save over the same text", () => {
  test("takes the new revision with no banner", async () => {
    const client = await clash("milk", "milk")
    expect(banner()).toBeNull()
    expect(stored()).toBeNull()
    type("milk, eggs")
    await pass(800)
    expect(client.save).toHaveBeenCalledWith({ text: "milk, eggs", revision: 1 })
  })

  test("shows the banner when the server cannot be read", async () => {
    const client = await openWindow()
    client.save.mockResolvedValueOnce({ kind: "conflict" })
    client.read.mockRejectedValueOnce(new Error("down"))
    type("mine")
    await pass(800)
    expect(banner()).not.toBeNull()
  })
})

test("a stored copy over an old revision shows the banner with no typing", async () => {
  localStorage.setItem(KEY, JSON.stringify({ text: "mine", revision: 3 }))
  await openWindow()
  expect(banner()).not.toBeNull()
  expect(editor().value).toBe("mine")
})
