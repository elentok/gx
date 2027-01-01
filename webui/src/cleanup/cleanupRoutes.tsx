import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const CleanupPage = lazy(() =>
  import("./CleanupPage").then(({ CleanupPage }) => ({ default: CleanupPage })),
)

export function cleanupRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/cleanup",
      element: (
        <CleanupPage
          fetchCleanup={fetchers.cleanup}
          postCleanup={fetchers.cleanupWrite}
          postClean={fetchers.cleanupClean}
          startScan={fetchers.cleanupScan}
        />
      ),
    },
  ]
}
