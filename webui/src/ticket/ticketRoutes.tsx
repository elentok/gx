import { lazy } from "react"
import { useParams, type RouteObject } from "react-router"
import type { FetchScreen } from "../design/screen"
import type { RouteFetchers } from "../routes"
import type { FetchDetail } from "./detail"

const AnswerPage = lazy(() =>
  import("./AnswerPage").then(({ AnswerPage }) => ({ default: AnswerPage })),
)
const TicketPage = lazy(() =>
  import("./TicketPage").then(({ TicketPage }) => ({ default: TicketPage })),
)

function TicketRoute({
  fetchDetail,
  fetchScreen,
}: {
  fetchDetail?: FetchDetail
  fetchScreen?: FetchScreen
}) {
  // An address holds a slash (project:epic/NN), so it arrives as the splat.
  const address = useParams()["*"] ?? ""
  return <TicketPage address={address} fetchDetail={fetchDetail} fetchScreen={fetchScreen} />
}

function AnswerRoute({ fetchDetail }: { fetchDetail?: FetchDetail }) {
  const address = useParams()["*"] ?? ""
  return <AnswerPage address={address} fetchDetail={fetchDetail} />
}

export function ticketRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/t/*",
      element: <TicketRoute fetchDetail={fetchers.ticket} fetchScreen={fetchers.ticketScreen} />,
    },
    { path: "/answer/*", element: <AnswerRoute fetchDetail={fetchers.ticket} /> },
  ]
}
