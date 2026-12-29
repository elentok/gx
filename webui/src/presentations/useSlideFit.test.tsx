import { ChakraProvider } from "@chakra-ui/react"
import { render, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { PresentationPart } from "../generated/presentationlist"
import { system } from "../ui/theme"
import * as fonts from "./fonts"
import { Slide } from "./Slide"

const columnHeight = 500

/** A box of this height ends at the column's bottom when --k is 0.8. */
const contentHeight = (k: number) => 625 * k

interface Layout {
  scrollHeight: (k: number) => number
  partHeight: (k: number) => number
  childHeight: (k: number) => number
}

const stubbed = [
  "clientHeight",
  "scrollHeight",
  "offsetTop",
  "offsetHeight",
  "clientWidth",
  "scrollWidth",
] as const

const isColumn = (e: Element | null) => e?.getAttribute("data-testid") === "slide-column"

/** The --k set on the slide root above `element`. */
function kAt(element: HTMLElement) {
  for (let e: HTMLElement | null = element; e; e = e.parentElement) {
    const k = e.style.getPropertyValue("--k")
    if (k) return Number(k)
  }
  return 1
}

/** jsdom has no layout: every box starts at the top of its column. */
function stubLayout({ scrollHeight, partHeight, childHeight }: Layout) {
  const getters: Record<(typeof stubbed)[number], (e: HTMLElement) => number> = {
    clientHeight: (e) => (isColumn(e) ? columnHeight : 0),
    scrollHeight: (e) => (isColumn(e) ? scrollHeight(kAt(e)) : 0),
    offsetTop: () => 0,
    offsetHeight: (e) => {
      if (isColumn(e.parentElement)) return partHeight(kAt(e))
      if (isColumn(e.parentElement?.parentElement ?? null)) return childHeight(kAt(e))
      return 0
    },
    clientWidth: () => 0,
    scrollWidth: () => 0,
  }
  for (const name of stubbed) {
    Object.defineProperty(HTMLElement.prototype, name, {
      configurable: true,
      get(this: HTMLElement) {
        return getters[name](this)
      },
    })
  }
}

/** Draws a one-column slide and returns the --k it set. */
function fittedK(part: PresentationPart) {
  render(
    <ChakraProvider value={system}>
      <Slide
        slide={{ id: "s1", layout: "content", title: "Questions", columns: [[part]] }}
        presentationTitle="How gx builds"
        number={2}
        total={11}
        imageUrl={(src) => src}
      />
    </ChakraProvider>,
  )
  const root = screen.getByRole("contentinfo").parentElement as HTMLElement
  return root.style.getPropertyValue("--k")
}

beforeEach(() => {
  vi.spyOn(fonts, "loadSlideFonts").mockResolvedValue()
})

afterEach(() => {
  // HTMLElement.prototype has none of these itself, so deleting uncovers the originals.
  for (const name of stubbed) Reflect.deleteProperty(HTMLElement.prototype, name)
  vi.restoreAllMocks()
})

describe("fitting a slide's content", () => {
  it("keeps the size at which the boxes fit, although the column scrolls 3px further", () => {
    stubLayout({
      scrollHeight: (k) => contentHeight(k) + 3,
      partHeight: contentHeight,
      childHeight: contentHeight,
    })

    expect(fittedK({ id: "p1", type: "list", items: ["one", "two"] })).toBe("0.8")
  })

  it("shrinks when a part's child ends below the column while the part itself fits", () => {
    stubLayout({
      scrollHeight: () => columnHeight,
      partHeight: () => 400,
      childHeight: contentHeight,
    })

    expect(fittedK({ id: "p1", type: "text", lead: "First this" })).toBe("0.8")
  })
})
