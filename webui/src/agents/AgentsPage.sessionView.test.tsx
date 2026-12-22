import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { expect, onTestFinished, test, vi } from "vitest"
import {
  LoginHoldError,
  LoginHoldKeychainLocked,
  LoginHoldLoggedOut,
  type LoginHold,
} from "../generated/claudelogin"
import {
  VerdictClaudeKeychainLocked,
  VerdictClaudeLoggedOut,
  VerdictClaudeLoginError,
  type CardSource,
  type QuestionCard,
  type SessionRoundCard,
} from "../generated/server"
import { roundCards } from "../design/roundFixture"
import {
  accepted,
  refused,
  chat,
  chatOf,
  render,
  session,
  installAgentsPageHooks,
  sendButton,
  type,
} from "./agentsTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { ModelPickerHost } from "../shell/ModelPickerHost"
import { openModelPicker } from "../shell/modelPickerOpen"
import { renderThemed } from "../ui/render"
import { FOCUS_PROMPT_STATE, switchFocusTarget } from "./promptFocus"
import { actionableCount } from "./rules"

const PLACEHOLDER = "Message"

installAgentsPageHooks()

test("the header names the session, dir and ticket in its subtitle, with no model and no meta line", async () => {
  render(
    [session("s-1", "p", { name: "one", dir: "/work/one", ticket: "gx:m/01" })],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  const header = within((await screen.findByRole("heading", { name: /one/ })).closest("header")!)
  expect(header.getByTestId("page-header-subtitle").textContent).toBe(
    "Chat · p · /work/one · gx:m/01",
  )
  expect(header.queryByTestId("page-header-meta")).toBeNull()
  expect(header.queryByText("Claude CLI default")).toBeNull()
  cleanup()
  render(
    [session("s-2", "p", { name: "two", harness: "codex" })],
    "/agents/s-2",
    true,
    chatOf(chat()),
  )
  const header2 = within((await screen.findByRole("heading", { name: /two/ })).closest("header")!)
  expect(header2.queryByText("Codex CLI default")).toBeNull()
})

const buttonNames = () =>
  screen.getAllByRole("button").map((b) => b.getAttribute("aria-label") ?? b.textContent)

test.each<[LoginHold, string, string]>([
  [LoginHoldLoggedOut, "Logged out", VerdictClaudeLoggedOut],
  [LoginHoldKeychainLocked, "Keychain locked", VerdictClaudeKeychainLocked],
  [LoginHoldError, "Claude login error", VerdictClaudeLoginError],
])(
  "a Queue agent held by %s shows the wait and takes no message",
  async (login_hold, label, line) => {
    const free = session("s-1", "p", { queue: true, name: "one" })
    const held = { ...free, login_hold }
    const { setSessions } = render([held], "/agents/s-1", true, chatOf(chat()))
    const header = within((await screen.findByRole("heading", { name: /one/ })).closest("header")!)

    expect(header.getByRole("img", { name: label }).textContent).toBe("⏸")
    expect(await screen.findByText(line, { selector: ":not(header *)" })).toBeTruthy()
    expect(screen.queryByText("gx is driving this session. Turn on to type here.")).toBeNull()
    expect(screen.queryByRole("button", { name: "Turn on composer" })).toBeNull()
    await type("hi")
    expect(sendButton().disabled).toBe(true)
    expect(header.getByRole("button", { name: "More actions" })).toBeTruthy()
    expect(actionableCount([held])).toBe(0)
    expect(screen.queryByRole("img", { name: "Actionable" })).toBeNull()

    setSessions([free])
    expect(
      await screen.findByText("gx is driving this session. Turn on to type here."),
    ).toBeTruthy()
    expect(screen.queryByText(line)).toBeNull()
  },
)

test("a hold keeps a turned-on composer off with no new button, until it ends", async () => {
  const free = session("s-1", "p", { queue: true })
  const { setSessions } = render([free], "/agents/s-1", true, chatOf(chat()))
  fireEvent.click(await screen.findByRole("button", { name: "Turn on composer" }))
  fireEvent.click(
    within(await screen.findByRole("dialog")).getByRole("button", { name: "Turn on composer" }),
  )
  await type("hi")
  await waitFor(() => expect(sendButton().disabled).toBe(false))
  const before = buttonNames()

  setSessions([{ ...free, login_hold: LoginHoldLoggedOut }])
  expect(await screen.findByText(VerdictClaudeLoggedOut)).toBeTruthy()
  expect(sendButton().disabled).toBe(true)
  expect(buttonNames()).toEqual(before)

  setSessions([free])
  await waitFor(() => expect(sendButton().disabled).toBe(false))
  expect(screen.queryByText(VerdictClaudeLoggedOut)).toBeNull()
})

test("the header subtitle says Chat before the project", async () => {
  render([session("s-1", "proj", { name: "one" })], "/agents/s-1", true, chatOf(chat()))
  await screen.findByRole("heading", { name: /one/ })
  expect(screen.getByTestId("page-header-subtitle").textContent).toBe("Chat · proj · /x")
})

test("an old Triage session keeps its Triage label on its Agents page and has no triage page link", async () => {
  render(
    [session("s-1", "proj", { name: "one", flow: "triage", flow_key: "proj" })],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  await screen.findByRole("heading", { name: /one/ })
  expect(await screen.findByText("gx is driving this session. Turn on to type here.")).toBeTruthy()
  expect(screen.queryByRole("link", { name: /Open triage page/ })).toBeNull()
  expect(screen.queryByRole("link", { name: /Open design page/ })).toBeNull()
})

test("renders messages, the truncation note and the task list", async () => {
  render(
    [session("s-1", "p")],
    "/agents/s-1",
    true,
    chatOf(
      chat({
        truncated: true,
        tasks: [{ kind: "shell", label: "tail -f", started_at: new Date().toISOString() }],
      }),
    ),
  )
  expect(await screen.findByText("hello there")).toBeTruthy()
  expect(screen.getByText("Earlier messages hidden")).toBeTruthy()
  expect(screen.getByRole("button", { name: "Expand tasks" })).toBeTruthy()
})

test("a busy session shows a plain Working row, and an empty chat says so", async () => {
  render(
    [session("s-1", "p", { status: { state: "working" } })],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  expect((await screen.findByRole("status")).textContent).toBe("Working")
  cleanup()
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat({ messages: [] })))
  expect(await screen.findByText("No messages yet")).toBeTruthy()
})

const hidden = (start: Element) => {
  for (let el: Element | null = start; el; el = el.parentElement)
    if (getComputedStyle(el).display === "none") return true
  return false
}

test("a round in the chat shows the question sheet with a Submit", async () => {
  const round = [
    { label: "Pick", title: "Which?", kind: "options", options: [{ id: "a", label: "A" }] },
  ] as unknown as SessionRoundCard[]
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat({ questions: roundCards(round) })))
  expect(await screen.findByRole("group", { name: "Questions" })).toBeTruthy()
  expect((screen.getByRole("button", { name: "Submit" }) as HTMLButtonElement).disabled).toBe(true)
  expect(screen.queryByText("hello there")).toBeNull()
  const composer = screen.getByPlaceholderText(PLACEHOLDER)
  expect(hidden(composer)).toBe(true)
  fireEvent.click(screen.getByRole("button", { name: "Chat" }))
  expect(screen.getByText("hello there")).toBeTruthy()
  expect(screen.queryByRole("group", { name: "Questions" })).toBeNull()
  expect(screen.getByPlaceholderText(PLACEHOLDER)).toBe(composer)
  expect(hidden(composer)).toBe(false)
})

const optionCard = (source: CardSource, id: string, preview?: string): QuestionCard => ({
  source,
  id,
  questions: [
    {
      kind: "options",
      title: `Pick for ${id}?`,
      body: "",
      options: [{ id: "1", label: "Sidebar", preview }],
    },
  ],
})
const dialogCard = () => optionCard("claude-dialog", "d1", "side")

// Answers each answer POST with the next of `answers`, and takes every prompt.
const stubAnswers = (...answers: (() => Response | Promise<Response>)[]) =>
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url === "/v1/sessions/answer") return answers.shift()!()
      if (url === "/v1/sessions/prompt") return accepted()
      return new Response("{}")
    }),
  )

const heldResponse = () => {
  const body = accepted()
  const read = vi.spyOn(body, "text")
  let release!: () => void
  const response = new Promise<Response>((resolve) => {
    release = () => resolve(body)
  })
  return { answer: () => response, release, read }
}

// A late accept may change nothing visible, so the read of its body is what shows it landed.
const acceptLate = async (held: ReturnType<typeof heldResponse>) => {
  held.release()
  await waitFor(() => expect(held.read).toHaveBeenCalled())
  await act(async () => {
    await held.read.mock.results[0].value
  })
}

const click = (name: string) => fireEvent.click(screen.getByRole("button", { name }))
const inViewSwitch = (name: RegExp) =>
  fireEvent.click(within(screen.getByRole("group", { name: "View" })).getByRole("button", { name }))
const sheet = () => screen.queryByRole("group", { name: "Questions" })
const expectChat = () => {
  expect(sheet()).toBeNull()
  expect(screen.getByText("hello there")).toBeTruthy()
  expect(hidden(screen.getByRole("textbox", { name: "Message" }))).toBe(false)
}

const openSheet = async (card: QuestionCard) => {
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat({ questions: [card] })))
  await screen.findByRole("group", { name: "Questions" })
}

test.each<[string, () => void]>([
  [
    "Submit",
    () => {
      click("Sidebar")
      click("Submit")
    },
  ],
  ["Dismiss", () => click("Dismiss")],
  ["Answer on screen", () => click("Answer on screen")],
  ["Chat about this", () => click("Chat about this")],
])("an accepted %s ends in Chat while the card is still listed", async (name, answer) => {
  stubAnswers(accepted)
  await openSheet(dialogCard())
  answer()
  await waitFor(() => expect(sheet()).toBeNull())
  if (name === "Answer on screen") {
    expect(await screen.findByRole("dialog", { name: "Screen" })).toBeTruthy()
    click("Close")
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  }
  expectChat()
  expect(screen.getByRole("group", { name: "View" })).toBeTruthy()
})

test("a refused or failed answer and Show screen stay in Questions", async () => {
  stubAnswers(
    refused("busy", "The agent moved on."),
    () => Promise.reject(new Error("offline")),
    accepted,
  )
  await openSheet(dialogCard())
  click("Dismiss")
  expect(await screen.findByText("The agent moved on.")).toBeTruthy()
  expect(sheet()).toBeTruthy()
  click("Dismiss")
  expect(await screen.findByText("Could not send the answer. Try again.")).toBeTruthy()
  click("Show screen")
  expect(await screen.findByRole("dialog", { name: "Screen" })).toBeTruthy()
  click("Close")
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  expect(sheet()).toBeTruthy()
  click("Dismiss")
  await waitFor(() => expect(sheet()).toBeNull())
})

test("an agent-not-ready ticket ask says to approve the prompt first", async () => {
  const notReady = refused("agent-not-ready", "The agent is not ready.")
  stubAnswers(notReady, notReady)
  await openSheet(optionCard("ticket-ask", "t1"))
  click("Sidebar")
  click("Submit")
  expect(
    await screen.findByText(
      "The agent is not ready. Approve the agent's prompt first, then send again.",
    ),
  ).toBeTruthy()
  expect(sheet()).toBeTruthy()
  expect(screen.getByRole("button", { name: "Sidebar" }).ariaPressed).toBe("true")

  cleanup()
  await openSheet(dialogCard())
  click("Dismiss")
  expect(await screen.findByText("The agent is not ready.")).toBeTruthy()
})

test("an accepted prompt keeps Chat, the next card opens in Questions, and a gone card leaves Chat", async () => {
  const prompt = heldResponse()
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) =>
      url === "/v1/sessions/prompt" ? prompt.answer() : new Response("{}"),
    ),
  )
  let questions = [dialogCard()]
  const { emit } = render([session("s-1", "p")], "/agents/s-1", true, {
    chat: async () => ({ kind: "ok" as const, detail: chat({ questions }) }),
  })
  await screen.findByRole("group", { name: "Questions" })
  inViewSwitch(/^Chat/)
  await type("why?")
  await waitFor(() => expect(sendButton().disabled).toBe(false))
  fireEvent.click(sendButton())
  inViewSwitch(/^Questions/)
  prompt.release()
  await waitFor(() => expect(sheet()).toBeNull())

  questions = [optionCard("claude-dialog", "d2")]
  emit("s-1")
  expect(await screen.findByText(/Pick for d2\?/)).toBeTruthy()

  questions = []
  emit("s-1")
  await waitFor(() => expect(screen.queryByRole("group", { name: "View" })).toBeNull())
  expectChat()
})

test.each([
  ["a picked Chat", true],
  ["no pick", false],
])("a late accept leaves another session with %s as it was", async (_name, picked) => {
  const held = heldResponse()
  stubAnswers(held.answer)
  const { router } = render([session("s-1", "p"), session("s-2", "p")], "/agents/s-1", true, {
    chat: async (id: string) => ({
      kind: "ok" as const,
      detail: chat({ questions: [optionCard("claude-dialog", `card-${id}`)] }),
    }),
  })
  const go = async (id: string) => {
    await act(() => router.navigate(`/agents/${id}`))
    expect(await screen.findByText(new RegExp(`Pick for card-${id}\\?`))).toBeTruthy()
  }
  await screen.findByText(/Pick for card-s-1\?/)
  click("Dismiss")
  await go("s-2")
  if (picked) inViewSwitch(/^Chat/)
  await acceptLate(held)
  if (picked) expectChat()
  else expect(sheet()).toBeTruthy()
})

test("the header has no model, no tier pill, and the menu's Agent block holds the tier", async () => {
  render(
    [
      session("s-1", "p", {
        name: "one",
        tier: "strongest",
        model: "claude-opus-5",
        effort: "high",
      }),
    ],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  const header = within((await screen.findByRole("heading", { name: /one/ })).closest("header")!)
  expect(header.queryByText(/Claude Opus 5/)).toBeNull()
  expect(header.queryByText("Strongest")).toBeNull()
  expect(header.queryByText("switched by hand")).toBeNull()
  fireEvent.click(header.getByRole("button", { name: "More actions" }))
  expect(await screen.findByText("Agent")).toBeTruthy()
  expect(screen.getByText("Strongest")).toBeTruthy()
  expect(screen.queryByText("Effort")).toBeNull()
})

test("the header of a Codex session with a hand-switched model says so in the menu", async () => {
  render(
    [
      session("s-1", "p", {
        name: "one",
        harness: "codex",
        tier: "worker",
        model: "gpt-5.5",
        effort: "xhigh",
        model_switched: true,
      }),
    ],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  await screen.findByRole("heading", { name: /one/ })
  expect(screen.queryByText("Codex GPT-5.5")).toBeNull()
  expect(screen.queryByText("switched by hand")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  expect(await screen.findByText("switched by hand")).toBeTruthy()
})

test("a Queue agent's header still has the menu, with its Agent block and no Stop or Remove", async () => {
  render(
    [session("s-1", "p", { name: "q", queue: true, tier: "worker" })],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  await screen.findByRole("heading", { name: /q/ })
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  expect(await screen.findByText("Tier")).toBeTruthy()
  expect(screen.queryByRole("menuitem", { name: "Stop" })).toBeNull()
  expect(screen.queryByRole("menuitem", { name: "Remove" })).toBeNull()
  expect(screen.getAllByRole("menuitem").map((i) => i.textContent)).toEqual(["Copy ID"])
})

test("a Fix agent's menu has Copy ID, Stop and Remove after its Agent block", async () => {
  render(
    [session("s-1", "p", { name: "f", fix_of: "gx:m/01", tier: "worker" })],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  await screen.findByRole("heading", { name: /f/ })
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  await screen.findByText("Tier")
  const items = screen.getAllByRole("menuitem").map((i) => i.textContent)
  expect(items.slice(-3)).toEqual(["Stop", "Copy ID", "Remove"])
  expect(items).not.toContain("Move to workspace›")
})

test("an idle Fix chat shows the shared composer: attach and Send, no locked line", async () => {
  render(
    [session("s-1", "p", { name: "f", fix_of: "gx:m/01", tier: "worker" })],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  await screen.findByRole("heading", { name: /f/ })
  await screen.findByPlaceholderText(PLACEHOLDER)
  const card = within(document.querySelector<HTMLElement>("[data-composer-card]")!)
  expect(card.getByRole("button", { name: "Add image" })).toBeTruthy()
  expect(card.getByRole("button", { name: "Send" })).toBeTruthy()
  expect(screen.queryByText("Composer off")).toBeNull()
})

test("a chat's menu lists Move to workspace after Rename, with the Agent block above", async () => {
  const s = session("s-1", "p", { name: "c", tier: "worker" })
  const { update } = render([s], "/agents/s-1", true, chatOf(chat()))
  update({
    snapshot: {
      sessions: [s],
      workspaces: [
        { name: "Default", order: 0 },
        { name: "Work", order: 1 },
      ],
      placements: [{ session: "s-1", kind: "chat", workspace: "Default" }],
    },
  } as never)
  await screen.findByRole("heading", { name: /c/ })
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  await screen.findByText("Tier")
  const items = screen.getAllByRole("menuitem").map((i) => i.textContent)
  expect(items.indexOf("Tier")).toBeLessThan(items.indexOf("Rename"))
  expect(items.slice(items.indexOf("Rename"))).toEqual([
    "Rename",
    "Move to workspace›",
    "Star",
    "Switch model",
    "Promote to Design",
    "Stop",
    "Copy ID",
    "Remove",
  ])
})

test("a Starred chat shows the title mark and its menu lists Unstar; an unstarred one shows neither", async () => {
  const s = session("s-1", "p", { name: "c", tier: "worker" })
  const { update } = render([s], "/agents/s-1", true, chatOf(chat()))
  const withPlacement = (starred?: boolean) =>
    update({
      snapshot: {
        sessions: [s],
        workspaces: [{ name: "Default", order: 0 }],
        placements: [{ session: "s-1", kind: "chat", workspace: "Default", starred }],
      },
    } as never)
  withPlacement()
  await screen.findByRole("heading", { name: /c/ })
  expect(screen.queryByTestId("title-star")).toBeNull()
  withPlacement(true)
  expect(await screen.findByTestId("title-star")).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "More actions" }))
  expect(await screen.findByRole("menuitem", { name: "Unstar" })).toBeTruthy()
})

test("a Queue agent's session offers no Screen and no Type field", async () => {
  render([session("s-1", "p", { name: "q", queue: true })], "/agents/s-1", true, chatOf(chat()))
  await screen.findByRole("heading", { name: /q/ })
  expect(screen.queryByRole("button", { name: /Screen/ })).toBeNull()
  expect(screen.queryByRole("textbox", { name: "Text to type" })).toBeNull()
})

test("a Blocked Queue agent's Screen offers Enable typing, with no Type field before it", async () => {
  const blocked = session("s-1", "p", {
    name: "q",
    queue: true,
    status: { state: "blocked" },
    failure: { kind: "blocked", label: "Blocked" },
  })
  render([blocked], "/agents/s-1", true, chatOf(chat()))
  fireEvent.click(await screen.findByRole("button", { name: "Show screen" }))
  expect(await screen.findByRole("button", { name: "Enable typing" })).toBeTruthy()
  expect(screen.queryByRole("textbox", { name: "Text to type" })).toBeNull()
})

test("a failed re-read keeps the last chat", async () => {
  let calls = 0
  const { emit } = render([session("s-1", "p")], "/agents/s-1", true, {
    chat: async () => {
      if (++calls > 1) throw new Error("500")
      return { kind: "ok", detail: chat() }
    },
  })
  expect(await screen.findByText("hello there")).toBeTruthy()
  emit("s-1")
  await vi.waitFor(() => expect(calls).toBe(2))
  expect(screen.getByText("hello there")).toBeTruthy()
})

// A phone, or a tablet, whose keyboard opens when `resize` lowers the visual viewport under a focused field.
const fakeKeyboard = (device: "phone" | "tablet" = "phone") => {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: device === "tablet" && query === "(min-width: 40em)",
    addEventListener() {},
    removeEventListener() {},
  }))
  const vv = Object.assign(new EventTarget(), { height: 800, scale: 1 })
  Object.defineProperty(window, "visualViewport", { value: vv, configurable: true })
  Object.defineProperty(window, "innerHeight", { value: 800, configurable: true })
  onTestFinished(() => {
    Object.defineProperty(window, "visualViewport", { value: undefined, configurable: true })
    vi.unstubAllGlobals()
  })
  return (height: number) =>
    act(() => {
      vv.height = height
      vv.dispatchEvent(new Event("resize"))
    })
}

const roundCard: QuestionCard = {
  id: "c1",
  source: "round",
  questions: [{ label: "1", title: "Which one?", body: "", kind: "text" }],
}

test("on a phone the chat header goes while the keyboard is open and returns when it closes", async () => {
  const resize = fakeKeyboard()
  render([session("s-1", "p", { name: "one" })], "/agents/s-1", true, chatOf(chat()))
  const heading = await screen.findByRole("heading", { name: /one/ })
  act(() => screen.getByRole("textbox").focus())
  resize(350)
  await waitFor(() => expect(hidden(heading)).toBe(true))
  act(() => (document.activeElement as HTMLElement).blur())
  resize(800)
  await waitFor(() => expect(hidden(heading)).toBe(false))
})

test("on a phone the composer stays hidden after typing in a question, until Chat", async () => {
  const resize = fakeKeyboard()
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat({ questions: [roundCard] })))
  const answer = await screen.findByRole("textbox", { name: "Answer to question 1" })
  const composer = screen.getByPlaceholderText(PLACEHOLDER)
  act(() => answer.focus())
  resize(350)
  act(() => answer.blur())
  resize(800)
  expect(hidden(composer)).toBe(true)
  fireEvent.click(screen.getByRole("button", { name: "Chat" }))
  expect(hidden(composer)).toBe(false)
})

const working = (extra: { background?: boolean } = {}) =>
  session("s-1", "p", { name: "one", status: { state: "working", ...extra } })
const idle = () => session("s-1", "p", { name: "one" })
const submit = () => screen.getByRole("button", { name: "Submit" }) as HTMLButtonElement

const answerRound = async () =>
  fireEvent.change(await screen.findByRole("textbox", { name: "Answer to question 1" }), {
    target: { value: "this one" },
  })

test("a printed round's Submit waits for the running turn and keeps the picks", async () => {
  const { setSessions } = render(
    [working()],
    "/agents/s-1",
    true,
    chatOf(chat({ questions: [roundCard] })),
  )
  await answerRound()
  expect(submit().disabled).toBe(true)
  setSessions([idle()])
  await waitFor(() => expect(submit().disabled).toBe(false))
  expect(screen.getByDisplayValue("this one")).toBeTruthy()
})

test("a printed round's Submit stays on while only background tasks run", async () => {
  render(
    [working({ background: true })],
    "/agents/s-1",
    true,
    chatOf(chat({ questions: [roundCard] })),
  )
  await answerRound()
  expect(submit().disabled).toBe(false)
})

test.each<CardSource>(["ticket-ask", "permission", "claude-dialog"])(
  "a %s card's Submit is on while the session is working",
  async (source) => {
    render([working()], "/agents/s-1", true, chatOf(chat({ questions: [optionCard(source, "c")] })))
    await screen.findByRole("group", { name: "Questions" })
    click("Sidebar")
    expect(submit().disabled).toBe(false)
  },
)

test("a working ticket ask refused as agent-not-ready keeps the card and picks with the hint", async () => {
  stubAnswers(refused("agent-not-ready", "The agent is not ready."))
  render(
    [working()],
    "/agents/s-1",
    true,
    chatOf(chat({ questions: [optionCard("ticket-ask", "t1")] })),
  )
  await screen.findByRole("group", { name: "Questions" })
  click("Sidebar")
  click("Submit")
  expect(
    await screen.findByText(
      "The agent is not ready. Approve the agent's prompt first, then send again.",
    ),
  ).toBeTruthy()
  expect(screen.getByText(/Pick for t1\?/)).toBeTruthy()
  expect(screen.getByRole("button", { name: "Sidebar" }).ariaPressed).toBe("true")
})

const idleChat = () =>
  chat({
    questions: [roundCard],
    tasks: [{ kind: "shell", label: "tail -f", started_at: new Date().toISOString() }],
  })
const taskList = () =>
  document.querySelector<HTMLElement>('[data-mock-part="working-card"]') ??
  screen.getByRole("list", { name: "Tasks", hidden: true })
const viewSwitch = () => screen.getByRole("group", { name: "View", hidden: true })

const openKeyboard = async (device: "phone" | "tablet", running = false) => {
  const resize = fakeKeyboard(device)
  const view = render([running ? working() : idle()], "/agents/s-1", true, chatOf(idleChat()))
  const heading = await screen.findByRole("heading", { name: /one/ })
  const answer = await screen.findByRole("textbox", { name: "Answer to question 1" })
  act(() => answer.focus())
  resize(350)
  await waitFor(() => expect(hidden(heading)).toBe(true))
  return view
}

test.each<"phone" | "tablet">(["phone", "tablet"])(
  "on a %s with the keyboard open the Questions view keeps its one Working card",
  async (device) => {
    await openKeyboard(device, true)
    expect(document.querySelectorAll('[data-mock-part="working-card"]')).toHaveLength(1)
    expect(hidden(taskList())).toBe(false)
    expect(hidden(viewSwitch())).toBe(false)
  },
)

test("the Questions view of a busy session shows one running card with Stop and no waiting card", async () => {
  render([working()], "/agents/s-1", true, chatOf(idleChat()))
  await screen.findByRole("textbox", { name: "Answer to question 1" })
  const cards = document.querySelectorAll<HTMLElement>('[data-mock-part="working-card"]')
  expect(cards).toHaveLength(1)
  // The sheet already shows the question, so the card stays in its running tone.
  expect(cards[0]!.getAttribute("data-tone")).toBe("running")
  expect(hidden(cards[0]!)).toBe(false)
  expect(within(cards[0]!).getByRole("button", { name: "Stop" })).toBeTruthy()
  expect(cards[0]!.querySelector('[data-mock-part="waiting-question"]')).toBeNull()
})

test("on a phone the Chat view keeps its Working card with the keyboard open", async () => {
  const resize = fakeKeyboard()
  render([idle()], "/agents/s-1", true, chatOf(idleChat()))
  const heading = await screen.findByRole("heading", { name: /one/ })
  await screen.findByRole("group", { name: "Questions" })
  inViewSwitch(/^Chat/)
  act(() => screen.getByPlaceholderText(PLACEHOLDER).focus())
  resize(350)
  await waitFor(() => expect(hidden(heading)).toBe(true))
  expect(hidden(taskList())).toBe(false)
})

const stripOf = () => screen.getByRole("group", { name: "Next prompt" })
const composerStrip = () => screen.getByRole("form", { name: "Composer" }).parentElement!
const queued = () =>
  session("s-1", "p", {
    name: "one",
    status: { state: "working" },
    next: { text: "b", parts: ["a", "b", "c"] },
  })
const queuedChat = () =>
  chat({
    messages: [{ id: "m1", kind: "assistant", text: "an earlier answer" }] as never,
    tasks: [{ kind: "shell", label: "tail -f", started_at: new Date().toISOString() }],
  })
const focusMessage = () => act(() => screen.getByRole("textbox", { name: "Message" }).focus())

test("on a phone with the keyboard open the log stays and the card and queued strip take one row each", async () => {
  const resize = fakeKeyboard()
  render([queued()], "/agents/s-1", true, chatOf(queuedChat()))
  const log = await screen.findByText("an earlier answer")
  const chevron = await screen.findByRole("button", { name: "Expand tasks" })
  fireEvent.click(chevron)
  expect(screen.getByRole("list", { name: "Tasks" })).toBeTruthy()
  expect(within(stripOf()).getByText(/c$/)).toBeTruthy()
  expect(hidden(log)).toBe(false)
  expect(getComputedStyle(composerStrip()).paddingBottom).not.toBe("0px")
  focusMessage()
  resize(350)
  await waitFor(() => expect(getComputedStyle(composerStrip()).paddingBottom).toBe("0px"))
  // The log stays so the person still sees the conversation. The card is one row (its task list folds) and the strip keeps a count in one line.
  expect(screen.queryByRole("list", { name: "Tasks" })).toBeNull()
  expect(within(stripOf()).getByText(/3 messages/)).toBeTruthy()
  expect(within(stripOf()).queryByText("Added to your Next prompt. One turn will run.")).toBeNull()
  expect(getComputedStyle(composerStrip()).paddingBottom).toBe("0px")
  expect(hidden(log)).toBe(false)
  act(() => (document.activeElement as HTMLElement).blur())
  resize(800)
  await waitFor(() => expect(screen.getByRole("list", { name: "Tasks" })).toBeTruthy())
  expect(hidden(log)).toBe(false)
  expect(within(stripOf()).getByText("Added to your Next prompt. One turn will run.")).toBeTruthy()
  expect(getComputedStyle(composerStrip()).paddingBottom).not.toBe("0px")
})

test("a keyboard gap under 150px leaves the layout alone", async () => {
  const resize = fakeKeyboard()
  render([queued()], "/agents/s-1", true, chatOf(queuedChat()))
  const log = await screen.findByText("an earlier answer")
  focusMessage()
  resize(700)
  await new Promise((r) => setTimeout(r, 200))
  expect(hidden(log)).toBe(false)
  expect(within(stripOf()).getByText("Added to your Next prompt. One turn will run.")).toBeTruthy()
})

test("a short window with no focused text field leaves the layout alone", async () => {
  const resize = fakeKeyboard()
  render([queued()], "/agents/s-1", true, chatOf(queuedChat()))
  const log = await screen.findByText("an earlier answer")
  resize(350)
  await new Promise((r) => setTimeout(r, 200))
  expect(hidden(log)).toBe(false)
  expect(within(stripOf()).getByText("Added to your Next prompt. One turn will run.")).toBeTruthy()
})

test("at a 320px window the composer strip may shrink and never pushes the page wider (min-width 0, jsdom has no layout)", async () => {
  const resize = fakeKeyboard()
  Object.defineProperty(window, "innerWidth", { value: 320, configurable: true })
  render([queued()], "/agents/s-1", true, chatOf(queuedChat()))
  await screen.findByText("an earlier answer")
  const strip = composerStrip()
  expect(getComputedStyle(strip).minWidth).toBe("0")
  // The cap is the parent's width plus the strip's own negative margins, so it stays bounded.
  expect(getComputedStyle(strip).maxWidth).toMatch(/^(100%|calc\(100% \+ -?\d+px\))$/)
  focusMessage()
  resize(350)
  await waitFor(() => expect(getComputedStyle(strip).paddingBottom).toBe("0px"))
  expect(getComputedStyle(strip).minWidth).toBe("0")
})

test("on a phone a plain Working status and Interrupt stay in the composer with the keyboard open", async () => {
  const resize = fakeKeyboard()
  render([working()], "/agents/s-1", true, chatOf(chat()))
  const heading = await screen.findByRole("heading", { name: /one/ })
  await screen.findByText("hello there")
  act(() => screen.getByRole("textbox", { name: "Message" }).focus())
  resize(350)
  await waitFor(() => expect(hidden(heading)).toBe(true))
  const composer = screen.getByRole("form", { name: "Composer" })
  const frame = within(composer)
    .getByRole("textbox", { name: "Message" })
    .closest<HTMLElement>('[data-mock-part="prompt-box"]')!
  const next = within(frame).getByRole<HTMLButtonElement>("button", { name: "Send next" })
  expect(next.disabled).toBe(true)
  expect(hidden(next)).toBe(false)
  expect(screen.getAllByRole("status").map((el) => el.textContent)).toEqual(["Working"])
  // The card sits right above the composer, outside its border.
  const card = document.querySelector<HTMLElement>('[data-mock-part="working-card"]')!
  expect(composer.contains(card)).toBe(false)
  expect(composer.parentElement!.contains(card)).toBe(true)
  expect(within(card).getByRole("status").textContent).toBe("Working")
  const interrupt = within(card).getByRole("button", { name: "Stop" })
  expect(hidden(interrupt)).toBe(false)
  fireEvent.click(interrupt)
  expect(await screen.findByRole("alertdialog", { name: "Stop the agent?" })).toBeTruthy()
})

test.each([false, true])(
  "phone Chat keeps tasks and Interrupt in one Working card (tool running: %s)",
  async (toolRunning) => {
    fakeKeyboard()
    render(
      [working()],
      "/agents/s-1",
      true,
      chatOf(
        chat({
          current: toolRunning ? { kind: "shell", label: "make test" } : undefined,
          tasks: [{ kind: "shell", label: "tail -f", started_at: new Date().toISOString() }],
        }),
      ),
    )
    const chevron = await screen.findByRole("button", { name: "Expand tasks" })
    const card = chevron.closest<HTMLElement>('[data-mock-part="working-card"]')!
    expect(document.querySelectorAll('[data-mock-part="working-card"]')).toHaveLength(1)
    const composer = screen.getByRole("form", { name: "Composer" })
    expect(composer.parentElement!.contains(card)).toBe(true)
    // Not in the message list.
    expect(card.closest('[data-mock-part="chat-log"], [role="log"]')).toBeNull()
    // A running task names the line; the Working text returns when no task runs.
    expect(within(card).getByText("tail -f")).toBeTruthy()
    expect(within(card).getByRole("button", { name: "Stop" })).toBeTruthy()
    fireEvent.click(chevron)
    expect(within(card).getByRole("list", { name: "Tasks" })).toBeTruthy()
  },
)

test("a locked phone composer keeps the chat's Working status", async () => {
  fakeKeyboard()
  render([{ ...working(), queue: true }], "/agents/s-1", true, chatOf(chat()))
  expect(await screen.findByText("gx is driving this session. Turn on to type here.")).toBeTruthy()
  const status = await screen.findByRole("status")
  expect(status.textContent).toBe("Working")
  const composer = screen.getByRole("form", { name: "Composer" })
  expect(composer.contains(status)).toBe(false)
  expect(within(composer).queryByRole("button", { name: "Stop" })).toBeNull()
})

// Opens a chat whose card can arrive later: `arrive` lists it and has the page read the chat again.
const openWithCard = (card?: QuestionCard, s = idle(), state?: unknown) => {
  let questions = card ? [card] : []
  const view = render([s], { pathname: "/agents/s-1", state }, true, {
    chat: async () => ({ kind: "ok" as const, detail: chat({ questions }) }),
  })
  const arrive = async (next: QuestionCard) => {
    questions = [next]
    view.emit("s-1")
    await screen.findByRole("group", { name: "View" })
    // Runs the new sheet's effects, so a focus move it should not make has happened by now.
    await act(async () => {})
  }
  const leave = async () => {
    questions = []
    view.emit("s-1")
    await waitFor(() => expect(screen.queryByRole("group", { name: "View" })).toBeNull())
  }
  return { ...view, arrive, leave }
}
const dialog = (id = "d1") => optionCard("claude-dialog", id)
const firstAnswer = () => screen.getByRole("button", { name: /Sidebar/ })
const box = () => screen.getByPlaceholderText(PLACEHOLDER)
const confirm = () => screen.queryByRole("alertdialog", { name: "Stop the agent?" })
const pressEscape = (on: Element = document.body) => fireEvent.keyDown(on, { key: "Escape" })
// The button says so at once, while the confirm itself shows a tick later.
const confirmAsked = () =>
  screen.getByRole("button", { name: "Stop", hidden: true }).getAttribute("aria-expanded")
const focused = (el: () => Element) => waitFor(() => expect(document.activeElement).toBe(el()))
const blur = () => act(() => (document.activeElement as HTMLElement).blur())
const requestFocus = (router: ReturnType<typeof render>["router"]) =>
  act(async () => {
    await router.navigate("/agents/s-1", { state: FOCUS_PROMPT_STATE })
  })

test("Escape in Questions keeps the view and opens no Interrupt confirm", async () => {
  openWithCard(dialog(), working())
  await screen.findByRole("group", { name: "Questions" })
  pressEscape()
  expect(sheet()).toBeTruthy()
  expect(confirmAsked()).toBe("false")
})

test("Escape in Chat with an open card opens the Interrupt confirm", async () => {
  openWithCard(dialog(), working())
  await screen.findByRole("group", { name: "Questions" })
  inViewSwitch(/^Chat/)
  expect(document.querySelector("[data-questions-view]")).toBeNull()
  pressEscape()
  expect(await screen.findByRole("alertdialog", { name: "Stop the agent?" })).toBeTruthy()
})

test("Escape in an answer box leaves the box and keeps the view", async () => {
  openWithCard(roundCard, working())
  const answer = await screen.findByRole("textbox", { name: "Answer to question 1" })
  act(() => answer.focus())
  pressEscape(answer)
  expect(document.activeElement).not.toBe(answer)
  expect(sheet()).toBeTruthy()
  expect(confirmAsked()).toBe("false")
})

test("a card that arrives while the composer has focus and text leaves the page in Chat", async () => {
  const { arrive } = openWithCard()
  await screen.findByText("hello there")
  act(() => box().focus())
  fireEvent.change(box(), { target: { value: "half a" } })
  await arrive(dialog())
  expectChat()
  expect(document.activeElement).toBe(box())
})

test("a card that arrives while the empty composer has focus focuses the first answer", async () => {
  const { arrive } = openWithCard()
  await screen.findByText("hello there")
  act(() => box().focus())
  await arrive(dialog())
  await focused(firstAnswer)
})

test("a card that arrives with focus elsewhere does not move it", async () => {
  const { arrive } = openWithCard()
  await screen.findByText("hello there")
  act(() => box().focus())
  blur()
  await arrive(dialog())
  expect(sheet()).toBeTruthy()
  expect(document.activeElement).toBe(document.body)
})

test("a card that arrives while the Interrupt confirm is open leaves the page in Chat", async () => {
  const { arrive } = openWithCard(undefined, working())
  await screen.findByText("hello there")
  click("Stop")
  await arrive(dialog())
  expectChat()
  expect(confirm()).toBeTruthy()
  click("Keep working")
  await waitFor(() => expect(confirm()).toBeNull())
  expectChat()
})

test("a prompt accepted after a card arrived leaves that card in Chat", async () => {
  const prompt = heldResponse()
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) =>
      url === "/v1/sessions/prompt" ? prompt.answer() : new Response("{}"),
    ),
  )
  const { arrive } = openWithCard()
  await screen.findByText("hello there")
  act(() => box().focus())
  await type("why?")
  await waitFor(() => expect(sendButton().disabled).toBe(false))
  fireEvent.click(sendButton())
  await arrive(dialog())
  await acceptLate(prompt)
  expectChat()
})

test("a late answer accept leaves the view picked on the newer card", async () => {
  const held = heldResponse()
  stubAnswers(held.answer)
  const { arrive } = openWithCard(dialog())
  await screen.findByRole("group", { name: "Questions" })
  click("Dismiss")
  await arrive(dialog("d2"))
  inViewSwitch(/^Chat/)
  await acceptLate(held)
  expectChat()
})

test("a late accept leaves the newer card's held sheet and stored draft alone", async () => {
  const held = heldResponse()
  stubAnswers(held.answer, () => new Promise<Response>(() => {}))
  const blocked = session("s-1", "p", { status: { state: "blocked" } })
  let questions = [dialog()]
  let reads = 0
  const { emit } = render([blocked], "/agents/s-1", true, {
    chat: async () => {
      reads++
      return { kind: "ok" as const, detail: chat({ questions }) }
    },
  })
  const reread = async () => {
    const before = reads
    emit("s-1")
    await waitFor(() => expect(reads).toBeGreaterThan(before))
    await act(async () => {})
  }
  await screen.findByRole("group", { name: "Questions" })
  click("Dismiss")
  questions = [dialog("d2")]
  await reread()
  click("Sidebar")
  click("Submit")
  // The server lists no card for a screen it cannot read, so only the hold keeps the sheet.
  questions = []
  await reread()
  expect(screen.getByText(/Pick for d2\?/)).toBeTruthy()
  await acceptLate(held)
  expect(screen.getByText(/Pick for d2\?/)).toBeTruthy()

  cleanup()
  await openSheet(dialog("d2"))
  expect(screen.getByRole("button", { name: "Sidebar" }).ariaPressed).toBe("true")
})

test("a focus request on a chat picked to Chat focuses the prompt box", async () => {
  const { router } = openWithCard(dialog())
  await screen.findByRole("group", { name: "Questions" })
  inViewSwitch(/^Chat/)
  await requestFocus(router)
  await focused(box)
})

test("a focus request on a locked Queue agent focuses the first answer, and nothing in Chat", async () => {
  const queued = session("s-1", "p", { queue: true })
  const { router } = openWithCard(dialog(), queued, FOCUS_PROMPT_STATE)
  await screen.findByRole("group", { name: "Questions" })
  await focused(firstAnswer)
  inViewSwitch(/^Chat/)
  blur()
  await requestFocus(router)
  expect(document.activeElement).toBe(document.body)
})

test("a focus request waits for the chat, and a later card does not take its focus", async () => {
  let release!: () => void
  const held = new Promise<void>((resolve) => {
    release = resolve
  })
  let questions = [dialog()]
  const { emit } = render([idle()], { pathname: "/agents/s-1", state: FOCUS_PROMPT_STATE }, true, {
    chat: async () => {
      await held
      return { kind: "ok", detail: chat({ questions }) }
    },
  })
  expect(document.activeElement).toBe(document.body)
  await act(async () => release())
  await focused(firstAnswer)
  blur()
  questions = [dialog("d2")]
  emit("s-1")
  await screen.findByText(/Pick for d2\?/)
  expect(document.activeElement).toBe(document.body)
})

const tabWaits = () =>
  within(viewSwitch())
    .getByRole("button", { name: /^Questions/ })
    .hasAttribute("data-waiting")

test("a card that arrives during typing marks the Questions tab until it shows once", async () => {
  const { arrive, emit } = openWithCard()
  await screen.findByText("hello there")
  act(() => box().focus())
  fireEvent.change(box(), { target: { value: "half a" } })
  await arrive(dialog())
  expect(tabWaits()).toBe(true)

  inViewSwitch(/^Questions/)
  expect(tabWaits()).toBe(false)
  inViewSwitch(/^Chat/)
  expect(tabWaits()).toBe(false)
  emit("s-1")
  await act(async () => {})
  expect(tabWaits()).toBe(false)

  act(() => box().focus())
  await arrive(dialog("d2"))
  await waitFor(() => expect(tabWaits()).toBe(true))
})

test("a card that opens in Questions never marks its tab", async () => {
  openWithCard(dialog())
  await screen.findByRole("group", { name: "Questions" })
  expect(tabWaits()).toBe(false)
  inViewSwitch(/^Chat/)
  expect(tabWaits()).toBe(false)
})

const dismissAndLeave = async (beforeLeave?: () => void) => {
  stubAnswers(accepted)
  const view = openWithCard(dialog())
  await screen.findByRole("group", { name: "Questions" })
  click("Dismiss")
  await waitFor(() => expect(sheet()).toBeNull())
  beforeLeave?.()
  await view.leave()
  return view
}

test("an answered card that leaves and comes back opens in Questions", async () => {
  const { arrive } = await dismissAndLeave()
  await arrive(dialog())
  expect(sheet()).toBeTruthy()
})

test.each<[string, () => void, () => void]>([
  [
    "the reader is typing",
    () => {},
    () => {
      act(() => box().focus())
      fireEvent.change(box(), { target: { value: "half a" } })
    },
  ],
  ["the reader picked Chat on it", () => inViewSwitch(/^Chat/), () => {}],
])(
  "an answered card that comes back to Chat marks its tab when %s",
  async (_name, beforeLeave, beforeReturn) => {
    const { arrive } = await dismissAndLeave(beforeLeave)
    beforeReturn()
    await arrive(dialog())
    expectChat()
    expect(tabWaits()).toBe(true)
  },
)

test("a seen card stays unmarked after a visit to another session's card", async () => {
  const { router } = render([session("s-1", "p"), session("s-2", "p")], "/agents/s-1", true, {
    chat: async (id: string) => ({
      kind: "ok" as const,
      detail: chat({ questions: [dialog(`card-${id}`)] }),
    }),
  })
  const go = async (id: string) => {
    await act(() => router.navigate(`/agents/${id}`))
    await screen.findByRole("group", { name: "View" })
  }
  await screen.findByText(/Pick for card-s-1\?/)
  inViewSwitch(/^Chat/)
  await go("s-2")
  await screen.findByText(/Pick for card-s-2\?/)
  await go("s-1")
  await screen.findByText("hello there")
  expect(tabWaits()).toBe(false)
})

test.each<[string, string, unknown]>([
  ["a new chat that is not listed yet", "/agents/s-new", { creating: true }],
  ["a subagent page", "/agents/s-1/subagents/c1", null],
])("a pick of Chat and the seen card survive a trip to %s", async (_name, away, state) => {
  const { router } = openWithCard(dialog())
  await screen.findByRole("group", { name: "Questions" })
  inViewSwitch(/^Chat/)
  await act(() => router.navigate(away, { state }))
  expect(screen.queryByRole("group", { name: "View" })).toBeNull()
  await act(() => router.navigate("/agents/s-1"))
  await screen.findByRole("group", { name: "View" })
  expectChat()
  expect(tabWaits()).toBe(false)
})

test("a settled model switch focuses the composer; the picker names no composer itself", async () => {
  render([idle()], "/agents/s-1")
  await screen.findByPlaceholderText(PLACEHOLDER)
  const switchModel = vi.fn(async () => ({}))
  const state = { snapshot: { sessions: [] }, connected: true } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <ModelPickerHost />
    </ConnectionContext.Provider>,
  )
  act(() =>
    openModelPicker({
      session: { ...idle(), harness: "codex", model: "gpt-5.5-sol" },
      fetchModels: async () => ({
        models: [
          {
            id: "gpt-5.5-sol",
            efforts: [],
            current: true,
            family: "sol",
            version: { major: 5, minor: 5 },
          },
          { id: "gpt-6.1-sol", efforts: [], family: "sol", version: { major: 6, minor: 1 } },
        ],
        aliases: [],
        refreshing: false,
        default_model: "",
        default_effort: "",
      }),
      switchModel,
      focusAfter: switchFocusTarget("s-1"),
    }),
  )
  const other = await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
  fireEvent.click(other)
  fireEvent.click(within(other.closest("form")!).getByRole("button", { name: "Switch" }))
  await waitFor(() => expect(switchModel).toHaveBeenCalledTimes(1))
  await waitFor(() => expect(document.activeElement).toBe(box()))
})
