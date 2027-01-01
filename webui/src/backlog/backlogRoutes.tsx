import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const BacklogPage = lazy(() =>
  import("./BacklogPage").then(({ BacklogPage }) => ({ default: BacklogPage })),
)

export function backlogRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/backlog",
      element: (
        <BacklogPage
          fetchList={fetchers.backlog}
          start={fetchers.startDesign}
          finish={fetchers.finishMove}
        />
      ),
    },
  ]
}
