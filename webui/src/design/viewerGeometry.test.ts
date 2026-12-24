import { expect, test } from "vitest"
import {
  actualScale,
  clampPan,
  clampScale,
  compareFit,
  fitScale,
  fitView,
  recentre,
  toggleView,
  zoomAt,
} from "./viewerGeometry"

const stage = { w: 400, h: 800 }

test("the compare Fit shows the whole pair and never enlarges it", () => {
  expect(compareFit({ w: 800, h: 400 }, stage)).toBe(0.5)
  expect(compareFit({ w: 400, h: 1600 }, stage)).toBe(0.5)
  expect(compareFit({ w: 100, h: 100 }, stage)).toBe(1)
})

test("a new stage size keeps the zoom relative to Fit and the middle point", () => {
  const img = { w: 800, h: 800 }
  const from = { w: 400, h: 400 }
  // Fit is 0.5 here and 0.25 in the narrower stage; the view is at 4x Fit with (300, 500) in the middle.
  const view = { scale: 2, x: 200 - 300 * 2, y: 200 - 500 * 2 }
  const to = { w: 200, h: 400 }
  expect(recentre(view, img, from, to, compareFit)).toEqual({
    scale: 1,
    x: 100 - 300,
    y: 200 - 500,
  })
})

test("Fit shows a wide, a tall-ish and a square image whole", () => {
  expect(fitScale({ w: 800, h: 400 }, stage)).toBe(0.5)
  expect(fitScale({ w: 400, h: 800 }, stage)).toBe(1)
  expect(fitScale({ w: 1000, h: 1000 }, stage)).toBe(0.4)
})

test("an image over twice as tall as wide fits the width and starts at the top", () => {
  const img = { w: 200, h: 1000 }
  expect(fitScale(img, stage)).toBe(2)
  expect(fitView(img, stage)).toEqual({ scale: 2, x: 0, y: 0 })
})

test("a fitted wide image is centred", () => {
  expect(fitView({ w: 800, h: 400 }, stage)).toEqual({ scale: 0.5, x: 0, y: 300 })
})

test("100% is one image pixel per physical pixel", () => {
  expect(actualScale(1)).toBe(1)
  expect(actualScale(2)).toBe(0.5)
})

test("zoom stays between Fit and 400% of physical pixels", () => {
  const img = { w: 800, h: 400 }
  expect(clampScale(0.01, img, stage, 2)).toBe(0.5)
  expect(clampScale(99, img, stage, 2)).toBe(2)
  expect(clampScale(99, img, stage, 1)).toBe(4)
})

test("zooming around a point keeps that point still", () => {
  const img = { w: 1000, h: 1000 }
  const view = fitView(img, stage)
  const next = zoomAt(view, 1, 200, 400, img, stage, 1)
  // The image point under (200, 400) before and after.
  expect((200 - view.x) / view.scale).toBeCloseTo((200 - next.x) / next.scale)
  expect((400 - view.y) / view.scale).toBeCloseTo((400 - next.y) / next.scale)
})

test("pan never leaves a gap, and centres an image smaller than the stage", () => {
  const img = { w: 1000, h: 1000 }
  expect(clampPan({ scale: 1, x: 50, y: -9999 }, img, stage)).toEqual({ scale: 1, x: 0, y: -200 })
  expect(clampPan({ scale: 1, x: -9999, y: 0 }, img, stage)).toEqual({ scale: 1, x: -600, y: 0 })
  expect(clampPan({ scale: 0.2, x: 0, y: 0 }, img, stage)).toEqual({ scale: 0.2, x: 100, y: 300 })
})

test("the toggle goes Fit to 100% and back", () => {
  const img = { w: 1000, h: 1000 }
  const fit = fitView(img, stage)
  const full = toggleView(fit, 200, 400, img, stage, 2)
  expect(full.scale).toBe(0.5)
  expect(toggleView(full, 0, 0, img, stage, 2)).toEqual(fit)
})
