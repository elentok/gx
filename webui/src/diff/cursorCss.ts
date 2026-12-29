import type { BodyAnnotation } from "./DiffBody"
import { rangeSide, type Row } from "./rowModel"

// The tint and bar come from the app's blue token, never a raw colour. Pierre's own selection is
// never used: gx draws the cursor and the range itself, so Split view tints only the range's side.
const BLUE = "var(--chakra-colors-tone-running-fg)"
const TINT = `color-mix(in srgb, ${BLUE} 16%, transparent)`
const BAR = `color-mix(in srgb, ${BLUE} 28%, transparent)`

const KIND_TYPE = { deleted: "change-deletion", added: "change-addition", context: "context" }

const unifiedCell = (attr: "data-line" | "data-alt-line", n: number | null, type: string) =>
  `[data-unified] [${attr}="${n}"][data-line-type="${type}"]`

const splitCell = (column: "data-deletions" | "data-additions", n: number | null) =>
  `[${column}] [data-line="${n}"]`

/** The selector of a row's cell inside Pierre's shadow root. */
export function cellSelector(row: Row, view: "split" | "unified", side = row.side): string {
  if (view === "unified") {
    const n = row.kind === "deleted" ? row.oldLine : row.newLine
    const type = row.gap === "expanded" ? "context-expanded" : KIND_TYPE[row.kind]
    return unifiedCell("data-line", n, type)
  }
  return side === "old"
    ? splitCell("data-deletions", row.oldLine)
    : splitCell("data-additions", row.newLine)
}

// The saved-Comment bar uses the app's purple (the design kind's token), never a raw colour.
const PURPLE = "var(--chakra-colors-kind-design-fg)"

/** Every cell one line of one side can be drawn as. */
function sideLine(side: BodyAnnotation["side"], n: number, view: "split" | "unified"): string {
  if (view === "split")
    return splitCell(side === "deletions" ? "data-deletions" : "data-additions", n)
  // Pierre draws a unified context row once, from the new side: `data-line` is its new number and
  // `data-alt-line` its old one (@pierre/diffs utils/processLine and renderDiffWithHighlighter).
  const changed = side === "deletions" ? "change-deletion" : "change-addition"
  const contextAttr = side === "deletions" ? "data-alt-line" : "data-line"
  return [
    unifiedCell("data-line", n, changed),
    unifiedCell(contextAttr, n, "context"),
    unifiedCell(contextAttr, n, "context-expanded"),
  ].join(", ")
}

/** The purple bar on every line a saved Comment covers. */
export function commentBarCss(
  annotations: readonly BodyAnnotation[],
  view: "split" | "unified",
): string {
  const out: string[] = []
  for (const a of annotations) {
    if (a.from === undefined) continue
    for (let n = a.from; n <= a.line; n++) {
      out.push(`${sideLine(a.side, n, view)} { box-shadow: inset 3px 0 0 ${PURPLE}; }`)
    }
  }
  return out.join("\n")
}

/** CSS for one part: `rows` are that part's rows; `head` and `anchor` index into them (or are -1/null). */
export function cursorCss(
  rows: readonly Row[],
  head: number,
  anchor: number | null,
  view: "split" | "unified",
): string {
  if (!rows[head]) return ""
  const out: string[] = []
  if (anchor !== null && rows[anchor]) {
    const side = rangeSide(rows[anchor])
    const [lo, hi] = anchor <= head ? [anchor, head] : [head, anchor]
    for (const r of rows.slice(lo, hi + 1)) {
      out.push(`${cellSelector(r, view, side)} { background-color: ${TINT}; }`)
    }
  }
  out.push(
    `${cellSelector(rows[head], view)} { background-color: ${BAR}; box-shadow: inset 3px 0 0 ${BLUE}; }`,
  )
  return out.join("\n")
}
