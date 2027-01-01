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

afterEach(() => {
  cleanup()
  sessionStorage.clear()
})

const moved: TicketDetail = {
  ...(canned as TicketDetail),
  title: "Moved ticket",
  address: "gx:new/12",
  epic: "gx:new",
  related: [],
  runs: [],
  rounds: [],
  chat: [],
  actions: [],
  permission: undefined,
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

function renderAt(path: string, fetchDetail: FetchDetail) {
  const routes = shellRoutes({ ticket: fetchDetail }, ticketRoutes)
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  return router
}

test("an old ticket URL is replaced with the new address", async () => {
  const router = renderAt("/t/gx:old/12", async () => ({ kind: "ok", detail: moved }))
  expect(await screen.findByText("Moved ticket")).toBeTruthy()
  expect(router.state.location.pathname).toBe("/t/gx:new/12")
  expect(router.state.historyAction).toBe("REPLACE")
})

test("a cached detail naming another address does not redirect", async () => {
  sessionStorage.setItem("gx.page.ticket", JSON.stringify({ id: "gx:old/12", value: moved }))
  const router = renderAt("/t/gx:old/12", () => new Promise(() => {}))
  expect(await screen.findByText("Moved ticket")).toBeTruthy()
  expect(router.state.location.pathname).toBe("/t/gx:old/12")
})
