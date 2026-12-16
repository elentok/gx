import { useCallback, useMemo, useState } from "react"
import { useLatest, useOnChange } from "../hooks"
import { isTextTarget } from "../shell/keys"
import { clampHead, growRange, MAX_RANGE_ROWS, nearestRow, type Row, walk } from "./rowModel"

/**
 * The cursor and the range live above the diff body so they survive a refetch that unmounts it.
 * They hold rows by identity (part, side, line), not by index: a refetch brings new rows, and the
 * index is found again, or moves to the nearest row on the same side when the old row is gone.
 */
type Held = { head: Row; anchor: Row | null }

const same = (a: Row, b: Row) =>
  a.file === b.file &&
  a.part === b.part &&
  a.kind === b.kind &&
  a.oldLine === b.oldLine &&
  a.newLine === b.newLine

function find(rows: readonly Row[], held: Row): number {
  const at = rows.findIndex((r) => same(r, held))
  if (at !== -1) return at
  const line = held.side === "old" ? held.oldLine : held.newLine
  return nearestRow(rows, held.side, line as number)
}

export type CursorMode = "diff" | "range"

export interface DiffCursor {
  /** Index of the cursor row in `rows`, or -1 when the file has no rows. */
  head: number
  /** Index of the range anchor, or null when no range is open. */
  anchor: number | null
  mode: CursorMode
  /** True after a key hit the 200-row stop. */
  limit: boolean
  /** Mouse selection: the same state the keys write. */
  select: (anchor: number, head: number) => void
}

export function useDiffCursor(
  rows: readonly Row[],
  file: string | undefined,
  onExpand?: () => void,
): DiffCursor & { onKey: (e: KeyboardEvent) => boolean } {
  const [held, setHeld] = useState<Held | null>(null)
  const [limit, setLimit] = useState(false)
  // A file starts on its first row, whether it was opened by a pick, `n` or `p`.
  useOnChange(file, () => {
    setHeld(null)
    setLimit(false)
    return undefined
  })

  const mine = held && held.head.file === file ? held : null
  const { head, anchor } = useMemo(() => {
    if (rows.length === 0) return { head: -1, anchor: null }
    return {
      head: mine ? find(rows, mine.head) : 0,
      anchor: mine?.anchor ? find(rows, mine.anchor) : null,
    }
  }, [rows, mine])

  const latest = useLatest({ rows, head, anchor, onExpand })

  const select = useCallback((a: number, h: number) => {
    const { rows } = latest.current
    if (!rows[a] || !rows[h]) return
    const to = clampHead(rows, a, h)
    // A drag that the clamp cut short shows the same hint as a key at the stop.
    setLimit(to !== h)
    setHeld({ head: rows[to], anchor: rows[a] })
  }, [])

  /** Returns true when the key was this handler's. */
  const onKey = useCallback((e: KeyboardEvent): boolean => {
    const { rows, head, anchor, onExpand } = latest.current
    // A collapsed file has no rows yet, and `o` loads it.
    if (e.key === "o") {
      onExpand?.()
      return true
    }
    if (rows.length === 0 || head === -1) return false
    const down = e.key === "j" || e.key === "J" || e.key === "ArrowDown"
    const up = e.key === "k" || e.key === "K" || e.key === "ArrowUp"
    const hold = (h: number, a: number | null) =>
      setHeld({ head: rows[h], anchor: a === null ? null : rows[a] })
    if (down || up) {
      const delta = down ? 1 : -1
      const extend = e.shiftKey || e.key === "J" || e.key === "K" || anchor !== null
      e.preventDefault()
      if (!extend) {
        setLimit(false)
        hold(walk(rows, head, delta), null)
        return true
      }
      const from = anchor ?? head
      const next = growRange(rows, from, head, delta)
      if (next === null) {
        setLimit(Math.abs(head - from) + 1 >= MAX_RANGE_ROWS && (head - from) * delta >= 0)
        hold(head, from)
        return true
      }
      setLimit(false)
      hold(next, from)
      return true
    }
    if (e.key === "v") {
      setLimit(false)
      hold(head, anchor === null ? head : null)
      return true
    }
    if (e.key === "Escape" && anchor !== null) {
      setLimit(false)
      hold(head, null)
      return true
    }
    return false
  }, [])

  return { head, anchor, mode: anchor === null ? "diff" : "range", limit, select, onKey }
}

/** The keys the Diff page handler leaves alone, whatever the key. */
export function skipsKeys(e: KeyboardEvent): boolean {
  if (e.metaKey || e.ctrlKey || e.altKey || isTextTarget(e.target)) return true
  return document.querySelector('[role="dialog"], [aria-modal="true"]') !== null
}
