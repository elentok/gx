import { lazy } from "react"
import type { RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const ClosedChatPage = lazy(() =>
  import("./ClosedChatPage").then(({ ClosedChatPage }) => ({ default: ClosedChatPage })),
)
const ClosedChatsPage = lazy(() =>
  import("./ClosedChatsPage").then(({ ClosedChatsPage }) => ({ default: ClosedChatsPage })),
)

export function closedchatsRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    { path: "/closed-chats", element: <ClosedChatsPage fetchList={fetchers.closedChats} /> },
    { path: "/closed-chats/:chat", element: <ClosedChatPage resume={fetchers.resume} /> },
  ]
}
