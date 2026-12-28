import { useEffect, useState } from "react"
import type { ProjectWorktrees } from "../generated/server"
import { baseName, type Option } from "../page/agents/WorktreePicker"
import type { FetchWorktrees } from "./newSession"

const TRUNK_NAMES = ["main", "master"]

export const PROJECTS_LOAD_ERROR = "Could not load the projects."

/** Every project's folders; `trees` stays unset while they load and when they cannot be loaded. */
export function useWorktrees(fetchTrees: FetchWorktrees) {
  const [trees, setTrees] = useState<ProjectWorktrees[]>()
  const [loadError, setLoadError] = useState(false)
  useEffect(() => {
    let live = true
    fetchTrees().then(
      (list) => live && setTrees(list),
      () => live && setLoadError(true),
    )
    return () => {
      live = false
    }
  }, [fetchTrees])
  return { trees, loadError }
}

/**
 * The Worktree picker's rows for one project, and the row it starts on: the trunk worktree (main or
 * master), else the project root.
 */
export function worktreeRows(tree: ProjectWorktrees | undefined) {
  const rows: Option[] = tree
    ? [
        { key: "root", label: "Project root", path: tree.root },
        ...tree.worktrees.map((path) => ({ key: path, label: baseName(path), path })),
      ]
    : []
  const trunk = rows.find((r) => r.key !== "root" && TRUNK_NAMES.includes(r.label))
  return { rows, preselected: trunk ?? rows[0] }
}
