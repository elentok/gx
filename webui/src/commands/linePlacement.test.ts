// @vitest-environment node
import { describe, expect, it } from "vitest"
import { linePlacement } from "./linePlacement"

// A card of `height` px with a 20px typed line at `top`; the text area covers the whole card.
const at = (height: number, top: number) =>
  linePlacement({ height }, { top, bottom: top + 20 }, { top: 0, bottom: height })

describe("linePlacement", () => {
  it("stays below with 220px under the line, even with more room above", () => {
    expect(at(600, 360)).toEqual({ side: "below", offset: 386, maxH: 214, listMaxH: 214 })
  })

  it("goes above with under 220px below and more room above", () => {
    expect(at(600, 361)).toEqual({ side: "above", offset: 245, maxH: 355, listMaxH: 280 })
  })

  it.each([
    ["equal to", 100],
    ["smaller than", 90],
  ])("stays below when the room above is %s the room below", (_, top) => {
    expect(at(220, top)).toMatchObject({ side: "below" })
  })

  it("caps the list at 280px", () => {
    expect(at(600, 0)).toEqual({ side: "below", offset: 26, maxH: 574, listMaxH: 280 })
  })

  it("gives a short side all it has, with no floor", () => {
    expect(at(60, 20)).toEqual({ side: "below", offset: 46, maxH: 14, listMaxH: 14 })
  })

  it.each([
    ["above", { top: 20, bottom: 40 }],
    ["below", { top: 300, bottom: 320 }],
  ])("is hidden with the line %s the text area", (_, line) => {
    expect(linePlacement({ height: 600 }, line, { top: 40, bottom: 300 })).toBe("hidden")
  })

  it.each([
    ["top", { top: 30, bottom: 50 }],
    ["bottom", { top: 290, bottom: 310 }],
  ])("shows a line partly visible at the %s of the text area", (_, line) => {
    expect(linePlacement({ height: 600 }, line, { top: 40, bottom: 300 })).not.toBe("hidden")
  })

  it.each([
    ["zero", 32, { top: 6, bottom: 26 }],
    ["negative", 40, { top: 4, bottom: 38 }],
  ])("is hidden with %s room", (_, height, line) => {
    expect(linePlacement({ height }, line, { top: 0, bottom: height })).toBe("hidden")
  })
})
