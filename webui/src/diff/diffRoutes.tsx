import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const DiffPage = lazy(() => import("./DiffPage").then(({ DiffPage }) => ({ default: DiffPage })))

export function diffRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/diff",
      element: (
        <DiffPage
          fetchFiles={fetchers.diffFiles}
          fetchPatch={fetchers.diffPatch}
          fetchCommits={fetchers.diffCommits}
          fetchWorktree={fetchers.diffWorktree}
          fetchCommitPatches={fetchers.diffCommitPatches}
          fetchEpic={fetchers.epic}
          fetchArchivedEpic={fetchers.archivedEpic}
          addComment={fetchers.diffAddComment}
          fetchComments={fetchers.diffComments}
        />
      ),
    },
  ]
}
