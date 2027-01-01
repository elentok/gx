// @vitest-environment jsdom
import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ResumeSession } from "../design/open"
import type { Chat } from "../generated/closedchat"
import type { SessionChatMessage, SessionResult } from "../generated/server"
import { agentsRoutes } from "../agents/agentsRoutes"
import { shellRoutes } from "../shell/shellRoutes"
import { closedchatsRoutes } from "./closedchatsRoutes"
import { renderThemed } from "../ui/render"
import { CoarsePointerContext } from "../useWide"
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

/** A resolve request's body; a relative candidate is found only when it names a folder. */
type Resolve = { dir?: string; candidates: string[] }

function resolved({ dir, candidates }: Resolve) {
  return {
    files: candidates.map((c) => {
      const path = c.startsWith("/") ? c : dir && `${dir}/${c}`
      if (!path) return { candidate: c, verdict: "missing" }
      return { candidate: c, verdict: "found", path, kind: c.endsWith(".png") ? "image" : "code" }
    }),
  }
}

/**
 * Serves the list, the transcript and the file resolves, and returns the bodies of the resolves.
 * The first `failures` transcript reads fail.
 */
function serve(messages: SessionChatMessage[], failures = 0, chat: object = CHAT) {
  let left = failures
  const resolves: Resolve[] = []
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input)
    if (url === "/v1/hosted-files/resolve") {
      const body = JSON.parse(String(init?.body)) as Resolve
      resolves.push(body)
      return json(resolved(body))
    }
    if (url.startsWith("/v1/sessions/closed/transcript?chat=chat-1")) {
      if (left-- > 0) return new Response("boom", { status: 500 })
      return json({ conversation_id: "conv-2", messages, questions: [] })
    }
    if (url.startsWith("/v1/sessions/closed?")) return json([chat])
    if (url.startsWith("/v1/projects/worktrees"))
      return json([{ project: "gx", root: "/src/gx", worktrees: [] }])
    return new Response("not found", { status: 404 })
  })
  return resolves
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

function renderChat(resume?: ResumeSession, { touch = false } = {}) {
  const router = createMemoryRouter(
    shellRoutes(
      { resume, closedChats: async () => [CHAT], followUps: async () => ({}) as never },
      closedchatsRoutes,
      agentsRoutes,
    ),
    { initialEntries: ["/closed-chats/chat-1?q=cookie"] },
  )
  const page = (
    <ConnectionContext.Provider value={fakeConnection()}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>
  )
  renderThemed(
    touch ? (
      <CoarsePointerContext.Provider value={true}>{page}</CoarsePointerContext.Provider>
    ) : (
      page
    ),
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

/** jsdom loads no image, and a picture shows only once it has loaded. */
function loadImages() {
  vi.stubGlobal(
    "Image",
    class {
      onload?: () => void
      set src(_: string) {
        queueMicrotask(() => this.onload?.())
      }
    },
  )
}

const pressEscape = () => act(async () => void fireEvent.keyDown(document.body, { key: "Escape" }))

const fileLink = (name: RegExp) => screen.findByRole("link", { name })

test("file names are links found in the chat's folder, and a reply shows its picture", async () => {
  loadImages()
  const resolves = serve(
    [msg("1", "see shots/a.png"), msg("2", "read notes/todo.md", { role: "user" })],
    0,
    { ...CHAT, dir: "/src/repo" },
  )
  renderChat()

  expect(await screen.findByRole("button", { name: "Image 1 of 1" })).toBeTruthy()
  expect(await fileLink(/shots\/a\.png/)).toBeTruthy()
  expect(await fileLink(/notes\/todo\.md/)).toBeTruthy()
  expect(resolves.map((r) => r.dir)).toEqual(resolves.map(() => "/src/repo"))
})

test("a chat with no folder sends none and still links an absolute path", async () => {
  const resolves = serve([msg("1", "see /abs/log.txt and notes/todo.md")])
  renderChat()

  expect(await fileLink(/\/abs\/log\.txt/)).toBeTruthy()
  expect(screen.queryByRole("link", { name: /todo\.md/ })).toBeNull()
  expect(resolves.filter((r) => "dir" in r)).toEqual([])
})

test("Escape closes the picture viewer first, then goes back to the list", async () => {
  loadImages()
  serve([msg("1", "see /abs/a.png")])
  const router = renderChat()
  const before = "/closed-chats/chat-1?q=cookie"
  fireEvent.click(await screen.findByRole("button", { name: "Image 1 of 1" }))
  expect(await screen.findByRole("dialog")).toBeTruthy()

  await pressEscape()
  expect(screen.queryByRole("dialog")).toBeNull()
  expect(where(router)).toBe(before)

  await pressEscape()
  expect(where(router)).toBe("/closed-chats?q=cookie")
})

test("Escape closes the phone file sheet first, then goes back to the list", async () => {
  serve([msg("1", "see /abs/log.txt")])
  const router = renderChat(undefined, { touch: true })
  const link = await fileLink(/log\.txt/)
  await act(async () => void fireEvent.click(link))
  const sheet = () => document.querySelector("[data-file-sheet]")
  expect(sheet()).not.toBeNull()

  await pressEscape()
  expect(sheet()).toBeNull()
  expect(where(router)).toBe("/closed-chats/chat-1?q=cookie")

  await pressEscape()
  expect(where(router)).toBe("/closed-chats?q=cookie")
})

test("Escape closes a file hover card first, then goes back to the list", async () => {
  serve([msg("1", "see /abs/log.txt")])
  const router = renderChat()
  const link = await fileLink(/log\.txt/)
  const card = () => document.querySelector('[data-file-hover-card][data-state="open"]')
  fireEvent.pointerEnter(link)
  // The card hears Escape only once it has this style, a frame after it shows.
  await vi.waitFor(() => expect(card()?.getAttribute("style")).toContain("--layer-index"))

  await pressEscape()
  await vi.waitFor(() => expect(card()).toBeNull())
  expect(where(router)).toBe("/closed-chats/chat-1?q=cookie")

  await pressEscape()
  expect(where(router)).toBe("/closed-chats?q=cookie")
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
