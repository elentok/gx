import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, onTestFinished, test, vi } from "vitest"
import { closeConfirm } from "../actions/confirmRequest"
import { TICK_MS } from "../connection"
import type { EpicDetail, FocusReport, SessionInfo, SessionRoundCard } from "../generated/server"
import type {
  DraftState,
  DraftedTicket,
  TicketWriter,
  TicketWriting,
} from "../generated/ticketwriting"
import type { RouteFetchers } from "../routes"
import {
  askCard,
  detailOf,
  map,
  onPhone,
  progress,
  progressRegion,
  render,
  roundChat,
  session,
  sheet,
  stepsAt,
} from "./DesignPage.testutil"
import { roundCards } from "./roundFixture"

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  // A refused confirm stays open by design; the store outlives the render.
  closeConfirm()
})

// Returns the page and the detail-fetch spy, once the detail is on screen.
async function renderWriting(over: Partial<EpicDetail>) {
  const detail = detailOf({ retro: { state: "queued", address: "gx:one-offs/07" }, ...over })
  const epic = vi.fn(async () => ({ kind: "ok" as const, detail }))
  const page = render([map("a")], [session("a")], "/d/gx:a", detail, { epic })
  await screen.findByRole("link", { name: "Design: queued" })
  epic.mockClear()
  return { page, epic }
}

test("while tickets are being written, the shown session's transcript events refetch the detail", async () => {
  const { page, epic } = await renderWriting({ ticket_writing: {} as EpicDetail["ticket_writing"] })
  // The page subscribes in a passive effect that can still be pending when the link shows.
  await waitFor(() => {
    page.emit("s-a", "session-chat-changed", {})
    expect(epic).toHaveBeenCalled()
  })
  epic.mockClear()
  page.emit("s-a", "session-chat-changed", {})
  expect(epic).toHaveBeenCalledTimes(1)
  page.emit("s-a", "session-subagent-changed", { client: "tab-1" })
  expect(epic).toHaveBeenCalledTimes(2)
  page.emit("s-a", "session-subagent-changed", { client: "tab-2" })
  page.emit("s-other", "session-chat-changed", {})
  expect(epic).toHaveBeenCalledTimes(2)
})

test("with no ticket writing, a session's transcript events leave the detail alone", async () => {
  const { page, epic } = await renderWriting({})
  page.emit("s-a", "session-chat-changed", {})
  page.emit("s-a", "session-subagent-changed", { client: "tab-1" })
  expect(epic).not.toHaveBeenCalled()
})

test("a Design planning its tickets says so in the Status view and the sidebar", async () => {
  render([map("a")], [session("a")], "/d/gx:a", detailOf({ steps: stepsAt(5) }))
  const status = await screen.findByRole("region", { name: "Writer status" })
  expect(within(status).getByText("Planning tickets")).toBeTruthy()
  expect(within(await progressRegion()).getByText("Planning tickets")).toBeTruthy()
})

test.each([
  [
    "an -impl epic and no drafts",
    [session("a")],
    { slices: [{ address: "gx:a-impl", exists: true, archived: false }] },
  ],
  ["no live session", [session("a", { status: { state: "exited" } })], {}],
])("with %s the page does not say Planning tickets", async (_, sessions, over) => {
  render([map("a")], sessions, "/d/gx:a", detailOf({ steps: stepsAt(5), ...over }))
  await screen.findByRole("region", { name: "Chat" })
  await progressRegion()
  expect(screen.queryByText("Planning tickets")).toBeNull()
})

const drafted = (number: string, state: DraftState, problems?: number): DraftedTicket => ({
  number,
  title: `Ticket ${number}`,
  state,
  problems,
})

// The writers arrive out of number order, so the page has to sort them.
const ticketWriting = (): TicketWriting => ({
  total: 14,
  written: 5,
  refused: 2,
  not_written: 1,
  published: 1,
  writers: [
    {
      number: 0,
      name: "Main agent",
      state: "failed",
      session_id: "s-a",
      started_at: "2026-01-01T10:00:00Z",
      ended_at: "2026-01-01T10:00:09Z",
      tickets: [drafted("6", "not written")],
    },
    {
      number: 1,
      name: "writer 1",
      state: "running",
      session_id: "s-a",
      call_id: "call-1",
      current_call: "Reading the spec",
      started_at: new Date(Date.now() - 252_000).toISOString(),
      tickets: [
        drafted("1", "written"),
        drafted("2", "published"),
        drafted("3", "refused", 2),
        drafted("4", "refused", 1),
        drafted("5", "waiting"),
      ],
    },
  ],
})

const writingDetail = (over: Partial<EpicDetail> = {}) =>
  detailOf({ steps: stepsAt(5), ticket_writing: ticketWriting(), ...over })

const renderWriters = async (fetchers: RouteFetchers = {}) => {
  render([map("a")], [session("a")], "/d/gx:a", writingDetail(), fetchers)
  return within(await screen.findByRole("region", { name: "Writer status" }))
}

const card = (name: string) => within(screen.getByRole("region", { name }))
const rowTexts = (name: string) =>
  card(name)
    .getAllByRole("row")
    .slice(1)
    .map((row) => row.textContent)

test("at Create tickets each writer has a card, in number order and the Main agent last", async () => {
  const status = await renderWriters()
  expect(status.getAllByRole("region").map((r) => r.getAttribute("aria-label"))).toEqual([
    "writer 1",
    "Main agent",
  ])
  expect(rowTexts("writer 1")).toEqual([
    "1Ticket 1written",
    "2Ticket 2published",
    "3Ticket 3refused · 2 problems",
    "4Ticket 4refused · 1 problem",
    "5Ticket 5waiting",
  ])
  expect(rowTexts("Main agent")).toEqual(["6Ticket 6not written"])
  expect(screen.queryByRole("textbox")).toBeNull()
})

test("a card head shows the handed-in count, the elapsed time and a running writer's call", async () => {
  await renderWriters()
  expect(card("writer 1").getByText("2 of 5")).toBeTruthy()
  expect(card("writer 1").getByText(/^4m 1\ds$/)).toBeTruthy()
  expect(card("writer 1").getByText("Reading the spec")).toBeTruthy()
  expect(card("Main agent").getByText("0 of 1")).toBeTruthy()
  expect(card("Main agent").getByText("failed · 9s")).toBeTruthy()
})

test("a writer's name links to its transcript page; the Main agent's is plain text", async () => {
  await renderWriters()
  const links = card("writer 1").getAllByRole("link")
  expect(links.map((l) => [l.textContent, l.getAttribute("href")])).toEqual([
    ["writer 1 ↗", "#/agents/s-a/subagents/call-1?from=%2Fd%2Fgx%3Aa"],
  ])
  expect(card("Main agent").queryByRole("link")).toBeNull()
  expect(card("Main agent").getByText("Main agent")).toBeTruthy()
})

const writerOf = (number: number, over: Partial<TicketWriter>): TicketWriter => ({
  number,
  name: `writer ${number}`,
  state: "running",
  tickets: [drafted("1", "waiting")],
  ...over,
})

const writingOf = (...writers: TicketWriter[]) => ({ ...ticketWriting(), writers })

const renderCards = async (...writers: TicketWriter[]) => {
  render([map("a")], [], "/d/gx:a", writingDetail({ ticket_writing: writingOf(...writers) }))
  await screen.findByRole("region", { name: "Writer status" })
}

test("a failed card says how long it ran and how many tickets it did not write", async () => {
  const times = { started_at: "2026-01-01T10:00:00Z", ended_at: "2026-01-01T10:06:28Z" }
  await renderCards(
    writerOf(1, {
      state: "failed",
      ...times,
      tickets: [
        drafted("1", "written"),
        drafted("2", "not written", 2),
        drafted("3", "not written"),
      ],
    }),
    writerOf(2, { state: "failed", tickets: [drafted("4", "not written", 1)] }),
  )
  expect(card("writer 1").getByText("failed · 6m 28s")).toBeTruthy()
  expect(card("writer 1").getByText("Stopped with 2 tickets not written.")).toBeTruthy()
  expect(rowTexts("writer 1")).toEqual([
    "1Ticket 1written",
    "2Ticket 2not written · 2 problems",
    "3Ticket 3not written",
  ])
  expect(card("writer 2").getByText("failed")).toBeTruthy()
  expect(card("writer 2").getByText("Stopped with 1 ticket not written.")).toBeTruthy()
  expect(rowTexts("writer 2")).toEqual(["4Ticket 4not written · 1 problem"])
})

// The first row is published into a Slice; the second has no address.
const sliceRows = () =>
  writerOf(0, {
    name: "Main agent",
    tickets: [{ ...drafted("1", "published"), slice: "gx:a-impl-2" }, drafted("2", "published")],
  })

const checkSliceLink = async () => {
  await renderCards(sliceRows())
  const rows = card("Main agent")
    .getAllByRole("row")
    .filter((row) => within(row).queryAllByRole("cell").length > 0)
  const links = rows.map((row) =>
    within(row)
      .queryAllByRole("link")
      .map((l) => [l.textContent, l.getAttribute("href")]),
  )
  expect(links).toEqual([[["a-impl-2", "#/e/gx:a-impl-2"]], []])
}

test("a published row with a Slice address links to its Slice", checkSliceLink)

test("on a phone a published row also links to its Slice", () => onPhone(checkSliceLink))

test("a waiting card says Waiting, with no time, call or link", async () => {
  await renderCards(writerOf(4, { state: "waiting" }))
  expect(card("writer 4").getByText("Waiting")).toBeTruthy()
  expect(card("writer 4").queryByText(/\d+s$/)).toBeNull()
  expect(card("writer 4").queryByText(/Last activity/)).toBeNull()
  expect(card("writer 4").queryByRole("link")).toBeNull()
  expect(rowTexts("writer 4")).toEqual(["1Ticket 1waiting"])
})

test("a finished card with no end time shows no elapsed time", async () => {
  // A recent start, so that a running clock would read in seconds.
  const started_at = new Date(Date.now() - 30_000).toISOString()
  await renderCards(writerOf(0, { name: "Main agent", state: "finished", started_at }))
  expect(card("Main agent").getByText("0 of 1")).toBeTruthy()
  expect(card("Main agent").queryByText(/\d+s$/)).toBeNull()
})

test("a running card counts the minutes since its last call, with no stall state or Stop", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString()
  const now = { writing: writingOf(writerOf(1, { last_call_at: ago(10) })) }
  const page = render([map("a")], [session("a")], "/d/gx:a", writingDetail(), {
    epic: async () => ({ kind: "ok", detail: writingDetail({ ticket_writing: now.writing }) }),
    ...roundChat(null),
  })
  await screen.findByText("Last activity 10 min ago")
  await act(() => vi.advanceTimersByTimeAsync(20 * 60_000))
  expect(card("writer 1").getByText("Last activity 30 min ago")).toBeTruthy()
  expect(card("writer 1").queryByText(/failed|stalled/)).toBeNull()
  expect(screen.queryByRole("button", { name: /^Stop/ })).toBeNull()

  now.writing = writingOf(writerOf(1, { last_call_at: ago(0) }))
  page.emit("s-a", "session-chat-changed", {})
  await screen.findByText("Last activity 0 min ago")
})

// Renders the cards over a detail the test can change, with the connection's tick running.
const renderTicking = async (writer: TicketWriter) => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  const now = { writing: writingOf(writer) }
  const epic = vi.fn(async () => ({
    kind: "ok" as const,
    detail: writingDetail({ ticket_writing: now.writing }),
  }))
  const page = render([map("a")], [session("a")], "/d/gx:a", writingDetail(), {
    epic,
    ...roundChat(null),
  })
  await screen.findByRole("region", { name: "Writer status" })
  const timer = setInterval(page.tick, TICK_MS)
  onTestFinished(() => clearInterval(timer))
  return { now, epic }
}

test("with a running writer and no event, the next tick reads its new last call", async () => {
  const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString()
  const { now } = await renderTicking(writerOf(1, { last_call_at: ago(10) }))
  await screen.findByText("Last activity 10 min ago")
  now.writing = writingOf(writerOf(1, { last_call_at: ago(0) }))
  await act(() => vi.advanceTimersByTimeAsync(TICK_MS))
  expect(card("writer 1").getByText(/^Last activity [01] min ago$/)).toBeTruthy()
})

test("with no running writer, the ticks add no read", async () => {
  const { epic } = await renderTicking(writerOf(1, { state: "waiting" }))
  const reads = epic.mock.calls.length
  await act(() => vi.advanceTimersByTimeAsync(5 * TICK_MS))
  expect(epic.mock.calls.length).toBe(reads)
})

test("the totals line and the sidebar count the written tickets", async () => {
  const status = await renderWriters()
  expect(status.getByText("5 of 14 written").parentElement?.textContent).toBe(
    "5 of 14 written · 2 refused · 1 not written",
  )
  expect(status.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("5")
  const p = await progress()
  const step = p.getByText("Create tickets").closest("li")!
  expect(within(step).getByText("5 of 14 written")).toBeTruthy()
  expect(p.getAllByText(/ written$/)).toHaveLength(1)
})

test("the totals line drops its tails at zero", async () => {
  const writing = { ...ticketWriting(), refused: 0, not_written: 0 }
  render([map("a")], [], "/d/gx:a", writingDetail({ ticket_writing: writing }))
  const status = within(await screen.findByRole("region", { name: "Writer status" }))
  expect(status.getByText("5 of 14 written").parentElement?.textContent).toBe("5 of 14 written")
})

const allPublished = (): TicketWriting => ({
  total: 2,
  written: 2,
  refused: 0,
  not_written: 0,
  published: 2,
  writers: [
    writerOf(1, { state: "finished", tickets: [drafted("1", "published")] }),
    writerOf(2, { state: "finished", tickets: [drafted("2", "published")] }),
  ],
})

test("with every ticket published, the totals and the sidebar say published in the done tone", async () => {
  render([map("a")], [], "/d/gx:a", writingDetail({ ticket_writing: allPublished() }))
  const status = within(await screen.findByRole("region", { name: "Writer status" }))
  expect(status.getByText("2 of 2 published").parentElement?.textContent).toBe("2 of 2 published")
  expect(status.getByRole("progressbar").getAttribute("data-tone")).toBe("done")
  expect(rowTexts("writer 2")).toEqual(["2Ticket 2published"])
  const step = (await progress()).getByText("Create tickets").closest("li")!
  expect(within(step).getByText("2 of 2 published")).toBeTruthy()
})

test("with some tickets only written, the totals keep the written words and tone", async () => {
  const writing = { ...allPublished(), published: 1 }
  render([map("a")], [], "/d/gx:a", writingDetail({ ticket_writing: writing }))
  const status = within(await screen.findByRole("region", { name: "Writer status" }))
  expect(status.getByText("2 of 2 written")).toBeTruthy()
  expect(status.getByRole("progressbar").getAttribute("data-tone")).toBe("running")
  expect(screen.queryByText("2 of 2 published")).toBeNull()
})

test("a ticket event of the -impl epic reads the published rows", async () => {
  const now = { writing: { ...allPublished(), published: 0 } }
  const page = render(
    [map("a", { slices: ["gx:a-impl"] })],
    [],
    "/d/gx:a",
    writingDetail({ ticket_writing: now.writing }),
    {
      epic: async () => ({ kind: "ok", detail: writingDetail({ ticket_writing: now.writing }) }),
    },
  )
  await screen.findByRole("region", { name: "Writer status" })
  now.writing = allPublished()
  page.emit("gx:a-impl/01", "ticket-changed", {})
  await screen.findAllByText("2 of 2 published")
})

test("on a phone the steps sheet has the count and the table has no header row", () =>
  onPhone(async () => {
    render([map("a")], [], "/d/gx:a", writingDetail())
    await screen.findByRole("region", { name: "Writer status" })
    expect(card("Main agent").getAllByRole("row")).toHaveLength(1)
    expect(card("Main agent").queryByRole("columnheader")).toBeNull()
    fireEvent.click(screen.getByRole("button", { name: "Show progress steps" }))
    expect(within(sheet()!).getByText("5 of 14 written")).toBeTruthy()
  }))

test("Status and Chat both count as on screen, and Status brings the cards back", async () => {
  const focus = vi.fn(async () => {})
  await renderWriters({ focus, ...roundChat(null) })
  const view = within(screen.getByRole("group", { name: "Writing view" }))
  const pressed = () =>
    view.getAllByRole("button").map((b) => [b.textContent, b.getAttribute("aria-pressed")])
  expect(pressed()).toEqual([
    ["Status", "true"],
    ["Chat", "false"],
  ])
  const lastCard = () => (focus.mock.lastCall as unknown as [FocusReport])[0].card
  // The report is sent from an effect, which can run after the cards are on screen.
  await waitFor(() => expect(lastCard()).toBe(true))
  fireEvent.click(view.getByRole("button", { name: "Chat" }))
  expect(await screen.findByRole("button", { name: "Note" })).toBeTruthy()
  expect(screen.getByRole("region", { name: "Chat" })).toBeTruthy()
  expect(screen.queryByRole("region", { name: "writer 1" })).toBeNull()
  await waitFor(() => expect(lastCard()).toBe(true))
  fireEvent.click(view.getByRole("button", { name: "Status" }))
  expect(screen.getByRole("region", { name: "writer 1" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Note" })).toBeNull()
})

// A Design at Create tickets whose chat and writing data the test can change under the page.
async function renderAsking(over: RouteFetchers = {}) {
  const now: { round: unknown[] | null; writing: TicketWriting } = {
    round: [askCard],
    writing: ticketWriting(),
  }
  const page = render([map("a")], [session("a")], "/d/gx:a", writingDetail(), {
    epic: async () => ({ kind: "ok", detail: writingDetail({ ticket_writing: now.writing }) }),
    chat: (...args) => roundChat(now.round).chat!(...args),
    ...over,
  })
  await screen.findByRole("group", { name: "Questions" })
  return { page, now }
}

const writingView = () => within(screen.getByRole("group", { name: "Writing view" }))
const pressedViews = () =>
  writingView()
    .getAllByRole("button")
    .map((b) => [b.textContent, b.getAttribute("aria-pressed")])
const statusShown = [
  ["Status", "true"],
  ["Chat", "false"],
]
const countLine = () => screen.getByText("5 of 14 written", { selector: "span" }).parentElement!

test("a round adds the Questions tab, opens it, and puts the count line above the sheet", async () => {
  await renderAsking()
  expect(pressedViews()).toEqual([
    ["Status", "false"],
    ["Questions (0 of 1)", "true"],
    ["Chat", "false"],
  ])
  expect(screen.queryByRole("group", { name: "View" })).toBeNull()
  expect(screen.getByRole("region", { name: "Chat" })).toBeTruthy()
  const line = await waitFor(countLine)
  expect(line.textContent).toBe("5 of 14 written · 2 refused · 1 not written · 1 writer running")
  const sheet = screen.getByRole("group", { name: "Questions" })
  expect(line.compareDocumentPosition(sheet) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test("the count line takes the working card's place above the sheet; Chat keeps the card", async () => {
  const running = { kind: "subagent", label: "writer", started_at: new Date().toISOString() }
  await renderAsking({
    chat: async () => ({
      kind: "ok",
      detail: {
        conversation_id: "c1",
        messages: [],
        questions: roundCards([askCard] as SessionRoundCard[]),
        tasks: [running],
      } as never,
    }),
  })
  await waitFor(countLine)
  expect(screen.queryByRole("list", { name: "Tasks" })).toBeNull()
  fireEvent.click(writingView().getByRole("button", { name: "Chat" }))
  expect(screen.getByRole("list", { name: "Tasks" })).toBeTruthy()
})

test("the count line follows the writers, and leaves out its zero parts", async () => {
  const { page, now } = await renderAsking()
  await waitFor(countLine)
  const [main, first] = ticketWriting().writers
  now.writing = { ...ticketWriting(), writers: [first, { ...main, state: "running" }] }
  page.emit("s-a", "session-chat-changed", {})
  await waitFor(() => expect(countLine().textContent).toMatch(/ · 2 writers running$/))
  now.writing = { ...ticketWriting(), refused: 0, not_written: 0, writers: [main] }
  page.emit("s-a", "session-chat-changed", {})
  await waitFor(() => expect(countLine().textContent).toBe("5 of 14 written"))
})

test("Status and Chat stay reachable while the round is open", async () => {
  await renderAsking()
  fireEvent.click(writingView().getByRole("button", { name: "Status" }))
  expect(screen.getByRole("region", { name: "writer 1" })).toBeTruthy()
  expect(screen.getByRole("region", { name: "Writer status" })).toBeTruthy()
  expect(screen.queryByRole("group", { name: "Questions" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Send answers" })).toBeNull()
  fireEvent.click(writingView().getByRole("button", { name: "Chat" }))
  expect(screen.getByRole("button", { name: "Send answers" })).toBeTruthy()
  expect(screen.queryByRole("region", { name: "writer 1" })).toBeNull()
  expect(screen.queryByRole("group", { name: "Questions" })).toBeNull()
  expect(screen.queryByText(/writer running/)).toBeNull()
  fireEvent.click(writingView().getByRole("button", { name: /^Questions/ }))
  expect(screen.getByRole("group", { name: "Questions" })).toBeTruthy()
})

test("a picked answer still counts while Status is selected and is still picked back in Questions", async () => {
  await renderAsking()
  const alpha = () =>
    within(screen.getByRole("group", { name: "Questions" })).getByRole("button", { name: "Alpha" })
  fireEvent.click(alpha())
  const picked = alpha().getAttribute("aria-pressed")
  fireEvent.click(writingView().getByRole("button", { name: "Status" }))
  expect(pressedViews()).toEqual([
    ["Status", "true"],
    ["Questions (1 of 1)", "false"],
    ["Chat", "false"],
  ])
  fireEvent.click(writingView().getByRole("button", { name: /^Questions/ }))
  expect(picked).toBe("true")
  expect(alpha().getAttribute("aria-pressed")).toBe("true")
})

test("sending the answers returns to Status, also once the round is gone", async () => {
  const answer = vi.fn(async () => ({}))
  const { page, now } = await renderAsking({ answer })
  // A Chat pick from before the round must not come back after it.
  fireEvent.click(writingView().getByRole("button", { name: "Chat" }))
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  fireEvent.click(await screen.findByRole("button", { name: "Send anyway" }))
  await screen.findByRole("region", { name: "writer 1" })
  now.round = null
  page.emit("s-a", "session-chat-changed", {})
  await waitFor(() => expect(pressedViews()).toEqual(statusShown))
})

test("Escape from Questions returns to Status", async () => {
  await renderAsking()
  // The chat adds its Escape listener in an effect that may not have run yet, so press again until it answers.
  await waitFor(() => {
    fireEvent.keyDown(window, { key: "Escape" })
    expect(screen.getByRole("region", { name: "writer 1" })).toBeTruthy()
  })
  expect(writingView().getByRole("button", { name: "Status" }).getAttribute("aria-pressed")).toBe(
    "true",
  )
})

const blocked: Partial<SessionInfo> = {
  status: { state: "blocked" },
  failure: { kind: "blocked", why: "dialog", label: "Waiting at a prompt in the terminal" },
}
const chatShown = [
  ["Status", "false"],
  ["Chat", "true"],
]
const pick = (name: string) => fireEvent.click(writingView().getByRole("button", { name }))
const notice = () => screen.findByRole("button", { name: "Close dialog" })

async function renderNeeding(over: Partial<SessionInfo>, round: unknown[] | null = null) {
  const page = render(
    [map("a")],
    [session("a", over)],
    "/d/gx:a",
    writingDetail(),
    roundChat(round),
  )
  await screen.findByRole("group", { name: "Writing view" })
  return {
    page,
    become: (next: Partial<SessionInfo>) => act(() => page.setSessions([session("a", next)])),
  }
}

test("a session that needs the person opens Chat on load, with its notice", async () => {
  await renderNeeding(blocked)
  expect(pressedViews()).toEqual(chatShown)
  expect(await notice()).toBeTruthy()
})

test("a need leaves a picked Status, and the page returns to Status when it goes", async () => {
  const { become } = await renderNeeding({})
  pick("Chat")
  pick("Status")
  await become(blocked)
  expect(pressedViews()).toEqual(chatShown)
  await become({})
  expect(pressedViews()).toEqual(statusShown)
})

test("a Status pick during a need holds for that need only", async () => {
  const { become } = await renderNeeding(blocked)
  pick("Status")
  // A new read of the same need.
  await become({ ...blocked })
  expect(pressedViews()).toEqual(statusShown)
  await become({})
  await become(blocked)
  expect(pressedViews()).toEqual(chatShown)
})

test("a Chat pick made during a need stays after it", async () => {
  const { become } = await renderNeeding(blocked)
  pick("Status")
  pick("Chat")
  await become({})
  expect(pressedViews()).toEqual(chatShown)
})

test("a gx card at the chat tail opens Chat", async () => {
  const { become } = await renderNeeding({})
  expect(pressedViews()).toEqual(statusShown)
  await become({ actionable: { gx_raised: true, reason: "gx stopped the session" } })
  expect(pressedViews()).toEqual(chatShown)
})

test("a rate limited session stays on Status", async () => {
  await renderNeeding({ failure: { kind: "rate-limit", label: "Rate limited" } })
  expect(pressedViews()).toEqual(statusShown)
})

test("with a round open, a need leaves a picked Status for Questions", async () => {
  const { become } = await renderNeeding({}, [askCard])
  await screen.findByRole("group", { name: "Questions" })
  pick("Status")
  await become(blocked)
  expect(screen.getByRole("group", { name: "Questions" })).toBeTruthy()
})

test("a need does not move a reader who is on Chat in a round", async () => {
  const { become } = await renderNeeding({}, [askCard])
  await screen.findByRole("group", { name: "Questions" })
  pick("Chat")
  await become(blocked)
  expect(pressedViews()).toContainEqual(["Chat", "true"])
})

test.each([
  ["another step with writer data", { steps: stepsAt(6) }],
  [
    "Create tickets with an -impl epic and no writer data",
    {
      ticket_writing: undefined,
      slices: [{ address: "gx:a-impl", exists: true, archived: false }],
    },
  ],
])("%s keeps today's page", async (_, over) => {
  render([map("a")], [session("a")], "/d/gx:a", writingDetail(over))
  const p = await progress()
  await p.findByText("Create tickets")
  expect(screen.getByRole("region", { name: "Chat" })).toBeTruthy()
  expect(screen.queryByRole("group", { name: "Writing view" })).toBeNull()
  expect(screen.queryByText("5 of 14 written")).toBeNull()
})
