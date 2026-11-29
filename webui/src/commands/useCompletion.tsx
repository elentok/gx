import { useEffect, useLayoutEffect, useRef, useState } from "react"
import type { MutableRefObject, ReactNode } from "react"
import {
  CommandMenu,
  type CommandMenuLine,
  type CommandMenuRow,
  type CommandMenuStatus,
} from "../ui/command-menu/CommandMenu"
import { useWide } from "../useWide"
import { linePlacement, type Span } from "./linePlacement"
import { fillCommand, matchCommands, openToken } from "./match"
import {
  useCommandList,
  type FetchCommands,
  type ProjectTarget,
  type SessionTarget,
} from "./useCommandList"

/** Opens the menu next to the typed line instead of beside the whole field. */
export interface LineAnchor {
  /** The positioned card the caller renders the menu into. */
  card: HTMLElement | null
  /** The typed line and the text area, in viewport px. Nothing hides the menu. */
  read: () => { line: Span; area: Span } | null | undefined
}

const measureLine = ({ card, read }: LineAnchor): CommandMenuLine | "hidden" => {
  const spans = card && read()
  if (!card || !spans) return "hidden"
  // The menu is positioned against the card's padding box.
  const origin = card.getBoundingClientRect().top + card.clientTop
  const local = ({ top, bottom }: Span) => ({ top: top - origin, bottom: bottom - origin })
  return linePlacement({ height: card.clientHeight }, local(spans.line), local(spans.area))
}

const samePlace = (a: CommandMenuLine | "hidden", b: CommandMenuLine | "hidden") =>
  a === "hidden" || b === "hidden"
    ? a === b
    : a.side === b.side && a.offset === b.offset && a.maxH === b.maxH

/** What a field needs to offer completion: whose commands, and for which harness. */
export type CompletionConfig = (
  | { target: SessionTarget; harness: string | undefined }
  // A project target names its harness itself, so `$` and the lookup cannot disagree.
  | { target: ProjectTarget; harness?: never }
) & {
  fetcher?: FetchCommands
  /** No menu while the field cannot send. Kept a flag, not a missing config, so the textarea is not remounted. */
  off?: boolean
  /** Which side of the field the menu opens on. Default above. */
  placement?: "above" | "below"
  /** False when the field has no send key; the menu hints then say it only fills. */
  sends?: boolean
  /** Passed to the menu's row list. */
  listMaxH?: string
  /** When set, `placement` and `listMaxH` do not apply. */
  line?: LineAnchor
  /** Set while the caller does not know the target yet: the menu shows this state and reads nothing. */
  forced?: "loading" | "failed"
}

/** The part of a keydown the menu reads: React's and the DOM's both fit. */
export type MenuKey = Pick<
  KeyboardEvent,
  "key" | "metaKey" | "ctrlKey" | "altKey" | "shiftKey" | "preventDefault"
>

export interface Completion {
  menu: ReactNode
  /** True when the key was used by the menu; the caller then skips its own handling. */
  onKeyDown: (e: MenuKey) => boolean
  /** Call from a textarea's change and select events: reads its cursor, and a later fill puts the caret there. */
  bind: (area: HTMLTextAreaElement) => void
  /** The cursor of an editor that is not a textarea. */
  onCursor: (cursor: number) => void
  /** For an editor that places its own caret: where it goes once the filled text has rendered. */
  caret: MutableRefObject<number | null>
  /** Call when a field with a line anchor scrolls: scroll events do not bubble. */
  onScroll: () => void
}

/** The completion menu for a text field: cursor, open state, selection, keys and the fill. */
export function useCompletion(
  config: CompletionConfig,
  value: string,
  disabled: boolean | undefined,
  onChange: (text: string) => void,
): Completion {
  const wide = useWide()
  const [cursor, setCursor] = useState(0)
  const area = useRef<HTMLTextAreaElement | null>(null)
  const caret = useRef<number | null>(null)
  const bind = (el: HTMLTextAreaElement) => {
    area.current = el
    setCursor(el.selectionStart)
  }
  // No dependency list: a fill may move only the cursor. A textarea without focus (gone, or under the
  // large editor) leaves the caret for the editor to take.
  useLayoutEffect(() => {
    const el = area.current
    if (caret.current == null || !el || document.activeElement !== el) return
    el.setSelectionRange(caret.current, caret.current)
    caret.current = null
  })
  const token = openToken(value, cursor, {
    harness: "project" in config.target ? config.target.harness : config.harness,
    disabled: disabled || config.off,
  })
  const list = useCommandList(
    config.target,
    token?.kind ?? "/",
    config.fetcher,
    token !== null && !config.forced,
  )
  // Escape hides the menu until the text changes; the selection restarts when the query does.
  const [dismissed, setDismissed] = useState<string | null>(null)
  const [pick, setPick] = useState({ query: "", index: 0 })

  const open = token !== null && dismissed !== value
  const matches = token && !config.forced ? matchCommands(list.entries, token.query) : []
  // Rows show the sigil the fill will write: the menu takes names and segments as displayed.
  const sigil = token?.kind ?? "/"
  const rows: CommandMenuRow[] = matches.map((m) => ({
    name: `${sigil}${m.entry.name}`,
    hint: m.entry.arg_hint || undefined,
    description: m.entry.description,
    source: m.entry.source,
    segments: m.segments.map((s, i) => (i === 0 ? { ...s, text: sigil + s.text } : s)),
  }))
  const selected =
    token && pick.query === token.query ? Math.min(pick.index, Math.max(rows.length - 1, 0)) : 0
  // A degraded list (built-ins only) warns like a failed one, and still lists its rows.
  const status: CommandMenuStatus =
    config.forced ??
    (list.status === "loading"
      ? "loading"
      : list.degraded
        ? "failed"
        : rows.length === 0 && list.status === "ready"
          ? "no-match"
          : list.status)

  const [place, setPlace] = useState<CommandMenuLine | "hidden">("hidden")
  const measure = () => {
    if (!open || !config.line) return
    const next = measureLine(config.line)
    setPlace((prev) => (samePlace(prev, next) ? prev : next))
  }
  // A field or the observer may hold a callback from an earlier render, so both go through this ref.
  const latestMeasure = useRef(measure)
  // No dependency list: any render may have moved the line.
  useLayoutEffect(() => {
    latestMeasure.current = measure
    measure()
  })
  const card = config.line?.card
  useEffect(() => {
    if (!card || typeof ResizeObserver === "undefined") return
    const observer = new ResizeObserver(() => latestMeasure.current())
    observer.observe(card)
    return () => observer.disconnect()
  }, [card])
  // Hidden is not dismissed: the menu returns when the line shows again.
  const hidden = config.line !== undefined && place === "hidden"

  const choose = (i: number) => {
    if (!token || !matches[i]) return
    const out = fillCommand(value, token, matches[i].entry.name)
    caret.current = out.cursor
    onChange(out.text)
    setCursor(out.cursor)
  }

  const onKeyDown = (e: MenuKey) => {
    if (!open || !token || hidden) return false
    if (e.key === "Escape") {
      e.preventDefault()
      setDismissed(value)
      return true
    }
    if (rows.length === 0 || e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return false
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault()
      const step = e.key === "ArrowDown" ? 1 : rows.length - 1
      setPick({ query: token.query, index: (selected + step) % rows.length })
      return true
    }
    if (e.key === "Enter" || e.key === "Tab") {
      e.preventDefault()
      choose(selected)
      return true
    }
    return false
  }

  const menu =
    open && token && !hidden ? (
      <CommandMenu
        rows={rows}
        selected={selected}
        status={status}
        typed={value.slice(token.start, token.end)}
        compact={!wide}
        placement={config.line && place !== "hidden" ? place : config.placement}
        sends={config.sends}
        listMaxH={config.listMaxH}
        onPick={choose}
      />
    ) : null
  const onScroll = () => latestMeasure.current()
  return { menu, onKeyDown, bind, onCursor: setCursor, caret, onScroll }
}
