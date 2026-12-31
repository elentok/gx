import { act, cleanup, fireEvent, screen, within } from "@testing-library/react"
import type { ReactElement } from "react"
import { afterEach, expect, test, vi } from "vitest"
import type { SessionChatResponse, SessionInfo, SessionSubagent } from "../generated/server"
import { setBionicReading } from "../bionicReading"
import { SubagentOriginContext } from "../subagentOrigin"
import { renderThemed } from "../ui/render"
import { SubagentMissing, SubagentPage } from "./SubagentPage"

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

const session = (over: Partial<SessionInfo> = {}): SessionInfo => ({
  id: "s-a",
  name: "Main agent",
  project: "gx",
  dir: "/x",
  harness: "claude",
  ticket: "gx:a/01",
  design: true,
  status: { state: "idle" },
  status_changed_at: "2026-01-01T00:00:00Z",
  run_started_at: "2026-01-01T00:00:00Z",
  unread: {},
  actionable: {},
  auto_advance: true,
  auto_queue: false,
  cost_orange_limit: 5,
  cost_red_limit: 15,
  ...over,
})

const chat = (
  sub: Partial<SessionSubagent>,
  over: Partial<SessionChatResponse> = {},
): SessionChatResponse => ({
  conversation_id: "c1",
  messages: [
    { id: "m1", role: "agent", kind: "text", text: "looking around", at: "2026-01-01T00:00:00Z" },
  ],
  questions: [],
  links: [],
  subagent: {
    call_id: "call-1",
    root_session_id: "s-a",
    title: "Explore the repo",
    status: "done",
    prompt: "Find the entry point",
    ...sub,
  },
  ...over,
})

const show = (c: SessionChatResponse, s = session()) =>
  renderThemed(<SubagentPage session={s} chat={c} />)

test("a running subagent shows its header, the working row and no result card", () => {
  show(
    chat(
      {
        status: "running",
        type: "Explore",
        model: "opus",
        started_at: new Date(Date.now() - 65_000).toISOString(),
        tokens: 4200,
        tool_calls: 7,
        result: undefined,
      },
      { current: { kind: "shell", label: "go test ./..." } },
    ),
  )
  expect(screen.getByRole("heading", { name: "Explore the repo" })).toBeTruthy()
  for (const t of ["Explore", "Running", "opus", "4.2k", "7", "Tool calls", "1m 05s"])
    expect(screen.getByText(t)).toBeTruthy()
  expect(screen.getByText(/Working/)).toBeTruthy()
  expect(screen.getByText(/go test \.\/\.\.\./)).toBeTruthy()
  // The page keeps the bare row: no working card.
  expect(document.querySelector("[data-mock-part]")).toBeNull()
  expect(screen.getByRole("status").textContent).toBe("Working · running shell: go test ./...")
  expect(screen.queryByText("Result handed back to the parent")).toBeNull()
})

test("the page links a marked call that has no state", () => {
  show(
    chat(
      {},
      {
        messages: [
          {
            id: "t1",
            role: "agent",
            kind: "tools",
            text: "",
            at: "2026-01-01T00:00:00Z",
            tool_count: 1,
            calls: ["Agent: Find auth"],
            subagent_calls: [{ index: 0, call_id: "call-2", description: "Find auth" }],
          },
        ],
      },
    ),
  )
  // A folded group on this page repeats nothing below it.
  expect(screen.queryByRole("link", { name: "Find auth ↗" })).toBeNull()
  const details = screen.getByTestId("tool-calls") as HTMLDetailsElement
  act(() => {
    details.open = true
    details.dispatchEvent(new Event("toggle"))
  })
  expect(screen.getByRole("link", { name: "Find auth ↗" }).getAttribute("href")).toBe(
    "#/agents/s-a/subagents/call-2",
  )
})

test("a done subagent shows one green result card", () => {
  show(
    chat({
      result: "The entry point is main.go",
      started_at: "2026-01-01T00:00:00Z",
      ended_at: "2026-01-01T00:02:00Z",
    }),
  )
  expect(screen.getByText("Done")).toBeTruthy()
  expect(screen.getByText("2m 00s")).toBeTruthy()
  expect(screen.getAllByText("Result handed back to the parent")).toHaveLength(1)
  expect(screen.getByText("The entry point is main.go")).toBeTruthy()
})

test("a stopped subagent mutes its last message and shows no handback label", () => {
  show(chat({ status: "stopped", result: "I got as far as main.go" }))
  expect(screen.getByText("Stopped")).toBeTruthy()
  expect(screen.getByText("I got as far as main.go")).toBeTruthy()
  expect(screen.queryByText("Result handed back to the parent")).toBeNull()
})

test("a running subagent shows no result card even when the wire carries a result", () => {
  show(chat({ status: "running", result: "a message that is not a result" }))
  expect(document.querySelector('[data-part="subagent-result"]')).toBeNull()
})

test("a stopped subagent without a last message has no result card", () => {
  show(chat({ status: "stopped" }))
  expect(document.querySelector('[data-part="subagent-result"]')).toBeNull()
})

test("absent fields leave out exactly their chips and stats", () => {
  show(chat({}))
  for (const t of ["Model", "Time", "Tokens", "Tool calls"])
    expect(screen.queryByText(t)).toBeNull()
  expect(screen.queryByText("Explore")).toBeNull()
  expect(screen.getByText("Done")).toBeTruthy()
})

test("a Codex child with no prompt reads Prompt not readable and has no type chip", () => {
  show(chat({ prompt: undefined, type: undefined, model: "gpt-5" }), session({ harness: "codex" }))
  expect(screen.getByText("Prompt not readable")).toBeTruthy()
  expect(screen.getByText("Prompt from the parent agent")).toBeTruthy()
  expect(document.querySelectorAll('[data-tone="muted"]')).toHaveLength(0)
  expect(screen.getByText("Done")).toBeTruthy()
})

test("the prompt is shown when it is readable", () => {
  show(chat({}))
  expect(screen.getByText("Find the entry point")).toBeTruthy()
  expect(screen.queryByText("Prompt not readable")).toBeNull()
})

test("the breadcrumb names the session and the back link goes to the parent chat", () => {
  show(chat({}))
  expect(screen.getByRole("link", { name: "Main agent" }).getAttribute("href")).toBe("#/agents/s-a")
  expect(screen.getByRole("link", { name: "← Back to parent chat" }).getAttribute("href")).toBe(
    "#/agents/s-a",
  )
})

test("a nested subagent goes back to its parent subagent and the breadcrumb links each level", () => {
  show(
    chat({
      call_id: "call-2",
      title: "Inner",
      parent_call_id: "call-1",
      chain: [
        { call_id: "call-0", title: "Outer" },
        { call_id: "call-1", title: "Middle" },
      ],
    }),
  )
  expect(screen.getByRole("link", { name: "← Back to parent chat" }).getAttribute("href")).toBe(
    "#/agents/s-a/subagents/call-1",
  )
  expect(screen.getByRole("link", { name: "Main agent" }).getAttribute("href")).toBe("#/agents/s-a")
  expect(screen.getByRole("link", { name: "Outer" }).getAttribute("href")).toBe(
    "#/agents/s-a/subagents/call-0",
  )
  expect(screen.getByRole("link", { name: "Middle" }).getAttribute("href")).toBe(
    "#/agents/s-a/subagents/call-1",
  )
  expect(screen.queryByRole("link", { name: "Inner" })).toBeNull()
})

const showFrom = (ui: ReactElement) =>
  renderThemed(
    <SubagentOriginContext.Provider value="/d/demo:x">{ui}</SubagentOriginContext.Provider>,
  )
const FROM = "?from=%2Fd%2Fdemo%3Ax"
const hrefOf = (name: string | RegExp) => screen.getByRole("link", { name }).getAttribute("href")

test("with an origin, a nested subagent's back link and breadcrumb levels keep it", () => {
  showFrom(
    <SubagentPage
      session={session()}
      chat={chat({
        call_id: "call-2",
        title: "Inner",
        parent_call_id: "call-1",
        chain: [{ call_id: "call-1", title: "Middle" }],
        result: undefined,
      })}
    />,
  )
  expect(hrefOf(/Back to parent chat/)).toBe(`#/agents/s-a/subagents/call-1${FROM}`)
  expect(hrefOf("Middle")).toBe(`#/agents/s-a/subagents/call-1${FROM}`)
  expect(hrefOf("Main agent")).toBe("#/agents/s-a")
})

test("a first-level subagent's back link goes to the origin", () => {
  showFrom(<SubagentPage session={session()} chat={chat({})} />)
  expect(hrefOf(/Back to parent chat/)).toBe("#/d/demo:x")
  expect(hrefOf("Main agent")).toBe("#/agents/s-a")
})

test("the unreadable-parent page follows the origin, its chat page link does not", () => {
  const detail = chat(
    { status: "not_available", unavailable: "compressed", title: undefined, prompt: undefined },
    { messages: [], archived: true },
  )
  showFrom(<SubagentPage session={session()} chat={detail} />)
  expect(hrefOf(/Back to parent chat/)).toBe("#/d/demo:x")
  expect(hrefOf("chat page")).toBe("#/agents/s-a")
})

test("the missing-subagent page follows the origin", () => {
  showFrom(<SubagentMissing sessionId="s-a" message="no such subagent" />)
  expect(hrefOf(/Back to parent chat/)).toBe("#/d/demo:x")
})

test("the breadcrumb falls back to the session id", () => {
  show(chat({}), session({ name: undefined }))
  expect(screen.getByRole("link", { name: "s-a" })).toBeTruthy()
})

test("the page has no composer", () => {
  show(chat({ status: "running" }))
  expect(screen.queryByRole("textbox")).toBeNull()
  expect(screen.queryByRole("button", { name: /send/i })).toBeNull()
})

test("Time ticks while running and stops after unmount", () => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date("2026-01-01T00:01:00Z"))
  const { unmount } = show(chat({ status: "running", started_at: "2026-01-01T00:00:00Z" }))
  expect(screen.getByText("1m 00s")).toBeTruthy()
  act(() => {
    vi.advanceTimersByTime(5000)
  })
  expect(screen.getByText("1m 05s")).toBeTruthy()
  unmount()
  expect(vi.getTimerCount()).toBe(0)
})

const gone = (over: Partial<SessionSubagent>) =>
  chat({ status: "not_available", unavailable: "gone", type: "Explore", ...over }, { messages: [] })

test("Starting shows the prompt of a Claude subagent", () => {
  show(chat({ status: "running", unavailable: "starting" }, { messages: [] }))
  expect(screen.getByText("Starting…")).toBeTruthy()
  expect(screen.getByText("Prompt from the parent agent")).toBeTruthy()
  expect(screen.getByText("Find the entry point")).toBeTruthy()
})

test("Starting a Codex child shows Prompt not readable", () => {
  show(chat({ status: "running", unavailable: "starting", prompt: undefined }, { messages: [] }))
  expect(screen.getByText("Starting…")).toBeTruthy()
  expect(screen.getByText("Prompt not readable")).toBeTruthy()
})

test("A gone file shows Not available, the note and the Claude prompt", () => {
  show(gone({}))
  expect(screen.getByText("Not available")).toBeTruthy()
  expect(screen.getByText("Transcript no longer available")).toBeTruthy()
  expect(screen.getByText("Find the entry point")).toBeTruthy()
  expect(screen.getByRole("heading", { name: "Explore the repo" })).toBeTruthy()
})

test("A compressed child says reading is not supported yet and has no Decode button", () => {
  show(gone({ unavailable: "compressed", prompt: undefined }))
  expect(screen.getByText("Transcript no longer available")).toBeTruthy()
  expect(screen.getByText(/not supported yet/)).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Decode" })).toBeNull()
})

const parentGone = (unavailable: string, archived = false) =>
  show(
    chat(
      { status: "not_available", unavailable, title: undefined, prompt: undefined },
      { messages: [], archived },
    ),
  )

test("An unreadable parent shows only the note and the back link", () => {
  parentGone("gone")
  expect(screen.getByText("Transcript no longer available")).toBeTruthy()
  expect(screen.getByRole("link", { name: /Back to parent chat/ }).getAttribute("href")).toBe(
    "#/agents/s-a",
  )
  expect(screen.queryByRole("heading")).toBeNull()
  expect(screen.queryByText("Not available")).toBeNull()
  expect(screen.queryByText("Prompt from the parent agent")).toBeNull()
})

test("An archived parent points to the chat page and never says not supported yet", () => {
  parentGone("compressed", true)
  expect(screen.getByText(/parent session is archived/)).toBeTruthy()
  expect(screen.getByRole("link", { name: "chat page" }).getAttribute("href")).toBe("#/agents/s-a")
  expect(screen.queryByText(/not supported yet/)).toBeNull()
  expect(screen.queryByText("Prompt from the parent agent")).toBeNull()
})

test("A compressed child with a title is not mistaken for an archived parent", () => {
  show(gone({ unavailable: "compressed", title: "Explore the repo" }))
  expect(screen.queryByText(/parent session is archived/)).toBeNull()
  expect(screen.getByRole("heading", { name: "Explore the repo" })).toBeTruthy()
})

test("A 404 shows the server's message and the back link", () => {
  renderThemed(<SubagentMissing sessionId="s-a" message="no such subagent" />)
  expect(screen.getByText("no such subagent")).toBeTruthy()
  expect(screen.getByRole("link", { name: /Back to parent chat/ })).toBeTruthy()
})

test("An unknown session's message never reads no such subagent", () => {
  renderThemed(<SubagentMissing sessionId="s-x" message="no session s-x" />)
  expect(screen.getByText("no session s-x")).toBeTruthy()
  expect(screen.queryByText(/no such subagent/)).toBeNull()
})

// The page's provider builds its own resolver, so the fake answers at `fetch`.
function stubPictureFiles() {
  vi.stubGlobal("fetch", async (_: unknown, init: RequestInit) => {
    const { candidates } = JSON.parse(String(init.body)) as { candidates: string[] }
    const files = candidates.map((c) => ({
      candidate: c,
      verdict: "found",
      path: `/abs/${c.replace(/^\.\//, "")}`,
      kind: "image",
    }))
    return new Response(JSON.stringify({ files }))
  })
  // jsdom loads no pictures.
  vi.stubGlobal(
    "Image",
    class {
      onload: (() => void) | null = null
      naturalWidth = 10
      naturalHeight = 10
      set src(_: string) {
        queueMicrotask(() => this.onload?.())
      }
    },
  )
}

const report = [
  "Saved shots/a.png and ./shots/a.png, then shots/b.png",
  "Open https://gx.test/#/files/view?path=/abs/shots/c.png",
  "```",
  "shots/d.png",
  "```",
].join("\n")

const partBox = (part: string) => document.querySelector<HTMLElement>(`[data-part="${part}"]`)!

test("a handback report links its file names and shows each picture once", async () => {
  stubPictureFiles()
  setBionicReading(true)
  // A picture of the chat itself, which the report's viewer must not step into.
  const own: SessionChatResponse["messages"] = [
    { id: "m1", role: "agent", kind: "text", text: "shots/chat.png", at: "2026-01-01T00:00:00Z" },
  ]
  try {
    show(
      chat(
        { result: report, result_is_report: true, prompt: "Look at shots/p.png" },
        { messages: own },
      ),
    )
    const box = within(partBox("subagent-result"))
    await box.findByRole("button", { name: "Image 2 of 2" })
    expect(box.getAllByRole("link").map((l) => l.textContent)).toEqual([
      "shots/a.png",
      "./shots/a.png",
      "shots/b.png",
    ])
    expect(box.getAllByRole("img").map((i) => i.getAttribute("alt"))).toEqual(["a.png", "b.png"])
    expect(partBox("subagent-result").textContent).toContain("shots/c.png")
    expect(partBox("subagent-result").querySelectorAll("[data-bionic]").length).toBeGreaterThan(0)
    const prompt = within(partBox("subagent-prompt"))
    expect(prompt.queryByRole("link")).toBeNull()
    expect(prompt.queryByRole("img")).toBeNull()

    fireEvent.click(box.getByRole("button", { name: "Image 1 of 2" }))
    const stage = () => screen.getByTestId("viewer-stage").querySelector("img")!
    expect(stage().getAttribute("src")).toContain("a.png")
    fireEvent.click(screen.getByRole("button", { name: "Next image" }))
    expect(stage().getAttribute("src")).toContain("b.png")
    expect(screen.queryByRole("button", { name: "Next image" })).toBeNull()

    // The same text that is no handback report stays as it was, whatever the status says.
    for (const status of ["done", "stopped"]) {
      cleanup()
      show(chat({ status, result: report }, { messages: own }))
      await screen.findByRole("button", { name: "Image 1 of 1" })
      const plain = within(partBox("subagent-result"))
      expect(plain.queryByRole("link")).toBeNull()
      expect(plain.queryByRole("img")).toBeNull()
    }
  } finally {
    setBionicReading(false)
    vi.unstubAllGlobals()
  }
})

test("with bionic reading on, the prompt and the result box get bold word starts", () => {
  setBionicReading(true)
  try {
    show(chat({ status: "done", prompt: "Find the entry point", result: "Entry point is main.go" }))
    for (const part of ["subagent-prompt", "subagent-result"]) {
      const box = document.querySelector(`[data-part="${part}"]`)
      expect(box?.querySelectorAll("[data-bionic]").length).toBeGreaterThan(0)
    }
  } finally {
    setBionicReading(false)
  }
})
