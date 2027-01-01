import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const FileViewerPage = lazy(() =>
  import("./FileViewerPage").then(({ FileViewerPage }) => ({ default: FileViewerPage })),
)

export function filesRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    // The splat is the absolute path of the file, without its leading slash.
    {
      path: "/files/*",
      element: <FileViewerPage fetchResolve={fetchers.fileResolve} fetchText={fetchers.fileText} />,
    },
  ]
}
