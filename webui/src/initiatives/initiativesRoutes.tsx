import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const InitiativesPage = lazy(() =>
  import("./InitiativesPage").then(({ InitiativesPage }) => ({ default: InitiativesPage })),
)
const InitiativePage = lazy(() =>
  import("./InitiativePage").then(({ InitiativePage }) => ({ default: InitiativePage })),
)

export function initiativesRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    { path: "/initiatives", element: <InitiativesPage fetchList={fetchers.initiatives} /> },
    // An Initiative's address holds a colon (project:slug), so it arrives as the splat.
    { path: "/initiatives/*", element: <InitiativePage fetchDetail={fetchers.initiative} /> },
  ]
}
