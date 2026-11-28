import { useState } from "react"
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { PostAnswer } from "../design/prompt"
import {
  BlockingDraft,
  BlockingStarting,
  CardSourceClaudeDialog,
  CardSourceCodex,
  CardSourcePermission,
  SessionNoticeNoComposerMarker,
  type QuestionCard,
  type SessionChatResponse,
  type SessionFailure,
  type SessionInfo,
  type SessionResult,
} from "../generated/server"
import { roundCards } from "../design/roundFixture"
import { SubagentOriginContext } from "../subagentOrigin"
import { renderThemed } from "../ui/render"
import { AgentChat } from "./AgentChat"

afterEach(() => {
  cleanup()
  localStorage.clear()
})

const session = (over: Partial<SessionInfo> = {}): SessionInfo => ({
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
  ...over,
})

const chat = (over: Partial<SessionChatResponse> = {}): SessionChatResponse => ({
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
  ...over,
})

function Holder({
  session,
  initial,
  refetch,
  post,
  register,
}: {
  session: SessionInfo
  initial: SessionChatResponse
  refetch: () => void
  post?: PostAnswer
  register: (set: (next: SessionChatResponse) => void) => void
}) {
  const [now, set] = useState(initial)
  register(set)
  return <AgentChat session={session} chat={now} refetch={refetch} post={post} />
}

function render(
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
  let setChat: (next: SessionChatResponse) => void = () => {}
  const router = createMemoryRouter([
    {
      path: "/",
      element: (
        <SubagentOriginContext.Provider value={origin}>
          <Holder
            session={s}
            initial={c}
            refetch={refetch}
            post={post}
            register={(set) => {
              setChat = set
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
  return { rerender: (next: SessionChatResponse) => act(() => setChat(next)) }
}

test("a busy session shows a plain Working row", async () => {
  render(session({ status: { state: "working" } }), chat())
  expect(await screen.findByText("Working")).toBeTruthy()
})

test("an older Codex session names its shell call in flight", async () => {
  render(
    session({ status: { state: "working" } }),
    chat({
      current: { kind: "shell", label: "make test" },
      others: [{ kind: "search", label: "foo" }],
    }),
  )
  expect((await screen.findByRole("status")).textContent).toMatch(
    /Working · running shell: make test/,
  )
  expect(screen.getByRole("button", { name: "(+1 more)" })).toBeTruthy()
})

const round = (title = "Which way?") => [
  {
    label: "1",
    title,
    body: title,
    kind: "options" as const,
    options: [{ id: "a", label: "Alpha" }],
  },
]
const submitButton = () => screen.getByRole("button", { name: "Submit" }) as HTMLButtonElement

test("a card shows the sheet, and Submit waits for every answer", async () => {
  render(session(), chat({ questions: roundCards(round()) }))
  expect(await screen.findByText("Which way?")).toBeTruthy()
  expect(screen.queryByRole("group", { name: "View" })).toBeNull()
  expect(submitButton().disabled).toBe(true)
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  expect(submitButton().disabled).toBe(false)
})

test("Huh? shows on a printed round only", async () => {
  const cards = roundCards(round())
  render(session(), chat({ questions: cards }))
  expect(await screen.findByRole("button", { name: "Huh?" })).toBeTruthy()
  cleanup()
  render(session(), chat({ questions: cards.map((c) => ({ ...c, source: "ticket-ask" })) }))
  expect(await screen.findByText("Which way?")).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Huh?" })).toBeNull()
})

test("a printed round card shows a note button beside Huh?", async () => {
  render(session(), chat({ questions: roundCards(round()) }))
  expect(await screen.findByRole("button", { name: "Huh?" })).toBeTruthy()
  expect(screen.getByRole("button", { name: /^Note on question/ })).toBeTruthy()
})

test("a multi-select card posts option ids, and the Other row posts other with its text", async () => {
  const post = vi.fn(async () => ({ refused: false }) as SessionResult)
  const card = sourceCard("claude-dialog", {}, true)
  card.questions[0].kind = "multi-select"
  render(session(), chat({ questions: [card] }), post)
  await screen.findByText(/Pick one\?/)
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(screen.getByRole("button", { name: /Other/ }))
  fireEvent.change(screen.getByRole("textbox", { name: "Answer to question 1" }), {
    target: { value: "mine" },
  })
  fireEvent.click(submitButton())
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith(
    expect.objectContaining({
      answers: [expect.objectContaining({ choices: ["1", "other"], text: "mine" })],
    }),
  )
})

test("Submit posts the structured answer", async () => {
  const post = vi.fn(async () => ({ refused: false }) as SessionResult)
  const cards = roundCards(round())
  render(session(), chat({ questions: cards }), post)
  await screen.findByText("Which way?")
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith(
    expect.objectContaining({
      id: "s-a",
      source: "round",
      card_id: cards[0].id,
      answers: [expect.objectContaining({ choice: "a" })],
      last_message: "m1",
    }),
  )
})

test("a stale refusal shows its message and keeps the draft", async () => {
  const post = vi.fn(
    async () =>
      ({
        refused: true,
        reason: "stale",
        message: "The question changed.",
      }) as SessionResult,
  )
  const refetch = vi.fn()
  render(session(), chat({ questions: roundCards(round()) }), post, refetch)
  await screen.findByText("Which way?")
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  expect((await screen.findByRole("alert")).textContent).toBe("The question changed.")
  expect(refetch).toHaveBeenCalled()
  expect(submitButton().disabled).toBe(false)
})

test("a new card id drops the draft", async () => {
  const state = { s: session(), post: vi.fn() }
  const first = roundCards(round())
  const view = render(state.s, chat({ questions: first }))
  await screen.findByText("Which way?")
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  expect(submitButton().disabled).toBe(false)
  view.rerender(chat({ questions: roundCards(round("Another way?")) }))
  await screen.findByText("Another way?")
  expect(submitButton().disabled).toBe(true)
})

const sourceCard = (
  source: string,
  over: Partial<QuestionCard> = {},
  text = false,
): QuestionCard => ({
  source,
  id: `${source}-1`,
  questions: [
    {
      kind: "options",
      title: "Pick one?",
      body: "The plan text",
      options: [
        { id: "1", label: "Alpha" },
        ...(text ? [{ id: "other", label: "Other", text: true }] : []),
      ],
    },
  ],
  ...over,
})

const buttonNames = () =>
  Array.from(document.querySelectorAll("button")).map((b) => b.textContent ?? "")
const has = (name: string) => buttonNames().includes(name)

test.each([
  ["a hook dialog", sourceCard("claude-dialog"), { release: true, dismiss: true, note: true }],
  [
    "a keystroke-fallback dialog",
    sourceCard("claude-dialog", { fallback: true }),
    { release: false, dismiss: true, note: false },
  ],
  ["a permission card", sourceCard("permission"), { release: false, dismiss: true, note: false }],
  [
    "a Codex question",
    sourceCard("codex-question"),
    { release: false, dismiss: false, note: true },
  ],
])("%s shows exactly its actions", async (_name, card, want) => {
  render(session(), chat({ questions: [card] }))
  await screen.findByText(/Pick one\?/)
  expect(has("Answer on screen")).toBe(want.release)
  expect(has("Show screen")).toBe(false)
  expect(has("Dismiss")).toBe(want.dismiss)
  expect(!!screen.queryByRole("button", { name: /^Note on question/ })).toBe(want.note)
})

test("a Queue agent's permission card has no Dismiss and no note, and sends the picked id", async () => {
  const post = vi.fn(async () => ({ refused: false }) as SessionResult)
  const card = sourceCard("permission")
  card.questions[0].options = [
    { id: "allow", label: "Approve" },
    { id: "deny", label: "Deny" },
  ]
  render(session({ queue: true }), chat({ questions: [card] }), post)
  await screen.findByText(/Pick one\?/)
  expect(has("Dismiss")).toBe(false)
  expect(has("Answer on screen")).toBe(false)
  expect(screen.queryByRole("button", { name: /^Note on question/ })).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: /Deny/ }))
  fireEvent.click(submitButton())
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith(
    expect.objectContaining({
      source: "permission",
      answers: [expect.objectContaining({ choice: "deny" })],
    }),
  )
})

test("a Blocked Queue agent's permission card offers the session screen", async () => {
  const failure = { kind: "blocked", label: "Failure blocked", text: "" } as SessionFailure
  render(
    session({ queue: true, status: { state: "blocked" }, failure }),
    chat({ questions: [sourceCard("permission")] }),
  )
  await screen.findByText(/Pick one\?/)
  fireEvent.click(screen.getByRole("button", { name: "Show screen" }))
  expect(await screen.findByRole("dialog")).toBeTruthy()
})

test("the missing input box notice opens the session screen", async () => {
  render(session({ notices: [SessionNoticeNoComposerMarker] }), chat())
  await screen.findByText("hello there")
  fireEvent.click(screen.getByRole("button", { name: "Show screen" }))
  expect(await screen.findByRole("dialog", { name: "Screen" })).toBeTruthy()
})

test("Dismiss posts an answer with no pick", async () => {
  const post = vi.fn(async () => ({ refused: false }) as SessionResult)
  const refetch = vi.fn()
  render(session(), chat({ questions: [sourceCard("permission")] }), post, refetch)
  await screen.findByText(/Pick one\?/)
  fireEvent.click(screen.getByRole("button", { name: "Dismiss" }))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith(
    expect.objectContaining({
      source: "permission",
      card_id: "permission-1",
      answers: [],
    }),
  )
  expect(refetch).toHaveBeenCalled()
})

test.each([
  ["accepted", { refused: false }, true],
  ["refused", { refused: true, message: "No." }, false],
])("Answer on screen posts a release; %s", async (_name, result, opens) => {
  const post = vi.fn(async () => result as SessionResult)
  render(session(), chat({ questions: [sourceCard("claude-dialog")] }), post)
  await screen.findByText(/Pick one\?/)
  fireEvent.click(screen.getByRole("button", { name: "Answer on screen" }))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith(
    expect.objectContaining({ source: "claude-dialog", release: true }),
  )
  if (opens) expect(await screen.findByRole("dialog", { name: "Screen" })).toBeTruthy()
  else {
    expect((await screen.findByRole("alert")).textContent).toBe("No.")
    expect(screen.queryByRole("dialog", { name: "Screen" })).toBeNull()
  }
})

/** A hook card with one preview question and one plain question, as the server sends them. */
const previewCard = (): QuestionCard => ({
  source: "claude-dialog",
  id: "preview-1",
  questions: [
    {
      kind: "options",
      title: "Which layout?",
      body: "",
      options: [
        { id: "1", label: "Sidebar", description: "left nav", preview: "┌ side ┐" },
        { id: "2", label: "Grid", description: "cards", preview: "┌ grid ┐" },
      ],
    },
    sourceCard("claude-dialog", {}, true).questions[0],
  ],
})
const sheetBox = () => screen.getByRole("group", { name: "Questions" }).parentElement!

test("a mixed card shows no Other on its preview question and keeps it on the others", async () => {
  render(session(), chat({ questions: [previewCard()] }))
  await screen.findByText(/Which layout\?/)
  const first = within(screen.getByRole("group", { name: "Question 1 of 2" }))
  expect(first.getByText("left nav")).toBeTruthy()
  expect(first.queryByRole("button", { name: "Other" })).toBeNull()
  // The slide off screen is aria-hidden.
  const second = within(screen.getByLabelText("Question 2 of 2"))
  expect(second.getByRole("button", { name: "Other", hidden: true })).toBeTruthy()
  expect(second.queryByRole("region", { name: "Option preview", hidden: true })).toBeNull()
})

test("a preview card may use 70% of the screen height, any other card 50%", async () => {
  render(session(), chat({ questions: [previewCard()] }))
  await screen.findByText(/Which layout\?/)
  expect(getComputedStyle(sheetBox()).maxHeight).toBe("70dvh")
  cleanup()
  render(session(), chat({ questions: [sourceCard("claude-dialog")] }))
  await screen.findByText(/Pick one\?/)
  expect(getComputedStyle(sheetBox()).maxHeight).toBe("50dvh")
  expect(screen.queryByRole("button", { name: "Chat about this" })).toBeNull()
})

test("a preview card keeps each pick open to change and submits once all are answered", async () => {
  const post = vi.fn(async () => ({ refused: false }) as SessionResult)
  render(session(), chat({ questions: [previewCard()] }), post)
  await screen.findByText(/Which layout\?/)
  const first = within(screen.getByRole("group", { name: "Question 1 of 2" }))
  fireEvent.click(first.getByRole("button", { name: "Sidebar" }))
  fireEvent.click(first.getByRole("button", { name: "Grid" }))
  expect(screen.getByRole("button", { name: "Question 1, answered" }).ariaCurrent).toBe("step")
  expect(submitButton().disabled).toBe(true)
  fireEvent.click(screen.getByRole("button", { name: "Next →" }))
  const second = within(screen.getByRole("group", { name: "Question 2 of 2" }))
  fireEvent.click(second.getByRole("button", { name: "Alpha" }))
  expect(submitButton().disabled).toBe(false)
  fireEvent.click(submitButton())
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith(
    expect.objectContaining({
      answers: [expect.objectContaining({ choice: "2" }), expect.objectContaining({ choice: "1" })],
    }),
  )
})

test("Chat about this posts the notes and the chat field with no pick", async () => {
  const post = vi.fn(async () => ({ refused: false }) as SessionResult)
  render(session(), chat({ questions: [previewCard()] }), post)
  await screen.findByText(/Which layout\?/)
  const first = within(screen.getByRole("group", { name: "Question 1 of 2" }))
  fireEvent.click(first.getByRole("button", { name: "Note on question 1" }))
  fireEvent.change(first.getByPlaceholderText("Note on this question"), {
    target: { value: "why a grid?" },
  })
  fireEvent.click(first.getByRole("button", { name: "Chat about this" }))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith(
    expect.objectContaining({
      card_id: "preview-1",
      chat_about: true,
      answers: [{ note: "why a grid?" }, {}],
    }),
  )
})

const fullScreenButton = () =>
  screen.queryByRole("button", { name: "Show the preview full screen" })

test("a pane without a preview has no full-screen button", async () => {
  const card = previewCard()
  delete card.questions[0].options![1].preview
  render(session(), chat({ questions: [card] }))
  await screen.findByText(/Which layout\?/)
  expect(fullScreenButton()).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Grid" }))
  expect(screen.getByText("No preview for this option.")).toBeTruthy()
  expect(fullScreenButton()).toBeNull()
})

test("the full-screen preview names the option, and Close keeps the pick and note", async () => {
  render(session(), chat({ questions: [previewCard()] }))
  await screen.findByText(/Which layout\?/)
  const grid = screen.getByRole("button", { name: "Grid" })
  fireEvent.click(grid)
  fireEvent.click(screen.getByRole("button", { name: "Note on question 1" }))
  const note = screen.getByPlaceholderText<HTMLTextAreaElement>("Note on this question")
  fireEvent.change(note, { target: { value: "why a grid?" } })
  fireEvent.click(fullScreenButton()!)
  const view = screen.getByRole("dialog", { name: "B Grid" })
  expect(within(view).getByText("┌ grid ┐")).toBeTruthy()
  // The sheet's keys must not act behind the view: it would cancel the scroll keys.
  expect(fireEvent.keyDown(view, { key: "ArrowDown" })).toBe(true)
  fireEvent.keyDown(view, { key: "Escape" })
  expect(screen.queryByRole("dialog")).toBeNull()
  fireEvent.click(fullScreenButton()!)
  fireEvent.click(screen.getByRole("button", { name: "Close" }))
  expect(screen.queryByRole("dialog")).toBeNull()
  expect(grid.getAttribute("aria-pressed")).toBe("true")
  expect(note.value).toBe("why a grid?")
})

test("the arrow keys scroll a focused preview and do not move the pick", async () => {
  render(session(), chat({ questions: [previewCard()] }))
  await screen.findByText(/Which layout\?/)
  expect(fireEvent.keyDown(screen.getByText("┌ side ┐"), { key: "ArrowDown" })).toBe(true)
})

/** A preview card read off the screen: gx has only the previews it is given, by option id. */
const screenCard = (highlighted: string, previews: Record<string, string>): QuestionCard => ({
  source: "claude-dialog",
  id: "screen-1",
  fallback: true,
  questions: [
    {
      kind: "options",
      title: "Which layout?",
      body: "",
      highlighted,
      options: ["Sidebar", "Grid"].map((label, i) => ({
        id: String(i + 1),
        label,
        preview: previews[String(i + 1)],
      })),
    },
  ],
})
const pane = () => screen.getByRole("region", { name: "Option preview" })

test("a screen preview card shows the highlighted preview before a pick", async () => {
  render(session(), chat({ questions: [screenCard("2", { "2": "┌ grid ┐" })] }))
  await screen.findByText(/Which layout\?/)
  expect(within(pane()).getByText("┌ grid ┐")).toBeTruthy()
})

test("a screen preview card says a missing preview is on the terminal screen", async () => {
  render(session(), chat({ questions: [screenCard("1", { "1": "┌ side ┐" })] }))
  await screen.findByText(/Which layout\?/)
  fireEvent.click(screen.getByRole("button", { name: "Grid" }))
  expect(within(pane()).getByText("This preview is on the terminal screen.")).toBeTruthy()
  expect(fullScreenButton()).toBeNull()
})

test("a screen preview card has a note, Chat about this, Dismiss and Submit only", async () => {
  const post = vi.fn(async () => ({ refused: false }) as SessionResult)
  render(session(), chat({ questions: [screenCard("1", { "1": "┌ side ┐" })] }), post)
  await screen.findByText(/Which layout\?/)
  expect(screen.getByRole("button", { name: "Note on question 1" })).toBeTruthy()
  expect(has("Dismiss")).toBe(true)
  expect(has("Submit")).toBe(true)
  expect(has("Answer on screen")).toBe(false)
  fireEvent.click(screen.getByRole("button", { name: "Chat about this" }))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith(
    expect.objectContaining({ card_id: "screen-1", chat_about: true }),
  )
})

test("new previews and a new highlight on the same screen card keep the pick and note", async () => {
  const { rerender } = render(
    session(),
    chat({ questions: [screenCard("1", { "1": "┌ side ┐" })] }),
  )
  await screen.findByText(/Which layout\?/)
  fireEvent.click(screen.getByRole("button", { name: "Sidebar" }))
  fireEvent.click(screen.getByRole("button", { name: "Note on question 1" }))
  fireEvent.change(screen.getByPlaceholderText("Note on this question"), {
    target: { value: "narrow nav" },
  })
  rerender(chat({ questions: [screenCard("2", { "1": "┌ new side ┐", "2": "┌ grid ┐" })] }))
  expect(within(pane()).getByText("┌ new side ┐")).toBeTruthy()
  expect(screen.getByRole("button", { name: "Sidebar" }).getAttribute("aria-pressed")).toBe("true")
  expect(screen.getByPlaceholderText<HTMLTextAreaElement>("Note on this question").value).toBe(
    "narrow nav",
  )
})

test("a plan card shows its plan text and a text row that needs text", async () => {
  render(session(), chat({ questions: [sourceCard("permission", {}, true)] }))
  expect(await screen.findByText("The plan text")).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: /Other/ }))
  expect(submitButton().disabled).toBe(true)
  fireEvent.change(screen.getByRole("textbox", { name: "Answer to question 1" }), {
    target: { value: "change it" },
  })
  expect(submitButton().disabled).toBe(false)
})

test("a Codex answer that stopped part way disables Submit and points to Screen", async () => {
  const post = vi.fn(
    async () =>
      ({
        refused: true,
        reason: "codex-stopped",
        message: "x",
      }) as SessionResult,
  )
  render(
    session({ harness: "codex" }),
    chat({
      questions: [sourceCard("codex-question", { id: "call_stopped_once" })],
    }),
    post,
  )
  await screen.findByText(/Pick one\?/)
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  expect((await screen.findByRole("alert")).textContent).toMatch(/Screen/)
  expect(submitButton().disabled).toBe(true)
})

test("a stopped Codex card keeps Submit disabled across a remount, and a new call re-enables it", async () => {
  const post = vi.fn(
    async () =>
      ({
        refused: true,
        reason: "codex-stopped",
        message: "x",
      }) as SessionResult,
  )
  const stopped = sourceCard("codex-question", { id: "call_stop" })
  render(session({ harness: "codex" }), chat({ questions: [stopped] }), post)
  await screen.findByText(/Pick one\?/)
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  await screen.findByRole("alert")
  cleanup()
  render(session({ harness: "codex" }), chat({ questions: [stopped] }), post)
  await screen.findByText(/Pick one\?/)
  // The draft keeps Alpha chosen, so only the stopped state can disable Submit.
  expect(submitButton().disabled).toBe(true)
  cleanup()
  render(
    session({ harness: "codex" }),
    chat({
      questions: [sourceCard("codex-question", { id: "call_new" })],
    }),
    post,
  )
  await screen.findByText(/Pick one\?/)
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  expect(submitButton().disabled).toBe(false)
})

test("a Codex card shown before the overlay exists says to retry and keeps Submit", async () => {
  const post = vi.fn(
    async () =>
      ({
        refused: true,
        reason: "codex-not-ready",
        message: "x",
      }) as SessionResult,
  )
  render(session({ harness: "codex" }), chat({ questions: [sourceCard("codex-question")] }), post)
  await screen.findByText(/Pick one\?/)
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  expect((await screen.findByRole("alert")).textContent).toMatch(/not ready.*Retry/)
  expect(submitButton().disabled).toBe(false)
})

test("a keystroke-fallback refusal shows the server's text", async () => {
  const post = vi.fn(
    async () =>
      ({
        refused: true,
        reason: "bad-request",
        message: "the dialog on screen changed",
      }) as SessionResult,
  )
  render(session(), chat({ questions: [sourceCard("claude-dialog", { fallback: true })] }), post)
  await screen.findByText(/Pick one\?/)
  fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
  fireEvent.click(submitButton())
  expect((await screen.findByRole("alert")).textContent).toBe("the dialog on screen changed")
})

const refusedDialog = () => {
  let answer: (res: SessionResult) => void = () => {}
  const post = vi.fn(() => new Promise<SessionResult>((resolve) => (answer = resolve)))
  const view = render(
    session({ status: { state: "blocked" } }),
    chat({ questions: [sourceCard("claude-dialog", { fallback: true })] }),
    post,
  )
  const submit = async () => {
    await screen.findByText(/Pick one\?/)
    fireEvent.click(screen.getByRole("button", { name: /Alpha/ }))
    fireEvent.click(submitButton())
  }
  const refuse = (reason = "not-answerable") =>
    act(async () => answer({ refused: true, reason, message: "dialog is still open" }))
  return { ...view, submit, refuse }
}

test("a refused dialog answer offers the session screen", async () => {
  const { submit, refuse } = refusedDialog()
  await submit()
  expect(screen.queryByRole("button", { name: "Show screen" })).toBeNull()
  await refuse()
  expect(screen.getByRole("alert").textContent).toBe("dialog is still open")
  fireEvent.click(screen.getByRole("button", { name: "Show screen" }))
  expect(await screen.findByRole("dialog")).toBeTruthy()
})

test.each([
  ["after the refusal", false],
  ["while the answer is on its way", true],
])("a refused dialog sheet stays when the chat drops its card %s", async (_when, early) => {
  const { submit, refuse, rerender } = refusedDialog()
  await submit()
  if (early) rerender(chat())
  await refuse()
  if (!early) rerender(chat())
  expect(screen.getByRole("alert").textContent).toBe("dialog is still open")
  expect(screen.getByRole("button", { name: "Show screen" })).toBeTruthy()
})

test("another listed card replaces a refused dialog sheet for good", async () => {
  const { submit, refuse, rerender } = refusedDialog()
  await submit()
  await refuse()
  rerender(chat({ questions: roundCards(round("Another way?")) }))
  rerender(chat())
  expect(screen.queryByRole("alert")).toBeNull()
  expect(screen.queryByRole("button", { name: "Submit" })).toBeNull()
})

test("a stale dialog answer does not keep the dropped card", async () => {
  const { submit, refuse, rerender } = refusedDialog()
  await submit()
  await refuse("stale")
  rerender(chat())
  expect(screen.queryByRole("button", { name: "Submit" })).toBeNull()
})

test("a card the next read no longer lists disappears", async () => {
  const view = render(session(), chat({ questions: [sourceCard("claude-dialog")] }))
  await screen.findByText(/Pick one\?/)
  view.rerender(chat({ questions: [] }))
  expect(screen.queryByText(/Pick one\?/)).toBeNull()
  expect(screen.queryByRole("button", { name: "Submit" })).toBeNull()
})

test("the banner still shows with a card visible", async () => {
  const failure = {
    kind: "stalled",
    label: "Failure stalled",
    text: "",
  } as SessionFailure
  render(session({ failure }), chat({ questions: roundCards(round()) }))
  await screen.findByText("Which way?")
  expect(screen.getByText("Failure stalled")).toBeTruthy()
  expect(screen.getByRole("button", { name: "Screen" })).toBeTruthy()
})

test.each([
  [CardSourceClaudeDialog, false],
  [CardSourcePermission, false],
  [CardSourceCodex, true],
])("a blocked notice beside a %s card shows: %s", async (source, shown) => {
  const failure = { kind: "blocked", label: "Failure blocked", text: "" } as SessionFailure
  render(session({ failure }), chat({ questions: [sourceCard(source)] }))
  await screen.findByText(/Pick one\?/)
  expect(!!screen.queryByText("Failure blocked")).toBe(shown)
})

test("a gx-raised Actionable shows no gx stopped", async () => {
  render(session({ actionable: { gx_raised: true, reason: "never started" } }), chat())
  await screen.findByText("hello there")
  expect(screen.queryByLabelText("gx stopped")).toBeNull()
})

test("a delivery card shows on the Agents tab with its copy text", async () => {
  const actionable = {
    gx_raised: true,
    reason: "not sure",
    kind: "maybe-sent",
    copy_text: "/model x",
  }
  render(session({ actionable }), chat())
  await screen.findByText("hello there")
  const card = screen.getByRole("region", { name: "May not have been sent" })
  expect(card.textContent).toContain("/model x")
  expect(screen.queryByLabelText("gx stopped")).toBeNull()
})

test("an unknown-command card shows its four buttons on the Agents tab", async () => {
  const actionable = {
    gx_raised: true,
    reason: "no",
    kind: "unknown-command",
    copy_text: "/x",
  }
  render(session({ actionable }), chat())
  await screen.findByText("hello there")
  const card = screen.getByRole("region", { name: "Send failed" })
  const names = Array.from(card.querySelectorAll("button")).map((b) => b.textContent)
  expect(names).toEqual(["Copy", "Resend", "Restart agent", "Show screen", "Dismiss"])
})

test.each([BlockingDraft, BlockingStarting])(
  "a %s blocking card shows on the Agents tab with Retry",
  async (blocking) => {
    render(session({ actionable: { gx_raised: true, reason: "never started", blocking } }), chat())
    await screen.findByText("hello there")
    expect(screen.getByLabelText("gx stopped").textContent).toContain("never started")
    expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy()
  },
)

const BUTTONS: [string, string[]][] = [
  ["crashed", ["Restore"]],
  ["ended", ["Restore"]],
  ["auth", ["Retry"]],
  ["stalled", ["Screen"]],
  ["blocked", ["Show screen"]],
  ["rate-limit", []],
]

test.each(BUTTONS)("the %s failure notice has the buttons %j", async (kind, expected) => {
  const failure = {
    kind,
    label: `Failure ${kind}`,
    text: "",
  } as SessionFailure
  render(session({ failure }), chat())
  await screen.findByText(`Failure ${kind}`)
  const region = screen.getByRole("region", { name: "Session failure" })
  const names = Array.from(region.querySelectorAll("button")).map((b) => b.textContent)
  expect(names).toEqual(expected)
})

test("a tools entry shows its count and each call", async () => {
  const at = new Date().toISOString()
  const tools = {
    id: "t1",
    role: "agent",
    kind: "tools",
    text: "",
    at,
    tool_count: 2,
    last_tool: "Read",
    calls: ["Bash: ls -la", "Read: /x/a.go"],
  }
  render(session(), chat({ messages: [tools] }))
  expect(await screen.findByText(/2 tool calls · last: Read/)).toBeTruthy()
  // Closed, the lines are not mounted (a long chat has hundreds); opening the run mounts them.
  expect(screen.queryByText("Bash: ls -la")).toBeNull()
  const details = screen.getByTestId("tool-calls") as HTMLDetailsElement
  act(() => {
    details.open = true
    details.dispatchEvent(new Event("toggle"))
  })
  expect(screen.getByText("Bash: ls -la")).toBeTruthy()
  expect(screen.getByText("Read: /x/a.go")).toBeTruthy()
})

test("only a finished call is a link: below the folded group, or once among the open lines", async () => {
  const mark = (index: number, description: string, state: string) => ({
    index,
    call_id: `toolu_${index}`,
    type: "Explore",
    description,
    state,
  })
  const tools = {
    id: "t2",
    role: "agent",
    kind: "tools",
    text: "",
    at: new Date().toISOString(),
    tool_count: 4,
    calls: ["Read: /x/a.go", "Agent: Find auth", "Agent: Survey", "Agent: Old one"],
    subagent_calls: [
      mark(1, "Find auth", "finished"),
      mark(2, "Survey", "running"),
      mark(3, "Old one", "no_record"),
    ],
  }
  render(session(), chat({ messages: [tools] }), undefined, undefined, "/agents/s-a")
  const details = (await screen.findByTestId("tool-calls")) as HTMLDetailsElement
  const onlyLink = () => {
    const links = screen.getAllByRole("link", { name: /↗/ })
    expect(links).toHaveLength(1)
    expect(links[0].getAttribute("href")).toBe(
      `#/agents/${session().id}/subagents/toolu_1?from=%2Fagents%2Fs-a`,
    )
    expect(links[0].parentElement?.textContent).toBe("Agent · Explore · Find auth ↗")
    return links[0]
  }
  // Outside the <details>, or the browser hides it while the group is folded.
  expect(details.contains(onlyLink())).toBe(false)
  expect(screen.queryByText(/Survey|Old one/)).toBeNull()
  const toggle = (open: boolean) =>
    act(() => {
      details.open = open
      details.dispatchEvent(new Event("toggle"))
    })
  toggle(true)
  expect(details.contains(onlyLink())).toBe(true)
  expect(screen.getByText("Read: /x/a.go")).toBeTruthy()
  for (const name of ["Survey", "Old one"])
    expect(screen.getByText(`Agent · Explore · ${name}`).querySelector("a")).toBeNull()
  toggle(false)
  expect(details.contains(onlyLink())).toBe(false)
})

test("a prompt with images shows a grid above its text", async () => {
  const m = {
    id: "p1",
    role: "person",
    kind: "prompt",
    text: "why?",
    at: new Date().toISOString(),
    images: [{ id: "a" }, { id: "b" }],
  }
  render(session(), chat({ messages: [m] }))
  expect(await screen.findByText("why?")).toBeTruthy()
  expect(screen.getAllByRole("button", { name: /^Image \d of 2$/ })).toHaveLength(2)
})

test("a held first prompt shows a starting notice, and a sent one does not", async () => {
  render(
    session({ status: { state: "starting" }, first_prompt_pending: true }),
    chat({ messages: [] }),
  )
  expect(await screen.findByRole("status")).toHaveProperty(
    "textContent",
    expect.stringContaining("first prompt"),
  )
  cleanup()
  render(session(), chat())
  await screen.findByText("hello there")
  expect(screen.queryByRole("status")).toBeNull()
})
