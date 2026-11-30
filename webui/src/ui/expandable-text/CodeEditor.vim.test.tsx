import { EditorView } from "@codemirror/view"
import { getCM, Vim } from "@replit/codemirror-vim"
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { createRef } from "react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { ChakraProvider } from "@chakra-ui/react"
import { renderThemed } from "../render"
import { system } from "../theme"
import { AppToaster } from "../toaster"
import CodeEditor from "./CodeEditor"
import type { CodeEditorHandle, ViMode } from "./types"

afterEach(cleanup)

const DOC = "one two\nthree four\nfive"

function mount(viMode: boolean, selection = { start: 0, end: 0 }, doc = DOC) {
  const onModeChange = vi.fn<(m: ViMode) => void>()
  const onZZ = vi.fn()
  const onScroll = vi.fn()
  const handle = createRef<CodeEditorHandle>()
  const props = (vi: boolean) => ({
    label: "Note text",
    value: doc,
    onChange: () => {},
    selection,
    onSelectionChange: () => {},
    viMode: vi,
    onModeChange,
    onZZ,
    onScroll,
    handle,
  })
  const r = renderThemed(<CodeEditor {...props(viMode)} />)
  const view = EditorView.findFromDOM(screen.getByRole("textbox"))!
  const keys = (k: string) => act(() => void Vim.handleKey(getCM(view)!, k, "user"))
  const text = () => view.state.doc.toString()
  const caret = () => view.state.selection.main.head
  return {
    unmount: r.unmount,
    view,
    keys,
    text,
    caret,
    onModeChange,
    onZZ,
    onScroll,
    handle,
    setVi: (v: boolean) =>
      r.rerender(
        <ChakraProvider value={system}>
          <CodeEditor {...props(v)} />
          <AppToaster />
        </ChakraProvider>,
      ),
  }
}

describe("vi mode attribute", () => {
  const modeAttr = (view: EditorView) => view.dom.parentElement!.getAttribute("data-vi-mode")

  test("follows INSERT, NORMAL and VISUAL, so an outside Esc handler can tell what vim will consume", () => {
    const { view, keys } = mount(true)
    expect(modeAttr(view)).toBe("INSERT")
    keys("<Esc>")
    expect(modeAttr(view)).toBe("NORMAL")
    keys("v")
    expect(modeAttr(view)).toBe("VISUAL")
  })

  test("is removed when vi is turned off", () => {
    const { view, setVi } = mount(true)
    setVi(false)
    expect(modeAttr(view)).toBeNull()
  })

  test("is absent with vi off from the start", () => {
    expect(modeAttr(mount(false).view)).toBeNull()
  })
})

describe("vi on", () => {
  test.each(["unmount", "vi off"])("%s clears a pending vim notice's timer", (how) => {
    vi.useFakeTimers()
    try {
      const { view, keys, unmount, setVi } = mount(true)
      keys("<Esc>")
      const set = vi.spyOn(globalThis, "setTimeout")
      const clear = vi.spyOn(globalThis, "clearTimeout")
      act(() => {
        getCM(view)!.openNotification(document.createElement("div"), { duration: 60_000 })
      })
      const notice = set.mock.calls.findIndex(([, ms]) => ms === 60_000)
      const timer = set.mock.results[notice].value
      expect(clear).not.toHaveBeenCalledWith(timer)
      if (how === "unmount") unmount()
      else setVi(false)
      expect(clear).toHaveBeenCalledWith(timer)
    } finally {
      vi.restoreAllMocks()
      vi.useRealTimers()
    }
  })

  test("opens in INSERT, then Esc, v, Esc i report the modes", () => {
    const { keys, onModeChange } = mount(true)
    expect(onModeChange).toHaveBeenLastCalledWith("INSERT")
    keys("<Esc>")
    expect(onModeChange).toHaveBeenLastCalledWith("NORMAL")
    keys("v")
    expect(onModeChange).toHaveBeenLastCalledWith("VISUAL")
    keys("<Esc>")
    keys("i")
    expect(onModeChange).toHaveBeenLastCalledWith("INSERT")
  })

  test("opens with the field's caret", () => {
    const { caret } = mount(true, { start: 4, end: 4 })
    expect(caret()).toBe(4)
  })

  test("a letter in NORMAL does not insert text", () => {
    const { keys, text } = mount(true)
    keys("<Esc>")
    keys("q")
    expect(text()).toBe(DOC)
  })

  test.each(["", "v"])("gh and gl go to line start and end (prefix %j)", (prefix) => {
    const { keys, caret, view } = mount(true, { start: 11, end: 11 })
    keys("<Esc>")
    if (prefix) keys(prefix)
    keys("gh")
    expect(caret()).toBe(8)
    keys("gl")
    expect(caret()).toBeGreaterThanOrEqual(view.state.doc.lineAt(caret()).to - 1)
    expect(view.state.doc.lineAt(caret()).number).toBe(2)
  })

  test.each(["", "v"])("ge goes to the last line (prefix %j)", (prefix) => {
    const { keys, caret, view } = mount(true)
    keys("<Esc>")
    if (prefix) keys(prefix)
    keys("ge")
    expect(view.state.doc.lineAt(caret()).number).toBe(3)
  })

  test("x, dw, yy p, u and Ctrl-R edit as in vim", () => {
    const { keys, text } = mount(true)
    keys("<Esc>")
    keys("x")
    expect(text()).toBe("ne two\nthree four\nfive")
    keys("d")
    keys("w")
    expect(text()).toBe("two\nthree four\nfive")
    keys("y")
    keys("y")
    keys("p")
    expect(text()).toBe("two\ntwo\nthree four\nfive")
    keys("u")
    expect(text()).toBe("two\nthree four\nfive")
    keys("<C-r>")
    expect(text()).toBe("two\ntwo\nthree four\nfive")
  })

  test("h l w e 0 f gg G move the caret as vim does", () => {
    const { keys, caret } = mount(
      true,
      { start: 0, end: 0 },
      "alpha beta gamma\ndelta epsilon\nzeta",
    )
    keys("<Esc>")
    const steps: [string, number][] = [
      ["l", 1],
      ["h", 0],
      ["w", 6],
      ["e", 9],
      ["0", 0],
      ["fg", 11],
      ["G", 31],
      ["gg", 0],
    ]
    for (const [k, at] of steps) {
      for (const key of k === "fg" || k === "gg" ? [k] : [...k]) keys(key)
      expect(caret(), k).toBe(at)
    }
  })

  test("i, a, o and . change the text and the mode", () => {
    const { keys, text, view, onModeChange } = mount(true, { start: 0, end: 0 }, "abc")
    const type = (s: string) => act(() => view.dispatch(view.state.replaceSelection(s)))
    keys("<Esc>")
    for (const [key, typed, after] of [
      ["i", "X", "Xabc"],
      ["a", "Y", "XYabc"],
      ["o", "Z", "XYabc\nZ"],
    ]) {
      keys(key)
      expect(onModeChange, key).toHaveBeenLastCalledWith("INSERT")
      type(typed)
      keys("<Esc>")
      expect(onModeChange, key).toHaveBeenLastCalledWith("NORMAL")
      expect(text(), key).toBe(after)
    }
    keys("gg")
    keys("x")
    keys(".")
    expect(text()).toBe("abc\nZ")
  })

  test("v d deletes the selection", () => {
    const { keys, text } = mount(true, { start: 0, end: 0 }, "two three")
    keys("<Esc>")
    keys("v")
    keys("l")
    keys("d")
    expect(text()).toBe("o three")
  })

  test("ZZ calls the close callback once", () => {
    const { keys, onZZ } = mount(true)
    keys("<Esc>")
    keys("ZZ")
    expect(onZZ).toHaveBeenCalledTimes(1)
  })

  test("Esc in NORMAL is not stopped by the engine", () => {
    const { view, keys } = mount(true)
    keys("<Esc>")
    const seen = vi.fn()
    document.body.addEventListener("keydown", seen)
    view.contentDOM.dispatchEvent(
      new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }),
    )
    document.body.removeEventListener("keydown", seen)
    expect(seen).toHaveBeenCalled()
  })

  test("Esc in INSERT and VISUAL is stopped before the page; the next one in NORMAL is not", () => {
    const { view, keys } = mount(true, { start: 0, end: 0 }, "abc")
    const seen = vi.fn()
    const esc = () =>
      view.contentDOM.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }),
      )
    document.body.addEventListener("keydown", seen)
    esc() // INSERT -> NORMAL
    expect(seen).not.toHaveBeenCalled()
    keys("v")
    esc() // VISUAL -> NORMAL
    expect(seen).not.toHaveBeenCalled()
    esc() // NORMAL
    document.body.removeEventListener("keydown", seen)
    expect(seen).toHaveBeenCalledTimes(1)
  })
})

describe("vi off", () => {
  test("typing inserts letters and no mode is reported", () => {
    const { view, text, onModeChange } = mount(false)
    act(() => view.dispatch(view.state.replaceSelection("q")))
    expect(text()).toBe(`q${DOC}`)
    expect(onModeChange).not.toHaveBeenCalled()
  })
})

describe("toggling the setting on an open editor", () => {
  test("keeps text and selection, and vi keys stop and start", () => {
    const { view, text, setVi, onModeChange, keys } = mount(false, { start: 2, end: 5 })
    const sel = () => [view.state.selection.main.from, view.state.selection.main.to]
    setVi(true)
    expect(text()).toBe(DOC)
    expect(sel()).toEqual([2, 5])
    expect(onModeChange).toHaveBeenLastCalledWith("INSERT")
    keys("<Esc>")
    expect(onModeChange).toHaveBeenLastCalledWith("NORMAL")
    setVi(false)
    expect(text()).toBe(DOC)
    expect(getCM(view)).toBeNull()
  })
})

describe("without onSelectionChange", () => {
  test("moving the cursor and typing still works and fires onChange", () => {
    const onChange = vi.fn<(t: string) => void>()
    renderThemed(
      <CodeEditor
        label="Note text"
        value="abc"
        onChange={onChange}
        selection={{ start: 0, end: 0 }}
        viMode={false}
      />,
    )
    const view = EditorView.findFromDOM(screen.getByRole("textbox"))!
    act(() => view.dispatch({ selection: { anchor: 2 } }))
    act(() => view.dispatch({ changes: { from: 2, insert: "X" } }))
    expect(onChange).toHaveBeenLastCalledWith("abXc")
  })
})

describe("props applied after mount", () => {
  type Props = Partial<React.ComponentProps<typeof CodeEditor>>
  function open(first: Props = {}) {
    const caret = { current: null as number | null }
    const base = {
      label: "Note text",
      value: DOC,
      onChange: () => {},
      selection: { start: 0, end: 0 },
      onSelectionChange: () => {},
      viMode: false,
      caret,
    }
    const el = (p: Props) => (
      <ChakraProvider value={system}>
        <CodeEditor {...base} {...p} />
        <AppToaster />
      </ChakraProvider>
    )
    const r = renderThemed(<CodeEditor {...base} {...first} />)
    const view = EditorView.findFromDOM(screen.getByRole("textbox"))!
    return { view, caret, rerender: (p: Props) => r.rerender(el(p)) }
  }

  test("a prop change keeps the same EditorView", () => {
    const { view, rerender } = open({ inline: { rows: 3 } })
    rerender({
      inline: { rows: 3, disabled: true },
      value: "changed",
      placeholder: "p",
      viMode: true,
    })
    expect(EditorView.findFromDOM(screen.getByRole("textbox"))).toBe(view)
  })

  test("a rerender that does not change vi keeps the vi mode", () => {
    const { view, rerender } = open({ viMode: true })
    act(() => void Vim.handleKey(getCM(view)!, "<Esc>", "user"))
    expect(view.dom.parentElement!.getAttribute("data-vi-mode")).toBe("NORMAL")
    rerender({ viMode: true, placeholder: "other" })
    expect(view.dom.parentElement!.getAttribute("data-vi-mode")).toBe("NORMAL")
  })

  test("an outside value change moves the document and puts the caret from the ref", () => {
    const { view, caret, rerender } = open()
    caret.current = 2
    rerender({ value: "abcdef", caret })
    expect(view.state.doc.toString()).toBe("abcdef")
    expect(view.state.selection.main.head).toBe(2)
    expect(caret.current).toBeNull()
  })

  test("the same value with another inline leaves the document alone", () => {
    const { view, rerender } = open({ inline: { rows: 3 } })
    const doc = view.state.doc
    rerender({ inline: { rows: 5 } })
    expect(view.state.doc).toBe(doc)
  })

  const modeOf = (view: EditorView) => view.dom.parentElement!.getAttribute("data-vi-mode")
  const box = (disabled: boolean) => ({ viMode: true, inline: { rows: 3, disabled } })

  test("a vi box mounted disabled is in NORMAL, then INSERT with its selection once enabled", () => {
    const onModeChange = vi.fn<(m: ViMode) => void>()
    const selection = { start: 4, end: 7 }
    const { view, rerender } = open({ ...box(true), selection, onModeChange })
    expect(modeOf(view)).toBe("NORMAL")
    expect(onModeChange).toHaveBeenLastCalledWith("NORMAL")
    rerender({ ...box(false), onModeChange })
    expect(modeOf(view)).toBe("INSERT")
    expect(onModeChange).toHaveBeenLastCalledWith("INSERT")
    const { from, to } = view.state.selection.main
    expect([from, to]).toEqual([4, 7])
  })

  test("a box in NORMAL that is disabled and enabled again stays NORMAL", () => {
    const { view, rerender } = open(box(false))
    act(() => void Vim.handleKey(getCM(view)!, "<Esc>", "user"))
    rerender(box(true))
    rerender(box(false))
    expect(modeOf(view)).toBe("NORMAL")
  })

  test.each(["with the lock", "after the lock"])(
    "a box emptied %s becomes INSERT once enabled",
    (when) => {
      const { view, rerender } = open(box(false))
      act(() => void Vim.handleKey(getCM(view)!, "<Esc>", "user"))
      if (when === "after the lock") rerender(box(true))
      rerender({ ...box(true), value: "" })
      expect(modeOf(view)).toBe("NORMAL")
      rerender({ ...box(false), value: "" })
      expect(modeOf(view)).toBe("INSERT")
    },
  )

  test("a box enabled and emptied in one render becomes INSERT", () => {
    const { view, rerender } = open(box(false))
    act(() => void Vim.handleKey(getCM(view)!, "<Esc>", "user"))
    rerender(box(true))
    rerender({ ...box(false), value: "" })
    expect(modeOf(view)).toBe("INSERT")
  })
})

describe("escape() handle", () => {
  test("leaves insert mode and keeps focus on the editor", () => {
    const { handle, onModeChange, view } = mount(true)
    act(() => handle.current!.escape())
    expect(onModeChange).toHaveBeenLastCalledWith("NORMAL")
    expect(view.hasFocus).toBe(true)
  })
})

describe("the caret line", () => {
  test("lineBox() returns the full line around the caret, or nothing when it is not drawn", () => {
    const { handle, view, caret } = mount(true, { start: 4, end: 4 })
    // jsdom has no layout. The caret box is lower than the line.
    vi.spyOn(view, "defaultLineHeight", "get").mockReturnValue(24)
    vi.spyOn(view.scrollDOM, "getBoundingClientRect").mockReturnValue({
      top: 10,
      bottom: 300,
    } as DOMRect)
    const coords = vi
      .spyOn(view, "coordsAtPos")
      .mockReturnValue({ left: 0, right: 0, top: 104, bottom: 120 })
    expect(handle.current!.lineBox()).toEqual({
      line: { top: 100, bottom: 124 },
      area: { top: 10, bottom: 300 },
    })
    expect(coords).toHaveBeenCalledWith(caret())
    coords.mockReturnValue(null)
    expect(handle.current!.lineBox()).toBeNull()
  })

  test("reports a scroll of the editor", () => {
    const { view, onScroll } = mount(true)
    fireEvent.scroll(view.scrollDOM)
    expect(onScroll).toHaveBeenCalledTimes(1)
  })
})
