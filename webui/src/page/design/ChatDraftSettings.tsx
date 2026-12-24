import { Box, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import { fetchWorktrees, type FetchWorktrees } from "../../agents/newSession"
import { baseName, WorktreePicker, type Option } from "../agents/WorktreePicker"
import type { ProjectWorktrees } from "../../generated/server"
import { useLatest } from "../../hooks"
import type { ChatSettings } from "../../design/useChatDraftAutosave"

const TRUNK_NAMES = ["main", "master"]

export interface Trees {
  trees: ProjectWorktrees[]
  status: "loading" | "ready" | "failed"
}

/** The project list, empty until it arrives or if it fails. */
export function useTrees(fetchTrees: FetchWorktrees = fetchWorktrees): Trees {
  const [got, setGot] = useState<Trees>({ trees: [], status: "loading" })
  // The fetcher is fixed for the page's life.
  const latestFetch = useLatest(fetchTrees)
  useEffect(() => {
    let live = true
    latestFetch.current().then(
      (trees) => live && setGot({ trees, status: "ready" }),
      () => live && setGot({ trees: [], status: "failed" }),
    )
    return () => {
      live = false
    }
  }, [])
  return got
}

/** The project and folder pickers: the same comboboxes as the New chat dialog, in one breadcrumb row. */
export function ChatDraftCrumb({
  settings,
  trees,
  onChange,
}: {
  settings: ChatSettings
  trees: ProjectWorktrees[]
  onChange: (patch: Partial<ChatSettings>) => void
}) {
  const current = trees.find((p) => p.project === settings.project)
  const trunk = current?.worktrees.find((w) => TRUNK_NAMES.includes(baseName(w)))
  const rows: Option[] = [
    { key: "source", label: "Source folder", path: current?.root ?? "source" },
    { key: "trunk", label: "Trunk checkout", path: trunk ?? "trunk" },
    // The root and the trunk are the two rows above; every other worktree is listed by its name.
    ...(current?.worktrees ?? [])
      .filter((w) => w !== trunk && w !== current?.root)
      .map((w) => ({ key: w, label: baseName(w), path: w })),
  ]
  const creating = settings.folder === "worktree" ? settings.worktree : ""
  const picked =
    settings.folder === "dir"
      ? rows.find((r) => r.path === settings.dir)
      : (rows.find((r) => r.key === settings.folder) ?? rows[0])
  return (
    <Box display="flex" alignItems="center" gap="2" pt="2" flexShrink="0">
      <Box flex="0 1 40%" minW="0">
        <WorktreePicker
          kind="search"
          label="Project"
          hideLabel
          canCreate={false}
          rows={trees.map((p) => ({ key: p.project, label: p.project, path: "" }))}
          picked={{ key: settings.project, label: settings.project, path: "" }}
          // A picked worktree belongs to the old project.
          onPick={(o) =>
            onChange(
              settings.folder === "dir" ? { project: o.key, folder: "source" } : { project: o.key },
            )
          }
        />
      </Box>
      <Text color="text.dim" fontSize="lg" aria-hidden>
        /
      </Text>
      <Box flex="1" minW="0">
        <WorktreePicker
          kind="line"
          label="Folder"
          hideLabel
          rows={rows}
          picked={picked}
          creating={creating}
          onPick={(o) =>
            onChange(
              o.create
                ? { folder: "worktree", worktree: o.create }
                : o.key === "source" || o.key === "trunk"
                  ? { folder: o.key }
                  : { folder: "dir", dir: o.path },
            )
          }
        />
      </Box>
    </Box>
  )
}
