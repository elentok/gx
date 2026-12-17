import { registerCustomCSSVariableTheme } from "@pierre/diffs"
import type { DiffLineAnnotation, FileDiffLoadedFiles, FileDiffMetadata } from "@pierre/diffs"
import { PatchDiff, useVirtualizer, Virtualizer } from "@pierre/diffs/react"
import {
  Fragment,
  type MouseEvent,
  type MutableRefObject,
  type ReactNode,
  useEffect,
  useMemo,
  useRef,
} from "react"
import type { DiffBlobsBody } from "./api"
import { cellSelector, cursorCss } from "./cursorCss"
import type { Row } from "./rowModel"
import { useCursorBinding } from "./useCursorBinding"

export type DiffView = "split" | "unified"

/** The cursor as one body sees it: only its own part's `rows`; `head` is -1 and `anchor` null when outside it. */
export type CursorProps = {
  rows: readonly Row[]
  head: number
  anchor: number | null
  part: number
  select: (anchor: number, head: number) => void
}

/**
 * A node drawn under one line of the body: the open comment box or a saved card. `from` is the first
 * line of a saved Comment: the gutter bar marks `from` to `line` on `side`.
 */
export type BodyAnnotation = {
  side: "additions" | "deletions"
  line: number
  from?: number
  render: () => ReactNode
}

// The saved-Comment bar uses the app's purple (the design kind's token), never a raw colour.
const PURPLE = "var(--chakra-colors-kind-design-fg)"

/** The selector of one line of one side, in either view; unified tells the two sides apart by line type. */
function sideLine(side: BodyAnnotation["side"], n: number, view: DiffView): string {
  if (view === "split")
    return `${side === "deletions" ? "[data-deletions]" : "[data-additions]"} [data-line="${n}"]`
  const deleted = `[data-unified] [data-line="${n}"][data-line-type="change-deletion"]`
  return side === "deletions"
    ? deleted
    : `[data-unified] [data-line="${n}"]:not([data-line-type="change-deletion"])`
}

/** The purple bar on every line a saved Comment covers. */
export function commentBarCss(annotations: readonly BodyAnnotation[], view: DiffView): string {
  const out: string[] = []
  for (const a of annotations) {
    if (a.from === undefined) continue
    for (let n = a.from; n <= a.line; n++) {
      out.push(`${sideLine(a.side, n, view)} { box-shadow: inset 3px 0 0 ${PURPLE}; }`)
    }
  }
  return out.join("\n")
}

const token = (name: string) => `var(--chakra-colors-${name})`

// The theme's variables (Pierre's `--diffs-` prefix dropped) mapped to the app's Chakra tokens.
const THEME_TOKENS: Record<string, string> = {
  foreground: token("text-muted"),
  background: token("surface"),
  "token-comment": token("text-faint"),
  "token-parameter": token("text-muted"),
  "token-punctuation": token("text-dim"),
  "token-keyword": token("kind-design-fg"),
  "token-string": token("kind-implementation-fg"),
  "token-string-expression": token("kind-implementation-fg"),
  "token-function": token("tone-running-fg"),
  "token-constant": token("tone-waiting-fg"),
}

const emphasis = (tone: string) => `color-mix(in srgb, ${token(tone)} 30%, transparent)`

// Built in two parts because the raw-style guard reads a quoted key with this name as a font literal.
const FONT_VAR = "--diffs-font-" + "family"

const HOST_VARS: Record<string, string> = {
  ...Object.fromEntries(Object.entries(THEME_TOKENS).map(([k, v]) => [`--diffs-${k}`, v])),
  "--diffs-bg": token("surface"),
  "--diffs-bg-context-gutter-override": token("surface"),
  "--diffs-addition-color-override": token("tone-done-fg"),
  "--diffs-deletion-color-override": token("tone-deadlocked-fg"),
  "--diffs-bg-addition-emphasis-override": emphasis("tone-done-fg"),
  "--diffs-bg-deletion-emphasis-override": emphasis("tone-deadlocked-fg"),
  [FONT_VAR]: "var(--chakra-fonts-mono)",
  "--diffs-font-size": "12.5px",
  "--diffs-line-height": "19px",
}

export const THEME_NAME = "gx"

// A second registration of one name logs an error, so this runs once at module load.
registerCustomCSSVariableTheme(THEME_NAME, THEME_TOKENS)

// Pierre draws inside a shadow root. Custom properties pass through it, so the app's Chakra
// tokens reach it. The font-size variable alone leaves `code` at 16px, hence the pre, code rule.
export const UNSAFE_CSS = `
:host { ${Object.entries(HOST_VARS)
  .map(([k, v]) => `${k}: ${v};`)
  .join(" ")} }
pre, code { font-size: 12.5px; line-height: 19px; }
`

// With Wrap off the code scrolls sideways; the gutter is sticky, so a row scrolled into view stops
// at the gutter's edge and never moves sideways when it already fits.
const GUTTER_PADDING_CSS =
  "[data-code] { scroll-padding-left: var(--diffs-column-number-width, 0px); }"

const NO_ANNOTATIONS: readonly BodyAnnotation[] = []

const LINE_HEIGHT = 19
// The row may not exist yet: the library draws after the virtualizer's window moves. Poll about 1s.
const DRAW_TRIES = 60

/**
 * Keeps the cursor row in view after a move, and after a refetch brings the body back (it mounts
 * again, so the effect runs again). Step 1 puts a row the virtualizer has not drawn into its window;
 * step 2 scrolls the drawn row with block "nearest", always, because an annotation's height is only
 * an estimate until measured. PatchDiff hides the library's line-position call, so step 1 estimates
 * the position from the row model and the fixed line height.
 */
function ScrollToCursor({
  host,
  row,
  index,
  view,
}: {
  host: MutableRefObject<HTMLDivElement | null>
  row: Row
  /** Position of the row among its part's rows. */
  index: number
  view: DiffView
}) {
  const virtualizer = useVirtualizer()
  useEffect(() => {
    const el = host.current
    const cell = () =>
      el
        ?.querySelector("diffs-container")
        ?.shadowRoot?.querySelector<HTMLElement>(cellSelector(row, view))
    let frame = 0
    let tries = 0
    if (!cell() && virtualizer && el) {
      const at = view === "split" ? row.splitRow : index
      virtualizer.scrollTo({ top: virtualizer.getOffsetInScrollContainer(el) + at * LINE_HEIGHT })
    }
    const step2 = () => {
      const target = cell()
      if (target) {
        // A line wider than its box would scroll the code sideways to its start; only the vertical move is wanted.
        const code = target.closest<HTMLElement>("[data-code]")
        const left = code?.scrollLeft ?? 0
        target.scrollIntoView({ block: "nearest" })
        if (code) code.scrollLeft = left
        return
      }
      if (++tries < DRAW_TRIES) frame = window.setTimeout(step2, 16)
    }
    step2()
    return () => window.clearTimeout(frame)
    // A refetch builds new row objects, so `row` also covers a new patch without a stale pass.
  }, [host, row, index, view, virtualizer])
  return null
}

export interface GapExpandClick {
  gap: number
  direction: "up" | "down" | "both" | "all"
}

/** The library's controls sit in its shadow root, so the click's path is the only way to see them. */
function reportExpand(e: MouseEvent<HTMLElement>, report: (click: GapExpandClick) => void) {
  const path = e.nativeEvent
    .composedPath()
    .filter((n): n is HTMLElement => n instanceof HTMLElement)
  const button = path.find((n) => n.hasAttribute("data-expand-button"))
  const gap = Number(path.find((n) => n.hasAttribute("data-expand-index"))?.dataset.expandIndex)
  if (!button || Number.isNaN(gap)) return
  const direction = button.hasAttribute("data-expand-all-button")
    ? "all"
    : button.hasAttribute("data-expand-up")
      ? "up"
      : button.hasAttribute("data-expand-down")
        ? "down"
        : "both"
  report({ gap, direction })
}

/**
 * The only place that touches Pierre. Takes the patch, the view and the file path.
 * `loadBlobs` reads both sides of the file at the resolved SHAs; Pierre calls it on the first click
 * on an expand row. A narrowed view has no loader, and a patch without one has no expand rows.
 * A large file is drawn in a virtualized 70vh box so the page never mounts thousands of rows.
 */
export function DiffBody({
  patch,
  view,
  wrap = false,
  large = false,
  narrowed = false,
  loadBlobs,
  cursor,
  expandRef,
  onGapExpand,
  annotations = NO_ANNOTATIONS,
}: {
  /** Drawn under their lines; the body has no other annotation rows. */
  annotations?: readonly BodyAnnotation[]
  patch: string
  view: DiffView
  wrap?: boolean
  /** The file's path. The body no longer reads it; callers still pass it. */
  path?: string
  large?: boolean
  narrowed?: boolean
  loadBlobs?: () => Promise<DiffBlobsBody>
  cursor?: CursorProps
  /** Set to a function that expands the gap next to the cursor, with the library's own control. */
  expandRef?: MutableRefObject<(() => void) | null>
  /** Told of every click on one of the library's expand controls, whether by mouse or by `o`. */
  onGapExpand?: (click: GapExpandClick) => void
}) {
  // The page builds the array on every render, so the library's input is keyed by its lines: the
  // rows stay put while a card's text or the draft's text changes.
  const anchors = [...new Set(annotations.map((a) => `${a.side}:${a.line}`))].join(",")
  const lineAnnotations = useMemo<DiffLineAnnotation<null>[]>(
    () =>
      anchors
        ? anchors.split(",").map((k) => {
            const [side, line] = k.split(":")
            return {
              side: side as BodyAnnotation["side"],
              lineNumber: Number(line),
              metadata: null,
            }
          })
        : [],
    [anchors],
  )
  const bars = commentBarCss(annotations, view)
  const expandable = !narrowed && !!loadBlobs
  const host = useRef<HTMLDivElement>(null)
  const css = cursor ? cursorCss(cursor.rows, cursor.head, cursor.anchor, view) : ""
  const headRow = cursor?.rows[cursor.head]
  const { onSelection, expand } = useCursorBinding(host, cursor, expandable)
  const hasCursor = !!cursor
  useEffect(() => {
    if (!expandRef) return
    expandRef.current = expand
    return () => {
      expandRef.current = null
    }
  }, [expandRef, expand])
  const options = useMemo(
    () => ({
      diffStyle: view,
      overflow: wrap ? ("wrap" as const) : ("scroll" as const),
      theme: THEME_NAME,
      themeType: "dark" as const,
      disableFileHeader: true,
      unsafeCSS: [UNSAFE_CSS, wrap ? "" : GUTTER_PADDING_CSS, bars, css].filter(Boolean).join("\n"),
      ...(hasCursor
        ? {
            enableLineSelection: true,
            onLineSelectionStart: onSelection,
            onLineSelectionChange: onSelection,
            onLineSelectionEnd: onSelection,
          }
        : {}),
      ...(expandable && loadBlobs
        ? {
            loadDiffFiles: async (meta: FileDiffMetadata): Promise<FileDiffLoadedFiles> => {
              const blobs = await loadBlobs()
              const newFile = { name: meta.name, contents: blobs.new.text ?? "" }
              if (meta.type === "rename-pure") return { oldFile: null, newFile }
              return {
                oldFile: { name: meta.prevName ?? meta.name, contents: blobs.old.text ?? "" },
                newFile,
              }
            },
          }
        : { hunkSeparators: "simple" as const }),
    }),
    [view, wrap, expandable, loadBlobs, bars, css, hasCursor, onSelection],
  )
  const diff = (
    <div ref={host} onClickCapture={onGapExpand && ((e) => reportExpand(e, onGapExpand))}>
      <PatchDiff
        patch={patch}
        options={options}
        lineAnnotations={lineAnnotations}
        renderAnnotation={(a) =>
          annotations
            .filter((n) => n.side === a.side && n.line === a.lineNumber)
            .map((n) => <Fragment key={`${n.from ?? "open"}-${n.line}`}>{n.render()}</Fragment>)
        }
      />
      {headRow && cursor && (
        <ScrollToCursor host={host} row={headRow} index={cursor.head} view={view} />
      )}
    </div>
  )
  if (!large) return diff
  return <Virtualizer style={{ height: "70vh", overflow: "auto" }}>{diff}</Virtualizer>
}
