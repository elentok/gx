import type { BodyAnnotation } from "./DiffBody"
import { annotationRows, type Row, type Side } from "./rowModel"

/**
 * The comment being written. It records the file, part, side, lines and quoted lines when the box
 * opens and saves against them, whatever a refetch does to the rows afterwards.
 */
export type CommentDraft = {
  file: string
  part: number
  side: Side
  start: number
  end: number
  quoted: string[]
  /** The part's own commit, for a narrowed view. */
  commit?: string
  text: string
  error?: string
  saving: boolean
  /** Bumped by `c` / `Enter` on the draft's lines, to focus the textarea again. */
  focusTick: number
}

/**
 * The text of lines `start..end` on one side. Lines of expanded gaps are not in a patch, so those
 * come from `file`, the side's full content.
 */
export function quotedLines(
  patch: string,
  side: Side,
  start: number,
  end: number,
  file?: string,
): string[] {
  const inPatch = new Map<number, string>()
  let oldN = 0
  let newN = 0
  let inHunk = false
  for (const line of patch.split("\n")) {
    const h = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/.exec(line)
    if (h) {
      oldN = Number(h[1])
      newN = Number(h[2])
      inHunk = true
      continue
    }
    // Before the first hunk, or a "\ No newline" marker: no line number moves.
    if (!inHunk || line.startsWith("\\")) continue
    const mark = line[0]
    const here = side === "old" ? oldN : newN
    const onSide = mark === " " || mark === (side === "old" ? "-" : "+")
    if (onSide && here >= start && here <= end) inPatch.set(here, line.slice(1))
    if (mark === " " || mark === "-") oldN++
    if (mark === " " || mark === "+") newN++
  }
  const fileLines = file === undefined ? [] : file.replace(/\n$/, "").split("\n")
  const out: string[] = []
  for (let n = start; n <= end; n++) {
    const text = inPatch.get(n) ?? fileLines[n - 1]
    if (text !== undefined) out.push(text)
  }
  return out
}

const libSide = (side: Side) => (side === "old" ? "deletions" : "additions")

/**
 * Where the box is drawn: under the recorded last line while that line exists, else under the last
 * row of its part. Undefined when the part has no rows.
 */
export function boxAnchor(
  rows: readonly Row[],
  d: CommentDraft,
): Pick<BodyAnnotation, "side" | "line"> | undefined {
  const hit = annotationRows(rows, [{ side: d.side, line: d.end }]).some(
    (i) => rows[i].part === d.part,
  )
  if (hit) return { side: libSide(d.side), line: d.end }
  const mine = rows.filter((r) => r.part === d.part)
  const last = mine[mine.length - 1]
  if (!last) return undefined
  const deleted = last.kind === "deleted"
  const line = deleted ? last.oldLine : last.newLine
  return line === null ? undefined : { side: deleted ? "deletions" : "additions", line }
}

export function boxHeading(d: CommentDraft): string {
  const lines = d.start === d.end ? `line ${d.start}` : `lines ${d.start}-${d.end}`
  return `Comment on ${d.file}, ${d.side} side, ${lines}`
}
