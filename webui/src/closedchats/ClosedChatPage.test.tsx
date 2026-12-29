// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ResumeSession } from "../design/open"
import type { Chat } from "../generated/closedchat"
import type { SessionChatMessage, SessionResult } from "../generated/server"
import { appRoutes } from "../routes"
import { renderThemed } from "../ui/render"
import { WriteError } from "../useWrite"

const CHAT: Chat = {
  id: "chat-1",
  title: "Fix the login",
  project: "gx",
  harness: "claude",
  state: "Removed",
  closed_at: new Date(Date.now() - 5 * 60_000).toISOString(),
  conversations: ["conv-1", "conv-2"],
}

const msg = (id: string, text: string, extra: Partial<SessionChatMessage> = {}) =>
  ({ id, role: "agent", kind: "text", text, at: "", ...extra }) as SessionChatMessage

const MESSAGES = [
  msg("1", "first answer"),
  msg("2", "New conversation", { kind: "conversation" }),
  msg("3", "", {
    kind: "tools",
    tool_count: 1,
    subagent_calls: [
      { call_id: "a", index: 0, type: "Explore", description: "look around", state: "no_record" },
    ],
    calls: ["Agent look around"],
  }),
  msg("4", "last answer"),
]

const json = (body: unknown) => new Response(JSON.stringify(body))

/** Serves the list and the transcript; the first `failures` transcript reads fail. */
function serve(messages: SessionChatMessage[], failures = 0, chat: object = CHAT) {
  let left = failures
  vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
    const url = String(input)
    if (url.startsWith("/v1/sessions/closed/transcript?chat=chat-1")) {
      if (left-- > 0) return new Response("boom", { status: 500 })
      return json({ conversation_id: "conv-2", messages, questions: [] })
    }
    if (url.startsWith("/v1/sessions/closed?")) return json([chat])
    if (url.startsWith("/v1/projects/worktrees"))
      return json([{ project: "gx", root: "/src/gx", worktrees: [] }])
    return new Response("not found", { status: 404 })
  })
}

function fakeConnection() {
  const state = { tick: 0, connected: true, loadedOnce: true, streams: 0 } as ConnectionState
  return {
    subscribe: () => () => {},
    getState: () => state,
    onEvent: () => () => {},
    refresh: () => {},
  } as unknown as Connection
}

function renderChat(resume?: ResumeSession) {
  const router = createMemoryRouter(
    appRoutes({ resume, closedChats: async () => [CHAT], followUps: async () => ({}) as never }),
    { initialEntries: ["/closed-chats/chat-1?q=cookie"] },
  )
  renderThemed(
    <ConnectionContext.Provider value={fakeConnection()}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
  return router
}

const where = (router: ReturnType<typeof renderChat>) =>
  router.state.location.pathname + router.state.location.search

const restore = () => screen.getByRole<HTMLButtonElement>("button", { name: "Restore" })

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  sessionStorage.clear()
})

test("a chat at its own address shows its header and messages, read-only", async () => {
  serve(MESSAGES)
  renderChat()

  expect(await screen.findByText("last answer")).toBeTruthy()
  expect(screen.getByRole("heading", { name: "Fix the login" })).toBeTruthy()
  expect(screen.getByText("gx · Claude · Removed 5 minutes ago")).toBeTruthy()
  expect(screen.getByText("first answer")).toBeTruthy()
  expect(screen.getByText("New conversation")).toBeTruthy()
  expect(screen.getByText(/look around/)).toBeTruthy()
  expect(screen.queryByRole("link", { name: /look around/ })).toBeNull()
  expect(screen.queryByRole("textbox")).toBeNull()
})

test("the header of a chat with no project does not start with a separator", async () => {
  serve(MESSAGES, 0, { ...CHAT, project: "" })
  renderChat()

  const line = await screen.findByText(/Removed 5 minutes ago/)
  expect(line.textContent).toBe("Claude · Removed 5 minutes ago")
})

test("a long chat opens at the newest message and reaches the first", async () => {
  vi.spyOn(Element.prototype, "scrollHeight", "get").mockReturnValue(1000)
  const scrolled = vi.spyOn(Element.prototype, "scrollTop", "set")
  serve(Array.from({ length: 100 }, (_, i) => msg(String(i), `message ${i}`)))
  renderChat()

  expect(await screen.findByText("message 99")).toBeTruthy()
  expect(scrolled).toHaveBeenCalledWith(1000)
  expect(screen.queryByText("message 0")).toBeNull()

  fireEvent.click(screen.getByRole("button", { name: /Show .* earlier messages/ }))

  expect(screen.getByText("message 0")).toBeTruthy()
})

test("a failed load offers Retry, and Escape goes back to the list with its query", async () => {
  serve(MESSAGES, 1)
  const router = renderChat()

  expect(await screen.findByText("Could not load the chat")).toBeTruthy()
  expect(screen.getByRole("button", { name: "← Closed chats" })).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  expect(await screen.findByText("last answer")).toBeTruthy()

  await act(async () => {
    fireEvent.keyDown(document.body, { key: "Escape" })
  })

  expect(where(router)).toBe("/closed-chats?q=cookie")
})

test("Escape aimed inside the Scratchpad stays on the chat", async () => {
  serve(MESSAGES)
  const router = renderChat()
  await screen.findByText("last answer")
  const before = where(router)
  const pad = document.createElement("div")
  pad.setAttribute("data-scratchpad", "")
  document.body.append(pad)

  await act(async () => void fireEvent.keyDown(pad, { key: "Escape" }))

  expect(where(router)).toBe(before)
  pad.remove()
})

test("the back link goes to the list with its query, and a row opens the chat again", async () => {
  serve(MESSAGES, 1)
  const router = renderChat()
  await screen.findByText("Could not load the chat")

  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "← Closed chats" }))
  })
  expect(where(router)).toBe("/closed-chats?q=cookie")

  await act(async () => {
    fireEvent.click(await screen.findByRole("button", { name: /Fix the login/ }))
  })
  expect(where(router)).toBe("/closed-chats/chat-1?q=cookie")
})

test("a refused Restore says why on the page until a second try succeeds", async () => {
  serve(MESSAGES)
  let answer: (res: SessionResult) => void = () => {}
  const resume = vi.fn<ResumeSession>(() => new Promise((resolve) => (answer = resolve)))
  const router = renderChat(resume)
  await screen.findByText("last answer")

  fireEvent.click(restore())
  await act(async () =>
    answer({ refused: true, reason: "session-live", message: "already running" }),
  )

  expect(screen.getByRole("alert").textContent).toBe("already running")
  expect(restore().disabled).toBe(false)

  fireEvent.click(restore())
  expect(screen.queryByRole("alert")).toBeNull()
  await act(async () => answer({ refused: false, session: { id: "s-9" } } as SessionResult))

  expect(where(router)).toBe("/agents/s-9")
})

test("a chat whose folder is gone picks a new one in a dialog; Escape stays on the page", async () => {
  serve(MESSAGES)
  const resume = vi.fn<ResumeSession>(async (body) =>
    body.dir
      ? ({ refused: false, session: { id: "s-9" } } as SessionResult)
      : ({ refused: true, reason: "dir-gone", gone_dir: "/src/gone" } as SessionResult),
  )
  const router = renderChat(resume)
  await screen.findByText("last answer")

  await act(async () => void fireEvent.click(restore()))
  expect(screen.getByRole("dialog", { name: "Restore Fix the login" })).toBeTruthy()
  expect(screen.queryByRole("alert")).toBeNull()

  await act(async () => void fireEvent.keyDown(document.body, { key: "Escape" }))
  expect(screen.queryByRole("dialog")).toBeNull()
  expect(screen.queryByRole("alert")).toBeNull()
  expect(where(router)).toBe("/closed-chats/chat-1?q=cookie")
  expect(document.activeElement).toBe(restore())

  await act(async () => void fireEvent.click(restore()))
  await act(
    async () =>
      void fireEvent.click(
        within(screen.getByRole("dialog")).getByRole("button", { name: "Restore" }),
      ),
  )

  expect(resume).toHaveBeenLastCalledWith(expect.objectContaining({ id: "chat-1", dir: "/src/gx" }))
  expect(where(router)).toBe("/agents/s-9")
})

test("a failed launch shows the server's error on the page", async () => {
  serve(MESSAGES)
  renderChat(async () => {
    throw new WriteError("claude did not start")
  })
  await screen.findByText("last answer")

  await act(async () => {
    fireEvent.click(restore())
  })

  expect(screen.getByRole("alert").textContent).toBe("claude did not start")
})

test("a chat whose project is gone has Restore disabled, with the reason", async () => {
  serve(MESSAGES, 0, { ...CHAT, project: "old-site", project_gone: true })
  renderChat()
  await screen.findByText("last answer")

  expect(restore().disabled).toBe(true)
  expect(
    screen.getByText("Cannot restore: the project “old-site” is no longer in gx."),
  ).toBeTruthy()
})

test("a chat with no project has Restore disabled, with the reason", async () => {
  serve(MESSAGES, 0, { ...CHAT, project: "", project_gone: true })
  renderChat()
  await screen.findByText("last answer")

  expect(restore().disabled).toBe(true)
  expect(screen.getByRole("alert").textContent).toBe(
    "Cannot restore: this chat belongs to no project in gx.",
  )
})

test("Restore is disabled while in flight and then opens the chat", async () => {
  serve(MESSAGES)
  let answer: (res: SessionResult) => void = () => {}
  const resume = vi.fn<ResumeSession>(() => new Promise((resolve) => (answer = resolve)))
  const router = renderChat(resume)
  await screen.findByText("last answer")

  fireEvent.click(restore())
  expect(restore().disabled).toBe(true)
  fireEvent.click(restore())
  expect(resume).toHaveBeenCalledTimes(1)
  expect(resume).toHaveBeenCalledWith(expect.objectContaining({ id: "chat-1" }))

  await act(async () => answer({ refused: false, session: { id: "s-9" } } as SessionResult))

  expect(where(router)).toBe("/agents/s-9")
})
