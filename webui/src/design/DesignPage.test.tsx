import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, onTestFinished, test, vi } from "vitest"
import { closeConfirm } from "../actions/confirmRequest"
import { ConnectionContext, TICK_MS, type Connection, type ConnectionState } from "../connection"
import type {
  EpicDetail,
  EpicDetailRow,
  EpicList,
  EpicListRow,
  MapStep,
  SessionInfo,
  SessionRoundCard,
  FocusReport,
} from "../generated/server"
import type {
  DraftState,
  DraftedTicket,
  TicketWriter,
  TicketWriting,
} from "../generated/ticketwriting"
import { appRoutes, type RouteFetchers } from "../routes"
import { roundCards } from "./roundFixture"
import { renderThemed } from "../ui/render"

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  // A refused confirm stays open by design; the store outlives the render.
  closeConfirm()
})

const hoursAgo = (h: number) => new Date(Date.now() - h * 3_600_000).toISOString()

const map = (name: string, over: Partial<EpicListRow> = {}): EpicListRow => ({
  address: `gx:${name}`,
  project: "gx",
  name,
  kind: "map",
  state: "designing",
  done: 0,
  total: 0,
  queued: false,
  queueable: false,
  blockers: [],
  addresses: [`gx:${name}`],
  workspace: "Default",
  ...over,
})

const session = (name: string, over: Partial<SessionInfo> = {}): SessionInfo => ({
  id: `s-${name}`,
  project: "gx",
  dir: "/x",
  harness: "claude",
  ticket: `gx:${name}/01`,
  design: true,
  status: { state: "idle" },
  status_changed_at: hoursAgo(1),
  run_started_at: hoursAgo(1),
  unread: {},
  actionable: {},
  auto_advance: true,
  auto_queue: false,
  ...over,
})

const STEPS: [string, string][] = [
  ["chart", "Chart"],
  ["resolve-tickets", "Resolve tickets"],
  ["spec", "Spec"],
  ["review", "Review"],
  ["grill-findings", "Grill findings"],
  ["create-tickets", "Create tickets"],
  ["branch", "Branch"],
  ["done", "Done"],
]

// The step at `current` is current, those before are done, the rest todo.
const stepsAt = (current: number): MapStep[] =>
  STEPS.map(([step, label], i) => ({
    step,
    label,
    state: i < current ? "done" : i === current ? "current" : "todo",
  }))

const ticketRow = (n: string, title: string, over: Partial<EpicDetailRow> = {}): EpicDetailRow => ({
  address: `gx:a/${n}`,
  title,
  rendered_status: "open",
  ...over,
})

const detailOf = (over: Partial<EpicDetail> = {}): EpicDetail => ({
  address: "gx:a",
  kind: "map",
  summary: "",
  done: 0,
  total: 0,
  agent_time: 0,
  cost_total: 0,
  stats: {},
  rows: [],
  queueable: false,
  queued: false,
  steps: stepsAt(1),
  ...over,
})

function render(
  epics: EpicListRow[],
  sessions: SessionInfo[],
  path: string | { pathname: string; state: unknown } = "/d/gx:a",
  detail: EpicDetail = detailOf(),
  fetchers: RouteFetchers = {},
) {
  let state = {
    snapshot: { sessions },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const listeners = new Set<() => void>()
  const events = new Set<Parameters<Connection["onEvent"]>[0]>()
  const conn = {
    clientId: "tab-1",
    getState: () => state,
    subscribe: (fn: () => void) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    onEvent: (fn: Parameters<Connection["onEvent"]>[0]) => {
      events.add(fn)
      return () => events.delete(fn)
    },
    refresh: () => {},
  } as unknown as Connection
  const list: EpicList = { epics, follow_ups: [] }
  const router = createMemoryRouter(
    appRoutes({
      epicList: async () => list,
      epic: async () => ({ kind: "ok", detail }),
      ...fetchers,
    }),
    { initialEntries: [path] },
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  const setSessions = (next: SessionInfo[]) => {
    state = { ...state, snapshot: { sessions: next } } as unknown as ConnectionState
    act(() => {
      for (const fn of listeners) fn()
    })
  }
  const emit: Parameters<Connection["onEvent"]>[0] = (...event) =>
    act(() => {
      for (const fn of events) fn(...event)
    })
  const tick = () => {
    state = { ...state, tick: state.tick + 1 }
    act(() => {
      for (const fn of listeners) fn()
    })
  }
  return Object.assign(router, { setSessions, emit, tick })
}

const metaText = async () => (await screen.findByTestId("page-header-meta")).textContent
const agentBlock = async () =>
  within((await screen.findByText("Agent")).parentElement as HTMLElement)

test("the meta line holds no model and no epic link; the menu's Agent block has the tier and no Model row", async () => {
  render(
    [map("a")],
    [session("a", { harness: "codex", tier: "worker", model: "gpt-5.3-codex", effort: "medium" })],
  )
  expect(await metaText()).toBe("")
  expect(screen.queryByRole("link", { name: /Design epic/ })).toBeNull()
  await openMenu()
  const block = await agentBlock()
  expect(block.queryByText("Model")).toBeNull()
  expect(block.queryByText(/GPT-5.3-Codex/)).toBeNull()
  expect(block.getByText("Tier").nextSibling?.textContent).toBe("Worker")
  expect(block.queryByText("Effort")).toBeNull()
})

test("the header shows Milestone N of the Initiative when the detail has it, and nothing otherwise", async () => {
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({ milestone: 3, initiative: "Launch", initiative_address: "gx:launch" }),
  )
  const line = await screen.findByTestId("back-link")
  expect(line.textContent).toBe("Milestone 3 of Launch")
  expect(within(line).getByRole("link").getAttribute("href")).toBe("#/initiatives/gx:launch")
  cleanup()
  render([map("a")], [])
  await metaText()
  expect(screen.queryByTestId("back-link")).toBeNull()
})

test("on a phone the Agent block shows Effort and Tier, and no model", () =>
  onPhone(async () => {
    render([map("a")], [session("a", { tier: "worker", model: "sonnet", effort: "medium" })])
    await openMenu()
    const block = await agentBlock()
    expect(block.queryByText("Model")).toBeNull()
    expect(block.getByText("Effort").nextSibling?.textContent).toBe("medium")
    expect(block.getByText("Tier").nextSibling?.textContent).toBe("Worker")
  }))

test("a switched model adds the by-hand row", async () => {
  render(
    [map("a")],
    [session("a", { tier: "worker", model: "opus", effort: "max", model_switched: true })],
  )
  await openMenu()
  expect((await agentBlock()).getByText("switched by hand")).toBeTruthy()
})

test("with no session the menu has no Agent block, and Open design epic is its first item and opens the epic page", async () => {
  const router = render([map("a")], [])
  await openMenu()
  expect(screen.queryByText("Agent")).toBeNull()
  expect((await screen.findAllByRole("menuitem"))[0].textContent).toBe("Open design epic")
  fireEvent.click(screen.getByRole("menuitem", { name: "Open design epic" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/e/gx:a"))
})

test("Copy ID copies the address, with no session", async () => {
  const writeText = vi.fn(async () => {})
  vi.stubGlobal("navigator", { clipboard: { writeText } })
  try {
    render([map("a")], [], "/d/gx:a", detailOf())
    await openMenu()
    const item = await screen.findByRole("menuitem", { name: /^Copy ID/ })
    expect(deleteItem()).toBeNull()
    fireEvent.click(item)
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("gx:a"))
  } finally {
    vi.unstubAllGlobals()
  }
})

test("the title row holds the Design name and More actions, with no picker or state label", async () => {
  render([map("a"), map("b")], [session("a", { status: { state: "working" } })])
  await screen.findByRole("button", { name: "More actions" })
  const title = screen.getByRole("heading", { level: 1 })
  expect(title.textContent).toBe("a")
  expect(within(title).queryByRole("button")).toBeNull()
  expect(screen.queryByRole("link", { name: /^←/ })).toBeNull()
  const more = screen.getByRole("button", { name: "More actions" })
  // The ⋯ is the header slot's last child, not a part of the session strip.
  const slot = screen.getByTestId("page-header-actions")
  expect(slot.lastElementChild?.contains(more)).toBe(true)
  expect(within(slot).getAllByRole("button", { name: "More actions" })).toHaveLength(1)
  expect(screen.queryByRole("button", { name: "New session" })).toBeNull()
  expect(screen.queryByRole("button", { name: /live/ })).toBeNull()
  expect(screen.queryByLabelText("Filter Designs")).toBeNull()
  expect(screen.queryByRole("link", { name: /^b/ })).toBeNull()
  expect(screen.queryByText(/designing|working/i)).toBeNull()
  expect(screen.getByRole("region", { name: "Chat" })).toBeTruthy()
  expect(screen.getByRole("region", { name: "Progress" })).toBeTruthy()
})

const ringOf = () => document.querySelector("[data-kind][data-tone]") as HTMLElement

test.each([
  ["done", { steps: stepsAt(8) }, [], "done", false],
  [
    "a live session with an Actionable",
    {},
    [session("a", { actionable: { reason: "question" } })],
    "waiting",
    false,
  ],
  ["the working flag", { working: true }, [], "running", true],
  [
    "a working session but no working flag",
    {},
    [session("a", { status: { state: "working" } })],
    "running",
    false,
  ],
  ["an idle live session", {}, [session("a")], "running", false],
  ["only an Exited session", {}, [session("a", { status: { state: "exited" } })], "muted", false],
  ["no session", {}, [], "muted", false],
])("a Design page with %s", async (_n, over, sessions, tone, comet) => {
  render([map("a")], sessions, "/d/gx:a", detailOf({ ...over, ring_progress: 40 }))
  expect(await screen.findByText("40%")).toBeTruthy()
  expect(ringOf().getAttribute("data-kind")).toBe("design")
  expect(ringOf().getAttribute("data-tone")).toBe(tone)
  expect(!!screen.queryByTestId("comet")).toBe(comet)
})

test("a working Design draws the purple arc", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ working: true, ring_progress: 40 }))
  await screen.findByText("40%")
  expect(ringOf().getAttribute("data-arc")).toBe("kind.design.fg")
})

test("a session changing state or background mark refetches the detail", async () => {
  const epic = vi.fn(async () => ({ kind: "ok" as const, detail: deletable }))
  const router = render([map("a")], [session("a")], "/d/gx:a", deletable, { epic })
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(1))
  router.setSessions([session("a", { status: { state: "working" } })])
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(2))
  router.setSessions([session("a", { status: { state: "working", background: true } })])
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(3))
})

test("the ring sits in the header actions after the title at 56px, and at 44px on a phone", async () => {
  render([map("a")], [])
  await screen.findByText("0%")
  const title = screen.getByRole("heading", { level: 1 })
  expect(title.compareDocumentPosition(ringOf()) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(ringOf().querySelector("svg")?.getAttribute("viewBox")).toBe("0 0 56 56")
  cleanup()
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }))
  try {
    render([map("a")], [])
    await screen.findByText("0%")
    expect(ringOf().querySelector("svg")?.getAttribute("viewBox")).toBe("0 0 44 44")
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a tablet-width Design page gives the chat the full width, leaving the footer room", async () => {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: query === "(min-width: 40em)",
    addEventListener() {},
    removeEventListener() {},
  }))
  try {
    render([map("a")], [])
    await screen.findByText("0%")
    const grid = screen.getByRole("region", { name: "Chat" }).parentElement!
    expect(getComputedStyle(grid).gridTemplateColumns).not.toContain("300px")
    expect(screen.queryByRole("region", { name: "Progress" })).toBeNull()
  } finally {
    vi.unstubAllGlobals()
  }
})

test("the countdown keeps running after Close dialog", async () => {
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response("{}", { status: 200 }))
  render(
    [map("a")],
    [
      session("a", {
        status: { state: "blocked" },
        failure: { kind: "blocked", why: "dialog", label: "Waiting at a prompt in the terminal" },
        auto_advance_at: new Date(Date.now() + 30000).toISOString(),
      }),
    ],
    "/d/gx:a",
    detailOf(),
    {
      chat: async () => ({
        kind: "ok",
        detail: { conversation_id: "c1", messages: [], questions: [] },
      }),
    },
  )
  fireEvent.click(await screen.findByRole("button", { name: "Close dialog" }))
  await waitFor(() =>
    expect(fetchSpy).toHaveBeenCalledWith(
      "/v1/sessions/keys",
      expect.objectContaining({ method: "POST" }),
    ),
  )
  expect(fetchSpy).not.toHaveBeenCalledWith("/v1/sessions/auto-advance/cancel", expect.anything())
  expect(await screen.findByText(/Continuing in \d+s/)).toBeTruthy()
  fetchSpy.mockRestore()
})

test("without a session the title row offers to start one", async () => {
  render([map("a")], [])
  expect(await screen.findByRole("button", { name: "Start design session" })).toBeTruthy()
})

const failedStart = { pathname: "/d/gx:a", state: { startFailure: "agent binary missing" } }

test.each([
  ["design", { epic: "gx:a", model: "gpt-6.1-sol" }],
  ["worker", { epic: "gx:a" }],
])(
  "after a v1 start refusal of the %s model the Start button opens with %o",
  async (role, body) => {
    vi.stubGlobal("fetch", async () =>
      Response.json({
        models: [{ id: "gpt-6.1-sol", efforts: ["high"] }],
        aliases: [],
        refreshing: false,
      }),
    )
    onTestFinished(() => void vi.unstubAllGlobals())
    const openDesign = vi.fn(async () => ({}))
    const startRefused = {
      refused: true,
      reason: "codex-v1-model",
      message: "old-model is v1",
      role,
      model: "old-model",
    }
    render(
      [map("a")],
      [],
      { pathname: "/d/gx:a", state: { startFailure: "old-model is v1", startRefused } },
      detailOf(),
      { openDesign },
    )
    fireEvent.click(await screen.findByRole("button", { name: "Start design session" }))
    if (role === "design") {
      const picker = within(await screen.findByRole("dialog", { name: "Pick another model" }))
      expect(picker.getByRole("alert").textContent).toContain("old-model is v1")
      expect(openDesign).not.toHaveBeenCalled()
      await picker.findByRole("radio", { name: /gpt-6.1-sol/i })
      fireEvent.click(picker.getByRole("button", { name: "Use model" }))
    }
    await waitFor(() => expect(openDesign).toHaveBeenCalledWith(body))
  },
)

test("a failed start's reason shows above Start design session when the map has no session", async () => {
  render([map("a")], [], failedStart)
  const button = await screen.findByRole("button", { name: "Start design session" })
  const alert = screen.getByRole("alert")
  expect(alert.textContent).toBe("agent binary missing")
  expect(alert.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test("a failed start's reason stays under the header when an exited session exists", async () => {
  render([map("a")], [session("a", { status: { state: "exited" } })], failedStart)
  const button = await screen.findByRole("button", { name: "More actions" })
  const alert = screen.getByRole("alert")
  expect(alert.textContent).toBe("agent binary missing")
  expect(alert.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
})

test("a chart-step map with an exited session shows the session header, never the New Design form", async () => {
  render(
    [map("a")],
    [session("a", { status: { state: "exited" } })],
    "/d/gx:a",
    detailOf({ steps: stepsAt(0) }),
  )
  await openMenu()
  fireEvent.click(await screen.findByRole("menuitem", { name: /New session/ }))
  expect(screen.queryByRole("form", { name: "New Design" })).toBeNull()
  expect(screen.queryByLabelText("Epic slug")).toBeNull()
})

test("a Design with no map yet and no session still offers Start design session", async () => {
  render([], [])
  expect(await screen.findByRole("button", { name: "Start design session" })).toBeTruthy()
  expect(screen.queryByRole("form", { name: "New Design" })).toBeNull()
})

const progress = async () => within(await screen.findByRole("region", { name: "Progress" }))

const exited = session("a", { status: { state: "exited" }, auto_advance: false })
const continueButton = () => screen.queryByRole("button", { name: "Continue" })

test("once the session ends at Create tickets, Continue resumes the Design", async () => {
  const openDesign = vi.fn(async () => ({}))
  const router = render(
    [map("a")],
    [session("a", { auto_advance: false })],
    "/d/gx:a",
    detailOf({ steps: stepsAt(5) }),
    { openDesign },
  )
  await progress()
  expect(continueButton()).toBeNull()
  router.setSessions([exited])
  expect(continueButton()).not.toBeNull()
  fireEvent.click(continueButton()!)
  await waitFor(() => expect(openDesign).toHaveBeenCalledWith({ epic: "gx:a" }))
})

test("a stopped session at another step offers no Continue", async () => {
  render([map("a")], [exited], "/d/gx:a", detailOf({ steps: stepsAt(4) }))
  await progress()
  expect(continueButton()).toBeNull()
})

test("Progress shows the eight steps with their marks and the server's labels", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(2) }))
  const p = await progress()
  await p.findByText("Spec")
  const steps = p.getAllByRole("listitem").filter((li) => li.hasAttribute("data-step"))
  expect(steps.map((li) => li.textContent)).toEqual([
    "✓Chart",
    "✓Resolve tickets",
    "▶Spec",
    "○Review",
    "○Grill findings",
    "○Create tickets",
    "○Branch",
    "○Done",
  ])
})

test("while Resolve tickets is current its tickets show: closed folded, current highlighted, blocked locked", async () => {
  const rows = [
    ticketRow("01", "Chart it", { rendered_status: "done" }),
    ticketRow("02", "Cancelled one", { rendered_status: "cancelled" }),
    ticketRow("03", "Chat content", { current: true }),
    ticketRow("04", "Later one", { blocked: true }),
  ]
  render([map("a")], [], "/d/gx:a", detailOf({ rows, total: 4, done: 2 }))
  const p = await progress()
  expect(await p.findByText("2 closed · 1 cancelled")).toBeTruthy()
  expect(p.queryByText("Chart it")).toBeNull()
  const current = (await p.findByText("Chat content")).closest("[data-current]")
  expect(current).toBeTruthy()
  expect(
    within(p.getByText("Later one").parentElement as HTMLElement).getByLabelText("Blocked"),
  ).toBeTruthy()
  expect(within(current as HTMLElement).queryByLabelText("Blocked")).toBeNull()
})

// Run order differs from id order, with closed rows between the open ones. The current row is 3rd
// here, but 4th by id and 2nd among the open rows.
const runOrderRows = () => [
  ticketRow("05", "Open five"),
  ticketRow("04", "Done four", { rendered_status: "done" }),
  ticketRow("03", "Current three", { current: true }),
  ticketRow("01", "Dropped one", { rendered_status: "cancelled" }),
  ticketRow("02a", "Fork of two", { parent: "gx:a/02" }),
  ticketRow("02", "Open two"),
]

test("the tickets show one closed line, then the open ones flat in the order given", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ rows: runOrderRows() }))
  const p = await progress()
  const closed = await p.findByText("2 closed · 1 cancelled")
  const links = p.getAllByRole("link")
  expect(links.map((l) => l.textContent)).toEqual([
    "Open five",
    "Current three",
    "Fork of two",
    "Open two",
  ])
  expect(closed.compareDocumentPosition(links[0]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(p.getAllByText(/\d+ closed/)).toHaveLength(1)
  expect(p.queryByText(/Not started/)).toBeNull()
})

test("the desktop counter takes the current ticket's position in the rows given", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ rows: runOrderRows() }))
  expect((await screen.findByTestId("page-header-subtitle")).textContent).toMatch(
    /^Resolve tickets · 03 Current three \(3 of 6\)/,
  )
})

test("the phone counter takes the current ticket's position in the rows given", () =>
  onPhone(async () => {
    render([map("a")], [], "/d/gx:a", detailOf({ rows: runOrderRows() }))
    expect(await screen.findByRole("button", { name: /^Resolve tickets · 3 of 6/ })).toBeTruthy()
  }))

test("the tickets show only while Resolve tickets is current", async () => {
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({ steps: stepsAt(2), rows: [ticketRow("03", "Chat content", { current: true })] }),
  )
  const p = await progress()
  await p.findByText("Spec")
  expect(p.queryByText("Chat content")).toBeNull()
})

test("the implementation epic link shows only at Branch and Done, once the epic exists", async () => {
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6) }))
  await progress()
  expect(screen.queryByRole("link", { name: /Open implementation epic/ })).toBeNull()
  cleanup()
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(5), impl_address: "gx:a-impl" }))
  await progress()
  expect(screen.queryByRole("link", { name: /Open implementation epic/ })).toBeNull()
  cleanup()
  render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), impl_address: "gx:a-impl" }))
  const link = await screen.findByRole("link", { name: /Open implementation epic/ })
  expect(link.getAttribute("href")).toBe("#/e/gx:a-impl")
  expect(
    within(screen.getByRole("region", { name: "Chat" })).getByRole("link", {
      name: /Open implementation epic/,
    }),
  ).toBeTruthy()
})

const onPhone = async (body: () => Promise<void>) => {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }))
  try {
    await body()
  } finally {
    vi.unstubAllGlobals()
  }
}
const sheet = () => screen.queryByRole("dialog", { name: "Design progress steps" })

test("on a phone the step line sits under the name and opens the steps sheet", () =>
  onPhone(async () => {
    const rows = [
      ticketRow("02", "Done one", { rendered_status: "done" }),
      ticketRow("03", "Chat content", { current: true }),
      ticketRow("04", "Last"),
    ]
    render(
      [map("a")],
      [],
      "/d/gx:a",
      detailOf({ rows, impl_address: "gx:a-impl", ring_progress: 40 }),
    )
    const line = await screen.findByRole("button", { name: /^Resolve tickets · 2 of 3/ })
    expect(
      screen.getByRole("heading", { level: 1 }).compareDocumentPosition(line) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(screen.queryByRole("progressbar")).toBeNull()
    expect(screen.queryByRole("region", { name: "Progress" })).toBeNull()
    expect(sheet()).toBeNull()
    fireEvent.click(line)
    const modal = within(sheet() as HTMLElement)
    expect(modal.getByText("Progress · 40%")).toBeTruthy()
    expect(modal.getByText("Grill findings")).toBeTruthy()
    expect(modal.getByText("Chat content")).toBeTruthy()
  }))

test("on a phone the header ring opens the same sheet", () =>
  onPhone(async () => {
    render([map("a")], [], "/d/gx:a", detailOf({ ring_progress: 40 }))
    fireEvent.click(await screen.findByRole("button", { name: "Show progress steps" }))
    expect(within(sheet() as HTMLElement).getByText("Progress · 40%")).toBeTruthy()
  }))

test.each([
  ["Close", () => fireEvent.click(screen.getByRole("button", { name: "Close" }))],
  ["Escape", () => fireEvent.keyDown(document.body, { key: "Escape" })],
  [
    "a backdrop press",
    () => {
      const backdrop = (sheet() as HTMLElement).parentElement as HTMLElement
      fireEvent.mouseDown(backdrop)
      fireEvent.click(backdrop)
    },
  ],
])("%s closes the phone steps sheet", (_n, close) =>
  onPhone(async () => {
    render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(1) }))
    fireEvent.click(await screen.findByRole("button", { name: /^Resolve tickets/ }))
    expect(sheet()).toBeTruthy()
    close()
    expect(sheet()).toBeNull()
  }),
)

const retroStep = (scope: HTMLElement) => scope.querySelector<HTMLElement>('[data-step="retro"]')
const progressRegion = () => screen.findByRole("region", { name: "Progress" })

test("Progress shows Retro after Done with a linked row per Retro", async () => {
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({
      steps: stepsAt(7),
      retro: { state: "queued", address: "gx:one-offs/07" },
      impl_retro: { state: "needs-you", address: "gx:one-offs/08" },
    }),
  )
  const region = await progressRegion()
  await within(region).findByText("Retro")
  const steps = region.querySelectorAll("[data-step]")
  expect(steps[steps.length - 1]).toBe(retroStep(region))
  expect(retroStep(region)?.textContent).toBe("▶Retro·Design: queued·Implementation: needs you")
  expect(
    within(region)
      .getAllByRole("link")
      .map((a) => [a.textContent, a.getAttribute("href")]),
  ).toEqual([
    ["Design: queued", "#/t/gx:one-offs/07"],
    ["Implementation: needs you", "#/t/gx:one-offs/08"],
  ])
})

test.each([
  ["running", "running", "▶"],
  ["done", "done", "✓"],
] as const)("a lone %s Retro shows its row and mark", async (state, words, mark) => {
  render([map("a")], [], "/d/gx:a", detailOf({ impl_retro: { state, address: "gx:one-offs/08" } }))
  const region = await progressRegion()
  const link = await within(region).findByRole("link", { name: `Implementation: ${words}` })
  expect(link.getAttribute("href")).toBe("#/t/gx:one-offs/08")
  expect(retroStep(region)?.textContent).toBe(`${mark}Retro·Implementation: ${words}`)
})

test("a skipped Retro has no link, and done with skipped marks the step done", async () => {
  render(
    [map("a")],
    [],
    "/d/gx:a",
    detailOf({
      retro: { state: "skipped" },
      impl_retro: { state: "done", address: "gx:one-offs/08" },
    }),
  )
  const region = await progressRegion()
  await within(region).findByText("Design: skipped")
  expect(retroStep(region)?.textContent).toBe("✓Retro·Design: skipped·Implementation: done")
  expect(within(region).queryByRole("link", { name: /Design/ })).toBeNull()
})

test("a Design with no Retro shows no Retro step", async () => {
  render([map("a")], [])
  const region = await progressRegion()
  await within(region).findByText("Spec")
  expect(retroStep(region)).toBeNull()
})

test("a running Retro leaves a finished Design's summary at Done and its ring at 100%", () =>
  onPhone(async () => {
    render(
      [map("a")],
      [],
      "/d/gx:a",
      detailOf({
        steps: stepsAt(STEPS.length),
        ring_progress: 100,
        retro: { state: "running", address: "gx:one-offs/07" },
      }),
    )
    fireEvent.click(await screen.findByRole("button", { name: /^Done/ }))
    const modal = sheet() as HTMLElement
    expect(within(modal).getByText("Progress · 100%")).toBeTruthy()
    expect(retroStep(modal)?.textContent).toBe("▶Retro·Design: running")
  }))

test("a Retro ticket change updates the open Design page", async () => {
  const detail = detailOf({ retro: { state: "queued", address: "gx:one-offs/07" } })
  const page = render([map("a")], [], "/d/gx:a", detail, {
    epic: async () => ({ kind: "ok", detail: { ...detail } }),
  })
  await screen.findByRole("link", { name: "Design: queued" })
  detail.retro = { state: "running", address: "gx:one-offs/07" }
  page.emit("gx:one-offs/07", "ticket-changed", {})
  expect(await screen.findByRole("link", { name: "Design: running" })).toBeTruthy()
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
  ["an -impl epic and no drafts", [session("a")], { impl_address: "gx:a-impl" }],
  ["no live session", [session("a", { status: { state: "exited" } })], {}],
])("with %s the page does not say Planning tickets", async (_, sessions, over) => {
  render([map("a")], sessions, "/d/gx:a", detailOf({ steps: stepsAt(5), ...over }))
  await screen.findByRole("region", { name: "Chat" })
  await progressRegion()
  expect(screen.queryByText("Planning tickets")).toBeNull()
})

test("on a phone the implementation epic link sits in the Chat region at Branch", () =>
  onPhone(async () => {
    render([map("a")], [], "/d/gx:a", detailOf({ steps: stepsAt(6), impl_address: "gx:a-impl" }))
    const link = await screen.findByRole("link", { name: /Open implementation epic/ })
    expect(
      within(screen.getByRole("region", { name: "Chat" })).getByRole("link", {
        name: /Open implementation epic/,
      }),
    ).toBe(link)
  }))

const deletable = detailOf({ deletable: true })

const openMenu = async () =>
  fireEvent.click(await screen.findByRole("button", { name: "More actions" }))
const deleteItem = () => screen.queryByRole("menuitem", { name: "Delete design" })

test("Delete design shows only for a deletable Design with no live session, following the sessions live", async () => {
  const router = render([map("a")], [], "/d/gx:a", deletable)
  await openMenu()
  expect(await screen.findByRole("menuitem", { name: "Delete design" })).toBeTruthy()
  router.setSessions([session("a")])
  await waitFor(() => expect(deleteItem()).toBeNull())
  router.setSessions([session("a", { status: { state: "exited" } })])
  await waitFor(() => expect(deleteItem()).toBeTruthy())
  cleanup()
  render([map("a")], [], "/d/gx:a", detailOf())
  await screen.findByRole("button", { name: "Start design session" })
  await openMenu()
  expect(await screen.findByRole("menuitem", { name: /^Copy ID/ })).toBeTruthy()
  expect(deleteItem()).toBeNull()
})

test("the long step line on desktop names the ticket", async () => {
  const rows = [
    ticketRow("02", "Done one", { rendered_status: "done" }),
    ticketRow("03", "Chat content", { current: true }),
  ]
  render([map("a")], [], "/d/gx:a", detailOf({ rows }))
  expect((await screen.findByTestId("page-header-subtitle")).textContent).toMatch(
    /^Resolve tickets · 03 Chat content \(2 of 2\)/,
  )
})

test("the detail is fetched once on mount and once more when a session starts or exits", async () => {
  const epic = vi.fn(async () => ({ kind: "ok" as const, detail: deletable }))
  const router = render([map("a")], [], "/d/gx:a", deletable, { epic })
  await screen.findByRole("button", { name: "More actions" })
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(1))
  router.setSessions([session("a")])
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(2))
  router.setSessions([session("a", { status: { state: "exited" } })])
  await waitFor(() => expect(epic).toHaveBeenCalledTimes(3))
})

const openDeleteConfirm = async () => {
  await openMenu()
  fireEvent.click(await screen.findByRole("menuitem", { name: "Delete design" }))
  return screen.findByRole("alertdialog")
}

test("Cancel returns with Delete design still listed", async () => {
  const deleteDesign = vi.fn(async () => ({}))
  render([map("a")], [], "/d/gx:a", deletable, { deleteDesign })
  const dialog = await openDeleteConfirm()
  expect(screen.queryByText("Delete this design?")).toBeNull()
  fireEvent.click(within(dialog).getByRole("button", { name: /^Cancel/ }))
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  expect(deleteDesign).not.toHaveBeenCalled()
  await openMenu()
  expect(await screen.findByRole("menuitem", { name: "Delete design" })).toBeTruthy()
})

test("confirming Delete calls the route and goes to the Epics page", async () => {
  const deleteDesign = vi.fn(async () => ({}))
  const router = render([map("a")], [], "/d/gx:a", deletable, { deleteDesign })
  const dialog = await openDeleteConfirm()
  fireEvent.click(within(dialog).getByRole("button", { name: /^Delete design/ }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/epics"))
  expect(deleteDesign).toHaveBeenCalledWith({ epic: "gx:a" })
  // The memory router leaves the window's URL alone; the app's hash router moves it.
  window.location.hash = "/epics"
  try {
    await waitFor(() => {
      const heading = document.querySelector("[data-main-heading]")
      expect(heading).toBeTruthy()
      expect(document.activeElement).toBe(heading)
    })
  } finally {
    window.location.hash = ""
  }
})

test("a refused delete shows the reason and keeps the page", async () => {
  const deleteDesign = vi.fn(async () => ({ refused: true, message: "a session is running" }))
  const router = render([map("a")], [], "/d/gx:a", deletable, { deleteDesign })
  const dialog = await openDeleteConfirm()
  fireEvent.click(within(dialog).getByRole("button", { name: /^Delete design/ }))
  expect(await screen.findByText("a session is running")).toBeTruthy()
  expect(router.state.location.pathname).toBe("/d/gx:a")
})

// A fake visual viewport: `open()` shrinks it 450px under the layout viewport, `close()` restores it.
function withKeyboard(body: (kb: { open: () => void; close: () => void }) => Promise<void>) {
  return onPhone(async () => {
    const vv = Object.assign(new EventTarget(), { height: 800, scale: 1 })
    Object.defineProperty(window, "visualViewport", { value: vv, configurable: true })
    Object.defineProperty(window, "innerHeight", { value: 800, configurable: true })
    const set = (h: number) =>
      act(() => {
        vv.height = h
        vv.dispatchEvent(new Event("resize"))
      })
    try {
      await body({ open: () => set(350), close: () => set(800) })
    } finally {
      Object.defineProperty(window, "visualViewport", { value: undefined, configurable: true })
    }
  })
}

const roundChat = (round: unknown[] | null): RouteFetchers => ({
  chat: async () => ({
    kind: "ok",
    detail: {
      conversation_id: "c1",
      messages: [],
      questions: roundCards(round as SessionRoundCard[] | null),
    } as never,
  }),
})
const askCard = {
  label: "1",
  title: "T1",
  body: "Body 1?",
  kind: "options",
  options: [{ id: "a", label: "Alpha" }],
}
const composer = async () => {
  if (!screen.queryByLabelText("Message"))
    fireEvent.click(await screen.findByRole("button", { name: "Note" }))
  return (await screen.findByLabelText("Message")) as HTMLTextAreaElement
}
const focusComposer = async () => {
  const field = await composer()
  act(() => field.focus())
}
const blurComposer = () => act(() => (document.activeElement as HTMLElement).blur())
const tabsRow = () =>
  screen.getByRole("group", { name: "View" }).parentElement?.parentElement as HTMLElement
const moreIn = (el: HTMLElement) => within(el).queryByRole("button", { name: "More actions" })

async function renderRound(round: unknown[] | null = [askCard]) {
  render([map("a")], [session("a")], "/d/gx:a", detailOf(), roundChat(round))
  await screen.findByRole("button", { name: "More actions" })
  if (round) await screen.findByRole("group", { name: "View" })
  else await screen.findByRole("button", { name: "Note" })
}

test("with the keyboard open the header goes, the tabs stay and carry the ⋯ menu", () =>
  withKeyboard(async (kb) => {
    await renderRound()
    fireEvent.click(screen.getByRole("button", { name: "Chat" }))
    expect(moreIn(tabsRow())).toBeNull()
    await focusComposer()
    kb.open()
    await waitFor(() => expect(moreIn(tabsRow())).toBeTruthy())
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull()
    expect(screen.getAllByRole("button", { name: "More actions" })).toHaveLength(1)
    blurComposer()
    kb.close()
    await waitFor(() => expect(moreIn(tabsRow())).toBeNull())
    expect(screen.getByRole("heading", { level: 1 })).toBeTruthy()
    expect(screen.getAllByRole("button", { name: "More actions" })).toHaveLength(1)
  }))

test("with no round open the ⋯ goes with the header and returns when the keyboard closes", () =>
  withKeyboard(async (kb) => {
    await renderRound(null)
    await focusComposer()
    kb.open()
    await waitFor(() => expect(screen.queryByRole("button", { name: "More actions" })).toBeNull())
    blurComposer()
    kb.close()
    expect(await screen.findByRole("button", { name: "More actions" })).toBeTruthy()
  }))

test("the tabs-row menu stays open and anchored through focusout and viewport restore, then the layout returns", () =>
  withKeyboard(async (kb) => {
    await renderRound()
    await focusComposer()
    kb.open()
    await waitFor(() => expect(moreIn(tabsRow())).toBeTruthy())
    const more = moreIn(tabsRow()) as HTMLElement
    fireEvent.click(more)
    await screen.findByRole("menuitem", { name: /^Copy ID/ })
    blurComposer()
    kb.close()
    expect(screen.getByRole("menuitem", { name: /^Copy ID/ })).toBeTruthy()
    expect(moreIn(tabsRow())).toBe(more)
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull()
    fireEvent.click(screen.getByRole("menuitem", { name: /^Copy ID/ }))
    await waitFor(() => expect(screen.queryByRole("menuitem", { name: /^Copy ID/ })).toBeNull())
    await waitFor(() => expect(moreIn(tabsRow())).toBeNull())
    expect(screen.getByRole("heading", { level: 1 })).toBeTruthy()
  }))

test("the title-row menu with the keyboard closed leaves the layout alone", () =>
  withKeyboard(async () => {
    await renderRound()
    fireEvent.click(screen.getByRole("button", { name: "More actions" }))
    await screen.findByRole("menuitem", { name: /^Copy ID/ })
    expect(moreIn(tabsRow())).toBeNull()
    expect(screen.getByRole("heading", { level: 1 })).toBeTruthy()
    expect(screen.getAllByRole("button", { name: "More actions" })).toHaveLength(1)
  }))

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

test("a waiting card says Waiting, with no time, call or link", async () => {
  await renderCards(writerOf(4, { state: "waiting" }))
  expect(card("writer 4").getByText("Waiting")).toBeTruthy()
  expect(card("writer 4").queryByText(/\d+s$/)).toBeNull()
  expect(card("writer 4").queryByText(/Last activity/)).toBeNull()
  expect(card("writer 4").queryByRole("link")).toBeNull()
  expect(rowTexts("writer 4")).toEqual(["1Ticket 1waiting"])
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
  const page = render([map("a")], [], "/d/gx:a", writingDetail({ ticket_writing: now.writing }), {
    epic: async () => ({ kind: "ok", detail: writingDetail({ ticket_writing: now.writing }) }),
  })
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

test("Chat shows the chat, which then counts as on screen, and Status brings the cards back", async () => {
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
  await waitFor(() => expect(lastCard()).toBeUndefined())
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
  fireEvent.keyDown(window, { key: "Escape" })
  expect(screen.getByRole("region", { name: "writer 1" })).toBeTruthy()
  expect(writingView().getByRole("button", { name: "Status" }).getAttribute("aria-pressed")).toBe(
    "true",
  )
})

test.each([
  ["another step with writer data", { steps: stepsAt(6) }],
  [
    "Create tickets with an -impl epic and no writer data",
    { ticket_writing: undefined, impl_address: "gx:a-impl" },
  ],
])("%s keeps today's page", async (_, over) => {
  render([map("a")], [session("a")], "/d/gx:a", writingDetail(over))
  const p = await progress()
  await p.findByText("Create tickets")
  expect(screen.getByRole("region", { name: "Chat" })).toBeTruthy()
  expect(screen.queryByRole("group", { name: "Writing view" })).toBeNull()
  expect(screen.queryByText("5 of 14 written")).toBeNull()
})
