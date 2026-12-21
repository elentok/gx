import { act, cleanup, render } from "@testing-library/react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { DeviceContext } from "../useWide"
import { useTypingInSheet } from "./useTypingInSheet"

class FakeViewport extends EventTarget {
  height = 800
  scale = 1
}

function Probe() {
  useTypingInSheet()
  return (
    <div data-question-sheet data-testid="sheet">
      <div data-testid="question-body">
        <textarea data-testid="note" />
      </div>
    </div>
  )
}

const rect = (top: number, bottom: number) =>
  ({ top, bottom, left: 0, right: 0, width: 0, height: bottom - top }) as DOMRect

let vv: FakeViewport

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal("requestAnimationFrame", (cb: () => void) => setTimeout(cb, 0) as unknown as number)
  vi.stubGlobal("cancelAnimationFrame", (id: number) => clearTimeout(id))
  vv = new FakeViewport()
  Object.defineProperty(window, "visualViewport", { value: vv, configurable: true })
  Object.defineProperty(window, "innerHeight", { value: 800, configurable: true })
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  Object.defineProperty(window, "visualViewport", { value: undefined, configurable: true })
})

function focusNote(layout: { sheet: DOMRect; body: DOMRect; note: DOMRect }) {
  const view = render(
    <DeviceContext.Provider value="phone">
      <Probe />
    </DeviceContext.Provider>,
  )
  const sheet = view.getByTestId("sheet")
  const body = view.getByTestId("question-body")
  const note = view.getByTestId("note")
  sheet.getBoundingClientRect = () => layout.sheet
  body.getBoundingClientRect = () => layout.body
  note.getBoundingClientRect = () => layout.note
  const sheetScroll = vi.fn()
  const noteScroll = vi.fn()
  sheet.scrollIntoView = sheetScroll
  note.scrollIntoView = noteScroll
  body.scrollTop = 0
  act(() => {
    note.focus()
    vv.height = 400
    vv.dispatchEvent(new Event("resize"))
  })
  act(() => {
    vi.advanceTimersByTime(10)
  })
  return { body, sheetScroll, noteScroll }
}

test("a note box below the body's edge scrolls the body, never the page", () => {
  const { body, sheetScroll, noteScroll } = focusNote({
    sheet: rect(20, 380),
    body: rect(60, 320),
    note: rect(250, 360),
  })
  expect(body.scrollTop).toBe(40)
  expect(noteScroll).not.toHaveBeenCalled()
  expect(sheetScroll).not.toHaveBeenCalled()
})

test("a sheet whose top is above the visible viewport is brought back into view", () => {
  const { sheetScroll } = focusNote({
    sheet: rect(-30, 330),
    body: rect(10, 270),
    note: rect(100, 200),
  })
  expect(sheetScroll).toHaveBeenCalledWith({ block: "start" })
})
