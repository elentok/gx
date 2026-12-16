import { rangeSide, type Row } from "./rowModel"

// The tint and bar come from the app's blue token, never a raw colour. Pierre's own selection is
// never used: gx draws the cursor and the range itself, so Split view tints only the range's side.
const BLUE = "var(--chakra-colors-tone-running-fg)"
const TINT = `color-mix(in srgb, ${BLUE} 16%, transparent)`
const BAR = `color-mix(in srgb, ${BLUE} 28%, transparent)`

const KIND_TYPE = { deleted: "change-deletion", added: "change-addition", context: "context" }

/** The selector of a row's cell inside Pierre's shadow root. */
export function cellSelector(row: Row, view: "split" | "unified", side = row.side): string {
  if (view === "unified") {
    const n = row.kind === "deleted" ? row.oldLine : row.newLine
    const type = row.gap === "expanded" ? "context-expanded" : KIND_TYPE[row.kind]
    return `[data-unified] [data-line="${n}"][data-line-type="${type}"]`
  }
  const col = side === "old" ? "[data-deletions]" : "[data-additions]"
  return `${col} [data-line="${side === "old" ? row.oldLine : row.newLine}"]`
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
