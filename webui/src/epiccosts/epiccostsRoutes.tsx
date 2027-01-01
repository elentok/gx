import { useParams, type RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"
import { EpicCostsPage } from "./EpicCostsPage"

function CostsRoute({ fetchers }: { fetchers: RouteFetchers }) {
  const address = useParams()["*"] ?? ""
  return <EpicCostsPage key={address} address={address} fetchCosts={fetchers.epicCosts} />
}

export function epiccostsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [{ path: "/costs/*", element: <CostsRoute fetchers={fetchers} /> }]
}
