import { cleanup, fireEvent, screen, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { MapStep, SessionInfo } from "../generated/server"
import { renderThemed } from "../ui/render"
import { designModel } from "./model"
import { SteppedPage, type SteppedPageProps } from "./SteppedPage"

afterEach(cleanup)

const STEPS: MapStep[] = [
  { step: "scan", label: "Scan", state: "done" },
  { step: "review", label: "Review", state: "current" },
  { step: "approve", label: "Approve", state: "todo" },
  { step: "apply", label: "Apply", state: "todo" },
  { step: "done", label: "Done", state: "todo" },
]

// One stable state object: a store that returns a fresh one per read loops useSyncExternalStore.
const state = {
  snapshot: { sessions: [] },
  connected: true,
  loadedOnce: true,
  tick: 0,
} as unknown as ConnectionState
const conn = {
  getState: () => state,
  subscribe: () => () => {},
  onEvent: () => () => {},
  refresh: () => {},
} as unknown as Connection

const model = designModel({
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
  steps: STEPS,
})

function render(over: Partial<SteppedPageProps> = {}) {
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <SteppedPage
        address="gx:a"
        title="gx"
        icon={null}
        wide
        model={model}
        live={[]}
        actions={{ open: vi.fn(async () => ({})) }}
        startLabel="Start design session"
        working={() => ({})}
        designMenu={() => <button type="button">More actions</button>}
        {...over}
      />
    </ConnectionContext.Provider>,
  )
}

test("a Design model renders its title, its steps, the Start button and the page menu", async () => {
  const open = vi.fn(async () => ({}))
  render({ actions: { open } })
  expect(screen.getByText("gx")).toBeTruthy()
  const progress = screen.getByRole("region", { name: "Progress" })
  for (const s of STEPS) expect(progress.textContent).toContain(s.label)
  fireEvent.click(screen.getByRole("button", { name: "Start design session" }))
  expect(open).toHaveBeenCalledWith({ epic: "gx:a" })
  expect(screen.getByRole("button", { name: "More actions" })).toBeTruthy()
})

test("a live session's header holds no model", async () => {
  const live = {
    id: "t-1",
    project: "gx",
    dir: "/w",
    harness: "claude",
    model: "claude-opus-5",
    effort: "high",
    status: { state: "idle" },
  } as unknown as SessionInfo
  render({
    live: [live],
    actions: { open: async () => ({}), fetchChat: async () => ({}) as never },
  })
  await screen.findByRole("heading", { name: "gx" })
  expect(screen.queryByTestId("page-header-meta")?.textContent ?? "").not.toContain("Opus")
  expect(screen.getByTestId("page-header-subtitle").textContent).not.toContain("Opus")
})

test("a status view opens first and the frame's switch swaps it with the chat", () => {
  render({ status: <p>status cards</p> })
  const switcher = within(screen.getByRole("group", { name: "Writing view" }))
  expect(screen.getByRole("region", { name: "Writer status" }).textContent).toContain(
    "status cards",
  )
  expect(switcher.queryByRole("button", { name: /^Questions/ })).toBeNull()
  fireEvent.click(switcher.getByRole("button", { name: "Chat" }))
  expect(screen.getByRole("region", { name: "Chat" })).toBeTruthy()
  expect(screen.queryByText("status cards")).toBeNull()
  fireEvent.click(switcher.getByRole("button", { name: "Status" }))
  expect(screen.getByText("status cards")).toBeTruthy()
})

test("the optional slots render only when given", () => {
  render()
  expect(screen.queryByText(" · On hold")).toBeNull()
  cleanup()
  render({
    subtitleSuffix: " · On hold",
    chatTop: () => <p>chat top</p>,
  })
  expect(screen.getByText("chat top")).toBeTruthy()
  expect(screen.getByTestId("page-header-subtitle").textContent).toContain("On hold")
})
