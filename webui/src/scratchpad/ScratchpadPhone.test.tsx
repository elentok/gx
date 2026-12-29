import { EditorView } from "@codemirror/view"
import { getCM, Vim } from "@replit/codemirror-vim"
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { setViMode } from "../vimode"
import { setScratchpadOpen } from "./openStore"
import { fakeScratchpad, renderShell } from "./Scratchpad.testutil"

afterEach(() => {
  act(() => setScratchpadOpen(false))
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  sessionStorage.clear()
  localStorage.clear()
})

const NOTE = "a saved note"

/** Answers matchMedia as a browser `px` wide would, and returns a function that resizes it. */
function stubViewport(px: number) {
  let width = px
  const listeners = new Set<() => void>()
  vi.stubGlobal("matchMedia", (query: string) => {
    const [, min, unit] = /min-width: (\d+)(em|px)/.exec(query) ?? []
    return {
      get matches() {
        return width >= Number(min) * (unit === "em" ? 16 : 1)
      },
      addEventListener: (_: string, on: () => void) => listeners.add(on),
      removeEventListener: (_: string, on: () => void) => listeners.delete(on),
    }
  })
  return (next: number) =>
    act(() => {
      width = next
      for (const on of listeners) on()
    })
}

const dialog = () => screen.queryByRole("dialog", { name: "Scratchpad" })
const region = () => screen.queryByRole("region", { name: "Scratchpad" })
const textbox = () => screen.findByRole<HTMLTextAreaElement>("textbox", { name: "Scratchpad" })
const button = (name: string) => screen.queryByRole("button", { name })
const open = () => act(() => setScratchpadOpen(true))
const directKey = () => fireEvent.keyDown(document.activeElement!, { key: "o", ctrlKey: true })

function setup({ px = 390, snapshot = {} } = {}) {
  const resize = stubViewport(px)
  vi.spyOn(navigator, "platform", "get").mockReturnValue("Linux x86_64")
  const router = renderShell(fakeScratchpad(NOTE), px < 640 ? "phone" : "desktop", snapshot)
  return { resize, router }
}

describe("on a phone", () => {
  test("is a modal dialog with no move or resize control", async () => {
    setup()
    open()
    await textbox()
    expect(dialog()?.getAttribute("aria-modal")).toBe("true")
    expect(region()).toBeNull()
    expect(button("Close Scratchpad")).toBeTruthy()
    expect(button("Move Scratchpad")).toBeNull()
    expect(button("Resize Scratchpad")).toBeNull()
  })

  test("keeps Tab inside", async () => {
    setup()
    open()
    const field = await textbox()
    const close = button("Close Scratchpad")!
    field.focus()
    fireEvent.keyDown(field, { key: "Tab" })
    expect(document.activeElement).toBe(close)
    fireEvent.keyDown(close, { key: "Tab", shiftKey: true })
    expect(document.activeElement).toBe(field)
  })

  test("covers the visual viewport, above the on-screen keyboard", async () => {
    const viewport = Object.assign(new EventTarget(), { offsetTop: 0, height: 800 })
    vi.stubGlobal("visualViewport", viewport)
    setup()
    open()
    await textbox()
    const box = () => getComputedStyle(dialog()!.parentElement!)
    expect(box().height).toBe("800px")
    act(() => {
      Object.assign(viewport, { offsetTop: 40, height: 450 })
      viewport.dispatchEvent(new Event("resize"))
    })
    expect([box().top, box().height]).toEqual(["40px", "450px"])
  })

  test.each([
    ["the close button", () => fireEvent.click(button("Close Scratchpad")!)],
    ["the direct key", directKey],
  ])("closes by %s", async (_, close) => {
    setup()
    open()
    ;(await textbox()).focus()
    close()
    expect(dialog()).toBeNull()
  })

  test("closes by ZZ", async () => {
    setup()
    act(() => setViMode(true))
    open()
    const content = await vi.waitFor(() => {
      const found = dialog()?.querySelector<HTMLElement>(".cm-content")
      expect(found, "the vi editor").toBeTruthy()
      return found!
    })
    const cm = getCM(EditorView.findFromDOM(content)!)!
    act(() => {
      for (const key of ["<Esc>", "Z", "Z"]) Vim.handleKey(cm, key, "user")
    })
    expect(dialog()).toBeNull()
    act(() => setViMode(false))
  })

  test("stays open on Escape and on Leader then n", async () => {
    setup({ snapshot: { leader_key: "ctrl+e" } })
    open()
    const field = await textbox()
    fireEvent.keyDown(field, { key: "Escape" })
    expect(dialog()).toBeTruthy()
    fireEvent.keyDown(dialog()!, { key: "e", code: "KeyE", ctrlKey: true })
    fireEvent.keyDown(dialog()!, { key: "n", code: "KeyN" })
    expect(dialog()).toBeTruthy()
  })

  test("closes on a path change, unlike a wide window, and keeps the text", async () => {
    const { router, resize } = setup({ px: 800 })
    open()
    fireEvent.change(await textbox(), { target: { value: "typed here" } })
    await act(() => router.navigate("/other"))
    expect(region()).toBeTruthy()
    resize(390)
    await act(() => router.navigate("/"))
    expect(dialog()).toBeNull()
    open()
    expect((await textbox()).value).toBe("typed here")
  })

  test("stays open after a reload", async () => {
    sessionStorage.setItem("gx.scratchpad.open", "1")
    setup()
    await textbox()
    expect(dialog()).toBeTruthy()
  })
})

describe("crossing 640px while open", () => {
  test.each([
    [390, 800],
    [800, 390],
  ])("from %ipx to %ipx keeps the typed text", async (from, to) => {
    const { resize } = setup({ px: from })
    open()
    fireEvent.change(await textbox(), { target: { value: "typed here" } })
    resize(to)
    expect((await textbox()).value).toBe("typed here")
    expect(!!dialog()).toBe(to < 640)
    expect(!!region()).toBe(to >= 640)
  })
})
