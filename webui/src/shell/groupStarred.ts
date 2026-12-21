import type { ListRowData, ListSection } from "../nav/JumpMenu"
import type { Workspace } from "../generated/server"

/**
 * Moves every starred row into one first "Starred" section. Rows are ordered by their workspace
 * (the active one first, then the `workspaces` order, unknown last), then by old section and position.
 */
export function groupStarred(
  sections: ListSection[],
  starredIn: Map<string, string>,
  workspace: string,
  workspaces: Workspace[],
): ListSection[] {
  if (starredIn.size === 0) return sections

  const order = [workspace, ...workspaces.map((w) => w.name).filter((n) => n !== workspace)]
  const rank = (ws: string) => {
    const i = order.indexOf(ws)
    return i < 0 ? order.length : i
  }
  const starred: ListRowData[] = sections
    .flatMap((s, si) => s.rows.map((r, ri) => ({ r, si, ri })))
    .filter(({ r }) => starredIn.has(r.key))
    .sort(
      (a, b) =>
        rank(starredIn.get(a.r.key) ?? "") - rank(starredIn.get(b.r.key) ?? "") ||
        a.si - b.si ||
        a.ri - b.ri,
    )
    .map(({ r }) => r)
  return [
    { key: "starred", title: "Starred", rows: starred },
    ...sections.map((s) => ({ ...s, rows: s.rows.filter((r) => !starredIn.has(r.key)) })),
  ]
}
