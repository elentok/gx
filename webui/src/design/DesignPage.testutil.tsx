// The Design page harness its test files share.
import { act, screen, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type {
  EpicDetail,
  EpicDetailRow,
  EpicList,
  EpicListRow,
  MapStep,
  SessionInfo,
  SessionRoundCard,
} from "../generated/server"
import { agentsRoutes } from "../agents/agentsRoutes"
import { epicRoutes } from "../epic/epicRoutes"
import { epicsRoutes } from "../epics/epicsRoutes"
import { initiativesRoutes } from "../initiatives/initiativesRoutes"
import type { RouteFetchers } from "../routes"
import { shellRoutes } from "../shell/shellRoutes"
import { designRoutes } from "./designRoutes"
import { roundCards } from "./roundFixture"
import { renderThemed } from "../ui/render"

const hoursAgo = (h: number) => new Date(Date.now() - h * 3_600_000).toISOString()

export const map = (name: string, over: Partial<EpicListRow> = {}): EpicListRow => ({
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

export const session = (name: string, over: Partial<SessionInfo> = {}): SessionInfo => ({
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
  cost_orange_limit: 5,
  cost_red_limit: 15,
  ...over,
})

export const STEPS: [string, string][] = [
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
export const stepsAt = (current: number): MapStep[] =>
  STEPS.map(([step, label], i) => ({
    step,
    label,
    state: i < current ? "done" : i === current ? "current" : "todo",
  }))

export const ticketRow = (
  n: string,
  title: string,
  over: Partial<EpicDetailRow> = {},
): EpicDetailRow => ({
  address: `gx:a/${n}`,
  title,
  rendered_status: "open",
  ...over,
})

export const detailOf = (over: Partial<EpicDetail> = {}): EpicDetail => ({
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

export function render(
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
    shellRoutes(
      {
        epicList: async () => list,
        epic: async () => ({ kind: "ok", detail }),
        ...fetchers,
      },
      designRoutes,
      // The pages a Design page's buttons lead to.
      epicsRoutes,
      epicRoutes,
      agentsRoutes,
      initiativesRoutes,
    ),
    { initialEntries: [path] },
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  const setSnapshot = (snapshot: Partial<NonNullable<ConnectionState["snapshot"]>>) => {
    state = { ...state, snapshot } as unknown as ConnectionState
    act(() => {
      for (const fn of listeners) fn()
    })
  }
  const setSessions = (next: SessionInfo[]) => setSnapshot({ sessions: next })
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
  return Object.assign(router, { setSessions, setSnapshot, emit, tick })
}

export const progress = async () => within(await screen.findByRole("region", { name: "Progress" }))

export const onPhone = async (body: () => Promise<void>) => {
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
export const progressRegion = () => screen.findByRole("region", { name: "Progress" })
export const sheet = () => screen.queryByRole("dialog", { name: "Design progress steps" })

export const roundChat = (round: unknown[] | null): RouteFetchers => ({
  chat: async () => ({
    kind: "ok",
    detail: {
      conversation_id: "c1",
      messages: [],
      questions: roundCards(round as SessionRoundCard[] | null),
    } as never,
  }),
})
export const askCard = {
  label: "1",
  title: "T1",
  body: "Body 1?",
  kind: "options",
  options: [{ id: "a", label: "Alpha" }],
}
