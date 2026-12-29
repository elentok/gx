import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import { readFileSync } from "node:fs"
import { resolve } from "node:path"
import { resetBuildBaseline, useBuildChanged } from "./restart/NewVersionStrip"
import { useState } from "react"
import { createMemoryRouter, Navigate, RouterProvider } from "react-router"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { ROUTE_NAMES } from "./routeNames"
import {
  hardLoadNavigationType,
  noteApiRequest,
  noteAuthScreen,
  resetRouteSpans,
  trackRouter,
} from "./routeSpans"
import { useReady } from "./useReady"
import { queueSample } from "./webPerf"
import {
  ConnectionContext,
  createConnection,
  TICK_MS,
  type Connection,
  type ConnectionState,
} from "./connection"
import { appRoutes, catchAllRoute, pageRoutePatterns, type RouteFetchers } from "./routes"
import type { EpicDetail, EpicDetailRow, FetchEpicDetail } from "./epic/detail"
import type { DiskStatus } from "./generated/server"
import { treeFromEntries } from "./test-utils/settingsTree"
import type { Snapshot } from "./snapshot"
import type { DetailResult, FetchDetail, TicketDetail } from "./ticket/detail"
import { renderThemed } from "./ui/render"
import { deferred } from "./restart/restart.testutil"

vi.mock("./webPerf", () => ({ queueSample: vi.fn(), enableQueue: vi.fn(), dropQueue: vi.fn() }))

afterEach(cleanup)

const emptySnapshot: Snapshot = {
  seq: 1,
  dev: { state: "off", has_checkout: false },
  budget: {
    day: "",
    total: 0,
    soft_limit: 0,
    hard_limit: 0,
    budget_paused: false,
    hard_latched: false,
  },
  health: {
    cpu: { level: 0, state: "unknown", reason: "waiting", read_at: "" },
    memory: { level: 0, state: "unknown", reason: "waiting", read_at: "" },
    disk: { level: 0, state: "unknown", reason: "waiting", read_at: "" },
  },
  tickets: [],
  pending: [],
  sessions: [],
  epics: [],
  recently_finished: [],
}

const detailOf = (address: string): TicketDetail => ({
  address,
  title: `Title of ${address}`,
  status: "open",
  epic: "proj:work",
  map_epic: false,
  related: [],
  runs: [],
  answered: false,
  rounds: [],
  chat: [],
  actions: [],
})

const okFor: FetchDetail = async (address) => ({ kind: "ok", detail: detailOf(address) })

// A connection that never touches the network: the state is whatever the test sets.
function fakeConnection(connected: boolean, snapshot: Snapshot = emptySnapshot) {
  const state: ConnectionState = {
    snapshot,
    connected,
    loadedOnce: true,
    liveSnapshot: true,
    tick: 0,
    streams: 0,
  }
  const listeners = new Set<(address: string | undefined) => void>()
  return {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: (l: (address: string | undefined) => void) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    refresh: () => {},
    emit: (address?: string) => {
      for (const l of listeners) l(address)
    },
  } as unknown as Connection & { emit: (address?: string) => void }
}

/** An array of paths is a history that opens on its last entry. */
function renderAt(
  path: string | string[],
  fetchDetail: FetchDetail,
  conn: Connection = fakeConnection(true),
  fetchEpic?: FetchEpicDetail,
  extra: RouteFetchers = {},
) {
  // The sidebar's judge rows would otherwise call the global fetch the tests spy on.
  const followUps = async () => ({}) as never
  const router = createMemoryRouter(
    appRoutes({ ticket: fetchDetail, epic: fetchEpic, followUps, ...extra }),
    { initialEntries: [path].flat() },
  )
  const rendered = renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  return { ...rendered, router }
}

// The first render wrote the page cache; the next render of that epic must paint from its own fetch.
function cleanupWithPageCache() {
  cleanup()
  sessionStorage.clear()
}

const pending = <T,>() => new Promise<T>(() => {})
const title = () => document.title
const noEpic: FetchEpicDetail = async () => ({ kind: "not-found" })

test.each([
  ["/epics", "Epics · gx"],
  ["/stats", "Stats · gx"],
  ["/projects", "Projects · gx"],
  ["/closed-chats", "Closed chats · gx"],
  ["/stats?range=7d&project=demo", "Stats · gx"],
  ["/files/tmp/a.md", "a.md · File · gx"],
  ["/nonsense/here", "Epics · gx"],
])("%s sets the tab title %s", async (path, expected) => {
  renderAt(path, okFor, undefined, undefined, {
    stats: pending,
    statsPins: pending,
    fileResolve: pending,
  })
  await waitFor(() => expect(title()).toBe(expected))
})

test("/stats/spend shows the Spend header and the subtitle, with no back link", async () => {
  const spend = async () => ({
    split: "group",
    entries: [],
    steps: [],
    windows: [],
    lines: [],
    coverage: [],
    groups: [],
  })
  renderAt("/stats/spend", okFor, undefined, undefined, { spend })
  expect(await screen.findByRole("heading", { name: "Spend" })).toBeTruthy()
  expect(screen.queryByRole("link", { name: "← Stats" })).toBeNull()
  expect(
    screen.getByText("Estimated dollars · all projects · times on your local clock"),
  ).toBeTruthy()
})

test("/stats/spend?group=Design keeps the choice and reaches the read", async () => {
  const spend = vi.fn(async () => ({
    split: "group",
    entries: [],
    steps: [],
    windows: [],
    lines: [],
    coverage: [],
    groups: ["Design"],
  }))
  renderAt("/stats/spend?group=Design", okFor, undefined, undefined, { spend })
  expect(await screen.findByRole("button", { name: "Design" })).toBeTruthy()
  expect(spend).toHaveBeenCalledWith(expect.objectContaining({ group: "Design" }))
})

test("the Stats header has no Spend button", async () => {
  renderAt("/stats/throughput", okFor, undefined, undefined, {
    stats: pending,
    statsPins: pending,
  })
  await screen.findByText("Loading stats")
  const header = document.querySelector<HTMLElement>('[data-mock-part="header"]')!
  expect(within(header).queryByRole("link", { name: "Spend" })).toBeNull()
})

test("/diff renders the Diff page through the lazy chunk and asks for the file list", async () => {
  const diffFiles = vi.fn(async () => ({
    kind: "files" as const,
    files: {
      first_sha: "a",
      second_sha: "b",
      merge_base: "a",
      files: [],
    },
  }))
  renderAt("/diff?project=gx&base=main&tip=dev", okFor, undefined, undefined, { diffFiles })
  expect(await screen.findByTestId("range-chip")).toBeTruthy()
  await waitFor(() => expect(title()).toBe("Diff · gx"))
  expect(diffFiles).toHaveBeenCalledWith("gx", "main", "dev")
})

test("/settings/agents redirects to the Agents section", async () => {
  const { router } = renderAt("/settings/agents", okFor, undefined, undefined, {
    settings: async () => ({
      entries: [],
      categories: [],
      redirects: {},
      notification_kinds: [],
      notification_channels: [],
    }),
    authState: async () => ({ totp_on: false, setup_code_required: false }) as never,
    logins: async () => [],
  })
  await waitFor(() => expect(router.state.location.pathname).toBe("/settings/s/agents"))
})

const settingsPending: RouteFetchers = {
  settings: () => pending(),
  epicList: () => pending(),
  authState: () => pending(),
  logins: () => pending(),
}

test("/settings/claude shows the Claude login group", async () => {
  const conn = fakeConnection(true, {
    ...emptySnapshot,
    claude_login: { state: "logged-out", email: "", plan: "" },
  })
  const { router } = renderAt("/settings/claude", okFor, conn, undefined, settingsPending)
  expect(await screen.findByText("Claude tickets are paused.")).toBeTruthy()
  expect(router.state.location.pathname).toBe("/settings/claude")
})

test("/settings/claude redirects to /settings when the live snapshot has no claude_login", async () => {
  const { router } = renderAt("/settings/claude", okFor, undefined, undefined, settingsPending)
  await waitFor(() => expect(router.state.location.pathname).toBe("/settings"))
})

test("/settings/claude waits on a cached snapshot instead of redirecting", async () => {
  const conn = fakeConnection(false)
  const state = { ...conn.getState(), liveSnapshot: false }
  conn.getState = () => state
  const { router } = renderAt("/settings/claude", okFor, conn, undefined, settingsPending)
  expect(await screen.findByLabelText("Loading")).toBeTruthy()
  expect(router.state.location.pathname).toBe("/settings/claude")
})

test("/settings lands on the first section and a section route shows that section's rows", async () => {
  const entries = [
    {
      key: "execution-queue.max-agents",
      path: ["execution-queue", "max-agents"],
      type: "number",
      section: "Execution queue",
      category: "Ralph loop",
      group: "Agent limits",
      description: "Live agents.",
      set: false,
    },
    {
      key: "budget.soft",
      path: ["budget", "soft"],
      type: "number",
      section: "Budget",
      category: "Ralph loop",
      group: "Daily budget",
      description: "Soft limit.",
      set: false,
    },
  ]
  const settings = async () => ({
    entries,
    categories: treeFromEntries(entries),
    redirects: {},
    notification_kinds: [],
    notification_channels: [],
  })
  const extra: RouteFetchers = {
    settings,
    authState: async () => ({ totp_on: true, setup_code_required: false }) as never,
    logins: async () => [],
    epicList: async () => ({ epics: [{ project: "gx" }] }) as never,
  }
  const first = renderAt("/settings", okFor, undefined, undefined, extra)
  await screen.findByText("Live agents.")
  expect(first.router.state.location.pathname).toBe("/settings/s/execution-queue")
  cleanup()
  renderAt("/settings/s/budget", okFor, undefined, undefined, extra)
  await screen.findByText("Soft limit.")
})

test("#/triage/demo has no page and falls to the not-found catch-all, and a ticket address still renders", async () => {
  const { router } = renderAt("/triage/demo", okFor)
  await waitFor(() => expect(epicsFilter()).toBeTruthy())
  expect(router.state.location.pathname).toBe("/epics")
  cleanup()
  renderAt("/t/gx:e/01", okFor)
  await screen.findByText("Title of gx:e/01")
})

test("the epic page titles the tab by its slug while loading", async () => {
  renderAt("/e/gx:e", okFor, undefined, () => pending())
  await waitFor(() => expect(title()).toBe("e · Epic · gx"))
})

test("the epic page titles the tab by its slug when not found", async () => {
  renderAt("/e/gx:nope", okFor, undefined, noEpic, { archivedEpic: noEpic })
  await screen.findByText("Epic not found")
  expect(title()).toBe("nope · Epic · gx")
})

test("the design page titles the tab before the epic list resolves and after", async () => {
  const list = deferred<{ epics: []; follow_ups: [] }>()
  renderAt("/d/gx:e", okFor, undefined, undefined, { epicList: () => list.promise })
  await waitFor(() => expect(title()).toBe("e · Design · gx"))
  await act(async () => list.resolve({ epics: [], follow_ups: [] }))
  expect(title()).toBe("e · Design · gx")
})

test("the ticket page titles the tab by its address while the fetch is pending", async () => {
  renderAt("/t/gx:e/01", () => pending())
  await waitFor(() => expect(title()).toBe("gx:e/01 · Ticket · gx"))
})

test("the ticket page titles the tab by the loaded ticket's title", async () => {
  renderAt("/t/gx:e/01", okFor)
  await waitFor(() => expect(title()).toBe("Title of gx:e/01 · Ticket · gx"))
})

test("the ticket page titles the tab by its address when not found", async () => {
  renderAt("/t/gx:e/99", async () => ({ kind: "not-found" }))
  await screen.findByText("Ticket not found")
  expect(title()).toBe("gx:e/99 · Ticket · gx")
})

test.each([[""], ["  "]])(
  "the ticket page titles the tab by its address for the title %j",
  async (blank) => {
    renderAt("/t/gx:e/01", async (address) => ({
      kind: "ok",
      detail: { ...detailOf(address), title: blank },
    }))
    await waitFor(() => expect(screen.queryByRole("status", { name: "Loading ticket" })).toBeNull())
    expect(title()).toBe("gx:e/01 · Ticket · gx")
  },
)

test("a refetch with a new ticket title changes the tab title", async () => {
  let calls = 0
  const conn = fakeConnection(true)
  renderAt(
    "/t/gx:e/01",
    async (address) => ({
      kind: "ok",
      detail: { ...detailOf(address), title: `Round ${++calls}` },
    }),
    conn,
  )
  await waitFor(() => expect(title()).toBe("Round 1 · Ticket · gx"))
  await act(async () => conn.emit("gx:e/01"))
  await waitFor(() => expect(title()).toBe("Round 2 · Ticket · gx"))
})

test("navigating between routes changes the tab title", async () => {
  const { router } = renderAt("/epics", okFor, undefined, epicFetch())
  await waitFor(() => expect(title()).toBe("Epics · gx"))
  await act(async () => {
    await router.navigate("/e/gx:e")
  })
  await waitFor(() => expect(title()).toBe("e · Epic · gx"))
})

const epicsFilter = () => screen.getByRole("searchbox", { name: "Filter epics" })

test.each(["/", "/q", "/designs", "/nonsense/here", "/epics"])(
  "%s lands on the Epics page with its Epics h1",
  async (path) => {
    renderAt(path, okFor)
    await waitFor(() => expect(epicsFilter()).toBeTruthy())
    expect(screen.getByRole("heading", { level: 1, name: "Epics" })).toBeTruthy()
  },
)

test("the catch-all redirect leaves no history entry for the unknown path", async () => {
  const { router } = renderAt(["/agents", "/nope"], okFor)
  await waitFor(() => expect(epicsFilter()).toBeTruthy())
  await act(async () => {
    await router.navigate(-1)
  })
  expect(router.state.location.pathname).toBe("/agents")
})

test.each([
  ["/agents", "No chats yet"],
  ["/agents/s-1", "Agent not found"],
])("%s renders the Agents page", async (path, text) => {
  renderAt(path, okFor)
  expect(await screen.findByText(text)).toBeTruthy()
})

test("a ticket route shows a spinner, then the ticket whose address is in the hash", async () => {
  const result = deferred<DetailResult>()
  const requested: string[] = []
  renderAt("/t/gx:e/01", (address) => {
    requested.push(address)
    return result.promise
  })
  expect(await screen.findByRole("status", { name: "Loading ticket" })).toBeTruthy()
  await waitFor(() => expect(requested).toEqual(["gx:e/01"]))
  await act(async () => result.resolve({ kind: "ok", detail: detailOf("gx:e/01") }))
  expect(await screen.findByRole("heading", { name: "Title of gx:e/01" })).toBeTruthy()
  expect(screen.queryByRole("status", { name: "Loading ticket" })).toBeNull()
})

test("an answer route loads the ticket whose address is in the hash and titles the tab", async () => {
  renderAt("/answer/gx:e/01", okFor)
  expect(await screen.findByRole("link", { name: "← Ticket" })).toBeTruthy()
  expect(screen.getByRole("heading", { name: "Answer question" })).toBeTruthy()
  await waitFor(() => expect(title()).toBe("Title of gx:e/01 · Answer question · gx"))
})

test("an answer route for a missing ticket shows Ticket not found", async () => {
  renderAt("/answer/gx:e/99", async () => ({ kind: "not-found" }))
  expect(await screen.findByText("Ticket not found")).toBeTruthy()
})

test("a 404 shows Ticket not found", async () => {
  renderAt("/t/gx:e/99", async () => ({ kind: "not-found" }))
  expect(await screen.findByText("Ticket not found")).toBeTruthy()
})

test("a failed refetch keeps the last page, and the Offline strip shows", async () => {
  let calls = 0
  const conn = fakeConnection(false)
  renderAt(
    "/t/gx:e/01",
    async (address) => {
      if (++calls > 1) throw new Error("down")
      return { kind: "ok", detail: detailOf(address) }
    },
    conn,
  )
  expect(await screen.findByRole("heading", { name: "Title of gx:e/01" })).toBeTruthy()
  await act(async () => conn.emit("gx:e/01"))
  await waitFor(() => expect(calls).toBe(2))
  expect(screen.getByRole("heading", { name: "Title of gx:e/01" })).toBeTruthy()
  expect(screen.getByText("Offline, reconnecting…")).toBeTruthy()
})

const epicOf = (over: Partial<EpicDetail> = {}): EpicDetail => ({
  address: "gx:e",
  kind: "loop",
  summary: "",
  done: 0,
  total: 0,
  agent_time: 0,
  cost_total: 0,
  rows: [],
  queueable: false,
  queued: false,
  stats: {},
  ...over,
})

const epicFetch =
  (over?: Partial<EpicDetail>): FetchEpicDetail =>
  async () => ({ kind: "ok", detail: epicOf(over) })

test("an epic route shows a spinner, then the name and summary", async () => {
  const result = deferred<Awaited<ReturnType<FetchEpicDetail>>>()
  const requested: string[] = []
  renderAt("/e/gx:e", okFor, undefined, (address) => {
    requested.push(address)
    return result.promise
  })
  expect(await screen.findByRole("status", { name: "Loading epic" })).toBeTruthy()
  await waitFor(() => expect(requested).toEqual(["gx:e"]))
  await act(async () =>
    result.resolve({ kind: "ok", detail: epicOf({ summary: "Ship the thing", total: 2 }) }),
  )
  expect(await screen.findByRole("heading", { name: "e" })).toBeTruthy()
  expect(screen.getByText("Ship the thing")).toBeTruthy()
  expect(screen.queryByText("No tickets yet")).toBeNull()
})

test("a malformed epic address shows Epic not found, not the spinner", async () => {
  vi.stubGlobal("fetch", async () => new Response("bad address", { status: 400 }))
  try {
    renderAt("/e/nocolon", okFor)
    expect(await screen.findByText("Epic not found")).toBeTruthy()
  } finally {
    vi.unstubAllGlobals()
  }
})

test("an unknown epic shows Epic not found", async () => {
  renderAt("/e/gx:nope", okFor, undefined, noEpic, { archivedEpic: noEpic })
  expect(await screen.findByText("Epic not found")).toBeTruthy()
})

test("an empty epic shows No tickets yet, and an empty summary renders nothing", async () => {
  const { container } = renderAt("/e/gx:e", okFor, undefined, epicFetch())
  expect(await screen.findByText("No tickets yet")).toBeTruthy()
  // The stats line and the "No tickets yet" text; an empty summary adds none.
  expect(container.querySelectorAll("p")).toHaveLength(2)
})

test("the Epics, ticket and epic pages all render inside the shared container", async () => {
  const q = renderAt("/epics", okFor)
  // The sidebar footer carries an Epics menu button too.
  await screen.findAllByRole("button", { name: "Epics" })
  expect(q.container.querySelector("[data-page-container]")).toBeTruthy()
  cleanup()
  const t = renderAt("/t/gx:e/01", okFor)
  await screen.findByRole("heading", { name: "Title of gx:e/01" })
  expect(t.container.querySelector("[data-page-container]")).toBeTruthy()
  cleanup()
  const e = renderAt("/e/gx:e", okFor, undefined, epicFetch())
  await screen.findByText("No tickets yet")
  expect(e.container.querySelector("[data-page-container]")).toBeTruthy()
})

const rowOf = (
  n: string,
  rendered_status: string,
  over: Partial<EpicDetailRow> = {},
): EpicDetailRow => ({
  address: `gx:e/${n}`,
  title: `Title ${n}`,
  rendered_status,
  ...over,
})

const loopRows = [
  rowOf("01", "done", { elapsed: 125, cost: 1.5 }),
  rowOf("02", "cancelled", { cost: 0.25 }),
  rowOf("03", "claimed", { elapsed: 3700 }),
  rowOf("04", "needs-repair"),
  rowOf("05", "draft"),
  rowOf("06", "blocked", { cost: 0.1 }),
]

test("an epic page draws no segmented bar", async () => {
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ total: 6, done: 2, rows: loopRows }))
  await screen.findByText("Title 03")
  expect(screen.queryByRole("progressbar", { name: "Epic progress" })).toBeNull()
})

const statsLine = () => screen.getByTestId("stats-line").textContent

test("a loop epic shows the stat sentence with no token counts", async () => {
  renderAt(
    "/e/gx:e",
    okFor,
    undefined,
    epicFetch({
      state: "running",
      total: 6,
      done: 2,
      wall_clock: 4000,
      cost_total: 1.75,
      agent_time: 125,
      rows: loopRows,
    }),
  )
  await screen.findByTestId("stats-line")
  expect(statsLine()).toBe("Running · 1h 6m · $1.75 · 2m agent time")
  expect(screen.queryByText(/token/i)).toBeNull()
})

test("a loop epic with zero cost and agent time still shows both in the stat sentence", async () => {
  renderAt(
    "/e/gx:e",
    okFor,
    undefined,
    epicFetch({
      state: "running",
      total: 6,
      done: 2,
      wall_clock: 4000,
      cost_total: 0,
      agent_time: 0,
      rows: loopRows,
    }),
  )
  await screen.findByTestId("stats-line")
  expect(statsLine()).toBe("Running · 1h 6m · $0.00 · 0s agent time")
})

test("a waiting epic says Not queued until it holds a queue item", async () => {
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ state: "waiting", total: 1, queueable: true }))
  await screen.findByTestId("stats-line")
  expect(statsLine()).toBe("Not queued · $0.00 · 0s agent time")
  cleanupWithPageCache()
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ state: "waiting", total: 1, queued: true }))
  await screen.findByTestId("stats-line")
  expect(statsLine()).toBe("Waiting for a slot · $0.00 · 0s agent time")
})

test("a Merge blocked epic shows its label and merge-block reason; a Merging epic its label", async () => {
  renderAt(
    "/e/gx:e",
    okFor,
    undefined,
    epicFetch({ state: "paused", total: 1, done: 1, land_block_reason: "rebase clash in a.go" }),
  )
  await screen.findByTestId("stats-line")
  expect(statsLine()).toMatch(/^Paused · /)
  expect(screen.getByText("Can't merge: rebase clash in a.go")).toBeTruthy()
  cleanupWithPageCache()
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ state: "merging", total: 2, done: 1 }))
  await waitFor(() => expect(statsLine()).toMatch(/^Merging · /))
})

test("live tickets show their status word, elapsed time and cost; the draft word shows on drafts", async () => {
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ total: 6, done: 2, rows: loopRows }))
  expect(await screen.findByText("running · 1h 1m")).toBeTruthy()
  expect(screen.getByText("needs-repair")).toBeTruthy()
  expect(screen.getByText("draft")).toBeTruthy()
  expect(screen.getByText("blocked")).toBeTruthy()
})

test("only a claimed ticket on the epic page spins", async () => {
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ total: 6, done: 2, rows: loopRows }))
  await screen.findByText("running · 1h 1m")
  const arcs = screen.getAllByRole("img", { name: "Running" })
  expect(arcs).toHaveLength(1)
  expect(arcs[0].parentElement?.closest("[data-tone]")?.textContent).toContain("Title 03")
})

test("a map epic shows rows with title and status", async () => {
  renderAt(
    "/e/gx:m",
    okFor,
    undefined,
    epicFetch({
      kind: "map",
      total: 2,
      done: 1,
      rows: [rowOf("01", "done"), rowOf("02", "open", { elapsed: 60 })],
    }),
  )
  expect(await screen.findByText("ready")).toBeTruthy()
  expect(screen.queryByText("1 of 2 done")).toBeNull()
})

test("every live, fold, Error and map row links to its ticket page", async () => {
  const hrefOf = (title: string) =>
    screen.getByRole("link", { name: new RegExp(title) }).getAttribute("href")
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ total: 6, done: 2, rows: loopRows }))
  await screen.findByText("running · 1h 1m")
  for (const n of ["01", "02", "03", "04", "05", "06"])
    expect(hrefOf(`Title ${n}`)).toBe(`#/t/gx:e/${n}`)
  cleanup()
  renderAt(
    "/e/gx:m",
    okFor,
    undefined,
    epicFetch({ kind: "map", total: 2, done: 1, rows: [rowOf("01", "done"), rowOf("02", "open")] }),
  )
  await screen.findByText("Title 02")
  expect(hrefOf("Title 01")).toBe("#/t/gx:e/01")
  expect(hrefOf("Title 02")).toBe("#/t/gx:e/02")
})

function eventFrame(seq: number, address: string) {
  return `id: ${seq}\nevent: ticket-changed\ndata: ${JSON.stringify({ seq, type: "ticket-changed", address })}\n\n`
}

test("an event for the page's address refetches the detail once, another epic's address does not", async () => {
  let push!: (chunk: string) => void
  const conn = createConnection({
    fetchSnapshot: async () => emptySnapshot,
    openStream: async () =>
      (async function* () {
        for (;;) yield await new Promise<string>((r) => (push = r))
      })(),
  })
  conn.start()
  const fetched: string[] = []
  renderAt(
    "/t/gx:e/01",
    async (address) => {
      fetched.push(address)
      return { kind: "ok", detail: detailOf(address) }
    },
    conn,
  )
  await screen.findByRole("heading", { name: "Title of gx:e/01" })
  await waitFor(() => expect(push).toBeDefined())
  expect(fetched).toHaveLength(1)

  await act(async () => push(eventFrame(2, "gx:other/02")))
  await act(async () => push(eventFrame(3, "gx:e/01")))
  await waitFor(() => expect(fetched).toHaveLength(2))
  // The foreign event came first and was processed, so a stray refetch would show as 3 by now.
  await act(async () => push(eventFrame(4, "gx:other/02")))
  expect(fetched).toEqual(["gx:e/01", "gx:e/01"])
  conn.stop()
})

const withDetail =
  (over: Partial<TicketDetail>): FetchDetail =>
  async (address) => ({
    kind: "ok",
    detail: { ...detailOf(address), ...over },
  })

test("the ticket header shows the Epic button, the badge and only the stats the ticket has", async () => {
  renderAt("/t/proj:work/01", withDetail({ type: "implement" }))
  await screen.findByRole("heading", { level: 1, name: "Title of proj:work/01" })
  expect(screen.getByText("open")).toBeTruthy()
  expect(screen.getByText("implement")).toBeTruthy()
  expect(screen.getByRole("link", { name: "Epic: work" }).getAttribute("href")).toBe(
    "#/e/proj:work",
  )
  expect(screen.queryByRole("img", { name: "Running" })).toBeNull()
})

test("a merged ticket's stat line adds elapsed, cost and context; a map ticket has none", async () => {
  const stats = { elapsed: 600, cost: 1.5, context_window: 85000 }
  renderAt("/t/proj:work/01", withDetail({ type: "implement", status: "done", stats }))
  expect(await screen.findByText("implement · 10m · $1.50 · 85K context")).toBeTruthy()
  cleanup()
  renderAt("/t/proj:work/02", withDetail({ map_epic: true, type: "implement" }))
  await screen.findByRole("heading", { level: 1, name: "Title of proj:work/02" })
  expect(screen.queryByText("implement")).toBeNull()
})

test.each(["needs-answer", "needs-repair"])(
  "a %s ticket's badge carries the reason label",
  async (status) => {
    renderAt("/t/proj:work/01", withDetail({ status, pause_label: "Needs an answer" }))
    const badge = await screen.findByText("Paused · Needs an answer")
    expect(badge.getAttribute("data-tone")).toBe("paused")
  },
)

test("a running ticket shows the arc and its elapsed time ticks", async () => {
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] })
  try {
    vi.setSystemTime(new Date("2026-01-01T10:00:00Z"))
    const conn = createConnection({
      fetchSnapshot: async () => emptySnapshot,
      openStream: () => new Promise(() => {}),
    })
    conn.start()
    renderAt(
      "/t/proj:work/01",
      withDetail({
        status: "claimed",
        type: "implement",
        stats: { claimed_at: "2026-01-01T09:58:00Z" },
      }),
      conn,
    )
    expect(await screen.findByText("implement · 2m")).toBeTruthy()
    expect(screen.getByRole("img", { name: "Running" })).toBeTruthy()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(TICK_MS * 2)
    })
    expect(screen.getByText("implement · 4m")).toBeTruthy()
    conn.stop()
  } finally {
    vi.useRealTimers()
  }
})

test("the running last run's duration ticks", async () => {
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] })
  try {
    vi.setSystemTime(new Date("2026-01-01T10:00:00Z"))
    const conn = createConnection({
      fetchSnapshot: async () => emptySnapshot,
      openStream: () => new Promise(() => {}),
    })
    conn.start()
    const runs = [{ start: "2026-01-01T09:58:00Z", outcome: "running", start_kind: "new-session" }]
    renderAt("/t/proj:work/01", withDetail({ status: "claimed", runs }), conn)
    expect(await screen.findByText(/· 2m · running · new session/)).toBeTruthy()
    await act(async () => {
      await vi.advanceTimersByTimeAsync(TICK_MS * 2)
    })
    expect(screen.getByText(/· 4m · running · new session/)).toBeTruthy()
    conn.stop()
  } finally {
    vi.useRealTimers()
  }
})

test.each(["gx:e/99", "nonsense"])(
  "an unknown or malformed ticket address (%s) shows Ticket not found",
  async (a) => {
    renderAt(`/t/${a}`, async () => ({ kind: "not-found" }))
    expect(await screen.findByText("Ticket not found")).toBeTruthy()
    expect(screen.getByText(`${a} does not exist.`)).toBeTruthy()
  },
)

test("the ticket page refetches on an event for any ticket of its epic, not another epic's", async () => {
  let push!: (chunk: string) => void
  const conn = createConnection({
    fetchSnapshot: async () => emptySnapshot,
    openStream: async () =>
      (async function* () {
        for (;;) yield await new Promise<string>((r) => (push = r))
      })(),
  })
  conn.start()
  let fetched = 0
  renderAt(
    "/t/gx:e/01",
    async (address) => {
      fetched++
      return { kind: "ok", detail: detailOf(address) }
    },
    conn,
  )
  await screen.findByRole("heading", { name: "Title of gx:e/01" })
  await waitFor(() => expect(push).toBeDefined())
  await act(async () => push(eventFrame(2, "gx:e/02")))
  await waitFor(() => expect(fetched).toBe(2))
  await act(async () => push(eventFrame(3, "gx:other/01")))
  await act(async () => push(eventFrame(4, "gx:e/03")))
  await waitFor(() => expect(fetched).toBe(3))
  conn.stop()
})

test("forks nest under their parent at any status, in the server's order, and the indent stops at 2", async () => {
  const rows = [
    rowOf("05", "done"),
    rowOf("06", "open", { parent: "gx:e/05" }),
    rowOf("01", "open"),
    rowOf("02", "done", { parent: "gx:e/01" }),
    rowOf("03", "open", { parent: "gx:e/02" }),
    rowOf("04", "open", { parent: "gx:e/03" }),
  ]
  const { container } = renderAt(
    "/e/gx:e",
    okFor,
    undefined,
    epicFetch({ total: 6, done: 2, rows }),
  )
  await screen.findByText("Title 01")
  const drawn = [...container.querySelectorAll("[data-indent]")].map((el) => [
    el.textContent?.match(/Title \d+/)?.[0],
    el.getAttribute("data-indent"),
  ])
  expect(drawn).toEqual([
    ["Title 05", "0"],
    ["Title 06", "1"],
    ["Title 01", "0"],
    ["Title 02", "1"],
    ["Title 03", "2"],
    ["Title 04", "2"],
  ])
  expect(screen.queryByText(/fork of/)).toBeNull()
})

test("a blocked row lists its in-epic blockers", async () => {
  const rows = [
    rowOf("02", "blocked", { blockers: ["04", "05"] }),
    rowOf("03", "blocked", { blockers: ["04"] }),
  ]
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ total: 2, rows }))
  expect(await screen.findByText("after 04 and 05")).toBeTruthy()
  expect(screen.getByText("after 04")).toBeTruthy()
})

test("an asking row shows its question and an Answer button; other rows have none", async () => {
  const rows = [
    rowOf("02", "needs-answer", { needs_answer: true, question: "Which database?" }),
    rowOf("03", "needs-repair"),
  ]
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ total: 2, rows }))
  expect(await screen.findByText("Which database?")).toBeTruthy()
  expect(screen.getAllByRole("button", { name: "Answer" })).toHaveLength(1)
})

test("a paused row shows its reason with no Open link; a repair-class row offers Fix it with an agent", async () => {
  const rows = [
    rowOf("02", "needs-repair", { reason: "Needs repair" }),
    rowOf("03", "needs-repair", { reason: "Agent stalled" }),
  ]
  rows[1].rendered_status = "paused"
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ total: 2, rows }))
  expect(await screen.findByText("needs-repair · Needs repair")).toBeTruthy()
  expect(screen.getAllByRole("button", { name: "Fix it with an agent" })).toHaveLength(1)
  expect(screen.getByText("paused · Agent stalled")).toBeTruthy()
  expect(screen.queryByText("Open →")).toBeNull()
})

test("a running row's elapsed time and a running epic's wall clock tick", async () => {
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] })
  try {
    vi.setSystemTime(new Date("2026-01-01T10:00:00Z"))
    const conn = createConnection({
      fetchSnapshot: async () => emptySnapshot,
      openStream: () => new Promise(() => {}),
    })
    conn.start()
    const rows = [rowOf("01", "claimed", { claimed_at: "2026-01-01T09:58:00Z" })]
    renderAt(
      "/e/gx:e",
      okFor,
      conn,
      epicFetch({ state: "running", total: 1, wall_clock: 600, rows }),
    )
    expect(await screen.findByText("running · 2m")).toBeTruthy()
    expect(statsLine()).toBe("Running · 10m · $0.00 · 0s agent time")
    await act(async () => {
      await vi.advanceTimersByTimeAsync(TICK_MS * 2)
    })
    expect(screen.getByText("running · 4m")).toBeTruthy()
    expect(statsLine()).toBe("Running · 12m · $0.00 · 0s agent time")
    conn.stop()
  } finally {
    vi.useRealTimers()
  }
})

test("the epic page refetches on an event for the epic or one of its tickets, not for another epic", async () => {
  let push!: (chunk: string) => void
  const conn = createConnection({
    fetchSnapshot: async () => emptySnapshot,
    openStream: async () =>
      (async function* () {
        for (;;) yield await new Promise<string>((r) => (push = r))
      })(),
  })
  conn.start()
  let fetched = 0
  renderAt("/e/gx:e", okFor, conn, async () => {
    fetched++
    return { kind: "ok", detail: epicOf() }
  })
  await screen.findByText("No tickets yet")
  await waitFor(() => expect(push).toBeDefined())
  expect(fetched).toBe(1)

  await act(async () => push(eventFrame(2, "gx:e/03")))
  await waitFor(() => expect(fetched).toBe(2))
  await act(async () => push(eventFrame(3, "gx:e")))
  await waitFor(() => expect(fetched).toBe(3))
  // Same-prefix and foreign addresses must not match; the last event is processed after them.
  await act(async () => push(eventFrame(4, "gx:e2/01")))
  await act(async () => push(eventFrame(5, "gx:other/01")))
  await act(async () => push(eventFrame(6, "gx:e/04")))
  await waitFor(() => expect(fetched).toBe(4))
  conn.stop()
})

test("the epic page shows Queue only for a queueable epic", async () => {
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ queueable: false }))
  await screen.findByRole("heading", { name: "e" })
  expect(screen.queryByRole("button", { name: "Queue" })).toBeNull()
  cleanupWithPageCache()
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ queueable: true, state: "waiting" }))
  expect(await screen.findByRole("button", { name: "Queue" })).toBeTruthy()
})

test("a draft Slice epic's Queue button is off", async () => {
  renderAt(
    "/e/gx:foo-impl",
    okFor,
    undefined,
    epicFetch({ draft: true, queueable: false, slice_of: "gx:foo" }),
  )
  const queue = (await screen.findByRole("button", { name: "Queue" })) as HTMLButtonElement
  expect(queue.disabled).toBe(true)
})

test("a draft non-impl epic and an open impl epic show no Queue button", async () => {
  renderAt("/e/gx:follow-ups", okFor, undefined, epicFetch({ draft: true, queueable: false }))
  await screen.findByRole("heading", { name: "follow-ups" })
  expect(screen.queryByRole("button", { name: "Queue" })).toBeNull()
  cleanup()
  renderAt("/e/gx:foo-impl", okFor, undefined, epicFetch({ draft: false, queueable: false }))
  await screen.findByRole("heading", { name: "foo-impl" })
  expect(screen.queryByRole("button", { name: "Queue" })).toBeNull()
})

// The pages also GET the epic list, the checks status and the footer's usage summary; keep those out of the recorded POSTs.
function stubPosts(post: (url: string, init: RequestInit) => Promise<Response>) {
  const gets: Record<string, unknown> = {
    "/v1/epics": { epics: [], follow_ups: [] },
    "/v1/checks/status": { projects: [] },
  }
  vi.stubGlobal("fetch", (url: string, init: RequestInit) =>
    url === "/v1/usage/summary"
      ? Promise.resolve(new Response("down", { status: 500 }))
      : url in gets
        ? Promise.resolve(new Response(JSON.stringify(gets[url])))
        : post(url, init),
  )
}

test("the epic page Queue posts, then refetches; a refusal shows in a toast", async () => {
  const post = vi.fn(
    async (_url: string, _init: RequestInit) => new Response(JSON.stringify({ queue: [] })),
  )
  stubPosts(post)
  let fetched = 0
  renderAt("/e/gx:e", okFor, undefined, async () => {
    fetched++
    return { kind: "ok", detail: epicOf({ queueable: fetched === 1, state: "waiting" }) }
  })
  fireEvent.click(await screen.findByRole("button", { name: "Queue" }))
  await waitFor(() => expect(screen.queryByRole("button", { name: "Queue" })).toBeNull())
  expect(JSON.parse(post.mock.calls[0]![1].body as string)).toEqual({
    address: "gx:e",
    state: "waiting",
  })
  expect(fetched).toBe(2)
  cleanupWithPageCache()
  post.mockImplementation(
    async () =>
      new Response(
        JSON.stringify({
          refused: true,
          reason: "already-queued",
          message: "already in the queue",
        }),
      ),
  )
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ queueable: true, state: "waiting" }))
  fireEvent.click(await screen.findByRole("button", { name: "Queue" }))
  expect(await screen.findByText("already in the queue")).toBeTruthy()
  vi.unstubAllGlobals()
})

test("the epic page shows Merge only for Awaiting merge and Merge blocked", async () => {
  for (const patch of [
    { state: "awaiting-merge" },
    // A blocked epic's Merge button comes from the actions the server lists.
    { state: "paused", land_block_reason: "rebase clash", actions: ["merge"] },
  ] satisfies Partial<EpicDetail>[]) {
    renderAt("/e/gx:e", okFor, undefined, epicFetch(patch))
    expect(await screen.findByRole("button", { name: "Merge" })).toBeTruthy()
    cleanupWithPageCache()
  }
  for (const state of ["running", "merging", "finished", "waiting", undefined] as const) {
    renderAt("/e/gx:e", okFor, undefined, epicFetch({ state }))
    await screen.findByRole("heading", { name: "e" })
    expect(screen.queryByRole("button", { name: "Merge" })).toBeNull()
    cleanupWithPageCache()
  }
})

test("the epic page Merge posts the shown state, is disabled while pending, then refetches", async () => {
  const answer = deferred<Response>()
  const post = vi.fn((_url: string, _init: RequestInit) => answer.promise)
  stubPosts(post)
  let fetched = 0
  renderAt("/e/gx:e", okFor, undefined, async () => {
    fetched++
    return { kind: "ok", detail: epicOf({ state: fetched === 1 ? "awaiting-merge" : "merging" }) }
  })
  fireEvent.click(await screen.findByRole("button", { name: "Merge" }))
  const pending = await screen.findByRole("button", { name: "Merging…" })
  expect((pending as HTMLButtonElement).disabled).toBe(true)
  expect(post.mock.calls[0]![0]).toBe("/v1/epics/merge")
  expect(JSON.parse(post.mock.calls[0]![1].body as string)).toEqual({
    address: "gx:e",
    state: "awaiting-merge",
  })
  await act(async () => answer.resolve(new Response(JSON.stringify({ merge_ticket: "gx:e/09" }))))
  await waitFor(() => expect(screen.queryByRole("button", { name: /Merg/ })).toBeNull())
  expect(fetched).toBe(2)
  vi.unstubAllGlobals()
})

test("the epic page Merge shows a refusal and an HTTP error in toasts", async () => {
  const post = vi.fn(
    async () =>
      new Response(
        JSON.stringify({ refused: true, reason: "stale-state", message: "the epic changed" }),
      ),
  )
  stubPosts(post)
  renderAt("/e/gx:e", okFor, undefined, epicFetch({ state: "awaiting-merge" }))
  fireEvent.click(await screen.findByRole("button", { name: "Merge" }))
  expect(await screen.findByText("the epic changed")).toBeTruthy()
  post.mockImplementation(async () => new Response("boom: disk full", { status: 500 }))
  fireEvent.click(screen.getByRole("button", { name: "Merge" }))
  expect(await screen.findByText("boom: disk full")).toBeTruthy()
  vi.unstubAllGlobals()
})

const diskOf = (over: Partial<DiskStatus> = {}): DiskStatus => ({
  id: "d1",
  name: "Macintosh HD",
  free_bytes: 4_200_000_000,
  total_bytes: 500_000_000_000,
  projects: ["gx"],
  warned: true,
  held: false,
  read_at: "",
  cleaning: false,
  last_clean: "",
  ...over,
})

const withDisks = (...disks: DiskStatus[]) => fakeConnection(true, { ...emptySnapshot, disks })

test("no disk strip with an empty disk list", async () => {
  renderAt("/epics", okFor)
  await waitFor(() => expect(epicsFilter()).toBeTruthy())
  expect(screen.queryByRole("button", { name: "Clean now" })).toBeNull()
})

test.each([
  ["/epics", undefined],
  ["/e/gx:e", epicFetch()],
  ["/t/gx:e/01", undefined],
] as const)("%s shows the disk strip", async (path, epic) => {
  renderAt(path, okFor, withDisks(diskOf()), epic)
  expect(await screen.findByRole("button", { name: "Clean now" })).toBeTruthy()
  expect(screen.getByText(/Macintosh HD/)).toBeTruthy()
})

test("two disks give two strips, a held one without a warn mark still shows, and both sit below Offline", async () => {
  const conn = fakeConnection(false, {
    ...emptySnapshot,
    disks: [diskOf(), diskOf({ id: "d2", name: "Data", warned: false, held: true })],
  })
  renderAt("/epics", okFor, conn)
  expect(await screen.findAllByRole("button", { name: "Clean now" })).toHaveLength(2)
  const strips = screen.getAllByRole("status").filter((s) => s.getAttribute("data-tone") !== null)
  expect(strips[0]!.textContent).toContain("Offline")
  expect(strips[1]!.getAttribute("data-tone")).toBe("waiting")
  expect(strips[2]!.getAttribute("data-tone")).toBe("paused")
})

test("every moved notice stacks in order, each with its tone", async () => {
  resetBuildBaseline()
  renderHook(() => useBuildChanged("old")).unmount()
  const conn = fakeConnection(false, {
    ...emptySnapshot,
    build: "new",
    migrating: true,
    disks: [diskOf(), diskOf({ id: "d2", name: "Data", held: true })],
    migration_failures: [{ project: "gx", error: "bad schema", retry_command: "gx migrate" }],
    node_missing: true,
    skills_install_problem: "install refused",
  })
  renderAt("/epics", okFor, conn)
  await screen.findAllByRole("button", { name: "Clean now" })
  const strips = screen.getAllByRole("status").filter((s) => s.getAttribute("data-tone") !== null)
  expect(
    strips.map((s) => [s.getAttribute("data-mock-part"), s.getAttribute("data-tone")]),
  ).toEqual([
    ["strip-offline", "waiting"],
    ["strip-migrating", "waiting"],
    ["strip-disk-low", "waiting"],
    ["strip-disk-held", "paused"],
    ["strip-migration", "paused"],
    ["strip-node", "waiting"],
    ["strip-skills", "waiting"],
    ["strip-version", "running"],
  ])
  // Only Node missing and skills can be closed.
  expect(screen.getAllByRole("button", { name: "Close" })).toHaveLength(2)
  resetBuildBaseline()
})

test("Clean now posts the disk id", async () => {
  const post = vi.fn(
    async (_url: string, _init: RequestInit) => new Response(JSON.stringify({ freed_bytes: 1 })),
  )
  stubPosts(post)
  renderAt("/epics", okFor, withDisks(diskOf()))
  fireEvent.click(await screen.findByRole("button", { name: "Clean now" }))
  await waitFor(() => expect(post).toHaveBeenCalled())
  expect(post.mock.calls[0]![0]).toBe("/v1/disk/clean")
  expect(JSON.parse(post.mock.calls[0]![1].body as string)).toEqual({ disk: "d1" })
  vi.unstubAllGlobals()
})

test("a refusal shows inline and the strip stays; a failed last clean shows too", async () => {
  stubPosts(
    async () =>
      new Response(
        JSON.stringify({ refused: true, reason: "clean-running", message: "a clean already runs" }),
      ),
  )
  renderAt("/epics", okFor, withDisks(diskOf({ last_clean: "failed: exit 1" })))
  expect((await screen.findByRole("alert")).textContent).toBe("failed: exit 1")
  fireEvent.click(screen.getByRole("button", { name: "Clean now" }))
  await waitFor(() => expect(screen.getByRole("alert").textContent).toBe("a clean already runs"))
  expect(screen.getByRole("button", { name: "Clean now" })).toBeTruthy()
  vi.unstubAllGlobals()
})

test("a cached snapshot with health paints the Tray before the first fetch lands", async () => {
  const meter = (state: "normal" | "high") => ({ level: 2, state, read_at: "" })
  const conn = createConnection({
    cache: {
      load: () => ({
        ...emptySnapshot,
        health: { cpu: meter("high"), memory: meter("normal"), disk: meter("normal") },
      }),
      save: () => {},
    },
    fetchSnapshot: () => new Promise(() => {}),
    openStream: () => new Promise(() => {}),
  })
  renderAt("/epics", okFor, conn)
  expect(
    (
      await screen.findAllByRole("button", {
        name: "System health: CPU high; memory normal; disk normal",
      })
    ).length,
  ).toBeGreaterThan(0)
})

test("a cached snapshot with a disk renders the strip before the first fetch lands", async () => {
  const conn = createConnection({
    cache: { load: () => ({ ...emptySnapshot, disks: [diskOf()] }), save: () => {} },
    fetchSnapshot: () => new Promise(() => {}),
    openStream: () => new Promise(() => {}),
  })
  renderAt("/epics", okFor, conn)
  expect(await screen.findByRole("button", { name: "Clean now" })).toBeTruthy()
})

// --- route spans ---

const sampled = vi.mocked(queueSample)
let stopTracking: (() => void) | undefined

beforeEach(() => {
  resetRouteSpans()
  sampled.mockClear()
})
afterEach(() => {
  stopTracking?.()
  vi.restoreAllMocks()
})

function Ready() {
  useReady("ready", "cache")
  return <p>ready</p>
}

// Ready only once the button is clicked, so a span stays open across other events.
function Late() {
  const [go, setGo] = useState(false)
  return go ? (
    <Ready key="late" />
  ) : (
    <button type="button" onClick={() => setGo(true)}>
      finish
    </button>
  )
}

function renderSpans(initial: string) {
  const router = createMemoryRouter(
    [
      // Keyed so each route remounts, as distinct page components do.
      { path: "/epics", element: <Ready key="epics" /> },
      { path: "/tips", element: <Ready key="tips" /> },
      { path: "/e/*", element: <Ready key="e" /> },
      { path: "/slow", element: <p>slow</p> },
      { path: "/settings/agents", element: <Navigate to="/tips" replace /> },
      { path: "/stats/:section?", element: <Late /> },
      catchAllRoute,
    ],
    { initialEntries: [initial] },
  )
  stopTracking = trackRouter(router)
  render(<RouterProvider router={router} />)
  return router
}

const samples = () => sampled.mock.calls.map(([s]) => s)

test("the first span of a load is app_ready from navigation start, later ones route_ready", async () => {
  vi.spyOn(performance, "getEntriesByType").mockReturnValue([{ type: "reload" } as never])
  const router = renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  expect(samples()[0]).toMatchObject({
    metric: "app_ready",
    route: "tips",
    tab: "hard",
    navigation_type: "reload",
    outcome: "ready",
    data_source: "cache",
  })
  expect(samples()[0].trigger).toBeUndefined()
  await act(() => router.navigate("/epics"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(2))
  expect(samples()[1]).toMatchObject({ metric: "route_ready", route: "epics", tab: "route" })
  vi.restoreAllMocks()
})

test("app_ready carries ttfb and same-origin js and css bytes, route_ready carries neither", async () => {
  const entry = (name: string, initiatorType: string, transferSize: number) => ({
    name,
    initiatorType,
    transferSize,
  })
  vi.spyOn(performance, "getEntriesByType").mockImplementation((type: string) =>
    type === "navigation"
      ? ([{ type: "navigate", responseStart: 42 }] as never)
      : ([
          entry(`${location.origin}/assets/a.js`, "script", 100),
          entry(`${location.origin}/assets/b.js`, "link", 20),
          entry(`${location.origin}/assets/a.css`, "link", 30),
          entry("https://cdn.example.com/x.js", "script", 999),
          entry(`${location.origin}/v1/x`, "fetch", 999),
        ] as never),
  )
  const router = renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  expect(samples()[0]).toMatchObject({ ttfb: 42, js_bytes: 120, css_bytes: 30 })
  await act(() => router.navigate("/epics"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(2))
  expect(samples()[1]).not.toHaveProperty("ttfb")
  expect(samples()[1]).not.toHaveProperty("js_bytes")
  expect(samples()[1]).not.toHaveProperty("css_bytes")
})

test("zero transfer sizes send no byte fields", async () => {
  vi.spyOn(performance, "getEntriesByType").mockImplementation((type: string) =>
    type === "navigation"
      ? ([{ type: "navigate", responseStart: 0 }] as never)
      : ([
          { name: `${location.origin}/assets/a.js`, initiatorType: "script", transferSize: 0 },
        ] as never),
  )
  renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  expect(samples()[0]).not.toHaveProperty("js_bytes")
  expect(samples()[0]).not.toHaveProperty("css_bytes")
  expect(samples()[0]).not.toHaveProperty("ttfb")
})

test("a span carries the slowest apiFetch latency that overlapped it, and none without a call", async () => {
  const router = renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  expect(samples()[0]).not.toHaveProperty("api_latency")
  await act(() => router.navigate("/stats"))
  const finish = noteApiRequest()
  await new Promise((r) => setTimeout(r, 20))
  finish()
  fireEvent.click(await screen.findByText("finish"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(2))
  expect(samples()[1].api_latency).toBeGreaterThanOrEqual(15)
})

test("the trigger is the last input before the navigation, history for POP, else programmatic", async () => {
  const router = renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  fireEvent.pointerDown(document.body)
  await act(() => router.navigate("/epics"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(2))
  fireEvent.keyDown(document.body, { key: "g" })
  await act(() => router.navigate("/tips"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(3))
  await act(() => router.navigate(-1))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(4))
  // The last key press is now older than the input window.
  vi.spyOn(performance, "now").mockReturnValue(performance.now() + 60_000)
  await act(() => router.navigate("/e/x"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(5))
  // "route_ready" for a pointer, a key, a POP, and a navigate() with no input before it.
  expect(
    samples()
      .slice(1)
      .map((s) => s.trigger),
  ).toEqual(["click", "keyboard", "history", "programmatic"])
})

test("a span left before ready queues nothing, and the next one is not an app_ready", async () => {
  const router = renderSpans("/slow")
  await screen.findByText("slow")
  await act(() => router.navigate("/tips"))
  await screen.findByText("ready")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  expect(samples()[0]).toMatchObject({ metric: "route_ready", route: "tips" })
})

test("a tab switch keeps the open span, and pagehide drops it", async () => {
  const router = renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  await act(() => router.navigate("/stats"))
  Object.defineProperty(document, "visibilityState", { value: "hidden", configurable: true })
  document.dispatchEvent(new Event("visibilitychange"))
  Object.defineProperty(document, "visibilityState", { value: "visible", configurable: true })
  fireEvent.click(await screen.findByText("finish"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(2))
  expect(samples()[1]).toMatchObject({ metric: "route_ready", route: "stats" })

  await act(() => router.navigate("/tips"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(3))
  await act(() => router.navigate("/stats"))
  fireEvent(window, new Event("pagehide"))
  fireEvent.click(await screen.findByText("finish"))
  await screen.findByText("ready")
  expect(sampled).toHaveBeenCalledTimes(3)
})

test("a REPLACE that is not a known redirect starts its own span", async () => {
  const router = renderSpans("/slow")
  await screen.findByText("slow")
  fireEvent.pointerDown(document.body)
  await act(() => router.navigate("/epics", { replace: true }))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  expect(samples()[0]).toMatchObject({ route: "epics", trigger: "click" })
})

test("a request made after ready is not kept for the next span", async () => {
  const router = renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  noteApiRequest()
  await new Promise((r) => setTimeout(r, 20))
  await act(() => router.navigate("/epics"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(2))
  expect(samples()[1]).not.toHaveProperty("api_latency")
})

test("a request pending from an earlier span is timed from this span's start", async () => {
  // The test owns the clock: request at 1000, span start at 1080, span end at 1130.
  let now = 1000
  const readyAt = 1130
  vi.spyOn(performance, "now").mockImplementation(() => now)
  vi.spyOn(performance, "mark").mockImplementation(
    (name) => ({ name, startTime: name === "route_ready" ? readyAt : now }) as PerformanceMark,
  )
  const router = renderSpans("/slow")
  await screen.findByText("slow")
  const finish = noteApiRequest()
  now = 1080
  await act(() => router.navigate("/tips"))
  finish()
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  expect(samples()[0]).toMatchObject({ metric: "route_ready", value: 50, api_latency: 50 })
})

test("a known redirect is one span for the final route", async () => {
  const router = renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  await act(() => router.navigate("/settings/agents"))
  await screen.findByText("ready")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(2))
  expect(samples()[1]).toMatchObject({ metric: "route_ready", route: "tips" })
})

test("the catch-all redirect queues nothing, on a load or later", async () => {
  const router = renderSpans("/nope")
  await screen.findByText("ready")
  await act(() => router.navigate("/tips"))
  await waitFor(() => expect(sampled).toHaveBeenCalled())
  expect(samples()).toEqual([expect.objectContaining({ metric: "route_ready", route: "tips" })])
  await act(() => router.navigate("/also-unknown"))
  await waitFor(() => expect(router.state.location.pathname).toBe("/epics"))
  await screen.findByText("ready")
  expect(sampled).toHaveBeenCalledTimes(1)
})

test("a route name comes from the pattern, never the URL", async () => {
  const router = renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  await act(() => router.navigate("/e/proj:epic/07?q=secret#frag"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(2))
  expect(samples()[1].route).toBe("epic")
  expect(JSON.stringify(samples())).not.toMatch(/proj|secret|frag/)
})

// The server drops a web performance sample whose route name it does not list.
test("the server accepts every route name", () => {
  const source = readFileSync(resolve(process.cwd(), "../server/web/webperf.go"), "utf8")
  const list = source.match(/webPerfRoutes\s*=\s*\[\]string\{([^}]*)\}/)?.[1]
  if (list === undefined) throw new Error("no webPerfRoutes slice in server/web/webperf.go")
  const accepted = [...list.matchAll(/"([^"]+)"/g)].map((m) => m[1])
  expect([...new Set(Object.values(ROUTE_NAMES))].filter((n) => !accepted.includes(n))).toEqual([])
})

test("every page route pattern has a known route name", () => {
  // /rest/* are demo routes on made-up state; they carry no route name on purpose.
  const real = pageRoutePatterns().filter((p) => !p.startsWith("/rest/"))
  for (const pattern of real) expect(ROUTE_NAMES[pattern], pattern).toBeTruthy()
  expect([...new Set(Object.values(ROUTE_NAMES))].sort()).toEqual(
    [
      "agents",
      "answer",
      "archive",
      "archive-epic",
      "archive-map",
      "backlog",
      "chat-draft",
      "cleanup",
      "closed-chats",
      "design",
      "design-draft",
      "diff",
      "epic",
      "epic-costs",
      "epics",
      "files",
      "follow-ups",
      "initiative",
      "initiatives",
      "map",
      "mock-review",
      "one-offs",
      "presentation",
      "presentations",
      "projects",
      "schedule",
      "schedules",
      "settings",
      "stats",
      "tips",
      "ticket",
    ].sort(),
  )
})

test("a bfcache restore reports back-forward-cache and drops the open span", async () => {
  const router = renderSpans("/tips")
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  await act(() => router.navigate("/slow"))
  fireEvent(window, Object.assign(new Event("pageshow"), { persisted: true }))
  expect(hardLoadNavigationType()).toBe("back-forward-cache")
  await act(() => router.navigate("/tips"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(2))
  expect(samples().map((s) => s.metric)).toEqual(["app_ready", "route_ready"])
})

test("the first span after a sign-in or setup screen records nothing", async () => {
  noteAuthScreen()
  const router = renderSpans("/tips")
  await screen.findByText("ready")
  await act(() => router.navigate("/epics"))
  await waitFor(() => expect(sampled).toHaveBeenCalledTimes(1))
  expect(samples()[0]).toMatchObject({ metric: "route_ready", route: "epics" })
})
