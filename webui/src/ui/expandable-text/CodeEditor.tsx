import { defaultKeymap, history, historyKeymap } from "@codemirror/commands"
import { Compartment, EditorState, Prec } from "@codemirror/state"
import { drawSelection, EditorView, keymap, placeholder as placeholderExt } from "@codemirror/view"
import { getCM, vim, Vim } from "@replit/codemirror-vim"
import { Box } from "@chakra-ui/react"
import {
  useEffect,
  useImperativeHandle,
  useRef,
  type CSSProperties,
  type MutableRefObject,
  type Ref,
} from "react"
import type { MenuKey } from "../../commands/useCompletion"
import { useLatest } from "../../hooks"
import { useViEscape } from "../../vimode"
import { PROMPT_BOX_ATTR } from "./look"
import { textBoxLook } from "../text-box/look"
import type { CodeEditorHandle, Selection, ViMode } from "./types"

/**
 * The editor's host carries its vi mode here while vi is on. InterruptControl reads it by this name from the
 * DOM, which keeps it free of CodeMirror and lets it judge an Esc before vim handles it.
 */
const VI_MODE_ATTR = "data-vi-mode"

// The vim registry is module-level, so ZZ finds its editor's callback through the view it fires in.
const closers = new WeakMap<object, () => void>()
let mapped = false

function mapOnce() {
  if (mapped) return
  mapped = true
  for (const ctx of ["normal", "visual"]) {
    // Screen lines, not paragraphs.
    Vim.map("j", "gj", ctx)
    Vim.map("k", "gk", ctx)
    Vim.map("gh", "0", ctx)
    Vim.map("gl", "$", ctx)
    // Replaces vim's "end of previous word".
    Vim.map("ge", "G", ctx)
  }
  Vim.defineAction("closeEditor", (cm: object) => closers.get(cm)?.())
  Vim.mapCommand("ZZ", "action", "closeEditor", {}, { context: "normal" })
}

// The vim registry is global, so the configured escape sequence is too: remap only when it changes.
let escapeKeys = ""

function mapEscape(keys: string) {
  if (keys === escapeKeys) return
  if (escapeKeys) Vim.unmap(escapeKeys, "insert")
  escapeKeys = keys
  if (keys) Vim.map(keys, "<Esc>", "insert")
}

function modeOf(mode: string): ViMode {
  if (mode === "visual") return "VISUAL"
  return mode === "insert" || mode === "replace" ? "INSERT" : "NORMAL"
}

/** The part of a text box's look the editor takes; its border width and radius are its own. */
const editorLook = {
  fontSize: textBoxLook.fontSize,
  color: textBoxLook.color,
  bg: textBoxLook.bg,
  borderColor: textBoxLook.borderColor,
}

const theme = EditorView.theme({
  "&": {
    height: "100%",
    fontSize: editorLook.fontSize,
    color: "inherit",
    backgroundColor: "transparent",
  },
  "&.cm-focused": { outline: "none" },
  ".cm-cursor": { borderLeftColor: "currentColor" },
  // CodeMirror's defaults are light (lavender selection, white panel), which hides the light text. Use the theme tokens.
  ".cm-selectionBackground": { background: "var(--chakra-colors-sidebar-current)" },
  "&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground": {
    background: "var(--chakra-colors-sidebar-selected)",
  },
  ".cm-content ::selection": { background: "var(--chakra-colors-sidebar-selected)" },
  // The vim message and command line under the text: a quiet status line, never the error red.
  ".cm-panels": {
    backgroundColor: "var(--chakra-colors-surface-raised)",
    color: "var(--chakra-colors-text-dim)",
    border: "none",
  },
  ".cm-panels-bottom": { borderTop: "none" },
  ".cm-vim-panel": { fontFamily: "inherit", fontSize: "12px" },
  ".cm-vim-panel, .cm-vim-panel *": { color: "var(--chakra-colors-text-dim) !important" },
  ".cm-vim-panel input": { backgroundColor: "transparent" },
  ".cm-scroller": { fontFamily: "inherit", lineHeight: "1.55", overflow: "auto" },
  ".cm-content": { padding: "12px" },
  ".cm-line": { padding: "0" },
  ".cm-placeholder": { color: "var(--chakra-colors-text-dim)" },
})

// The prompt box's look, after `theme`: the textarea's padding and line height, and a height of `--prompt-rows` lines that scrolls.
// The panel sits under the scroller, so it grows the box instead of being clipped.
const inlineTheme = EditorView.theme({
  "&.cm-editor": { height: "auto" },
  "&.cm-editor .cm-scroller": {
    lineHeight: "1.5",
    height: "calc(var(--prompt-rows) * 1.5em + 20px)",
  },
  "&.cm-editor .cm-content": { padding: "10px 46px 10px 12px" },
})

function lockExt(disabled: boolean) {
  return disabled
    ? [
        EditorState.readOnly.of(true),
        EditorView.editable.of(false),
        EditorView.contentAttributes.of({ tabindex: "-1" }),
      ]
    : []
}

// The extensions that follow a prop.
const viSlot = new Compartment()
const lockSlot = new Compartment()

/**
 * Puts vim in INSERT and keeps the selection. Vim ignores `i` while the editor is read-only, so then only
 * `blocked` is set, and the caller tries again when the lock lifts.
 */
function enterInsert(v: EditorView, blocked: MutableRefObject<boolean>) {
  blocked.current = v.state.readOnly
  const cm = getCM(v)
  if (blocked.current || !cm?.state.vim || cm.state.vim.insertMode) return
  // Entering insert mode with i collapses the selection; put it back.
  const { anchor, head } = v.state.selection.main
  Vim.handleKey(cm, "<Esc>", "user")
  Vim.handleKey(cm, "i", "mapping")
  v.dispatch({ selection: { anchor, head } })
}

/** Turns the engine on in `v`, in insert mode unless locked, and reports every mode change. Returns the teardown. */
function startVi(
  v: EditorView,
  on: { mode: (mode: ViMode) => void; zz: () => void },
  blocked: MutableRefObject<boolean>,
): (() => void) | undefined {
  mapOnce()
  const cm = getCM(v)
  if (!cm) return
  const dom = v.dom.parentElement
  const onMode = (e: { mode: string }) => {
    const mode = modeOf(e.mode)
    dom?.setAttribute(VI_MODE_ATTR, mode)
    on.mode(mode)
  }
  cm.on("vim-mode-change", onMode)
  closers.set(cm, on.zz)
  // Vim's first mode event fired before the subscription, and a locked editor sends no other.
  onMode({ mode: "normal" })
  enterInsert(v, blocked)
  return () => {
    blocked.current = false
    // A vim notice (yanked, a refused :q) holds a 5 s timer that the engine never clears on destroy.
    ;(cm.state as { currentNotificationClose?: () => void }).currentNotificationClose?.()
    cm.off("vim-mode-change", onMode)
    dom?.removeAttribute(VI_MODE_ATTR)
    closers.delete(cm)
  }
}

/** The first and last differing positions, so an outside edit keeps the caret where it was. */
function diff(a: string, b: string) {
  let start = 0
  const max = Math.min(a.length, b.length)
  while (start < max && a[start] === b[start]) start++
  let endA = a.length
  let endB = b.length
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) {
    endA--
    endB--
  }
  return { from: start, to: endA, insert: b.slice(start, endB) }
}

/** A CodeMirror 6 editor over the parent's text. Loaded lazily by LargeEditor. */
export default function CodeEditor({
  label,
  value,
  onChange,
  placeholder,
  selection,
  onSelectionChange,
  viMode,
  onModeChange,
  onZZ,
  onSubmit,
  onToggle,
  onMenuKey,
  onScroll,
  caret,
  handle,
  autoFocus = true,
  bare,
  mockPart,
  inline,
}: {
  label: string
  value: string
  onChange: (text: string) => void
  placeholder?: string
  /** The selection to open with. Read once. */
  selection: Selection
  onSelectionChange?: (selection: Selection) => void
  /** Vi keys on or off. Applies live. */
  viMode: boolean
  /** The vi mode, on every change. Not called with vi mode off. */
  onModeChange?: (mode: ViMode) => void
  /** ZZ in normal mode. */
  onZZ?: () => void
  /** Mod-Enter. The key is handled either way, so it never inserts a line or reaches a form. */
  onSubmit?: () => void
  /** Mod-g. Left unhandled when absent. */
  onToggle?: () => void
  /** Every keydown first; true means the host used it (a completion menu), so the editor skips it. */
  onMenuKey?: (e: MenuKey) => boolean
  /** The text scrolled inside the editor. */
  onScroll?: () => void
  /** Where the caret goes once the document matches `value` after a fill, then cleared. */
  caret?: MutableRefObject<number | null>
  handle?: Ref<CodeEditorHandle>
  /** Focus the editor when it mounts. Default true. */
  autoFocus?: boolean
  /** Draw no border, for an editor that sits inside a bordered card. */
  bare?: boolean
  /** The `data-mock-part` of a block editor's box, for the mock check. */
  mockPart?: string
  /** Sit inside a prompt box: `rows` lines tall, no border. Fixed for the editor's life; `rows` and `disabled` apply live. */
  inline?: {
    rows: number
    /** An outside edit to empty text does not reset the mode to INSERT (a large editor is editing the text). */
    holdMode?: boolean
    /** The content element's `name`, which the page reads to tell boxes apart. */
    name?: string
    /** Read-only, dimmed and skipped by Tab. Applies live. */
    disabled?: boolean
  }
}) {
  const host = useRef<HTMLDivElement>(null)
  const view = useRef<EditorView | null>(null)
  const callbacks = useLatest({
    onChange,
    onSelectionChange,
    onModeChange,
    onZZ,
    onSubmit,
    onToggle,
    onMenuKey,
    onScroll,
  })
  const viEscape = useViEscape()
  mapEscape(viEscape)
  const external = useRef(false)
  const disabled = !!inline?.disabled

  // The latest props for the effects that must not re-run on them: the mount effect and the value sync.
  const latest = useLatest({
    value,
    selection,
    caret,
    viMode,
    disabled,
    placeholder,
    label,
    autoFocus,
    inline,
  })

  useImperativeHandle(
    handle,
    () => ({
      escape() {
        const v = view.current
        const cm = v && getCM(v)
        if (cm) Vim.handleKey(cm, "<Esc>", "user")
        v?.focus()
      },
      restore(sel, leaveVisual) {
        const v = view.current
        if (!v) return
        const cm = getCM(v)
        const max = v.state.doc.length
        v.focus()
        if (leaveVisual && cm) Vim.handleKey(cm, "<Esc>", "user")
        const end = Math.min(sel.end, max)
        v.dispatch({
          selection: leaveVisual
            ? { anchor: end }
            : { anchor: Math.min(sel.start, max), head: end },
        })
      },
      lineBox() {
        const v = view.current
        const at = v?.coordsAtPos(v.state.selection.main.head)
        if (!v || !at) return null
        // The caret box can be lower than its line, and is centred in it.
        const middle = (at.top + at.bottom) / 2
        const half = v.defaultLineHeight / 2
        const { top, bottom } = v.scrollDOM.getBoundingClientRect()
        return { line: { top: middle - half, bottom: middle + half }, area: { top, bottom } }
      },
    }),
    [],
  )

  useEffect(() => {
    const { value, selection, disabled, placeholder, label, autoFocus, inline } = latest.current
    const clamp = (n: number) => Math.min(n, value.length)
    const v = new EditorView({
      parent: host.current!,
      state: EditorState.create({
        doc: value,
        selection: { anchor: clamp(selection.start), head: clamp(selection.end) },
        extensions: [
          // Highest, or the vim keymap consumes these in normal mode.
          Prec.highest(
            keymap.of([
              {
                key: "Mod-Enter",
                // Why the flags depend on `inline`: CodeMirror applies them even when `run` returns false, so the inline box (which may leave the key to the page) sets none; a handled key is still default-prevented.
                preventDefault: !inline,
                stopPropagation: !inline,
                run: () => {
                  const submit = callbacks.current.onSubmit
                  if (!submit && inline) return false
                  submit?.()
                  return true
                },
              },
              {
                key: "Mod-g",
                preventDefault: true,
                stopPropagation: true,
                run: () => {
                  if (!callbacks.current.onToggle) return false
                  callbacks.current.onToggle()
                  return true
                },
              },
            ]),
          ),
          // Before vim, so Escape closes an open menu before it leaves insert mode. Esc in INSERT and VISUAL
          // belongs to vim alone: stop it here, judged by the mode before vim changes it, and still let vim and
          // the menu run.
          Prec.highest(
            EditorView.domEventHandlers({
              keydown: (e, v) => {
                const mode = v.dom.parentElement?.getAttribute(VI_MODE_ATTR)
                if (e.key === "Escape" && mode && mode !== "NORMAL") e.stopPropagation()
                return callbacks.current.onMenuKey?.(e) ?? false
              },
            }),
          ),
          viSlot.of([]),
          // Draws the caret itself (vim does the same), in the text color so it shows on a dark surface.
          drawSelection(),
          history(),
          // No indentWithTab: Tab and Shift-Tab keep moving focus.
          keymap.of([...defaultKeymap, ...historyKeymap]),
          EditorView.lineWrapping,
          placeholderExt(placeholder ?? ""),
          EditorView.contentAttributes.of({
            "aria-label": label,
            "aria-multiline": "true",
            ...(inline
              ? {
                  [PROMPT_BOX_ATTR]: "",
                  // No iOS AutoFill (contact) bar over the keyboard.
                  autocomplete: "off",
                  ...(inline.name ? { name: inline.name } : {}),
                }
              : {}),
          }),
          lockSlot.of(lockExt(disabled)),
          theme,
          inline ? inlineTheme : [],
          // A click or tap forgets the stored column, so the next j starts from the clicked spot.
          EditorView.domEventHandlers({
            pointerdown: (_e, v) => {
              const vimState = getCM(v)?.state.vim
              if (vimState) vimState.lastMotion = null
            },
          }),
          EditorView.updateListener.of((u) => {
            if (u.docChanged && !external.current)
              callbacks.current.onChange(u.state.doc.toString())
            if (u.selectionSet || u.docChanged) {
              const { from, to } = u.state.selection.main
              callbacks.current.onSelectionChange?.({ start: from, end: to })
            }
          }),
        ],
      }),
    })
    view.current = v
    // Goes with the view's DOM, so it needs no teardown.
    v.scrollDOM.addEventListener("scroll", () => callbacks.current.onScroll?.())
    if (autoFocus) v.focus()
    // The editor is created once; later props are applied by the effects below.
    return () => v.destroy()
  }, [])

  /** A start or reset to INSERT that the lock blocked. */
  const insertBlocked = useRef(false)

  // Before the vi and value effects: each of them may send `i`, which needs the current lock.
  useEffect(() => {
    const v = view.current
    if (!v) return
    v.dispatch({ effects: lockSlot.reconfigure(lockExt(disabled)) })
    if (insertBlocked.current) enterInsert(v, insertBlocked)
  }, [disabled])

  // All vi setup, on mount and on every toggle. On unmount the teardown runs after the view is destroyed.
  useEffect(() => {
    const v = view.current
    if (!v) return
    v.dispatch({ effects: viSlot.reconfigure(viMode ? vim() : []) })
    if (!viMode) return
    return startVi(
      v,
      {
        mode: (mode) => callbacks.current.onModeChange?.(mode),
        zz: () => callbacks.current.onZZ?.(),
      },
      insertBlocked,
    )
  }, [viMode])

  useEffect(() => {
    const v = view.current
    if (!v) return
    const current = v.state.doc.toString()
    if (current === value) return
    const { caret, inline, viMode } = latest.current
    external.current = true
    try {
      const at = caret?.current
      if (caret) caret.current = null
      v.dispatch({
        changes: diff(current, value),
        ...(at == null ? {} : { selection: { anchor: Math.min(at, value.length) } }),
      })
    } finally {
      external.current = false
    }
    // A submit empties the box from outside: back to INSERT. A user edit never gets here (the doc already matches).
    // Not during a Cmd-G round trip: the large editor may empty the text and the mode must survive it.
    if (inline && viMode && value === "" && !inline.holdMode) enterInsert(v, insertBlocked)
  }, [value])

  // A fill that leaves the text as it was only moves the caret, so the value effect never runs. No
  // dependency list: it waits for whichever render has the filled text in the document.
  useEffect(() => {
    const v = view.current
    const at = caret?.current
    if (!v || at == null || v.state.doc.toString() !== value) return
    caret!.current = null
    v.dispatch({ selection: { anchor: Math.min(at, value.length) } })
  })

  if (inline)
    return (
      <Box
        ref={host}
        data-vi-inline=""
        style={{ "--prompt-rows": inline.rows } as CSSProperties}
        overflow="hidden"
        data-focus-ring="none"
        opacity={inline.disabled ? 0.5 : undefined}
        {...editorLook}
        bg="transparent"
      />
    )
  return (
    <Box
      ref={host}
      data-mock-part={mockPart}
      flex="1"
      minH="0"
      overflow="hidden"
      borderWidth={bare ? "0" : "1px"}
      borderRadius="control"
      {...editorLook}
      {...(bare && { bg: "transparent" })}
    />
  )
}
