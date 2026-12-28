// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { MemoryRouter, useLocation, useNavigationType } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { NoConversationReason, type Chat } from "../generated/closedchat"
import { renderThemed } from "../ui/render"
import { WideContext } from "../useWide"
import { ClosedChatsPage } from "./ClosedChatsPage"
import type { FetchClosedChats } from "./closedchats"

const NOW = new Date(2026, 10, 28, 21, 8)
const before = (minutes: number) => new Date(NOW.getTime() - minutes * 60_000).toISOString()

function chat(n: number, extra: Partial<Chat> = {}): Chat {
  return {
    id: `chat-${n}`,
    title: `Chat ${n}`,
    project: "gx",
    harness: "claude",
    state: "Removed",
    closed_at: before(5),
    conversations: [`conv-${n}`],
    ...extra,
  }
}

function fakeConnection() {
  const state = { tick: 0, connected: true } as unknown as ConnectionState
  return {
    subscribe: () => () => {},
    getState: () => state,
    onEvent: () => () => {},
  } as unknown as Connection
}

function UrlProbe() {
  const { search } = useLocation()
  return <output data-testid="url" data-navigation={useNavigationType()} data-query={search} />
}

function renderPage(fetchList: FetchClosedChats, wide = true, url = "/closed-chats") {
  renderThemed(
    <MemoryRouter initialEntries={[url]}>
      <ConnectionContext.Provider value={fakeConnection()}>
        <WideContext.Provider value={wide}>
          <ClosedChatsPage fetchList={fetchList} />
          <UrlProbe />
        </WideContext.Provider>
      </ConnectionContext.Provider>
    </MemoryRouter>,
  )
}

const urlQuery = () => screen.getByTestId("url").getAttribute("data-query")
const type = (text: string) => fireEvent.change(searchBox(), { target: { value: text } })
const marks = (row: HTMLElement) => [...row.querySelectorAll("mark")].map((m) => m.textContent)

const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const rows = () => screen.getAllByRole("button")
const searchBox = () =>
  screen.getByRole<HTMLInputElement>("searchbox", { name: "Search closed chats" })

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(NOW)
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  sessionStorage.clear()
})

test("the header names the page and the box says what it searches", async () => {
  renderPage(async () => [])
  await advance(0)

  expect(screen.getByRole("heading", { name: "Closed chats" })).toBeTruthy()
  expect(screen.getByText("Chats you stopped or removed")).toBeTruthy()
  expect(searchBox().getAttribute("placeholder")).toBe("Search titles and messages")
})

test("rows keep the server's order, each with title, project, harness, state and time", async () => {
  renderPage(async () => [
    chat(2, { state: "Stopped", harness: "codex", project: "demo", closed_at: before(3 * 60) }),
    chat(1, { closed_at: before(2 * 24 * 60) }),
  ])
  await advance(0)

  const [first, second] = rows()
  expect(within(first).getByText("Chat 2")).toBeTruthy()
  expect(within(first).getByText("demo · Codex")).toBeTruthy()
  expect(within(first).getByText("Stopped 3 hours ago")).toBeTruthy()
  expect(within(second).getByText("Chat 1")).toBeTruthy()
  expect(within(second).getByText("gx · Claude")).toBeTruthy()
  expect(within(second).getByText("Removed 2 days ago")).toBeTruthy()
})

test("a row with no project shows the harness name with no separator", async () => {
  renderPage(async () => [chat(1, { project: "", harness: "codex" })])
  await advance(0)

  expect(within(rows()[0]).getByText(/Codex/).textContent).toBe("Codex")
})

test("a chat with no conversation file says why and cannot be clicked", async () => {
  renderPage(async () => [chat(1), chat(2, { reason: NoConversationReason })])
  await advance(0)

  const [open, greyed] = rows() as HTMLButtonElement[]
  expect(open.disabled).toBe(false)
  expect(greyed.disabled).toBe(true)
  expect(within(greyed).getByText(NoConversationReason)).toBeTruthy()
  expect(greyed.getAttribute("data-mock-part")).toBe("row-greyed")
  expect(open.getAttribute("data-mock-part")).toBe("row-1")
})

test.each([
  ["a wide", true, true],
  ["a narrow", false, false],
])("on %s screen the search box has focus: %s", async (_, wide, focused) => {
  renderPage(async () => [], wide)
  await advance(0)
  expect(document.activeElement === searchBox()).toBe(focused)
})

test("typing sends the query and puts it in the address without a history entry", async () => {
  const fetchList = vi.fn<FetchClosedChats>(async () => [])
  renderPage(fetchList)
  await advance(0)

  type("cookie")
  await advance(0)

  expect(fetchList).toHaveBeenLastCalledWith("cookie")
  expect(urlQuery()).toBe("?q=cookie")
  expect(screen.getByTestId("url").getAttribute("data-navigation")).toBe("REPLACE")

  type("")
  await advance(0)

  expect(fetchList).toHaveBeenLastCalledWith("")
  expect(urlQuery()).toBe("")
})

test("a query in the address fills the box and searches", async () => {
  const fetchList = vi.fn<FetchClosedChats>(async () => [])
  renderPage(fetchList, true, "/closed-chats?q=cookie")
  await advance(0)

  expect(searchBox().value).toBe("cookie")
  expect(fetchList.mock.calls).toEqual([["cookie"]])
})

test("a message hit shows its line with the word marked, a title hit shows no line", async () => {
  const early = "Set the **Cookie** flag"
  const late = "We read every header first and only then look at the cookie jar"
  renderPage(
    async () => [
      chat(1, { match: early }),
      chat(2, { match: late }),
      chat(3, { title: "Cookie banner" }),
    ],
    true,
    "/closed-chats?q=cookie",
  )
  await advance(0)

  const [first, second, third] = rows()
  expect(first.textContent).toContain(early)
  expect(marks(first)).toEqual(["Cookie"])
  // At most 24 characters lead up to the match.
  expect(second.textContent).toContain("…d only then look at the cookie jar")
  expect(second.textContent).not.toContain("We read")
  expect(marks(second)).toEqual(["cookie"])
  expect(marks(third)).toEqual(["Cookie"])
  expect(within(third).getByText("Cookie").closest("p")!.textContent).toBe("Cookie banner")
  expect(third.querySelectorAll("p")).toHaveLength(1)
})

test("the rows and their marks stay while the next search is pending", async () => {
  renderPage(
    (q) =>
      q === "cookie"
        ? Promise.resolve([chat(1, { title: "Cookie jar" })])
        : new Promise<Chat[]>(() => {}),
    true,
    "/closed-chats?q=cookie",
  )
  await advance(0)

  type("jar")
  await advance(0)

  expect(rows()).toHaveLength(1)
  expect(marks(rows()[0])).toEqual(["Cookie"])
})

test("no closed chats says so and draws no list", async () => {
  renderPage(async () => [])
  await advance(0)

  expect(screen.getByText("No closed chats yet.")).toBeTruthy()
  expect(screen.getByText("A chat you stop or remove shows here.")).toBeTruthy()
  expect(screen.queryByRole("list")).toBeNull()
})

test("a search with no result says so, and Clear search brings all rows back", async () => {
  renderPage(async (q) => (q ? [] : [chat(1), chat(2)]), true, "/closed-chats?q=zebra")
  await advance(0)

  expect(screen.getByText("No closed chats match.")).toBeTruthy()

  fireEvent.click(screen.getByRole("button", { name: "Clear search" }))
  await advance(0)

  expect(searchBox().value).toBe("")
  expect(urlQuery()).toBe("")
  expect(rows()).toHaveLength(2)
})

test("the first load shows a loader", async () => {
  renderPage(() => new Promise<Chat[]>(() => {}))
  await advance(0)

  expect(screen.getByRole("status", { name: "Loading closed chats" })).toBeTruthy()
})

test.each([
  ["list load", ""],
  ["search", "cookie"],
])("a failed %s says so, and Retry asks again with the same query", async (_, query) => {
  let broken = true
  const fetchList = vi.fn<FetchClosedChats>(async (q) => {
    if (q === query && broken) throw new Error("boom")
    return [chat(1)]
  })
  renderPage(fetchList)
  await advance(0)

  type(query)
  await advance(0)

  expect(screen.getByText("Could not load the closed chats")).toBeTruthy()
  expect(searchBox().value).toBe(query)

  broken = false
  fetchList.mockClear()
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  await advance(0)

  expect(fetchList.mock.calls).toEqual([[query]])
  expect(screen.getByText("Chat 1")).toBeTruthy()
  expect(screen.queryByText("Could not load the closed chats")).toBeNull()
})

test("Escape clears the query from the box only", async () => {
  renderPage(async () => [chat(1)], true, "/closed-chats?q=cookie")
  await advance(0)

  fireEvent.keyDown(rows()[0], { key: "Escape" })

  expect(searchBox().value).toBe("cookie")
  expect(urlQuery()).toBe("?q=cookie")

  fireEvent.keyDown(searchBox(), { key: "Escape" })
  await advance(0)

  expect(searchBox().value).toBe("")
  expect(urlQuery()).toBe("")
})

test("a saved list paints before the fetch resolves", async () => {
  renderPage(async () => [chat(1)])
  await advance(0)
  cleanup()

  renderPage(() => new Promise<Chat[]>(() => {}))

  expect(screen.getByText("Chat 1")).toBeTruthy()
})
