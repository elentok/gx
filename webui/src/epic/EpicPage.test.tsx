import {
  act,
  cleanup as unmountAll,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import { BLOCKED_LOGINS, OPEN_LOGINS } from "../claude/claudeTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type {
  EpicDetail,
  EpicList,
  EpicListRow,
  PendingRow,
  SessionInfo,
  Workspace,
} from "../generated/server"
import {
  PanelAbandoned,
  PanelFailed,
  PanelFinished,
  PanelRunning,
  StepDone,
  StepFailed,
  StepNotStarted,
  StepPending,
  StepRunning,
  type RebasePanel,
} from "../generated/rebaseprogress"
import { stubResolveFetch } from "../files/stubResolver.testutil"
import { archiveHref, routePath } from "../hrefs"
import { agentsRoutes } from "../agents/agentsRoutes"
import { archiveRoutes } from "../archive/archiveRoutes"
import { epicsRoutes } from "../epics/epicsRoutes"
import { mockReviewRoutes } from "../mock-review/mockReviewRoutes"
import { shellRoutes } from "../shell/shellRoutes"
import { ticketRoutes } from "../ticket/ticketRoutes"
import { epicRoutes } from "./epicRoutes"
import type { FetchEpicDetail } from "./detail"
import type { FixAgent } from "./fixAgent"
import { renderThemed } from "../ui/render"

const { showToast } = vi.hoisted(() => ({ showToast: vi.fn() }))
vi.mock("../ui/toaster", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../ui/toaster")>()),
  showToast,
}))

afterEach(unmountAll)
afterEach(() => void vi.unstubAllGlobals())

// A second render in one test must not paint the first one's page cache: the cache is not an input.
const cleanup = () => {
  unmountAll()
  sessionStorage.clear()
}

const row = (name: string, over: Partial<EpicListRow> = {}): EpicListRow => ({
  address: `gx:${name}`,
  project: "gx",
  name,
  kind: "loop",
  state: "running",
  done: 0,
  total: 3,
  queued: false,
  queueable: false,
  blockers: [],
  card_kind: "implementation",
  section: "running",
  addresses: [`gx:${name}`],
  ...over,
})

// A loop epic named `<design>-impl` is a Slice of that Design in these fixtures.
const detailOf = (address: string, kind: EpicDetail["kind"]): EpicDetail => ({
  address,
  kind,
  slice_of: kind === "loop" && address.endsWith("-impl") ? address.slice(0, -5) : undefined,
  summary: "",
  done: 0,
  total: 0,
  agent_time: 0,
  cost_total: 0,
  stats: {},
  rows: [],
  queueable: false,
  queued: false,
})

function render(
  path: string,
  epics: EpicListRow[],
  kind: EpicDetail["kind"] = "loop",
  extra: {
    workspaces?: Workspace[]
    sessions?: unknown[]
    detail?: Partial<EpicDetail>
    hang?: boolean
    notFound?: boolean
    fixAgent?: FixAgent
    pending?: PendingRow[]
    onDetailFetch?: () => void
    onEvent?: Connection["onEvent"]
    login?: string
  } = {},
) {
  const state = {
    snapshot: {
      claude_login: extra.login ? { state: extra.login } : undefined,
      workspaces: extra.workspaces,
      sessions: extra.sessions ?? [],
      pending: extra.pending ?? [],
    },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: extra.onEvent ?? (() => () => {}),
    refresh: () => {},
  } as unknown as Connection
  const list: EpicList = { epics, follow_ups: [] }
  // The page joins the card (list fetch) with the detail (detail fetch). The detail resolves only
  // after the list settled, so any text a test waits on from the detail implies the card arrived.
  let listSettled!: () => void
  const listDone = new Promise<void>((resolve) => {
    listSettled = resolve
  })
  const fetchDetail: FetchEpicDetail = extra.hang
    ? () => new Promise(() => {})
    : extra.notFound
      ? async () => ({ kind: "not-found" })
      : async (address) => {
          extra.onDetailFetch?.()
          await listDone
          return {
            kind: "ok",
            detail: { ...detailOf(address, kind), ...extra.detail },
          }
        }
  const router = createMemoryRouter(
    shellRoutes(
      {
        fixAgent: extra.fixAgent,
        followUps: async () => ({}) as never,
        epicList: async () => {
          listSettled()
          return list
        },
        epic: fetchDetail,
        archivedEpic: fetchDetail,
      },
      epicRoutes,
      epicsRoutes,
      archiveRoutes,
      mockReviewRoutes,
      ticketRoutes,
      agentsRoutes,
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

const joined = row("blog-impl", {
  addresses: ["gx:blog-impl", "gx:blog"],
  card_kind: "design",
  slices: ["gx:blog-impl"],
})

test("the epic page title is a plain heading, not a dropdown, and there is no back link", async () => {
  render("/e/gx:blog-impl", [joined, row("other")])
  await screen.findByTestId("stats-line")
  const title = screen.getByRole("heading", { level: 1 })
  expect(screen.queryByRole("link", { name: /^←/ })).toBeNull()
  expect(within(title).queryByRole("button")).toBeNull()
})

test("the page container itself carries the page mock-part marker", async () => {
  render("/e/gx:blog-impl", [joined])
  await screen.findByTestId("stats-line")
  const marked = document.querySelector('[data-mock-part="page"]')
  expect(marked?.hasAttribute("data-page-container")).toBe(true)
})

test("the header shows Milestone N of the Initiative when the detail has it, and nothing otherwise", async () => {
  render("/e/gx:blog-impl", [joined], "loop", {
    detail: { milestone: 3, initiative: "Launch", initiative_address: "gx:launch" },
  })
  const line = await screen.findByTestId("back-link")
  expect(line.textContent).toBe("Milestone 3 of Launch")
  expect(within(line).getByRole("link").getAttribute("href")).toBe("#/initiatives/gx:launch")
})

test("a header whose epic has no resolved link shows no back-link line", async () => {
  render("/e/gx:blog-impl", [joined])
  await screen.findByTestId("stats-line")
  expect(screen.queryByTestId("back-link")).toBeNull()
})

test("a Design's epic page has an Open implementation epic button that goes to the -impl page", async () => {
  render("/e/gx:blog", [joined], "map")
  fireEvent.click(await screen.findByRole("button", { name: "Open implementation epic" }))
  expect(await screen.findByRole("heading", { level: 1, name: /blog-impl/ })).toBeTruthy()
})

const retroAddress = "gx:one-offs/07"
const retroButton = (name: string) => screen.findByRole<HTMLButtonElement>("button", { name })

test.each([
  ["queued", "queued"],
  ["running", "running"],
  ["needs-you", "needs you"],
  ["done", "done"],
] as const)("a %s Retro's button opens its ticket page", async (state, words) => {
  const router = render("/e/gx:blog-impl", [joined], "loop", {
    detail: { retro: { state, address: retroAddress } },
  })
  const button = await retroButton(`Retro: ${words}`)
  const partner = await retroButton("Open design")
  expect(button.compareDocumentPosition(partner)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
  fireEvent.click(button)
  expect(router.state.location.pathname).toBe(`/t/${retroAddress}`)
})

test("a skipped Retro's button is disabled, also with no partner epic", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: { retro: { state: "skipped" } } })
  expect((await retroButton("Retro: skipped")).disabled).toBe(true)
})

test("an epic with no Retro shows no Retro button", async () => {
  render("/e/gx:blog-impl", [joined])
  await retroButton("Open design")
  expect(screen.queryByRole("button", { name: /retro/i })).toBeNull()
})

test("an archived map shows its Design and implementation retros before the -impl button", async () => {
  render("/archive/gx:blog", [], "map", {
    detail: {
      slices: [
        { address: "gx:blog-impl", exists: true, archived: false, retro: { state: "skipped" } },
      ],
      retro: { state: "done", address: retroAddress },
    },
  })
  const design = await retroButton("Design retro: done")
  const impl = await retroButton("Implementation retro: skipped")
  const partner = await retroButton("Open implementation epic")
  expect(design.compareDocumentPosition(impl)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
  expect(impl.compareDocumentPosition(partner)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
})

test("an archived map with no implementation epic shows only the Design retro", async () => {
  render("/archive/gx:blog", [], "map", {
    detail: { retro: { state: "done", address: retroAddress } },
  })
  await retroButton("Design retro: done")
  expect(screen.queryByRole("button", { name: /^Implementation retro/ })).toBeNull()
})

test("another archived epic shows its Retro", async () => {
  render("/archive/gx:blog-impl", [], "loop", {
    detail: { retro: { state: "needs-you", address: retroAddress } },
  })
  await retroButton("Retro: needs you")
})

test("a one-off ticket event of the same project relabels the Retro button", async () => {
  // The page has more than one subscriber, so the fake keeps them all.
  const listeners = new Set<Parameters<Connection["onEvent"]>[0]>()
  const emit: Parameters<Connection["onEvent"]>[0] = (...event) => {
    for (const listener of listeners) listener(...event)
  }
  const detail: Partial<EpicDetail> = { retro: { state: "queued", address: retroAddress } }
  const onDetailFetch = vi.fn()
  render("/e/gx:blog-impl", [], "loop", {
    detail,
    onDetailFetch,
    onEvent: (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
  })
  await retroButton("Retro: queued")
  detail.retro = { state: "running", address: retroAddress }
  const fetches = onDetailFetch.mock.calls.length
  act(() => emit("other:one-offs/07", "ticket-changed", {}))
  act(() => emit(retroAddress, "queue-changed", {}))
  expect(onDetailFetch).toHaveBeenCalledTimes(fetches)
  act(() => emit(retroAddress, "ticket-changed", {}))
  await retroButton("Retro: running")
})

test("an -impl epic page has an Open design button that goes back to the Design", async () => {
  render("/e/gx:blog-impl", [joined])
  fireEvent.click(await screen.findByRole("button", { name: "Open design" }))
  expect(await screen.findByRole("heading", { level: 1, name: /^blog$/ })).toBeTruthy()
})

const viewDiffHref = async () =>
  (await screen.findByRole("link", { name: "View diff" })).getAttribute("href")

test("an unmerged epic with commits ahead links View diff with the response's base and branch", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: { shows_view_diff: true, diff_base: "gx/other", diff_tip: "ralph-loop/blog-impl" },
  })
  expect(await viewDiffHref()).toBe(
    "#/diff?project=gx&base=gx%2Fother&tip=ralph-loop%2Fblog-impl&epic=gx%3Ablog-impl",
  )
})

test("an epic whose boolean is false shows no View diff", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: { diff_base: "main", diff_tip: "b" } })
  await screen.findByTestId("stats-line")
  expect(screen.queryByRole("link", { name: "View diff" })).toBeNull()
})

test("a merged epic's link holds the stamped SHAs", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: { shows_view_diff: true, diff_base: "aaa111", diff_tip: "bbb222" },
  })
  expect(await viewDiffHref()).toBe("#/diff?project=gx&base=aaa111&tip=bbb222&epic=gx%3Ablog-impl")
})

test("a merged epic with no recorded range links with empty refs and the epic", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: { shows_view_diff: true } })
  expect(await viewDiffHref()).toBe("#/diff?project=gx&epic=gx%3Ablog-impl")
})

const laterSlice: Partial<EpicDetail> = {
  slice_of: "gx:big",
  map: { address: "gx:big", archived: false },
  slice_place: {
    number: 3,
    of: 4,
    prev: { address: "gx:big-impl-2", archived: true },
    next: { address: "gx:big-impl-4", archived: false },
  },
}
// The card's first address is another Slice, so "the other epic of the card" is not the Design.
const splitCard = row("big-impl-2", {
  addresses: ["gx:big-impl-2", "gx:big-impl-3", "gx:big"],
  card_kind: "design",
})

test.each([
  ["a live Design", false, "/e/gx:big"],
  ["an archived Design", true, "/archive/gx:big"],
])("Open design on a later Slice opens %s", async (_n, archived, path) => {
  const router = render("/e/gx:big-impl-3", [splitCard], "loop", {
    detail: { ...laterSlice, map: { address: "gx:big", archived } },
  })
  fireEvent.click(await screen.findByRole("button", { name: "Open design" }))
  expect(router.state.location.pathname).toBe(path)
})

test("a Slice page with no joined card has Open design", async () => {
  const router = render("/e/gx:big-impl-3", [], "loop", { detail: laterSlice })
  fireEvent.click(await screen.findByRole("button", { name: "Open design" }))
  expect(router.state.location.pathname).toBe("/e/gx:big")
})

const sliceLinks = async () =>
  within(await screen.findByTestId("slice-line"))
    .getAllByRole("link")
    .map((a) => a.getAttribute("href"))

test.each([
  ["a middle Slice", {}, ["#/d/gx:big", "#/archive/gx:big-impl-2", "#/e/gx:big-impl-4"]],
  [
    "a Slice with no neighbours, of an archived Design",
    {
      map: { address: "gx:big", archived: true },
      slice_place: { number: 1, of: 2 },
    },
    ["#/archive/gx:big"],
  ],
] as [string, Partial<EpicDetail>, string[]][])(
  "the Slice line of %s links what exists",
  async (_n, over, hrefs) => {
    render("/e/gx:big-impl-3", [], "loop", { detail: { ...laterSlice, ...over } })
    expect(await sliceLinks()).toEqual(hrefs)
  },
)

test("a one-Slice Design's Slice page has no Slice line", async () => {
  render("/e/gx:blog-impl", [joined])
  await screen.findByTestId("stats-line")
  expect(screen.queryByTestId("slice-line")).toBeNull()
})

test("an -impl epic with no Design shows no partner button", async () => {
  render("/e/gx:solo-impl", [row("solo-impl")], "loop", { detail: { slice_of: undefined } })
  await screen.findByTestId("stats-line")
  expect(screen.queryByRole("button", { name: /Open (design|implementation epic)/ })).toBeNull()
})

const statsOf = async () => (await screen.findByTestId("stats-line")).textContent
const loop = (over: Partial<EpicDetail>) => ({
  detail: { total: 3, wall_clock: 125, cost_total: 1.5, agent_time: 300, ...over },
})

test.each([
  [
    "a waiting epic with no queue item",
    { state: "waiting" },
    "Not queued · took 2m · $1.50 · 5m agent time",
  ],
  [
    "a waiting queued epic",
    { state: "waiting", queued: true },
    "Waiting for a slot · took 2m · $1.50 · 5m agent time",
  ],
  ["a running epic", { state: "running" }, "Running · 2m · $1.50 · 5m agent time"],
  ["a finished epic", { state: "finished" }, "Merged · took 2m · $1.50 · 5m agent time"],
  ["a draft -impl epic", { state: "waiting", draft: true }, "Publishing tickets"],
  [
    "an epic that never started",
    { state: "waiting", queued: true, wall_clock: undefined },
    "Waiting for a slot · $1.50 · 5m agent time",
  ],
] as [string, Partial<EpicDetail>, string][])("the stats line of %s", async (_n, over, text) => {
  render("/e/gx:blog-impl", [], "loop", loop(over))
  expect(await statsOf()).toBe(text)
})

test("the stats line has no segmented bar or done count", async () => {
  render("/e/gx:blog-impl", [], "loop", loop({ state: "running", done: 1 }))
  await statsOf()
  expect(screen.queryByText(/of \d+ done/)).toBeNull()
  expect(screen.queryByLabelText("Epic progress")).toBeNull()
})

const closedRow = (elapsed: number) => ({
  address: "gx:blog/01",
  title: "t",
  rendered_status: "done",
  elapsed,
})
const claimedRow = (secondsAgo: number) => ({
  address: "gx:blog/02",
  title: "t",
  rendered_status: "claimed",
  claimed_at: new Date(Date.now() - secondsAgo * 1000).toISOString(),
})

test("a Design's stats line shows the step label, the design time and the cost", async () => {
  render("/e/gx:blog", [designCard], "map", {
    detail: { steps: steps("spec"), rows: [closedRow(120)], stats: { cost: 2.5 } },
  })
  expect(await statsOf()).toBe("spec · 2m · $2.50")
})

test("a Design's stats line leaves out the time and cost when unknown, and shows the Done label when done", async () => {
  render("/e/gx:blog", [designCard], "map", { detail: { steps: steps("done", ["done"]) } })
  expect(await statsOf()).toBe("done")
})

test("a sub-minute done row counts in the design time sum", async () => {
  render("/e/gx:blog", [designCard], "map", {
    detail: {
      steps: steps("spec"),
      rows: [closedRow(30), { ...closedRow(30), address: "gx:blog/03" }],
    },
  })
  expect(await statsOf()).toBe("spec · 1m")
})

test("a claimed row adds its time so far only while the Design has a live session", async () => {
  const detail = { steps: steps("spec"), rows: [closedRow(60), claimedRow(600)] }
  render("/e/gx:blog", [designCard], "map", { detail, sessions: [session("working")] })
  expect(await statsOf()).toBe("spec · 11m")
  cleanup()
  render("/e/gx:blog", [designCard], "map", { detail, sessions: [session("exited")] })
  expect(await statsOf()).toBe("spec · 1m")
  cleanup()
  render("/e/gx:blog", [designCard], "map", {
    detail: { steps: steps("spec"), rows: [claimedRow(600)] },
  })
  expect(await statsOf()).toBe("spec")
})

const blocker = (name: string) => ({ address: `gx:${name}`, name, state: "running" as const })

test.each([
  ["one blocker", [blocker("a")], "Waiting on a · took 2m · $1.50 · 5m agent time"],
  [
    "two blockers",
    [blocker("a"), blocker("b")],
    "Waiting on a and 1 more · took 2m · $1.50 · 5m agent time",
  ],
] as const)("the stats line of an epic waiting on %s", async (_n, blockers, text) => {
  render("/e/gx:blog", [], "loop", {
    ...loop({ state: "waiting-on-epic", blockers: [...blockers] }),
  })
  expect(await statsOf()).toBe(text)
})

test("the Waiting words are muted, not the Needs you amber, and draw no pill", async () => {
  const words = async (state: EpicDetail["state"]) => {
    render("/e/gx:blog", [], "loop", loop({ state, blockers: [blocker("a")] }))
    const line = await screen.findByTestId("stats-line")
    const color = getComputedStyle(line.querySelector("span") as HTMLElement).color
    expect(within(line).queryByRole("status")).toBeNull()
    cleanup()
    return color
  }
  const waitingOnEpic = await words("waiting-on-epic")
  expect(waitingOnEpic).not.toBe("")
  expect(waitingOnEpic).not.toBe(await words("awaiting-merge"))
})

test("a ticket row of a Waiting epic says after NN and never an epic name", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: {
      state: "waiting-on-epic",
      blockers: [blocker("other-epic")],
      total: 1,
      rows: [tk("02", { rendered_status: "blocked", blockers: ["01"] })] as EpicDetail["rows"],
    },
  })
  const text = (await cardOf("02")).textContent
  expect(text).toContain("after 01")
  expect(text).not.toContain("other-epic")
})

const live = (rows: object[], kind: EpicDetail["kind"] = "loop", fixAgent?: FixAgent) =>
  render("/e/gx:blog-impl", [], kind, {
    fixAgent,
    detail: { total: rows.length, rows: rows as EpicDetail["rows"] },
  })
const cardOf = async (id: string) =>
  (await screen.findByText(id)).closest("[data-indent]") as HTMLElement
const tk = (id: string, over: object = {}) => ({
  address: `gx:blog/${id}`,
  title: `title ${id}`,
  rendered_status: "open",
  ...over,
})

test("a blocked row with no blockers shows blocked and no after note", async () => {
  live([tk("02", { rendered_status: "blocked" })])
  const text = (await cardOf("02")).textContent
  expect(text).toContain("blocked")
  expect(text).not.toContain("after")
})

test("a live ticket is one link to its page with id, title and meta; paused rows have no Open link", async () => {
  live([
    tk("01"),
    tk("02", { rendered_status: "blocked", blockers: ["01"] }),
    tk("03", { rendered_status: "paused", reason: "needs a person" }),
  ])
  const card = await cardOf("01")
  const links = within(card).getAllByRole("link")
  expect(links).toHaveLength(1)
  expect(links[0].getAttribute("href")).toBe("#/t/gx:blog/01")
  expect(links[0].textContent).toContain("title 01")
  expect(links[0].textContent).toContain("ready")
  expect((await cardOf("02")).textContent).toContain("after 01")
  expect((await cardOf("03")).textContent).toContain("paused · needs a person")
  expect(screen.queryByText("Open →")).toBeNull()
})

// Replaces the epic-row half of e2e flow 148 (Long-running badge).
test("a ticket row carries the Long-running badge only when the server marked it", async () => {
  live([tk("01", { long_ticket_turns: 120, long_ticket_threshold: 100 }), tk("02")])
  expect(
    within(await cardOf("01"))
      .getByText("Long-running")
      .getAttribute("title"),
  ).toBe("120 assistant turns (threshold 100)")
  expect(within(await cardOf("02")).queryByText("Long-running")).toBeNull()
})

const pend = (n: string, verdict: string, reason?: string): PendingRow => ({
  address: `gx:blog/${n}`,
  agent: "",
  verdict,
  reason,
})
const liveWith = (pending: PendingRow[], rows: object[]) =>
  render("/e/gx:blog-impl", [], "loop", {
    pending,
    detail: { total: rows.length, rows: rows as EpicDetail["rows"] },
  })

test("a queued ticket's row shows its verdict and reason, and the other rows show none", async () => {
  liveWith([pend("01", "disk low", "/tmp has 5G free")], [tk("01"), tk("02")])
  const card = await cardOf("01")
  expect(within(card).getByText("disk low: /tmp has 5G free")).toBeTruthy()
  expect(card.querySelector("[data-meta]")?.textContent).not.toContain("disk low")
  expect((await cardOf("02")).querySelector("[data-verdict]")).toBeNull()
})

test("loop rows show harness chips and queue notes; done rows and map rows show none", async () => {
  live([
    tk("01", { harness_note: "follows default" }),
    tk("02", { harness: "codex", harness_note: "pinned" }),
    tk("03", { harness: "claude", harness_note: "keeps Claude (ran before)" }),
    tk("04", {
      rendered_status: "claimed",
      harness: "claude",
      tier: "worker",
      model: "claude-sonnet-5-5",
      effort: "medium",
    }),
    tk("06", { rendered_status: "claimed", harness: "claude", tier: "worker" }),
    tk("05", { rendered_status: "done", harness: "codex", harness_note: "pinned" }),
  ])
  const chips = async (id: string) => (await cardOf(id)).querySelector("[data-chips]")?.textContent
  expect(await chips("01")).toBeUndefined()
  expect(await chips("02")).toBe("Codexpinned")
  expect(await chips("03")).toBe("Claudekeeps Claude (ran before)")
  expect(await chips("04")).toBe("Claude Sonnet 5.5 · Worker · medium")
  expect(await chips("06")).toBe("Claude CLI default · Worker")
  expect(await chips("05")).toBeUndefined()
  expect((await cardOf("04")).querySelector("[data-chips] i")).not.toBeNull()
  cleanup()
  live([tk("01")], "map")
  expect((await cardOf("01")).querySelector("[data-chips]")).toBeNull()
})

test("a claimed row shows no verdict line", async () => {
  liveWith([pend("01", "claimed")], [tk("01")])
  expect((await cardOf("01")).querySelector("[data-verdict]")).toBeNull()
})

test("a claimed row shows 'holder unreachable, retrying' only while the state is on", async () => {
  live([
    tk("01", { rendered_status: "claimed", holder_unreachable: true }),
    tk("02", { rendered_status: "claimed" }),
  ])
  expect((await cardOf("01")).querySelector("[data-verdict]")?.textContent).toBe(
    "holder unreachable, retrying",
  )
  expect((await cardOf("02")).querySelector("[data-verdict]")).toBeNull()
})

test("a fork's card is indented and the running card has the spinning dot", async () => {
  live([
    tk("01", { rendered_status: "claimed", claimed_at: new Date().toISOString() }),
    tk("02", { parent: "gx:blog/01" }),
  ])
  expect((await cardOf("02")).getAttribute("data-indent")).toBe("1")
  expect(within(await cardOf("01")).getByRole("img", { name: "Running" })).toBeTruthy()
})

// The svgs fill the mark box, so they must not shrink as flex items.
test("the spinner is a 14px svg and the done check a 16px svg that do not shrink", async () => {
  live([
    tk("01", { rendered_status: "claimed", claimed_at: new Date().toISOString() }),
    doneTk("02"),
  ])
  const svgOf = async (id: string, name: string) =>
    within(await cardOf(id)).getByRole("img", { name }) as unknown as SVGElement
  for (const [svg, size] of [
    [await svgOf("01", "Running"), "14px"],
    [await svgOf("02", "Done"), "16px"],
  ] as const) {
    const style = getComputedStyle(svg)
    expect([style.width, style.height, style.flexShrink]).toEqual([size, size, "0"])
  }
})

// jsdom has no layout, so the title's x is the sum of the widths and gaps before it.
const px = (v: string) => parseFloat(v) || 0
const titleLeft = (card: HTMLElement) => {
  const mark = card.querySelector("[data-mark]") as HTMLElement
  const id = mark.nextElementSibling as HTMLElement
  const gap = px(getComputedStyle(mark.parentElement!).gap)
  return px(getComputedStyle(mark).width) + gap + px(getComputedStyle(id).width) + gap
}
const alignedRows = () => [
  tk("01", { rendered_status: "claimed", claimed_at: new Date().toISOString() }),
  tk("02", { rendered_status: "needs-answer", needs_answer: true, question: "Which db?" }),
  doneTk("03"),
]

test.each([
  ["wide", 88],
  ["phone", 80],
])("the title starts where the second row does (%s)", async (width, left) => {
  if (width === "phone")
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }))
  try {
    live(alignedRows())
    for (const id of ["01", "02", "03"]) expect(titleLeft(await cardOf(id))).toBe(left)
    const note = (await cardOf("02")).querySelector("[data-note-row]") as HTMLElement
    expect(px(getComputedStyle(note).paddingLeft)).toBe(left)
  } finally {
    vi.unstubAllGlobals()
  }
})

test("live, done and cancelled card titles are all 16px", async () => {
  live([tk("03"), doneTk("01"), doneTk("02", { rendered_status: "cancelled" })])
  const live3 = (await cardOf("03")).querySelector("[data-title]") as HTMLElement
  expect(getComputedStyle(live3).fontSize).toBe("16px")
  for (const id of ["01", "02"]) {
    const title = (await cardOf(id)).querySelector("[data-title]") as HTMLElement
    expect(getComputedStyle(title).fontSize).toBe("16px")
  }
})

test("card titles wrap instead of ending in an ellipsis", async () => {
  live([doneTk("01")])
  const title = (await cardOf("01")).querySelector("[data-title]") as HTMLElement
  const style = getComputedStyle(title)
  expect(style.whiteSpace).not.toBe("nowrap")
  expect(style.textOverflow).not.toBe("ellipsis")
})

test.each([
  ["phone", true],
  ["wide", false],
])("a done card with no meta has a second line only on a phone (%s)", async (width, second) => {
  if (width === "phone")
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }))
  try {
    live([doneTk("01", { elapsed: undefined, cost: undefined })])
    const card = await cardOf("01")
    expect(card.textContent?.replace(" ", "")).toBe("01title 01")
    expect(card.querySelector("[data-meta]") !== null).toBe(second)
  } finally {
    vi.unstubAllGlobals()
  }
})

test("running, needs-answer and needs-repair cards use the mock meta wording", async () => {
  // Only Date is faked: findByText keeps its real timers, and the card's elapsed
  // seconds cannot drift from claimed_at however loaded the machine is.
  const now = new Date("2026-01-01T12:00:00Z")
  vi.useFakeTimers({ toFake: ["Date"], now })
  try {
    live([
      tk("01", { rendered_status: "claimed", claimed_at: now.toISOString(), cost: 0.4 }),
      tk("02", {
        rendered_status: "needs-answer",
        needs_answer: true,
        question: "Which db?",
        cost: 1,
      }),
      tk("03", { rendered_status: "needs-repair", reason: "Run failed" }),
    ])
    expect((await cardOf("01")).textContent).toContain("running · 0s · $0.40")
    expect((await cardOf("02")).textContent).toContain("needs answer")
    expect((await cardOf("02")).textContent).not.toContain("needs-answer")
    expect((await cardOf("03")).textContent).toContain("needs-repair · Run failed")
  } finally {
    vi.useRealTimers()
  }
})

test("a needs-you card shows its question and an Answer button to the ticket page", async () => {
  live([tk("01", { rendered_status: "needs-answer", needs_answer: true, question: "Which db?" })])
  const card = await cardOf("01")
  expect(within(card).getByText("Which db?")).toBeTruthy()
  fireEvent.click(within(card).getByRole("button", { name: "Answer" }))
  expect(await screen.findByLabelText("Loading ticket")).toBeTruthy()
})

test("a paused mock review card says so and its button opens the review page", async () => {
  const router = live([
    tk("01", {
      rendered_status: "needs-answer",
      reason: "Mock review",
      review_link: "#/e/gx:blog-impl/mock-review",
    }),
  ])
  const card = await cardOf("01")
  expect(card.querySelector("[data-note-row] [data-hint]")?.textContent).toBe("Mock review")
  fireEvent.click(within(card).getByRole("button", { name: "Review mocks" }))
  expect(router.state.location.pathname).toBe("/e/gx:blog-impl/mock-review")
})

test("a needs-answer card's second row holds the question, then the Answer button", async () => {
  live([tk("01", { rendered_status: "needs-answer", needs_answer: true, question: "Which db?" })])
  const row = (await cardOf("01")).querySelector("[data-note-row]")!
  const items = Array.from(row.children)
  expect(items.map((el) => el.textContent)).toEqual(["Which db?", "Answer"])
  expect(items[1].tagName).toBe("BUTTON")
})

test("a needs-repair card's second row ends with the fix button", async () => {
  live([tk("01", { rendered_status: "needs-repair", reason: "dirty tree" })])
  const row = (await cardOf("01")).querySelector("[data-note-row]")!
  expect(row.lastElementChild?.textContent).toBe("Fix it with an agent")
})

const repairCard = async (login?: string, harness = "claude") => {
  // The default-harness read is the one request of this card that has no injected fetcher.
  vi.stubGlobal("fetch", async () => Response.json({ default: harness, projects: [] }))
  render("/e/gx:blog-impl", [], "loop", {
    login,
    detail: { total: 1, rows: [tk("01", { rendered_status: "needs-repair" })] as never },
  })
  const card = await cardOf("01")
  await act(async () => {})
  return card
}
const fixIt = (card: HTMLElement) =>
  within(card).getByRole("button", { name: "Fix it with an agent" }) as HTMLButtonElement

test.each(BLOCKED_LOGINS)(
  "%s disables Fix it with an agent, with the reason and its fix in the note row",
  async (login, title, fix) => {
    const card = await repairCard(login)
    const row = within(card.querySelector<HTMLElement>("[data-note-row]")!)
    expect(fixIt(card).disabled).toBe(true)
    expect(row.getByText(title)).toBeTruthy()
    expect(row.getByRole("button", { name: fix })).toBeTruthy()
  },
)

test.each(OPEN_LOGINS)("a %s login leaves Fix it with an agent enabled", async (login) => {
  expect(fixIt(await repairCard(login)).disabled).toBe(false)
})

test("a Codex project keeps Fix it with an agent enabled while Claude is logged out", async () => {
  const card = await repairCard("logged-out", "codex")
  await waitFor(() => expect(fixIt(card).disabled).toBe(false))
  expect(within(card).queryByText("Claude is logged out")).toBeNull()
})

test("a needs-repair card is expanded with its status and reason; an error card is one line", async () => {
  live([
    tk("01", { rendered_status: "needs-repair", reason: "dirty tree" }),
    tk("02", { rendered_status: "error" }),
  ])
  const repair = await cardOf("01")
  expect(repair.textContent).toContain("needs-repair · dirty tree")
  expect(within(repair).getByRole("button", { name: "Fix it with an agent" })).toBeTruthy()
  expect(document.body.textContent).not.toContain("Fix it in the TUI")
  const error = await cardOf("02")
  expect(error.getAttribute("data-tone")).toBe("deadlocked")
  expect(error.textContent).toContain("error")
  expect(within(error).getAllByRole("link")).toHaveLength(1)
})

const repairRow = (over: object = {}) =>
  tk("01", { rendered_status: "needs-repair", state: "tok-1", ...over })
const openFixDialog = async () => {
  fireEvent.click(within(await cardOf("01")).getByRole("button", { name: "Fix it with an agent" }))
  return within(await screen.findByRole("dialog"))
}

test("the fix dialog shows the row's fix_prompt, with or without a reason", async () => {
  live([
    repairRow({
      reason: "dirty tree",
      fix_prompt: "/gx-investigate gx:blog/01 is paused for repair: from the server",
    }),
  ])
  const dialog = await openFixDialog()
  expect(
    dialog.getByText("/gx-investigate gx:blog/01 is paused for repair: from the server"),
  ).toBeTruthy()
  expect(dialog.getByRole("button", { name: "Copy" })).toBeTruthy()
  cleanup()
  live([repairRow({ fix_prompt: "/gx-investigate gx:blog/01 is paused for repair" })])
  expect(
    (await openFixDialog()).getByText("/gx-investigate gx:blog/01 is paused for repair"),
  ).toBeTruthy()
})

test("starting the fix agent closes the dialog and opens the agent's page", async () => {
  const calls: unknown[] = []
  const router = live([repairRow()], "loop", async (body) => {
    calls.push(body)
    return { remote_control: false, session: { id: "fix-01" } as SessionInfo }
  })
  const dialog = await openFixDialog()
  fireEvent.click(dialog.getByRole("button", { name: "Start gx agent" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/agents/fix-01"))
  expect(screen.queryByRole("dialog", { name: "Fix it with an agent" })).toBeNull()
  expect(calls).toEqual([{ address: "gx:blog/01", state: "tok-1" }])
})

test("a refused fix agent shows the message and keeps Copy and Start", async () => {
  live([repairRow()], "loop", async () => ({
    remote_control: false,
    refused: true,
    message: "Already investigating",
  }))
  const dialog = await openFixDialog()
  fireEvent.click(dialog.getByRole("button", { name: "Start gx agent" }))
  expect(await dialog.findByText("Already investigating")).toBeTruthy()
  expect(dialog.getByRole("button", { name: "Copy" })).toBeTruthy()
  expect(dialog.getByRole("button", { name: "Start gx agent" })).toBeTruthy()
})

const doneTk = (id: string, over: object = {}) =>
  tk(id, { rendered_status: "done", elapsed: 300, cost: 1.5, ...over })

test("done and open rows render in the given order, with no divider and no Show button", async () => {
  live([doneTk("05"), tk("02"), doneTk("01"), doneTk("04"), doneTk("03")])
  await cardOf("05")
  const cards = [...document.querySelectorAll("[data-indent]")]
  expect(cards.map((c) => c.textContent?.slice(0, 2))).toEqual(["05", "02", "01", "04", "03"])
  const list = document.querySelector('[data-mock-part="list"]')!
  const line = document.querySelector('[data-mock-part="not-started-line"]')
  expect([...list.children]).toEqual([cards[0], line, ...cards.slice(1)])
  expect([...document.querySelectorAll('[data-mock-part="first-row"]')]).toEqual([cards[0]])
  expect(screen.queryByText(/\d+ done/)).toBeNull()
  expect(screen.queryByRole("button", { name: /^Show (\d+ more|fewer)$/ })).toBeNull()
})

const doneRun = (...ids: string[]) => ids.map((id) => doneTk(id))
// Five closed tickets at the top level, then an open one with four closed forks.
const foldable = () => [
  ...doneRun("01", "02", "03", "04", "05"),
  tk("06"),
  ...["06a", "06b", "06c", "06d"].map((id) => doneTk(id, { parent: "gx:blog/06" })),
]
const shownIds = () =>
  [...document.querySelectorAll("[data-indent]")].map((c) => c.textContent?.split("title")[0])
const foldButton = (name: string) => screen.findByRole("button", { name })

test("a fold row reads N more tickets closed and Hide N tickets open, and toggles its rows", async () => {
  live(foldable())
  const fold = await foldButton("3 more tickets")
  expect(fold.getAttribute("type")).toBe("button")
  expect(fold.getAttribute("aria-expanded")).toBe("false")
  expect(shownIds()).toEqual(["01", "05", "06", "06a", "06d"])

  fireEvent.click(fold)
  expect(await foldButton("Hide 3 tickets")).toBe(fold)
  expect(fold.getAttribute("aria-expanded")).toBe("true")
  expect(shownIds()).toEqual(["01", "02", "03", "04", "05", "06", "06a", "06d"])
  expect(fold.previousElementSibling?.textContent).toContain("title 01")

  fireEvent.click(fold)
  expect(fold.textContent).toBe("3 more tickets")
  expect(shownIds()).toEqual(["01", "05", "06", "06a", "06d"])
})

// jsdom does not move focus on Tab and user-event is not a dependency, so this steps the DOM order by hand.
test("Tab from the ticket link above a fold reaches the fold button, and Enter toggles it", async () => {
  live(foldable())
  const fold = await foldButton("3 more tickets")
  const link = fold.previousElementSibling?.querySelector<HTMLElement>("a[href]")
  expect(link).not.toBeNull()
  link!.focus()
  const order = Array.from(document.querySelectorAll<HTMLElement>("a[href], button"))
  expect(order[order.indexOf(link!) + 1]).toBe(fold)
  fold.focus()
  expect(document.activeElement).toBe(fold)

  // A native button turns Enter into a click.
  fireEvent.keyDown(fold, { key: "Enter" })
  fireEvent.click(fold)
  expect(fold.getAttribute("aria-expanded")).toBe("true")
  fireEvent.click(fold)
  expect(fold.getAttribute("aria-expanded")).toBe("false")
})

test.each([
  ["wide", "28px"],
  ["phone", "20px"],
])(
  "fold rows are named by indent and sit at the hidden tickets' indent (%s)",
  async (width, ml) => {
    if (width === "phone")
      vi.stubGlobal("matchMedia", () => ({
        matches: false,
        addEventListener() {},
        removeEventListener() {},
      }))
    try {
      live(foldable())
      const top = await foldButton("3 more tickets")
      const nested = await foldButton("2 more tickets")
      expect(top.getAttribute("data-mock-part")).toBe("fold-row")
      expect(nested.getAttribute("data-mock-part")).toBe("fork-fold-row")
      expect(px(getComputedStyle(top).marginLeft)).toBe(0)
      expect(getComputedStyle(nested).marginLeft).toBe(ml)
      expect(getComputedStyle(top).minHeight).toBe(width === "phone" ? "44px" : "")
    } finally {
      vi.unstubAllGlobals()
    }
  },
)

test("a finished epic shows every card, with no fold row and no Not started line", async () => {
  live([
    ...doneRun("01", "02", "03", "04", "05"),
    doneTk("06", { rendered_status: "cancelled" }),
    ...["06a", "06b", "06c", "06d"].map((id) => doneTk(id, { parent: "gx:blog/06" })),
  ])
  await cardOf("03")
  expect(screen.queryByRole("button", { name: /more tickets/ })).toBeNull()
  expect(document.querySelector('[data-mock-part="not-started-line"]')).toBeNull()
  expect(shownIds()).toEqual(["01", "02", "03", "04", "05", "06", "06a", "06b", "06c", "06d"])
})

test("a live update keeps an open fold open, with the same button", async () => {
  const listeners = new Set<Parameters<Connection["onEvent"]>[0]>()
  const rows = foldable() as EpicDetail["rows"]
  const detail: Partial<EpicDetail> = { total: rows.length, rows }
  render("/e/gx:blog-impl", [], "loop", {
    detail,
    onEvent: (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
  })
  const fold = await foldButton("3 more tickets")
  fireEvent.click(fold)
  detail.rows = [...rows, tk("07") as EpicDetail["rows"][number]]
  act(() => {
    for (const listener of listeners) listener("gx:blog-impl/07", "ticket-changed", {})
  })
  await cardOf("07")
  expect(screen.getByRole("button", { name: "Hide 3 tickets" })).toBe(fold)
  expect(shownIds()).toContain("03")
})

test("a fresh mount starts with every fold closed", async () => {
  live(foldable())
  fireEvent.click(await foldButton("3 more tickets"))
  await foldButton("Hide 3 tickets")
  cleanup()
  live(foldable())
  expect((await foldButton("3 more tickets")).getAttribute("aria-expanded")).toBe("false")
})

const listParts = () =>
  [...document.querySelector('[data-mock-part="list"]')!.children].map((el) =>
    el.getAttribute("data-mock-part") === "not-started-line"
      ? el.textContent
      : el.textContent?.split("title")[0],
  )

test.each(["open", "blocked", "draft"])(
  "the Not started line sits before the first top-level %s row, below an unstarted fork",
  async (status) => {
    live([
      doneTk("01"),
      tk("01a", { parent: "gx:blog/01" }),
      tk("02", { rendered_status: "claimed" }),
      tk("03", { rendered_status: status }),
      tk("04"),
    ])
    await cardOf("03")
    expect(listParts()).toEqual(["01", "01a", "02", "Not started", "03", "04"])
  },
)

test("the Not started line is the first item when no ticket started, and follows a map epic too", async () => {
  live([tk("01"), tk("02", { rendered_status: "blocked" })], "map")
  await cardOf("01")
  expect(listParts()).toEqual(["Not started", "01", "02"])
  expect(document.querySelector('[data-mock-part="first-row"]')?.getAttribute("data-indent")).toBe(
    "0",
  )
})

test("an epic with only done and cancelled top-level rows has no Not started line", async () => {
  live([
    doneTk("01"),
    doneTk("02", { rendered_status: "cancelled" }),
    tk("02a", { parent: "gx:blog/02" }),
  ])
  await cardOf("02a")
  expect(document.querySelector('[data-mock-part="not-started-line"]')).toBeNull()
})

test("a done loop card shows time and cost; a cancelled one reads cancelled", async () => {
  live([doneTk("01"), doneTk("02", { rendered_status: "cancelled" })])
  expect((await cardOf("01")).textContent).toContain("5m · $1.50")
  const cancelled = await cardOf("02")
  expect(cancelled.textContent).toContain("cancelled")
  expect(cancelled.getAttribute("data-tone")).toBe("muted")
})

test("a done Design card shows its time only from a minute up", async () => {
  live([doneTk("01", { elapsed: 59 }), doneTk("02", { elapsed: 120 })], "map")
  expect((await cardOf("01")).textContent).not.toMatch(/\d+[smh]/)
  expect((await cardOf("02")).textContent).toContain("2m")
})

const withStats = (detail: Partial<EpicDetail>, kind: EpicDetail["kind"] = "loop") =>
  render("/e/gx:blog-impl", [], kind, { detail })
const loopStats = {
  lines_added: 1200,
  lines_removed: 300,
  total_tokens: 2_500_000,
  cost: 4.5,
  lead_time: 7200,
  friction: {
    pauses_by_reason: { question: 2, error: 1 },
    run_events: { retry: 3 },
    paused_secs: 600,
    web_share: 0.5,
  },
}

test("More stats is collapsed by default with the loop preview, and opens to every stat row", async () => {
  withStats({ stats: loopStats })
  const card = await screen.findByRole("button", { name: /^More stats/ })
  expect(card.getAttribute("aria-expanded")).toBe("false")
  expect(card.textContent).toContain("+1,200 −300 lines · 2.5M tokens · lead time 2h")
  expect(document.querySelector("[data-stat-row]")).toBeNull()
  fireEvent.click(card)
  expect(card.getAttribute("aria-expanded")).toBe("true")
  const labels = [...document.querySelectorAll("[data-stat-row]")].map((r) =>
    r.getAttribute("data-stat-row"),
  )
  expect(labels).toEqual([
    "Lines",
    "Tokens",
    "Cost",
    "Lead time",
    "Pauses",
    "Run events",
    "Paused time",
    "Pause endings",
  ])
  expect(document.querySelector("[data-stat-row='Lead time']")?.textContent).toContain(
    "created → merged to trunk",
  )
  expect(document.querySelector("[data-stat-row='Pauses']")?.textContent).toContain(
    "question ×2, error ×1",
  )
  expect(document.querySelector("[data-stat-row='Pause endings']")?.textContent).toContain(
    "50% web",
  )
  fireEvent.click(card)
  expect(card.getAttribute("aria-expanded")).toBe("false")
})

test("a Design's More stats preview leaves out lines", async () => {
  render("/e/gx:blog", [designCard], "map", { detail: { steps: steps("spec"), stats: loopStats } })
  expect((await screen.findByRole("button", { name: /^More stats/ })).textContent).toContain(
    "2.5M tokens · lead time 2h",
  )
  expect(screen.queryByText(/lines/)).toBeNull()
})

test("there is no More stats card without stats", async () => {
  withStats({ stats: {} })
  await statsOf()
  expect(screen.queryByRole("button", { name: /More stats/ })).toBeNull()
})

test("a Design's cards show the ticket type then the state", async () => {
  live(
    [
      tk("01", { type: "prototype" }),
      tk("02", { type: "grilling", rendered_status: "blocked", blockers: ["04"] }),
    ],
    "map",
  )
  expect((await cardOf("01")).textContent).toContain("prototype · ready")
  expect((await cardOf("02")).textContent).toContain("grilling · after 04")
})

test("the buttons run partner first and the action last, Merge in the done tone", async () => {
  render("/e/gx:blog-impl", [joined], "loop", { detail: { state: "awaiting-merge" } })
  await screen.findByRole("button", { name: "Open design" })
  const buttons = screen.getAllByRole("button", { name: /^(Open design|Merge)$/ })
  expect(buttons.map((b) => b.textContent)).toEqual(["Open design", "Merge"])
  expect(buttons[1].getAttribute("data-tone")).toBe("done")
})

test.each([
  ["phone", "1"],
  ["wide", ""],
])("the locked Queue wrapper stretches only on a phone (%s)", async (width, grow) => {
  if (width === "phone")
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }))
  try {
    render("/e/gx:blog-impl", [], "loop", { detail: { draft: true } })
    const queue = await screen.findByRole("button", { name: "Queue" })
    const style = getComputedStyle(queue.parentElement as HTMLElement)
    expect(style.display).toBe("flex")
    expect(style.flexGrow).toBe(grow)
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a draft -impl epic has a disabled Queue with its tooltip", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: { draft: true } })
  const queue = (await screen.findByRole("button", { name: "Queue" })) as HTMLButtonElement
  expect(queue.disabled).toBe(true)
  expect(queue.parentElement?.getAttribute("title")).toBe(
    "Queue unlocks once all tickets are published",
  )
  expect(screen.queryByText("Still publishing tickets")).toBeNull()
})

const dirtyTrunk: Partial<EpicDetail> = {
  state: "paused",
  land_block_kind: "dirty-trunk",
  land_block_reason: "Trunk has local changes: a.go, b.go, c.go, d.go, e.go and 2 more",
  land_block_files: ["a.go", "b/c.go", "d.go", "e.go", "f.go", "g.go", "h.go"],
  actions: ["stash-merge", "merge"],
  action_info: {
    "stash-merge": { label: "Stash, merge and restore", tooltip: "Set your changes aside." },
    merge: { label: "Merge again", tooltip: "Merge the ticket's commits again." },
  },
}

test("the merge-block notice shows only while paused with a reason; an epic without one has none", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: { state: "running", land_block_reason: "stale reason" },
  })
  await statsOf()
  expect(screen.queryByTestId("merge-block-notice")).toBeNull()
  expect(screen.queryByText(/stale reason/)).toBeNull()
})

test("a needs-rebase pause reads 'Can't merge: <reason>' with its action buttons inside the notice, none in the bar", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: {
      state: "paused",
      land_block_reason: "needs a rebase",
      actions: ["merge"],
      action_info: { merge: { label: "Merge again", tooltip: "Try again." } },
    },
  })
  const notice = await screen.findByTestId("merge-block-notice")
  expect(notice.textContent).toContain("Can't merge: needs a rebase")
  expect(within(notice).getByRole("button", { name: "Merge again" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Merge" })).toBeNull()
})

test("a merge-conflict pause shows Merge but not Start over, which the epic address cannot run", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: {
      state: "paused",
      land_block_reason: "merge conflict",
      actions: ["merge", "start-over"],
      action_info: {
        merge: { label: "Merge again", tooltip: "Try again." },
        "start-over": { label: "Start over", tooltip: "Discard the work." },
      },
    },
  })
  const notice = await screen.findByTestId("merge-block-notice")
  expect(
    within(notice)
      .getAllByRole("button")
      .map((b) => b.textContent),
  ).toEqual(["Merge again"])
})

test("a merge-block notice with no actions renders no button row", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: { state: "paused", land_block_reason: "needs a rebase", actions: [] },
  })
  const notice = await screen.findByTestId("merge-block-notice")
  expect(within(notice).queryAllByRole("button")).toHaveLength(0)
})

test("a dirty-trunk pause says the short reason, lists every clashing file, then both verbs in order", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: dirtyTrunk })
  const notice = await screen.findByTestId("merge-block-notice")
  expect(notice.textContent).toContain("Can't merge: Trunk has local changes")
  expect(notice.textContent).not.toContain("and 2 more")
  const files = within(notice).getByTestId("merge-block-files")
  expect(Array.from(files.querySelectorAll("li")).map((li) => li.textContent)).toEqual(
    dirtyTrunk.land_block_files!,
  )
  const buttons = within(notice).getAllByRole("button")
  expect(buttons.map((b) => b.textContent)).toEqual(["Stash, merge and restore", "Merge again"])
  expect(buttons[0].getAttribute("title")).toBe("Set your changes aside.")
  expect(buttons[1].getAttribute("title")).toBe("Merge the ticket's commits again.")
})

test("the stash button posts to its route with the state token", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ merged: true }), { status: 200 }))
  vi.stubGlobal("fetch", fetchMock)
  try {
    render("/e/gx:blog-impl", [], "loop", {
      detail: {
        state: "paused",
        land_block_reason: "Trunk has local changes",
        actions: ["stash-merge", "merge"],
      },
    })
    fireEvent.click(await screen.findByRole("button", { name: "Stash, merge and restore" }))
    // The shell's limits tray and follow-ups button also read through this mock.
    const stashCall = () =>
      fetchMock.mock.calls.find(
        ([url]) =>
          url !== "/v1/usage/summary" && url !== "/v1/epics" && url !== "/v1/sessions/focus",
      )
    await waitFor(() => expect(stashCall()).toBeTruthy())
    const [path, init] = stashCall()!
    expect(path).toBe("/v1/epics/stash-merge")
    expect(JSON.parse(init.body)).toEqual({ address: "gx:blog-impl", state: "paused" })
  } finally {
    vi.unstubAllGlobals()
  }
})

test("Merge again on a dirty trunk posts, then the page shows the fresh paused list, not Awaiting merge", async () => {
  const fetchMock = vi.fn().mockImplementation(async () => answer({ merged: false }))
  vi.stubGlobal("fetch", fetchMock)
  const detail: Partial<EpicDetail> = { ...dirtyTrunk, land_block_files: ["same.txt"] }
  const onDetailFetch = vi.fn()
  try {
    render("/e/gx:blog-impl", [], "loop", { detail, onDetailFetch })
    const again = await screen.findByRole("button", { name: "Merge again" })
    // The re-paused merge finds one more clashing file: the refetch must show the new list.
    detail.land_block_files = ["same.txt", "other.txt"]
    fireEvent.click(again)
    const mergeCall = () => fetchMock.mock.calls.find(([url]) => url === "/v1/epics/merge")
    await waitFor(() => expect(mergeCall()).toBeTruthy())
    expect(JSON.parse(mergeCall()![1].body)).toEqual({ address: "gx:blog-impl", state: "paused" })
    await waitFor(() => expect(onDetailFetch.mock.calls.length).toBeGreaterThanOrEqual(2))
    await waitFor(() =>
      expect(
        Array.from(
          screen.getByTestId("merge-block-files").querySelectorAll("li"),
          (li) => li.textContent,
        ),
      ).toEqual(["same.txt", "other.txt"]),
    )
    expect(await statsOf()).toMatch(/^Paused · /)
    expect(screen.queryByText("Awaiting merge")).toBeNull()
  } finally {
    vi.unstubAllGlobals()
  }
})

const ringOf = () => document.querySelector("[data-kind][data-tone]") as HTMLElement
const steps = (current: string, done: string[] = []): EpicDetail["steps"] =>
  ["chart", "spec", "create-tickets", "done"].map((step) => ({
    step,
    label: step,
    state: done.includes(step) ? "done" : step === current ? "current" : "todo",
  }))
const session = (state: string, actionable = "") => ({
  id: "s1",
  design: true,
  ticket: "gx:blog/01",
  status: { state },
  status_changed_at: "2026-01-01T00:00:00Z",
  run_started_at: "2026-01-01T00:00:00Z",
  actionable: actionable ? { reason: actionable } : {},
})
const designCard = row("blog", { card_kind: "design", kind: "map", addresses: ["gx:blog"] })

test.each([
  ["done", { steps: steps("done", ["done"]) }, [], "done", false],
  [
    "a live session with an Actionable",
    { steps: steps("spec") },
    [session("idle", "question")],
    "waiting",
    false,
  ],
  ["the working flag", { steps: steps("spec"), working: true }, [], "running", true],
  [
    "a working session but no working flag",
    { steps: steps("spec") },
    [session("working")],
    "running",
    false,
  ],
  ["an idle live session", { steps: steps("spec") }, [session("idle")], "running", false],
  ["only an Exited session", { steps: steps("spec") }, [session("exited")], "muted", false],
  ["no session", { steps: steps("spec") }, [], "muted", false],
])("a Design page with %s", async (_n, detail, sessions, tone, comet) => {
  render("/e/gx:blog", [designCard], "map", { detail: { ...detail, ring_progress: 40 }, sessions })
  expect(await screen.findByText("40%")).toBeTruthy()
  expect(ringOf().getAttribute("data-kind")).toBe("design")
  expect(ringOf().getAttribute("data-tone")).toBe(tone)
  expect(!!screen.queryByTestId("comet")).toBe(comet)
})

test("a Design in Needs you reads waiting, even past Branch with no joined card for the page", async () => {
  render("/e/gx:blog", [row("blog-impl")], "map", {
    detail: { steps: steps("branch"), design_section: "needs-you" },
  })
  await screen.findByText("0%")
  expect(ringOf().getAttribute("data-tone")).toBe("waiting")
  expect(screen.queryByTestId("comet")).toBeNull()
})

test.each([
  ["running", true, "running", true],
  ["merging", true, "running", true],
  ["writing-pr-text", true, "running", true],
  ["fixing-ci", true, "running", true],
  ["a state the client has no name for", true, "running", true],
  ["finished", false, "done", false],
  ["paused", false, "muted", false],
])(
  "an -impl page whose state is %s, working %s (card shows the Design) uses its own kind and tone",
  async (state, working, tone, comet) => {
    const card = row("blog-impl", {
      card_kind: "design",
      state: "paused",
      addresses: ["gx:blog", "gx:blog-impl"],
    })
    render("/e/gx:blog-impl", [card], "loop", {
      detail: { state: state as EpicDetail["state"], working, done: 2, total: 7 },
    })
    expect(await screen.findByText("2/7")).toBeTruthy()
    expect(ringOf().getAttribute("data-kind")).toBe("implementation")
    expect(ringOf().getAttribute("data-tone")).toBe(tone)
    expect(!!screen.queryByTestId("comet")).toBe(comet)
  },
)

test("an -impl page uses its card's tone and comet when the card is for this page", async () => {
  const card = row("blog-impl", {
    state: "running",
    working: true,
    addresses: ["gx:blog-impl", "gx:blog"],
  })
  render("/e/gx:blog-impl", [card], "loop", { detail: { state: "paused", done: 1, total: 2 } })
  await screen.findByText("1/2")
  expect(ringOf().getAttribute("data-tone")).toBe("running")
  expect(screen.getByTestId("comet")).toBeTruthy()
})

test("a Design page whose card shows the -impl epic uses its own kind", async () => {
  const card = row("blog-impl", {
    card_kind: "implementation",
    addresses: ["gx:blog-impl", "gx:blog"],
  })
  render("/e/gx:blog", [card], "map", { detail: { steps: steps("spec") } })
  await screen.findByText("0%")
  expect(ringOf().getAttribute("data-kind")).toBe("design")
  expect(ringOf().getAttribute("data-tone")).toBe("muted")
})

test("the follow-ups epic keeps its card's badge", async () => {
  render("/e/gx:follow-ups", [
    row("follow-ups", { card_kind: "follow-ups", addresses: ["gx:follow-ups"] }),
  ])
  await screen.findByText("0/0")
  expect(ringOf().getAttribute("data-kind")).toBe("followups")
})

test("an empty epic reads 0/0", async () => {
  render("/e/gx:blog-impl", [])
  expect(await screen.findByText("0/0")).toBeTruthy()
})

const descriptionButton = () => screen.findByRole("button", { name: "Show full description" })

test("the stats line stacks under the title, with the description below it when there is a summary", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: { summary: "A short summary" } })
  const line = await screen.findByTestId("page-header-subtitle")
  expect(within(line).getByTestId("stats-line")).toBeTruthy()
  expect(within(line).getByRole("button", { name: "Show full description" }).textContent).toBe(
    "A short summary",
  )
  expect(screen.queryByTestId("page-header-caret")).toBeNull()
  cleanup()
  render("/e/gx:blog-impl", [], "loop", { detail: { summary: "" } })
  const bare = await screen.findByTestId("page-header-subtitle")
  expect(within(bare).getByTestId("stats-line")).toBeTruthy()
  expect(within(bare).queryByRole("button", { name: "Show full description" })).toBeNull()
})

// Enter and Space are the browser's own click on a native button; the e2e flow presses them for real.
test("a click on the description opens the full text and Escape closes it", async () => {
  const summary = "word ".repeat(200).trim()
  render("/e/gx:blog-impl", [], "loop", { detail: { summary } })
  const button = await descriptionButton()
  expect(button.tagName).toBe("BUTTON")
  fireEvent.click(button)
  const popover = await screen.findByTestId("description-popover")
  expect(popover.textContent).toBe(summary)
  // Zag arms its Escape listener a frame after the lazily mounted content appears, so a first press may be missed.
  await waitFor(() => {
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })
    expect(screen.queryByTestId("description-popover")).toBeNull()
  })
})

test("the popover links a found path in the summary and the truncated trigger stays plain", async () => {
  const { fetchFn, bodies } = stubResolveFetch(["docs/plans/host-files.md"])
  vi.stubGlobal("fetch", fetchFn)
  try {
    const summary = "Plan in docs/plans/host-files.md, not gone/x.md"
    render("/e/gx:blog-impl", [], "loop", { detail: { summary } })
    const button = await descriptionButton()
    expect(button.querySelector("a")).toBeNull()
    fireEvent.click(button)
    const popover = await screen.findByTestId("description-popover")
    await waitFor(() => expect(popover.querySelectorAll("a")).toHaveLength(1))
    expect(popover.querySelector("a")?.textContent).toBe("docs/plans/host-files.md")
    expect(button.querySelector("a")).toBeNull()
    expect(bodies[0].project).toBe("gx")
  } finally {
    vi.unstubAllGlobals()
  }
})

const spaces: Workspace[] = [
  { name: "Default", default: true, members: 1 },
  { name: "Work", members: 1 },
]

test("Copy ID comes from the registry, once, and copies project:name", async () => {
  const writeText = vi.fn(async () => {})
  vi.stubGlobal("navigator", { clipboard: { writeText } })
  try {
    render("/e/gx:blog-impl", [row("blog-impl", { workspace: "Work" })], "loop", {
      workspaces: spaces,
    })
    fireEvent.click(
      await waitFor(
        async () =>
          (await screen.findAllByRole("button", { name: "More actions" })).find(
            (b) => !b.closest("aside"),
          )!,
      ),
    )
    const items = await screen.findAllByRole("menuitem")
    const copies = items.filter((i) => /^Copy/.test(i.textContent ?? ""))
    expect(copies.map((i) => i.textContent)).toEqual(["Copy ID"])
    fireEvent.click(copies[0])
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("gx:blog-impl"))
  } finally {
    vi.unstubAllGlobals()
  }
})
const menuLabels = async () => {
  // The sidebar lists the same epic with its own More actions button; the page's is the one outside it.
  const pageButton = async () =>
    (await screen.findAllByRole("button", { name: "More actions" })).find(
      (b) => !b.closest("aside"),
    )!
  fireEvent.click(await waitFor(pageButton))
  return (await screen.findAllByRole("menuitem")).map((i) => i.textContent)
}

test("a card in a named workspace adds Move, Remove and Hold to the menu", async () => {
  render("/e/gx:blog-impl", [row("blog-impl", { workspace: "Work" })], "loop", {
    workspaces: spaces,
  })
  expect(await menuLabels()).toEqual(["Move to workspace›", "Star", "Hold", "Archive", "Copy ID"])
})

test("a Starred epic shows the title mark with no button role and Unstar; an unstarred one shows neither", async () => {
  render("/e/gx:blog-impl", [row("blog-impl", { workspace: "Work", starred: true })], "loop", {
    workspaces: spaces,
  })
  const mark = await screen.findByTestId("title-star")
  expect(mark.closest("button")).toBeNull()
  expect(await menuLabels()).toContain("Unstar")
  cleanup()
  render("/e/gx:blog-impl", [row("blog-impl", { workspace: "Work" })], "loop", {
    workspaces: spaces,
  })
  await screen.findByRole("heading", { level: 1 })
  expect(screen.queryByTestId("title-star")).toBeNull()
})

test("a Slice page reads the star from its Design's joined card; an unstarred card shows none", async () => {
  const joined = (starred?: boolean) => [
    row("blog", { addresses: ["gx:blog", "gx:blog-impl-slice"], workspace: "Work", starred }),
  ]
  render("/e/gx:blog-impl-slice", joined(true), "loop", { workspaces: spaces })
  await screen.findByTestId("title-star")
  expect(await menuLabels()).toContain("Unstar")
  cleanup()
  render("/e/gx:blog-impl-slice", joined(), "loop", { workspaces: spaces })
  await screen.findByRole("heading", { level: 1 })
  expect(screen.queryByTestId("title-star")).toBeNull()
})

test("an archived epic page shows no mark and no Star", async () => {
  render("/archive/gx:blog-impl", [row("blog-impl", { starred: true })], "loop", {
    detail: { archived_at: "2026-03-05T12:00:00Z" },
  })
  await screen.findByRole("heading", { level: 1 })
  expect(screen.queryByTestId("title-star")).toBeNull()
  expect(await menuLabels()).not.toContain("Unstar")
})

test.each([
  ["/e/gx:blog-impl", false, "#/map/gx:blog"],
  ["/archive/gx:blog-impl", true, "#/archive-map/gx:blog"],
])("View map on %s opens the paired map", async (path, archived, hash) => {
  render(path, [], "loop", {
    detail: {
      map: { address: "gx:blog", archived },
      ...(archived ? { archived_at: "2026-03-05T12:00:00Z" } : {}),
    },
  })
  // The detail has loaded once the menu lists the item.
  await screen.findByRole("heading", { level: 1 })
  expect(await menuLabels()).toContain("View map")
  fireEvent.click(screen.getByRole("menuitem", { name: "View map" }))
  await waitFor(() => expect(location.hash).toBe(hash))
})

test("a held card offers Take off hold", async () => {
  render(
    "/e/gx:blog-impl",
    [row("blog-impl", { workspace: "Default", section: "on-hold" })],
    "loop",
    { workspaces: spaces },
  )
  expect(await menuLabels()).toEqual([
    "Move to workspace›",
    "Star",
    "Take off hold",
    "Archive",
    "Copy ID",
  ])
})

test("a queued epic's Hold is disabled", async () => {
  render(
    "/e/gx:blog-impl",
    [
      row("blog-impl", {
        workspace: "Default",
        queued: true,
        hold_refusal: "Remove it from the queue first",
      }),
    ],
    "loop",
    {
      workspaces: spaces,
    },
  )
  await menuLabels()
  const hold = screen.getByRole("menuitem", { name: /^Hold/ })
  expect(hold.getAttribute("aria-disabled") ?? hold.hasAttribute("data-disabled")).toBeTruthy()
})

test("More actions and the sidebar row offer Rebase on main, greyed with the server's reason", async () => {
  const offer = { reason: "wire reason" }
  render(
    "/e/gx:blog-impl",
    [row("blog-impl", { workspace: "Work", rebase_offer: offer })],
    "loop",
    {
      workspaces: spaces,
      detail: { rebase_offer: offer },
    },
  )
  await screen.findByRole("heading", { level: 1 })
  expect(await menuLabels()).toContain("Rebase on mainwire reason")
  cleanup()
  render("/e/gx:blog-impl", [row("blog-impl", { workspace: "Work", rebase_offer: {} })], "loop", {
    workspaces: spaces,
  })
  const rowButton = async () =>
    (await screen.findAllByRole("button", { name: "More actions" })).find((b) =>
      b.closest("aside"),
    )!
  fireEvent.click(await waitFor(rowButton))
  expect(await screen.findByRole("menuitem", { name: "Rebase on main" })).toBeTruthy()
})

test("a queued epic has Remove from queue and a not queued one has none", async () => {
  render("/e/gx:blog-impl", [row("blog-impl")], "loop", { detail: { queued: true } })
  expect(await screen.findByRole("button", { name: "Remove from queue" })).toBeTruthy()
  cleanup()
  render("/e/gx:blog-impl", [row("blog-impl")], "loop", { detail: { queued: false } })
  await screen.findByRole("link", { name: "Costs" })
  expect(screen.queryByRole("button", { name: "Remove from queue" })).toBeNull()
})

test("a stopping epic says so in the status and a note, with Queue and no Remove from queue", async () => {
  const stopping = [
    { address: "gx:blog-impl/04", number: "04", title: "Add feed" },
    { address: "gx:blog-impl/05", number: "05", title: "Add tags" },
  ]
  render("/e/gx:blog-impl", [row("blog-impl")], "loop", {
    detail: { state: "running", queueable: true, removed: true, stopping },
  })
  const note = await screen.findByTestId("stopping-note")
  expect(note.textContent).toContain("04 Add feed")
  expect(note.textContent).toContain("05 Add tags")
  expect(screen.getByTestId("stats-line").textContent).toContain("Stopping")
  expect(screen.getByRole("button", { name: "Queue" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Remove from queue" })).toBeNull()
  cleanup()
  render("/e/gx:blog-impl", [row("blog-impl")], "loop", {
    detail: { state: "running", stopping: [stopping[0]!] },
  })
  expect((await screen.findByTestId("stopping-note")).textContent).toContain("is still running")
  cleanup()
  render("/e/gx:blog-impl", [row("blog-impl")], "loop", { detail: { state: "running" } })
  await screen.findByRole("link", { name: "Costs" })
  expect(screen.queryByTestId("stopping-note")).toBeNull()
  expect(screen.getByTestId("stats-line").textContent).not.toContain("Stopping")
})

test("the spinner shows before data and an unknown address says not found", async () => {
  render("/e/gx:blog-impl", [], "loop", { hang: true })
  expect(screen.getByLabelText("Loading epic")).toBeTruthy()
  cleanup()
  render("/e/gx:nope", [], "loop", { notFound: true })
  expect(await screen.findByText("Epic not found")).toBeTruthy()
})

function renderArchivedFallback(archivedEpic: FetchEpicDetail) {
  const state = {
    connected: true,
    loadedOnce: true,
    tick: 0,
    snapshot: { sessions: [], pending: [] },
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  const router = createMemoryRouter(
    shellRoutes(
      {
        epic: async () => ({ kind: "not-found" }),
        archivedEpic,
        followUps: async () => ({}) as never,
        epicList: async () => ({ epics: [], follow_ups: [] }),
      },
      epicRoutes,
      archiveRoutes,
    ),
    { initialEntries: ["/e/gx:old"] },
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  return router
}

test("an archived epic's URL ends on its archive page", async () => {
  const router = renderArchivedFallback(async (address) => ({
    kind: "ok",
    detail: detailOf(address, "loop"),
  }))
  await vi.waitFor(() => expect(router.state.location.pathname).toBe("/archive/gx:old"))
  expect(router.state.historyAction).toBe("REPLACE")
})

test("a cached archived detail does not redirect an epic the archive lost", async () => {
  sessionStorage.setItem(
    "gx.page.archived-epic",
    JSON.stringify({ id: "gx:old", value: detailOf("gx:old", "loop") }),
  )
  const router = renderArchivedFallback(async () => ({ kind: "not-found" }))
  expect(await screen.findByText("Epic not found")).toBeTruthy()
  expect(router.state.location.pathname).toBe("/e/gx:old")
  sessionStorage.clear()
})

test("a seeded page cache paints the header before the fetch resolves", async () => {
  sessionStorage.setItem(
    "gx.page.epic",
    JSON.stringify({
      id: "gx:blog-impl",
      value: { ...detailOf("gx:blog-impl", "loop"), done: 2, total: 7 },
    }),
  )
  render("/e/gx:blog-impl", [], "loop", { hang: true })
  expect(await screen.findByText("2/7")).toBeTruthy()
  sessionStorage.clear()
})

const ciFailing: Partial<EpicDetail> = {
  state: "paused",
  pr: { number: 412, url: "https://github.com/o/r/pull/412", state: "draft", chip: "#412 · draft" },
  pr_notice:
    "CI failing: go-test failed 3 times (limit 3 per check). Fix it by hand and push, or press Try again to give the agent 3 more attempts.",
  pr_actions: [
    { kind: "open-pr", label: "Open on GitHub", link: "https://github.com/o/r/pull/412" },
    { kind: "try-again", label: "Try again" },
  ],
  pr_activity: [
    {
      time: "2026-01-02T14:52:00Z",
      kind: "warning",
      text: "Paused: go-test failed 3 times",
      detail: "Limit reached.",
    },
    { time: "2026-01-02T14:41:00Z", kind: "good", text: "Fix pushed", ticket: "gx:blog-impl/11" },
  ],
}

const prCard = () => screen.findByRole("region", { name: "PR activity" })

test("a PR epic shows the card with one PR button and the activity newest first with the fix link", async () => {
  const open = vi.fn()
  vi.stubGlobal("open", open)
  try {
    render("/e/gx:blog-impl", [], "loop", { detail: ciFailing })
    const card = await prCard()
    fireEvent.click(within(card).getByRole("button", { name: "PR #412" }))
    expect(open).toHaveBeenCalledWith(
      "https://github.com/o/r/pull/412",
      "_blank",
      "noopener,noreferrer",
    )
    expect(screen.queryByTestId("pr-chip")).toBeNull()
    expect(screen.queryByRole("button", { name: "Open on GitHub" })).toBeNull()
    expect(card.textContent).not.toMatch(/entries|entry/)
    const items = within(card).getAllByRole("listitem")
    expect(items[0].textContent).toContain("Paused: go-test failed 3 times")
    expect(items[0].textContent).toContain("Limit reached.")
    expect(items[1].textContent).toContain("Fix pushed")
    expect(within(items[1]).getByRole("link", { name: "ticket 11" }).getAttribute("href")).toBe(
      "#/t/gx:blog-impl/11",
    )
  } finally {
    vi.unstubAllGlobals()
  }
})

const openPr = {
  number: 412,
  url: "https://github.com/o/r/pull/412",
  state: "draft",
  chip: "#412 · draft",
} as const

test("a PR with no entries says gx is watching it", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: { state: "running", pr: openPr } })
  const card = await prCard()
  expect(card.textContent).toContain("Nothing yet. gx is watching the PR.")
  expect(within(card).queryByRole("list")).toBeNull()
})

test.each<[string, Partial<EpicDetail>]>([
  ["merged", { pr: { ...openPr, state: "merged" } }],
  ["under merge delivery", { state: "awaiting-merge", pr: openPr }],
])("a PR that is %s keeps the card and its button", async (_name, detail) => {
  render("/e/gx:blog-impl", [], "loop", { detail })
  expect(within(await prCard()).getByRole("button", { name: "PR #412" })).toBeTruthy()
})

test("the action row of a PR epic keeps its buttons, with Mark as merged outlined", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: {
      state: "running",
      shows_view_diff: true,
      pr: openPr,
      pr_actions: [{ kind: "mark-merged", label: "Mark as merged" }],
    },
  })
  const mark = await screen.findByRole("button", { name: "Mark as merged" })
  expect(mark.getAttribute("data-emphasis")).toBe("secondary")
  expect(screen.getByRole("button", { name: "Open design" })).toBeTruthy()
  expect(screen.getByRole("link", { name: "View diff" })).toBeTruthy()
  expect(screen.getByRole("link", { name: "Costs" })).toBeTruthy()
})

test("on a phone the card buttons wrap under the title at 44px", async () => {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }))
  try {
    render("/e/gx:blog-impl", [], "loop", { detail: ciFailing })
    const card = within(await prCard())
    const prButton = card.getByRole("button", { name: "PR #412" })
    const tryAgain = card.getByRole("button", { name: "Try again" })
    expect(getComputedStyle(prButton).height).toBe("44px")
    expect(getComputedStyle(tryAgain).height).toBe("44px")
    expect(getComputedStyle(prButton.parentElement!).flexBasis).toBe("100%")
    expect(prButton.parentElement!.contains(tryAgain)).toBe(true)
  } finally {
    vi.unstubAllGlobals()
  }
})

const follows = (first: Element, then: Element) =>
  Boolean(first.compareDocumentPosition(then) & Node.DOCUMENT_POSITION_FOLLOWING)

test("a ci-failing epic with a PR holds Try again and the notice in the card only", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: ciFailing })
  const card = within(await prCard())
  const tryAgain = card.getByRole("button", { name: "Try again" })
  const prButton = card.getByRole("button", { name: "PR #412" })
  const notice = card.getByRole("region", { name: "Paused" })
  expect(notice.textContent).toContain("CI failing: go-test failed 3 times")
  expect(follows(tryAgain, prButton)).toBe(true)
  expect(follows(prButton, notice)).toBe(true)
  expect(follows(notice, card.getAllByRole("listitem")[0])).toBe(true)
  expect(screen.getAllByRole("button", { name: "Try again" })).toEqual([tryAgain])
  expect(screen.getAllByTestId("pr-notice")).toEqual([notice])
  expect(tryAgain.getAttribute("data-mock-part")).toBe("try-again")
  expect(getComputedStyle(notice).marginTop).toBe("14px")
})

test("the card's Try again posts the epic address", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ merged: true }), { status: 200 }))
  vi.stubGlobal("fetch", fetchMock)
  try {
    render("/e/gx:blog-impl", [], "loop", { detail: ciFailing })
    fireEvent.click(within(await prCard()).getByRole("button", { name: "Try again" }))
    const call = () => fetchMock.mock.calls.find(([url]) => url === "/v1/epics/try-again")
    await waitFor(() => expect(call()).toBeTruthy())
    expect(JSON.parse(call()![1].body)).toEqual({ address: "gx:blog-impl", state: "paused" })
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a PR text failure shows its notice the same way", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: {
      state: "paused",
      pr_notice: "PR text failed: the agent could not write it.",
      pr_actions: [{ kind: "try-again", label: "Try again" }],
    },
  })
  const notice = await screen.findByRole("region", { name: "Paused" })
  expect(notice.textContent).toContain("PR text failed")
  expect(screen.getAllByRole("button", { name: "Try again" })).toEqual([
    within(notice).getByRole("button", { name: "Try again" }),
  ])
  expect(screen.queryByRole("region", { name: "PR activity" })).toBeNull()
})

test("a removed finished epic under pr Delivery has Create PR and no Queue", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: {
      state: "awaiting-pr",
      removed: true,
      queueable: false,
      status_words: "Not queued · ready for a PR",
      pr_actions: [{ kind: "create-pr", label: "Create PR" }],
    },
  })
  expect(await screen.findByRole("button", { name: "Create PR" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Queue" })).toBeNull()
  expect(await statsOf()).toMatch(/^Not queued · ready for a PR/)
})

test("the status words of a removed finished epic differ from a never removed one", async () => {
  const words = async (removed: boolean) => {
    const status_words = removed ? "Not queued · ready to merge" : "Ready to merge"
    render("/e/gx:blog-impl", [], "loop", {
      detail: { state: "awaiting-merge", removed, status_words },
    })
    const text = (await statsOf()) ?? ""
    cleanup()
    return text
  }
  const removed = await words(true)
  const never = await words(false)
  expect(removed).toMatch(/^Not queued/)
  expect(never).not.toMatch(/^Not queued/)
})

test("with no PR yet the header shows Create PR and the failure reason", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: {
      state: "awaiting-pr",
      pr_actions: [{ kind: "create-pr", label: "Create PR" }],
      pr_reason: "gh is not signed in",
    },
  })
  expect(await screen.findByRole("button", { name: "Create PR" })).toBeTruthy()
  expect(screen.getByTestId("pr-reason").textContent).toBe("gh is not signed in")
  expect(screen.queryByRole("region", { name: "PR activity" })).toBeNull()
})

const TEXT_DIM_LINE = "gx opens the draft PR when the text is ready."

test.each([
  ["writing-pr-text", "Waiting to write PR text", false, TEXT_DIM_LINE],
  ["writing-pr-text", "Writing PR text", true, TEXT_DIM_LINE],
  ["opening-pr", "Opening PR", true, "gx is pushing the branch and opening the draft PR."],
] as const)(
  "a %s epic shows its %s stage line and dim line",
  async (state, words, working, dim) => {
    render("/e/gx:blog-impl", [], "loop", { detail: { state, status_words: words, working } })
    const stage = await screen.findByTestId("pr-stage")
    expect(stage.textContent).toBe(words)
    expect(stage.querySelector(".chakra-spinner") !== null).toBe(working)
    expect(screen.getByTestId("pr-dim-line").textContent).toBe(dim)
    expect(screen.queryByRole("button", { name: "Create PR" })).toBeNull()
    expect(screen.queryByTestId("pr-notice")).toBeNull()
    expect(screen.queryByRole("button", { name: "Stop opening PR" })).toBeNull()
  },
)

const openFailedDetail = (): Partial<EpicDetail> => ({
  state: "opening-pr",
  pr_reason: "push failed: protected branch",
  pr_notice: "push failed: protected branch. gx tries again on its own.",
})

test("a failed open keeps the Opening PR stage and shows the reason as a notice", async () => {
  render("/e/gx:blog-impl", [], "loop", {
    detail: { ...openFailedDetail(), status_words: "Could not open PR" },
  })
  const notice = await screen.findByRole("region", { name: "Could not open PR" })
  expect(notice.textContent).toBe(
    "push failed: protected branch. gx tries again on its own.Stop opening PR",
  )
  const stage = screen.getByTestId("pr-stage")
  expect(stage.textContent).toBe("Opening PR")
  expect(stage.querySelector(".chakra-spinner")).not.toBeNull()
  expect(screen.queryByTestId("pr-dim-line")).toBeNull()
  expect(screen.queryByTestId("pr-reason")).toBeNull()
})

const stopButton = () => screen.findByRole<HTMLButtonElement>("button", { name: "Stop opening PR" })

test("Stop opening PR posts once, reads Stopping while it runs, then focuses Create PR", async () => {
  const detail = openFailedDetail()
  let answer!: (res: Response) => void
  const stopped = new Promise<Response>((resolve) => (answer = resolve))
  const fetchMock = vi.fn(async (url: string, _init?: RequestInit) =>
    url === "/v1/epics/stop-opening-pr" ? stopped : new Response("{}", { status: 200 }),
  )
  vi.stubGlobal("fetch", fetchMock)
  try {
    render("/e/gx:blog-impl", [], "loop", { detail })
    const stop = await stopButton()
    const notice = screen.getByTestId("pr-notice")
    expect(notice.textContent).toBe(
      "push failed: protected branch. gx tries again on its own.Stop opening PR",
    )
    expect(notice.contains(stop)).toBe(true)
    fireEvent.click(stop)
    await waitFor(() => expect(stop.textContent).toBe("Stopping…"))
    expect(stop.disabled).toBe(true)
    expect(stop.querySelector(".chakra-spinner")).not.toBeNull()
    expect(stop.getAttribute("title")).toBeNull()
    fireEvent.click(stop)
    const posts = fetchMock.mock.calls.filter(([url]) => url === "/v1/epics/stop-opening-pr")
    expect(posts).toHaveLength(1)
    expect(JSON.parse(posts[0][1]!.body as string)).toEqual({
      address: "gx:blog-impl",
      state: "opening-pr",
    })

    Object.assign(detail, {
      state: "awaiting-pr",
      pr_reason: undefined,
      pr_notice: undefined,
      pr_actions: [{ kind: "create-pr", label: "Create PR" }],
    })
    answer(new Response("{}", { status: 200 }))
    const create = await screen.findByRole("button", { name: "Create PR" })
    await waitFor(() => expect(document.activeElement).toBe(create))
    expect(screen.queryByTestId("pr-notice")).toBeNull()
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a refused Stop opening PR shows its text and keeps the notice and button", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify({ refused: true, message: "Not opening." }), { status: 200 }),
    ),
  )
  try {
    render("/e/gx:blog-impl", [], "loop", { detail: openFailedDetail() })
    fireEvent.click(await stopButton())
    await waitFor(() =>
      expect(showToast).toHaveBeenCalledWith(expect.objectContaining({ title: "Not opening." })),
    )
    expect(screen.getByTestId("pr-notice")).toBeTruthy()
    expect((await stopButton()).disabled).toBe(false)
  } finally {
    vi.unstubAllGlobals()
  }
})

test.each([
  ["page", "32px", ""],
  ["phone", "44px", "100%"],
])("the Stop opening PR button on the %s is %s high", async (width, height, stretch) => {
  if (width === "phone")
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }))
  try {
    render("/e/gx:blog-impl", [], "loop", { detail: openFailedDetail() })
    const stop = await stopButton()
    expect(stop.getAttribute("data-mock-part")).toBe("stop-opening-pr")
    expect(getComputedStyle(stop).height).toBe(height)
    expect(getComputedStyle(stop).width).toBe(stretch)
  } finally {
    vi.unstubAllGlobals()
  }
})

test("on a phone View diff and Costs are 44px high and Open design does not stretch", async () => {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }))
  try {
    render("/e/gx:blog-impl", [], "loop", { detail: { shows_view_diff: true } })
    const open = await screen.findByRole("button", { name: "Open design" })
    expect(getComputedStyle(screen.getByRole("link", { name: "View diff" })).height).toBe("44px")
    expect(getComputedStyle(screen.getByRole("link", { name: "Costs" })).height).toBe("44px")
    expect(getComputedStyle(open).flexGrow).toBe("0")
  } finally {
    vi.unstubAllGlobals()
  }
})

test("the epic page shows Mark as merged when the server offers it and posts the mark-merged call", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ merged: true }), { status: 200 }))
  vi.stubGlobal("fetch", fetchMock)
  try {
    render("/e/gx:blog-impl", [], "loop", {
      detail: {
        state: "awaiting-merge",
        pr_actions: [{ kind: "mark-merged", label: "Mark as merged" }],
      },
    })
    const call = () => fetchMock.mock.calls.find(([url]) => url === "/v1/epics/mark-merged")
    fireEvent.click(await screen.findByRole("button", { name: "Mark as merged" }))
    // The footer button asks first; Cancel posts nothing.
    const confirm = await screen.findByRole("alertdialog")
    fireEvent.click(within(confirm).getByRole("button", { name: /^Cancel/ }))
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
    expect(call()).toBeUndefined()
    fireEvent.click(screen.getByRole("button", { name: "Mark as merged" }))
    const again = await screen.findByRole("alertdialog")
    fireEvent.click(within(again).getByRole("button", { name: /^Mark as merged/ }))
    await waitFor(() => expect(call()).toBeTruthy())
    expect(JSON.parse(call()![1].body)).toEqual({
      address: "gx:blog-impl",
      state: "awaiting-merge",
    })
  } finally {
    vi.unstubAllGlobals()
  }
})

test("the menu's Mark as merged confirms before it posts", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValue(new Response(JSON.stringify({ merged: true }), { status: 200 }))
  vi.stubGlobal("fetch", fetchMock)
  try {
    render("/e/gx:blog-impl", [], "loop", {
      detail: {
        state: "awaiting-merge",
        pr_actions: [{ kind: "mark-merged", label: "Mark as merged" }],
      },
    })
    const call = () => fetchMock.mock.calls.find(([url]) => url === "/v1/epics/mark-merged")
    fireEvent.click(await screen.findByRole("button", { name: "More actions" }))
    fireEvent.click(await screen.findByRole("menuitem", { name: "Mark as merged" }))
    const confirm = await screen.findByRole("alertdialog")
    expect(call()).toBeUndefined()
    fireEvent.click(within(confirm).getByRole("button", { name: /^Mark as merged/ }))
    await waitFor(() => expect(call()).toBeTruthy())
  } finally {
    vi.unstubAllGlobals()
  }
})

test("without a mark-merged action the epic page has no Mark as merged button or menu item", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: { state: "running" } })
  await screen.findByTestId("stats-line")
  expect(screen.queryByRole("button", { name: "Mark as merged" })).toBeNull()
  fireEvent.click(await screen.findByRole("button", { name: "More actions" }))
  await screen.findByRole("menuitem", { name: /^Copy ID/ })
  expect(screen.queryByRole("menuitem", { name: "Mark as merged" })).toBeNull()
})

test("a detail with a PR link lists Open PR first in the menu and opens it", async () => {
  const open = vi.fn()
  vi.stubGlobal("open", open)
  try {
    render("/e/gx:blog-impl", [], "loop", {
      detail: {
        state: "awaiting-merge",
        pr: { url: "https://example.test/pr/1", chip: "#1", number: 1 },
      },
    })
    fireEvent.click(await screen.findByRole("button", { name: "More actions" }))
    const items = await screen.findAllByRole("menuitem")
    expect(items[0]?.textContent).toBe("Open PR")
    fireEvent.click(items[0]!)
    expect(open).toHaveBeenCalledWith("https://example.test/pr/1", "_blank", "noopener")
  } finally {
    vi.unstubAllGlobals()
  }
})

test("an epic with no PR shows no card", async () => {
  render("/e/gx:blog-impl", [], "loop", { detail: { state: "running" } })
  await screen.findByTestId("stats-line")
  expect(screen.queryByRole("region", { name: "PR activity" })).toBeNull()
})

test("opening an unread epic marks it seen; a read one posts nothing", async () => {
  const fetchMock = vi.fn(async () => new Response("{}"))
  vi.stubGlobal("fetch", fetchMock)
  try {
    render("/e/gx:solo", [row("solo", { addresses: ["gx:solo"], unread: true })])
    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith("/v1/epics/mark-seen", expect.anything()),
    )
    cleanup()
    fetchMock.mockClear()
    render("/e/gx:calm", [row("calm", { addresses: ["gx:calm"] })])
    await screen.findByTestId("stats-line")
    expect(fetchMock).not.toHaveBeenCalledWith("/v1/epics/mark-seen", expect.anything())
  } finally {
    vi.unstubAllGlobals()
  }
})

// A ticket card's ⋯ holds Copy ID only; Start over and Cancel run live on the ticket page.
const cardMenuRows = () => [
  tk("01", { rendered_status: "claimed", claimed_at: new Date().toISOString() }),
  doneTk("02"),
  doneTk("03", { rendered_status: "cancelled" }),
  tk("04", { rendered_status: "needs-answer", needs_answer: true, question: "Which db?" }),
  tk("05", { rendered_status: "needs-repair", reason: "dirty tree" }),
  tk("06", { parent: "gx:blog/01" }),
]
const cardMenu = (card: HTMLElement) =>
  within(card).getAllByRole("button", { name: "More actions" })

test("every ticket card has one ⋯ outside the ticket link, holding Copy ID only", async () => {
  live(cardMenuRows())
  for (const id of ["01", "02", "03", "04", "05", "06"]) {
    const [more, ...rest] = cardMenu(await cardOf(id))
    expect(rest).toEqual([])
    expect(more.closest("a")).toBeNull()
  }
  fireEvent.click(cardMenu(await cardOf("01"))[0])
  expect((await screen.findAllByRole("menuitem")).map((i) => i.textContent)).toEqual(["Copy ID"])
})

test("pressing a card's ⋯ or Copy ID does not navigate and copies the ticket address", async () => {
  const writeText = vi.fn(async () => {})
  vi.stubGlobal("navigator", { clipboard: { writeText } })
  try {
    const router = live(cardMenuRows())
    const before = router.state.location.pathname
    fireEvent.click(cardMenu(await cardOf("01"))[0])
    fireEvent.click(await screen.findByRole("menuitem", { name: "Copy ID" }))
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("gx:blog/01"))
    expect(router.state.location.pathname).toBe(before)
  } finally {
    vi.unstubAllGlobals()
  }
})

test("an archived epic's plain ticket cards have the ⋯ and still link nowhere", async () => {
  render("/archive/gx:blog-impl", [], "loop", {
    detail: { total: 2, rows: [doneTk("01"), doneTk("02")] as EpicDetail["rows"] },
  })
  expect(cardMenu(await cardOf("01"))).toHaveLength(1)
  expect(cardMenu(await cardOf("02"))).toHaveLength(1)
  expect(document.querySelector('a[href^="#/t/"]')).toBeNull()
})

test("a note card's ⋯ comes before its Answer and Fix buttons, which stay reachable", async () => {
  live(cardMenuRows())
  const answer = within(await cardOf("04")).getAllByRole("button")
  expect(answer[0].getAttribute("aria-label")).toBe("More actions")
  expect(answer.at(-1)?.textContent).toBe("Answer")
  const repair = within(await cardOf("05")).getAllByRole("button")
  expect(repair[0].getAttribute("aria-label")).toBe("More actions")
  expect(repair.at(-1)?.textContent).toBe("Fix it with an agent")
})

const hintOf = () => screen.findByTestId("blocked-by-hint")
const hintTail = " This epic stays put until it is merged."
const waitingOn = (blockers: EpicDetail["blockers"]) =>
  render("/e/gx:blog", [], "loop", { ...loop({ state: "waiting-on-epic", blockers }) })

test.each(["ready", "draft", "no-open-tickets"])(
  "a %s blocker reads not queued, in the dim text",
  async (state) => {
    waitingOn([{ address: "gx:a", name: "a", state }])
    const hint = await hintOf()
    expect(hint.textContent).toBe(`a is not queued.${hintTail}`)
    expect(getComputedStyle(hint).color).toBe("var(--chakra-colors-text-dim)")
  },
)

test.each([
  ["Paused", { state: "paused" }],
  ["Deadlocked", { state: "paused", deadlocked: true }],
  ["Merge blocked", { state: "merge-blocked" }],
  ["CI failing", { state: "ci-failing" }],
  ["PR text failed", { state: "pr-text-failed" }],
])("a %s blocker reads its label, in the Paused text tone", async (label, over) => {
  waitingOn([{ address: "gx:a", name: "a", ...over }])
  const hint = await hintOf()
  expect(hint.textContent).toBe(`a is ${label}.${hintTail}`)
  expect(getComputedStyle(hint).color).toBe("var(--chakra-colors-tone-paused-text)")
})

test("a Waiting blocker names the deeper not-moving epic", async () => {
  waitingOn([
    {
      address: "gx:a",
      name: "a",
      state: "queued",
      hint: { address: "gx:deep", name: "deep", state: "paused", deadlocked: true },
    },
  ])
  expect((await hintOf()).textContent).toBe(`deep is Deadlocked.${hintTail}`)
})

test.each(["running", "awaiting-merge", "awaiting-pr", "pr-open", "merging"])(
  "a %s blocker gives no hint",
  async (state) => {
    waitingOn([{ address: "gx:a", name: "a", state }])
    expect(await statsOf()).toContain("Waiting on a")
    expect(screen.queryByTestId("blocked-by-hint")).toBeNull()
  },
)

// A fresh Response per call: a body reads once, and the shell's own fetches share the stub.
const answer = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
const blockerCall = (fetchMock: ReturnType<typeof vi.fn>) =>
  fetchMock.mock.calls.find(([url]) => url === "/v1/epics/blocker")

test("two blockers show two chips in the list's order, linked, with Remove buttons", async () => {
  render("/e/gx:blog", [], "loop", {
    ...loop({
      state: "waiting-on-epic",
      blockers: [
        { address: "gx:b", name: "b", state: "running" },
        { address: "gx:a", name: "a", state: "running" },
      ],
    }),
  })
  const chips = await screen.findAllByTestId("blocker-chip")
  expect(chips.map((c) => c.textContent)).toEqual(["b×", "a×"])
  expect(within(chips[0]).getByRole("link", { name: "b" }).getAttribute("href")).toBe("#/e/gx:b")
  expect(screen.getByRole("button", { name: "Remove a" })).toBeTruthy()
})

test("no blocker entry draws the Blocked by row with the + Blocker button alone", async () => {
  render("/e/gx:blog", [], "loop", loop({}))
  await statsOf()
  expect(screen.getByText("Blocked by")).toBeTruthy()
  expect(screen.queryByTestId("blocker-chip")).toBeNull()
  expect(screen.getByRole("button", { name: "+ Blocker" })).toBeTruthy()
})

test("a refused stored entry is an error chip with no link, and its × posts a remove", async () => {
  const fetchMock = vi.fn().mockImplementation(async () => answer({ blocked_by: [] }))
  vi.stubGlobal("fetch", fetchMock)
  try {
    render("/e/gx:blog", [], "loop", loop({ blockers: [{ invalid: true, ref: "gx:blog/01" }] }))
    const chip = await screen.findByTestId("blocker-chip-error")
    expect(chip.textContent).toBe("gx:blog/01×")
    expect(within(chip).queryByRole("link")).toBeNull()
    fireEvent.click(within(chip).getByRole("button", { name: "Remove gx:blog/01" }))
    await waitFor(() => expect(blockerCall(fetchMock)).toBeTruthy())
    expect(JSON.parse(blockerCall(fetchMock)![1].body)).toEqual({
      address: "gx:blog",
      blocker: "gx:blog/01",
      remove: true,
    })
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a chip × removes only that blocker, then the page refetches", async () => {
  const fetchMock = vi.fn().mockImplementation(async () => answer({ blocked_by: ["b"] }))
  vi.stubGlobal("fetch", fetchMock)
  const onDetailFetch = vi.fn()
  try {
    render("/e/gx:blog", [], "loop", {
      ...loop({
        blockers: [
          { address: "gx:a", name: "a", state: "running" },
          { address: "gx:b", name: "b", state: "running" },
        ],
      }),
      onDetailFetch,
    })
    fireEvent.click(await screen.findByRole("button", { name: "Remove a" }))
    await waitFor(() => expect(blockerCall(fetchMock)).toBeTruthy())
    expect(JSON.parse(blockerCall(fetchMock)![1].body)).toEqual({
      address: "gx:blog",
      blocker: "gx:a",
      remove: true,
    })
    await waitFor(() => expect(onDetailFetch.mock.calls.length).toBeGreaterThanOrEqual(2))
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a refused chip removal shows its text and keeps the chip", async () => {
  const fetchMock = vi
    .fn()
    .mockImplementation(async () =>
      answer({ blocked_by: ["a"], refused: true, message: "Nope, stays." }),
    )
  vi.stubGlobal("fetch", fetchMock)
  try {
    render(
      "/e/gx:blog",
      [],
      "loop",
      loop({ blockers: [{ address: "gx:a", name: "a", state: "running" }] }),
    )
    fireEvent.click(await screen.findByRole("button", { name: "Remove a" }))
    await waitFor(() =>
      expect(showToast).toHaveBeenCalledWith(expect.objectContaining({ title: "Nope, stays." })),
    )
    expect(screen.getByTestId("blocker-chip")).toBeTruthy()
  } finally {
    vi.unstubAllGlobals()
  }
})

test("an archived epic page has no Blocked by row", async () => {
  render(
    "/archive/gx:blog",
    [],
    "loop",
    loop({ blockers: [{ address: "gx:a", name: "a", state: "running" }] }),
  )
  await statsOf()
  expect(screen.queryByTestId("blocker-chip")).toBeNull()
  expect(screen.queryByRole("button", { name: "+ Blocker" })).toBeNull()
})

const pickerList = [
  row("blog-impl", { section: "implementing", addresses: ["gx:blog-impl"] }),
  row("a-impl", { section: "implementing", addresses: ["gx:a-impl"] }),
  row("b-impl", { section: "ready-to-queue", addresses: ["gx:b-impl"] }),
  row("paused-impl", {
    section: "needs-you",
    state_pill: "Paused",
    addresses: ["gx:paused-impl"],
  }),
  row("done-impl", { state: "finished", section: "finished", addresses: ["gx:done-impl"] }),
  row("map-only", { card_kind: "design", addresses: ["gx:map-only"] }),
  row("c-impl", {
    card_kind: "design",
    section: "implementing",
    addresses: ["gx:c-impl", "gx:c"],
    slices: ["gx:c-impl"],
  }),
  row("oneoff", { card_kind: "one-off", addresses: ["gx:oneoff"] }),
  row("other-impl", {
    project: "other",
    address: "other:other-impl",
    addresses: ["other:other-impl"],
  }),
]

async function openPicker(extra: Parameters<typeof render>[3] = {}) {
  render("/e/gx:blog-impl", pickerList, "loop", {
    ...loop({ blockers: [{ address: "gx:a-impl", name: "a-impl", state: "running" }] }),
    ...extra,
  })
  fireEvent.click(await screen.findByRole("button", { name: "+ Blocker" }))
  return screen.findByTestId("blocker-picker")
}

test("the picker lists the project's loop epics with their states and marks the blockers", async () => {
  const picker = await openPicker()
  const rows = within(picker)
    .getAllByRole("button")
    .map((b) => b.textContent)
  expect(rows).toEqual([
    "☑ a-implImplementing",
    "☐ b-implReady to queue",
    "☐ paused-implPaused",
    "☐ c-implImplementing",
  ])
  expect(within(picker).getByText("blog-impl: this epic")).toBeTruthy()
  expect(
    within(picker).getByRole("searchbox", { name: "Search epics" }).getAttribute("placeholder"),
  ).toBe("Search epics")
})

test("Escape clears the picker search and brings every candidate back", async () => {
  const picker = await openPicker()
  const box = within(picker).getByRole("searchbox") as HTMLInputElement
  fireEvent.change(box, { target: { value: "B-IM" } })
  expect(within(picker).getAllByRole("button")).toHaveLength(1)
  fireEvent.keyDown(box, { key: "Escape" })
  expect(box.value).toBe("")
  expect(within(picker).getAllByRole("button")).toHaveLength(4)
})

test("the picker lists both Slices of a 2-Slice card and hides only this page's own epic", async () => {
  const two = row("two-part-1", {
    card_kind: "design",
    section: "implementing",
    addresses: ["gx:two-part-1", "gx:two", "gx:two-part-2"],
    slices: ["gx:two-part-1", "gx:two-part-2"],
  })
  render("/e/gx:two-part-2", [two], "loop", { detail: { slice_of: "gx:two" } })
  fireEvent.click(await screen.findByRole("button", { name: "+ Blocker" }))
  const picker = await screen.findByTestId("blocker-picker")
  expect(
    within(picker)
      .getAllByRole("button")
      .map((b) => b.textContent),
  ).toEqual(["☐ two-part-1Implementing"])
})

test("a draft epic with no slice_of shows its ordinary stat parts and no locked Queue", async () => {
  render("/e/gx:plain", [], "loop", loop({ state: "waiting", draft: true, slice_of: undefined }))
  expect(await statsOf()).toBe("Not queued · took 2m · $1.50 · 5m agent time")
  expect(screen.queryByTitle("Queue unlocks once all tickets are published")).toBeNull()
})

describe("a Slice that has to wait for the one before it", () => {
  const card = row("two-part-2", {
    card_kind: "design",
    addresses: ["gx:two-part-2", "gx:two", "gx:two-part-1"],
    slices: ["gx:two-part-1", "gx:two-part-2"],
  })
  const place = { number: 2, of: 2, queue_after: "gx:two-part-1" }

  test("greys Queue and names the Slice to queue first, without its project", async () => {
    render("/e/gx:two-part-2", [card], "loop", {
      detail: { slice_of: "gx:two", queueable: true, slice_place: place },
    })
    expect((await screen.findByTestId("queue-reason")).textContent).toContain("two-part-1")
    expect(screen.getByTestId("queue-reason").textContent).not.toContain("gx:")
    expect((screen.getByRole("button", { name: "Queue" }) as HTMLButtonElement).disabled).toBe(true)
  })

  test("keeps today's live Queue and no line when nothing is named", async () => {
    render("/e/gx:two-part-2", [card], "loop", {
      detail: { slice_of: "gx:two", queueable: true, slice_place: { number: 2, of: 2 } },
    })
    await screen.findByTestId("stats-line")
    expect((screen.getByRole("button", { name: "Queue" }) as HTMLButtonElement).disabled).toBe(
      false,
    )
    expect(screen.queryByTestId("queue-reason")).toBeNull()
  })

  test("goes live without a reload when the named Slice is queued or removed, or the queue is replaced", async () => {
    const listeners = new Set<Parameters<Connection["onEvent"]>[0]>()
    const detail: Partial<EpicDetail> = { slice_of: "gx:two", queueable: true, slice_place: place }
    render("/e/gx:two-part-2", [card], "loop", {
      detail,
      onEvent: (listener) => {
        listeners.add(listener)
        return () => listeners.delete(listener)
      },
    })
    await screen.findByTestId("queue-reason")
    const emit = (a: string | undefined) =>
      act(() => {
        for (const l of listeners) l(a as string, "queue-changed", {})
      })
    detail.slice_place = { number: 2, of: 2 }
    emit("gx:two-part-1")
    await waitFor(() => expect(screen.queryByTestId("queue-reason")).toBeNull())
    detail.slice_place = place
    emit("gx:two-part-1")
    await screen.findByTestId("queue-reason")
    detail.slice_place = { number: 2, of: 2 }
    emit(undefined)
    await waitFor(() => expect(screen.queryByTestId("queue-reason")).toBeNull())
  })
})

describe("a queued Slice with a later Slice still queued", () => {
  const card = row("two-part-1", {
    card_kind: "design",
    addresses: ["gx:two-part-1", "gx:two", "gx:two-part-2"],
    slices: ["gx:two-part-1", "gx:two-part-2"],
  })
  const removeButton = () =>
    screen.getByRole("button", { name: "Remove from queue" }) as HTMLButtonElement

  test("greys Remove from queue and names that Slice, without its project", async () => {
    render("/e/gx:two-part-1", [card], "loop", {
      detail: {
        slice_of: "gx:two",
        queued: true,
        slice_place: { number: 1, of: 2, remove_after: "gx:two-part-2" },
      },
    })
    expect((await screen.findByTestId("remove-reason")).textContent).toContain("two-part-2")
    expect(screen.getByTestId("remove-reason").textContent).not.toContain("gx:")
    expect(removeButton().disabled).toBe(true)
  })

  test("keeps a live button and no line when nothing is named", async () => {
    render("/e/gx:two-part-1", [card], "loop", {
      detail: { slice_of: "gx:two", queued: true, slice_place: { number: 1, of: 2 } },
    })
    await screen.findByTestId("stats-line")
    expect(removeButton().disabled).toBe(false)
    expect(screen.queryByTestId("remove-reason")).toBeNull()
  })

  test("goes live when a later Slice of the project leaves the queue", async () => {
    const listeners = new Set<Parameters<Connection["onEvent"]>[0]>()
    const detail: Partial<EpicDetail> = {
      slice_of: "gx:two",
      queued: true,
      slice_place: { number: 1, of: 2, remove_after: "gx:two-part-2" },
    }
    render("/e/gx:two-part-1", [card], "loop", {
      detail,
      onEvent: (listener) => {
        listeners.add(listener)
        return () => listeners.delete(listener)
      },
    })
    await screen.findByTestId("remove-reason")
    detail.slice_place = { number: 1, of: 2 }
    act(() => {
      for (const l of listeners) l("gx:two-part-3", "queue-changed", {})
    })
    await waitFor(() => expect(screen.queryByTestId("remove-reason")).toBeNull())
    expect(removeButton().disabled).toBe(false)
  })
})

test("a queued later Slice page has Open design then Remove from queue, both enabled, no Queue or Merge", async () => {
  const card = row("big-impl-3", { card_kind: "design", addresses: ["gx:big-impl-3", "gx:big"] })
  render("/e/gx:big-impl-3", [card], "loop", {
    detail: { slice_of: "gx:big", queued: true, slice_place: { number: 3, of: 3 } },
  })
  const open = await screen.findByRole("button", { name: "Open design" })
  const remove = screen.getByRole("button", { name: "Remove from queue" }) as HTMLButtonElement
  expect(open.compareDocumentPosition(remove) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect((open as HTMLButtonElement).disabled).toBe(false)
  expect(remove.disabled).toBe(false)
  expect(screen.queryByRole("button", { name: "Queue" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Merge" })).toBeNull()
})

test("a ticket event of any Slice of the Design reloads its page, and a longer name does not", async () => {
  const listeners = new Set<Parameters<Connection["onEvent"]>[0]>()
  let fetches = 0
  const two = row("two", {
    card_kind: "design",
    addresses: ["gx:two", "gx:two-part-1", "gx:two-part-2"],
    slices: ["gx:two-part-1", "gx:two-part-2"],
  })
  render("/e/gx:two", [two], "map", {
    onDetailFetch: () => fetches++,
    onEvent: (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
  })
  await screen.findByTestId("stats-line")
  const emitEvent = (a: string) =>
    act(() => {
      for (const l of listeners) l(a, "ticket-changed", {})
    })
  const before = fetches
  emitEvent("gx:two-part-20")
  emitEvent("gx:two-part-20/01")
  expect(fetches).toBe(before)
  emitEvent("gx:two-part-2")
  await waitFor(() => expect(fetches).toBe(before + 1))
  emitEvent("gx:two-part-1/03")
  await waitFor(() => expect(fetches).toBe(before + 2))
})

test("the picker search filters by name, ignoring case", async () => {
  const picker = await openPicker()
  fireEvent.change(within(picker).getByRole("searchbox"), { target: { value: "B-IM" } })
  expect(
    within(picker)
      .getAllByRole("button")
      .map((b) => b.textContent),
  ).toEqual(["☐ b-implReady to queue"])
})

test("a click on an unticked row posts one add and the page refetches", async () => {
  const fetchMock = vi
    .fn()
    .mockImplementation(async () => answer({ blocked_by: ["a-impl", "b-impl"] }))
  vi.stubGlobal("fetch", fetchMock)
  const onDetailFetch = vi.fn()
  try {
    const picker = await openPicker({ onDetailFetch })
    fireEvent.click(within(picker).getByRole("button", { name: /b-impl/ }))
    await waitFor(() => expect(blockerCall(fetchMock)).toBeTruthy())
    expect(JSON.parse(blockerCall(fetchMock)![1].body)).toEqual({
      address: "gx:blog-impl",
      blocker: "gx:b-impl",
    })
    await waitFor(() => expect(onDetailFetch.mock.calls.length).toBeGreaterThanOrEqual(2))
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a click on a ticked row posts one remove", async () => {
  const fetchMock = vi.fn().mockImplementation(async () => answer({ blocked_by: [] }))
  vi.stubGlobal("fetch", fetchMock)
  try {
    const picker = await openPicker()
    fireEvent.click(within(picker).getByRole("button", { name: /a-impl/ }))
    await waitFor(() => expect(blockerCall(fetchMock)).toBeTruthy())
    expect(JSON.parse(blockerCall(fetchMock)![1].body)).toEqual({
      address: "gx:blog-impl",
      blocker: "gx:a-impl",
      remove: true,
    })
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a refused picker write shows its text inside the open panel and leaves the marks", async () => {
  const fetchMock = vi
    .fn()
    .mockImplementation(async () => answer({ blocked_by: [], refused: true, message: "Not now." }))
  vi.stubGlobal("fetch", fetchMock)
  try {
    const picker = await openPicker()
    fireEvent.click(within(picker).getByRole("button", { name: /b-impl/ }))
    expect((await within(picker).findByRole("alert")).textContent).toBe("Not now.")
    expect(within(picker).getByRole("button", { name: /☐ b-impl/ })).toBeTruthy()
    expect(within(picker).getByRole("button", { name: /☑ a-impl/ })).toBeTruthy()
  } finally {
    vi.unstubAllGlobals()
  }
})

const cycleAnswer = {
  blocked_by: ["a-impl"],
  refused: true,
  reason: "blocked-by-cycle",
  message: "epic blog-impl: blocked_by closes a cycle",
  blocker: "waits-on-impl",
  chain: ["blog-impl", "waits-on-impl", "blog-impl"],
}

test("a cycle refusal reads as the mock's sentence from the error's names, in the open panel", async () => {
  const fetchMock = vi.fn().mockImplementation(async () => answer(cycleAnswer))
  vi.stubGlobal("fetch", fetchMock)
  try {
    const picker = await openPicker()
    fireEvent.click(within(picker).getByRole("button", { name: /b-impl/ }))
    expect((await within(picker).findByRole("alert")).textContent).toBe(
      "Can’t add waits-on-impl: it already waits on blog-impl. That would be a cycle.",
    )
    expect(within(picker).getByRole("button", { name: /☐ b-impl/ })).toBeTruthy()
    expect(screen.getAllByTestId("blocker-chip")).toHaveLength(1)
    expect(fetchMock.mock.calls.filter(([url]) => url === "/v1/epics/blocker")).toHaveLength(1)
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a later successful toggle clears the cycle block; a non-cycle failure keeps its text", async () => {
  const answers = [
    cycleAnswer,
    { blocked_by: ["a-impl", "b-impl"] },
    { blocked_by: [], refused: true, message: "Not now." },
  ]
  const fetchMock = vi.fn(async (url: string) =>
    url === "/v1/epics/blocker" ? answer(answers.shift()) : answer({}),
  )
  vi.stubGlobal("fetch", fetchMock)
  try {
    const picker = await openPicker()
    fireEvent.click(within(picker).getByRole("button", { name: /b-impl/ }))
    await within(picker).findByRole("alert")
    fireEvent.click(within(picker).getByRole("button", { name: /b-impl/ }))
    await waitFor(() => expect(within(picker).queryByRole("alert")).toBeNull())
    fireEvent.click(within(picker).getByRole("button", { name: /a-impl/ }))
    expect((await within(picker).findByRole("alert")).textContent).toBe("Not now.")
  } finally {
    vi.unstubAllGlobals()
  }
})

const readyRow = {
  address: "gx:ready-follow-ups/01",
  title: "Fix both",
  rendered_status: "open",
  follow_ups: [
    {
      address: "gx:follow-ups/1048",
      number: "1048",
      title: "Fix the cache",
      decisions: ["used the small store"],
    },
    { address: "gx:follow-ups/1049", number: "1049", title: "Fix the log" },
  ],
}

test("an open Ready epic lists each follow-up with Move and Close, and the agent's choice", async () => {
  render("/e/gx:ready-follow-ups", [row("ready-follow-ups")], "loop", {
    detail: { total: 1, rows: [readyRow], follow_up_actions: true },
  })
  const line = (await screen.findByText("Fix the cache")).closest("li") as HTMLElement
  expect(within(line).getByRole("link", { name: "Fix the cache" }).getAttribute("href")).toBe(
    "#/t/gx:follow-ups/1048",
  )
  expect(line.textContent).toContain("follow-up 1048")
  expect(line.textContent).not.toContain("used the small store")
  fireEvent.click(within(line).getByRole("button", { name: /Decisions \(1\)/ }))
  expect(line.textContent).toContain("Decided by agent")
  expect(line.textContent).toContain("used the small store")
  expect(within(line).getByRole("button", { name: "Move to a backlog" })).toBeTruthy()
  expect(within(line).getByRole("button", { name: "Close" })).toBeTruthy()
  const other = screen.getByText("Fix the log").closest("li") as HTMLElement
  expect(other.textContent).not.toContain("Decided by agent")
})

test("a queued Ready epic lists its follow-ups without buttons", async () => {
  render("/e/gx:ready-follow-ups", [row("ready-follow-ups")], "loop", {
    detail: { total: 1, rows: [readyRow] },
  })
  const line = (await screen.findByText("Fix the cache")).closest("li") as HTMLElement
  expect(line.textContent).toContain("follow-up 1048")
  expect(within(line).queryByRole("button", { name: /Move|Close/ })).toBeNull()
})

test("another epic shows no follow-up lines", async () => {
  render("/e/gx:plain", [row("plain")], "loop", {
    detail: { total: 1, rows: [{ ...readyRow, follow_ups: undefined }] },
  })
  await screen.findByText("Fix both")
  expect(document.querySelector('[data-mock-part^="members"]')).toBeNull()
})

type Call = { path: string; body?: Record<string, unknown> }

// Stubs the dialogs' endpoints; `answers` maps a path to its JSON body.
function stubWrites(answers: Record<string, unknown>) {
  const calls: Call[] = []
  vi.stubGlobal("fetch", async (input: string, init?: RequestInit) => {
    const path = String(input).split("?")[0]
    calls.push({ path, body: init?.body ? JSON.parse(String(init.body)) : undefined })
    return new Response(JSON.stringify(answers[path] ?? {}), { status: 200 })
  })
  return calls
}

const LEAVES = "It leaves this ticket. A ticket with no follow-ups left is removed."

async function openFor(title: string, button: string, detail: Partial<EpicDetail> = {}) {
  const router = render("/e/gx:ready-follow-ups", [row("ready-follow-ups")], "loop", {
    detail: { total: 1, rows: [readyRow], follow_up_actions: true, ...detail },
  })
  const line = (await screen.findByText(title)).closest("li") as HTMLElement
  fireEvent.click(within(line).getByRole("button", { name: button }))
  return { router, dialog: await screen.findByRole("dialog") }
}

test("Close posts the reason and the note, and shows the hint", async () => {
  const calls = stubWrites({ "/v1/follow-ups/ready-close": { closed: "x" } })
  try {
    const { dialog } = await openFor("Fix the cache", "Close")
    expect(dialog.textContent).toContain(LEAVES)
    fireEvent.click(within(dialog).getByRole("radio", { name: "Obsolete" }))
    fireEvent.change(within(dialog).getByPlaceholderText("Note (optional)"), {
      target: { value: "gone" },
    })
    fireEvent.click(within(dialog).getByRole("button", { name: "Close follow-up" }))
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
    expect(calls.find((c) => c.path === "/v1/follow-ups/ready-close")?.body).toEqual({
      address: "gx:follow-ups/1048",
      close_reason: "obsolete",
      note: "gone",
    })
  } finally {
    vi.unstubAllGlobals()
  }
})

test("Duplicate cannot be sent until a kept ticket is picked", async () => {
  const calls = stubWrites({
    "/v1/follow-ups/kept": { tickets: [{ address: "gx:a/01", title: "Other ticket" }] },
    "/v1/follow-ups/ready-close": { closed: "x" },
  })
  try {
    const { dialog } = await openFor("Fix the cache", "Close")
    fireEvent.click(within(dialog).getByRole("radio", { name: "Duplicate" }))
    const send = within(dialog).getByRole("button", { name: "Close follow-up" })
    expect((send as HTMLButtonElement).disabled).toBe(true)
    fireEvent.click(await within(dialog).findByText("Other ticket"))
    expect((send as HTMLButtonElement).disabled).toBe(false)
    fireEvent.click(send)
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
    expect(calls.find((c) => c.path === "/v1/follow-ups/ready-close")?.body).toMatchObject({
      close_reason: "duplicate",
      kept: "gx:a/01",
    })
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a refused Close stays in the dialog", async () => {
  stubWrites({
    "/v1/follow-ups/ready-close": { refused: true, reason: "epic-queued", message: "Queued now." },
  })
  try {
    const { dialog } = await openFor("Fix the cache", "Close")
    fireEvent.click(within(dialog).getByRole("button", { name: "Close follow-up" }))
    expect((await within(dialog).findByRole("alert")).textContent).toBe("Queued now.")
    expect(screen.getByRole("dialog")).toBe(dialog)
  } finally {
    vi.unstubAllGlobals()
  }
})

test("Move posts the picked Backlog and the note", async () => {
  const calls = stubWrites({
    "/v1/follow-ups/backlogs": { backlogs: ["backlog", "later"] },
    "/v1/follow-ups/ready-move": { moved: "gx:later/01" },
  })
  try {
    const { dialog } = await openFor("Fix the log", "Move to a backlog")
    expect(dialog.textContent).toContain(LEAVES)
    const first = await within(dialog).findByRole("radio", { name: "backlog" })
    expect(first.getAttribute("aria-checked")).toBe("true")
    fireEvent.click(within(dialog).getByRole("radio", { name: "later" }))
    fireEvent.change(within(dialog).getByPlaceholderText("Note (optional)"), {
      target: { value: "soon" },
    })
    fireEvent.click(within(dialog).getByRole("button", { name: "Move" }))
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
    expect(calls.find((c) => c.path === "/v1/follow-ups/ready-move")?.body).toEqual({
      address: "gx:follow-ups/1049",
      backlog: "later",
      note: "soon",
    })
  } finally {
    vi.unstubAllGlobals()
  }
})

test("Move offers the default Backlog for a project with none", async () => {
  stubWrites({ "/v1/follow-ups/backlogs": { backlogs: ["backlog"] } })
  try {
    const { dialog } = await openFor("Fix the log", "Move to a backlog")
    const only = await within(dialog).findByRole("radio", { name: "backlog" })
    expect(only.getAttribute("aria-checked")).toBe("true")
  } finally {
    vi.unstubAllGlobals()
  }
})

test("closing the last follow-up of the epic leads to the Epics page", async () => {
  const one = { ...readyRow, follow_ups: [readyRow.follow_ups[0]] }
  stubWrites({ "/v1/follow-ups/ready-close": { closed: "x" } })
  try {
    const { router, dialog } = await openFor("Fix the cache", "Close", { rows: [one] })
    fireEvent.click(within(dialog).getByRole("button", { name: "Close follow-up" }))
    await waitFor(() => expect(router.state.location.pathname).toBe("/epics"))
  } finally {
    vi.unstubAllGlobals()
  }
})

test("a review ticket with no follow-ups does not keep the epic after its last follow-up leaves", async () => {
  const one = { ...readyRow, follow_ups: [readyRow.follow_ups[0]] }
  const review = {
    address: "gx:ready-follow-ups/02",
    title: "Code review",
    rendered_status: "open",
  }
  stubWrites({ "/v1/follow-ups/ready-close": { closed: "x" } })
  try {
    const { router, dialog } = await openFor("Fix the cache", "Close", { rows: [one, review] })
    fireEvent.click(within(dialog).getByRole("button", { name: "Close follow-up" }))
    await waitFor(() => expect(router.state.location.pathname).toBe("/epics"))
  } finally {
    vi.unstubAllGlobals()
  }
})

describe("Ready epic follow-up lines on a phone", () => {
  beforeEach(() => {
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }))
  })
  afterEach(() => vi.unstubAllGlobals())

  async function phoneLine(actions: boolean) {
    render("/e/gx:ready-follow-ups", [row("ready-follow-ups")], "loop", {
      detail: { total: 1, rows: [readyRow], ...(actions && { follow_up_actions: true }) },
    })
    return (await screen.findByText("Fix the log")).closest("li") as HTMLElement
  }

  test("each line has one menu and no inline buttons", async () => {
    const line = await phoneLine(true)
    expect(within(line).getAllByRole("button")).toHaveLength(1)
    expect(within(line).getByRole("button", { name: "More actions" })).toBeTruthy()
  })

  test.each([
    ["Move to a backlog", "Move"],
    ["Close", "Close follow-up"],
  ])("the menu item %s opens its dialog", async (item, send) => {
    stubWrites({ "/v1/follow-ups/backlogs": { backlogs: ["backlog"] } })
    const line = await phoneLine(true)
    fireEvent.click(within(line).getByRole("button", { name: "More actions" }))
    fireEvent.click(await screen.findByRole("menuitem", { name: item }))
    const dialog = await screen.findByRole("dialog")
    expect(within(dialog).getByRole("button", { name: send })).toBeTruthy()
  })

  test("a queued epic has no menu", async () => {
    const line = await phoneLine(false)
    expect(within(line).queryByRole("button")).toBeNull()
  })
})

describe("the mock review strip", () => {
  const waitingRow = tk("01", {
    rendered_status: "needs-answer",
    reason: "Mock review",
    review_link: "#/e/gx:blog-impl/mock-review",
  })

  // Serves the review and reports whether the page asked for it.
  function stubReview(over: object = {}) {
    const asked = vi.fn()
    vi.stubGlobal("fetch", async (url: string) => {
      if (!String(url).startsWith("/v1/mock-review?")) return new Response("{}", { status: 404 })
      asked(String(url))
      return Response.json({ state: "waiting", answered: 0, total: 0, updates: 0, ...over })
    })
    return asked
  }

  test.each([
    [{ answered: 1, total: 4, updates: 1 }, "3 groups to answer, 1 mock update to check."],
    [{ total: 1 }, "1 group to answer."],
    [{ answered: 2, total: 2, updates: 2 }, "2 mock updates to check."],
  ])("a waiting review %o shows its counts and the review link", async (review, line) => {
    const asked = stubReview(review)
    live([waitingRow])
    expect(await screen.findByText(line)).toBeTruthy()
    expect(screen.getByText("Mock review needed")).toBeTruthy()
    expect(screen.getByRole("link", { name: "Review mocks" }).getAttribute("href")).toBe(
      "#/e/gx:blog-impl/mock-review",
    )
    expect(asked).toHaveBeenCalledWith("/v1/mock-review?address=gx%3Ablog-impl")
  })

  test("a finished review shows no strip", async () => {
    const asked = stubReview({ state: "finished", total: 2 })
    live([waitingRow])
    await waitFor(() => expect(asked).toHaveBeenCalled())
    expect(screen.queryByRole("link", { name: "Review mocks" })).toBeNull()
  })

  test("an epic with no waiting review shows no strip", async () => {
    const asked = stubReview()
    live([tk("01")])
    await cardOf("01")
    expect(screen.queryByRole("link", { name: "Review mocks" })).toBeNull()
    expect(asked).not.toHaveBeenCalled()
  })

  test("an archived epic shows no strip", async () => {
    const asked = stubReview()
    render(routePath(archiveHref("gx:blog-impl")), [], "loop", {
      detail: { total: 1, rows: [waitingRow] as unknown as EpicDetail["rows"] },
    })
    await screen.findByText("01")
    expect(screen.queryByRole("link", { name: "Review mocks" })).toBeNull()
    expect(asked).not.toHaveBeenCalled()
  })
})

describe("the epic page while a rebase onto main runs", () => {
  const titles = [
    "Stop agents and save their edits",
    "Rebase the feature branch",
    "Rebase ticket branches",
    "Resume agents",
  ]
  const panelOf = (now: number, subLines: Record<number, string> = {}): RebasePanel => ({
    state: PanelRunning,
    status: `Rebasing on main · step ${now + 1} of 4`,
    steps: titles.map((title, i) => ({
      title: i === 2 && now === 2 ? `${title} · 1 of 2` : title,
      state: i < now ? StepDone : i === now ? StepRunning : StepPending,
      sub_line: subLines[i],
    })),
  })
  const labelled = (id: string, rebase_label: string) => ({
    address: `gx:blog/${id}`,
    title: `Ticket ${id}`,
    rendered_status: "claimed",
    rebase_label,
  })
  const show = (detail: Partial<EpicDetail>) =>
    render("/e/gx:blog", [], "loop", {
      detail: { state: "paused", cost_total: 1.42, agent_time: 720, wall_clock: 300, ...detail },
    })
  const stepLines = async () => {
    await screen.findByTestId("stats-line")
    const panel = document.querySelector<HTMLElement>('[data-mock-part="panel"]')
    expect(panel?.textContent).toContain("Rebase on main")
    return within(panel!)
      .getAllByRole("listitem")
      .map((li) => li.textContent)
  }

  test("shows the step in the stats line, the panel and the ticket rows", async () => {
    show({
      total: 3,
      rebase_panel: panelOf(2, { 2: "05 Add soak run" }),
      rows: [
        labelled("03", "stopped"),
        labelled("04", "rebased · resumes after"),
        labelled("05", "rebasing"),
      ] as unknown as EpicDetail["rows"],
    })
    expect(await stepLines()).toEqual([
      "✓Stop agents and save their edits",
      "✓Rebase the feature branch",
      "●Rebase ticket branches · 1 of 2" + "05 Add soak run",
      "○Resume agents",
    ])
    expect(await statsOf()).toBe("Rebasing on main · step 3 of 4 · $1.42 · 12m agent time")
    const metas = [...document.querySelectorAll("[data-meta]")].map((m) => m.textContent)
    expect(metas).toEqual(["stopped", "rebased · resumes after", "rebasing"])
    expect(screen.queryByRole("img", { name: "Running" })).toBeNull()
    expect(screen.queryByRole("button", { name: /Resume/ })).toBeNull()
  })

  test("colours the status in the waiting tone", async () => {
    const statusOf = async (detail: Partial<EpicDetail>) => {
      show(detail)
      const line = await screen.findByTestId("stats-line")
      const status = line.querySelector('[data-mock-part="status"]') as HTMLElement
      const got = { text: status.textContent, color: getComputedStyle(status).color }
      cleanup()
      return got
    }
    const waiting = await statusOf({ state: "awaiting-merge" })
    expect(await statusOf({ rebase_panel: panelOf(2) })).toEqual({
      text: "Rebasing on main · step 3 of 4",
      color: waiting.color,
    })
  })

  test("shows the conflict agent under the feature branch step", async () => {
    show({ rebase_panel: panelOf(1, { 1: "A conflict agent is fixing a conflict" }) })
    expect((await stepLines())[1]).toBe(
      "●Rebase the feature branch" + "A conflict agent is fixing a conflict",
    )
  })

  test("shows the merge wait on step 1 only while it is set", async () => {
    show({ rebase_panel: panelOf(0, { 0: "Waiting for a ticket merge to finish" }) })
    expect((await stepLines())[0]).toBe(
      "●Stop agents and save their edits" + "Waiting for a ticket merge to finish",
    )
    cleanup()
    show({ rebase_panel: panelOf(0) })
    expect((await stepLines())[0]).toBe("●Stop agents and save their edits")
  })

  test("leaves only Costs in the actions row", async () => {
    const actionsOf = async (detail: Partial<EpicDetail>) => {
      show({ queueable: true, shows_view_diff: true, diff_base: "a1", diff_tip: "b2", ...detail })
      await screen.findByTestId("stats-line")
      const row = document.querySelector('[data-mock-part="actions"]')!
      const got = [...row.querySelectorAll("a, button")].map((el) => el.textContent)
      cleanup()
      return got
    }
    expect(await actionsOf({})).toEqual(["View diff", "Costs", "Queue"])
    expect(await actionsOf({ rebase_panel: panelOf(2) })).toEqual(["Costs"])
  })

  test("a finished rebase with a ticket on the old base keeps its panel and row label", async () => {
    const step = (title: string, sub_line?: string) => ({ title, state: StepDone, sub_line })
    show({
      state: "running",
      total: 1,
      rebase_panel: {
        state: PanelFinished,
        title: "Last rebase on main",
        steps: [
          step("Rebased ticket branches · 2 of 3", "06 Add soak run is still on the old base"),
        ],
      },
      rows: [labelled("06", "running · old base")] as unknown as EpicDetail["rows"],
    })
    await screen.findByTestId("stats-line")
    const panel = document.querySelector<HTMLElement>('[data-mock-part="panel"]')
    expect(panel?.textContent).toBe(
      "Last rebase on main✓Rebased ticket branches · 2 of 306 Add soak run is still on the old base",
    )
    expect(screen.getByRole("img", { name: "Running" })).toBeTruthy()
    expect(document.querySelector("[data-meta]")?.textContent).toBe("running · old base")
    expect(screen.queryByRole("button", { name: /Resume/ })).toBeNull()
  })

  test("a clean finished rebase keeps its panel and the pause status", async () => {
    show({ rebase_panel: { state: PanelFinished, title: "Last rebase on main", steps: [] } })
    expect(await statsOf()).toContain("Paused")
    expect(document.querySelector('[data-mock-part="panel"]')?.textContent).toBe(
      "Last rebase on main",
    )
  })

  const skipped = (title: string) => ({ title, state: StepNotStarted, sub_line: "Not started" })
  const failedSteps = [
    { title: "Stopped the agents and saved their edits", state: StepDone },
    { title: "Rebase the feature branch", state: StepFailed },
    skipped("Rebase ticket branches"),
    skipped("Resume agents"),
  ]
  const stayPaused = "The epic stays paused until you try again or resume without rebasing"
  const failedDetail: Partial<EpicDetail> = {
    total: 1,
    rebase_panel: {
      state: PanelFailed,
      status: "Rebase on main failed",
      steps: [
        ...failedSteps,
        { title: "Restored every branch", state: StepDone, sub_line: stayPaused },
      ],
    },
    rows: [labelled("03", "stopped")] as unknown as EpicDetail["rows"],
  }
  const failedLines = [
    "✓Stopped the agents and saved their edits",
    "✕Rebase the feature branch",
    "–Rebase ticket branchesNot started",
    "–Resume agentsNot started",
  ]
  const exitButtons = () =>
    screen.queryAllByRole("button", { name: /^(Try again|Resume without rebasing)$/ })

  test("a failed rebase marks the failed step and offers its two exits", async () => {
    show(failedDetail)
    expect(await stepLines()).toEqual([...failedLines, `✓Restored every branch${stayPaused}`])
    expect(await statsOf()).toContain("Rebase on main failed")
    expect(document.querySelector("[data-meta]")?.textContent).toBe("stopped")
    expect(exitButtons().map((b) => [b.textContent, b.getAttribute("data-emphasis")])).toEqual([
      ["Try again", "main"],
      ["Resume without rebasing", "secondary"],
    ])
    const actions = document.querySelector('[data-mock-part="actions"]')!
    expect([...actions.querySelectorAll("a, button")].map((el) => el.textContent)).toEqual([
      "Costs",
    ])
  })

  test("Try again posts with no confirm, and Resume without rebasing asks first", async () => {
    const fetchMock = vi.fn(async () => new Response("{}", { status: 200 }))
    vi.stubGlobal("fetch", fetchMock)
    try {
      show(failedDetail)
      const posted = (path: string) =>
        (fetchMock.mock.calls as unknown[][]).filter(([url]) => url === `/v1/epics/${path}`)
      const click = async (name: string) =>
        fireEvent.click(await screen.findByRole("button", { name }))

      await click("Try again")
      await waitFor(() => expect(posted("rebase-try-again")).toHaveLength(1))
      expect(screen.queryByRole("alertdialog")).toBeNull()

      await waitFor(() => expect(exitButtons()[1]).toHaveProperty("disabled", false))
      await click("Resume without rebasing")
      let confirm = await screen.findByRole("alertdialog")
      expect(confirm.textContent).toContain("blog keeps running on the old code.")
      fireEvent.click(within(confirm).getByRole("button", { name: /^Cancel/ }))
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
      expect(posted("rebase-resume-without")).toHaveLength(0)

      await click("Resume without rebasing")
      confirm = await screen.findByRole("alertdialog")
      fireEvent.click(within(confirm).getByRole("button", { name: /^Resume without rebasing/ }))
      await waitFor(() => expect(posted("rebase-resume-without")).toHaveLength(1))
    } finally {
      vi.unstubAllGlobals()
    }
  })

  const notPushed = "Not pushed: someone pushed to the branch"
  const finishedSteps = [{ title: "Resumed agents", state: StepDone }]
  const refusedPush: Partial<EpicDetail> = {
    state: "running",
    rebase_panel: {
      state: PanelFinished,
      title: "Last rebase on main",
      push_again: true,
      steps: [...finishedSteps, { title: notPushed, state: StepFailed }],
    },
  }
  const pushButton = () => screen.queryByRole("button", { name: "Push again" })
  // A finished panel is titled "Last rebase on main", which stepLines does not match.
  const pushLines = async () => {
    await screen.findByTestId("stats-line")
    return [...document.querySelectorAll('[data-mock-part="panel"] li')].map((li) => li.textContent)
  }
  const theirs = ["a1b2c3d Fix flaky timeout (Dana)", "e4f5a6b Bump retry count (Dana)"]
  // The preview answers with `commits`; the push answers with `push`.
  const stubPush = (commits: string[], push: object = {}) => {
    const fetchMock = vi.fn(
      async (url: string) =>
        new Response(
          JSON.stringify(url.endsWith("rebase-push-preview") ? { remote_commits: commits } : push),
          { status: 200 },
        ),
    )
    vi.stubGlobal("fetch", fetchMock)
    return () => fetchMock.mock.calls.filter(([url]) => url === "/v1/epics/rebase-push-again")
  }
  const openPushConfirm = async () => {
    fireEvent.click(await screen.findByRole("button", { name: "Push again" }))
    const confirm = await screen.findByRole("alertdialog")
    await waitFor(() => expect(confirm.textContent).toContain("Someone pushed"))
    return confirm
  }

  test("a refused push offers Push again, and a pushed one does not", async () => {
    show(refusedPush)
    expect(await pushLines()).toEqual(["✓Resumed agents", `✕${notPushed}`])
    expect(pushButton()?.getAttribute("data-emphasis")).toBe("secondary")
    expect(exitButtons()).toHaveLength(0)
    cleanup()
    show({
      state: "running",
      rebase_panel: {
        state: PanelFinished,
        title: "Last rebase on main",
        steps: [...finishedSteps, { title: "Pushed", state: StepDone }],
      },
    })
    await screen.findByTestId("stats-line")
    expect(document.querySelector('[data-mock-part="panel"]')?.textContent).toBe(
      "Last rebase on main✓Resumed agents✓Pushed",
    )
    expect(pushButton()).toBeNull()
  })

  test("Push again lists the remote commits and posts only on confirm", async () => {
    const pushed = stubPush(theirs)
    try {
      show(refusedPush)
      let confirm = await openPushConfirm()
      expect(confirm.textContent).toContain("Push blog again?")
      expect(confirm.textContent).toContain(
        "Someone pushed 2 commits to blog after your last push. They are not on your local branch.",
      )
      expect(confirm.textContent).toContain(
        "gx force-pushes blog with --force-with-lease and overwrites these commits. Bring them into the branch yourself first if you want to keep them.",
      )
      expect(
        within(confirm)
          .getAllByRole("listitem")
          .map((li) => li.textContent),
      ).toEqual(theirs)
      expect(within(confirm).getByRole("button", { name: /^Cancel/ }).textContent).toBe("Cancel n")
      expect(within(confirm).getByRole("button", { name: /^Push again/ }).textContent).toBe(
        "Push again y",
      )
      fireEvent.click(within(confirm).getByRole("button", { name: /^Cancel/ }))
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
      expect(pushed()).toHaveLength(0)

      confirm = await openPushConfirm()
      fireEvent.click(within(confirm).getByRole("button", { name: /^Push again/ }))
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
      expect(pushed()).toHaveLength(1)
    } finally {
      vi.unstubAllGlobals()
    }
  })

  test("one remote commit is named in the singular, and a refused push changes nothing", async () => {
    stubPush(theirs.slice(0, 1), { refused: true, message: "the push was refused: stale info" })
    try {
      show(refusedPush)
      const confirm = await openPushConfirm()
      expect(confirm.textContent).toContain(
        "Someone pushed 1 commit to blog after your last push. It is not on your local branch.",
      )
      expect(confirm.textContent).toContain("overwrites this commit. Bring it into")
      fireEvent.click(within(confirm).getByRole("button", { name: /^Push again/ }))
      await waitFor(() => expect(confirm.textContent).toContain("the push was refused"))
      fireEvent.click(within(confirm).getByRole("button", { name: /^Cancel/ }))
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
      expect(await pushLines()).toEqual(["✓Resumed agents", `✕${notPushed}`])
      expect(pushButton()).toBeTruthy()
    } finally {
      vi.unstubAllGlobals()
    }
  })

  test("an abandoned rebase keeps its panel and has no buttons", async () => {
    const last = "Not rebased: the epic kept the old code"
    show({
      state: "running",
      rebase_panel: {
        state: PanelAbandoned,
        title: "Last rebase on main",
        steps: [...failedSteps, { title: last, state: StepNotStarted }],
      },
    })
    await screen.findByTestId("stats-line")
    const panel = document.querySelector<HTMLElement>('[data-mock-part="panel"]')
    expect(panel?.textContent).toBe(`Last rebase on main${failedLines.join("")}–${last}`)
    expect(await statsOf()).toContain("Running")
    expect(exitButtons()).toHaveLength(0)
  })
})

describe("Attach PR", () => {
  const ATTACH = { kind: "attach-pr", label: "Attach PR" }
  const MERGED_QUESTION = "This PR is already merged. Mark the epic merged?"
  const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })

  type Answer = (body: { confirm?: boolean }, detail: Partial<EpicDetail>) => unknown

  // `detail` is read on each page fetch, so a write that changes it shows on the refetch.
  function show(answer: Answer, over: Partial<EpicDetail> = {}) {
    const detail: Partial<EpicDetail> = { state: "awaiting-pr", pr_actions: [ATTACH], ...over }
    const posts: { url: string; body: { confirm?: boolean } }[] = []
    vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
      // The page posts other things on load; only the epic writes are the test's.
      if (!/^\/v1\/epics\/(attach-pr|mark-merged)$/.test(url)) return json({})
      if (!init?.body) return json({})
      const body = JSON.parse(String(init.body))
      posts.push({ url, body })
      return json(await answer(body, detail))
    })
    render("/e/gx:blog-impl", [], "loop", { detail })
    return { posts }
  }

  const merge = (detail: Partial<EpicDetail>) => {
    detail.pr_actions = []
  }
  const alreadyMerged: Answer = (body, detail) => {
    if (!body.confirm) return { refused: true, reason: "confirm-needed", message: MERGED_QUESTION }
    merge(detail)
    return { state: "merged" }
  }

  const attachButton = () => screen.findByRole<HTMLButtonElement>("button", { name: "Attach PR" })
  const headingFocused = () =>
    waitFor(() =>
      expect(document.activeElement).toBe(document.querySelector("[data-main-heading]")),
    )

  test("is a secondary button after Create PR, shown only with the attach action", async () => {
    const create = { kind: "create-pr", label: "Create PR" }
    render("/e/gx:blog-impl", [], "loop", { detail: { pr_actions: [create, ATTACH] } })
    const attach = await attachButton()
    expect(attach.getAttribute("data-emphasis")).toBe("secondary")
    expect(attach.previousElementSibling?.textContent).toBe("Create PR")
    cleanup()
    render("/e/gx:blog-impl", [], "loop", { detail: { pr_actions: [create] } })
    await screen.findByRole("button", { name: "Create PR" })
    expect(screen.queryByRole("button", { name: "Attach PR" })).toBeNull()
  })

  test("posts the address and state, spins while pending, and toasts a refusal", async () => {
    let answer!: (body: unknown) => void
    const { posts } = show(() => new Promise((resolve) => (answer = resolve)))
    const attach = await attachButton()
    fireEvent.click(attach)
    await waitFor(() => expect(attach.textContent).toBe("Attaching…"))
    expect(attach.disabled).toBe(true)
    expect(attach.querySelector(".chakra-spinner")).toBeTruthy()
    expect(posts).toEqual([
      { url: "/v1/epics/attach-pr", body: { address: "gx:blog-impl", state: "awaiting-pr" } },
    ])
    const message = "no PR found for branch blog-impl"
    await act(async () => answer({ refused: true, reason: "no-pr", message }))
    expect(showToast).toHaveBeenCalledWith({ type: "error", title: message })
    expect((await attachButton()).disabled).toBe(false)
    expect(screen.queryByRole("alertdialog")).toBeNull()
  })

  const adopt: Answer = (_, detail) => {
    detail.pr = { number: 7, url: "https://github.com/o/r/pull/7" } as EpicDetail["pr"]
    detail.pr_actions = []
    return { state: "adopted" }
  }
  const prButtonFocused = async () => {
    const pr = await screen.findByRole("button", { name: "PR #7" })
    await waitFor(() => expect(document.activeElement).toBe(pr))
  }

  test("an open PR shows the PR button with the focus on it", async () => {
    show(adopt)
    fireEvent.click(await attachButton())
    await prButtonFocused()
    expect(screen.queryByRole("button", { name: "Attach PR" })).toBeNull()
  })

  // A PR opened while the question is up wins over the merged one, so the confirm adopts it.
  test("a confirmed attach that adopts an open PR focuses the PR button", async () => {
    const { posts } = show((body, detail) =>
      body.confirm ? adopt(body, detail) : alreadyMerged(body, detail),
    )
    fireEvent.click(await attachButton())
    const confirm = await screen.findByRole("alertdialog")
    fireEvent.click(within(confirm).getByRole("button", { name: /^Mark as merged/ }))
    await prButtonFocused()
    expect(posts.map((p) => p.body.confirm)).toEqual([undefined, true])
  })

  test.each(["Escape", "Cancel"])(
    "a merged PR asks first, and %s returns to Attach PR with no second post",
    async (how) => {
      const { posts } = show(alreadyMerged)
      const attach = await attachButton()
      fireEvent.click(attach)
      const confirm = await screen.findByRole("alertdialog")
      expect(confirm.getAttribute("aria-label")).toBe(MERGED_QUESTION)
      expect(within(confirm).getByRole("button", { name: /^Mark as merged/ })).toBeTruthy()
      const cancel = within(confirm).getByRole("button", { name: /^Cancel/ })
      await waitFor(() => expect(document.activeElement).toBe(cancel))
      if (how === "Escape") fireEvent.keyDown(cancel, { key: "Escape" })
      else fireEvent.click(cancel)
      await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
      await waitFor(() => expect(document.activeElement).toBe(attach))
      expect(posts).toHaveLength(1)
    },
  )

  test("confirming a merged PR posts the confirm flag and focuses the heading", async () => {
    const { posts } = show(alreadyMerged)
    fireEvent.click(await attachButton())
    const confirm = await screen.findByRole("alertdialog")
    fireEvent.click(within(confirm).getByRole("button", { name: /^Mark as merged/ }))
    await waitFor(() => expect(screen.queryByRole("button", { name: "Attach PR" })).toBeNull())
    await headingFocused()
    expect(posts.map((p) => p.body.confirm)).toEqual([undefined, true])
  })

  test("after the action row's Mark as merged the focus is on the heading", async () => {
    show(
      (_, detail) => {
        merge(detail)
        return { merged: true }
      },
      { pr_actions: [{ kind: "mark-merged", label: "Mark as merged" }] },
    )
    fireEvent.click(await screen.findByRole("button", { name: "Mark as merged" }))
    const confirm = await screen.findByRole("alertdialog")
    fireEvent.click(within(confirm).getByRole("button", { name: /^Mark as merged/ }))
    await waitFor(() => expect(screen.queryByRole("button", { name: "Mark as merged" })).toBeNull())
    await headingFocused()
  })

  test("on a phone Attach PR wraps with the action row", async () => {
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }))
    render("/e/gx:blog-impl", [], "loop", { detail: { pr_actions: [ATTACH] } })
    const attach = await attachButton()
    const bar = attach.parentElement!
    expect(bar.parentElement?.getAttribute("data-mock-part")).toBe("actions")
    expect(getComputedStyle(bar).flexWrap).toBe("wrap")
    expect(getComputedStyle(attach).height).toBe("44px")
  })
})
