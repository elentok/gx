// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { MemoryRouter, useLocation, useNavigationType } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection } from "../connection"
import type { PresentationList, PresentationRow } from "../generated/presentationlist"
import { renderThemed } from "../ui/render"
import type { FetchPresentations } from "./presentations"
import { PresentationsPage } from "./PresentationsPage"

const NOW = new Date(2026, 10, 28, 21, 8)
const HOUR = 3_600_000

function row(name: string, extra: Partial<PresentationRow> = {}): PresentationRow {
  return {
    address: `gx:${name}`,
    project: "gx",
    name,
    title: `Title ${name}`,
    slide_count: 3,
    updated_at: new Date(NOW.getTime() - 2 * HOUR).toISOString(),
    first_slide: { id: "s1", layout: "opening", title: `Slide of ${name}` },
    unreadable: false,
    ...extra,
  }
}

const list = (
  presentations: PresentationRow[],
  total = presentations.length,
): PresentationList => ({
  presentations,
  total,
})

// One object: a new one on every read would re-render for ever.
const state = { tick: 0, connected: true }
const listeners = new Set<() => void>()
const connection = {
  subscribe: () => () => {},
  getState: () => state,
  onEvent: (cb: () => void) => {
    listeners.add(cb)
    return () => listeners.delete(cb)
  },
} as unknown as Connection
const liveEvent = async () => {
  act(() => {
    for (const cb of listeners) cb()
  })
  await act(() => vi.advanceTimersByTimeAsync(1000))
}
const rows = (n: number) => Array.from({ length: n }, (_, i) => row(`p${i}`))
const showMore = () => screen.queryByRole("button", { name: "Show 50 more" })
const clickShowMore = () => fireEvent.click(screen.getByRole("button", { name: "Show 50 more" }))

function UrlProbe() {
  const { search } = useLocation()
  return <output data-testid="url" data-navigation={useNavigationType()} data-query={search} />
}

function renderPage(fetchList: FetchPresentations, url = "/presentations") {
  renderThemed(
    <MemoryRouter initialEntries={[url]}>
      <ConnectionContext.Provider value={connection}>
        <PresentationsPage fetchList={fetchList} />
        <UrlProbe />
      </ConnectionContext.Provider>
    </MemoryRouter>,
  )
}

const urlQuery = () => screen.getByTestId("url").getAttribute("data-query")
const searchBox = () =>
  screen.getByRole<HTMLInputElement>("searchbox", { name: "Filter presentations" })
const type = async (value: string) => {
  fireEvent.change(searchBox(), { target: { value } })
  await settle()
}

const settle = () => act(() => vi.advanceTimersByTimeAsync(0))
const cards = () => screen.getAllByRole("listitem")

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(NOW)
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  sessionStorage.clear()
})

test("a list that has not answered yet shows a loading status", async () => {
  renderPage(() => new Promise(() => {}))
  await settle()

  expect(screen.getByRole("status", { name: "Loading presentations" })).toBeTruthy()
})

test("a failed load shows a message and Retry loads again", async () => {
  const fetchList = vi.fn<FetchPresentations>().mockRejectedValueOnce(new Error("nope"))
  fetchList.mockResolvedValue(list([row("a")]))
  renderPage(fetchList)
  await settle()
  expect(screen.getByText("Could not load the presentations")).toBeTruthy()
  expect(screen.queryByRole("status", { name: "Loading presentations" })).toBeNull()

  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  await settle()

  expect(screen.getByText("Title a")).toBeTruthy()
  expect(screen.queryByText("Could not load the presentations")).toBeNull()
})

test.each([
  [1, "1 presentation"],
  [63, "63 presentations"],
])("a total of %i reads %s in the header", async (total, text) => {
  renderPage(async () => list([row("a")], total))
  expect(screen.queryByText(/^\d+ presentations?$/)).toBeNull()
  await settle()
  expect(screen.getByText(text)).toBeTruthy()
})

test("each card is one link to its view, with the first slide, title and meta, in list order", async () => {
  renderPage(async () =>
    list([
      row("b", { slide_count: 1 }),
      row("a", { updated_at: new Date(NOW.getTime() - 26 * HOUR).toISOString() }),
    ]),
  )
  await settle()

  const [first, second] = cards().map((li) => within(li))
  expect(first.getByRole("link").getAttribute("href")).toBe("#/presentations/gx%3Ab")
  expect(first.getByText("Slide of b")).toBeTruthy()
  expect(first.getByText("Title b")).toBeTruthy()
  expect(first.getByText("gx · 1 slide · 2h ago")).toBeTruthy()
  expect(second.getByText("gx · 3 slides · yesterday")).toBeTruthy()
})

test("a link on a first slide is plain text", async () => {
  renderPage(async () =>
    list([
      row("a", {
        first_slide: {
          id: "s1",
          layout: "content",
          title: "Sources",
          columns: [[{ id: "p1", type: "text", text: "[the docs](https://example.com)" }]],
        },
      }),
    ]),
  )
  await settle()

  expect(screen.getByText("the docs").closest("a")).toBe(within(cards()[0]).getByRole("link"))
  expect(within(cards()[0]).getAllByRole("link")).toHaveLength(1)
})

test("an unreadable row says so in place of its slide and leaves the others", async () => {
  renderPage(async () =>
    list([
      row("broken", { title: "broken", unreadable: true, slide_count: 0, first_slide: undefined }),
      row("a"),
    ]),
  )
  await settle()

  const [broken, good] = cards().map((li) => within(li))
  expect(broken.getByText("This presentation cannot be shown")).toBeTruthy()
  expect(broken.getByText("broken")).toBeTruthy()
  expect(broken.getByText("gx · 2h ago")).toBeTruthy()
  expect(broken.getByRole("link").getAttribute("href")).toBe("#/presentations/gx%3Abroken")
  expect(good.getByText("Slide of a")).toBeTruthy()
})

test("typing replaces ?search= and fetches with it, and Escape clears it", async () => {
  const fetchList = vi.fn(async (_limit: number, query: string) => list([row(query ? "a" : "all")]))
  renderPage(fetchList)
  await settle()

  await type("cpu load")
  expect(urlQuery()).toBe("?search=cpu+load")
  expect(screen.getByTestId("url").getAttribute("data-navigation")).toBe("REPLACE")
  expect(fetchList).toHaveBeenLastCalledWith(50, "search=cpu+load")
  expect(screen.getByText("Title a")).toBeTruthy()

  fireEvent.keyDown(searchBox(), { key: "Escape" })
  await settle()
  expect(searchBox().value).toBe("")
  expect(urlQuery()).toBe("")
  expect(fetchList).toHaveBeenLastCalledWith(50, "")
  expect(screen.getByText("Title all")).toBeTruthy()
})

test("an address with ?search= fills the box and filters", async () => {
  const fetchList = vi.fn(async () => list([row("a")]))
  renderPage(fetchList, "/presentations?search=queue")
  await settle()

  expect(searchBox().value).toBe("queue")
  expect(fetchList).toHaveBeenLastCalledWith(50, "search=queue")
})

test("no match says so, and Clear filter clears and focuses the box", async () => {
  renderPage(async (_limit, query) => list(query ? [] : [row("a")]), "/presentations?search=zebra")
  await settle()

  expect(screen.getByText("No presentations match.")).toBeTruthy()
  expect(screen.queryByText("No presentations yet.")).toBeNull()
  expect(screen.getByText("0 presentations")).toBeTruthy()
  expect(screen.queryByRole("list")).toBeNull()

  fireEvent.click(screen.getByRole("button", { name: "Clear filter" }))
  await settle()
  expect(searchBox().value).toBe("")
  expect(document.activeElement).toBe(searchBox())
  expect(urlQuery()).toBe("")
  expect(cards()).toHaveLength(1)
})

test("with no text and no presentations there is no match message", async () => {
  renderPage(async () => list([]), "/presentations?search=zebra")
  await settle()
  expect(screen.getByText("No presentations match.")).toBeTruthy()

  await type("")
  expect(urlQuery()).toBe("")
  expect(screen.queryByText("No presentations match.")).toBeNull()
})

test("with no presentations and no filter, the page says how to make one", async () => {
  renderPage(async () => list([]))
  await settle()

  expect(screen.getByText("No presentations yet.")).toBeTruthy()
  expect(screen.getByText("Ask an Agent in any chat to make one.")).toBeTruthy()
  expect(screen.getByText("0 presentations")).toBeTruthy()
  expect(searchBox()).toBeTruthy()
  expect(screen.queryByRole("list")).toBeNull()
  expect(screen.queryByRole("button", { name: /Clear filter|Show/ })).toBeNull()
})

test("the count keeps the last answer while the next query loads", async () => {
  let answer: (value: PresentationList) => void = () => {}
  renderPage((_limit, query) =>
    query ? new Promise((resolve) => (answer = resolve)) : Promise.resolve(list([row("a")], 63)),
  )
  await settle()

  await type("cpu")
  expect(screen.getByText("63 presentations")).toBeTruthy()

  await act(async () => answer(list([row("a")], 2)))
  expect(screen.getByText("2 presentations")).toBeTruthy()
})

test("Show 50 more asks past the loaded cards and hides at the total", async () => {
  const fetchList = vi.fn(async (limit: number) => list(rows(Math.min(limit, 60)), 60))
  renderPage(fetchList)
  await settle()
  expect(fetchList).toHaveBeenLastCalledWith(50, "")
  expect(cards()).toHaveLength(50)

  clickShowMore()
  await settle()

  expect(fetchList).toHaveBeenLastCalledWith(100, "")
  expect(cards()).toHaveLength(60)
  expect(showMore()).toBeNull()
})

test("a live event asks for as many cards as are on screen", async () => {
  const fetchList = vi.fn(async (_limit: number) => list(rows(70), 90))
  renderPage(fetchList)
  await settle()

  await liveEvent()

  expect(fetchList).toHaveBeenCalledTimes(2)
  expect(fetchList).toHaveBeenLastCalledWith(70, "")
  expect(cards()).toHaveLength(70)
})

test("Show 50 more keeps the filter, and a new filter starts again at 50", async () => {
  const fetchList = vi.fn(async (limit: number, _query: string) => list(rows(limit), 120))
  renderPage(fetchList, "/presentations?search=queue")
  await settle()

  clickShowMore()
  await settle()
  expect(fetchList).toHaveBeenLastCalledWith(100, "search=queue")

  await type("cpu")
  expect(fetchList).toHaveBeenLastCalledWith(50, "search=cpu")
})
