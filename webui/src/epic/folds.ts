import type { EpicDetailRow } from "./detail"
import { indentRows, isFolded, MAX_INDENT } from "./rows"

export type FoldItem =
  | { kind: "row"; row: EpicDetailRow; indent: number }
  | {
      kind: "fold"
      key: string // address of the first sibling of the folded run
      indent: number // the indent of the siblings it hides
      open: boolean
      hidden: string[] // every ticket it hides, forks included; N is hidden.length
      reveals: string[] // the rows that one click puts on screen
    }

// A run of more than this many closed siblings folds.
const LONGEST_OPEN_RUN = 3

interface Drawn {
  items: FoldItem[]
  shut: string[] // the rows on screen with every fold in `items` closed
}

const join = (parts: Drawn[]): Drawn => ({
  items: parts.flatMap((p) => p.items),
  shut: parts.flatMap((p) => p.shut),
})

// The list the epic page draws. The rows arrive in run order, and siblings keep it.
export function foldRows(rows: EpicDetailRow[], revealed: ReadonlySet<string>): FoldItem[] {
  // A finished epic is read as history, so nothing folds.
  if (rows.every(isFolded)) return indentRows(rows).map((r) => ({ kind: "row", ...r }))

  const addresses = new Set(rows.map((r) => r.address))
  const forks = new Map<string, EpicDetailRow[]>()
  const roots: EpicDetailRow[] = []
  for (const row of rows) {
    if (!row.parent || !addresses.has(row.parent)) roots.push(row)
    else forks.set(row.parent, [...(forks.get(row.parent) ?? []), row])
  }
  const forksOf = (row: EpicDetailRow) => forks.get(row.address) ?? []
  const family = (row: EpicDetailRow): string[] => [row.address, ...forksOf(row).flatMap(family)]
  const isClosed = (row: EpicDetailRow): boolean => isFolded(row) && forksOf(row).every(isClosed)

  const drawTicket = (row: EpicDetailRow, depth: number): Drawn => {
    const below = drawLevel(forksOf(row), depth + 1)
    const indent = Math.min(depth, MAX_INDENT)
    return {
      items: [{ kind: "row", row, indent }, ...below.items],
      shut: [row.address, ...below.shut],
    }
  }

  const drawRun = (run: EpicDetailRow[], depth: number): Drawn => {
    const tickets = (list: EpicDetailRow[]) => join(list.map((r) => drawTicket(r, depth)))
    if (run.length <= LONGEST_OPEN_RUN) return tickets(run)
    const first = drawTicket(run[0], depth)
    const last = drawTicket(run[run.length - 1], depth)
    // The middle tickets do not fold again as a run of their own; only their forks do.
    const middle = tickets(run.slice(1, -1))
    const hidden = run.slice(1, -1).flatMap(family)
    const open = hidden.some((a) => revealed.has(a))
    const fold: FoldItem = {
      kind: "fold",
      key: run[0].address,
      indent: Math.min(depth, MAX_INDENT),
      open,
      hidden,
      reveals: middle.shut,
    }
    return {
      items: [...first.items, fold, ...(open ? middle.items : []), ...last.items],
      shut: [...first.shut, ...last.shut],
    }
  }

  const drawLevel = (siblings: EpicDetailRow[], depth: number): Drawn => {
    const parts: Drawn[] = []
    let run: EpicDetailRow[] = []
    for (const row of siblings) {
      if (isClosed(row)) {
        run.push(row)
        continue
      }
      parts.push(drawRun(run, depth), drawTicket(row, depth))
      run = []
    }
    parts.push(drawRun(run, depth))
    return join(parts)
  }

  return drawLevel(roots, 0).items
}

// Closing removes every hidden address, so the nested folds close with the outer one.
export function toggleFold(
  revealed: ReadonlySet<string>,
  fold: Extract<FoldItem, { kind: "fold" }>,
): Set<string> {
  const next = new Set(revealed)
  if (fold.open) for (const address of fold.hidden) next.delete(address)
  else for (const address of fold.reveals) next.add(address)
  return next
}
