import { expect, test } from "vitest"
import { shownPlace, type Place, type Size } from "./placement"

const want: Place = { right: 100, bottom: 50, width: 400, height: 440 }
const roomy: Size = { width: 1000, height: 800 }

test.each<[string, Place, Size, Place]>([
  ["keeps a place that fits", want, roomy, want],
  [
    "raises a small size to 280 x 200",
    { ...want, width: 10, height: 10 },
    roomy,
    { ...want, width: 280, height: 200 },
  ],
  [
    "cuts a large size to the area",
    { ...want, width: 5000, height: 5000 },
    roomy,
    { right: 0, bottom: 0, width: 1000, height: 800 },
  ],
  [
    "moves in before it shrinks",
    want,
    { width: 450, height: 460 },
    { right: 50, bottom: 20, width: 400, height: 440 },
  ],
  [
    "shrinks once it has no room to move",
    want,
    { width: 300, height: 250 },
    { right: 0, bottom: 0, width: 300, height: 250 },
  ],
  [
    "fills an area below the smallest size",
    want,
    { width: 200, height: 120 },
    { right: 0, bottom: 0, width: 200, height: 120 },
  ],
])("%s", (_name, wanted, area, shown) => {
  expect(shownPlace(wanted, area)).toEqual(shown)
})

test("goes back when the area grows again", () => {
  expect(shownPlace(want, { width: 300, height: 250 })).not.toEqual(want)
  expect(shownPlace(want, roomy)).toEqual(want)
})
