import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import { NO_SIDEBAR_SWIPE_ATTR } from "../shell/useSidebarSwipe"
import { setScratchpadOpen } from "./openStore"
import { DEFAULT_PLACE, type Place } from "./placement"
import { fakeScratchpad, renderShell } from "./Scratchpad.testutil"

const KEY = "gx.scratchpad.place"
const stored = () => JSON.parse(localStorage.getItem(KEY) ?? "null") as Place | null
const store = (place: Partial<Place>) =>
  localStorage.setItem(KEY, JSON.stringify({ ...DEFAULT_PLACE, ...place }))

// Desktop with the 280px sidebar docked leaves a 1120 x 900 page area.
beforeEach(() => {
  vi.stubGlobal("innerWidth", 1400)
  vi.stubGlobal("innerHeight", 900)
  HTMLElement.prototype.setPointerCapture = vi.fn()
  // jsdom has no PointerEvent, so a fired pointer event would lose its coordinates and pointerId.
  vi.stubGlobal(
    "PointerEvent",
    class extends MouseEvent {
      pointerId: number
      constructor(type: string, init: PointerEventInit = {}) {
        super(type, init)
        this.pointerId = init.pointerId ?? 0
      }
    },
  )
})

afterEach(() => {
  act(() => setScratchpadOpen(false))
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  Reflect.deleteProperty(HTMLElement.prototype, "setPointerCapture")
  sessionStorage.clear()
  localStorage.clear()
})

const region = () => screen.getByRole("region", { name: "Scratchpad" })
const mover = () => screen.getByRole("button", { name: "Move Scratchpad" })
const sizer = () => screen.getByRole("button", { name: "Resize Scratchpad" })

/** The shown rectangle, as distances from the window's right and top edges. */
function shown() {
  const { right, top, width, height } = region().style
  return [right, top, width, height].map((v) => Number.parseInt(v, 10))
}
const START = [16, 444, 400, 440]

function open(device: "desktop" | "tablet" = "desktop") {
  renderShell(fakeScratchpad(), device)
  // The toggle sits in the sidebar, which a tablet keeps closed.
  act(() => setScratchpadOpen(true))
}

const at = (clientX: number, clientY: number) => ({ pointerId: 1, clientX, clientY })

function drag(handle: Element, dx: number, dy: number, end: "up" | "cancel" = "up") {
  fireEvent.pointerDown(handle, at(500, 500))
  fireEvent.pointerMove(handle, at(500 + dx, 500 + dy))
  if (end === "up") fireEvent.pointerUp(handle, at(500 + dx, 500 + dy))
  else fireEvent.pointerCancel(handle, at(0, 0))
  // A pointer that is no longer down moves nothing.
  fireEvent.pointerMove(handle, at(0, 0))
}

describe("dragging", () => {
  test("the title bar moves the window and captures the pointer", () => {
    open()
    expect(shown()).toEqual(START)
    drag(mover(), -100, -200)
    expect(shown()).toEqual([116, 244, 400, 440])
    expect(HTMLElement.prototype.setPointerCapture).toHaveBeenCalledWith(1)
  })

  test("the corner resizes it and leaves the top left in place", () => {
    open()
    drag(mover(), -100, -200)
    drag(sizer(), 50, 60)
    expect(shown()).toEqual([66, 244, 450, 500])
  })

  test.each([
    ["title bar", mover, [116, 244, 400, 440]],
    ["corner", sizer, [116, 444, 300, 240]],
  ])("a cancelled pointer on the %s keeps the last position", (_name, handle, after) => {
    open()
    drag(handle(), -100, -200, "cancel")
    expect(shown()).toEqual(after)
  })

  test("the close button does not drag", () => {
    open()
    drag(screen.getByRole("button", { name: "Close Scratchpad" }), -100, -200)
    expect(shown()).toEqual(START)
  })

  test("stays inside the page area beside the docked sidebar", () => {
    open()
    drag(mover(), -5000, -5000)
    expect(shown()).toEqual([720, 0, 400, 440])
  })

  test("keeps the place over a close and reopen", () => {
    open()
    drag(mover(), -100, -200)
    fireEvent.click(screen.getByRole("button", { name: "Close Scratchpad" }))
    fireEvent.click(screen.getByRole("button", { name: "Scratchpad" }))
    expect(shown()).toEqual([116, 244, 400, 440])
  })
})

describe("arrow keys", () => {
  test.each([
    ["ArrowLeft", [32, 244, 400, 440]],
    ["ArrowRight", [0, 244, 400, 440]],
    ["ArrowUp", [16, 228, 400, 440]],
    ["ArrowDown", [16, 260, 400, 440]],
  ])("%s on Move moves by 16px without scrolling", (key, after) => {
    store({ bottom: 216 })
    open()
    expect(fireEvent.keyDown(mover(), { key })).toBe(false)
    expect(shown()).toEqual(after)
  })

  test.each([
    ["ArrowLeft", [116, 244, 384, 440]],
    ["ArrowRight", [84, 244, 416, 440]],
    ["ArrowUp", [100, 244, 400, 424]],
    ["ArrowDown", [100, 244, 400, 456]],
  ])("%s on Resize resizes by 16px without scrolling", (key, after) => {
    store({ right: 100, bottom: 216 })
    open()
    expect(fireEvent.keyDown(sizer(), { key })).toBe(false)
    // Moving the bottom right corner leaves the top left in place.
    expect(shown()).toEqual(after)
  })

  test("other keys keep their default", () => {
    open()
    expect(fireEvent.keyDown(mover(), { key: "Tab" })).toBe(true)
  })
})

describe("the page area", () => {
  test("shrinking moves the window in, and growing puts it back", () => {
    open()
    drag(mover(), -600, -300)
    expect(shown()).toEqual([616, 144, 400, 440])
    vi.stubGlobal("innerWidth", 900)
    act(() => void window.dispatchEvent(new Event("resize")))
    expect(shown()).toEqual([220, 144, 400, 440])
    vi.stubGlobal("innerWidth", 1400)
    act(() => void window.dispatchEvent(new Event("resize")))
    expect(shown()).toEqual([616, 144, 400, 440])
  })

  test("is the visible part above an on-screen keyboard", () => {
    const viewport = Object.assign(new EventTarget(), { offsetTop: 0, height: 900 })
    vi.stubGlobal("visualViewport", viewport)
    open("tablet")
    expect(shown()).toEqual(START)
    viewport.height = 400
    act(() => void viewport.dispatchEvent(new Event("resize")))
    expect(shown()).toEqual([16, 0, 400, 400])
  })

  test("a move in a smaller area keeps the wanted size", () => {
    open("tablet")
    vi.stubGlobal("innerHeight", 300)
    act(() => void window.dispatchEvent(new Event("resize")))
    fireEvent.keyDown(mover(), { key: "ArrowLeft" })
    expect(shown()).toEqual([32, 0, 400, 300])
    vi.stubGlobal("innerHeight", 900)
    act(() => void window.dispatchEvent(new Event("resize")))
    // The height comes back, and so does the distance from the bottom.
    expect(shown()).toEqual([32, 444, 400, 440])
  })

  test("has no sidebar to leave out on a tablet", () => {
    open("tablet")
    drag(mover(), -5000, 0)
    expect(shown()).toEqual([1000, 444, 400, 440])
  })
})

describe("the kept place", () => {
  test("a drag is saved when the pointer lifts, not while it moves", () => {
    open()
    fireEvent.pointerDown(mover(), at(500, 500))
    fireEvent.pointerMove(mover(), at(400, 300))
    expect(stored()).toBeNull()
    fireEvent.pointerUp(mover(), at(400, 300))
    expect(stored()).toEqual({ right: 116, bottom: 216, width: 400, height: 440 })
  })

  test("a cancelled drag is saved too", () => {
    open()
    drag(sizer(), -100, -200, "cancel")
    expect(stored()).toEqual({ right: 116, bottom: 216, width: 300, height: 240 })
  })

  test("a click that does not move saves nothing", () => {
    open()
    fireEvent.pointerDown(mover(), at(500, 500))
    fireEvent.pointerUp(mover(), at(500, 500))
    expect(stored()).toBeNull()
  })

  test("a key step is saved and read back after a remount", () => {
    open()
    fireEvent.keyDown(mover(), { key: "ArrowLeft" })
    expect(stored()).toEqual({ ...DEFAULT_PLACE, right: 32 })
    cleanup()
    open()
    expect(shown()).toEqual([32, 444, 400, 440])
  })

  test("resizing the window saves nothing", () => {
    open()
    vi.stubGlobal("innerWidth", 500)
    act(() => void window.dispatchEvent(new Event("resize")))
    expect(stored()).toBeNull()
  })

  test.each([
    ["not JSON", "{"],
    ["null", "null"],
    ["missing a field", JSON.stringify({ right: 0, bottom: 0, width: 300 })],
    ["holding a non-number", JSON.stringify({ ...DEFAULT_PLACE, right: "0" })],
  ])("a stored value that is %s opens at the first place", (_name, raw) => {
    localStorage.setItem(KEY, raw)
    open()
    expect(shown()).toEqual(START)
  })

  test("blocked storage opens at the first place and still moves", () => {
    const blocked = () => {
      throw new Error("blocked")
    }
    const get = vi.spyOn(Storage.prototype, "getItem").mockImplementation(blocked)
    const set = vi.spyOn(Storage.prototype, "setItem").mockImplementation(blocked)
    open()
    expect(shown()).toEqual(START)
    drag(mover(), -100, -200)
    expect(shown()).toEqual([116, 244, 400, 440])
    expect(get).toHaveBeenCalledWith(KEY)
    expect(set).toHaveBeenCalledWith(KEY, expect.any(String))
  })
})

// jsdom does not move focus on Tab, so this pins what a browser derives the order from.
test("Tab goes from Move to Close, the text and then Resize", async () => {
  open()
  const text = await screen.findByRole("textbox", { name: "Scratchpad" })
  const focusable = [
    ...region().querySelectorAll(
      "a[href], button, input, select, textarea, [contenteditable=true], [tabindex]",
    ),
  ]
  const close = screen.getByRole("button", { name: "Close Scratchpad" })
  expect(focusable).toEqual([mover(), close, text, sizer()])
  expect(focusable.map((el) => el.getAttribute("tabindex"))).toEqual([null, null, null, null])
})

test("a touch in the window never swipes the sidebar", () => {
  open("tablet")
  expect(region().hasAttribute(NO_SIDEBAR_SWIPE_ATTR)).toBe(true)
})
