// The Stats page harness its test files share.
import { screen } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { EpicList } from "../generated/server"
import { shellRoutes } from "../shell/shellRoutes"
import { statsRoutes } from "./statsRoutes"
import { renderThemed } from "../ui/render"
import type { FetchStats, Stats } from "./stats"
import type { FetchStatsPins, PostStatsPin } from "./statsPins"

export const state: ConnectionState = {
  snapshot: undefined as unknown as ConnectionState["snapshot"],
  connected: true,
  loadedOnce: true,
  liveSnapshot: true,
  tick: 0,
  streams: 0,
}

export function eventConn() {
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

export const days = ["2026-10-21", "2026-10-22", "2026-10-23"]

const noRunsPoint = () => ({ passed: 0, failed: 0, failed_tests: 0 })
const noRuns = () => ({ days: days.map(noRunsPoint), range: noRunsPoint() })
const noCost = () => ({
  cost_by_step: {
    grilling: 0,
    worktree: 0,
    plan: 0,
    build: 0,
    check: 0,
    deliver: 0,
    no_step: 0,
  },
  total_cost: 0,
  subagent_cost: 0,
})

export const statsOf = (
  over: Partial<Stats["throughput"]> = {},
  extra: Partial<Stats> = {},
): Stats => ({
  range: 30,
  days,
  throughput: {
    tickets_merged: [1, 2, 3],
    epics_merged: [0, 1, 0],
    designs_completed: [2, 0, 1],
    lines_added: [10, 20, 30],
    lines_removed: [1, 2, 3],
    follow_ups_created: [1, 0, 1],
    follow_ups_finished: [0, 2, 0],
    waiting_for_design: [4, 5, 7],
    forks_code_review: [1, 0, 2],
    forks_verify: [0, 1, 0],
    forks_other: [3, 0, 1],
    small_tasks: {
      days: days.map(() => ({
        ...noCost(),
        delivered: 0,
        stopped: 0,
        without_agent_time: 0,
        no_data: true,
      })),
      range: { ...noCost(), delivered: 0, stopped: 0, questions_total: 0 },
    },
    ...over,
  },
  cost: { groups: [], sources: [], partial: false },
  friction: { pause_reasons: [], pauses_by_reason: [], run_events: [], pause_endings: [] },
  launch: { count: 0, target_ms: 15000, days: [], step_median_ms: {} },
  grilling: { words: [], questions: [], epic_avg: [], epic_max: [] },
  designs: {
    rows: [],
    medians: { spec: {}, claim_check: {}, review: {}, ticket_writing: {}, faults: {}, quality: {} },
    writer_medians: {},
    before_change: {
      designs: 0,
      medians: {
        spec: {},
        claim_check: {},
        review: {},
        ticket_writing: {},
        faults: {},
        quality: {},
      },
      writer_medians: {},
    },
  },
  claude_spend: { has_samples: false, currency: "", days: [], sum: 0, average: 0 },
  claude_usage: { days: [] },
  tokens_spend: { days: [], groups: [] },
  limit_burn: {
    claude_5h: { days: [], sum: 0, average: 0 },
    claude_weekly: { days: [], sum: 0, average: 0 },
    codex_5h: { days: [], sum: 0, average: 0 },
    codex_weekly: { days: [], sum: 0, average: 0 },
  },
  mental_health: { break_starts: [0, 0, 0], break_unlocks: [0, 0, 0], bedtime_unlocks: [0, 0, 0] },
  checks: { changed: noRuns(), auto: noRuns(), full: noRuns() },
  web_performance: {
    hard_loads: [],
    route_changes: [],
    trend: [],
    slowest_routes: [],
    why_slow: [],
    poor_inp: { count: 0, top_actions: [] },
    dev_hidden: false,
  },
  ...extra,
})

const epicList = async (): Promise<EpicList> => ({
  epics: [
    {
      address: "gx:a",
      project: "gx",
      name: "a",
      kind: "loop",
      state: "ready",
      done: 0,
      total: 1,
      queued: false,
      queueable: true,
      blockers: [],
      created_at: "2026-10-01T00:00:00Z",
    },
    {
      address: "web:b",
      project: "web",
      name: "b",
      kind: "loop",
      state: "ready",
      done: 0,
      total: 1,
      queued: false,
      queueable: true,
      blockers: [],
      created_at: "2026-10-01T00:00:00Z",
    },
  ],
  follow_ups: [],
})

export const pinsOf =
  (...ids: string[]): FetchStatsPins =>
  async () => ({ ids })

export const never = () => new Promise<never>(() => {})

export const cardEl = async (title: string) => {
  return (await screen.findByText(title)).closest<HTMLElement>("[data-tone]")!
}

export const amount = (value: number, no_data = false) => ({ value, no_data })

type Series = { tokens: ReturnType<typeof amount>[]; spend: ReturnType<typeof amount>[] }
export const costOf = (groups: Record<string, Series>) => ({
  groups: Object.entries(groups).map(([group, v]) => ({ group, ...v, harness: [] })),
  sources: [],
  partial: false,
})

export function renderStats(
  fetchStats: FetchStats,
  path = "/stats/throughput",
  conn: Connection = eventConn().conn,
  {
    statsPins = pinsOf(),
    postStatsPin = async () => {},
  }: { statsPins?: FetchStatsPins; postStatsPin?: PostStatsPin } = {},
) {
  const router = createMemoryRouter(
    shellRoutes({ stats: fetchStats, epicList, statsPins, postStatsPin }, statsRoutes),
    { initialEntries: [path] },
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  return router
}
