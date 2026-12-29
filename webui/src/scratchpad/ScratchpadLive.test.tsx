import { EditorView } from "@codemirror/view"
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import { RESYNC_EVENT } from "../connection"
import { EventScratchpadChanged } from "../generated/server"
import { setViMode } from "../vimode"
import { setScratchpadOpen } from "./openStore"
import { emit, fakeScratchpad, renderShell } from "./Scratchpad.testutil"

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  act(() => setScratchpadOpen(false))
  cleanup()
  vi.clearAllTimers()
  vi.useRealTimers()
  setViMode(false)
  sessionStorage.clear()
  localStorage.clear()
})

const NOTE = "buy milk today"

const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const textbox = () => screen.getByRole<HTMLTextAreaElement>("textbox", { name: "Scratchpad" })
const type = (text: string) => fireEvent.change(textbox(), { target: { value: text } })

async function click(name: string) {
  fireEvent.click(screen.getByRole("button", { name }))
  await pass(0)
}
const open = () => click("Scratchpad")
const close = () => click("Close Scratchpad")

async function fire(event: string) {
  act(() => emit(event))
  await pass(0)
}

async function openWindow() {
  const client = fakeScratchpad(NOTE)
  renderShell(client)
  await open()
  return client
}

describe.each([EventScratchpadChanged, RESYNC_EVENT])("on %s", (event) => {
  test("a clean Scratchpad shows the server's text with no notice", async () => {
    const client = await openWindow()
    client.elsewhere("buy bread today")
    await fire(event)
    expect(textbox().value).toBe("buy bread today")
    expect(screen.queryByRole("alert")).toBeNull()
    await pass(1000)
    expect(screen.getByRole("status").textContent).toBe("")
    expect(client.save).not.toHaveBeenCalled()
    expect(localStorage.length).toBe(0)
  })

  test("a closed Scratchpad shows it when opened again", async () => {
    const client = await openWindow()
    await close()
    client.elsewhere("buy bread today")
    await fire(event)
    client.read.mockImplementation(() => new Promise(() => {}))
    await open()
    expect(textbox().value).toBe("buy bread today")
  })
})

test("an event reads only once the Scratchpad was opened", async () => {
  const client = fakeScratchpad(NOTE)
  renderShell(client)
  await fire(EventScratchpadChanged)
  expect(client.read).not.toHaveBeenCalled()
  await open()
  await fire(EventScratchpadChanged)
  expect(client.read).toHaveBeenCalledTimes(2)
})

test("unsaved text stays, and the next save sends the old base revision", async () => {
  const client = await openWindow()
  type("mine")
  client.elsewhere("theirs")
  await fire(EventScratchpadChanged)
  expect(client.read).toHaveBeenCalledTimes(2)
  expect(textbox().value).toBe("mine")
  await pass(800)
  expect(client.save).toHaveBeenCalledWith({ text: "mine", revision: 0 })
})

test("the read waits for a save in flight", async () => {
  const client = await openWindow()
  let answer = () => {}
  client.save.mockImplementationOnce(
    () =>
      new Promise((done) => {
        answer = () => done({ kind: "ok", draft: { text: "mine", revision: 1 } })
      }),
  )
  type("mine")
  await pass(800)
  await fire(EventScratchpadChanged)
  expect(client.read).toHaveBeenCalledTimes(1)
  await act(async () => answer())
  expect(client.read).toHaveBeenCalledTimes(2)
})

test("text typed while the read is in flight is not overwritten", async () => {
  const client = await openWindow()
  let answer = () => {}
  client.read.mockImplementationOnce(
    () =>
      new Promise((done) => {
        answer = () => done({ kind: "ok", draft: { text: "theirs", revision: 1 } })
      }),
  )
  await fire(EventScratchpadChanged)
  expect(client.read).toHaveBeenCalledTimes(2)
  type("mine")
  await act(async () => answer())
  expect(textbox().value).toBe("mine")
  await pass(800)
  expect(client.save).toHaveBeenCalledWith({ text: "mine", revision: 0 })
})

// The caret sits after "milk", and the selection covers it.
const spots = [
  { name: "a caret after the change", start: 8, end: 8, text: "please buy milk today", by: 7 },
  { name: "a selection after the change", start: 4, end: 8, text: "please buy milk today", by: 7 },
  { name: "a caret before the change", start: 8, end: 8, text: "buy milk tomorrow", by: 0 },
  { name: "a selection before the change", start: 4, end: 8, text: "buy milk tomorrow", by: 0 },
]

describe("the textarea", () => {
  test.each(spots)("keeps $name on the same text", async ({ start, end, text, by }) => {
    const client = await openWindow()
    textbox().setSelectionRange(start, end)
    client.elsewhere(text)
    await fire(EventScratchpadChanged)
    expect(textbox().value).toBe(text)
    expect([textbox().selectionStart, textbox().selectionEnd]).toEqual([start + by, end + by])
  })
})

describe("the vi editor", () => {
  test.each(spots)("keeps $name on the same text", async ({ start, end, text, by }) => {
    vi.useRealTimers()
    setViMode(true)
    const client = fakeScratchpad(NOTE)
    renderShell(client)
    fireEvent.click(screen.getByRole("button", { name: "Scratchpad" }))
    const view = await vi.waitFor(() => {
      const content = document.querySelector<HTMLElement>(".cm-content")
      expect(content, "the vi editor").toBeTruthy()
      return EditorView.findFromDOM(content!)!
    })
    // jsdom drops a focused editor's caret when the text behind it is redrawn; browsers do not.
    act(() => view.contentDOM.blur())
    act(() => view.dispatch({ selection: { anchor: start, head: end } }))
    client.elsewhere(text)
    act(() => emit(EventScratchpadChanged))
    await vi.waitFor(() => expect(view.state.doc.toString()).toBe(text))
    const { from, to } = view.state.selection.main
    expect([from, to]).toEqual([start + by, end + by])
  })
})
