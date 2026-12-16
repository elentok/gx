import type { SelectedLineRange, SelectionSide } from "@pierre/diffs"
import { type RefObject, useCallback, useMemo } from "react"
import { useLatest } from "../hooks"
import type { CursorProps } from "./DiffBody"
import type { Row } from "./rowModel"

/** The page's cursor over every row of the open file; `head` and `anchor` index into `rows`. */
export type PageCursor = {
  rows: readonly Row[]
  head: number
  anchor: number | null
  select: (anchor: number, head: number) => void
}

type PartRows = { rows: Row[]; offset: number }

/** The rows of each part with the index of its first row; a part's rows are contiguous. */
export function usePartRows(rows: readonly Row[] | undefined): Map<number, PartRows> {
  return useMemo(() => {
    const out = new Map<number, PartRows>()
    rows?.forEach((r, i) => {
      const group = out.get(r.part) ?? { rows: [], offset: i }
      group.rows.push(r)
      out.set(r.part, group)
    })
    return out
  }, [rows])
}

/** The cursor as one part sees it: its rows only, and positions among them (-1 / null outside it). */
export function partCursor(
  cursor: PageCursor,
  group: PartRows | undefined,
  part: number,
): CursorProps {
  const rows = group?.rows ?? []
  const offset = group?.offset ?? 0
  const local = (i: number) => (i >= offset && i < offset + rows.length ? i - offset : null)
  return {
    rows,
    head: local(cursor.head) ?? -1,
    anchor: cursor.anchor === null ? null : local(cursor.anchor),
    part,
    select: (a, h) => cursor.select(a + offset, h + offset),
  }
}

/** What a body does for its cursor: map a mouse selection to rows, and expand the gap beside the head. */
export function useCursorBinding(
  host: RefObject<HTMLElement | null>,
  cursor: CursorProps | undefined,
  expandable: boolean,
) {
  const state = useLatest({ cursor, expandable })
  const onSelection = useCallback((range: SelectedLineRange | null) => {
    const { cursor } = state.current
    if (!range || !cursor) return
    const at = (side: SelectionSide, line: number) =>
      cursor.rows.findIndex((r) =>
        side === "deletions"
          ? r.kind !== "added" && r.oldLine === line
          : r.kind !== "deleted" && r.newLine === line,
      )
    const a = at(range.side ?? "additions", range.start)
    const h = at(range.endSide ?? range.side ?? "additions", range.end)
    if (a !== -1 && h !== -1) cursor.select(a, h)
  }, [])
  const expand = useCallback(() => {
    const { cursor, expandable } = state.current
    const row = cursor?.rows[cursor.head]
    if (!expandable || !cursor || !row) return
    const root = host.current?.querySelector("diffs-container")?.shadowRoot
    // The library sets the index on the separator row: h before hunk h, h + 1 after it.
    const control = (i: number, dir: "up" | "down") => {
      const buttons = [
        ...(root?.querySelectorAll<HTMLElement>(
          `[data-expand-index="${i}"] [data-expand-button]`,
        ) ?? []),
      ]
      return buttons.find((b) => b.hasAttribute(`data-expand-${dir}`)) ?? buttons[0]
    }
    const mine = cursor.rows.filter((r) => r.hunk === row.hunk && r.gap === row.gap)
    const above = mine.indexOf(row) < mine.length / 2
    const gaps = [control(row.hunk, "up"), control(row.hunk + 1, "down")]
    ;(above ? (gaps[0] ?? gaps[1]) : (gaps[1] ?? gaps[0]))?.click()
  }, [host])
  return { onSelection, expand }
}
