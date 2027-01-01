import { useParams, type RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"
import { MapPage } from "./MapPage"

function MapRoute({ fetchers, archived }: { fetchers: RouteFetchers; archived: boolean }) {
  const address = useParams()["*"] ?? ""
  return (
    <MapPage
      key={`${archived}/${address}`}
      address={address}
      archived={archived}
      fetchDetail={archived ? fetchers.archivedEpic : fetchers.epic}
      fetchOtherDetail={archived ? fetchers.epic : fetchers.archivedEpic}
      fetchImages={fetchers.mapImages}
      fetchList={fetchers.epicList}
    />
  )
}

export function mapRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    { path: "/map/*", element: <MapRoute fetchers={fetchers} archived={false} /> },
    { path: "/archive-map/*", element: <MapRoute fetchers={fetchers} archived /> },
  ]
}
