import { cleanup, fireEvent, render, screen } from "@testing-library/react"
import type { ReactNode } from "react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import { useFollowScroll } from "./useFollowScroll"

const CLIENT_HEIGHT = 200

let clientHeight: number
let top: number
let height: number
let resized: () => void
let observed: Element[]

beforeEach(() => {
  clientHeight = CLIENT_HEIGHT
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
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

let resizeInPlace: ReturnType<typeof useFollowScroll>["resizeInPlace"]

function Follower({
  tabIndex,
  onFollow,
  children,
}: {
  tabIndex?: number
  onFollow?: (following: boolean) => void
  children?: ReactNode
}) {
  const scroll = useFollowScroll(onFollow)
  const { ref, innerRef, onScroll } = scroll
  resizeInPlace = scroll.resizeInPlace
  return (
    <div ref={ref} onScroll={onScroll} tabIndex={tabIndex} data-testid="box">
      <div ref={innerRef} data-testid="inner">
        {children}
      </div>
    </div>
  )
}

const box = () => screen.getByTestId("box")
const inner = () => screen.getByTestId("inner")

function scrollTo(v: number) {
  top = v
  fireEvent.scroll(box())
}

function resize(v: number) {
  height = v
  resized()
}

const wheelUp = () => fireEvent.wheel(box(), { deltaY: -100 })
const press = (key: string, shiftKey = false) => fireEvent.keyDown(box(), { key, shiftKey })
const finger = (clientY: number) => ({ touches: [{ clientY }] })

/** The box stayed where the reader put it, or went back to the newest line. */
function follows(at: number) {
  resize(1400)
  return top === 1400 ? true : top === at ? false : undefined
}

test("pins at mount and watches both boxes", () => {
  render(<Follower />)
  expect(top).toBe(1000)
  expect(observed).toEqual([inner(), box()])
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
  expect(follows(1000)).toBe(true)
})

test.each<[string, () => void]>([
  ["a wheel up", () => wheelUp()],
  ["ArrowUp", () => press("ArrowUp")],
  ["PageUp", () => press("PageUp")],
  ["Home", () => press("Home")],
  ["Shift+Space", () => press(" ", true)],
  ["the scroll bar held", () => fireEvent.pointerDown(box())],
  [
    "a finger that moved up",
    () => {
      fireEvent.touchStart(box(), finger(100))
      fireEvent.touchMove(box(), finger(50))
    },
  ],
  [
    "a finger that moved down",
    () => {
      fireEvent.touchStart(box(), finger(50))
      fireEvent.touchMove(box(), finger(100))
    },
  ],
])("stops following on a scroll up after %s", (_name, input) => {
  render(<Follower />)
  input()
  scrollTo(100)
  expect(follows(100)).toBe(false)
})

test.each<[string, () => void]>([
  ["no input", () => {}],
  ["a wheel down", () => fireEvent.wheel(box(), { deltaY: 100 })],
  ["a pinch zoom", () => fireEvent.wheel(box(), { deltaY: -100, ctrlKey: true })],
  ["Space without Shift", () => press(" ")],
  ["a press on a child", () => fireEvent.pointerDown(inner())],
  [
    "a released scroll bar",
    () => {
      fireEvent.pointerDown(box())
      fireEvent.pointerUp(window)
    },
  ],
  [
    "a cancelled scroll bar press",
    () => {
      fireEvent.pointerDown(box())
      fireEvent.pointerCancel(window)
    },
  ],
  ["a touch that did not move", () => fireEvent.touchStart(box(), finger(100))],
  [
    "a lifted finger",
    () => {
      fireEvent.touchStart(box(), finger(100))
      fireEvent.touchMove(box(), finger(50))
      fireEvent.touchEnd(box())
    },
  ],
  [
    "a cancelled touch",
    () => {
      fireEvent.touchStart(box(), finger(100))
      fireEvent.touchMove(box(), finger(50))
      fireEvent.touchCancel(box())
    },
  ],
])("keeps following on a scroll up after %s", (_name, input) => {
  render(<Follower />)
  input()
  scrollTo(100)
  expect(follows(100)).toBe(true)
})

test.each<[string, () => void]>([
  ["a wheel up", () => wheelUp()],
  ["ArrowUp", () => press("ArrowUp")],
])("keeps following after %s on a box already at its top", (_name, input) => {
  height = CLIENT_HEIGHT
  render(<Follower />)
  top = 0
  input()
  expect(follows(0)).toBe(true)
})

test("a small scroll up stays put through further scroll events and a size change", () => {
  render(<Follower />)
  scrollTo(800)
  wheelUp()
  scrollTo(780)
  scrollTo(760)
  expect(follows(760)).toBe(false)
})

test("follows again on a scroll down that ends less than 80px from the bottom", () => {
  render(<Follower />)
  wheelUp()
  scrollTo(100)
  scrollTo(1000 - CLIENT_HEIGHT - 80)
  resize(1000)
  expect(top).toBe(720)
  scrollTo(1000 - CLIENT_HEIGHT - 79)
  expect(follows(721)).toBe(true)
})

test("the box grows and a message lands before the scroll event", () => {
  render(<Follower />)
  clientHeight = 430
  top = 570
  height = 1300
  fireEvent.scroll(box())
  expect(top).toBe(1300)
})

test("a scroll event finds the box at its old size with a gap", () => {
  render(<Follower />)
  scrollTo(570)
  expect(top).toBe(1000)
})

test("the box returns to its old size after the browser moved the scroll position", () => {
  vi.useFakeTimers({ toFake: ["requestAnimationFrame", "cancelAnimationFrame"] })
  render(<Follower />)
  clientHeight = 430
  scrollTo(570)
  expect(top).toBe(570)
  clientHeight = CLIENT_HEIGHT
  vi.advanceTimersToNextFrame()
  expect(top).toBe(1000)
})

test.each([
  [1, true],
  [2, false],
])("after a wheel up, a size change leaving a %ipx gap follows again: %s", (gap, again) => {
  const onFollow = vi.fn()
  render(<Follower onFollow={onFollow} />)
  wheelUp()
  scrollTo(100)
  expect(onFollow.mock.calls).toEqual([[false]])
  top = height - CLIENT_HEIGHT - gap
  resized()
  expect(onFollow.mock.calls).toEqual(again ? [[false], [true]] : [[false]])
  expect(follows(1000 - CLIENT_HEIGHT - gap)).toBe(again)
})

test("a size change between an upward wheel and its scroll leaves following off", () => {
  render(<Follower />)
  top = 800
  wheelUp()
  resized()
  expect(top).toBe(800)
  scrollTo(700)
  expect(follows(700)).toBe(false)
})

test("a wheel that scrolls nothing does not block following again for good", () => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
  render(<Follower />)
  top = 800
  wheelUp()
  vi.advanceTimersByTime(1000)
  resized()
  expect(follows(1000)).toBe(true)
})

test("content that grows after a wheel that scrolls nothing is still followed", () => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
  render(<Follower />)
  top = 800
  wheelUp()
  resize(1400)
  vi.advanceTimersByTime(1000)
  expect(top).toBe(1400)
})

test("takes the box out of the Tab order but lets it take focus", () => {
  render(<Follower />)
  expect(box().getAttribute("tabindex")).toBe("-1")
})

test("keeps a Tab stop the caller made", () => {
  render(<Follower tabIndex={0} />)
  expect(box().getAttribute("tabindex")).toBe("0")
})

describe("a size change applied in place", () => {
  const GROWTH = 156
  let pictureAt: number
  let pictureHeight: number

  beforeEach(() => {
    pictureHeight = 200
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (
      this: HTMLElement,
    ) {
      const rect = (y: number, h: number) => new DOMRect(0, y, 100, h)
      if (this === box()) return rect(0, clientHeight)
      if (this === inner()) return rect(-top, height)
      if (this.dataset.testid === "picture") return rect(pictureAt - top, pictureHeight)
      // Far enough down to start inside the view in each case that needs a reading line.
      return rect(pictureAt + pictureHeight + 400 - top, 20)
    })
  })

  function draw(at: number) {
    pictureAt = at
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
    render(
      <Follower>
        <div data-testid="picture" />
        <div />
      </Follower>,
    )
  }

  /** The reader scrolls up to 500 and lets go. */
  function read() {
    wheelUp()
    scrollTo(500)
    vi.advanceTimersByTime(200)
  }

  function grow(anchored = false) {
    resizeInPlace(screen.getByTestId("picture"), () => {
      pictureHeight += GROWTH
      height += GROWTH
      if (anchored) top += GROWTH
    })
  }

  test("keeps a following reader at the newest line, at once", () => {
    draw(300)
    grow()
    expect(top).toBe(1000 + GROWTH)
  })

  test.each([
    ["no browser anchoring", false],
    ["browser anchoring", true],
  ])("above the view, moves the reading line's scrollTop once with %s", (_name, anchored) => {
    draw(300)
    read()
    grow(anchored)
    expect([pictureHeight, top]).toEqual([200 + GROWTH, 500 + GROWTH])
    fireEvent.scroll(box())
    expect(follows(500 + GROWTH)).toBe(false)
  })

  test("does not take its own correction for the reader coming back to the bottom", () => {
    draw(300)
    wheelUp()
    scrollTo(750)
    vi.advanceTimersByTime(200)
    grow()
    fireEvent.scroll(box())
    expect(top).toBe(750 + GROWTH)
    expect(follows(750 + GROWTH)).toBe(false)
  })

  test.each([
    ["inside", 550],
    ["below", 900],
  ])("%s the view, applies at once with no scroll write", (_name, at) => {
    draw(at)
    wheelUp()
    scrollTo(500)
    grow()
    expect([pictureHeight, top]).toEqual([200 + GROWTH, 500])
  })

  test.each<[string, () => void, () => void]>([
    ["the chat scrolls", () => scrollTo(450), () => {}],
    [
      "a finger is down",
      () => fireEvent.touchStart(box(), finger(100)),
      () => fireEvent.touchEnd(box()),
    ],
    [
      "the scroll bar is held",
      () => fireEvent.pointerDown(box()),
      () => fireEvent.pointerUp(window),
    ],
    ["an upward wheel waits for its scroll", () => wheelUp(), () => {}],
  ])("above the view, waits while %s", (_name, start, stop) => {
    draw(100)
    read()
    start()
    const at = top
    vi.advanceTimersByTime(199)
    grow()
    expect([pictureHeight, top]).toEqual([200, at])
    stop()
    vi.advanceTimersByTime(200)
    expect([pictureHeight, top]).toEqual([200 + GROWTH, at + GROWTH])
  })

  test("applies held changes of one element in order when it comes into the view", () => {
    draw(100)
    wheelUp()
    scrollTo(500)
    const applied: string[] = []
    const picture = screen.getByTestId("picture")
    resizeInPlace(picture, () => applied.push("first"))
    pictureAt = 600
    resizeInPlace(picture, () => applied.push("second"))
    expect(applied).toEqual(["first", "second"])
    vi.advanceTimersByTime(200)
    expect(applied).toEqual(["first", "second"])
  })
})
