import { setViMode } from "../vimode"
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import { clearCommandListCache } from "../commands/useCommandList"
import { expectViEditor, typeInLargeEditor } from "../ui/expandable-text/testing"
import { DeviceContext, WideContext } from "../useWide"
import { BLOCKED_LOGINS, OPEN_LOGINS } from "../claude/claudeTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ClaudeLoginState } from "../generated/claudelogin"
import type {
  EpicDetailRow,
  MapStep,
  SessionChatResponse,
  SessionInfo,
  SessionResult,
  SessionRoundCard,
} from "../generated/server"
import { shellRoutes } from "../shell/shellRoutes"
import { designRoutes } from "./designRoutes"
import { renderThemed } from "../ui/render"
import { WriteError } from "../useWrite"
import type { FetchChat } from "./chat"
import { Composer } from "./Composer"
import { ComposerMenu } from "../page/design/ComposerMenu"
import type { PostAnswer, PostPrompt } from "./prompt"
import { roundCards } from "./roundFixture"

afterEach(() => {
  cleanup()
  localStorage.clear()
})

const session = (
  state = "idle",
  background = false,
  auto: Partial<SessionInfo> = {},
): SessionInfo => ({
  id: "s-a",
  project: "gx",
  dir: "/x",
  harness: "claude",
  ticket: "gx:a/01",
  design: true,
  status: { state, background } as SessionInfo["status"],
  status_changed_at: new Date().toISOString(),
  run_started_at: new Date().toISOString(),
  unread: {},
  actionable: {},
  auto_advance: true,
  auto_queue: false,
  cost_orange_limit: 5,
  cost_red_limit: 15,
  offers_history: true,
  ...auto,
})

// `round` is the printed round's cards; they reach the component as the server's `round` card in `questions`.
const chatOf = ({
  round,
  ...over
}: Partial<SessionChatResponse> & { round?: SessionRoundCard[] } = {}): SessionChatResponse => ({
  conversation_id: "c1",
  messages: [
    {
      id: "m9",
      role: "agent",
      kind: "text",
      text: "hi",
      at: new Date().toISOString(),
    },
  ],
  questions: roundCards(round),
  links: [],
  ...over,
})

const runEnd: SessionChatResponse["next"] = {
  action: { action: ["/clear", "/gx-design a"] },
}
const runEndNoAction: SessionChatResponse["next"] = {
  action: { reason: "✅ Done: Next: nothing" },
}

const STEP_LABELS: Record<string, string> = {
  chart: "Chart",
  "resolve-tickets": "Resolve tickets",
  spec: "Spec",
  review: "Review",
  "grill-findings": "Grill findings",
  "create-tickets": "Create tickets",
  branch: "Branch",
  done: "Done",
}
const stepsAt = (current: string): MapStep[] => {
  const ids = Object.keys(STEP_LABELS)
  return ids.map((step, i) => ({
    step,
    label: STEP_LABELS[step],
    state: i < ids.indexOf(current) ? "done" : step === current ? "current" : "todo",
  }))
}

const ok: SessionResult = { session: session() }

function render(opts: {
  state?: string
  background?: boolean
  auto?: Partial<SessionInfo>
  chat?: SessionChatResponse
  connected?: boolean
  post?: PostPrompt
  answer?: PostAnswer
  fetchChat?: FetchChat
  rows?: EpicDetailRow[]
  steps?: MapStep[]
  wide?: boolean
  vi?: boolean
  login?: ClaudeLoginState
}) {
  setViMode(opts.vi ?? false)
  const state = {
    snapshot: {
      sessions: [session(opts.state, opts.background, opts.auto)],
      vi_escape: "",
      ...(opts.login ? { claude_login: { state: opts.login } } : {}),
    },
    connected: opts.connected ?? true,
    loadedOnce: true,
    tick: 0,
  } as unknown as ConnectionState
  let current = state
  const listeners = new Set<() => void>()
  const conn = {
    getState: () => current,
    subscribe: (fn: () => void) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    onEvent: () => () => {},
  } as unknown as Connection
  // A later snapshot, as the server sends after an event: the session with these fields changed.
  const pushSession = (auto: Partial<SessionInfo>) => {
    current = {
      ...state,
      snapshot: { ...state.snapshot, sessions: [session(opts.state, opts.background, auto)] },
    } as unknown as ConnectionState
    act(() => {
      for (const fn of listeners) fn()
    })
  }
  const router = createMemoryRouter(
    shellRoutes(
      {
        epicList: async () => ({
          epics: [
            {
              address: "gx:a",
              project: "gx",
              name: "a",
              kind: "map",
              state: "designing",
              done: 0,
              total: 0,
              queued: false,
              queueable: false,
              blockers: [],
            },
          ],
          follow_ups: [],
        }),
        epic: async () => ({
          kind: "ok",
          detail: {
            address: "gx:a",
            kind: "map",
            summary: "",
            done: 0,
            total: 0,
            agent_time: 0,
            cost_total: 0,
            stats: {},
            rows: opts.rows ?? [],
            queueable: false,
            queued: false,
            steps: opts.steps ?? [],
            slices: [{ address: "gx:a-impl", exists: true, archived: false }],
          },
        }),
        chat: opts.fetchChat ?? (async () => ({ kind: "ok", detail: opts.chat ?? chatOf() })),
        prompt: opts.post,
        answer: opts.answer,
      },
      designRoutes,
    ),
    { initialEntries: ["/d/gx:a"] },
  )
  const app = (
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>
  )
  renderThemed(
    opts.wide === undefined ? (
      app
    ) : (
      <DeviceContext.Provider value={opts.wide ? "desktop" : "phone"}>
        <WideContext.Provider value={opts.wide}>{app}</WideContext.Provider>
      </DeviceContext.Provider>
    ),
  )
  return { pushSession }
}

const openNote = async () => {
  fireEvent.click(await screen.findByLabelText("Add a note", { selector: "button" }))
  return (await screen.findByLabelText("Message")) as HTMLTextAreaElement
}

test("the header band sits above the buttons with Note closed and above the text inside the box with Note open", async () => {
  render({})
  const buttons = (await screen.findByRole("button", { name: "Add a note" })).parentElement!
  const line = () => screen.getByTestId("footer-line")
  expect(line().parentElement!.nextElementSibling).toBe(buttons)
  const box = await openNote()
  // TextBox wraps the textarea twice; the next parent is the prompt box's frame.
  const frame = box.parentElement!.parentElement!.parentElement!
  expect(frame.contains(line())).toBe(true)
  expect(frame.contains(buttons)).toBe(false)
  expect(line().compareDocumentPosition(box) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  const actions = within(screen.getByTestId("header-actions"))
  expect(actions.getByRole("button", { name: "Open the note in a large editor" })).toBeTruthy()
  expect(actions.getByRole("button", { name: "Composer menu" })).toBeTruthy()
})

test("a plain message posts its text with the last message id", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  const box = await openNote()
  fireEvent.change(box, { target: { value: "hello there" } })
  const send = screen.getByRole("button", { name: "Send" }) as HTMLButtonElement
  await waitFor(() => expect(send.disabled).toBe(false))
  fireEvent.click(send)
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith({
    id: "s-a",
    text: "hello there",
    last_message: "m9",
  })
  await waitFor(() => expect(box.value).toBe(""))
})

test.each([true, false])(
  "with wide %s plain Send is a filled 44px square and the row has 14px above, 10px around",
  async (wide) => {
    render({ wide })
    await openNote()
    const send = screen.getByRole("button", { name: "Send" })
    expect(send.getAttribute("data-send-slot")).toBe("square")
    expect(send.getAttribute("data-emphasis")).toBe("main")
    expect(getComputedStyle(send).width).toBe("44px")
    expect(getComputedStyle(send).height).toBe("44px")
    expect(getComputedStyle(send).borderRadius).toBe("var(--chakra-radii-box)")
    const row = document.querySelector<HTMLElement>("[data-composer-row]")!
    const s = getComputedStyle(row)
    expect([s.paddingTop, s.paddingLeft, s.paddingRight, s.paddingBottom]).toEqual([
      "14px",
      "10px",
      "10px",
      "10px",
    ])
  },
)

test("the key hint sits beside Send on a wide screen with the Note open, names the key, and is absent on a phone", async () => {
  vi.spyOn(navigator, "platform", "get").mockReturnValue("MacIntel")
  render({ wide: true })
  expect(document.querySelector("[data-send-hint]")).toBeNull()
  await openNote()
  expect(document.querySelector("[data-send-hint]")?.textContent).toContain("⌘")
  cleanup()
  vi.spyOn(navigator, "platform", "get").mockReturnValue("Win32")
  render({ wide: true })
  await openNote()
  expect(document.querySelector("[data-send-hint]")?.textContent).toContain("Ctrl")
  cleanup()
  render({ wide: false })
  await openNote()
  expect(document.querySelector("[data-send-hint]")).toBeNull()
})

const DRAFT = "gx.draft.composer.s-a"

test("a stored draft opens the Note box with its text; typing saves it", async () => {
  localStorage.setItem(DRAFT, "kept text")
  render({ post: vi.fn<PostPrompt>(async () => ok) })
  const box = (await screen.findByLabelText("Message")) as HTMLTextAreaElement
  expect(box.value).toBe("kept text")
  fireEvent.change(box, { target: { value: "more" } })
  expect(localStorage.getItem(DRAFT)).toBe("more")
})

test("an accepted Send clears the stored draft", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  fireEvent.change(await openNote(), { target: { value: "hello" } })
  const send = screen.getByRole("button", { name: "Send" }) as HTMLButtonElement
  await waitFor(() => expect(send.disabled).toBe(false))
  fireEvent.click(send)
  await waitFor(() => expect(localStorage.getItem(DRAFT)).toBeNull())
})

test("a refused Send and a stale refusal keep the stored draft", async () => {
  for (const reason of ["nope", "stale"]) {
    const post = vi.fn<PostPrompt>(async () => ({ refused: true, reason }))
    render({ post })
    fireEvent.change(await openNote(), { target: { value: "hello" } })
    const send = screen.getByRole("button", { name: "Send" }) as HTMLButtonElement
    await waitFor(() => expect(send.disabled).toBe(false))
    fireEvent.click(send)
    await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
    expect(localStorage.getItem(DRAFT)).toBe("hello")
    cleanup()
    localStorage.clear()
  }
})

test("a draft from another tab updates the open box and opens a closed one", async () => {
  render({ post: vi.fn<PostPrompt>(async () => ok) })
  expect(await screen.findByRole("button", { name: "Add a note" })).toBeTruthy()
  expect(screen.queryByLabelText("Message")).toBeNull()
  localStorage.setItem(DRAFT, "from tab two")
  window.dispatchEvent(new StorageEvent("storage", { key: DRAFT }))
  const box = (await screen.findByLabelText("Message")) as HTMLTextAreaElement
  expect(box.value).toBe("from tab two")
  localStorage.setItem(DRAFT, "edited elsewhere")
  window.dispatchEvent(new StorageEvent("storage", { key: DRAFT }))
  await waitFor(() => expect(box.value).toBe("edited elsewhere"))
})

test("the Composer form is the shared composer card", async () => {
  render({ post: vi.fn<PostPrompt>(async () => ok) })
  const form = await screen.findByRole("form", { name: "Composer" })
  expect(form.hasAttribute("data-composer-card")).toBe(true)
})

test("the card has a 16px radius, a 1px border; no empty note row", async () => {
  render({ post: vi.fn<PostPrompt>(async () => ok) })
  await openNote()
  const form = screen.getByRole("form", { name: "Composer" })
  expect(form.getAttribute("data-card-radius")).toBe("16")
  expect(getComputedStyle(form).borderTopWidth).toBe("1px")
  // The mock has no helper row under the text until there is something to say.
  expect(form.querySelector("[data-note-area]")).toBeNull()
})

test("opening the composer focuses the Message textarea", async () => {
  render({ post: vi.fn<PostPrompt>(async () => ok) })
  const box = await openNote()
  expect(document.activeElement).toBe(box)
})

test("the composer box is enabled while the session is Working, with Send next and no Continue", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ state: "working", post, chat: chatOf({ next: runEnd }) })
  const box = await openNote()
  expect(box.disabled).toBe(false)
  expect(box.placeholder).toBe("Message the agent. It sends when the agent is idle.")
  expect(box.placeholder).not.toMatch(/name/i)
  expect(screen.queryByRole("button", { name: /Continue/ })).toBeNull()
  fireEvent.change(box, { target: { value: "later" } })
  fireEvent.click(screen.getByRole("button", { name: "Send next" }))
  await waitFor(() => expect(post).toHaveBeenCalled())
  expect(post.mock.calls[0][0]).toMatchObject({ text: "later", send_next: true })
  expect(post.mock.calls[0][0].last_message).toBeUndefined()
})

test("Send next shows only for a Working turn without background work, and not in a round", async () => {
  render({ state: "working", background: true })
  await openNote()
  expect(screen.queryByRole("button", { name: "Send next" })).toBeNull()
  cleanup()
  render({ state: "blocked" })
  await openNote()
  expect(screen.queryByRole("button", { name: "Send next" })).toBeNull()
  cleanup()
  render({ state: "working", chat: chatOf({ round: [askCard(1)] }) })
  await screen.findByRole("button", { name: "Stop" })
  expect(screen.queryByRole("button", { name: "Send next" })).toBeNull()
})

test("the Next prompt strip carries the Design line; Edit opens the closed Note and fills it", async () => {
  const next = { text: "queued text" }
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockImplementation(async () => new Response(JSON.stringify({ next }), { status: 200 }))
  render({ state: "working", auto: { next } })
  expect(await screen.findByText(/Auto-advance may go first/)).toBeTruthy()
  expect(screen.getByText("Queued")).toBeTruthy()
  expect(screen.queryByLabelText("Message")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Edit" }))
  const box = (await screen.findByLabelText("Message")) as HTMLTextAreaElement
  await waitFor(() => expect(box.value).toBe("queued text"))
  fetchSpy.mockRestore()
})

test.each(["working", "idle"])(
  "Edit in a %s session opens the Note with the Next prompt before the draft, after the old images",
  async (state) => {
    const next = { text: "queued text", images: ["n1"], held: state === "idle" }
    localStorage.setItem(DRAFT, "my draft")
    localStorage.setItem("gx.draft.images.s-a", JSON.stringify([{ key: "k-a1", id: "a1" }]))
    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockImplementation(async () => new Response(JSON.stringify({ next }), { status: 200 }))
    render({ state, auto: { next } })
    if (state === "working") expect(screen.queryByLabelText("Message")).toBeNull()
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }))
    const box = (await screen.findByLabelText("Message")) as HTMLTextAreaElement
    await waitFor(() => expect(box.value).toBe("queued text\n\nmy draft"))
    expect(
      screen.getByText("Edit moved your Next prompt back into the box. It is no longer waiting."),
    ).toBeTruthy()
    expect(
      JSON.parse(localStorage.getItem("gx.draft.images.s-a") ?? "[]").map(
        (e: { id: string }) => e.id,
      ),
    ).toEqual(["a1", "n1"])
    fireEvent.click(await screen.findByRole("button", { name: /Review images/ }))
    expect(await screen.findByRole("button", { name: "Remove image" })).toBeTruthy()
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })
    fireEvent.change(box, { target: { value: "typed" } })
    expect(screen.queryByText(/Edit moved your Next prompt/)).toBeNull()
    fetchSpy.mockRestore()
  },
)

test("a refused Edit or Cancel shows the server's notice and moves nothing", async () => {
  const next = { text: "queued text" }
  localStorage.setItem(DRAFT, "my draft")
  const fetchSpy = vi.spyOn(globalThis, "fetch").mockImplementation(
    async () =>
      new Response(
        JSON.stringify({
          refused: true,
          reason: "no-next-prompt",
          message: "Nothing is waiting.",
        }),
        { status: 200 },
      ),
  )
  render({ state: "working", auto: { next } })
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }))
  await screen.findByText("Nothing is waiting.")
  expect(screen.getByText("Queued")).toBeTruthy()
  expect(localStorage.getItem(DRAFT)).toBe("my draft")
  fetchSpy.mockRestore()
})

test("a held Next prompt shows the held row with the Auto-advance note; Send now only when promptable", async () => {
  const next = { text: "held text", held: true }
  render({ state: "idle", auto: { next } })
  expect(await screen.findByText(/Held: the agent stopped/)).toBeTruthy()
  expect(screen.getByText(/Auto-advance may go first/)).toBeTruthy()
  const names = screen
    .getAllByRole("button")
    .map((b) => b.textContent || b.getAttribute("aria-label"))
    .filter((t) => ["Send now", "Edit", "Cancel"].includes(t ?? ""))
  expect(names).toEqual(["Cancel", "Edit", "Send now"])
  expect(screen.queryByRole("button", { name: "Send next" })).toBeNull()
  cleanup()
  render({ state: "working", auto: { next } })
  await screen.findByText(/Held: the agent stopped/)
  expect(screen.queryByRole("button", { name: "Send now" })).toBeNull()
  expect(screen.getByRole("button", { name: "Edit" })).toBeTruthy()
})

test("a waiting Next prompt shows the Queued label and no Send now", async () => {
  render({
    state: "working",
    auto: { next: { text: "joined\n\nmore", parts: ["joined", "more"] } },
  })
  expect(await screen.findByText(/^Queued/)).toBeTruthy()
  expect(screen.queryByText(/Held: the agent stopped/)).toBeNull()
  expect(screen.queryByRole("button", { name: "Send now" })).toBeNull()
})

test("a joined Next prompt shows both parts, the divider and the one-turn line with the Design line", async () => {
  const next = { text: "one\n\ntwo", parts: ["one", "two"] }
  render({ state: "working", auto: { next } })
  expect(await screen.findByText(/Auto-advance may go first/)).toBeTruthy()
  expect(screen.getByText("one")).toBeTruthy()
  expect(screen.getByText("two")).toBeTruthy()
  expect(screen.getByRole("separator").textContent).toBe("blank line")
  expect(screen.getByText("Added to your Next prompt. One turn will run.")).toBeTruthy()
})

test("the composer is disabled while a switch back runs, though the session is Idle", async () => {
  render({
    auto: { model: "claude-opus-4-6", switching_model: "claude-opus-4-6", switching_back: true },
    post: vi.fn<PostPrompt>(async () => ok),
  })
  const box = await openNote()
  expect(box.disabled).toBe(true)
  expect((screen.getByRole("button", { name: "Send" }) as HTMLButtonElement).disabled).toBe(true)
  expect(await screen.findByText("Switching back to Claude Opus 4.6…")).toBeTruthy()
  expect(screen.getByTestId("footer-line").textContent).toContain("switching")
})

const expand = () => screen.getByLabelText("Open the note in a large editor")

test("with vi mode on the composer message is an editor, not a textarea", async () => {
  render({ vi: true })
  fireEvent.click(await screen.findByRole("button", { name: "Add a note" }))
  await expectViEditor("Message")
})

test("the box is 3 rows and has the expand button; no round: Message to the agent", async () => {
  const scrollIntoView = vi.fn()
  Element.prototype.scrollIntoView = scrollIntoView
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  const box = await openNote()
  expect(box.rows).toBe(3)
  fireEvent.click(expand())
  expect(screen.getByRole("dialog").getAttribute("aria-label")).toBe("Message")
  // The card has the band, Add file and Send.
  expect(within(screen.getByRole("dialog")).getByRole("button", { name: "Add file" })).toBeTruthy()
  expect(within(screen.getByRole("dialog")).getByRole("button", { name: "Send" })).toBeTruthy()
  await typeInLargeEditor("Message to the agent", "from the modal")
  fireEvent.click(screen.getByText("Done"))
  expect(box.value).toBe("from the modal")
  fireEvent.click(screen.getByRole("button", { name: "Send" }))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith({
    id: "s-a",
    text: "from the modal",
    last_message: "m9",
  })
})

test("with a round the modal is Note on this round and its text goes in the Note part", async () => {
  Element.prototype.scrollIntoView = vi.fn()
  const answer = vi.fn<PostAnswer>(async () => ok)
  render({ answer, chat: chatOf({ round: round() }) })
  const box = await openNote()
  expect(box.rows).toBe(3)
  // The round's text answer has its own expand button above the note's.
  fireEvent.click(screen.getAllByLabelText("Open the note in a large editor").at(-1)!)
  expect(screen.getByRole("dialog").getAttribute("aria-label")).toBe("Message")
  await typeInLargeEditor("Note on this round", "round note")
  fireEvent.click(screen.getByText("Done"))
  expect(box.value).toBe("round note")
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  fireEvent.click(await screen.findByRole("button", { name: "Send anyway" }))
  await waitFor(() => expect(answer).toHaveBeenCalledTimes(1))
  expect(answer.mock.calls[0][0].note).toBe("round note")
})

test("on a phone a note on a question alone enables Send answers", async () => {
  Element.prototype.scrollIntoView = vi.fn()
  render({ wide: false, chat: chatOf({ round: round() }) })
  const send = (await screen.findByRole("button", { name: "Send answers" })) as HTMLButtonElement
  expect(send.disabled).toBe(true)
  const s = within(await sheet())
  fireEvent.click(s.getAllByRole("button", { name: /^Note on question/ })[0])
  fireEvent.change(await s.findByPlaceholderText("Note on this question"), {
    target: { value: "just a note" },
  })
  await waitFor(() => expect(send.disabled).toBe(false))
})

// The composer's ⋯ menu button; the Auto switches live in the menu it opens.
const autoButton = () => screen.findByRole("button", { name: "Composer menu" })

const openAuto = async () => {
  fireEvent.click(await autoButton())
  return screen.findByRole("menu")
}

test("one line: the Add a note row, Auto, then Send; Add file only once the box is open", async () => {
  render({ post: vi.fn<PostPrompt>(async () => ok) })
  const auto = await autoButton()
  const note = screen.getByRole("button", { name: "Add a note" })
  const send = screen.getByRole("button", { name: "Send" })
  const follows = (a: Node, b: Node) =>
    !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING)
  expect(screen.queryByRole("button", { name: "Note" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Add file" })).toBeNull()
  expect(follows(auto, note)).toBe(true)
  expect(follows(note, send)).toBe(true)
  const box = await openNote()
  expect(screen.getByRole("button", { name: "Add file" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Add a note" })).toBeNull()
  expect(follows(auto, box)).toBe(true)
  const menu = await openAuto()
  const sw = within(menu).getByRole("menuitemcheckbox", { name: /Auto-advance/ })
  expect(sw.getAttribute("aria-checked")).toBe("true")
})

test("on a phone the footer is one row: the note row, Send; Auto sits in the header band", async () => {
  render({ wide: false, chat: chatOf({ round: round() }) })
  const auto = await autoButton()
  const note = screen.getByRole("button", { name: "Add a note" })
  const send = screen.getByRole("button", { name: "Send answers" }) as HTMLButtonElement
  expect(screen.getByTestId("header-actions").contains(auto)).toBe(true)
  const order = Array.from(note.parentElement!.children)
  const at = (b: HTMLElement) => order.findIndex((c) => c.contains(b))
  const places = [note, send].map(at)
  expect(places).toEqual([...places].sort((a, b) => a - b))
  expect(new Set(places).size).toBe(2)
  expect(note.textContent).toBe("Add a note")
  expect(auto.textContent).toBe("")
  expect(auto.querySelector("svg")).not.toBeNull()
  expect(send.disabled).toBe(true)
  const s = within(await sheet())
  fireEvent.click(s.getByRole("button", { name: "Alpha" }))
  await waitFor(() => expect(send.disabled).toBe(false))
})

test.each([false, true])(
  "the footer has the chat page's padding and no separator (wide=%s)",
  async (wide) => {
    render({ wide, chat: chatOf({ round: round() }) })
    await autoButton()
    // The sticky strip around the card carries the page padding; the card draws the border.
    const style = getComputedStyle(screen.getByRole("form", { name: "Composer" }).parentElement!)
    expect(style.paddingTop).toBe("var(--chakra-spacing-3)")
    expect(style.paddingBottom).not.toBe("8px")
    expect(style.borderTopWidth).not.toBe("1px")
    expect(screen.getByRole("button", { name: "Add a note" })).toBeTruthy()
  },
)

test("on a wide screen the round button stays Send answers and the menu has the long Auto names", async () => {
  render({ wide: true, chat: chatOf({ round: round() }) })
  const menu = within(await openAuto())
  expect(menu.getByRole("menuitemcheckbox", { name: /^Auto-advance/ })).toBeTruthy()
  expect(menu.getByRole("menuitemcheckbox", { name: /^Auto-queue/ })).toBeTruthy()
  expect(screen.getByRole("button", { name: "Send answers" })).toBeTruthy()
})

test("on a wide screen the menu sits in the header band, not beside Send answers", async () => {
  render({ wide: true, chat: chatOf({ round: round() }) })
  const auto = await autoButton()
  const send = screen.getByRole("button", { name: "Send answers" })
  expect(screen.getByTestId("header-actions").contains(auto)).toBe(true)
  expect(auto.nextElementSibling).not.toBe(send)
})

test("the composer menu's name is its own, so More actions stays the header's", async () => {
  render({})
  expect((await autoButton()).getAttribute("aria-label")).toBe("Composer menu")
  expect(screen.getAllByRole("button", { name: "More actions" })).toHaveLength(1)
})

test("the menu rows share one left edge and the switches sit at the right edge", async () => {
  armHistory()
  render({})
  const menu = await openAuto()
  const rows = [
    within(menu).getByRole("menuitem", { name: "History" }),
    ...within(menu).getAllByRole("menuitemcheckbox"),
  ]
  expect(rows).toHaveLength(3)
  expect(new Set(rows.map((r) => getComputedStyle(r).paddingInlineStart)).size).toBe(1)
  for (const sw of within(menu).getAllByRole("menuitemcheckbox")) {
    expect(getComputedStyle(sw).justifyContent).toBe("space-between")
  }
  // The menu opens below its button here, so the triangle sits on the top edge.
  const arrow = menu.parentElement?.querySelector("[data-part=arrow]")
  expect(arrow?.getAttribute("data-arrow-edge")).toBe("top")
})

test.each([
  [true, ["checkbox", "checkbox"]],
  [false, []],
])("the Composer lists the Auto switches only when autoSwitches is %s", async (on, roles) => {
  const state = { snapshot: { sessions: [], vi_escape: "" }, connected: true }
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <Composer session={{ ...session(), offers_history: true }} connected autoSwitches={on} />
    </ConnectionContext.Provider>,
  )
  fireEvent.click(await autoButton())
  const menu = within(await screen.findByRole("menu"))
  expect(menu.getByRole("menuitem", { name: "History" })).toBeTruthy()
  expect(menu.queryAllByRole("menuitemcheckbox").map(() => "checkbox")).toEqual(roles)
})

test("with the Auto switches on and nothing to show, the column over the card is hidden", () => {
  const state = { snapshot: { sessions: [], vi_escape: "" }, connected: true }
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <Composer session={session()} connected autoSwitches />
    </ConnectionContext.Provider>,
  )
  const column = screen.getByRole("form", { name: "Composer" }).previousElementSibling
  expect(column && getComputedStyle(column).display).toBe("none")
})

test("a menu with no row renders no button; History alone lists History only", async () => {
  const { container } = renderThemed(<ComposerMenu />)
  expect(container.querySelector("button")).toBeNull()
  cleanup()
  renderThemed(<ComposerMenu history={() => {}} />)
  fireEvent.click(screen.getByRole("button", { name: "Composer menu" }))
  const menu = within(await screen.findByRole("menu"))
  expect(menu.getAllByRole("menuitem").map((i) => i.textContent?.trim())).toEqual(["History"])
  expect(menu.queryByRole("menuitemcheckbox")).toBeNull()
})

test("Interrupt replaces Send while working, Continue replaces it after a run-end line", async () => {
  render({ state: "working" })
  await screen.findByRole("button", { name: "Stop" })
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
  cleanup()
  render({ chat: chatOf({ next: runEnd }), steps: stepsAt("spec") })
  await screen.findByRole("button", { name: /Continue/ })
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
})

test("Working shows a strip with Stop; Continue is blue with an arrow", async () => {
  render({ state: "working" })
  const stop = await screen.findByRole("button", { name: "Stop" })
  expect(stop.textContent).toBe("Stop")
  expect(stop.closest('[data-mock-part="working-card"]')).toBeTruthy()
  expect(screen.getByRole("form", { name: "Composer" }).contains(stop)).toBe(false)
  cleanup()
  render({ chat: chatOf({ next: runEnd }), steps: stepsAt("spec") })
  const cont = await screen.findByRole("button", { name: /Continue/ })
  expect(cont.getAttribute("data-tone")).toBe("running")
  expect(cont.querySelector("svg")).toBeTruthy()
  // A fixed-width pill, never stretched to the row's remaining width.
  expect(cont.getAttribute("data-send-slot")).toBe("pill")
  expect(cont.style.flex).not.toBe("1")
  // The band itself carries the mock's session-header hook.
  expect(
    screen
      .getByRole("form", { name: "Composer" })
      .querySelector("[data-composer-band][data-mock-part='session-header']"),
  ).toBeTruthy()
  // The closed Design band has the expand icon, and it opens the note box.
  fireEvent.click(screen.getByLabelText("Expand the message box"))
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeTruthy()
})

test("a Working session offers Interrupt in place of Send, posting the state token after a confirm", async () => {
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
  render({ state: "working", chat: chatOf() })
  const box = await openNote()
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
  expect(box.disabled).toBe(false)
  fireEvent.click(screen.getByRole("button", { name: "Stop" }))
  const confirm = await screen.findByRole("alertdialog", {
    name: "Stop the agent?",
  })
  expect(fetchSpy.mock.calls.some(([url]) => url === "/v1/sessions/interrupt")).toBe(false)
  fireEvent.click(within(confirm).getByRole("button", { name: "Stop" }))
  await waitFor(() =>
    expect(fetchSpy).toHaveBeenCalledWith(
      "/v1/sessions/interrupt",
      expect.objectContaining({ method: "POST" }),
    ),
  )
  const body = JSON.parse(
    fetchSpy.mock.calls.find(([url]) => url === "/v1/sessions/interrupt")![1]!.body as string,
  )
  expect(body.id).toBe("s-a")
  expect(body.state).toMatch(/^s-a:working:\d+$/)
  fetchSpy.mockRestore()
})

const postedTo = (fetchSpy: { mock: { calls: Parameters<typeof fetch>[] } }, path: string) =>
  JSON.parse(fetchSpy.mock.calls.find(([url]) => url === path)![1]!.body as string)

test("the auto-advance switch shows on and off, idle or working, and posts a flip", async () => {
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
  render({ state: "working" })
  const on = within(await openAuto()).getByRole("menuitemcheckbox", {
    name: /Auto-advance/,
  })
  expect(on.getAttribute("aria-checked")).toBe("true")
  fireEvent.click(on)
  await waitFor(() =>
    expect(fetchSpy).toHaveBeenCalledWith(
      "/v1/sessions/auto-advance",
      expect.objectContaining({ method: "POST" }),
    ),
  )
  expect(postedTo(fetchSpy, "/v1/sessions/auto-advance")).toMatchObject({
    id: "s-a",
    off: true,
  })
  fetchSpy.mockRestore()
  cleanup()

  const fetchOff = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
  render({ auto: { auto_advance: false } })
  const off = within(await openAuto()).getByRole("menuitemcheckbox", {
    name: /Auto-advance/,
  })
  expect(off.getAttribute("aria-checked")).toBe("false")
  fireEvent.click(off)
  await waitFor(() => expect(postedTo(fetchOff, "/v1/sessions/auto-advance").off).toBe(false))
  fetchOff.mockRestore()
})

test("a countdown shows the seconds left and Cancel posts to the cancel route", async () => {
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
  const { pushSession } = render({
    auto: { auto_advance_at: new Date(Date.now() + 9500).toISOString() },
    chat: chatOf({ next: runEnd }),
    steps: stepsAt("spec"),
  })
  // The seconds depend on render time, so the test waits for the text, not for a number.
  expect(await screen.findByText(/Continuing in \d+s/)).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }))
  await waitFor(() =>
    expect(fetchSpy).toHaveBeenCalledWith(
      "/v1/sessions/auto-advance/cancel",
      expect.objectContaining({ method: "POST" }),
    ),
  )
  expect(postedTo(fetchSpy, "/v1/sessions/auto-advance/cancel").id).toBe("s-a")
  // The server's cancel event clears the deadline: the strip goes and Continue stays.
  pushSession({})
  await waitFor(() => expect(screen.queryByText(/Continuing in/)).toBeNull())
  expect(screen.getByRole("button", { name: /Continue/ })).toBeTruthy()
  fetchSpy.mockRestore()
})

const countdownAuto = { auto_advance_at: new Date(Date.now() + 9500).toISOString() }

test.each([true, false])(
  "the countdown is one strip above the composer with its own Cancel (wide=%s)",
  async (wide) => {
    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
    render({ wide, auto: countdownAuto })
    const strip = (await screen.findByText(/Continuing in \d+s/)).parentElement as HTMLElement
    const add = screen.getByRole("button", { name: "Add a note" })
    expect(!!(strip.compareDocumentPosition(add) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true)
    // Not inside the footer row that holds Add a note.
    expect(strip.parentElement!.contains(add)).toBe(false)
    fireEvent.click(within(strip).getByRole("button", { name: "Cancel" }))
    await waitFor(() =>
      expect(postedTo(fetchSpy, "/v1/sessions/auto-advance/cancel").id).toBe("s-a"),
    )
    fetchSpy.mockRestore()
  },
)

test("the countdown sits above the queued strip", async () => {
  render({ auto: { ...countdownAuto, next: { text: "later" } } })
  const strip = await screen.findByText(/Continuing in \d+s/)
  const queued = await screen.findByText(/^Queued/)
  expect(!!(strip.compareDocumentPosition(queued) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true)
})

test.each([true, false])(
  "with no countdown there is no strip and no gap (wide=%s)",
  async (wide) => {
    render({ wide })
    await autoButton()
    expect(screen.queryByText(/Continuing in/)).toBeNull()
    const stack = screen
      .getByRole("form", { name: "Composer" })
      .querySelector("[data-part='countdown-strip']")
    expect(stack).toBeNull()
    // The wrapper is empty, so it is hidden and adds no flex gap.
    const empties = Array.from(document.querySelectorAll("div")).filter(
      (c) =>
        c.childElementCount === 0 && c.textContent === "" && getComputedStyle(c).display === "none",
    )
    expect(empties.length).toBeGreaterThan(0)
  },
)

test("the Add a note row opens the focused box with attach; an empty blur closes it again", async () => {
  render({})
  expect(screen.queryByRole("button", { name: "Add file" })).toBeNull()
  const box = await openNote()
  expect(document.activeElement).toBe(box)
  expect(screen.getByRole("button", { name: "Add file" })).toBeTruthy()
  fireEvent.blur(box)
  await waitFor(() => expect(screen.queryByLabelText("Message")).toBeNull())
  expect(screen.getByRole("button", { name: "Add a note" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Add file" })).toBeNull()
})

test("a blur keeps the box open with text, and while focus moves to Add file", async () => {
  render({})
  const box = await openNote()
  fireEvent.blur(box, { relatedTarget: screen.getByRole("button", { name: "Add file" }) })
  expect(box.isConnected).toBe(true)
  fireEvent.change(box, { target: { value: "hi" } })
  fireEvent.blur(box)
  expect(box.isConnected).toBe(true)
})

test("Auto-queue shows in the menu enabled and off, posts the flip, and has no Coming soon", async () => {
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
  render({})
  const menu = within(await openAuto())
  const queue = menu.getByRole("menuitemcheckbox", { name: /^Auto-queue/ })
  expect(queue.getAttribute("aria-checked")).toBe("false")
  expect(queue.getAttribute("aria-disabled")).not.toBe("true")
  expect(document.body.textContent).not.toContain("Coming soon")
  fireEvent.click(queue)
  await waitFor(() =>
    expect(postedTo(fetchSpy, "/v1/sessions/auto-queue")).toMatchObject({
      id: "s-a",
      on: true,
    }),
  )
  fetchSpy.mockRestore()
})

test("Auto-queue reads the session's real state and posts the flip off", async () => {
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
  render({ auto: { auto_queue: true } })
  const queue = within(await openAuto()).getByRole("menuitemcheckbox", {
    name: /^Auto-queue/,
  })
  expect(queue.getAttribute("aria-checked")).toBe("true")
  fireEvent.click(queue)
  await waitFor(() => expect(postedTo(fetchSpy, "/v1/sessions/auto-queue").on).toBe(false))
  fetchSpy.mockRestore()
})

const queueAuto = { auto_queue_at: new Date(Date.now() + 9500).toISOString() }

test.each([true, false])(
  "the Auto-queue countdown shows (wide=%s) and its Cancel stops only Auto-queue",
  async (wide) => {
    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
    render({ wide, auto: queueAuto })
    expect(await screen.findByText(/^Queuing a in \d+s$/)).toBeTruthy()
    expect(screen.queryByText(/Continuing in/)).toBeNull()
    expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull()
    fireEvent.click(screen.getByRole("button", { name: "Cancel auto-queue" }))
    await waitFor(() => expect(postedTo(fetchSpy, "/v1/sessions/auto-queue/cancel").id).toBe("s-a"))
    expect(fetchSpy).not.toHaveBeenCalledWith("/v1/sessions/auto-advance/cancel", expect.anything())
    fetchSpy.mockRestore()
  },
)

test("two countdowns stack and each Cancel is addressable", async () => {
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
  render({ wide: false, auto: { ...countdownAuto, ...queueAuto } })
  const advance = (await screen.findByText(/Continuing in \d+s/)).parentElement as HTMLElement
  const queue = (await screen.findByText(/Queuing a in \d+s/)).parentElement as HTMLElement
  expect(advance.getAttribute("data-part")).toBe("countdown-strip")
  expect(queue.getAttribute("data-part")).toBe("countdown-strip")
  expect(advance.parentElement).toBe(queue.parentElement)
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }))
  await waitFor(() => expect(postedTo(fetchSpy, "/v1/sessions/auto-advance/cancel").id).toBe("s-a"))
  expect(fetchSpy).not.toHaveBeenCalledWith("/v1/sessions/auto-queue/cancel", expect.anything())
  fetchSpy.mockRestore()
})

test("without a countdown there is no countdown text or Cancel", async () => {
  render({})
  await autoButton()
  expect(screen.queryByText(/Continuing in/)).toBeNull()
  expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull()
})

test("Esc opens the confirm in this composer", async () => {
  render({ state: "working", chat: chatOf() })
  await openNote()
  fireEvent.keyDown(document.body, { key: "Escape" })
  expect(await screen.findByRole("alertdialog", { name: "Stop the agent?" })).toBeTruthy()
})

test("Keep working in the Stop confirm closes it without posting", async () => {
  const fetchSpy = vi
    .spyOn(globalThis, "fetch")
    .mockResolvedValue(new Response(JSON.stringify(ok), { status: 200 }))
  render({ state: "working" })
  fireEvent.click(await screen.findByRole("button", { name: "Stop" }))
  const confirm = await screen.findByRole("alertdialog", {
    name: "Stop the agent?",
  })
  fireEvent.click(within(confirm).getByRole("button", { name: "Keep working" }))
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  expect(fetchSpy.mock.calls.some(([url]) => url === "/v1/sessions/interrupt")).toBe(false)
  fetchSpy.mockRestore()
})

test("an Idle session has no Interrupt", async () => {
  render({ post: vi.fn<PostPrompt>(async () => ok) })
  await openNote()
  expect(screen.queryByRole("button", { name: "Stop" })).toBeNull()
})

test("a stale refusal keeps the draft and refetches the chat", async () => {
  const post = vi.fn<PostPrompt>(async () => ({
    refused: true,
    reason: "stale",
    message: "the conversation moved; review it first",
  }))
  const fetchChat = vi.fn<FetchChat>(async () => ({
    kind: "ok",
    detail: chatOf(),
  }))
  render({ post, fetchChat })
  const box = await openNote()
  const before = fetchChat.mock.calls.length
  fireEvent.change(box, { target: { value: "keep me" } })
  fireEvent.click(screen.getByRole("button", { name: "Send" }))
  expect(await screen.findByText("the conversation moved; review it first")).toBeTruthy()
  expect(box.value).toBe("keep me")
  await waitFor(() => expect(fetchChat.mock.calls.length).toBeGreaterThan(before))
})

test("Send is disabled while the prompt is pending, and a server error shows its text in a toast", async () => {
  let fail: (e: Error) => void = () => {}
  const post = vi.fn<PostPrompt>(() => new Promise((_, reject) => (fail = reject)))
  render({ post })
  const box = await openNote()
  fireEvent.change(box, { target: { value: "hello" } })
  fireEvent.click(screen.getByRole("button", { name: "Send" }))
  await waitFor(() =>
    expect((screen.getByRole("button", { name: "Send" }) as HTMLButtonElement).disabled).toBe(true),
  )
  fail(new WriteError("session is gone"))
  expect(await screen.findByText("session is gone")).toBeTruthy()
  expect(box.value).toBe("hello")
})

test("another refusal shows its message and keeps the draft", async () => {
  const post = vi.fn<PostPrompt>(async () => ({
    refused: true,
    reason: "text-too-long",
    message: "text is over 32768 bytes",
  }))
  render({ post })
  const box = await openNote()
  fireEvent.change(box, { target: { value: "long" } })
  fireEvent.click(screen.getByRole("button", { name: "Send" }))
  expect(await screen.findByText("text is over 32768 bytes")).toBeTruthy()
  expect(box.value).toBe("long")
})

test("a refused Send shows a red line with Retry, and an accepted Retry clears line and text", async () => {
  const post = vi
    .fn<PostPrompt>()
    .mockResolvedValueOnce({ refused: true, reason: "nope", message: "the agent refused" })
    .mockResolvedValue(ok)
  render({ post })
  const box = await openNote()
  fireEvent.change(box, { target: { value: "again" } })
  fireEvent.click(screen.getByRole("button", { name: "Send" }))
  const line = await screen.findByRole("alert")
  expect(line.textContent).toContain("the agent refused")
  expect(box.value).toBe("again")
  fireEvent.click(within(line).getByRole("button", { name: "Retry" }))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(2))
  expect(post.mock.calls[1][0]).toEqual(post.mock.calls[0][0])
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull())
  expect(box.value).toBe("")
})

test("Retry after editing the draft sends the edited text and clears the box", async () => {
  const post = vi
    .fn<PostPrompt>()
    .mockResolvedValueOnce({ refused: true, reason: "nope", message: "the agent refused" })
    .mockResolvedValue(ok)
  render({ post })
  const box = await openNote()
  fireEvent.change(box, { target: { value: "first" } })
  fireEvent.click(screen.getByRole("button", { name: "Send" }))
  const line = await screen.findByRole("alert")
  fireEvent.change(box, { target: { value: "edited" } })
  fireEvent.click(within(line).getByRole("button", { name: "Retry" }))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(2))
  expect(post.mock.calls[1][0]).toMatchObject({ text: "edited" })
  await waitFor(() => expect(box.value).toBe(""))
})

test("a refusal from a queued-strip op shows no Retry", async () => {
  const fetchSpy = vi.spyOn(globalThis, "fetch").mockImplementation(
    async () =>
      new Response(
        JSON.stringify({
          refused: true,
          reason: "no-next-prompt",
          message: "Nothing is waiting.",
        }),
        { status: 200 },
      ),
  )
  render({ state: "working", auto: { next: { text: "queued text" } } })
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }))
  const line = await screen.findByRole("alert")
  expect(line.textContent).toContain("Nothing is waiting.")
  expect(within(line).queryByRole("button", { name: "Retry" })).toBeNull()
  fetchSpy.mockRestore()
})

test("Continue after a run-end line sends the continue action", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post, chat: chatOf({ next: runEnd }), steps: stepsAt("spec") })
  fireEvent.click(await screen.findByRole("button", { name: /Continue/ }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith({
      id: "s-a",
      text: "",
      last_message: "m9",
      continue: true,
    }),
  )
})

test.each(["chart", "resolve-tickets", "spec", "review", "grill-findings", "create-tickets"])(
  "Continue shows at the %s step",
  async (step) => {
    render({
      post: vi.fn<PostPrompt>(async () => ok),
      chat: chatOf({ next: runEnd }),
      steps: stepsAt(step),
    })
    expect(await screen.findByRole("button", { name: /Continue/ })).toBeTruthy()
  },
)

test("while tickets resolve, Continue names the map's current ticket and says Continue once", async () => {
  const rows: EpicDetailRow[] = [
    { address: "gx:a/01", title: "Done one", rendered_status: "done" },
    {
      address: "gx:a/02",
      title: "Server pid lock",
      rendered_status: "open",
      current: true,
    },
  ]
  render({
    post: vi.fn<PostPrompt>(async () => ok),
    chat: chatOf({ next: runEnd }),
    rows,
    steps: stepsAt("resolve-tickets"),
  })
  const button = await screen.findByRole("button", {
    name: "Continue Server pid lock",
  })
  expect(button.textContent?.match(/Continue/g)).toHaveLength(1)
})

test("outside Resolve tickets, Continue is subtitled with the step label", async () => {
  render({
    post: vi.fn<PostPrompt>(async () => ok),
    chat: chatOf({ next: runEnd }),
    steps: stepsAt("grill-findings"),
  })
  expect(await screen.findByRole("button", { name: "Continue Grill findings" })).toBeTruthy()
})

test.each(["branch", "done"])(
  "at the %s step the run-end line has no action, so no Continue, and Progress links to the implementation epic",
  async (step) => {
    render({
      post: vi.fn<PostPrompt>(async () => ok),
      chat: chatOf({ next: runEndNoAction }),
      steps: stepsAt(step),
    })
    await screen.findByRole("button", { name: "Add a note" })
    expect(screen.queryByRole("button", { name: /Continue/ })).toBeNull()
    expect((await screen.findAllByText(/Open implementation epic/)).length).toBeGreaterThan(0)
  },
)

test("before Branch, Progress has no implementation epic link", async () => {
  render({
    post: vi.fn<PostPrompt>(async () => ok),
    chat: chatOf({ next: runEnd }),
    steps: stepsAt("create-tickets"),
  })
  await screen.findByRole("button", { name: /Continue/ })
  expect(screen.queryByText(/Open implementation epic/)).toBeNull()
})

test("while disconnected the page says so and the buttons are off", async () => {
  render({
    connected: false,
    post: vi.fn<PostPrompt>(async () => ok),
    chat: chatOf({ next: runEnd }),
  })
  expect(
    (
      (await screen.findByRole("button", {
        name: /Continue/,
      })) as HTMLButtonElement
    ).disabled,
  ).toBe(true)
  expect(screen.getByText("Offline, reconnecting…")).toBeTruthy()
  expect((await openNote()).disabled).toBe(true)
})

const askCard = (n: number, over: Partial<SessionRoundCard> = {}): SessionRoundCard => ({
  label: String(n),
  title: `T${n}`,
  body: `Body ${n}?`,
  kind: "options",
  options: [
    { id: "a", label: "Alpha" },
    { id: "b", label: "Beta" },
  ],
  ...over,
})

const round = (): SessionRoundCard[] => [
  askCard(1),
  askCard(2, { kind: "yes-no", options: undefined, yes: "Sure", no: "Nope" }),
  askCard(3, { kind: "text", options: undefined }),
]

// Label queries, here and in `openNote`: a role query over the whole page made tests slow under load.
const sheet = () => screen.findByLabelText("Questions", { selector: '[role="group"]' })

test("Send answers the whole round through one answer request, with no prompt text", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  const answer = vi.fn<PostAnswer>(async () => ok)
  render({ post, answer, chat: chatOf({ round: round() }) })
  const s = within(await sheet())
  fireEvent.click(s.getByRole("button", { name: "Alpha" }))
  fireEvent.click(s.getByRole("button", { name: "No" }))
  fireEvent.change(s.getByRole("textbox", { name: "Answer to question 3" }), {
    target: { value: "free text" },
  })
  fireEvent.click(s.getByRole("button", { name: "Question 1, answered" }))
  fireEvent.click(s.getByRole("button", { name: "Note on question 1" }))
  fireEvent.change(s.getByRole("textbox", { name: "Note text for question 1" }), {
    target: { value: "because" },
  })
  fireEvent.change(await openNote(), { target: { value: "overall" } })
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  await waitFor(() => expect(answer).toHaveBeenCalledTimes(1))
  expect(post).not.toHaveBeenCalled()
  expect(answer).toHaveBeenCalledWith({
    id: "s-a",
    source: "round",
    card_id: "1:T1|2:T2|3:T3",
    answers: [
      { choice: "a", note: "because", huh: false },
      { choice: "no", huh: false },
      { text: "free text", huh: false },
    ],
    note: "overall",
    last_message: "m9",
  })
})

test("Huh? goes out as a mark on its question, and sends nothing on the click", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  render({ answer, chat: chatOf({ round: round() }) })
  const s = within(await sheet())
  fireEvent.click(s.getByRole("button", { name: "Huh?" }))
  expect(answer).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  fireEvent.click(await screen.findByRole("button", { name: "Send anyway" }))
  await waitFor(() => expect(answer).toHaveBeenCalledTimes(1))
  expect(answer.mock.calls[0][0].answers?.[0]).toMatchObject({ huh: true })
})

// Q1 answered, Q2 and Q3 not; Send is clicked and the popover is open.
const sendWithGaps = async (answer: PostAnswer) => {
  render({ answer, chat: chatOf({ round: round() }) })
  const s = within(await sheet())
  fireEvent.click(s.getByRole("button", { name: "Beta" }))
  fireEvent.click(s.getByRole("button", { name: "Question 3" }))
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  const popover = await screen.findByRole("alertdialog")
  // The popover settles a tick after it opens: focus lands, then it hears Escape and outside presses.
  await waitFor(() =>
    expect(document.activeElement).toBe(
      within(popover).getByRole("button", { name: "Send anyway" }),
    ),
  )
  return { s, popover }
}

test("Send with gaps opens a popover listing the unanswered questions; Send anyway has focus and sends", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  const { popover } = await sendWithGaps(answer)
  const p = within(popover)
  expect(popover.getAttribute("aria-label")).toBe("Unanswered questions")
  expect(p.getByText("2 questions are unanswered")).toBeTruthy()
  expect(p.getByText("1 of 3 answered")).toBeTruthy()
  expect(p.getAllByRole("listitem").map((li) => li.textContent)).toEqual(["Q2T2›", "Q3T3›"])
  expect(p.queryByRole("button", { name: "Answer them" })).toBeNull()
  await waitFor(() =>
    expect(document.activeElement).toBe(p.getByRole("button", { name: "Send anyway" })),
  )
  expect(answer).not.toHaveBeenCalled()

  fireEvent.click(p.getByRole("button", { name: "Send anyway" }))
  await waitFor(() => expect(answer).toHaveBeenCalledTimes(1))
  expect(answer.mock.calls[0][0].answers).toEqual([{ choice: "b", huh: false }, {}, {}])
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
})

test("one gap says 'question is unanswered'", async () => {
  const { s } = await sendWithGaps(vi.fn<PostAnswer>(async () => ok))
  fireEvent.click(s.getByRole("button", { name: "Question 2" }))
  fireEvent.click(s.getByRole("button", { name: "Yes" }))
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  expect(
    within(await screen.findByRole("alertdialog")).getByText("1 question is unanswered"),
  ).toBeTruthy()
})

test("Escape closes the popover and focuses Send", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  const { popover } = await sendWithGaps(answer)
  fireEvent.keyDown(popover, { key: "Escape" })
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  await waitFor(() =>
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Send answers" })),
  )
  expect(answer).not.toHaveBeenCalled()
})

test("an outside click closes the popover and focuses Send", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  await sendWithGaps(answer)
  // The popover listens for outside presses a tick after it opens, so press until it hears one.
  await waitFor(() => {
    fireEvent.pointerDown(document.body)
    fireEvent.pointerUp(document.body)
    expect(screen.queryByRole("alertdialog")).toBeNull()
  })
  await waitFor(() =>
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Send answers" })),
  )
  expect(answer).not.toHaveBeenCalled()
})

test("a second Send click closes the popover and sends nothing", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  await sendWithGaps(answer)
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  expect(answer).not.toHaveBeenCalled()
})

test("a popover row opens the sheet at that question and focuses its first control, from the Chat view", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  const { popover: gaps } = await sendWithGaps(answer)
  // The sheet is gone in the Chat view; close the popover first and open it again after.
  fireEvent.keyDown(gaps, { key: "Escape" })
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  fireEvent.click(screen.getByRole("button", { name: "Chat" }))
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  const popover = await screen.findByRole("alertdialog")
  await waitFor(() =>
    expect(document.activeElement).toBe(
      within(popover).getByRole("button", { name: "Send anyway" }),
    ),
  )
  fireEvent.click(within(popover).getByRole("button", { name: /Q3/ }))
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  await waitFor(() =>
    expect(document.activeElement).toBe(
      within(screen.getByRole("group", { name: "Questions" })).getByRole("textbox", {
        name: "Answer to question 3",
      }),
    ),
  )
  expect(
    within(screen.getByRole("group", { name: "Questions" }))
      .getByRole("button", { name: "Question 3" })
      .getAttribute("aria-current"),
  ).toBe("step")

  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: /Q2/,
    }),
  )
  await waitFor(() =>
    expect(document.activeElement).toBe(
      within(screen.getByRole("group", { name: "Questions" })).getByRole("button", { name: "Yes" }),
    ),
  )
  expect(answer).not.toHaveBeenCalled()
})

test("Send with every question answered posts at once", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  render({ answer, chat: chatOf({ round: [askCard(1)] }) })
  fireEvent.click(within(await sheet()).getByRole("button", { name: "Alpha" }))
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  await waitFor(() => expect(answer).toHaveBeenCalledTimes(1))
  expect(screen.queryByRole("alertdialog")).toBeNull()
})

test("a stale refusal keeps every answer and note of the round", async () => {
  const answer = vi.fn<PostAnswer>(async () => ({
    refused: true,
    reason: "stale",
    message: "the conversation moved",
  }))
  const fetchChat = vi.fn<FetchChat>(async () => ({
    kind: "ok",
    detail: chatOf({ round: round() }),
  }))
  render({ answer, fetchChat })
  const s = within(await sheet())
  fireEvent.click(s.getByRole("button", { name: "Alpha" }))
  const box = await openNote()
  fireEvent.change(box, { target: { value: "keep" } })
  const before = fetchChat.mock.calls.length
  fireEvent.click(screen.getByText("Send answers", { selector: "button" }))
  fireEvent.click(await screen.findByText("Send anyway", { selector: "button" }))
  expect(await screen.findByText("the conversation moved")).toBeTruthy()
  await waitFor(() => expect(fetchChat.mock.calls.length).toBeGreaterThan(before))
  const after = within(await sheet())
  expect(after.getByRole("button", { name: "Question 1, answered" })).toBeTruthy()
  expect(box.value).toBe("keep")
})

test("question bodies and option labels render their markdown", async () => {
  const card = askCard(1, {
    body: "Keep **the old route**?\n\n- one\n- two",
    options: [
      { id: "a", label: "Use `designs/open`" },
      { id: "b", label: "Beta" },
    ],
  })
  render({ chat: chatOf({ round: [card] }) })
  const s = await sheet()
  expect(within(s).getByText("the old route").tagName).toBe("STRONG")
  expect(within(s).getAllByRole("listitem")).toHaveLength(2)
  const option = within(s).getByRole("button", { name: "Use designs/open" })
  expect(within(option).getByText("designs/open").tagName).toBe("CODE")
  const label = document.getElementById(option.getAttribute("aria-labelledby") ?? "")
  expect(label?.querySelector("p, div")).toBeNull()
})

test("a finished turn with a background task still takes answers", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  render({
    state: "working",
    background: true,
    answer,
    chat: chatOf({ round: [askCard(1)] }),
  })
  const s = within(await sheet())
  fireEvent.click(s.getByRole("button", { name: "Alpha" }))
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  await waitFor(() => expect(answer).toHaveBeenCalledTimes(1))
})

test("a question card shows its number and title above the body", async () => {
  render({ chat: chatOf({ round: [askCard(1, { title: "Pick `one`" })] }) })
  const s = within(await sheet())
  expect(
    s.getByText((_, el) => el?.textContent === "Q1 - Pick one" && el.tagName === "SPAN"),
  ).toBeTruthy()
  expect(s.getByText("Body 1?")).toBeTruthy()
})

test("a round's composer has no Focus button", async () => {
  render({ chat: chatOf({ round: [askCard(1)] }) })
  await sheet()
  expect(screen.queryByRole("button", { name: "Focus" })).toBeNull()
})

const cmdEnter = (box: HTMLElement, mod: "metaKey" | "ctrlKey" = "metaKey") =>
  fireEvent.keyDown(box, { key: "Enter", [mod]: true })

test("design page: the key runs Send", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  const box = await openNote()
  fireEvent.change(box, { target: { value: "hello" } })
  cmdEnter(box)
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith({
    id: "s-a",
    text: "hello",
    last_message: "m9",
  })
})

test("design page: the key runs Send answers, and with gaps opens the popover", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  render({ answer, chat: chatOf({ round: round() }) })
  const s = within(await sheet())
  fireEvent.click(s.getByRole("button", { name: "Beta" }))
  const box = await openNote()
  cmdEnter(box)
  const popover = await screen.findByRole("alertdialog")
  expect(within(popover).getByText("2 questions are unanswered")).toBeTruthy()
  expect(answer).not.toHaveBeenCalled()
})

test("design page: the key sends a complete round", async () => {
  const answer = vi.fn<PostAnswer>(async () => ok)
  render({ answer, chat: chatOf({ round: [askCard(1)] }) })
  const s = within(await sheet())
  fireEvent.click(s.getByRole("button", { name: "Alpha" }))
  cmdEnter(await openNote())
  await waitFor(() => expect(answer).toHaveBeenCalledTimes(1))
  expect(answer.mock.calls[0][0].answers).toEqual([{ choice: "a", huh: false }])
})

test("the key in the large editor sends on a wide screen and does nothing on a narrow one", async () => {
  for (const wide of [true, false]) {
    const post = vi.fn<PostPrompt>(async () => ok)
    render({ post, wide })
    const box = await openNote()
    fireEvent.change(box, { target: { value: "hello" } })
    fireEvent.click(expand())
    const editor = await screen.findByRole("textbox", { name: "Message to the agent text" })
    fireEvent.keyDown(editor, { key: "Enter", ctrlKey: true })
    if (wide) await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
    else {
      await new Promise((r) => setTimeout(r, 20))
      expect(post).not.toHaveBeenCalled()
      expect(screen.getByRole("dialog", { name: "Message" })).toBeTruthy()
    }
    cleanup()
  }
})

test("design page: the key does nothing when the main button is Continue", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post, chat: chatOf({ next: runEnd }) })
  const box = await openNote()
  expect(screen.getByRole("button", { name: /Continue/ })).toBeTruthy()
  cmdEnter(box)
  await new Promise((r) => setTimeout(r, 20))
  expect(post).not.toHaveBeenCalled()
})

test("design page: the key does nothing when the main button is Interrupt", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ state: "working", post, chat: chatOf({ next: runEnd }) })
  const box = await openNote()
  fireEvent.change(box, { target: { value: "hello" } })
  cmdEnter(box)
  await new Promise((r) => setTimeout(r, 20))
  expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy()
  expect(post).not.toHaveBeenCalled()
})

test("design page: the key does nothing with the Note box closed", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  await screen.findByRole("button", { name: "Add a note" })
  expect(screen.queryByLabelText("Message")).toBeNull()
  cmdEnter(document.body)
  await new Promise((r) => setTimeout(r, 20))
  expect(post).not.toHaveBeenCalled()
})

const menuEntries = ["compact", "context", "help"].map((name) => ({
  name,
  aliases: [],
  arg_hint: "",
  description: name,
  source: "built-in",
}))

function stubCommands() {
  clearCommandListCache()
  return vi
    .spyOn(globalThis, "fetch")
    .mockImplementation(async (url) =>
      String(url).startsWith("/v1/sessions/commands")
        ? new Response(JSON.stringify({ degraded: false, entries: menuEntries }), { status: 200 })
        : new Response(JSON.stringify(ok), { status: 200 }),
    )
}

const typeInto = (box: HTMLTextAreaElement, text: string) => {
  fireEvent.change(box, { target: { value: text } })
  box.setSelectionRange(text.length, text.length)
  fireEvent.select(box)
}

test("/ opens the command menu in the Note box and Escape closes it", async () => {
  const spy = stubCommands()
  render({})
  const box = await openNote()
  typeInto(box, "/co")
  await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(2))
  fireEvent.keyDown(box, { key: "Escape" })
  await waitFor(() => expect(screen.queryByRole("listbox")).toBeNull())
  spy.mockRestore()
})

test("the Note box makes no command read on mount, one on the first /", async () => {
  const spy = stubCommands()
  render({})
  const box = await openNote()
  const reads = () =>
    spy.mock.calls.filter(([url]) => String(url).startsWith("/v1/sessions/commands")).length
  expect(reads()).toBe(0)
  typeInto(box, "/")
  await waitFor(() => expect(reads()).toBe(1))
  spy.mockRestore()
})

test("$ opens the menu for a Codex design session", async () => {
  const spy = stubCommands()
  render({ auto: { harness: "codex" } })
  typeInto(await openNote(), "$co")
  await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(2))
  spy.mockRestore()
})

test("$ does not open the menu for a Claude design session", async () => {
  const spy = stubCommands()
  render({})
  typeInto(await openNote(), "$co")
  expect(screen.queryByRole("listbox")).toBeNull()
  spy.mockRestore()
})

test("Cmd+Enter still sends with the menu open", async () => {
  const spy = stubCommands()
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  const box = await openNote()
  typeInto(box, "/co")
  await waitFor(() => expect(screen.getAllByRole("option")).toHaveLength(2))
  fireEvent.keyDown(box, { key: "Enter", metaKey: true })
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  spy.mockRestore()
})

const uploads = vi.hoisted(() => ({ upload: vi.fn() }))
vi.mock("./sessionImages", () => ({
  uploadSessionImage: uploads.upload,
  deleteSessionImage: vi.fn(async () => ({})),
  sessionImageUrl: (_s: string, id: string) => `/img/${id}`,
}))

const pngFile = () =>
  new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])], "a.png", {
    type: "image/png",
  })

// A draft that already holds ready images, as another tab or an earlier visit leaves it.
const draftImages = (...ids: string[]) =>
  localStorage.setItem(
    "gx.draft.images.s-a",
    JSON.stringify(ids.map((id) => ({ key: `k-${id}`, id }))),
  )

test("images: a ready image turns Continue into Send and the post carries the ids", async () => {
  draftImages("i1", "i2")
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post, chat: chatOf({ next: runEnd }), steps: stepsAt("spec") })
  const send = (await screen.findByRole("button", { name: "Send" })) as HTMLButtonElement
  expect(screen.queryByRole("button", { name: /Continue/ })).toBeNull()
  expect(send.disabled).toBe(false)
  fireEvent.click(send)
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post.mock.calls[0][0]).toMatchObject({ text: "", images: ["i1", "i2"] })
  await waitFor(() => expect(screen.queryByRole("button", { name: /Review images/ })).toBeNull())
})

test("images: the note opens from the draft on load and the key sends images alone", async () => {
  draftImages("i1")
  const post = vi.fn<PostPrompt>(async () => ok)
  render({ post })
  cmdEnter(await screen.findByLabelText("Message"))
  await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
  expect(post.mock.calls[0][0].images).toEqual(["i1"])
})

test("images: Send answers carries the ready images", async () => {
  draftImages("i1")
  const answer = vi.fn<PostAnswer>(async () => ok)
  render({ answer, chat: chatOf({ round: round() }) })
  const s = within(await sheet())
  fireEvent.click(s.getByRole("button", { name: "Alpha" }))
  fireEvent.click(s.getByRole("button", { name: "No" }))
  fireEvent.change(s.getByRole("textbox", { name: "Answer to question 3" }), {
    target: { value: "x" },
  })
  fireEvent.click(screen.getByRole("button", { name: "Send answers" }))
  await waitFor(() => expect(answer).toHaveBeenCalledTimes(1))
  expect(answer.mock.calls[0][0].images).toEqual(["i1"])
})

test("images: a failed upload keeps Send off", async () => {
  uploads.upload.mockRejectedValueOnce(new Error("Upload failed"))
  render({})
  fireEvent.change(await openNote(), { target: { value: "hi" } })
  fireEvent.change(screen.getByTestId("image-input"), { target: { files: [pngFile()] } })
  await screen.findByText("1 image failed to upload. Retry or remove it to send.")
  expect((screen.getByRole("button", { name: "Send" }) as HTMLButtonElement).disabled).toBe(true)
})

test("images: busy keeps the thumbnail working and the note enabled, and Interrupt shows", async () => {
  draftImages("i1")
  render({ state: "working" })
  await screen.findByRole("button", { name: "Stop" })
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
  // Add file stays beside the thumbnail.
  expect(screen.getByRole("button", { name: "Add file" })).toBeTruthy()
  expect(
    (screen.getByRole("button", { name: /^1 image\. Review images$/ }) as HTMLButtonElement)
      .disabled,
  ).toBe(false)
  expect(((await screen.findByLabelText("Message")) as HTMLTextAreaElement).disabled).toBe(false)
})

test("images: adding one while busy leaves the note closed", async () => {
  uploads.upload.mockResolvedValueOnce({ id: "i1" })
  render({ state: "working" })
  await screen.findByRole("button", { name: "Stop" })
  fireEvent.change(screen.getByTestId("image-input"), { target: { files: [pngFile()] } })
  await screen.findByRole("button", { name: "1 image. Review images" })
  expect(screen.queryByLabelText("Message")).toBeNull()
})

const hEntry = {
  id: "e1",
  text: "old msg",
  slug: "",
  project: "gx",
  name: "",
  composer: "design",
  savedAt: new Date().toISOString(),
  imageCount: 0,
  imagesDropped: false,
  harness: "",
  model: "",
  effort: "",
}
const historyApi = vi.hoisted(() => ({
  list: vi.fn(),
  pick: vi.fn(),
}))
vi.mock("../history/api", async (orig) => ({
  ...(await orig<typeof import("../history/api")>()),
  postHistoryList: historyApi.list,
  postComposerPick: historyApi.pick,
}))
const armHistory = (text = "old msg") => {
  historyApi.list.mockReset().mockResolvedValue({ list: "sent", max: 50, entries: [hEntry] })
  historyApi.pick.mockReset().mockResolvedValue({ text, images: [], notices: [] })
}

const pickHistory = async () => {
  await openAuto()
  fireEvent.click(await screen.findByRole("menuitem", { name: "History" }))
}

test("History is a row of the composer menu, not a footer button", async () => {
  render({})
  expect(await screen.findByRole("button", { name: "Composer menu" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: "History" })).toBeNull()
  within(await openAuto()).getByRole("menuitem", { name: "History" })
})

test("a session that does not offer History has no History row", async () => {
  render({ auto: { offers_history: false } })
  const menu = within(await openAuto())
  expect(menu.queryByRole("menuitem", { name: "History" })).toBeNull()
  expect(menu.getAllByRole("menuitemcheckbox")).toHaveLength(2)
})

test("a pick opens a closed Note while Working, fills it and sends the unsent text", async () => {
  armHistory()
  render({ state: "working" })
  await pickHistory()
  fireEvent.click(await screen.findByText("old msg"))
  const box = await screen.findByLabelText("Message")
  await waitFor(() => expect((box as HTMLTextAreaElement).value).toBe("old msg"))
  expect(historyApi.list).toHaveBeenCalledWith({ list: "sent" })
  expect(historyApi.pick).toHaveBeenCalledWith({
    session_id: "s-a",
    entry_id: "e1",
    text: "",
    images: [],
  })
  expect(screen.queryByRole("option")).toBeNull()
})

test("a pick focuses the Note of an idle session", async () => {
  armHistory()
  render({})
  await pickHistory()
  fireEvent.click(await screen.findByText("old msg"))
  const box = await screen.findByLabelText("Message")
  await waitFor(() => expect(document.activeElement).toBe(box))
})

const continueButton = async () =>
  (await screen.findByRole("button", { name: /^Continue/ })) as HTMLButtonElement

// A Claude design on the strongest tier: Continue is what hands it off to the worker tier.
const handoff = { harness: "claude", design: true, tier: "strongest" } as const
const runEndChat = () => chatOf({ next: runEnd })

// The app's own login strip says the same title, so the note is looked up in the composer only.
const composer = () => within(screen.getByRole("form", { name: "Composer" }))

test.each(BLOCKED_LOGINS)(
  "%s disables the handoff's Continue with the note, and keeps the message box and Send",
  async (login, title, fix) => {
    render({ login, auto: handoff, chat: runEndChat() })
    expect((await continueButton()).disabled).toBe(true)
    expect(composer().getByText(title)).toBeTruthy()
    expect(composer().getByRole("button", { name: fix })).toBeTruthy()
    const box = await openNote()
    expect(box.disabled).toBe(false)
    fireEvent.change(box, { target: { value: "hello" } })
    const send = screen.getByRole("button", { name: "Send" }) as HTMLButtonElement
    expect(send.disabled).toBe(false)
  },
)

test.each(OPEN_LOGINS)("a %s login leaves Continue enabled", async (login) => {
  render({ login, auto: handoff, chat: runEndChat() })
  expect((await continueButton()).disabled).toBe(false)
})

test("a Codex session's Continue stays enabled while Claude is logged out", async () => {
  render({ login: "logged-out", auto: { harness: "codex" }, chat: runEndChat() })
  expect((await continueButton()).disabled).toBe(false)
  expect(composer().queryByText("Claude is logged out")).toBeNull()
})

test("in a round a pick fills the round note and sends nothing", async () => {
  Element.prototype.scrollIntoView = vi.fn()
  armHistory()
  const answer = vi.fn<PostAnswer>(async () => ok)
  render({ answer, chat: chatOf({ round: round() }) })
  await pickHistory()
  fireEvent.click(await screen.findByText("old msg"))
  const box = await screen.findByLabelText("Message")
  await waitFor(() => expect((box as HTMLTextAreaElement).value).toBe("old msg"))
  expect(answer).not.toHaveBeenCalled()
})
