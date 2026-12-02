import { afterEach, expect, test } from "vitest"
import { installInputModality } from "./inputModality"

afterEach(() => {
  document.documentElement.removeAttribute("data-input")
})

const mode = () => document.documentElement.getAttribute("data-input")

test("marks the root as keyboard after a key press and pointer after a pointer move or press", () => {
  const stop = installInputModality()
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }))
  expect(mode()).toBe("keyboard")
  document.dispatchEvent(new Event("pointermove"))
  expect(mode()).toBe("pointer")
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }))
  document.dispatchEvent(new Event("pointerdown"))
  expect(mode()).toBe("pointer")
  stop()
})

test("the stop function removes the listeners", () => {
  const stop = installInputModality()
  stop()
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }))
  expect(mode()).toBeNull()
})
