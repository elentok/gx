import { cleanup, screen } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test } from "vitest"
import canned from "../canned-detail.json"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { TicketDetail } from "../generated/server"
import { shellRoutes } from "../shell/shellRoutes"
import { ticketRoutes } from "./ticketRoutes"
import { renderThemed } from "../ui/render"
import type { FetchDetail } from "./detail"

afterEach(cleanup)

const oneOff: TicketDetail = {
  ...(canned as TicketDetail),
  title: "Judge: tidy the cache",
  address: "gx:one-offs/07",
  epic: "gx:one-offs",
  map_epic: false,
  status: "claimed",
  related: [],
  runs: [],
  rounds: [],
  chat: [],
  state: "",
  actions: [],
  permission: undefined,
  answered: false,
}

const state = {
  connected: true,
  loadedOnce: true,
  tick: 0,
  snapshot: { tickets: [], epics: [] },
} as unknown as ConnectionState
const conn = {
  getState: () => state,
  subscribe: () => () => {},
  onEvent: () => () => {},
} as unknown as Connection

async function renderTicket(detail: TicketDetail) {
  const fetchDetail: FetchDetail = async () => ({ kind: "ok", detail })
  const router = createMemoryRouter(shellRoutes({ ticket: fetchDetail }, ticketRoutes), {
    initialEntries: ["/t/gx:one-offs/07"],
  })
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  await screen.findByText("Judge: tidy the cache")
}

test("a judge links the Follow-ups page with its follow-up selected", async () => {
  await renderTicket({ ...oneOff, type: "judge", follow_up: "gx:follow-ups/03" })
  expect(screen.getByRole("link", { name: "Open Follow-ups" }).getAttribute("href")).toBe(
    "#/follow-ups?item=gx%3Afollow-ups%2F03",
  )
})

test("a judge whose follow-up is gone links the page itself", async () => {
  await renderTicket({ ...oneOff, type: "judge", follow_up: undefined })
  expect(screen.getByRole("link", { name: "Open Follow-ups" }).getAttribute("href")).toBe(
    "#/follow-ups",
  )
})

test("another One-off has no Follow-ups link", async () => {
  await renderTicket({ ...oneOff, type: "research" })
  expect(screen.queryByRole("link", { name: "Open Follow-ups" })).toBeNull()
})
