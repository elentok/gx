import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const StatsPage = lazy(() =>
  import("./StatsPage").then(({ StatsPage }) => ({ default: StatsPage })),
)

export function statsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/stats/:section?",
      element: (
        <StatsPage
          fetchSpend={fetchers.spend}
          fetchSessions={fetchers.spendSessions}
          fetchStats={fetchers.stats}
          fetchEpics={fetchers.epicList}
          fetchPins={fetchers.statsPins}
          postPin={fetchers.postStatsPin}
        />
      ),
    },
  ]
}
