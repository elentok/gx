import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"
import { EpicsPage } from "./EpicsPage"

export function epicsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/epics",
      element: (
        <EpicsPage
          fetchList={fetchers.epicList}
          fetchChecks={fetchers.checksStatus}
          saveChecks={fetchers.saveChecks}
        />
      ),
    },
  ]
}
