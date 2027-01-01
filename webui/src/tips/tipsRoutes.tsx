import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const TipsPage = lazy(() => import("./TipsPage").then(({ TipsPage }) => ({ default: TipsPage })))

export function tipsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [{ path: "/tips", element: <TipsPage fetchTips={fetchers.tips} /> }]
}
