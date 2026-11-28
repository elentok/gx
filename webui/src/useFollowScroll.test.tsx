import { cleanup, fireEvent, render, screen } from "@testing-library/react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { useFollowScroll } from "./useFollowScroll"

const CLIENT_HEIGHT = 200

let top: number
let height: number
let resized: () => void
let observed: Element[]

beforeEach(() => {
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
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(CLIENT_HEIGHT)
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

function scrollTo(v: number) {
  top = v
  fireEvent.scroll(screen.getByTestId("box"))
}

function resize(v: number) {
  height = v
  resized()
}

test("pins at mount and watches both boxes", () => {
  render(<Follower />)
  expect(top).toBe(1000)
  expect(observed).toEqual([screen.getByTestId("inner"), screen.getByTestId("box")])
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
  fireEvent.scroll(screen.getByTestId("box"))
  resize(1400)
  expect(top).toBe(1400)
})

test("stops following after the reader scrolls up", () => {
  render(<Follower />)
  scrollTo(100)
  resize(1400)
  expect(top).toBe(100)
})

test("keeps following when shrinking content moves the scroll up", () => {
  render(<Follower />)
  height = 600
  scrollTo(600 - CLIENT_HEIGHT - 100)
  resize(900)
  expect(top).toBe(900)
})

test("follows again once the reader is less than 80px from the bottom", () => {
  render(<Follower />)
  scrollTo(100)
  scrollTo(1000 - CLIENT_HEIGHT - 80)
  resize(1000)
  expect(top).toBe(720)
  scrollTo(1000 - CLIENT_HEIGHT - 79)
  resize(1400)
  expect(top).toBe(1400)
})
