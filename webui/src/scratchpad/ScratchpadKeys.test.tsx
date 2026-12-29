import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { setScratchpadOpen } from "./openStore"
import { fakeScratchpad, renderShell } from "./Scratchpad.testutil"

afterEach(() => {
  act(() => setScratchpadOpen(false))
  cleanup()
  document.body.innerHTML = ""
  vi.restoreAllMocks()
  sessionStorage.clear()
})

type Machine = "mac" | "ipad" | "linux"

function setup(machine: Machine = "linux") {
  const platform = { mac: "MacIntel", ipad: "iPad", linux: "Linux x86_64" }[machine]
  vi.spyOn(navigator, "platform", "get").mockReturnValue(platform)
  if (machine === "ipad") vi.spyOn(navigator, "userAgent", "get").mockReturnValue("iPad")
  renderShell(fakeScratchpad())
}

const region = () => screen.queryByRole("region", { name: "Scratchpad" })

/** Sends the key and says whether the browser's own action was stopped. */
const press = (init: KeyboardEventInit, target: Element | Window = window) =>
  !fireEvent.keyDown(target, { key: "o", ...init })

function addBody(html: string) {
  const host = document.createElement("div")
  host.innerHTML = html
  document.body.append(host)
  return host
}

describe("the direct key", () => {
  test.each([
    ["mac", { metaKey: true }, { ctrlKey: true }],
    ["ipad", { metaKey: true }, { ctrlKey: true }],
    ["linux", { ctrlKey: true }, { metaKey: true }],
  ] as const)("on %s takes only its own modifier", (machine, own, other) => {
    setup(machine)
    expect(press(other)).toBe(false)
    expect(region()).toBeNull()
    expect(press(own)).toBe(true)
    expect(region()).toBeTruthy()
    expect(press(own)).toBe(true)
    expect(region()).toBeNull()
  })

  test.each([
    ["Shift", { ctrlKey: true, shiftKey: true, key: "O" }],
    ["Alt", { ctrlKey: true, altKey: true }],
    ["both modifiers", { ctrlKey: true, metaKey: true }],
    ["no modifier", {}],
  ])("does nothing with %s", (_, init) => {
    setup()
    expect(press(init)).toBe(false)
    expect(region()).toBeNull()
  })

  test("works from a textarea", () => {
    setup()
    const field = addBody("<textarea></textarea>").querySelector("textarea")!
    expect(press({ ctrlKey: true }, field)).toBe(true)
    expect(region()).toBeTruthy()
  })

  test.each([false, true])("leaves the window alone under a layer, open=%s", (open) => {
    setup()
    if (open) press({ ctrlKey: true })
    fireEvent.keyDown(window, { key: "p", ctrlKey: true })
    expect(screen.getByRole("dialog", { name: "Commands" })).toBeTruthy()
    expect(press({ ctrlKey: true })).toBe(true)
    expect(!!region()).toBe(open)
  })

  test.each([false, true])("leaves the window alone under a confirm, open=%s", (open) => {
    setup()
    if (open) press({ ctrlKey: true })
    addBody('<div role="alertdialog"></div>')
    expect(press({ ctrlKey: true })).toBe(true)
    expect(!!region()).toBe(open)
  })

  test.each([
    ["linux", { ctrlKey: true }, false],
    ["mac", { metaKey: true }, true],
  ] as const)("inside a vi editor on %s", (machine, init, toggles) => {
    setup(machine)
    const field = addBody('<div data-vi-mode="NORMAL"><textarea></textarea></div>').querySelector(
      "textarea",
    )!
    expect(press(init, field)).toBe(true)
    expect(!!region()).toBe(toggles)
  })

  test("toggles nothing behind the rest screen", () => {
    setup()
    const rest = addBody("<div data-rest-screen></div>")
    expect(press({ ctrlKey: true }, rest.firstElementChild!)).toBe(true)
    expect(region()).toBeNull()
  })
})
