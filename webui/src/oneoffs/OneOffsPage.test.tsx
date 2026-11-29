// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { MemoryRouter } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { OneOffList, OneOffListRow } from "../generated/oneofflist"
import { renderThemed } from "../ui/render"
import { OneOffsPage } from "./OneOffsPage"
import type { FetchOneOffs } from "./oneoffs"

const NOW = new Date(2026, 10, 28, 21, 8)

function row(n: number, extra: Partial<OneOffListRow> = {}): OneOffListRow {
  return {
    address: `gx:one-offs/${n}`,
    parent: "",
    title: `Ticket ${n}`,
    project: "gx",
    type: "prompt",
    status: "done",
    second_line: "",
    created_at: new Date(2026, 10, 28, 7, 15).toISOString(),
    ...extra,
  }
}

const list = (one_offs: OneOffListRow[], total = one_offs.length): OneOffList => ({
  one_offs,
  total,
  projects: ["gx"],
  types: ["prompt"],
})

const rows = (count: number) => Array.from({ length: count }, (_, i) => row(i + 1))

function fakeConnection() {
  let state = { tick: 0, connected: true } as unknown as ConnectionState
  const subscribers = new Set<() => void>()
  const listeners = new Set<() => void>()
  const conn = {
    subscribe: (cb: () => void) => {
      subscribers.add(cb)
      return () => subscribers.delete(cb)
    },
    getState: () => state,
    onEvent: (cb: () => void) => {
      listeners.add(cb)
      return () => listeners.delete(cb)
    },
  } as unknown as Connection
  return {
    conn,
    tick: () => {
      state = { ...state, tick: state.tick + 1 }
      for (const cb of subscribers) cb()
    },
    event: () => {
      for (const cb of listeners) cb()
    },
  }
}

function renderPage(fetchList: FetchOneOffs) {
  const fake = fakeConnection()
  renderThemed(
    <MemoryRouter>
      <ConnectionContext.Provider value={fake.conn}>
        <OneOffsPage fetchList={fetchList} />
      </ConnectionContext.Provider>
    </MemoryRouter>,
  )
  return fake
}

const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const item = (title: string) => screen.getByRole("link", { name: title }).closest("li")!

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(NOW)
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  sessionStorage.clear()
})

test("a row shows its icon, title link, second line, project, type and creation time", async () => {
  renderPage(async () =>
    list([row(1, { status: "needs-you", second_line: "Which version?", type: "diagnose" })]),
  )
  await advance(0)

  const li = within(item("Ticket 1"))
  expect(li.getByRole("img", { name: "Needs you" })).toBeTruthy()
  expect(li.getByRole("link").getAttribute("href")).toBe("#/t/gx:one-offs/1")
  expect(li.getByText("Which version?")).toBeTruthy()
  expect(li.getByText("gx · diagnose")).toBeTruthy()
  expect(li.getByText("07:15")).toBeTruthy()
})

test.each([
  ["running", "Running"],
  ["queued", "Queued"],
  ["done", "Done"],
  ["cancelled", "Cancelled"],
  ["draft", "Draft"],
] as const)("a %s row has the %s icon", async (status, label) => {
  renderPage(async () => list([row(1, { status })]))
  await advance(0)
  expect(screen.getByRole("img", { name: label })).toBeTruthy()
})

test.each([
  ["yesterday", new Date(2026, 10, 27, 22, 15), "Yesterday · 22:15"],
  ["earlier this year", new Date(2026, 10, 26, 16, 30), "26 Nov · 16:30"],
  ["another year", new Date(2025, 10, 26, 16, 30), "26 Nov 2025 · 16:30"],
])("a row from %s has a day label", async (_, created, meta) => {
  renderPage(async () => list([row(1, { created_at: created.toISOString() })]))
  await advance(0)
  expect(screen.getByText(meta)).toBeTruthy()
})

test("only done, cancelled and running rows show a duration, and a running one ticks", async () => {
  const fake = renderPage(async () =>
    list([
      row(1, { elapsed_time: 60 }),
      row(2, { status: "cancelled", elapsed_time: 120 }),
      row(3, { status: "needs-you", elapsed_time: 180 }),
      row(4, { status: "running", claimed_at: new Date(2026, 10, 28, 21, 2).toISOString() }),
    ]),
  )
  await advance(0)

  expect(within(item("Ticket 1")).getByText("07:15 · 1m")).toBeTruthy()
  expect(within(item("Ticket 2")).getByText("07:15 · 2m")).toBeTruthy()
  expect(within(item("Ticket 3")).getByText("07:15")).toBeTruthy()
  expect(within(item("Ticket 4")).getByText("07:15 · 6m")).toBeTruthy()

  vi.setSystemTime(new Date(NOW.getTime() + 60_000))
  act(() => fake.tick())
  expect(within(item("Ticket 4")).getByText("07:15 · 7m")).toBeTruthy()
})

test("a row is indented only when its parent is loaded", async () => {
  renderPage(async () =>
    list([row(1), row(2, { parent: "gx:one-offs/1" }), row(3, { parent: "gx:one-offs/99" })]),
  )
  await advance(0)

  expect(item("Ticket 1").getAttribute("data-mock-part")).toBe("row-done")
  expect(item("Ticket 2").getAttribute("data-mock-part")).toBe("row-child")
  expect(item("Ticket 3").getAttribute("data-mock-part")).toBe("row-done")
})

test("the header counts every one-off, loaded or not", async () => {
  renderPage(async () => list(rows(1), 32))
  await advance(0)
  expect(screen.getByText("32 one-offs")).toBeTruthy()
})

test("the header says one-off for one", async () => {
  renderPage(async () => list(rows(1)))
  await advance(0)
  expect(screen.getByText("1 one-off")).toBeTruthy()
})

test("Show 50 more asks past the loaded rows and hides at the total", async () => {
  const fetchList = vi.fn(async (limit: number) => list(rows(Math.min(limit, 60)), 60))
  renderPage(fetchList)
  await advance(0)
  expect(fetchList).toHaveBeenLastCalledWith(50)

  fireEvent.click(screen.getByRole("button", { name: "Show 50 more" }))
  await advance(0)

  expect(fetchList).toHaveBeenLastCalledWith(100)
  expect(screen.getAllByRole("listitem")).toHaveLength(60)
  expect(screen.queryByRole("button", { name: "Show 50 more" })).toBeNull()
})

test("a live event keeps the rows on screen and asks for as many as are loaded", async () => {
  let answer = async (_: number) => list(rows(70), 90)
  const fetchList = vi.fn((limit: number) => answer(limit))
  const fake = renderPage(fetchList)
  await advance(0)

  answer = () => new Promise(() => {})
  act(() => fake.event())
  await advance(1000)

  expect(fetchList).toHaveBeenCalledTimes(2)
  expect(fetchList).toHaveBeenLastCalledWith(70)
  expect(screen.getAllByRole("listitem")).toHaveLength(70)
})

test("a reload paints the cached rows and asks for as many", async () => {
  sessionStorage.setItem("gx.page.one-offs", JSON.stringify({ id: "", value: list(rows(70), 90) }))
  const fetchList = vi.fn(() => new Promise<OneOffList>(() => {}))
  renderPage(fetchList)
  await advance(0)

  expect(screen.getAllByRole("listitem")).toHaveLength(70)
  expect(fetchList).toHaveBeenCalledWith(70)
})

test("no data yet shows the loader", () => {
  renderPage(() => new Promise(() => {}))
  expect(screen.getByRole("status", { name: "Loading one-offs" })).toBeTruthy()
})

test("a failed load shows a message and Retry loads again", async () => {
  const fetchList = vi.fn<FetchOneOffs>().mockRejectedValueOnce(new Error("nope"))
  fetchList.mockResolvedValue(list(rows(1)))
  renderPage(fetchList)
  await advance(0)
  expect(screen.getByText("Could not load the one-offs")).toBeTruthy()

  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  await advance(0)
  expect(screen.getByRole("link", { name: "Ticket 1" })).toBeTruthy()
})

test("no one-offs says so", async () => {
  renderPage(async () => list([]))
  await advance(0)
  expect(screen.getByText("No one-offs yet.")).toBeTruthy()
})
