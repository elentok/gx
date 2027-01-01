import { createMemoryRouter, RouterProvider } from "react-router"
import { ConnectionContext } from "../connection"
import type { GatewayHead, Window } from "../generated/server"
import { shellRoutes } from "../shell/shellRoutes"
import { statsRoutes } from "./statsRoutes"
import { renderThemed } from "../ui/render"
import { type Device, DeviceContext } from "../useWide"
import type { FetchSessions, FetchSpend, Spend } from "./spend"
import { eventConn } from "./StatsPage.testutil"

const hoursFromNow = (h: number) => new Date(Date.now() + h * 3600_000).toISOString()

/** A 5-hour Claude window that is open now; `over` replaces any field. */
export const spendWindow = (over: Partial<Window> = {}): Window => ({
  harness: "Claude",
  harness_key: (over.harness ?? "Claude").toLowerCase(),
  limit_id: "x",
  start: hoursFromNow(-1),
  end: hoursFromNow(4),
  open: true,
  percent: 40,
  total: 12.5,
  bar_minutes: 15,
  bars: [],
  gap_mark: false,
  segments: [],
  outages: [],
  reset_early: [],
  show_dollars: true,
  dollars: 0.31,
  previous_start: 0,
  next_start: 0,
  no_reading: false,
  ...over,
})

/** A current monthly gateway period with a reading; `over` replaces any field. */
export const gatewayWindow = (
  over: Partial<Window> = {},
  head: Partial<GatewayHead> = {},
): Window =>
  spendWindow({
    limit_id: "gateway",
    start: hoursFromNow(-24 * 18),
    // Half an hour over, so "12d 4h" survives the time the test takes.
    end: hoursFromNow(24 * 12 + 4.5),
    percent: 86,
    total: 201.4,
    bar_minutes: 1440,
    show_dollars: false,
    dollars: 0,
    gateway: {
      period: "monthly",
      used: 215.13,
      limit: 250,
      symbol: "$",
      sample_at: new Date().toISOString(),
      total: 201.4,
      has_share: true,
      share: 94,
      ...head,
    },
    ...over,
  })

export const spendOf = (windows: Window[], over: Partial<Spend> = {}): Spend => ({
  group: "",
  split: "group",
  entries: [],
  steps: [],
  windows,
  lines: [],
  coverage: [],
  groups: [],
  ...over,
})

/** The local "YYYY-MM-DD" of the day `offset` days from today. */
export const dayKey = (offset: number) => {
  const d = new Date()
  const day = new Date(d.getFullYear(), d.getMonth(), d.getDate() + offset)
  const p = (n: number) => String(n).padStart(2, "0")
  return `${day.getFullYear()}-${p(day.getMonth() + 1)}-${p(day.getDate())}`
}

/** A text matcher for the innermost element whose whole text is `text`, even when a child holds part of it. */
export const byContent = (text: string) => (_: string, el: Element | null) =>
  el?.textContent === text && ![...el.children].some((c) => c.textContent === text)

export function renderSpend(
  fetchSpend: FetchSpend,
  device: Device = "desktop",
  path = "/stats/spend",
  spendSessions?: FetchSessions,
) {
  const router = createMemoryRouter(
    shellRoutes({ spend: fetchSpend, spendSessions }, statsRoutes),
    {
      initialEntries: [path],
    },
  )
  const { conn, emit } = eventConn()
  renderThemed(
    <DeviceContext.Provider value={device}>
      <ConnectionContext.Provider value={conn}>
        <RouterProvider router={router} />
      </ConnectionContext.Provider>
    </DeviceContext.Provider>,
  )
  return { router, emit }
}
