// @vitest-environment node
import { describe, expect, it } from "vitest"
import { fitContent, fitTitle } from "./fit"

/** A slide whose columns are as tall as these shares of the column at the normal size. */
const columns = (...shares: number[]) => ({
  hasPicture: false,
  overflows: (size: number) => shares.some((share) => share * size > 1),
  fills: (size: number) => shares.map((share) => share * size),
})

describe("fitContent", () => {
  it("keeps the normal size of a column that is past 65% and fits", () => {
    expect(fitContent(columns(0.7, 0.2))).toBe(1)
  })

  it("lowers the size in steps until the fullest column fits", () => {
    expect(fitContent(columns(0.5, 1.25))).toBe(0.8)
  })

  it("has no floor", () => {
    expect(fitContent(columns(10))).toBe(0.1)
  })

  it("ends on a slide that never fits", () => {
    expect(fitContent({ ...columns(0.5), overflows: () => true })).toBe(0.02)
  })

  it("grows little content until a column passes 65%", () => {
    expect(fitContent(columns(0.2, 0.55))).toBe(1.2)
  })

  it("grows to 1.4 at most", () => {
    expect(fitContent(columns(0.1))).toBe(1.4)
  })

  it("takes the step back that would overflow", () => {
    // Wraps onto a new line past 1.1.
    const fills = (size: number) => [size > 1.1 ? 1.2 : 0.4]
    expect(fitContent({ hasPicture: false, fills, overflows: (size) => fills(size)[0] > 1 })).toBe(
      1.1,
    )
  })

  it("does not grow a slide with a picture", () => {
    expect(fitContent({ ...columns(0.1), hasPicture: true })).toBe(1)
  })
})

describe("fitTitle", () => {
  it("keeps the normal size of a title that fits", () => {
    expect(fitTitle(() => true)).toBe(1)
  })

  it("lowers a title until it fits", () => {
    expect(fitTitle((size) => size <= 0.5)).toBe(0.5)
  })
})
