import { lazy, type ComponentProps } from "react"
import { Navigate, useLocation, useParams, type RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const DesignPage = lazy(() =>
  import("./DesignPage").then(({ DesignPage }) => ({ default: DesignPage })),
)
const DraftPage = lazy(() =>
  import("./DraftPage").then(({ DraftPage }) => ({ default: DraftPage })),
)
const ChatDraftPage = lazy(() =>
  import("./ChatDraftPage").then(({ ChatDraftPage }) => ({ default: ChatDraftPage })),
)

function DesignRoute({ fetchers }: { fetchers: RouteFetchers }) {
  // A Design's address holds a colon (project:epic), so it arrives as the splat.
  const address = useParams()["*"]
  const state = useLocation().state as Pick<
    ComponentProps<typeof DesignPage>,
    "startFailure" | "startRefused" | "startOptions" | "startingSession"
  > | null
  if (!address) return <Navigate to="/epics" replace />
  return (
    <DesignPage
      address={address}
      startFailure={state?.startFailure}
      startRefused={state?.startRefused}
      startOptions={state?.startOptions}
      startingSession={state?.startingSession}
      fetchList={fetchers.epicList}
      deps={{
        fetchDetail: fetchers.epic,
        fetchChat: fetchers.chat,
        post: fetchers.prompt,
        answer: fetchers.answer,
        open: fetchers.openDesign,
        remove: fetchers.deleteDesign,
        stop: fetchers.stop,
        resume: fetchers.resume,
        fetchScreen: fetchers.screen,
        focus: fetchers.focus,
        reorder: fetchers.reorderSlices,
      }}
    />
  )
}

export function designRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    { path: "/d/*", element: <DesignRoute fetchers={fetchers} /> },
    { path: "/drafts/:id", element: <DraftPage /> },
    { path: "/chat-drafts/:id", element: <ChatDraftPage /> },
  ]
}
