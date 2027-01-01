import { lazy } from "react"
import { useParams, type RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"

const SchedulePage = lazy(() =>
  import("./SchedulePage").then(({ SchedulePage }) => ({ default: SchedulePage })),
)
const SchedulesPage = lazy(() =>
  import("./SchedulesPage").then(({ SchedulesPage }) => ({ default: SchedulesPage })),
)

function ScheduleRoute({ fetchers }: { fetchers: RouteFetchers }) {
  const address = useParams()["*"]
  return (
    <SchedulePage
      key={address}
      address={address && address !== "new" ? address : undefined}
      fetchList={fetchers.schedules}
      fetchShow={fetchers.scheduleShow}
      create={fetchers.createSchedule}
      edit={fetchers.editSchedule}
      runNow={fetchers.runNowSchedule}
      switchTo={fetchers.switchSchedule}
      remove={fetchers.deleteSchedule}
    />
  )
}

export function schedulesRoutes(fetchers: RouteFetchers): RouteObject[] {
  return [
    {
      path: "/schedules",
      element: <SchedulesPage fetchList={fetchers.schedules} post={fetchers.switchSchedule} />,
    },
    { path: "/schedules/new", element: <ScheduleRoute fetchers={fetchers} /> },
    // A Schedule's address holds a colon (project:slug), so it arrives as the splat.
    { path: "/schedules/*", element: <ScheduleRoute fetchers={fetchers} /> },
  ]
}
