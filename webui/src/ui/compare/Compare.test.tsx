import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { renderThemed } from "../render"
import { Compare, type Picture } from "./Compare"

const left: Picture = { label: "Mock", src: "mock.png", w: 400, h: 200 }
const right: Picture = { label: "Built", src: "built.png", w: 200, h: 100 }

const views = ["Side by side", "Slider", "Overlay", "Blink"]

const button = (name: string) => screen.getByRole("button", { name })
const pick = (name: string) => fireEvent.click(button(name))
const pressed = () => views.filter((v) => button(v).getAttribute("aria-pressed") === "true").join()
const shown = () => screen.queryAllByRole("img").map((i) => i.getAttribute("alt"))
const tags = () => screen.queryAllByTestId("compare-tag").map((t) => t.textContent)
const slider = () => screen.getByRole("slider", { name: "Split" })
const clip = () => screen.getByTestId("compare-right-layer").style.clipPath

function open(props: { left?: Picture; right?: Picture | null } = {}) {
  return renderThemed(
    <Compare left={props.left ?? left} right={props.right === undefined ? right : props.right} />,
  )
}

function stubWidth(wide: boolean) {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: query === "(min-width: 640px)" && wide,
    addEventListener: () => {},
    removeEventListener: () => {},
  }))
}

function stubLayout() {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({
    width: 400,
    height: 280,
    left: 100,
    top: 0,
    right: 500,
    bottom: 280,
    x: 100,
    y: 0,
    toJSON: () => ({}),
  })
  // jsdom has no PointerEvent, so the coordinates and pointerId of a fired pointer event would be lost.
  vi.stubGlobal(
    "PointerEvent",
    class extends MouseEvent {
      pointerId: number
      pointerType: string
      constructor(type: string, init: PointerEventInit = {}) {
        super(type, init)
        this.pointerId = init.pointerId ?? 0
        this.pointerType = init.pointerType ?? "mouse"
      }
    },
  )
}

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

test("offers four views and each shows its panes and both tags", () => {
  open()
  expect(screen.getByRole("group", { name: "View" })).toBeTruthy()
  expect(pressed()).toBe("Side by side")
  expect(shown()).toEqual(["Mock", "Built"])
  expect(tags()).toEqual(["Mock", "Built"])

  for (const view of ["Slider", "Overlay"]) {
    pick(view)
    expect(pressed()).toBe(view)
    expect(shown()).toEqual(["Mock", "Built"])
    expect(tags()).toEqual(["Mock", "Built"])
  }
  expect(screen.getByRole("img", { name: "Built" }).style.opacity).toBe("0.5")
  expect(screen.queryByRole("slider")).toBeNull()

  pick("Blink")
  expect(pressed()).toBe("Blink")
  expect(shown()).toEqual(["Mock"])
  expect(tags()).toEqual(["Mock"])
})

test.each([
  [true, "Side by side"],
  [false, "Blink"],
])("at 640px and up %s the first view is %s", (wide, view) => {
  stubWidth(wide)
  open()
  expect(pressed()).toBe(view)
})

test.each(["Side by side", "Slider", "Overlay"])(
  "%s draws both pictures at one scale and enlarges neither",
  (view) => {
    open()
    pick(view)
    const [a, b] = screen.getAllByTestId("compare-shot")
    expect([a.style.width, b.style.width]).toEqual(["100%", "50%"])
    expect([a.style.maxWidth, b.style.maxWidth]).toEqual(["400px", "200px"])
  },
)

test("a tall picture shrinks both by the same factor", () => {
  open({ left: { ...left, h: 496 } })
  const [a, b] = screen.getAllByTestId("compare-shot")
  expect([a.style.maxWidth, b.style.maxWidth]).toEqual(["200px", "100px"])
})

test.each(["Slider", "Overlay"])("%s puts both pictures in boxes of one size", (view) => {
  open()
  pick(view)
  const [a, b] = screen.getAllByTestId("compare-stack")
  expect(a.style.width).toBe("400px")
  expect(b.style.width).toBe("400px")
})

test.each([
  ["Side by side", "center"],
  ["Blink", "center"],
  ["Slider", ""],
  ["Overlay", ""],
])("%s places each picture in the pair's box", (view, placed) => {
  open()
  pick(view)
  for (const box of screen.getAllByTestId("compare-stack")) {
    const { alignItems, justifyContent } = getComputedStyle(box)
    expect([alignItems, justifyContent]).toEqual([placed, placed])
  }
})

test("the grip sits on the divider line", () => {
  open()
  pick("Slider")
  const line = slider().firstElementChild!
  const { display, alignItems, justifyContent } = getComputedStyle(line)
  expect([display, alignItems, justifyContent]).toEqual(["flex", "center", "center"])
  expect(getComputedStyle(line.firstElementChild!).flexShrink).toBe("0")
})

test("change boxes sit on their own picture and Mark changes hides them", () => {
  open({ left: { ...left, marks: [[40, 50, 100, 20]] } })
  const box = screen.getByTestId("change-box")
  expect(screen.getAllByTestId("compare-shot")[0].contains(box)).toBe(true)
  expect([box.style.left, box.style.top, box.style.width, box.style.height]).toEqual([
    "10%",
    "25%",
    "25%",
    "10%",
  ])
  expect(button("Mark changes").getAttribute("aria-pressed")).toBe("true")
  pick("Mark changes")
  expect(screen.queryByTestId("change-box")).toBeNull()
  pick("Mark changes")
  expect(screen.getByTestId("change-box")).toBeTruthy()
})

test("blink alternates every 800ms until it is paused", () => {
  vi.useFakeTimers()
  open()
  pick("Blink")
  const tick = () => act(() => vi.advanceTimersByTime(800))
  act(() => vi.advanceTimersByTime(799))
  expect(tags()).toEqual(["Mock"])
  act(() => vi.advanceTimersByTime(1))
  expect(tags()).toEqual(["Built"])
  expect(shown()).toEqual(["Built"])
  tick()
  expect(tags()).toEqual(["Mock"])
  pick("Pause blink")
  tick()
  expect(tags()).toEqual(["Mock"])
  pick("Play blink")
  tick()
  expect(tags()).toEqual(["Built"])
})

test.each(views)("with no right picture %s shows the left one", (view) => {
  vi.useFakeTimers()
  open({ right: null })
  pick(view)
  act(() => vi.advanceTimersByTime(800))
  expect(shown()).toEqual(["Mock"])
  expect(screen.queryByRole("slider")).toBeNull()
  if (view === "Blink") {
    expect(tags()).toEqual(["Mock"])
    expect(screen.queryByRole("button", { name: "Pause blink" })).toBeNull()
  } else {
    expect(tags()).toEqual(["Mock", "Build"])
    expect(screen.getByText("Did not open")).toBeTruthy()
  }
})

test("the split starts at 50%, moves with the keys and stops at both ends", () => {
  open()
  pick("Slider")
  const value = () => [
    slider().getAttribute("aria-valuenow"),
    slider().getAttribute("aria-valuetext"),
  ]
  expect(value()).toEqual(["50", "50%"])
  expect(slider().getAttribute("aria-valuemin")).toBe("0")
  expect(slider().getAttribute("aria-valuemax")).toBe("100")
  expect(slider().tabIndex).toBe(0)
  expect(clip()).toBe("inset(0 0 0 50%)")

  fireEvent.keyDown(slider(), { key: "ArrowRight" })
  expect(value()).toEqual(["55", "55%"])
  expect(clip()).toBe("inset(0 0 0 55%)")
  fireEvent.keyDown(slider(), { key: "ArrowLeft" })
  fireEvent.keyDown(slider(), { key: "ArrowLeft" })
  expect(value()).toEqual(["45", "45%"])
  fireEvent.keyDown(slider(), { key: "Home" })
  fireEvent.keyDown(slider(), { key: "ArrowLeft" })
  expect(value()).toEqual(["0", "0%"])
  fireEvent.keyDown(slider(), { key: "End" })
  fireEvent.keyDown(slider(), { key: "ArrowRight" })
  expect(value()).toEqual(["100", "100%"])

  pick("Overlay")
  pick("Slider")
  expect(value()).toEqual(["100", "100%"])
})

test.each(["mouse", "touch"])("a %s drag moves the split and stops at both ends", (pointerType) => {
  stubLayout()
  open()
  pick("Slider")
  const drag = (clientX: number) =>
    fireEvent.pointerMove(slider(), { clientX, pointerId: 1, pointerType })

  drag(200)
  expect(slider().getAttribute("aria-valuenow")).toBe("50")
  fireEvent.pointerDown(slider(), { clientX: 300, pointerId: 1, pointerType })
  drag(200)
  expect(slider().getAttribute("aria-valuenow")).toBe("25")
  expect(clip()).toBe("inset(0 0 0 25%)")
  drag(0)
  expect(slider().getAttribute("aria-valuenow")).toBe("0")
  drag(900)
  expect(slider().getAttribute("aria-valuenow")).toBe("100")
  fireEvent.pointerUp(slider(), { clientX: 900, pointerId: 1, pointerType })
  drag(200)
  expect(slider().getAttribute("aria-valuenow")).toBe("100")
  // The browser would scroll the page with a touch drag without this.
  expect(slider().style.touchAction).toBe("none")
})

// jsdom has no layout: a side-by-side pane is 200 CSS px wide and a single one 400, both 280 high.
function stubPanes() {
  stubLayout()
  vi.mocked(HTMLElement.prototype.getBoundingClientRect).mockImplementation(function (
    this: HTMLElement,
  ) {
    const grid = this.closest("[data-mock-part=compare-panes]")
    const width = grid?.querySelectorAll("[data-zoom-pane]").length === 2 ? 200 : 400
    const rect = { width, height: 280, left: 0, top: 0, right: width, bottom: 280, x: 0, y: 0 }
    return { ...rect, toJSON: () => ({}) }
  })
  vi.stubGlobal("devicePixelRatio", 1)
}

const boxes = () =>
  screen.getAllByTestId("compare-stack").map((b) => [b.style.width, b.style.transform])
const widths = () => boxes().map(([w]) => parseFloat(w))
const panes = () => screen.getAllByTestId("compare-pane")
const zoomButtons = () => ["Fit", "Zoom in", "Zoom out"].map(button)

// The measured fit would otherwise shrink the pictures from the size drawn before measuring.
test.each(["Side by side", "Overlay"])("in %s the stage is as tall as the pictures", (view) => {
  open()
  pick(view)
  const stages = [...document.querySelectorAll("[data-zoom-stage]")]
  expect(stages.map((s) => getComputedStyle(s).height)).toEqual(["248px", "248px"])
})

test("at Fit the plain wheel scrolls the page, zoomed it pans, and with Ctrl it zooms", () => {
  stubPanes()
  open()
  const [first] = panes()
  const fit = boxes()
  expect(fireEvent.wheel(first, { deltaY: 50 })).toBe(true)
  expect(boxes()).toEqual(fit)

  expect(fireEvent.wheel(first, { ctrlKey: true, deltaY: -50 })).toBe(false)
  expect(widths()[0]).toBeGreaterThan(200)
  const zoomed = boxes()
  expect(fireEvent.wheel(first, { deltaX: 30, deltaY: 30 })).toBe(false)
  expect(boxes()[0][1]).not.toBe(zoomed[0][1])
  expect(boxes()[1]).toEqual(boxes()[0])

  expect(fireEvent.wheel(first, { ctrlKey: true, deltaY: 100000 })).toBe(false)
  expect(boxes()).toEqual(fit)
  expect(fireEvent.wheel(first, { deltaY: 50 })).toBe(true)
})

test("a trackpad pinch zooms around the point under it", () => {
  stubPanes()
  open()
  const at = (clientX: number) => {
    pick("Fit")
    fireEvent.wheel(panes()[0], { ctrlKey: true, deltaY: -50, clientX, clientY: 140 })
    return boxes()[0][1]
  }
  expect(at(20)).not.toBe(at(180))
})

test("+, − and Fit change both pictures together, are never disabled and keep focus", () => {
  stubPanes()
  open()
  const fit = boxes()
  expect(widths()).toEqual([200, 200])
  const enabled = () => zoomButtons().map((b) => (b as HTMLButtonElement).disabled)
  expect(enabled()).toEqual([false, false, false])

  pick("Zoom out")
  expect(boxes()).toEqual(fit)
  button("Zoom in").focus()
  pick("Zoom in")
  expect(widths()).toEqual([250, 250])
  expect(document.activeElement).toBe(button("Zoom in"))
  pick("Zoom out")
  expect(boxes()).toEqual(fit)
  for (let i = 0; i < 30; i++) pick("Zoom in")
  expect(widths()).toEqual([1600, 1600])
  expect(enabled()).toEqual([false, false, false])
  pick("Fit")
  expect(boxes()).toEqual(fit)
})

test("switching views keeps the zoom level and the point in the middle", () => {
  stubPanes()
  open()
  pick("Zoom in")
  pick("Zoom in")
  fireEvent.wheel(panes()[0], { deltaX: 40, deltaY: 10 })
  const side = boxes()
  // The picture point under the middle of the pane, in picture pixels.
  const middle = (paneWidth: number) => {
    const [width, transform] = boxes()[0]
    const [x, y] = [...transform.matchAll(/(-?[\d.]+)px/g)].map((m) => Number(m[1]))
    const scale = parseFloat(width) / 400
    return [(paneWidth / 2 - x) / scale, (280 / 2 - y) / scale].map(Math.round)
  }
  const point = middle(200)
  // Fit is 0.5 side by side and 1 in a single pane.
  const zoom = widths()[0] / 200

  for (const view of ["Slider", "Overlay", "Blink"]) {
    pick(view)
    expect(widths()[0] / 400).toBeCloseTo(zoom)
    expect(middle(400)[0]).toBe(point[0])
  }
  pick("Side by side")
  expect(boxes()).toEqual(side)
})

test("change boxes move and scale with their picture", () => {
  stubPanes()
  open({ left: { ...left, marks: [[40, 50, 100, 20]] } })
  pick("Zoom in")
  const shot = screen.getAllByTestId("compare-shot")[0]
  expect(shot.contains(screen.getByTestId("change-box"))).toBe(true)
  expect(shot.style.maxWidth).toBe("250px")
})

test("the pane leaves a vertical swipe to the page at Fit only", () => {
  stubPanes()
  open()
  const touch = () => panes().map((p) => p.style.touchAction)
  expect(touch()).toEqual(["pan-y", "pan-y"])
  pick("Zoom in")
  expect(touch()).toEqual(["none", "none"])
  pick("Fit")
  expect(touch()).toEqual(["pan-y", "pan-y"])
})

test("the browser's own pinch is prevented over a pane, and one finger is not", () => {
  stubPanes()
  open()
  const [first] = panes()
  expect(fireEvent.touchStart(first, { touches: [{}] })).toBe(true)
  expect(fireEvent.touchMove(first, { touches: [{}] })).toBe(true)
  expect(fireEvent.touchStart(first, { touches: [{}, {}] })).toBe(false)
  expect(fireEvent.touchMove(first, { touches: [{}, {}] })).toBe(false)
  for (const type of ["gesturestart", "gesturechange"]) {
    expect(fireEvent(first, new Event(type, { bubbles: true, cancelable: true }))).toBe(false)
  }
})

test("a Safari trackpad pinch zooms by its gesture scale", () => {
  stubPanes()
  open()
  const gesture = (type: string, scale: number) =>
    fireEvent(
      panes()[0],
      Object.assign(new Event(type, { bubbles: true, cancelable: true }), {
        scale,
        clientX: 100,
        clientY: 140,
      }),
    )
  gesture("gesturestart", 1)
  gesture("gesturechange", 1.5)
  gesture("gesturechange", 2)
  expect(widths()).toEqual([400, 400])
})

test("two pointers pinch to zoom, and one pointer pans only when zoomed", () => {
  stubPanes()
  open()
  const [first] = panes()
  const fire = (type: "pointerDown" | "pointerMove" | "pointerUp", id: number, x: number) =>
    fireEvent[type](first, { pointerId: id, clientX: x, clientY: 140, pointerType: "touch" })
  const fit = boxes()
  fire("pointerDown", 1, 100)
  fire("pointerMove", 1, 40)
  fire("pointerUp", 1, 40)
  expect(boxes()).toEqual(fit)

  fire("pointerDown", 1, 80)
  fire("pointerDown", 2, 120)
  fire("pointerMove", 2, 160)
  fire("pointerUp", 1, 80)
  fire("pointerUp", 2, 160)
  expect(widths()).toEqual([400, 400])

  const zoomed = boxes()
  fire("pointerDown", 1, 100)
  fire("pointerMove", 1, 70)
  fire("pointerUp", 1, 70)
  expect(boxes()[0][1]).not.toBe(zoomed[0][1])
  expect(boxes()[1]).toEqual(boxes()[0])
})

test("in a zoomed slider view the split moves alone, and a double click on it does not zoom", () => {
  stubPanes()
  open()
  pick("Slider")
  pick("Zoom in")
  const zoomed = boxes()
  fireEvent.pointerDown(slider(), { clientX: 200, pointerId: 1 })
  fireEvent.pointerMove(slider(), { clientX: 100, pointerId: 1 })
  fireEvent.pointerUp(slider(), { clientX: 100, pointerId: 1 })
  expect(slider().getAttribute("aria-valuenow")).toBe("25")
  fireEvent.keyDown(slider(), { key: "ArrowRight" })
  expect(slider().getAttribute("aria-valuenow")).toBe("30")
  fireEvent.doubleClick(slider())
  expect(boxes()).toEqual(zoomed)
  // The split is a place in the pane, so zooming leaves it there.
  pick("Zoom in")
  expect(slider().style.left).toBe("30%")
})
