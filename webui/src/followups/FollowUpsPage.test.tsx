// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { MemoryRouter, useLocation } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { FollowUpList, FollowUpResult, FollowUpRow } from "../generated/followuplist"
import { renderThemed } from "../ui/render"
import { FollowUpsPage } from "./FollowUpsPage"
import { headerLine, type FetchFollowUps } from "./followups"

const NOW = new Date(2026, 10, 28, 21, 8)
const ago = (minutes: number) => new Date(NOW.getTime() - minutes * 60_000).toISOString()

const row = (n: number, extra: Partial<FollowUpRow> = {}): FollowUpRow => ({
  address: `gx:follow-ups/${n}`,
  project: "gx",
  title: `Follow-up ${n}`,
  state: "waiting",
  since: ago(4),
  ...extra,
})

const result = (n: number, extra: Partial<FollowUpResult> = {}): FollowUpResult => ({
  address: `gx:follow-ups/${n}`,
  project: "gx",
  title: `Result ${n}`,
  outcome: "ready",
  at: ago(12),
  reopenable: false,
  ...extra,
})

const list = (extra: Partial<FollowUpList> = {}): FollowUpList => ({
  asking: [],
  failed: [],
  judging: [],
  waiting: [],
  results: [],
  result_total: extra.results?.length ?? 0,
  questions: extra.asking?.length ?? 0,
  failures: extra.failed?.length ?? 0,
  in_progress: (extra.judging?.length ?? 0) + (extra.waiting?.length ?? 0),
  projects: ["gx", "other"],
  ready_epics: [],
  ...extra,
})

const asking = row(1, {
  state: "asking",
  since: ago(6),
  judge: "gx:one-offs/9",
  question: { text: "Fix it now?", options: ["Yes", "No"], recommended: "Yes" },
})
const failed = row(2, { state: "failed", since: ago(18), reason: "The judge crashed" })
const judging = row(3, { state: "judging", since: ago(3), judge: "gx:one-offs/10" })
const waiting = row(4, { state: "waiting", since: ago(4) })
const waitsForEpic = row(5, {
  state: "waiting",
  project: "other",
  waiting_on: ["other:big-epic"],
})

const everything = (): FollowUpList =>
  list({
    asking: [asking],
    failed: [failed],
    judging: [judging],
    waiting: [waiting, waitsForEpic],
    results: [result(6, { ticket: "gx:issues/12", decided_by_agent: true })],
  })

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
  return <output data-testid="url" data-query={search} />
}

function renderPage(fetchList: FetchFollowUps, url = "/follow-ups") {
  renderThemed(
    <MemoryRouter initialEntries={[url]}>
      <ConnectionContext.Provider value={fakeConnection()}>
        <FollowUpsPage fetchList={fetchList} />
        <UrlProbe />
      </ConnectionContext.Provider>
    </MemoryRouter>,
  )
}

const urlQuery = () => screen.getByTestId("url").getAttribute("data-query")
const advance = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const rowOf = (title: string) => screen.getByRole("button", { name: new RegExp(title) })
const detail = () => document.querySelector<HTMLElement>("[data-mock-part='detail']")!

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(NOW)
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  sessionStorage.clear()
})

test("groups show in order with counts and an empty group is hidden", async () => {
  renderPage(async () =>
    list({ failed: [failed], asking: [asking], waiting: [waiting, waitsForEpic] }),
  )
  await advance(0)

  const groups = ["Needs you", "Failed", "Judging", "Waiting", "Results"]
  const labels = screen
    .getAllByRole("region")
    .map((r) => r.getAttribute("aria-label") ?? "")
    .filter((l) => groups.includes(l))
  expect(labels).toEqual(["Needs you", "Failed", "Waiting"])
  expect(screen.getByText("Waiting 2")).toBeTruthy()
  expect(screen.queryByText(/^Judging/)).toBeNull()
})

test("each row's second line reads its state", async () => {
  renderPage(async () => everything())
  await advance(0)

  expect(within(rowOf("Follow-up 1")).getByText("gx · asked 6m ago")).toBeTruthy()
  expect(within(rowOf("Follow-up 2")).getByText("gx · failed 18m ago")).toBeTruthy()
  expect(within(rowOf("Follow-up 3")).getByText("gx · 3m")).toBeTruthy()
  expect(within(rowOf("Follow-up 4")).getByText("gx · filed 4m ago")).toBeTruthy()
  expect(within(rowOf("Follow-up 5")).getByText(/^other · filed /)).toBeTruthy()
  expect(within(rowOf("Result 6")).getByText("Ready · gx · 12m ago")).toBeTruthy()
})

test("the header counts leave out a zero part", () => {
  expect(headerLine(list({ asking: [asking, asking], failed: [failed], waiting: [waiting] }))).toBe(
    "2 questions · 1 failed · 1 in progress",
  )
  expect(headerLine(list({ judging: [judging] }))).toBe("1 in progress")
  expect(headerLine(list())).toBe("Nothing open")
})

test("the first row is selected without a URL pick, and a click moves the pick into the URL", async () => {
  renderPage(async () => everything())
  await advance(0)

  expect(rowOf("Follow-up 1").getAttribute("aria-current")).toBe("true")
  expect(within(detail()).getByText("Follow-up 1")).toBeTruthy()

  fireEvent.click(rowOf("Follow-up 2"))
  await advance(0)
  expect(urlQuery()).toBe("?item=gx%3Afollow-ups%2F2")
  expect(rowOf("Follow-up 2").getAttribute("aria-current")).toBe("true")
  expect(within(detail()).getByText("The judge crashed")).toBeTruthy()
})

test("the asking detail shows the question, its consequences and a disabled Send answer", async () => {
  renderPage(async () => everything())
  await advance(0)

  const d = within(detail())
  expect(d.getByText("gx · follow-up 1 · asked 6m ago")).toBeTruthy()
  expect(d.getByText("Q1 - Fix it now?")).toBeTruthy()
  expect(d.getByText("The ticket is ready as soon as you answer.")).toBeTruthy()
  expect(d.getByText("A new judge writes the ticket.")).toBeTruthy()
  expect(
    d.getByText("A note, or an answer other than the recommended one, starts a new judge."),
  ).toBeTruthy()
  expect(d.getByRole<HTMLButtonElement>("button", { name: "Send answer" }).disabled).toBe(true)
})

test.each([
  ["Follow-up 2", "Open follow-up", "#/t/gx:follow-ups/2"],
  ["Follow-up 3", "Open the judge", "#/t/gx:one-offs/10"],
  ["Follow-up 4", "Open follow-up", "#/t/gx:follow-ups/4"],
  ["Result 6", "Open ticket gx:issues/12", "#/t/gx:issues/12"],
])("the detail of %s links %s", async (title, link, href) => {
  renderPage(async () => everything())
  await advance(0)
  fireEvent.click(rowOf(title))
  await advance(0)

  expect(within(detail()).getByRole("link", { name: link }).getAttribute("href")).toBe(href)
})

test("a ready result says when the agent decided; a closed one shows its evidence", async () => {
  renderPage(async () =>
    list({
      results: [
        result(6, { ticket: "gx:issues/12", decided_by_agent: true }),
        result(7, { outcome: "fixed", detail: "Fixed by commit abc", reopenable: true }),
      ],
    }),
  )
  await advance(0)
  expect(within(detail()).getByText("decided by agent")).toBeTruthy()

  fireEvent.click(rowOf("Result 7"))
  await advance(0)
  expect(within(detail()).getByText("Fixed by commit abc")).toBeTruthy()
  expect(within(detail()).getByRole("link", { name: "Open follow-up" })).toBeTruthy()
})

test("a closed result's second line says how it closed", async () => {
  renderPage(async () => list({ results: [result(7, { outcome: "fixed" })] }))
  await advance(0)
  expect(within(rowOf("Result 7")).getByText(/^Closed as fixed · gx · /)).toBeTruthy()
})

test("an open follow-up's detail shows its problem text", async () => {
  renderPage(async () => list({ asking: [{ ...asking, problem: "The totals differ." }] }))
  await advance(0)
  expect(within(detail()).getByText("The totals differ.")).toBeTruthy()
})

test("a waiting detail names its source epic", async () => {
  renderPage(async () => list({ waiting: [waitsForEpic] }))
  await advance(0)
  expect(within(detail()).getByText("Waits for other:big-epic")).toBeTruthy()
})

test("Show 50 more appears only with more results and asks for 50 more", async () => {
  const many = Array.from({ length: 50 }, (_, i) => result(i + 100))
  const fetchList = vi.fn<FetchFollowUps>(async () => list({ results: many, result_total: 80 }))
  renderPage(fetchList)
  await advance(0)
  expect(fetchList).toHaveBeenLastCalledWith(50, "")

  fireEvent.click(screen.getByRole("button", { name: "Show 50 more" }))
  await advance(0)
  expect(fetchList).toHaveBeenLastCalledWith(100, "")
})

test("no Show 50 more when every result is on screen", async () => {
  renderPage(async () => list({ results: [result(1)] }))
  await advance(0)
  expect(screen.queryByRole("button", { name: /Show/ })).toBeNull()
})

test("the project filter is read from ?project= and changes the query", async () => {
  const fetchList = vi.fn<FetchFollowUps>(async () => everything())
  renderPage(fetchList, "/follow-ups?project=other")
  await advance(0)
  expect(fetchList).toHaveBeenLastCalledWith(50, "project=other")
  expect(screen.getByRole("button", { name: "Project" }).textContent).toContain("other")

  fireEvent.click(screen.getByRole("button", { name: "Project" }))
  await advance(50)
  fireEvent.click(screen.getByRole("checkbox", { name: "gx" }))
  await advance(50)
  expect(urlQuery()).toBe("?project=other&project=gx")
  expect(fetchList).toHaveBeenLastCalledWith(50, "project=other&project=gx")
})

test("with nothing at all the page says so", async () => {
  renderPage(async () => list())
  await advance(0)
  expect(screen.getByText("No follow-ups yet.")).toBeTruthy()
  expect(screen.getByText("A judge starts as soon as someone files one.")).toBeTruthy()
  expect(screen.getByText("Nothing open")).toBeTruthy()
})

test("a server answer with null groups shows the empty page", async () => {
  renderPage(async () => ({ ...list(), results: null, asking: null }) as unknown as FollowUpList)
  await advance(0)
  expect(screen.getByText("No follow-ups yet.")).toBeTruthy()
})

test("a reload paints the cached list before the fetch lands", async () => {
  sessionStorage.setItem("gx.page.follow-ups", JSON.stringify({ id: "", value: everything() }))
  renderPage(() => new Promise(() => {}))
  await advance(0)
  expect(rowOf("Follow-up 1")).toBeTruthy()
})

test("a failed load shows a message and Retry loads again", async () => {
  const fetchList = vi.fn<FetchFollowUps>().mockRejectedValueOnce(new Error("nope"))
  fetchList.mockResolvedValue(everything())
  renderPage(fetchList)
  await advance(0)
  expect(screen.getByText("Could not load the follow-ups")).toBeTruthy()

  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  await advance(0)
  expect(rowOf("Follow-up 1")).toBeTruthy()
})
