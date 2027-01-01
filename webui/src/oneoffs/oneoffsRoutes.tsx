import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const OneOffsPage = lazy(() =>
  import("./OneOffsPage").then(({ OneOffsPage }) => ({ default: OneOffsPage })),
)

export function oneoffsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [{ path: "/one-offs", element: <OneOffsPage fetchList={fetchers.oneOffs} /> }]
}
