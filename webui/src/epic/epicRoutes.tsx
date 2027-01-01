import { lazy } from "react"
import { useParams, type RouteObject } from "react-router"
import type { FetchEpicList } from "../epics/list"
import type { OpenDesign } from "../design/open"
import type { RouteFetchers } from "../routes"
import type { FetchEpicDetail } from "./detail"
import type { FixAgent } from "./fixAgent"

const EpicPage = lazy(() => import("./EpicPage").then(({ EpicPage }) => ({ default: EpicPage })))

export function EpicRoute({
  fetchDetail,
  fetchList,
  openDesign,
  fixAgent,
  readOnly,
  fetchArchived,
}: {
  fetchDetail?: FetchEpicDetail
  fetchList?: FetchEpicList
  openDesign?: OpenDesign
  fixAgent?: FixAgent
  readOnly?: boolean
  fetchArchived?: FetchEpicDetail
}) {
  return (
    <EpicPage
      readOnly={readOnly}
      fetchArchived={fetchArchived}
      address={useParams()["*"] ?? ""}
      fetchDetail={fetchDetail}
      fetchList={fetchList}
      openDesign={openDesign}
      fixAgent={fixAgent}
    />
  )
}

export function epicRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/e/*",
      element: (
        <EpicRoute
          fetchDetail={fetchers.epic}
          fetchArchived={fetchers.archivedEpic}
          fetchList={fetchers.epicList}
          openDesign={fetchers.openDesign}
          fixAgent={fetchers.fixAgent}
        />
      ),
    },
  ]
}
