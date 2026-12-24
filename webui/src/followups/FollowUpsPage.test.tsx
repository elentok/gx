// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { MemoryRouter, useLocation } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { setBionicReading } from "../bionicReading"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { FollowUpList, FollowUpResult, FollowUpRow } from "../generated/followuplist"
import { renderThemed } from "../ui/render"
import type { QueueResult } from "../generated/server"
import type { FollowUpWrites } from "./followUpWrites"
import { FollowUpsPage } from "./FollowUpsPage"
import { headerLine, secondLine, type FetchFollowUps } from "./followups"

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
) {
  renderThemed(
    <MemoryRouter initialEntries={[url]}>
      <ConnectionContext.Provider value={fakeConnection(heard)}>
        <FollowUpsPage fetchList={fetchList} writes={writes} />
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
