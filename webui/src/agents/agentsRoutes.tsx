import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const AgentsPage = lazy(() =>
  import("./AgentsPage").then(({ AgentsPage }) => ({ default: AgentsPage })),
)

export function agentsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    // "/agents/*" also matches "/agents"; the splat is the session label.
    {
      path: "/agents/*",
      element: (
        <AgentsPage
          fetchChat={fetchers.chat}
          fetchScreen={fetchers.screen}
          fetchSubagentChat={fetchers.subagentChat}
          postSubagentWatch={fetchers.subagentWatch}
        />
      ),
    },
  ]
}
