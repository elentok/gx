import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const ProjectsPage = lazy(() =>
  import("./ProjectsPage").then(({ ProjectsPage }) => ({ default: ProjectsPage })),
)

export function projectsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/projects",
      element: (
        <ProjectsPage
          fetchList={fetchers.projects}
          fetchChecks={fetchers.checksStatus}
          saveChecks={fetchers.saveChecks}
        />
      ),
    },
  ]
}
