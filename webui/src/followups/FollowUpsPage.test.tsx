// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { MemoryRouter, useLocation } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { setBionicReading } from "../bionicReading"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { FollowUpList, FollowUpResult, FollowUpRow } from "../generated/followuplist"
import { renderThemed } from "../ui/render"
import type { QueueResult } from "../generated/server"
import { DeviceContext, WideContext, type Device } from "../useWide"
import type { FollowUpWrites } from "./followUpWrites"
import { FollowUpsPage } from "./FollowUpsPage"
import { headerLine, secondLine, type FetchFollowUps } from "./followups"

const toast = vi.hoisted(() => vi.fn())
vi.mock("../ui/toaster", async (load) => ({
  ...(await load<typeof import("../ui/toaster")>()),
  showToast: toast,
}))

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

// `heard` collects the listeners the page registers, so a test can fire a server event.
function fakeConnection(heard: Array<() => void> = []) {
  const state = { tick: 0, connected: true } as unknown as ConnectionState
  return {
    subscribe: () => () => {},
    getState: () => state,
    onEvent: (l: () => void) => {
      heard.push(l)
      return () => {}
    },
  } as unknown as Connection
}

function UrlProbe() {
  const { search } = useLocation()
  return <output data-testid="url" data-query={search} />
}

function renderPage(
  fetchList: FetchFollowUps,
  url = "/follow-ups",
  writes: FollowUpWrites = {},
  heard: Array<() => void> = [],
  device?: Device,
) {
  renderThemed(
    <DeviceContext.Provider value={device}>
      <WideContext.Provider value={device ? device !== "phone" : undefined}>
        <MemoryRouter initialEntries={[url]}>
          <ConnectionContext.Provider value={fakeConnection(heard)}>
            <FollowUpsPage fetchList={fetchList} writes={writes} />
            <UrlProbe />
          </ConnectionContext.Provider>
        </MemoryRouter>
      </WideContext.Provider>
    </DeviceContext.Provider>,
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
  setBionicReading(false)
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
  expect(within(rowOf("Follow-up 5")).getByText("other · waits for other:big-epic")).toBeTruthy()
  expect(within(rowOf("Result 6")).getByText("Ready · gx · 12m ago")).toBeTruthy()
})

const byAgent = { urgent: true, urgent_by: "agent", urgent_reason: "It loses data" } as const
const byPerson = { urgent: true, urgent_by: "person" } as const

const urgentBoard = (): FollowUpList =>
  list({
    asking: [{ ...asking, ...byAgent }],
    failed: [{ ...failed, ...byPerson }],
    judging: [{ ...judging, ...byAgent }],
    waiting: [{ ...waiting, ...byPerson }, waitsForEpic],
    results: [result(6, { ticket: "gx:issues/12" })],
  })

const part = (name: string, within: ParentNode = document) =>
  within.querySelector<HTMLElement>(`[data-mock-part='${name}']`)
const follows = (a: Node, b: Node) =>
  !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING)

test("an urgent open row starts its second line with the Urgent tag", async () => {
  renderPage(async () => urgentBoard())
  await advance(0)

  const lines = [
    ["Follow-up 1", "gx · asked 6m ago"],
    ["Follow-up 2", "gx · failed 18m ago"],
    ["Follow-up 3", "gx · 3m"],
    ["Follow-up 4", "gx · filed 4m ago"],
  ]
  lines.forEach(([title, text], i) => {
    const r = within(rowOf(title))
    const tag = r.getByText("Urgent")
    expect(tag.getAttribute("data-tone")).toBe("paused")
    expect(tag.getAttribute("data-mock-part")).toBe(`row-urgent-tag-${i + 1}`)
    // Plain text, as in the mock: an element of its own is an extra part to the mock check.
    const after = tag.parentElement!.nextSibling!
    expect([after.nodeType, after.textContent]).toEqual([Node.TEXT_NODE, text])
  })
  expect(within(rowOf("Follow-up 5")).queryByText("Urgent")).toBeNull()
  expect(within(rowOf("Result 6")).queryByText("Urgent")).toBeNull()
})

test("each follow-up row is named after its title", async () => {
  const long = "Retry on a Schedule run does nothing at all, ever"
  renderPage(async () => list({ waiting: [row(9, { title: long })], results: [result(6)] }))
  await advance(0)

  expect(rowOf(long).getAttribute("data-mock-part")).toBe(
    "row-retry-on-a-schedule-run-does-nothing-at-",
  )
  expect(rowOf("Result 6").getAttribute("data-mock-part")).toBe("row-result-6")
  expect(part("row")).toBeNull()
})

const agentLines = ["Marked urgent by the filing agent", "It loses data"]
const personLines = ["Marked urgent by you"]

test.each([
  ["Follow-up 1", "Needs you", agentLines],
  ["Follow-up 2", "Failed", personLines],
  ["Follow-up 3", "Judging", agentLines],
  ["Follow-up 4", "Waiting", personLines],
])("the urgent detail of %s shows the tag and who marked it", async (title, chip, lines) => {
  renderPage(async () => urgentBoard())
  await advance(0)
  fireEvent.click(rowOf(title))
  await advance(0)

  const tag = part("detail-urgent-tag")!
  expect(tag.textContent).toBe("Urgent")
  expect(tag.getAttribute("data-tone")).toBe("paused")
  expect(tag.previousElementSibling?.textContent).toBe(chip)
  const mark = part("mark-line")!
  expect([...mark.children].map((c) => c.textContent)).toEqual(lines)
})

test.each(["Follow-up 5", "Result 6"])("the detail of %s has no urgent mark", async (title) => {
  renderPage(async () => urgentBoard())
  await advance(0)
  expect(part("mark-line")).toBeTruthy()
  fireEvent.click(rowOf(title))
  await advance(0)

  expect(within(detail()).getByText(title)).toBeTruthy()
  expect(part("detail-urgent-tag")).toBeNull()
  expect(part("mark-line")).toBeNull()
})

test("the mark line follows the problem text", async () => {
  renderPage(async () => list({ asking: [{ ...asking, ...byAgent, problem: "Totals differ." }] }))
  await advance(0)

  expect(part("mark-line")!.previousElementSibling).toBe(screen.getByText("Totals differ."))
  expect(follows(part("mark-line")!, screen.getByText("Q1 - Fix it now?"))).toBe(true)
})

test("urgent rows leave the header counts as they are", async () => {
  renderPage(async () => urgentBoard())
  await advance(0)

  expect(within(rowOf("Follow-up 1")).getByText("Urgent")).toBeTruthy()
  expect(screen.getByText(headerLine(everything()))).toBeTruthy()
  expect(part("header")!.textContent).not.toContain("Urgent")
})

test("on a phone the list and the picked detail show the urgent mark", async () => {
  renderPage(async () => urgentBoard(), "/follow-ups", {}, [], "phone")
  await advance(0)
  expect(part("detail")).toBeNull()
  expect(within(rowOf("Follow-up 1")).getByText("Urgent")).toBeTruthy()

  fireEvent.click(rowOf("Follow-up 1"))
  await advance(0)

  expect(part("list")).toBeNull()
  expect(part("detail-urgent-tag")!.previousElementSibling?.textContent).toBe("Needs you")
  expect(part("mark-line")!.textContent).toContain("Marked urgent by the filing agent")
  const button = part("urgent-button", detail())!
  expect(follows(part("mark-line")!, button)).toBe(true)
  expect(button.nextElementSibling).toBe(
    within(detail()).getByRole("link", { name: "Open follow-up" }),
  )
})

test("a waiting row that waits on a source epic says which one", () => {
  const waitingRow = row(7, { waiting_on: ["gx:big"] })
  expect(secondLine({ group: "waiting", row: waitingRow }, NOW.getTime())).toBe(
    "gx · waits for gx:big",
  )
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

test("with the bionic switch on, the asking detail's option labels are split", async () => {
  setBionicReading(true)
  renderPage(async () => everything())
  await advance(0)
  const first = within(detail()).getAllByRole("button", { pressed: false })[0]
  expect(first.querySelector("[data-bionic]")).toBeTruthy()
  expect(first.textContent).toContain("Yes")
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

test("a server event refetches the list after 500 ms and a row leaves Waiting", async () => {
  const lists = [
    list({ waiting: [waitsForEpic] }),
    list({ judging: [{ ...waitsForEpic, state: "judging" }] }),
  ]
  const fetchList = vi.fn<FetchFollowUps>(async () => lists.shift() ?? list())
  const heard: Array<() => void> = []
  renderPage(fetchList, "/follow-ups", {}, heard)
  await advance(0)
  expect(fetchList).toHaveBeenCalledTimes(1)
  expect(screen.getByText("Waiting 1")).toBeTruthy()

  act(() => {
    for (const l of heard) l()
  })
  await advance(499)
  expect(fetchList).toHaveBeenCalledTimes(1)
  await advance(1)
  expect(fetchList).toHaveBeenCalledTimes(2)
  expect(screen.queryByText("Waiting 1")).toBeNull()
})

const today = new Date(2026, 10, 28, 22, 5).toISOString()
const anotherDay = new Date(2026, 10, 30, 14, 0).toISOString()

test.each([
  ["hourly-limit", "the hourly limit", today, "22:05"],
  ["five-hour-mark", "the 5-hour mark", today, "22:05"],
  ["weekly-mark", "the weekly mark", anotherDay, "Mon, Nov 30, 14:00"],
  ["spend-mark", "the spend mark", anotherDay, "Mon, Nov 30, 14:00"],
] as const)("a row held by %s says why and when", async (cause, words, nextStart, time) => {
  renderPage(async () => list({ waiting: [row(8, { pace_cause: cause, next_start: nextStart })] }))
  await advance(0)

  expect(
    within(rowOf("Follow-up 8")).getByText(`gx · waits for ${words} · next start ${time}`),
  ).toBeTruthy()
  expect(within(rowOf("Follow-up 8")).queryByText(/filed/)).toBeNull()
  const d = within(detail())
  expect(d.getByText(`Waits for ${words} · next start ${time}`)).toBeTruthy()
  expect(d.getByText("gx · follow-up 8 · filed 4m ago")).toBeTruthy()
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

const filterBox = () =>
  screen.getByRole<HTMLInputElement>("searchbox", { name: "Filter follow-ups" })
const type = (value: string) => fireEvent.change(filterBox(), { target: { value } })

test("the text filter is read from ?text= and typing keeps the box and the list", async () => {
  let land: (l: FollowUpList) => void = () => {}
  const fetchList = vi.fn<FetchFollowUps>(async () => everything())
  renderPage(fetchList, "/follow-ups?project=gx&text=follow")
  await advance(0)
  expect(filterBox().value).toBe("follow")
  expect(fetchList).toHaveBeenLastCalledWith(50, "project=gx&text=follow")

  fetchList.mockImplementation(() => new Promise((resolve) => (land = resolve)))
  const box = filterBox()
  box.focus()
  type("Follow-up 2 ")
  await advance(0)
  expect(urlQuery()).toBe("?project=gx&text=Follow-up+2+")
  expect(fetchList).toHaveBeenLastCalledWith(50, "project=gx&text=Follow-up+2")
  expect(box.value).toBe("Follow-up 2 ")
  expect(rowOf("Follow-up 1")).toBeTruthy()
  expect(screen.queryByText("Loading follow-ups")).toBeNull()

  await act(async () => land({ ...list({ failed: [failed] }), questions: 1 }))
  expect(screen.queryByRole("button", { name: /Follow-up 1/ })).toBeNull()
  expect(screen.getByText("1 question · 1 failed")).toBeTruthy()
  expect(filterBox()).toBe(box)
  expect(document.activeElement).toBe(box)
})

test("no match says so and keeps the box, and Escape clears the text", async () => {
  const fetchList = vi.fn<FetchFollowUps>(async (_, query) =>
    query.includes("text=") ? list() : everything(),
  )
  renderPage(fetchList)
  await advance(0)

  type("zzz")
  await advance(0)
  expect(screen.getByText("No matches.")).toBeTruthy()
  expect(screen.queryByText("No follow-ups yet.")).toBeNull()

  fireEvent.keyDown(filterBox(), { key: "Escape" })
  await advance(0)
  expect(filterBox().value).toBe("")
  expect(urlQuery()).toBe("")
  expect(rowOf("Follow-up 1")).toBeTruthy()
})

test("with nothing at all the page says so", async () => {
  renderPage(async () => list())
  await advance(0)
  expect(screen.getByText("No follow-ups yet.")).toBeTruthy()
  expect(screen.getByText("A judge starts as soon as someone files one.")).toBeTruthy()
  expect(screen.getByText("Nothing open")).toBeTruthy()
})

test("an empty page with no selected project has no filter row", async () => {
  renderPage(async () => list())
  await advance(0)
  expect(screen.queryByRole("button", { name: "Project" })).toBeNull()
})

test("an empty page keeps the filter row while a project is selected", async () => {
  renderPage(async () => list(), "/follow-ups?project=other")
  await advance(0)
  expect(screen.getByRole("button", { name: "Project" })).toBeTruthy()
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

const sendButton = () =>
  within(detail()).getByRole<HTMLButtonElement>("button", { name: "Send answer" })
const post = (res: QueueResult = {}) =>
  vi.fn<NonNullable<FollowUpWrites["answer"]>>(async () => res)
const pick = (option: string) =>
  fireEvent.click(within(detail()).getByRole("button", { name: option }))
const typeNote = (text: string) => {
  fireEvent.click(within(detail()).getByRole("button", { name: "Note on question 1" }))
  fireEvent.change(within(detail()).getByPlaceholderText("Note on this question"), {
    target: { value: text },
  })
}

test("Send answer posts the picked option's text and the note, and the list refetches", async () => {
  const answer = post()
  const fetchList = vi.fn<FetchFollowUps>(async () => everything())
  renderPage(fetchList, "/follow-ups", { answer })
  await advance(0)

  expect(sendButton().disabled).toBe(true)
  pick("No")
  expect(sendButton().disabled).toBe(false)
  typeNote("Later, please")
  fireEvent.click(sendButton())
  await advance(0)

  expect(answer).toHaveBeenCalledWith({
    address: "gx:follow-ups/1",
    choice: "No",
    note: "Later, please",
  })
  expect(fetchList).toHaveBeenCalledTimes(2)
})

test("a note on the recommended option is sent too", async () => {
  const answer = post()
  renderPage(async () => everything(), "/follow-ups", { answer })
  await advance(0)

  pick("Yes")
  typeNote("Check the docs")
  fireEvent.click(sendButton())
  await advance(0)

  expect(answer).toHaveBeenCalledWith({
    address: "gx:follow-ups/1",
    choice: "Yes",
    note: "Check the docs",
  })
})

test("a refused answer shows its reason and keeps the pick and the note", async () => {
  const answer = vi.fn(async () => ({ refused: true, message: "It is not waiting for an answer" }))
  renderPage(async () => everything(), "/follow-ups", { answer })
  await advance(0)

  pick("No")
  typeNote("Keep me")
  fireEvent.click(sendButton())
  await advance(0)

  expect(within(detail()).getByText("It is not waiting for an answer")).toBeTruthy()
  expect(
    within(detail()).getByPlaceholderText<HTMLTextAreaElement>("Note on this question").value,
  ).toBe("Keep me")
  expect(sendButton().disabled).toBe(false)
})

test("an answered question leaves Needs you without a reload", async () => {
  let answered = false
  const fetchList = async () => (answered ? list({ waiting: [waiting] }) : everything())
  renderPage(fetchList, "/follow-ups", {
    answer: async () => {
      answered = true
      return {}
    },
  })
  await advance(0)

  pick("No")
  fireEvent.click(sendButton())
  await advance(0)

  expect(screen.queryByText("Needs you 1")).toBeNull()
})

test("Retry shows for a failed item only and posts its address", async () => {
  const retry = vi.fn<NonNullable<FollowUpWrites["retry"]>>(async () => ({}))
  renderPage(async () => everything(), "/follow-ups", { retry })
  await advance(0)

  for (const title of ["Follow-up 1", "Follow-up 3", "Follow-up 4", "Result 6"]) {
    fireEvent.click(rowOf(title))
    await advance(0)
    expect(within(detail()).queryByRole("button", { name: "Retry" })).toBeNull()
  }
  fireEvent.click(rowOf("Follow-up 2"))
  await advance(0)
  fireEvent.click(within(detail()).getByRole("button", { name: "Retry" }))
  await advance(0)

  expect(retry).toHaveBeenCalledWith({ address: "gx:follow-ups/2" })
})

const closed = list({
  results: [
    result(7, { outcome: "fixed", detail: "Fixed by commit abc", reopenable: true }),
    result(8, { outcome: "ready", ticket: "gx:issues/12" }),
    result(9, { outcome: "not-worth-it" }),
  ],
})

test("Reopen shows only on a result the server allows", async () => {
  renderPage(async () => closed)
  await advance(0)

  expect(within(detail()).getByRole("button", { name: "Reopen" })).toBeTruthy()
  for (const title of ["Result 8", "Result 9"]) {
    fireEvent.click(rowOf(title))
    await advance(0)
    expect(within(detail()).queryByRole("button", { name: "Reopen" })).toBeNull()
  }
})

test("Reopen asks in a dialog, posts the note and selects the new address", async () => {
  const reopen = vi.fn<NonNullable<FollowUpWrites["reopen"]>>(async () => ({
    reopened: "gx:follow-ups/70",
  }))
  renderPage(async () => closed, "/follow-ups", { reopen })
  await advance(0)

  fireEvent.click(within(detail()).getByRole("button", { name: "Reopen" }))
  const dialog = within(screen.getByRole("dialog", { name: "Reopen follow-up" }))
  expect(dialog.getByText("Result 7")).toBeTruthy()
  expect(
    dialog.getByText("A new judge checks it again. It cannot close the follow-up a second time."),
  ).toBeTruthy()
  fireEvent.change(dialog.getByPlaceholderText("Note for the new judge (optional)"), {
    target: { value: "It still fails" },
  })
  fireEvent.click(dialog.getByRole("button", { name: "Reopen" }))
  await advance(0)

  expect(reopen).toHaveBeenCalledWith({ address: "gx:follow-ups/7", note: "It still fails" })
  expect(screen.queryByRole("dialog")).toBeNull()
  expect(urlQuery()).toBe("?item=gx%3Afollow-ups%2F70")
})

test("a refused Reopen shows the reason in the dialog and keeps it open", async () => {
  const reopen = async () => ({ refused: true, message: "Only a closed follow-up can reopen" })
  renderPage(async () => closed, "/follow-ups", { reopen })
  await advance(0)

  fireEvent.click(within(detail()).getByRole("button", { name: "Reopen" }))
  const dialog = within(screen.getByRole("dialog"))
  fireEvent.click(dialog.getByRole("button", { name: "Reopen" }))
  await advance(0)

  expect(dialog.getByText("Only a closed follow-up can reopen")).toBeTruthy()
  fireEvent.click(dialog.getByRole("button", { name: "Cancel" }))
  expect(screen.queryByRole("dialog")).toBeNull()
})

const urgentButton = () => part("urgent-button", detail())

const openRows: Array<[string, "asking" | "failed" | "waiting", FollowUpRow]> = [
  ["Needs you", "asking", asking],
  ["Failed", "failed", failed],
  ["Waiting", "waiting", waiting],
]

test.each(openRows)("a %s detail offers to mark or unmark urgent", async (_, group, base) => {
  for (const [extra, label] of [
    [{}, "Mark urgent"],
    [byPerson, "Remove urgent"],
  ] as const) {
    renderPage(async () => list({ [group]: [{ ...base, ...extra }] }))
    await advance(0)
    expect(urgentButton()?.textContent).toBe(label)
    cleanup()
  }
})

test("Judging and Results details have no urgent button", async () => {
  renderPage(async () => urgentBoard())
  await advance(0)
  expect(urgentButton()).toBeTruthy()

  for (const title of ["Follow-up 3", "Result 6"]) {
    fireEvent.click(rowOf(title))
    await advance(0)
    expect(within(detail()).getByText(title)).toBeTruthy()
    expect(urgentButton()).toBeNull()
  }
})

test("the urgent button sits in the action row of each group", async () => {
  renderPage(async () => everything())
  await advance(0)
  const open = () => within(detail()).getByRole("link", { name: "Open follow-up" })
  const send = within(detail()).getByRole("button", { name: "Send answer" })
  expect(urgentButton()).toBeTruthy()
  expect(follows(send, urgentButton()!)).toBe(true)
  expect(urgentButton()!.nextElementSibling).toBe(open())

  fireEvent.click(rowOf("Follow-up 2"))
  await advance(0)
  const retry = within(detail()).getByRole("button", { name: "Retry" })
  expect(retry.nextElementSibling).toBe(urgentButton())

  fireEvent.click(rowOf("Follow-up 4"))
  await advance(0)
  expect(urgentButton()!.nextElementSibling).toBe(open())
})

test.each([
  ["Mark urgent", {}, true],
  ["Remove urgent", byPerson, false],
] as const)("%s writes once without a dialog and refetches", async (label, extra, on) => {
  const urgent = vi.fn<NonNullable<FollowUpWrites["urgent"]>>(async () => ({}))
  const fetchList = vi.fn(async () => list({ waiting: [{ ...waiting, ...extra }] }))
  renderPage(fetchList, "/follow-ups", { urgent })
  await advance(0)
  const loads = fetchList.mock.calls.length

  fireEvent.click(within(detail()).getByRole("button", { name: label }))
  await advance(0)

  expect(urgent.mock.calls).toEqual([[{ address: "gx:follow-ups/4", urgent: on }]])
  expect(fetchList.mock.calls.length).toBe(loads + 1)
  expect(screen.queryByRole("dialog")).toBeNull()
  expect(within(detail()).queryByRole("textbox")).toBeNull()
})

test("the urgent write posts to the server's route", async () => {
  const fetched = vi.fn(async () => new Response("{}"))
  vi.stubGlobal("fetch", fetched)
  renderPage(async () => list({ waiting: [waiting] }))
  await advance(0)

  fireEvent.click(within(detail()).getByRole("button", { name: "Mark urgent" }))
  await advance(0)
  vi.unstubAllGlobals()

  expect(fetched).toHaveBeenCalledWith("/v1/follow-ups/urgent", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ address: "gx:follow-ups/4", urgent: true }),
  })
})

test.each([
  ["judging", "This follow-up's Judge is already running. Reload the page."],
  ["closed", "This follow-up is closed. Reload the page."],
])("a %s refusal shows inline after the button", async (reason, message) => {
  const urgent = async () => ({ refused: true, reason, message })
  renderPage(async () => list({ waiting: [waiting] }), "/follow-ups", { urgent })
  await advance(0)
  toast.mockClear()

  fireEvent.click(within(detail()).getByRole("button", { name: "Mark urgent" }))
  await advance(0)

  const alert = within(detail()).getByRole("alert")
  expect(alert.textContent).toBe(message)
  expect(urgentButton()!.nextElementSibling).toBe(alert)
  expect(urgentButton()!.textContent).toBe("Mark urgent")
  expect((urgentButton() as HTMLButtonElement).disabled).toBe(false)
  expect(toast).not.toHaveBeenCalled()
})

test.each([
  ["Mark urgent", waiting, "waiting"],
  ["Retry", failed, "failed"],
] as const)("on a phone a %s refusal takes its own line", async (label, base, group) => {
  const refuse = async () => ({ refused: true, message: "This follow-up is closed." })
  renderPage(
    async () => list({ [group]: [base] }),
    "/follow-ups",
    { urgent: refuse, retry: refuse },
    [],
    "phone",
  )
  await advance(0)
  fireEvent.click(rowOf(base.title))
  await advance(0)
  fireEvent.click(within(detail()).getByRole("button", { name: label }))
  await advance(0)

  const alert = within(detail()).getByRole("alert")
  const style = getComputedStyle(alert)
  expect([style.order, style.width]).toEqual(["1", "100%"])
  expect(getComputedStyle(alert.parentElement!).flexWrap).toBe("wrap")
})

// Retry, the urgent button and the link are wider than a 390px phone with the usual padding.
test("on a phone the failed detail narrows the link so the action row fits", async () => {
  renderPage(async () => list({ failed: [failed] }), "/follow-ups", {}, [], "phone")
  await advance(0)
  fireEvent.click(rowOf(failed.title))
  await advance(0)

  const link = within(detail()).getByRole("link", { name: "Open follow-up" })
  expect(getComputedStyle(link).paddingInline).toBe("var(--chakra-spacing-2)")
})

test.each(["waiting", "asking"] as const)(
  "a refusal stays on its own %s follow-up",
  async (group) => {
    const urgent = async () => ({ refused: true, message: "This follow-up is closed." })
    const base = group === "asking" ? asking : waiting
    renderPage(
      async () =>
        list({ [group]: [base, { ...base, address: "gx:follow-ups/8", title: "Other" }] }),
      "/follow-ups",
      { urgent },
    )
    await advance(0)
    fireEvent.click(within(detail()).getByRole("button", { name: "Mark urgent" }))
    await advance(0)
    expect(within(detail()).getByRole("alert")).toBeTruthy()

    fireEvent.click(rowOf("Other"))
    await advance(0)

    expect(within(detail()).queryByRole("alert")).toBeNull()
  },
)
