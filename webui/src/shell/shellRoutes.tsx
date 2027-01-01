// The shell around page routes. It imports no page, so a test can build a router from only the
// routes it needs.
import { replace, type RouteObject } from "react-router"
import { noteCatchAll } from "../routeSpans"
import type { RouteFetchers } from "../routes"
import { AppShell } from "./AppShell"

// An unknown path lands on /epics, which reports no span.
export const catchAllRoute: RouteObject = {
  path: "*",
  loader: () => {
    noteCatchAll()
    return replace("/epics")
  },
}

export function shellRoutes(
  fetchers: RouteFetchers,
  ...lists: ((fetchers: RouteFetchers) => RouteObject[])[]
): RouteObject[] {
  return [
    {
      element: <AppShell fetchEpicList={fetchers.epicList} fetchFollowUps={fetchers.followUps} />,
      children: lists.flatMap((list) => list(fetchers)),
    },
    catchAllRoute,
  ]
}
