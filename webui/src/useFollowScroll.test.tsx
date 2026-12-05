import { cleanup, fireEvent, render, screen } from "@testing-library/react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { useFollowScroll } from "./useFollowScroll"

let clientHeight: number
let top: number
let height: number
let resized: () => void
let observed: Element[]

beforeEach(() => {
  clientHeight = 200
  top = 0
  height = 1000
  resized = () => {}
  observed = []
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(cb: () => void) {
        resized = cb
      }
      observe(el: Element) {
        observed.push(el)
      }
      disconnect() {}
    },
  )
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockImplementation(() => clientHeight)
  vi.spyOn(HTMLElement.prototype, "scrollHeight", "get").mockImplementation(() => height)
  vi.spyOn(HTMLElement.prototype, "scrollTop", "get").mockImplementation(() => top)
  vi.spyOn(HTMLElement.prototype, "scrollTop", "set").mockImplementation((v: number) => {
    top = v
  })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function Follower() {
  const { ref, innerRef, onScroll } = useFollowScroll()
  return (
    <div ref={ref} onScroll={onScroll} data-testid="box">
      <div ref={innerRef} data-testid="inner" />
    </div>
  )
}

const box = () => screen.getByTestId("box")

// What the browser does when the scrollbar thumb or the content moves scrollTop.
function scrollTo(v: number) {
  top = v
  fireEvent.scroll(box())
}

// The reader scrolls up with the wheel: input first, then the scroll event it causes.
function readerScrollsTo(v: number) {
  fireEvent.wheel(box(), { deltaY: -100 })
  scrollTo(v)
}

function resize(v: number) {
  height = v
  resized()
}

test("pins at mount and watches both boxes", () => {
  render(<Follower />)
  expect(top).toBe(1000)
  expect(observed).toEqual([screen.getByTestId("inner"), box()])
})

test("pins at mount with no ResizeObserver", () => {
  vi.stubGlobal("ResizeObserver", undefined)
  render(<Follower />)
  expect(top).toBe(1000)
})

test("follows content that grows", () => {
  render(<Follower />)
  resize(1400)
  expect(top).toBe(1400)
})

test("a late scroll event from its own pin does not stop following", () => {
  render(<Follower />)
  height = 1400
  fireEvent.scroll(box())
  resize(1400)
  expect(top).toBe(1400)
})

test("stops following after the reader scrolls up with the wheel", () => {
  render(<Follower />)
  readerScrollsTo(100)
  resize(1400)
  expect(top).toBe(100)
})

test("stops following after the reader drags the scrollbar up", () => {
  render(<Follower />)
  fireEvent.pointerDown(box())
  scrollTo(500)
  scrollTo(100)
  fireEvent.pointerUp(window)
  resize(1400)
  expect(top).toBe(100)
})

test("stops following after the reader drags a finger down the screen", () => {
  render(<Follower />)
  fireEvent.touchStart(box(), { touches: [{ clientY: 100 }] })
  fireEvent.touchMove(box(), { touches: [{ clientY: 160 }] })
  scrollTo(100)
  resize(1400)
  expect(top).toBe(100)
})

test("stops following after the reader presses an up key", () => {
  render(<Follower />)
  fireEvent.keyDown(box(), { key: "PageUp" })
  scrollTo(100)
  resize(1400)
  expect(top).toBe(100)
})

test("keeps following when shrinking content moves the scroll up", () => {
  render(<Follower />)
  height = 600
  scrollTo(600 - 200 - 100)
  resize(900)
  expect(top).toBe(900)
})

// The Working card under the chat shrinks, so the box grows and the browser clamps scrollTop upward. A
// message lands before the scroll event is delivered: the gap is now more than 80px.
test("keeps following when the box grows and a message lands before the clamp's scroll event", () => {
  render(<Follower />)
  clientHeight = 430
  top = 1000 - 430
  height = 1300
  fireEvent.scroll(box())
  expect(top).toBe(1300)
  resize(1300)
  expect(top).toBe(1300)
})

// The box grows then returns to its old size within one frame, so the ResizeObserver sees no change.
test("takes the bottom back when a clamp's scroll event finds the box at its old size", () => {
  render(<Follower />)
  top = 1000 - 430
  fireEvent.scroll(box())
  expect(top).toBe(1000)
})

// The box grows, the browser clamps scrollTop (a scroll event with the gap at 0), and the box shrinks back
// before the frame ends: the ResizeObserver sees the old size again and reports nothing.
test("takes the bottom back when the box returns to its old size after a clamp", () => {
  vi.useFakeTimers({ toFake: ["requestAnimationFrame", "cancelAnimationFrame"] })
  render(<Follower />)
  clientHeight = 430
  top = 1000 - 430
  fireEvent.scroll(box())
  expect(top).toBe(570)
  clientHeight = 200
  vi.advanceTimersToNextFrame()
  expect(top).toBe(1000)
  vi.useRealTimers()
})

test("follows again once the reader is less than 80px from the bottom", () => {
  render(<Follower />)
  readerScrollsTo(100)
  scrollTo(1000 - 200 - 80)
  resize(1000)
  expect(top).toBe(720)
  scrollTo(1000 - 200 - 79)
  resize(1400)
  expect(top).toBe(1400)
})
