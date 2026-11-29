// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import {
  MemoryRouter,
  useLocation,
  useNavigate,
  useNavigationType,
  type NavigateFunction,
} from "react-router"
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

let navigate: NavigateFunction

function UrlProbe() {
  navigate = useNavigate()
  const { search } = useLocation()
  return <output data-testid="url" data-navigation={useNavigationType()} data-query={search} />
}

function renderPage(fetchList: FetchOneOffs, url = "/one-offs") {
  const fake = fakeConnection()
  renderThemed(
    <MemoryRouter initialEntries={[url]}>
      <ConnectionContext.Provider value={fake.conn}>
        <OneOffsPage fetchList={fetchList} />
        <UrlProbe />
      </ConnectionContext.Provider>
    </MemoryRouter>,
  )
  return fake
}

const urlQuery = () => screen.getByTestId("url").getAttribute("data-query")
const searchBox = () => screen.getByRole<HTMLInputElement>("searchbox", { name: "Filter one-offs" })
const picker = (name: string) => screen.getByRole("button", { name })

async function tick(name: string, option: string) {
  fireEvent.click(picker(name))
  await advance(50)
  fireEvent.click(screen.getByRole("checkbox", { name: option }))
  await advance(50)
  fireEvent.click(picker(name))
  await advance(50)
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
  expect(fetchList).toHaveBeenLastCalledWith(50, "")

  fireEvent.click(screen.getByRole("button", { name: "Show 50 more" }))
  await advance(0)

  expect(fetchList).toHaveBeenLastCalledWith(100, "")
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
  expect(fetchList).toHaveBeenLastCalledWith(70, "")
  expect(screen.getAllByRole("listitem")).toHaveLength(70)
})

test("a reload paints the cached rows and asks for as many", async () => {
  sessionStorage.setItem("gx.page.one-offs", JSON.stringify({ id: "", value: list(rows(70), 90) }))
  const fetchList = vi.fn(() => new Promise<OneOffList>(() => {}))
  renderPage(fetchList)
  await advance(0)

  expect(screen.getAllByRole("listitem")).toHaveLength(70)
  expect(fetchList).toHaveBeenCalledWith(70, "")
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
  expect(screen.queryByRole("button", { name: "Clear filters" })).toBeNull()
})

test("the URL fills the search box, the picks and the request", async () => {
  const query = "search=cpu&project=gx&project=scratch&type=prompt&status=needs-you"
  const fetchList = vi.fn(async () => list(rows(1)))
  renderPage(fetchList, `/one-offs?${query}&other=1`)
  await advance(0)

  expect(fetchList).toHaveBeenLastCalledWith(50, query)
  expect(searchBox().value).toBe("cpu")
  expect(picker("Project").textContent).toBe("2 projects ▾")
  expect(picker("Type").textContent).toBe("prompt ▾")
  expect(picker("Status").textContent).toBe("Needs you ▾")
})

test("with nothing picked each filter says All", async () => {
  renderPage(async () => list(rows(1)))
  await advance(0)

  expect(picker("Project").textContent).toBe("All projects ▾")
  expect(picker("Type").textContent).toBe("All types ▾")
  expect(picker("Status").textContent).toBe("All statuses ▾")
})

test("a search and picks replace the URL query, one value each", async () => {
  const fetchList = vi.fn(async (_limit: number, _query: string) => ({
    ...list(rows(1)),
    projects: ["gx", "scratch"],
  }))
  renderPage(fetchList)
  await advance(0)

  fireEvent.change(searchBox(), { target: { value: "cpu" } })
  await advance(0)
  await tick("Project", "scratch")
  await tick("Type", "prompt")
  await tick("Status", "Done")
  await tick("Status", "Queued")

  const query = "search=cpu&project=scratch&type=prompt&status=done&status=queued"
  expect(urlQuery()).toBe(`?${query}`)
  expect(screen.getByTestId("url").getAttribute("data-navigation")).toBe("REPLACE")
  expect(fetchList).toHaveBeenLastCalledWith(50, query)
  expect(picker("Status").textContent).toBe("2 statuses ▾")

  await tick("Status", "Done")
  fireEvent.change(searchBox(), { target: { value: "" } })
  await advance(0)
  expect(urlQuery()).toBe("?project=scratch&type=prompt&status=queued")
})

// In a browser the box's own URL write can land after the next key press.
test("a late URL write does not overwrite the typed search, but Back and links do", async () => {
  renderPage(async () => list(rows(1)))
  await advance(0)

  fireEvent.change(searchBox(), { target: { value: "cpu" } })
  await act(async () => void navigate("?search=cp", { replace: true }))
  expect(searchBox().value).toBe("cpu")

  await act(async () => void navigate("?search=gpu"))
  expect(searchBox().value).toBe("gpu")
  await act(async () => void navigate(-1))
  expect(searchBox().value).toBe("cp")
})

test("a new search starts at 50 rows and keeps the controls while it loads", async () => {
  const fetchList = vi.fn(async (_limit: number, query: string) =>
    query ? new Promise<OneOffList>(() => {}) : list(rows(70), 90),
  )
  renderPage(fetchList)
  await advance(0)
  const box = searchBox()
  box.focus()

  fireEvent.change(box, { target: { value: "cpu" } })
  await advance(0)

  expect(fetchList).toHaveBeenLastCalledWith(50, "search=cpu")
  expect(screen.getByRole("status", { name: "Loading one-offs" })).toBeTruthy()
  expect(searchBox()).toBe(box)
  expect(document.activeElement).toBe(box)
  expect(picker("Project")).toBeTruthy()
  expect(screen.getByText("90 one-offs")).toBeTruthy()
})

test("Show 50 more keeps the query", async () => {
  const fetchList = vi.fn(async (_limit: number, _query: string) => list(rows(50), 90))
  renderPage(fetchList, "/one-offs?status=done")
  await advance(0)

  fireEvent.click(screen.getByRole("button", { name: "Show 50 more" }))
  await advance(0)

  expect(fetchList).toHaveBeenLastCalledWith(100, "status=done")
})

test("no match offers Clear filters, which empties the search and picks", async () => {
  const fetchList = vi.fn(async (_limit: number, query: string) => list(query ? [] : rows(1)))
  renderPage(fetchList, "/one-offs?search=zzz&status=done")
  await advance(0)
  expect(screen.getByText("No one-offs match.")).toBeTruthy()

  fireEvent.click(screen.getByRole("button", { name: "Clear filters" }))
  await advance(0)

  expect(urlQuery()).toBe("")
  expect(searchBox().value).toBe("")
  expect(picker("Status").textContent).toBe("All statuses ▾")
  expect(screen.getByRole("link", { name: "Ticket 1" })).toBeTruthy()
})
