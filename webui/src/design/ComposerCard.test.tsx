import { cleanup, screen } from "@testing-library/react"
import { act } from "react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { renderThemed } from "../ui/render"
import { WideContext } from "../useWide"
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
