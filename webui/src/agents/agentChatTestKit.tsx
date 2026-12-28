import { useState } from "react"
import { act, cleanup, screen, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { PostAnswer } from "../design/prompt"
import type { SessionChatResponse, SessionInfo } from "../generated/server"
import { SubagentOriginContext } from "../subagentOrigin"
import { renderThemed } from "../ui/render"
import { AgentChat } from "./AgentChat"
import { useAgentChatView } from "./useAgentChatView"

// Call once at the top of each AgentChat test file.
export function installAgentChatHooks() {
  afterEach(() => {
    cleanup()
    localStorage.clear()
  })
}

export const session = (over: Partial<SessionInfo> = {}): SessionInfo => ({
  id: "s-a",
  project: "gx",
  dir: "/x",
  harness: "claude",
  ticket: "gx:a/01",
  design: true,
  status: { state: "idle" },
  status_changed_at: new Date().toISOString(),
  run_started_at: new Date().toISOString(),
  unread: {},
  actionable: {},
  auto_advance: true,
  auto_queue: false,
  cost_orange_limit: 5,
  cost_red_limit: 15,
  ...over,
})

export const chat = (over: Partial<SessionChatResponse> = {}): SessionChatResponse => ({
  conversation_id: "c1",
  messages: [
    {
      id: "m1",
      role: "agent",
      kind: "text",
      text: "hello there",
      at: new Date().toISOString(),
    },
  ],
  questions: [],
  links: [],
  ...over,
})

type Shown = { session: SessionInfo; chat: SessionChatResponse }

function Holder({
  initial,
  refetch,
  post,
  register,
}: {
  initial: Shown
  refetch: () => void
  post?: PostAnswer
  register: (set: (change: (now: Shown) => Shown) => void) => void
}) {
  const [now, set] = useState(initial)
  register(set)
  const view = useAgentChatView({ session: now.session, chat: now.chat, refetch, post })
  return <AgentChat session={now.session} chat={now.chat} refetch={refetch} view={view} />
}

export function render(
  s: SessionInfo,
  c: SessionChatResponse,
  post?: PostAnswer,
  refetch: () => void = () => {},
  origin?: string,
) {
  const state = {
    snapshot: { sessions: [s] },
    connected: true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  // One mounted tree whose chat changes in place, so a new card id exercises the key and not a fresh mount.
  let setShown: (change: (now: Shown) => Shown) => void = () => {}
  const router = createMemoryRouter([
    {
      path: "/",
      element: (
        <SubagentOriginContext.Provider value={origin}>
          <Holder
            initial={{ session: s, chat: c }}
            refetch={refetch}
            post={post}
            register={(set) => {
              setShown = set
            }}
          />
        </SubagentOriginContext.Provider>
      ),
    },
  ])
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  return {
    rerender: (next: SessionChatResponse) => act(() => setShown((now) => ({ ...now, chat: next }))),
    switchTo: (next: SessionInfo) => act(() => setShown((now) => ({ ...now, session: next }))),
  }
}

export const round = (title = "Which way?") => [
  {
    label: "1",
    title,
    body: title,
    kind: "options" as const,
    options: [{ id: "a", label: "Alpha" }],
  },
]

export const submitButton = () =>
  screen.getByRole("button", { name: "Submit" }) as HTMLButtonElement

export const segment = (name: string | RegExp) =>
  within(screen.getByRole("group", { name: "View" })).getByRole("button", { name })
export const pressed = (name: string | RegExp) => segment(name).getAttribute("aria-pressed")
