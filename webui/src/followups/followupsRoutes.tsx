import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const FollowUpsPage = lazy(() =>
  import("./FollowUpsPage").then(({ FollowUpsPage }) => ({ default: FollowUpsPage })),
)

export function followupsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/follow-ups",
      element: (
        <FollowUpsPage
          fetchList={fetchers.followUps}
          writes={{
            answer: fetchers.answerFollowUp,
            retry: fetchers.retryFollowUp,
            reopen: fetchers.reopenFollowUp,
          }}
        />
      ),
    },
  ]
}
