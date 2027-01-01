import { lazy } from "react"
import type { RouteObject } from "react-router"
import { EpicRoute } from "../epic/epicRoutes"
import type { RouteFetchers } from "../routes"

const ArchivePage = lazy(() =>
  import("./ArchivePage").then(({ ArchivePage }) => ({ default: ArchivePage })),
)

export function archiveRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    { path: "/archive", element: <ArchivePage fetchList={fetchers.archived} /> },
    {
      path: "/archive/*",
      element: (
        <EpicRoute readOnly fetchDetail={fetchers.archivedEpic} fetchList={fetchers.epicList} />
      ),
    },
  ]
}
