// Pure row model for the Diff page cursor. No React, no DOM, no diff library: rows come from the
// patch text, parsed like `lineAnchors` in DiffBody.tsx. Rows are listed in cursor order, which is
// the same for Unified and Split: in a change block, deleted lines first, then added lines.

export type Side = "old" | "new"
export type RowKind = "deleted" | "added" | "context"

export interface Row {
  file: string
  part: number
  /** A context row counts as the new side; its old number is in `oldLine`. */
  side: Side
  oldLine: number | null
  newLine: number | null
  kind: RowKind
  /** "expanded" for a line that came from an expanded gap. */
  gap: "none" | "expanded"
  /** Index of the hunk the row sits in; an expanded gap row carries its gap index. */
  hunk: number
  /** Screen row in Split view. A deleted and an added line drawn side by side share one number. */
  splitRow: number
}

export interface BuildInput {
  file: string
  part: number
  patch: string
  /** Binary and image files have no rows. */
  binary?: boolean
  /**
   * What the Person expanded, by gap. Gap 0 is before the first hunk, gap i is between hunk i-1 and
   * hunk i, and gap N (the hunk count) is after the last hunk.
   */
  expandedGaps?: ReadonlyMap<number, GapRegion>
  /** Line count of the new file; needed to give rows to an expanded trailing gap. */
  newLineCount?: number
}

/** Lines the library revealed in a gap: from its start (below the hunk above) and from its end. */
export interface GapRegion {
  fromStart: number
  fromEnd: number
}

/** How many lines one click on a separator reveals; the library's `expansionLineCount` default. */
export const EXPANSION_LINE_COUNT = 100

/** The regions of one file, keyed by `part:gap`. */
export type Expansions = ReadonlyMap<string, GapRegion>

/** Mirrors `DiffHunksRenderer.expandHunk`: up grows the start, down the end, both and all grow both. */
export function expandGap(
  prev: Expansions,
  part: number,
  click: { gap: number; direction: "up" | "down" | "both" | "all" },
): Expansions {
  const key = `${part}:${click.gap}`
  const cur = prev.get(key) ?? { fromStart: 0, fromEnd: 0 }
  const by = click.direction === "all" ? Infinity : EXPANSION_LINE_COUNT
  const grows = (side: "up" | "down") =>
    click.direction === side || click.direction === "both" || click.direction === "all"
  return new Map(prev).set(key, {
    fromStart: cur.fromStart + (grows("up") ? by : 0),
    fromEnd: cur.fromEnd + (grows("down") ? by : 0),
  })
}

/** The model inputs for each part of a file. */
export function partInputs(
  file: string,
  patches: readonly string[],
  expansions: Expansions,
  newLineCount?: number,
): BuildInput[] {
  return patches.map((patch, part) => {
    const gaps = new Map<number, GapRegion>()
    for (const [key, region] of expansions) {
      const [p, g] = key.split(":").map(Number)
      if (p === part) gaps.set(g, region)
    }
    return { file, part, patch, expandedGaps: gaps, newLineCount }
  })
}

/** The server's cap on quoted lines. */
export const MAX_RANGE_ROWS = 200

const HUNK = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/

export function buildRows(input: BuildInput): Row[] {
  if (input.binary) return []
  const { file, part, expandedGaps } = input
  const rows: Row[] = []
  let split = 0
  let dels: Row[] = []
  let adds: Row[] = []
  let oldN = 1
  let newN = 1
  let hunks = 0
  let inHunk = false

  const row = (
    kind: RowKind,
    gap: Row["gap"],
    oldLine: number | null,
    newLine: number | null,
  ): Row => ({
    file,
    part,
    side: kind === "deleted" ? "old" : "new",
    oldLine,
    newLine,
    kind,
    gap,
    // Inside a hunk `hunks` is already one past its index; a gap row is built before the bump.
    hunk: gap === "expanded" ? hunks : Math.max(0, hunks - 1),
    splitRow: 0,
  })
  const flush = () => {
    for (const block of [dels, adds]) {
      for (const [i, r] of block.entries()) r.splitRow = split + i
    }
    rows.push(...dels, ...adds)
    split += Math.max(dels.length, adds.length)
    dels = []
    adds = []
  }
  const gap = (index: number, count: number) => {
    const region = expandedGaps?.get(index)
    if (!region) return
    const start = Math.min(region.fromStart, count)
    const end = Math.min(region.fromEnd, count - start)
    const offsets = [
      ...Array.from({ length: start }, (_, k) => k),
      ...Array.from({ length: end }, (_, k) => count - end + k),
    ]
    for (const k of offsets) {
      const r = row("context", "expanded", oldN + k, newN + k)
      r.splitRow = split++
      rows.push(r)
    }
  }

  for (const line of input.patch.split("\n")) {
    const h = HUNK.exec(line)
    if (h) {
      flush()
      gap(hunks, Math.max(0, Number(h[1]) - oldN))
      hunks++
      oldN = Number(h[1])
      newN = Number(h[2])
      inHunk = true
      continue
    }
    // Before the first hunk, or a "\ No newline" marker: no line number moves.
    if (!inHunk || line.startsWith("\\")) continue
    if (line.startsWith("+")) {
      adds.push(row("added", "none", null, newN++))
    } else if (line.startsWith("-")) {
      dels.push(row("deleted", "none", oldN++, null))
    } else if (line.startsWith(" ")) {
      flush()
      const r = row("context", "none", oldN++, newN++)
      r.splitRow = split++
      rows.push(r)
    }
  }
  flush()
  if (hunks > 0 && input.newLineCount !== undefined) {
    gap(hunks, Math.max(0, input.newLineCount - (newN - 1)))
  }
  return rows
}

/** The model for a file: the rows of every narrowed part, in commit order. */
export function buildModel(inputs: BuildInput[]): Row[] {
  return inputs.flatMap(buildRows)
}

/** Move the cursor one row. A collapsed gap has no row, so it is skipped. Stays put at an end. */
export function walk(rows: readonly Row[], index: number, delta: 1 | -1): number {
  const next = index + delta
  return next < 0 || next >= rows.length ? index : next
}

export function rangeSide(anchor: Row): Side {
  return anchor.kind === "deleted" ? "old" : "new"
}

function onSide(row: Row, side: Side): boolean {
  return side === "old" ? row.kind !== "added" : row.kind !== "deleted"
}

function lineOn(row: Row, side: Side): number {
  return (side === "old" ? row.oldLine : row.newLine) as number
}

/**
 * Move the range head one row. Returns the new head index, or null when the range must not grow:
 * the end of the rows, another part or file, a row of the other side, or the 200-row cap.
 */
export function growRange(
  rows: readonly Row[],
  anchor: number,
  head: number,
  delta: 1 | -1,
): number | null {
  const next = head + delta
  const a = rows[anchor]
  const n = rows[next]
  if (!a || !n || n.file !== a.file || n.part !== a.part) return null
  if (!onSide(n, rangeSide(a))) return null
  if (Math.abs(next - anchor) + 1 > MAX_RANGE_ROWS) return null
  return next
}

/** A dragged head, clamped to the nearest head the keys could reach. */
export function clampHead(rows: readonly Row[], anchor: number, target: number): number {
  const dir = target >= anchor ? 1 : -1
  let head = anchor
  while (head !== target) {
    const next = growRange(rows, anchor, head, dir)
    if (next === null) break
    head = next
  }
  return head
}

/** The side and the first and last line of a range, in that side's numbers. */
export function rangeLines(rows: readonly Row[], anchor: number, head: number) {
  const side = rangeSide(rows[anchor])
  const [lo, hi] = anchor <= head ? [anchor, head] : [head, anchor]
  return { side, start: lineOn(rows[lo], side), end: lineOn(rows[hi], side) }
}

/** After a refetch: the row at (side, line), or the nearest row on that side. -1 when none. */
export function nearestRow(rows: readonly Row[], side: Side, line: number): number {
  let best = -1
  let bestDist = Infinity
  rows.forEach((r, i) => {
    if (!onSide(r, side)) return
    const dist = Math.abs(lineOn(r, side) - line)
    if (dist < bestDist) {
      best = i
      bestDist = dist
    }
  })
  return best
}

/** Indexes of the rows that hold an annotation (the composer or a saved card). */
export function annotationRows(
  rows: readonly Row[],
  annotated: ReadonlyArray<{ side: Side; line: number }>,
): number[] {
  const out: number[] = []
  rows.forEach((r, i) => {
    if (annotated.some((a) => onSide(r, a.side) && lineOn(r, a.side) === a.line)) out.push(i)
  })
  return out
}
