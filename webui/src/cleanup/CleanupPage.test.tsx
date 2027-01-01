import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, MemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import {
  BLOCKED_LOGINS,
  claudeDefaults,
  codexDefaults,
  loginConnection,
  OPEN_LOGINS,
} from "../claude/claudeTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { CleanupJob } from "../generated/ops"
import type { CleanupList, CleanupPart, CleanupRow, EpicList } from "../generated/server"
import { shellRoutes } from "../shell/shellRoutes"
import { cleanupRoutes } from "./cleanupRoutes"
import { renderThemed } from "../ui/render"
import { WriteError } from "../useWrite"
import {
  startCleanupScan,
  type FetchCleanup,
  type PostClean,
  type PostCleanup,
  type StartCleanupScan,
} from "./cleanup"
import { CleanupPage } from "./CleanupPage"

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const state: ConnectionState = {
  snapshot: undefined as unknown as ConnectionState["snapshot"],
  connected: true,
  loadedOnce: true,
  liveSnapshot: true,
  tick: 0,
  streams: 0,
}

function eventConn() {
  const listeners = new Set<() => void>()
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: (l: () => void) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
  } as unknown as Connection
  return {
    conn,
    emit: () => {
      for (const l of listeners) l()
    },
  }
}

const epicList = async (): Promise<EpicList> => ({ epics: [], follow_ups: [] })

const daysAgo = (n: number) => new Date(Date.now() - n * 86_400_000 - 3_600_000).toISOString()

const item = (kind: string, name: string, over: Partial<CleanupPart> = {}): CleanupPart => ({
  kind,
  name,
  token: "",
  ...over,
})

const row = (
  project: string,
  verdict: "safe" | "unclear" | "your-call",
  kind: "epic" | "chat" | "branch" | "worktree",
  name: string,
  over: Partial<CleanupRow> = {},
): CleanupRow => ({
  id: `${project}:${name}`,
  project,
  kind,
  name,
  verdict,
  reason: "Clean",
  token: "",
  parts: [item(kind, name, { ticked: verdict === "safe" })],
  ...over,
})

const ROWS: CleanupRow[] = [
  row("gx", "safe", "epic", "landed", {
    parts: [
      item("epic", "landed", { ticked: true }),
      item("branch", "gx/landed", { ticked: true }),
      item("chat", "s-1"),
    ],
  }),
  row("gx", "safe", "branch", "gx/merged"),
  row("gx", "unclear", "worktree", "gx/dirty", {
    reason: "Uncommitted changes in 2 files",
    quiet_since: daysAgo(3),
  }),
  row("web", "unclear", "epic", "web-stuck"),
  row("gx", "your-call", "chat", "Old chat"),
  row("web", "your-call", "branch", "web/proto", {
    untickable: true,
    parts: [item("branch", "web/proto", { untickable: true })],
  }),
]

const listOf = (rows: CleanupRow[] = ROWS, scan = "done"): CleanupList => ({
  projects: [
    { project: "gx", state: scan },
    { project: "web", state: scan },
  ],
  rows,
})

function renderCleanup(
  fetchCleanup: FetchCleanup | undefined,
  path = "/cleanup",
  conn: Connection = eventConn().conn,
  cleanupWrite?: PostCleanup,
  cleanupScan: StartCleanupScan = async () => ({ projects: [] }),
  cleanupClean?: PostClean,
) {
  const router = createMemoryRouter(
    shellRoutes(
      { cleanup: fetchCleanup, epicList, cleanupWrite, cleanupScan, cleanupClean },
      cleanupRoutes,
    ),
    { initialEntries: [path] },
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  return router
}

/** Emits a change event and runs the debounced refetch. */
async function refetch(emit: () => void) {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  act(() => emit())
  await act(async () => vi.advanceTimersByTime(3000))
  vi.useRealTimers()
}

const part = (title: string) => within(screen.getByRole("region", { name: title }))
const card = (title: string, kind: string) =>
  part(title).getByRole("button", { name: new RegExp(`^${kind}`) })
const openCard = (title: string, kind: string) => fireEvent.click(card(title, kind))
const box = (name: string) =>
  screen.getByRole("checkbox", { name: `Tick ${name}` }) as HTMLInputElement
const cardBox = (title: string, kind: string) =>
  part(title).getByRole("checkbox", { name: `Tick all ${kind}` }) as HTMLInputElement
const cleanButton = () =>
  screen.getByRole("button", { name: /^Clean up \d+ items?$/ }) as HTMLButtonElement
const loaded = () => screen.findByRole("region", { name: "Safe to remove" })

test("shows a spinner, then the three parts with their cards", async () => {
  let resolve!: (r: CleanupList) => void
  renderCleanup(() => new Promise((r) => (resolve = r)))
  expect(await screen.findByRole("status", { name: "Loading cleanup" })).toBeTruthy()
  await waitFor(() => expect(resolve).toBeTypeOf("function"))
  await act(async () => resolve(listOf()))
  await loaded()
  expect(screen.getByText("Old work in every project")).toBeTruthy()
  expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual([
    "Safe to remove · 2",
    "Unclear · 2",
    "Your call · 2",
  ])
  expect(
    part("Safe to remove").getByText("Ticked for you. Nothing here holds work you would lose."),
  ).toBeTruthy()
  expect(part("Unclear").getByText("Holds work gx cannot judge. An agent can advise.")).toBeTruthy()
  expect(part("Your call").getByText("Not ticked. Tick what you want gone.")).toBeTruthy()
  const open = (title: string, kind: string) => card(title, kind).getAttribute("aria-expanded")
  expect(open("Safe to remove", "Epics")).toBe("false")
  expect(open("Safe to remove", "Branches")).toBe("false")
  expect(open("Unclear", "Epics")).toBe("true")
  expect(open("Unclear", "Worktrees")).toBe("true")
  expect(open("Your call", "Chats")).toBe("false")
  expect(screen.queryByText("gx/merged")).toBeNull()
  openCard("Safe to remove", "Branches")
  expect(screen.getByText("gx/merged")).toBeTruthy()
  expect(screen.queryByRole("button", { name: /^(Remove|Delete branch|Archive)$/ })).toBeNull()
})

const DIRTY = "Uncommitted changes in 1 file"
const keptRow = (over: Partial<CleanupPart> = {}) =>
  row("gx", "safe", "epic", "kept", {
    parts: [
      item("worktree", "/wt/kept-01", { stays: DIRTY, ...over }),
      item("branch", "gx/kept", { ticked: true }),
      item("epic", "kept", { ticked: true }),
    ],
  })
const keptBox = () =>
  screen.getByRole("checkbox", { name: /Worktree \/wt\/kept-01/ }) as HTMLInputElement
const openKept = async () => {
  await loaded()
  openCard("Safe to remove", "Epics")
  fireEvent.click(screen.getByRole("button", { name: /3 parts/ }))
}

test("a closed Safe row is ticked and says which part stays and why", async () => {
  renderCleanup(async () => listOf([keptRow(), row("gx", "safe", "epic", "whole")]))
  await loaded()
  openCard("Safe to remove", "Epics")
  expect(screen.getByText(`Stays: Worktree /wt/kept-01 · ${DIRTY}`)).toBeTruthy()
  expect(box("kept").checked).toBe(true)
  expect(screen.getAllByText(/^Stays:/)).toHaveLength(1)
})

test("an opened row has a box for the part that stays, and plain lines for the rest", async () => {
  renderCleanup(async () => listOf([keptRow()]))
  await openKept()
  expect(keptBox().checked).toBe(false)
  expect(screen.getByText(`Stays: ${DIRTY}`)).toBeTruthy()
  expect(screen.queryByText(/^Stays: Worktree/)).toBeNull()
  const safeLine = screen.getByText("Branch gx/kept")
  expect(safeLine.compareDocumentPosition(keptBox())).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
  expect(screen.getByText("The epic moves to the Archive").compareDocumentPosition(keptBox())).toBe(
    Node.DOCUMENT_POSITION_FOLLOWING,
  )
  expect(screen.queryByRole("checkbox", { name: /gx\/kept/ })).toBeNull()
})

test.each([
  ["unticked, it is left out", false, ["branch", "epic"]],
  ["ticked, it is sent", true, ["worktree", "branch", "epic"]],
])("a part that stays: %s of the clean", async (_, tick, sent) => {
  const clean = vi.fn<PostClean>(async () => ({ running: true }) as CleanupJob)
  renderCleanup(
    async () => listOf([keptRow()]),
    "/cleanup",
    eventConn().conn,
    undefined,
    undefined,
    clean,
  )
  await openKept()
  if (tick) fireEvent.click(keptBox())
  expect(keptBox().checked).toBe(tick)
  expect(screen.getByRole("heading", { name: "Safe to remove · 1" })).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Clean up 1 item" }))
  fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Clean up" }))
  await waitFor(() => expect(clean).toHaveBeenCalled())
  expect(clean.mock.calls[0]?.[0].rows[0]?.parts.map((p) => p.kind)).toEqual(sent)
})

test("a part used in the last 7 days cannot be ticked", async () => {
  renderCleanup(async () =>
    listOf([keptRow({ stays: "Used in the last 7 days", untickable: true })]),
  )
  await openKept()
  expect(keptBox().disabled).toBe(true)
  expect(screen.getByText("Stays: Used in the last 7 days")).toBeTruthy()
})

test("a worktree row's second line has its size, once measured, and then its age", async () => {
  const { conn, emit } = eventConn()
  let size: number | undefined
  renderCleanup(
    async () => listOf(ROWS.map((r) => (r.kind === "worktree" ? { ...r, size_bytes: size } : r))),
    "/cleanup",
    conn,
  )
  await loaded()
  expect(screen.getByText("gx · Uncommitted changes in 2 files · 3d")).toBeTruthy()
  size = 2048
  await refetch(emit)
  expect(await screen.findByText("gx · Uncommitted changes in 2 files · 2.0 KB · 3d")).toBeTruthy()
})

test("an epic row opens to its parts", async () => {
  renderCleanup(async () => listOf())
  await loaded()
  openCard("Safe to remove", "Epics")
  expect(screen.queryByText("Branch gx/landed")).toBeNull()
  fireEvent.click(part("Safe to remove").getByRole("button", { name: /3 parts/ }))
  expect(screen.getByText("Branch gx/landed")).toBeTruthy()
  expect(screen.getByText("1 Design session")).toBeTruthy()
  expect(screen.getByText("The epic moves to the Archive")).toBeTruthy()
})

test("Safe rows start ticked, the others do not, and a card tick covers its rows", async () => {
  renderCleanup(async () => listOf())
  await loaded()
  openCard("Safe to remove", "Epics")
  openCard("Your call", "Chats")
  expect(box("landed").checked).toBe(true)
  expect(box("gx/dirty").checked).toBe(false)
  expect(box("Old chat").checked).toBe(false)
  fireEvent.click(cardBox("Your call", "Chats"))
  expect(box("Old chat").checked).toBe(true)
  fireEvent.click(cardBox("Your call", "Chats"))
  expect(box("Old chat").checked).toBe(false)
})

test("a card with some rows ticked is mixed, and a row that cannot be ticked is disabled", async () => {
  const extra = row("gx", "your-call", "branch", "gx/idle")
  renderCleanup(async () => listOf([...ROWS, extra]))
  await loaded()
  openCard("Your call", "Branches")
  expect(box("web/proto").disabled).toBe(true)
  expect(box("web/proto").checked).toBe(false)
  expect(cardBox("Your call", "Branches").disabled).toBe(false)
  fireEvent.click(box("gx/idle"))
  expect(cardBox("Your call", "Branches").checked).toBe(true)
  cleanup()
  renderCleanup(async () => listOf())
  await loaded()
  expect(cardBox("Your call", "Branches").disabled).toBe(true)
  cleanup()
  renderCleanup(async () => listOf([...ROWS, row("gx", "safe", "branch", "gx/other")]))
  await loaded()
  openCard("Safe to remove", "Branches")
  fireEvent.click(box("gx/other"))
  expect(cardBox("Safe to remove", "Branches").indeterminate).toBe(true)
})

test("Clean up counts ticked rows, not parts, and is disabled at 0", async () => {
  renderCleanup(async () => listOf())
  await loaded()
  expect(cleanButton().textContent).toBe("Clean up 2 items")
  expect(screen.getByText("Nothing is removed before you confirm.")).toBeTruthy()
  fireEvent.click(cardBox("Safe to remove", "Epics"))
  fireEvent.click(cardBox("Safe to remove", "Branches"))
  expect(cleanButton().textContent).toBe("Clean up 0 items")
  expect(cleanButton().disabled).toBe(true)
})

test("a new result keeps the Person's ticks, and a new row starts by its rule", async () => {
  const { conn, emit } = eventConn()
  let rows = ROWS
  renderCleanup(async () => listOf(rows), "/cleanup", conn)
  await loaded()
  openCard("Safe to remove", "Branches")
  openCard("Your call", "Chats")
  fireEvent.click(box("gx/merged"))
  fireEvent.click(box("Old chat"))
  rows = [
    ...ROWS,
    row("gx", "safe", "branch", "gx/new-safe"),
    row("gx", "your-call", "chat", "New chat"),
  ]
  await refetch(emit)
  await screen.findByText("gx/new-safe")
  expect(box("gx/merged").checked).toBe(false)
  expect(box("Old chat").checked).toBe(true)
  expect(box("gx/new-safe").checked).toBe(true)
  expect(box("New chat").checked).toBe(false)
})

test("the project filter shows one project's rows and keeps the link parameter", async () => {
  const router = renderCleanup(async () => listOf())
  await loaded()
  const select = screen.getByLabelText("Project") as HTMLSelectElement
  expect([...select.options].map((o) => o.textContent)).toEqual(["All projects", "gx", "web"])
  expect(select.value).toBe("")
  fireEvent.change(select, { target: { value: "web" } })
  expect(router.state.location.search).toBe("?project=web")
  expect(screen.queryByRole("region", { name: "Safe to remove" })).toBeNull()
  expect(screen.queryByText("gx/dirty")).toBeNull()
  expect(screen.getByText("web-stuck")).toBeTruthy()
  expect(cleanButton().textContent).toBe("Clean up 0 items")
  fireEvent.change(select, { target: { value: "" } })
  expect(router.state.location.search).toBe("")
  expect(screen.getByText("gx/dirty")).toBeTruthy()
})

test("with no rows, a running scan keeps the spinner", async () => {
  const { conn, emit } = eventConn()
  let scan = "scanning"
  renderCleanup(async () => listOf([], scan), "/cleanup", conn)
  expect(await screen.findByRole("status", { name: "Loading cleanup" })).toBeTruthy()
  expect(screen.queryByLabelText("Project")).toBeNull()
  expect(screen.queryByText(EMPTY)).toBeNull()
  scan = "done"
  await refetch(emit)
  expect(await screen.findByText(EMPTY)).toBeTruthy()
})

const EMPTY = "Nothing to clean up. Items show here after 7 quiet days."

test("with all projects and no rows, only the empty text shows", async () => {
  renderCleanup(async () => listOf([]))
  expect(await screen.findByText(EMPTY)).toBeTruthy()
  expect(screen.queryByLabelText("Project")).toBeNull()
  expect(screen.queryByRole("button", { name: /^Clean up/ })).toBeNull()
})

test("a chosen project with no rows keeps the filter, which leads back", async () => {
  renderCleanup(async () => listOf(ROWS.filter((r) => r.project === "gx")), "/cleanup?project=web")
  expect(await screen.findByText(EMPTY)).toBeTruthy()
  const select = screen.getByLabelText("Project") as HTMLSelectElement
  expect(select.value).toBe("web")
  fireEvent.change(select, { target: { value: "" } })
  expect(screen.getByText("gx/dirty")).toBeTruthy()
  expect(screen.queryByText(EMPTY)).toBeNull()
})

test("with no rows, a scanning or failed project hides the empty text", async () => {
  const { conn, emit } = eventConn()
  const list = listOf([])
  list.projects[1]!.state = "scanning"
  renderCleanup(async () => structuredClone(list), "/cleanup", conn)
  expect(await screen.findByLabelText("Project")).toBeTruthy()
  expect(screen.queryByText(/Nothing to clean up/)).toBeNull()
  list.projects[1]!.state = "failed"
  await refetch(emit)
  expect(await screen.findByText(/web could not be scanned/)).toBeTruthy()
  expect(screen.queryByText(/Nothing to clean up/)).toBeNull()
})

const branches = (verdict: "safe" | "your-call", n: number) =>
  Array.from({ length: n }, (_, i) => row("gx", verdict, "branch", `gx/${verdict}-${i + 1}`))

test("a long card shows 8 rows, then the rest of that card only, and ticks them all", async () => {
  renderCleanup(async () => listOf([...branches("safe", 60), ...branches("your-call", 10)]))
  await loaded()
  openCard("Safe to remove", "Branches")
  openCard("Your call", "Branches")
  const rowsIn = (title: string) => part(title).queryAllByRole("listitem").length
  // The 8 rows and the item holding the button.
  expect(rowsIn("Safe to remove")).toBe(9)
  expect(card("Safe to remove", "Branches").textContent).toContain("60")
  fireEvent.click(cardBox("Safe to remove", "Branches"))
  expect(cleanButton().textContent).toBe("Clean up 0 items")
  fireEvent.click(cardBox("Safe to remove", "Branches"))
  expect(cleanButton().textContent).toBe("Clean up 60 items")
  fireEvent.click(part("Safe to remove").getByRole("button", { name: "Show more (52 left)" }))
  expect(rowsIn("Safe to remove")).toBe(59)
  expect(rowsIn("Your call")).toBe(9)
  fireEvent.click(part("Safe to remove").getByRole("button", { name: "Show more (2 left)" }))
  expect(rowsIn("Safe to remove")).toBe(60)
  expect(part("Safe to remove").queryByRole("button", { name: /^Show more/ })).toBeNull()
})

test("what the Person opened or closed stays when a card leaves and comes back", async () => {
  const { conn, emit } = eventConn()
  let rows = ROWS
  renderCleanup(async () => listOf(rows), "/cleanup", conn)
  await loaded()
  openCard("Safe to remove", "Epics")
  openCard("Unclear", "Worktrees")
  rows = ROWS.filter((r) => r.name !== "landed" && r.name !== "gx/dirty")
  await refetch(emit)
  await waitFor(() => expect(screen.queryByText("landed")).toBeNull())
  rows = ROWS
  await refetch(emit)
  await screen.findByText("landed")
  expect(card("Safe to remove", "Epics").getAttribute("aria-expanded")).toBe("true")
  expect(card("Unclear", "Worktrees").getAttribute("aria-expanded")).toBe("false")
})

test("the spinner ends once one project has a result", async () => {
  renderCleanup(async () => ({
    projects: [
      { project: "gx", state: "scanning" },
      { project: "web", state: "done" },
    ],
    rows: [],
  }))
  await screen.findByLabelText("Project")
  await waitFor(() => expect(screen.queryByRole("status", { name: "Loading cleanup" })).toBeNull())
  expect(screen.queryByText("Nothing to clean up")).toBeNull()
})

test("a chosen project on its first scan shows its notice while another is done", async () => {
  renderCleanup(
    async () => ({
      projects: [
        { project: "gx", state: "scanning" },
        { project: "web", state: "done" },
      ],
      rows: [],
    }),
    "/cleanup?project=gx",
  )
  await screen.findByLabelText("Project")
  expect(screen.getByText("Still scanning gx.")).toBeTruthy()
  expect(screen.queryByRole("status", { name: "Loading cleanup" })).toBeNull()
  expect(screen.queryByText(EMPTY)).toBeNull()
})

test("the page's own read asks for the sizes", async () => {
  const urls: string[] = []
  vi.stubGlobal("fetch", async (url: string) => {
    urls.push(url)
    return new Response(JSON.stringify(listOf()))
  })
  renderCleanup(undefined)
  await loaded()
  expect(urls).toContain("/v1/cleanup?sizes=1")
})

test("an epic row's chat part shows its name and is cleaned by its id", async () => {
  const clean = vi.fn<PostClean>(async () => ({ running: true }) as CleanupJob)
  const named = row("gx", "safe", "epic", "kept", {
    parts: [
      item("chat", "s-7", { display_name: "Design talk", stays: "Starred" }),
      item("epic", "kept", { ticked: true }),
    ],
  })
  renderCleanup(
    async () => listOf([named]),
    "/cleanup",
    eventConn().conn,
    undefined,
    undefined,
    clean,
  )
  await loaded()
  openCard("Safe to remove", "Epics")
  expect(screen.getByText("Stays: Chat Design talk · Starred")).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: /2 parts/ }))
  fireEvent.click(screen.getByRole("checkbox", { name: /Chat Design talk/ }))
  fireEvent.click(screen.getByRole("button", { name: "Clean up 1 item" }))
  confirm()
  await waitFor(() => expect(clean).toHaveBeenCalled())
  expect(clean.mock.calls[0]?.[0].rows[0]?.parts.map((p) => p.name)).toEqual(["s-7", "kept"])
})

test("opening a project link filters, and hidden ticks come back unchanged", async () => {
  renderCleanup(async () => listOf(), "/cleanup?project=gx")
  await loaded()
  const select = screen.getByLabelText("Project") as HTMLSelectElement
  expect(select.value).toBe("gx")
  expect(screen.queryByText("web-stuck")).toBeNull()
  expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual([
    "Safe to remove · 2",
    "Unclear · 1",
    "Your call · 1",
  ])
  expect(
    screen.getAllByRole("button", { name: /^Ask an agent about/ }).map((b) => b.textContent),
  ).toEqual(["Ask an agent about gx"])
  expect(cleanButton().textContent).toBe("Clean up 2 items")
  openCard("Your call", "Chats")
  fireEvent.click(box("Old chat"))
  fireEvent.change(select, { target: { value: "web" } })
  expect(cleanButton().textContent).toBe("Clean up 0 items")
  fireEvent.change(select, { target: { value: "" } })
  expect(box("Old chat").checked).toBe(true)
  expect(cleanButton().textContent).toBe("Clean up 3 items")
})

test("opening the page starts one scan", async () => {
  const scans: (RequestInit | undefined)[] = []
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    if (url !== "/v1/cleanup/scan") throw new TypeError("offline")
    scans.push(init)
    return new Response(JSON.stringify({ projects: ["gx"] }))
  })
  renderCleanup(async () => listOf(), "/cleanup", undefined, undefined, startCleanupScan)
  await loaded()
  await waitFor(() =>
    expect(scans).toEqual([expect.objectContaining({ method: "POST", body: "{}" })]),
  )
  fireEvent.change(screen.getByLabelText("Project"), { target: { value: "web" } })
  expect(scans).toHaveLength(1)
})

test("one agent button per project with unclear rows posts for that project", async () => {
  const post = vi.fn<PostCleanup>(async () => ({}))
  renderCleanup(async () => listOf(), "/cleanup", undefined, post)
  await loaded()
  expect(
    screen.getAllByRole("button", { name: /^Ask an agent about/ }).map((b) => b.textContent),
  ).toEqual(["Ask an agent about gx", "Ask an agent about web"])
  fireEvent.click(part("Unclear").getByRole("button", { name: "Ask an agent about web" }))
  await waitFor(() => expect(post).toHaveBeenCalledWith("agent", { project: "web" }))
  expect(post).toHaveBeenCalledTimes(1)
})

async function renderAgentStart(
  login: Parameters<typeof loginConnection>[0],
  read = claudeDefaults,
) {
  const conn = loginConnection(login)
  renderThemed(
    <conn.wrapper>
      <MemoryRouter initialEntries={["/cleanup?project=gx"]}>
        <CleanupPage
          fetchCleanup={async () => listOf()}
          startScan={async () => ({ projects: [] })}
          fetchDefaults={read}
        />
      </MemoryRouter>
    </conn.wrapper>,
  )
  await screen.findByRole("region", { name: "Unclear" })
  await act(async () => {})
  return () =>
    part("Unclear").getByRole("button", { name: "Ask an agent about gx" }) as HTMLButtonElement
}

test.each(BLOCKED_LOGINS)(
  "%s disables the agent button, with the reason and fix",
  async (login, title, fix) => {
    const button = await renderAgentStart(login)
    expect(button().disabled).toBe(true)
    expect(part("Unclear").getByText(title)).toBeTruthy()
    expect(part("Unclear").getByRole("button", { name: fix })).toBeTruthy()
  },
)

test.each(OPEN_LOGINS)("a %s login leaves the agent button enabled", async (login) => {
  const button = await renderAgentStart(login)
  expect(button().disabled).toBe(false)
})

test("a Codex project leaves the agent button enabled", async () => {
  const button = await renderAgentStart("logged-out", codexDefaults)
  expect(button().disabled).toBe(false)
  expect(screen.queryByText("Claude is logged out")).toBeNull()
})

const AGENT = "gx:one-offs/01"

const session = (id: string, ticket: string, state = "working") => ({
  id,
  ticket,
  status: { state },
  // The page title counts the sessions that need the Person.
  actionable: {},
  unread: { unread: false },
})

/** The page with an agent running on gx, and these sessions in the snapshot. */
async function renderRunning(
  sessions: ReturnType<typeof session>[],
  post?: PostCleanup,
  rows: CleanupRow[] = ROWS,
) {
  const snapshot = { sessions } as unknown as ConnectionState["snapshot"]
  const withSessions = { ...state, snapshot }
  const conn = { ...eventConn().conn, getState: () => withSessions }
  const list = listOf(rows)
  list.projects[0]!.agent_ticket = AGENT
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter initialEntries={["/cleanup"]}>
        <CleanupPage
          fetchCleanup={async () => list}
          postCleanup={post}
          startScan={async () => ({ projects: [] })}
          fetchDefaults={codexDefaults}
        />
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
  await screen.findByRole("region", { name: "Unclear" })
}

const rowOf = (name: string) => within(screen.getByText(name).closest("li")!)
const LOOKING = "The agent is looking at this…"

test("a running agent takes its project's button, and links to its live chat", async () => {
  const post = vi.fn<PostCleanup>().mockRejectedValue(new WriteError("an agent is running"))
  await renderRunning(
    [session("s-old", AGENT, "exited"), session("s-other", "gx:a/01"), session("s-9", AGENT)],
    post,
  )
  expect(part("Unclear").getByText("Agent running on gx")).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Ask an agent about gx" })).toBeNull()
  const chat = part("Unclear").getByRole("link", { name: "Open its chat" })
  expect(chat.getAttribute("href")).toBe("/agents/s-9")
  fireEvent.click(part("Unclear").getByRole("button", { name: "Ask an agent about web" }))
  expect(await screen.findByText("an agent is running")).toBeTruthy()
})

test("a running agent with no live session has no chat link", async () => {
  await renderRunning([session("s-old", AGENT, "exited")])
  expect(part("Unclear").getByText("Agent running on gx")).toBeTruthy()
  expect(screen.queryByRole("link", { name: "Open its chat" })).toBeNull()
})

test("unclear rows of the agent's project show that it is looking", async () => {
  await renderRunning([])
  expect(rowOf("gx/dirty").getByText(LOOKING)).toBeTruthy()
  expect(rowOf("web-stuck").queryByText(LOOKING)).toBeNull()
  expect(screen.getAllByText(LOOKING)).toHaveLength(1)
})

test("advice shows its verdict and reason on the row, and ticks nothing", async () => {
  await renderRunning([], undefined, [
    row("gx", "unclear", "worktree", "gx/dirty", {
      advice: { verdict: "safe", reason: "The changes are on main." },
    }),
    row("gx", "unclear", "branch", "gx/wip", {
      advice: { verdict: "keep", reason: "Holds the only copy." },
    }),
  ])
  expect(rowOf("gx/dirty").getByText("Safe to remove")).toBeTruthy()
  expect(rowOf("gx/dirty").getByText("The changes are on main.")).toBeTruthy()
  expect(rowOf("gx/wip").getByText("Keep")).toBeTruthy()
  expect(rowOf("gx/wip").getByText("Holds the only copy.")).toBeTruthy()
  expect(screen.queryByText(LOOKING)).toBeNull()
  expect(box("gx/dirty").checked).toBe(false)
  expect(box("gx/wip").checked).toBe(false)
})

const JOB = { running: true, total: 0, done: 0, removed: 0, stayed: [] }

async function renderConfirm(rows: CleanupRow[], path = "/cleanup") {
  const events = eventConn()
  const list = { rows }
  const reads = vi.fn(async () => listOf(list.rows))
  const clean = vi.fn<PostClean>(async () => JOB)
  renderCleanup(reads, path, events.conn, undefined, undefined, clean)
  await screen.findByRole("button", { name: /^Clean up \d+ items?$/ })
  return { list, reads, clean, emit: events.emit }
}

const press = () => fireEvent.click(cleanButton())
const dialog = () => within(screen.getByRole("dialog"))
const confirm = () => fireEvent.click(dialog().getByRole("button", { name: "Clean up" }))

const CHATS_GONE = "Removed chats cannot be brought back."
const EPICS_BACK = "Archived epics can."
const IGNORED_LOST = "Ignored files in removed worktrees, such as node_modules, are lost."

const safe = (kind: "epic" | "chat" | "branch" | "worktree", name: string) =>
  row("gx", "safe", kind, name)

test("the dialog counts one row of each kind in the singular, with every sentence", async () => {
  await renderConfirm([
    safe("epic", "e1"),
    safe("chat", "c1"),
    safe("branch", "b1"),
    safe("worktree", "w1"),
  ])
  press()
  expect(dialog().getByText("Clean up 4 items?")).toBeTruthy()
  for (const line of ["1 epic", "1 chat", "1 branch", "1 worktree"])
    expect(dialog().getByText(line)).toBeTruthy()
  expect(dialog().getByText(`${CHATS_GONE} ${EPICS_BACK} ${IGNORED_LOST}`)).toBeTruthy()
  expect(dialog().queryByText("Lost for good:")).toBeNull()
})

test("the dialog counts rows, not parts, in the plural, and leaves out what does not apply", async () => {
  const two = (name: string) =>
    row("gx", "safe", "branch", name, {
      parts: [
        item("branch", name, { ticked: true }),
        item("branch", `${name}-it`, { ticked: true }),
      ],
    })
  await renderConfirm([two("b1"), two("b2")])
  press()
  expect(dialog().getByText("Clean up 2 items?")).toBeTruthy()
  expect(dialog().getByText("2 branches")).toBeTruthy()
  expect(dialog().queryByText(/epic|chat|worktree/)).toBeNull()
})

test("a chat inside an epic row warns about chats, and epics can come back", async () => {
  await renderConfirm([
    row("gx", "safe", "epic", "landed", {
      parts: [item("epic", "landed", { ticked: true }), item("chat", "s-1", { ticked: true })],
    }),
  ])
  press()
  expect(dialog().getByText("1 epic")).toBeTruthy()
  expect(dialog().getByText(`${CHATS_GONE} ${EPICS_BACK}`)).toBeTruthy()
})

test("Lost for good names each ticked row and part with work only this removal drops", async () => {
  await renderConfirm([
    row("gx", "unclear", "worktree", "gx/dirty", {
      parts: [
        item("worktree", "/w/dirty", { lost: "2 uncommitted files" }),
        item("branch", "gx/dirty", { lost: "3 commits" }),
      ],
    }),
    row("gx", "your-call", "chat", "Old chat", {
      parts: [item("chat", "s-9", { lost: "The chat" })],
    }),
    row("gx", "unclear", "epic", "stuck", {
      parts: [item("epic", "stuck"), item("branch", "gx/stuck", { lost: "1 commit" })],
    }),
    row("gx", "unclear", "branch", "gx/unticked", {
      parts: [item("branch", "gx/unticked", { lost: "4 commits" })],
    }),
  ])
  openCard("Your call", "Chats")
  for (const name of ["/w/dirty", "Old chat", "stuck"]) fireEvent.click(box(name))
  press()
  for (const line of [
    "/w/dirty: 2 uncommitted files",
    "/w/dirty: 3 commits",
    "Old chat: The chat",
    "gx/stuck: 1 commit",
  ])
    expect(dialog().getByText(line)).toBeTruthy()
  expect(dialog().getByText("Lost for good:")).toBeTruthy()
  expect(dialog().queryByText(/gx\/unticked/)).toBeNull()
})

const dismissals = [
  ["Cancel", () => fireEvent.click(dialog().getByRole("button", { name: "Cancel" }))],
  ["Escape", () => fireEvent.keyDown(window, { key: "Escape" })],
  [
    "a backdrop press",
    () => {
      const backdrop = screen.getByRole("dialog").parentElement!
      fireEvent.mouseDown(backdrop)
      fireEvent.click(backdrop)
    },
  ],
] as const

test.each(dismissals)("%s closes the dialog and sends nothing", async (_, dismiss) => {
  const { clean } = await renderConfirm(ROWS)
  press()
  expect(screen.getByRole("dialog")).toBeTruthy()
  dismiss()
  expect(screen.queryByRole("dialog")).toBeNull()
  expect(clean).not.toHaveBeenCalled()
})

test("Clean up sends the ticked parts of the shown project, then closes and reads again", async () => {
  const landed = row("gx", "safe", "epic", "landed", {
    token: "t-landed",
    parts: [
      item("epic", "landed", { ticked: true, token: "t-epic" }),
      item("chat", "s-1", { token: "hand-s1" }),
    ],
  })
  const dirty = row("gx", "unclear", "worktree", "gx/dirty", {
    token: "t-dirty",
    parts: [
      item("worktree", "/w/dirty", { token: "hand-w" }),
      item("branch", "gx/dirty", { token: "hand-b" }),
      item("chat", "s-2", { untickable: true }),
    ],
  })
  const hidden = row("web", "safe", "branch", "web/merged")
  const { clean, reads } = await renderConfirm(
    [landed, dirty, safe("branch", "gx/kept"), hidden],
    "/cleanup?project=gx",
  )
  openCard("Safe to remove", "Branches")
  fireEvent.click(box("gx/kept"))
  fireEvent.click(box("/w/dirty"))
  press()
  const before = reads.mock.calls.length
  confirm()
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  expect(clean.mock.calls).toEqual([
    [
      {
        rows: [
          {
            id: "gx:landed",
            project: "gx",
            token: "t-landed",
            parts: [{ kind: "epic", name: "landed", token: "t-epic" }],
          },
          {
            id: "gx:gx/dirty",
            project: "gx",
            token: "t-dirty",
            parts: [
              { kind: "worktree", name: "/w/dirty", token: "hand-w" },
              { kind: "branch", name: "gx/dirty", token: "hand-b" },
            ],
          },
        ],
      },
    ],
  ])
  await waitFor(() => expect(reads.mock.calls.length).toBeGreaterThan(before))
})

test("a new result while the dialog is open changes neither the dialog nor the request", async () => {
  const { list, clean, emit } = await renderConfirm([safe("branch", "gx/old")])
  press()
  list.rows = [safe("branch", "gx/old"), safe("branch", "gx/new")]
  await refetch(emit)
  await waitFor(() => expect(cleanButton().textContent).toBe("Clean up 2 items"))
  expect(dialog().getByText("Clean up 1 item?")).toBeTruthy()
  confirm()
  expect(clean.mock.calls[0]![0].rows.map((r) => r.id)).toEqual(["gx:gx/old"])
})

test("a refused clean shows the server's text", async () => {
  const { clean } = await renderConfirm(ROWS)
  clean.mockRejectedValue(new WriteError("a clean job is running already"))
  press()
  confirm()
  expect(await screen.findByText("a clean job is running already")).toBeTruthy()
})

const running = (done: number, total: number): CleanupJob => ({ ...JOB, done, total })
const finished = (removed: number, stayed: CleanupJob["stayed"] = []): CleanupJob => ({
  running: false,
  total: removed + stayed.length,
  done: removed + stayed.length,
  removed,
  stayed,
})
const progressText = (n: number, m: number) => `Cleaning ${n} of ${m}… you can leave this page.`
const statusOf = (text: string) => screen.getByText(text).closest('[role="status"]')

test("a running job shows its progress to a page that did not start it, and keeps focus", async () => {
  renderCleanup(async () => ({ ...listOf(), job: running(2, 5) }))
  await loaded()
  expect(statusOf(progressText(2, 5))).toBeTruthy()
  const bar = screen.getByRole("progressbar")
  expect([bar.getAttribute("aria-valuenow"), bar.getAttribute("aria-valuemax")]).toEqual(["2", "5"])
  expect(screen.queryByRole("button", { name: /^Clean up/ })).toBeNull()
  expect(document.activeElement).toBe(document.body)
})

test("progress moves on while job events keep coming", async () => {
  const events = eventConn()
  let job = running(0, 3)
  renderCleanup(async () => ({ ...listOf(), job }), "/cleanup", events.conn)
  await loaded()
  job = running(2, 3)
  vi.useFakeTimers({ shouldAdvanceTime: true })
  // Each event arrives before a trailing debounce of the one before could end.
  for (let i = 0; i < 20; i++) {
    act(() => events.emit())
    await act(async () => vi.advanceTimersByTime(200))
  }
  expect(screen.queryByText(progressText(2, 3))).toBeTruthy()
  vi.useRealTimers()
})

test("a running job with no rows left shows progress, not the empty text", async () => {
  renderCleanup(async () => ({ ...listOf([]), job: running(2, 5) }))
  expect(await screen.findByText(progressText(2, 5))).toBeTruthy()
  expect(screen.queryByText(/Nothing to clean up/)).toBeNull()
})

test("after Clean up, focus goes to the progress text and then to the result line", async () => {
  const events = eventConn()
  let job: CleanupJob | undefined
  const clean = vi.fn<PostClean>(async () => (job = running(0, 3)))
  renderCleanup(
    async () => ({ ...listOf(), job }),
    "/cleanup",
    events.conn,
    undefined,
    undefined,
    clean,
  )
  await loaded()
  press()
  confirm()
  await waitFor(() => expect(document.activeElement).toBe(statusOf(progressText(0, 3))))
  job = finished(3)
  await refetch(events.emit)
  await waitFor(() => expect(document.activeElement).toBe(statusOf("Removed 3 items.")))
})

test.each([
  [finished(4), "Removed 4 items."],
  [finished(1), "Removed 1 item."],
  [
    finished(4, [
      { id: "gx:a", reason: "x" },
      { id: "gx:b", reason: "y" },
    ]),
    "Removed 4 items. 2 stayed, each says why below.",
  ],
])("a finished job says what it did, also with no rows left (%#)", async (job, line) => {
  renderCleanup(async () => ({ ...listOf([]), job }))
  expect(await screen.findByText(line)).toBeTruthy()
  expect(statusOf(line)).toBeTruthy()
  expect(screen.getByText(EMPTY)).toBeTruthy()
  expect(document.activeElement).toBe(document.body)
})

test("a stayed id with no row says why under the result line", async () => {
  const job = finished(0, [
    { id: "gx:worktree:gone", reason: "A chat is live in its worktree" },
    { id: "gx:branch:gx/merged", reason: "Could not reach origin" },
    { id: "gx:chat:sess-1", reason: "It is working now" },
    { id: "gx:chat:sess-2", reason: "Already gone" },
  ])
  const snapshot = {
    sessions: [{ ...session("sess-1", ""), name: "Fix the menu" }],
  } as unknown as ConnectionState["snapshot"]
  const withSessions = { ...state, snapshot }
  renderCleanup(async () => ({ ...listOf([safe("branch", "gx/merged")]), job }), "/cleanup", {
    ...eventConn().conn,
    getState: () => withSessions,
  })
  const reason = await screen.findByText("gone (gx): A chat is live in its worktree")
  expect(reason.closest('[role="status"]')).toBeTruthy()
  expect(screen.getByText("Fix the menu (gx): It is working now")).toBeTruthy()
  // A chat that has left the snapshot has only its session id.
  expect(screen.getByText("sess-2 (gx): Already gone")).toBeTruthy()
  // The one with a row says why there, and only there.
  expect(screen.getAllByText(/Could not reach origin/)).toHaveLength(1)
})

test("a refused row says why, is unticked, and shows without opening its card", async () => {
  const events = eventConn()
  const branches = Array.from({ length: 10 }, (_, i) => safe("branch", `gx/b${i}`))
  let job: CleanupJob | undefined
  renderCleanup(async () => ({ ...listOf(branches), job }), "/cleanup", events.conn)
  await loaded()
  openCard("Safe to remove", "Branches")
  fireEvent.click(box("gx/b0"))
  fireEvent.click(box("gx/b0"))
  openCard("Safe to remove", "Branches")
  job = finished(8, [
    { id: "gx:gx/b0", reason: "Could not reach origin" },
    { id: "gx:gx/b9", reason: "Has uncommitted changes now" },
  ])
  await refetch(events.emit)
  expect(await screen.findByText("Not removed: Could not reach origin")).toBeTruthy()
  // Past the card's first rows.
  expect(screen.getByText("Not removed: Has uncommitted changes now")).toBeTruthy()
  expect([box("gx/b0").checked, box("gx/b9").checked, box("gx/b1").checked]).toEqual([
    false,
    false,
    true,
  ])
  expect(cleanButton().textContent).toBe("Clean up 8 items")
})

const withStates = (
  states: Record<string, string>,
  errors: Record<string, string> = {},
): CleanupList => {
  const projects = Object.entries(states).map(([project, state]) => ({
    project,
    state,
    error: errors[project],
  }))
  return { projects, rows: ROWS.filter((r) => states[r.project] === "done") }
}

const notices = () =>
  Array.from(document.querySelectorAll('[data-mock-part="notice"]'), (n) => n.textContent)

test.each([
  [["api"], "api"],
  [["api", "docs"], "api and docs"],
  [["api", "docs", "web2"], "api, docs and web2"],
])("first scans of %j show a notice until they are done", async (waiting, names) => {
  const events = eventConn()
  let state = "scanning"
  renderCleanup(
    async () =>
      withStates({
        gx: "done",
        web: "done",
        ...Object.fromEntries(waiting.map((p) => [p, state])),
      }),
    "/cleanup",
    events.conn,
  )
  await loaded()
  expect(notices()).toEqual([`Still scanning ${names}. Showing the other projects.`])
  expect(card("Safe to remove", "Branches")).toBeTruthy()
  state = "done"
  await refetch(events.emit)
  await waitFor(() => expect(notices()).toEqual([]))
})

test("each failed project has its own notice, hidden when another project is chosen", async () => {
  const router = renderCleanup(async () =>
    withStates(
      { gx: "done", api: "failed", docs: "failed" },
      { api: "not a git repository", docs: "bad config" },
    ),
  )
  await loaded()
  const failure = (p: string, reason: string) =>
    `${p} could not be scanned: ${reason}. Its items are not listed. The other projects are complete.`
  expect(notices()).toEqual([failure("api", "not a git repository"), failure("docs", "bad config")])
  fireEvent.change(screen.getByRole("combobox", { name: "Project" }), { target: { value: "gx" } })
  await waitFor(() => expect(router.state.location.search).toBe("?project=gx"))
  expect(notices()).toEqual([])
  await act(() => router.navigate("/cleanup?project=docs"))
  expect(notices()).toEqual([failure("docs", "bad config")])
})

const WAITS = "the Retro gx:one-offs/01 of held is not finished; wait for it or cancel it"
const held = () =>
  row("gx", "your-call", "epic", "held", {
    reason: WAITS,
    quiet_since: daysAgo(9),
    untickable: true,
    retro_address: "gx:one-offs/01",
  })
const retroLink = () => screen.getByRole("link", { name: "Open the Retro" })

test("a Retro-blocked row cannot be ticked, says why and links to the Retro", async () => {
  await renderConfirm([held()])
  openCard("Your call", "Epics")
  expect(retroLink().getAttribute("href")).toBe("#/t/gx:one-offs/01")
  expect(retroLink().parentElement!.textContent).toBe(`gx · ${WAITS} · 9d Open the Retro`)
  expect(box("held").disabled).toBe(true)
  expect(cardBox("Your call", "Epics").disabled).toBe(true)
  fireEvent.click(box("held"))
  expect(box("held").checked).toBe(false)
  expect(cleanButton().textContent).toBe("Clean up 0 items")
})

test("Add code review posts the write for the epic and the row leaves", async () => {
  const stuck = row("web", "unclear", "epic", "web-stuck", { can_add_code_review: true })
  const reviewed = row("web", "unclear", "epic", "web-reviewed")
  let rows = [stuck, reviewed]
  const write = vi.fn<PostCleanup>(async () => {
    rows = [reviewed]
    return {}
  })
  renderCleanup(async () => listOf(rows), "/cleanup", eventConn().conn, write)

  const buttons = await screen.findAllByRole("button", { name: "Add code review" })
  expect(buttons).toHaveLength(1)
  fireEvent.click(buttons[0])

  await waitFor(() => expect(screen.queryByText("web-stuck")).toBeNull())
  expect(write.mock.calls).toEqual([["add-code-review", { project: "web", epic: "web-stuck" }]])
  expect(screen.getByText("web-reviewed")).toBeTruthy()
})

test("the group tick skips a Retro-blocked row, and the clean never holds it", async () => {
  const { clean } = await renderConfirm([held(), row("gx", "your-call", "epic", "free")])
  openCard("Your call", "Epics")
  expect(retroLink()).toBeTruthy()
  fireEvent.click(cardBox("Your call", "Epics"))
  expect(box("free").checked).toBe(true)
  expect(box("held").checked).toBe(false)
  press()
  confirm()
  await waitFor(() => expect(clean).toHaveBeenCalled())
  expect(clean.mock.calls[0][0].rows.map((r) => r.id)).toEqual(["gx:free"])
})
