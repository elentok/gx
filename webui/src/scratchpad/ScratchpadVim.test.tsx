import { EditorView } from "@codemirror/view"
import { getCM, Vim } from "@replit/codemirror-vim"
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import { session } from "../agents/agentsTestKit"
import { closeModelPicker, openModelPicker } from "../shell/modelPickerOpen"
import { setViMode } from "../vimode"
import { setScratchpadOpen } from "./openStore"
import { fakeScratchpad, renderShell } from "./Scratchpad.testutil"

beforeEach(() => setViMode(true))

afterEach(() => {
  act(() => setScratchpadOpen(false))
  cleanup()
  sessionStorage.clear()
  localStorage.clear()
})

const NOTE = "a saved note"
const button = () => screen.getByRole("button", { name: "Scratchpad" })
const region = () => screen.queryByRole("region", { name: "Scratchpad" })
const tag = () => screen.queryByTestId("vi-mode-text")

function setup({ coarse }: { coarse?: boolean } = {}) {
  const client = fakeScratchpad(NOTE)
  renderShell(client, "desktop", {}, coarse)
  return client
}

function openByButton() {
  button().focus()
  fireEvent.click(button())
}

/** The vi editor, once its lazy chunk has mounted. */
async function editor() {
  const content = await vi.waitFor(() => {
    const found = region()?.querySelector<HTMLElement>(".cm-content")
    expect(found, "the vi editor").toBeTruthy()
    return found!
  })
  const view = EditorView.findFromDOM(content)!
  const keys = (...all: string[]) =>
    act(() => {
      for (const k of all) Vim.handleKey(getCM(view)!, k, "user")
    })
  return { content, view, keys, text: () => view.state.doc.toString() }
}

function expectFocusAtEnd({ content, view }: Awaited<ReturnType<typeof editor>>) {
  expect(document.activeElement).toBe(content)
  expect(view.state.selection.main.head).toBe(NOTE.length)
}

describe("the vi editor", () => {
  // First in the file, so the lazy editor arrives after the window here and is loaded on reopening.
  test("takes focus with the caret at the end, on a first and a later opening", async () => {
    setup()
    openByButton()
    const first = await editor()
    expect(first.text()).toBe(NOTE)
    expectFocusAtEnd(first)

    act(() => setScratchpadOpen(false))
    openByButton()
    expectFocusAtEnd(await editor())
  })

  test("shows on a touch device and leaves focus on the window", async () => {
    setup({ coarse: true })
    openByButton()
    expect((await editor()).text()).toBe(NOTE)
    expect(document.activeElement).toBe(region())
  })

  test("takes no focus after a reload", async () => {
    sessionStorage.setItem("gx.scratchpad.open", "1")
    setup()
    await editor()
    expect(document.activeElement).toBe(document.body)
  })

  test("keeps typed text when Vi mode is switched off and on", async () => {
    setup()
    openByButton()
    const first = await editor()
    act(() => first.view.dispatch({ changes: { from: NOTE.length, insert: " one" } }))

    act(() => setViMode(false))
    const box = screen.getByRole<HTMLTextAreaElement>("textbox", { name: "Scratchpad" })
    expect(box.value).toBe(`${NOTE} one`)
    fireEvent.change(box, { target: { value: `${NOTE} one two` } })

    act(() => setViMode(true))
    expect((await editor()).text()).toBe(`${NOTE} one two`)
  })

  test("closes on ZZ in normal mode and saves the edit", async () => {
    const client = setup()
    openByButton()
    const { view, keys } = await editor()
    act(() => view.dispatch({ changes: { from: 0, insert: "new " } }))
    keys("<Esc>", "Z", "Z")
    expect(region()).toBeNull()
    expect(document.activeElement).toBe(button())
    await vi.waitFor(() =>
      expect(client.save).toHaveBeenCalledWith(expect.objectContaining({ text: `new ${NOTE}` })),
    )
  })

  test("leaves insert mode on Escape and stays open", async () => {
    setup()
    openByButton()
    const { content } = await editor()
    expect(tag()?.textContent).toBe("INSERT")
    fireEvent.keyDown(content, { key: "Escape", code: "Escape", keyCode: 27 })
    expect(tag()?.textContent).toBe("NORMAL")
    fireEvent.keyDown(content, { key: "Escape", code: "Escape", keyCode: 27 })
    expect(region()).toBeTruthy()
  })

  test("leaves insert mode on Escape with a page popover open, which stays open", async () => {
    setup()
    openByButton()
    const { content } = await editor()
    document.body.insertAdjacentHTML("beforeend", '<button data-model-button="s1">Model</button>')
    act(() =>
      openModelPicker({
        session: { ...session("s1", "gamma"), status: { state: "idle" } },
        fetchModels: async () => null,
      }),
    )
    await screen.findByRole("dialog", { name: /model/i })
    // The popover starts to watch for Escape after it mounts.
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)))
    fireEvent.keyDown(content, { key: "Escape", code: "Escape", keyCode: 27 })
    expect(tag()?.textContent).toBe("NORMAL")
    expect(screen.queryByRole("dialog", { name: /model/i })).toBeTruthy()
    act(() => closeModelPicker())
  })

  test("shows the mode in a tag that goes away with Vi mode off", async () => {
    setup()
    openByButton()
    const { keys } = await editor()
    keys("<Esc>", "v")
    expect(tag()?.textContent).toBe("VISUAL")
    act(() => setViMode(false))
    expect(tag()).toBeNull()
  })
})
