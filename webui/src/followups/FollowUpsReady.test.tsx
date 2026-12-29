// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { MemoryRouter, useLocation } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { FollowUpList, FollowUpRow } from "../generated/followuplist"
import { renderThemed } from "../ui/render"
import { DeviceContext, WideContext } from "../useWide"
import { FollowUpsPage } from "./FollowUpsPage"
import type { FetchFollowUps } from "./followups"

const NOW = new Date(2026, 10, 28, 21, 8)

const row = (n: number, extra: Partial<FollowUpRow> = {}): FollowUpRow => ({
  address: `gx:follow-ups/${n}`,
  project: "gx",
  title: `Follow-up ${n}`,
  state: "waiting",
  since: new Date(NOW.getTime() - 4 * 60_000).toISOString(),
  ...extra,
})

const list = (extra: Partial<FollowUpList> = {}): FollowUpList => ({
  asking: [],
  failed: [],
  judging: [],
  waiting: [row(1), row(2)],
  results: [],
  result_total: 0,
  questions: 0,
  failures: 0,
  in_progress: 2,
  projects: ["gx", "other"],
  ready_epics: [],
  ...extra,
})

const gxEpic = { project: "gx", address: "gx:ready-1", follow_ups: 4, full: false }
const otherEpic = { project: "other", address: "other:ready-2", follow_ups: 2, full: false }

function fakeConnection() {
  const state = { tick: 0, connected: true } as unknown as ConnectionState
  return {
    subscribe: () => () => {},
    getState: () => state,
    onEvent: () => () => {},
  } as unknown as Connection
}

function Probe() {
  const { pathname, search } = useLocation()
  return <output data-testid="url" data-path={pathname} data-query={search} />
}

async function renderPage(fetchList: FetchFollowUps, wide: boolean, url = "/follow-ups") {
  renderThemed(
    <DeviceContext.Provider value={wide ? "desktop" : "phone"}>
      <WideContext.Provider value={wide}>
        <MemoryRouter initialEntries={[url]}>
          <ConnectionContext.Provider value={fakeConnection()}>
            <FollowUpsPage fetchList={fetchList} />
            <Probe />
          </ConnectionContext.Provider>
        </MemoryRouter>
      </WideContext.Provider>
    </DeviceContext.Provider>,
  )
  await act(() => vi.advanceTimersByTimeAsync(0))
}

const attr = (name: string) => screen.getByTestId("url").getAttribute(name)
const readyButton = () => screen.queryByText(/^Ready epic/)

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(NOW)
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

test("a phone shows the list alone with no item in the URL", async () => {
  await renderPage(async () => list(), false)

  expect(screen.getByText("Follow-up 1")).toBeTruthy()
  expect(document.querySelector("[data-mock-part='detail']")).toBeNull()
  expect(screen.queryByRole("button", { name: /All follow-ups/ })).toBeNull()
})

test("a phone shows the detail alone with an item, and the back button keeps the filter", async () => {
  await renderPage(async () => list(), false, "/follow-ups?project=gx&item=gx%3Afollow-ups%2F2")

  expect(document.querySelector("[data-mock-part='detail']")).toBeTruthy()
  expect(document.querySelector("[data-mock-part='list']")).toBeNull()

  fireEvent.click(screen.getByRole("button", { name: /All follow-ups/ }))

  expect(document.querySelector("[data-mock-part='detail']")).toBeNull()
  expect(screen.getByText("Follow-up 1")).toBeTruthy()
  expect(attr("data-query")).toBe("?project=gx")
})

test("a tap on a phone row opens its detail", async () => {
  await renderPage(async () => list(), false)

  fireEvent.click(screen.getByRole("button", { name: /Follow-up 2/ }))

  expect(document.querySelector("[data-mock-part='detail']")).toBeTruthy()
  expect(document.querySelector("[data-mock-part='list']")).toBeNull()
})

test("one Ready epic, even a full one, is a link to it with the follow-up count", async () => {
  await renderPage(async () => list({ ready_epics: [{ ...gxEpic, full: true }] }), true)

  const link = readyButton()!.closest("a")!
  expect(link.textContent).toBe("Ready epic · 4")
  expect(link.getAttribute("href")).toBe("#/e/gx:ready-1")
})

test("several Ready epics show the total and a menu line per epic, marking full ones", async () => {
  await renderPage(async () => list({ ready_epics: [{ ...gxEpic, full: true }, otherEpic] }), true)

  expect(readyButton()!.textContent).toBe("Ready epic · 6")
  fireEvent.click(readyButton()!)
  await act(() => vi.advanceTimersByTimeAsync(100))
  const items = screen.getAllByRole("menuitem")
  expect(items.map((i) => i.textContent)).toEqual(["gx · ready-14 · Full", "other · ready-22"])

  fireEvent.click(items[1])
  expect(attr("data-path")).toBe("/e/other:ready-2")
})

test("the project filter narrows the Ready epics through the query", async () => {
  const fetchList = vi.fn<FetchFollowUps>(async (_limit, query) =>
    list({ ready_epics: query.includes("project=gx") ? [gxEpic] : [gxEpic, otherEpic] }),
  )
  await renderPage(fetchList, true, "/follow-ups?project=gx")

  expect(readyButton()!.textContent).toBe("Ready epic · 4")
  expect(fetchList.mock.calls[0][1]).toBe("project=gx")
})

test("no Ready epic hides the button", async () => {
  await renderPage(async () => list(), true)

  expect(readyButton()).toBeNull()
})

test("Ready epic sits in the header on a desktop and in the filter row on a phone", async () => {
  await renderPage(async () => list({ ready_epics: [gxEpic] }), true)
  expect(readyButton()!.closest("[data-mock-part='header']")).toBeTruthy()
  expect(readyButton()!.closest("[data-mock-part='filters']")).toBeNull()
  cleanup()

  await renderPage(async () => list({ ready_epics: [gxEpic] }), false)
  expect(readyButton()!.closest("[data-mock-part='filters']")).toBeTruthy()
  expect(readyButton()!.closest("[data-mock-part='header']")).toBeNull()
})
