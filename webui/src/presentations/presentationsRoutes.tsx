import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const PresentationPage = lazy(() =>
  import("./PresentationPage").then(({ PresentationPage }) => ({ default: PresentationPage })),
)
const PresentationsPage = lazy(() =>
  import("./PresentationsPage").then(({ PresentationsPage }) => ({ default: PresentationsPage })),
)

export function presentationsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/presentations",
      element: <PresentationsPage fetchList={fetchers.presentations} />,
    },
    {
      path: "/presentations/:address",
      element: (
        <PresentationPage
          fetchPresentation={fetchers.presentation}
          fetchChat={fetchers.chat}
          fetchScreen={fetchers.screen}
        />
      ),
    },
  ]
}
