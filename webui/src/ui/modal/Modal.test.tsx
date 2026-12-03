import { ChakraProvider } from "@chakra-ui/react"
import { setViMode } from "../../vimode"
import { EditorView } from "@codemirror/view"
import { getCM, Vim } from "@replit/codemirror-vim"
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react"
import { useLayoutEffect } from "react"
import { afterEach, describe, expect, it, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../../connection"
import { CoarsePointerContext } from "../../useWide"
import { PromptBox } from "../expandable-text/PromptBox"
import { renderThemed } from "../render"
import { system } from "../theme"
import { Modal } from "./Modal"

afterEach(cleanup)

function mount() {
  const onClose = vi.fn()
  renderThemed(
    <Modal label="Thing" onClose={onClose}>
      <input aria-label="Field" />
    </Modal>,
  )
  const dialog = screen.getByRole("dialog", { name: "Thing" })
  return { onClose, dialog, backdrop: dialog.parentElement! }
}

/** Presses Escape in the commit that puts the dialog in the page, before any passive effect. */
function PressAtCommit() {
  useLayoutEffect(() => {
    fireEvent.keyDown(window, { key: "Escape" })
  }, [])
  return null
}

describe("Modal", () => {
  it("closes on a press and release on the backdrop", () => {
    const { onClose, backdrop } = mount()
    fireEvent.mouseDown(backdrop)
    fireEvent.click(backdrop)
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it("stays open when a press in the panel is released on the backdrop", () => {
    const { onClose, backdrop } = mount()
    fireEvent.mouseDown(screen.getByRole("textbox", { name: "Field" }))
    fireEvent.click(backdrop)
    expect(onClose).not.toHaveBeenCalled()
  })

  it("stays open on a click in the panel", () => {
    const { onClose, dialog } = mount()
    fireEvent.mouseDown(dialog)
    fireEvent.click(dialog)
    expect(onClose).not.toHaveBeenCalled()
  })

  it("closes on an Escape that lands as soon as the dialog is in the page", () => {
    const onClose = vi.fn()
    renderThemed(
      <>
        <Modal label="Thing" onClose={onClose}>
          <input aria-label="Field" />
        </Modal>
        <PressAtCommit />
      </>,
    )
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it("closes on Escape", () => {
    const { onClose } = mount()
    fireEvent.keyDown(window, { key: "Escape" })
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it("closes only the topmost Modal on Escape", () => {
    const under = vi.fn()
    const over = vi.fn()
    const ui = (showOver: boolean) => (
      <ChakraProvider value={system}>
        <Modal label="Under" onClose={under}>
          <p>under</p>
        </Modal>
        {showOver && (
          <Modal label="Over" onClose={over}>
            <p>over</p>
          </Modal>
        )}
      </ChakraProvider>
    )
    const { rerender } = render(ui(false))
    rerender(ui(true))
    fireEvent.keyDown(window, { key: "Escape" })
    expect(over).toHaveBeenCalledTimes(1)
    expect(under).not.toHaveBeenCalled()
    rerender(ui(false))
    fireEvent.keyDown(window, { key: "Escape" })
    expect(under).toHaveBeenCalledTimes(1)
  })

  describe("focus trap", () => {
    function mountTrap() {
      renderThemed(
        <>
          <button type="button">Outside</button>
          <Modal label="Thing" onClose={vi.fn()}>
            <button type="button">First</button>
            <button type="button">Last</button>
          </Modal>
        </>,
      )
      return {
        dialog: screen.getByRole("dialog"),
        first: screen.getByText("First"),
        last: screen.getByText("Last"),
      }
    }

    it("moves Tab from the last element to the first", () => {
      const { dialog, first, last } = mountTrap()
      last.focus()
      expect(fireEvent.keyDown(dialog, { key: "Tab" })).toBe(false)
      expect(document.activeElement).toBe(first)
    })

    it("sends focus from the end sentinel to the first element, and from the start one to the last", () => {
      const { dialog, first, last } = mountTrap()
      const [start, end] = dialog.querySelectorAll<HTMLElement>("[data-tab-sentinel]")
      end!.focus()
      expect(document.activeElement).toBe(first)
      start!.focus()
      expect(document.activeElement).toBe(last)
    })

    it("moves Shift-Tab from the first element to the last", () => {
      const { dialog, first, last } = mountTrap()
      first.focus()
      expect(fireEvent.keyDown(dialog, { key: "Tab", shiftKey: true })).toBe(false)
      expect(document.activeElement).toBe(last)
    })

    it("pulls Tab back in when focus is outside the dialog", () => {
      const { dialog, first } = mountTrap()
      screen.getByText("Outside").focus()
      fireEvent.keyDown(dialog, { key: "Tab" })
      expect(document.activeElement).toBe(first)
    })

    it("leaves Tab between inner elements to the browser", () => {
      const { dialog, first } = mountTrap()
      first.focus()
      expect(fireEvent.keyDown(dialog, { key: "Tab" })).toBe(true)
    })

    it("wraps Shift-Tab from a contenteditable that is the first element", () => {
      renderThemed(
        <Modal label="Thing" onClose={vi.fn()}>
          <div contentEditable="true" data-testid="editor" />
          <button type="button">Done</button>
        </Modal>,
      )
      const editor = screen.getByTestId("editor")
      editor.focus()
      expect(fireEvent.keyDown(screen.getByRole("dialog"), { key: "Tab", shiftKey: true })).toBe(
        false,
      )
      expect(document.activeElement).toBe(screen.getByText("Done"))
    })

    it("opens with focus on the panel, not the first input", () => {
      const { dialog } = mountTrap()
      expect(document.activeElement).toBe(dialog)
    })

    it("still runs a caller's onKeyDown", () => {
      const onKeyDown = vi.fn()
      renderThemed(
        <Modal label="Thing" onClose={vi.fn()} onKeyDown={onKeyDown}>
          <button type="button">First</button>
        </Modal>,
      )
      fireEvent.keyDown(screen.getByRole("dialog"), { key: "a" })
      expect(onKeyDown).toHaveBeenCalledTimes(1)
    })

    it("does not throw with nothing focusable inside", () => {
      renderThemed(
        <Modal label="Empty" onClose={vi.fn()}>
          <p>body</p>
        </Modal>,
      )
      expect(() => fireEvent.keyDown(screen.getByRole("dialog"), { key: "Tab" })).not.toThrow()
    })
  })

  describe("with an inline vi box", () => {
    async function mountVi() {
      setViMode(true)
      const state = {
        snapshot: { sessions: [] },
        connected: true,
        loadedOnce: true,
        tick: 0,
      } as unknown as ConnectionState
      const conn = {
        getState: () => state,
        subscribe: () => () => {},
        onEvent: () => () => {},
      } as unknown as Connection
      const onClose = vi.fn()
      renderThemed(
        <CoarsePointerContext.Provider value={false}>
          <ConnectionContext.Provider value={conn}>
            <Modal label="Thing" onClose={onClose}>
              <PromptBox label="Note" name="note" title="Note" value="" onChange={() => {}} />
            </Modal>
          </ConnectionContext.Provider>
        </CoarsePointerContext.Provider>,
      )
      const box = () => screen.getByRole("textbox", { name: "Note" })
      await waitFor(() => expect(box().tagName).toBe("DIV"))
      const view = EditorView.findFromDOM(box())!
      return { onClose, view, cm: getCM(view)! }
    }

    it("stays open on Escape in INSERT", async () => {
      const { onClose, view } = await mountVi()
      fireEvent.keyDown(view.contentDOM, { key: "Escape" })
      expect(onClose).not.toHaveBeenCalled()
    })

    it("closes on Escape in NORMAL", async () => {
      const { onClose, view, cm } = await mountVi()
      act(() => void Vim.handleKey(cm, "<Esc>", "user"))
      expect(view.dom.parentElement!.getAttribute("data-vi-mode")).toBe("NORMAL")
      fireEvent.keyDown(view.contentDOM, { key: "Escape" })
      expect(onClose).toHaveBeenCalledTimes(1)
    })
  })

  it("ignores Escape with closeOnEscape off, but still closes on the backdrop", () => {
    const onClose = vi.fn()
    renderThemed(
      <Modal label="Thing" onClose={onClose} closeOnEscape={false}>
        <p>body</p>
      </Modal>,
    )
    fireEvent.keyDown(window, { key: "Escape" })
    expect(onClose).not.toHaveBeenCalled()
    const backdrop = screen.getByRole("dialog").parentElement!
    fireEvent.mouseDown(backdrop)
    fireEvent.click(backdrop)
    expect(onClose).toHaveBeenCalledTimes(1)
  })
})
