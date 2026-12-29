import { cleanup, screen } from "@testing-library/react"
import { act } from "react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { renderThemed } from "../../ui/render"
import { WideContext } from "../../useWide"
import { ComposerCard } from "./ComposerCard"

let resized: () => void
let observed: Element[]
let left: number

beforeEach(() => {
  resized = () => {}
  observed = []
  left = 16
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
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(
    () => ({ left, right: left + 100 }) as DOMRect,
  )
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function strip() {
  return screen.getByRole("form", { name: "Composer" }).parentElement as HTMLElement
}

const columnOverCard = () =>
  screen.getByRole("form", { name: "Composer" }).previousElementSibling as HTMLElement

test.each([
  ["no above", undefined],
  [
    "only false values above",
    <>
      {false}
      {null}
    </>,
  ],
])("the column over the card is hidden with %s and shown with a child", (_, above) => {
  renderThemed(
    <ComposerCard rootRef={() => {}} above={above}>
      x
    </ComposerCard>,
  )
  expect(columnOverCard()).not.toBeNull()
  expect(getComputedStyle(columnOverCard()).display).toBe("none")
  cleanup()
  renderThemed(
    <ComposerCard rootRef={() => {}} above={<span>strip</span>}>
      x
    </ComposerCard>,
  )
  expect(getComputedStyle(columnOverCard()).display).toBe("flex")
})

test("on a phone the strip follows its container with no window resize", () => {
  renderThemed(
    <WideContext.Provider value={false}>
      <div>
        <ComposerCard rootRef={() => {}}>x</ComposerCard>
      </div>
    </WideContext.Provider>,
  )
  expect(observed).toHaveLength(1)
  expect(getComputedStyle(strip()).marginLeft).toBe("-16px")
  left = 48
  act(() => resized())
  expect(getComputedStyle(strip()).marginLeft).toBe("-48px")
})

test("on a phone the strip stops at a scrolling column, which would cut off its edges", () => {
  renderThemed(
    <WideContext.Provider value={false}>
      <div style={{ overflowX: "auto", overflowY: "auto" }}>
        <div>
          <ComposerCard rootRef={() => {}}>x</ComposerCard>
        </div>
      </div>
    </WideContext.Provider>,
  )
  const s = getComputedStyle(strip())
  // The column and the parent share the mocked 16px gutter, so nothing is left to widen.
  expect(s.marginLeft).toBe("0px")
  expect(s.paddingInlineStart).toContain("- 16px")
})

test("on a phone the strip's width cap grows with its negative margins, so no gutter is left on the right", () => {
  renderThemed(
    <WideContext.Provider value={false}>
      <div>
        <ComposerCard rootRef={() => {}}>x</ComposerCard>
      </div>
    </WideContext.Provider>,
  )
  const s = getComputedStyle(strip())
  expect(s.marginLeft).toBe("-16px")
  // The mocked box ends 116px left of the window edge, so the margins add 16 - 116.
  expect(s.maxWidth).toBe("calc(100% + -100px)")
})
