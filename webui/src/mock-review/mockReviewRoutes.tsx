import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const MockReviewPage = lazy(() =>
  import("./MockReviewPage").then(({ MockReviewPage }) => ({ default: MockReviewPage })),
)

export function mockReviewRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/e/:address/mock-review",
      element: (
        <MockReviewPage
          fetchReview={fetchers.mockReview}
          saveAnswer={fetchers.mockAnswer}
          finishReview={fetchers.mockFinish}
          saveMark={fetchers.mockMark}
        />
      ),
    },
  ]
}
