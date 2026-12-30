import { cleanup, createEvent, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { describe, expect, test, vi } from "vitest"
import { FOCUS_PROMPT_STATE } from "./promptFocus"
import { clearCommandListCache } from "../commands/useCommandList"
import type { SessionChatResponse, SessionInfo, SessionRoundCard } from "../generated/server"
import { roundCards } from "../design/roundFixture"
import {
  accepted,
  chat,
  chatOf,
  composerBox,
  prompts,
  refused,
  render,
  sendButton,
  session,
  stubPrompt,
  type,
  installAgentsPageHooks,
} from "./agentsTestKit"

installAgentsPageHooks()

test("Interrupt replaces Send while Working, with the Working reason, and the box stays editable", async () => {
  render(
    [session("s-1", "p", { status: { state: "working" } })],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  await type("hi")
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
  expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy()
  expect((await composerBox()).value).toBe("hi")
  expect(screen.queryByText(/Send turns on when the chat is idle/)).toBeNull()
})

test("a focus request focuses the prompt when the chat opens; without one it stays unfocused", async () => {
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()))
  expect(document.activeElement).not.toBe(await composerBox())
  cleanup()
  render(
    [session("s-1", "p")],
    { pathname: "/agents/s-1", state: FOCUS_PROMPT_STATE },
    true,
    chatOf(chat()),
  )
  const box = await composerBox()
  await waitFor(() => expect(document.activeElement).toBe(box))
})

test("a focus request does not outlive its navigation: a chat with no composer leaves nothing behind", async () => {
  render(
    [session("s-1", "p", { harness: "other" })],
    { pathname: "/agents/s-1", state: FOCUS_PROMPT_STATE },
    true,
  )
  await screen.findByText("Chat works for Claude and Codex chats only.")
  cleanup()
  render([session("s-2", "p")], "/agents/s-2", true, chatOf(chat()))
  const box = await composerBox()
  expect(document.activeElement).not.toBe(box)
})

test("the reason line names each state in order", async () => {
  const { update } = render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()))
  await composerBox()
  update({ connected: false })
  expect(screen.getByText("Offline. Send turns on when gx reconnects.")).toBeTruthy()
  expect(sendButton().disabled).toBe(true)
  cleanup()
  render([session("s-2", "p", { harness: "other" })], "/agents/s-2", true, chatOf(chat()))
  expect(await screen.findByText("Sending works for Claude and Codex chats only")).toBeTruthy()
  cleanup()
  render(
    [session("s-3", "p", { status: { state: "exited" } })],
    "/agents/s-3",
    true,
    chatOf(chat()),
  )
  expect(await screen.findByText("Exited. Restore it to send.")).toBeTruthy()
  cleanup()
  render(
    [session("s-4", "p", { status: { state: "rate-limited" } })],
    "/agents/s-4",
    true,
    chatOf(chat()),
  )
  expect(await screen.findByText("Rate limited. Send turns on when the chat is idle.")).toBeTruthy()
})

test("Idle with text enables Send; accept clears the draft and the box", async () => {
  prompts.length = 0
  stubPrompt(accepted)
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()))
  expect(sendButton().disabled).toBe(true)
  await type("hello")
  expect(localStorage.getItem("gx.draft.composer.s-1")).toBe("hello")
  fireEvent.click(sendButton())
  await vi.waitFor(() => expect(localStorage.getItem("gx.draft.composer.s-1")).toBeNull())
  expect(prompts).toEqual([expect.objectContaining({ id: "s-1", text: "hello" })])
  expect((await composerBox()).value).toBe("")
})

test("a refusal keeps the draft and shows its reason in red, inline", async () => {
  stubPrompt(refused("prefix-not-allowed", "text may not start with !"))
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()))
  await type("!ls")
  fireEvent.click(sendButton())
  const line = await screen.findAllByText("text may not start with !")
  expect(getComputedStyle(line[0]).color).not.toBe(
    getComputedStyle(screen.getByText("hello there")).color,
  )
  expect((await composerBox()).value).toBe("!ls")
  expect(localStorage.getItem("gx.draft.composer.s-1")).toBe("!ls")
})

test("stale refetches the chat and keeps the draft", async () => {
  stubPrompt(refused("stale"))
  let calls = 0
  render([session("s-1", "p")], "/agents/s-1", true, {
    chat: async () => {
      calls++
      return { kind: "ok", detail: chat() }
    },
  })
  await type("keep me")
  await vi.waitFor(() => expect(calls).toBe(1))
  fireEvent.click(sendButton())
  await vi.waitFor(() => expect(calls).toBe(2))
  expect((await composerBox()).value).toBe("keep me")
})

test("stale with a new conversation (/clear) replaces the messages and keeps the draft", async () => {
  stubPrompt(refused("stale"))
  let calls = 0
  render([session("s-1", "p")], "/agents/s-1", true, {
    chat: async () => {
      calls++
      return {
        kind: "ok",
        detail:
          calls === 1
            ? chat()
            : chat({
                conversation_id: "c2",
                messages: [
                  {
                    id: "n1",
                    role: "agent",
                    kind: "text",
                    text: "after clear",
                    at: "2026-01-01T00:00:00Z",
                  },
                ],
              }),
      }
    },
  })
  await screen.findByText("hello there")
  await type("keep me")
  fireEvent.click(sendButton())
  await screen.findByText("after clear")
  expect(screen.queryByText("hello there")).toBeNull()
  expect((await composerBox()).value).toBe("keep me")
})

test("a Codex session shows its chat, and Send follows the idle rule", async () => {
  prompts.length = 0
  stubPrompt(accepted)
  render([session("s-2", "p", { harness: "codex" })], "/agents/s-2", true, chatOf(chat()))
  expect(await screen.findByText("hello there")).toBeTruthy()
  expect(screen.queryByText(/Chat works for/)).toBeNull()
  expect(screen.queryByText(/Sending works for/)).toBeNull()
  await type("hi")
  expect(sendButton().disabled).toBe(false)
  cleanup()
  render(
    [session("s-3", "p", { harness: "codex", status: { state: "working" } })],
    "/agents/s-3",
    true,
    chatOf(chat()),
  )
  await type("hi")
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
  expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy()
  expect(screen.queryByText(/Send turns on when the chat is idle/)).toBeNull()
})

test("a harness with no chat loads no chat, shows the notice, Show screen opens the screen modal and the composer says why it is off", async () => {
  const chatCalls: unknown[] = []
  const screenCalls: string[] = []
  render([session("s-2", "p", { harness: "other" })], "/agents/s-2", true, {
    chat: async () => {
      chatCalls.push(1)
      return { kind: "ok", detail: chat() }
    },
    screen: async (target) => {
      screenCalls.push(target)
      return { kind: "ok", detail: { rows: ["$ codex"] } } as never
    },
  })
  expect(await screen.findByText("Chat works for Claude and Codex chats only.")).toBeTruthy()
  expect(chatCalls).toEqual([])
  expect(screen.getByText("Sending works for Claude and Codex chats only")).toBeTruthy()
  expect(sendButton().disabled).toBe(true)
  fireEvent.click(screen.getByRole("button", { name: "Show screen" }))
  expect((await screen.findByLabelText("Screen rows")).textContent).toBe("$ codex")
  expect(screenCalls).toEqual(["s-2"])
})

test.each([
  {
    kind: "crashed",
    over: { status: { state: "exited" }, exit: "crashed" },
    label: "Agent crashed",
    buttons: ["Restore", "Restart"],
  },
  {
    kind: "blocked",
    over: { status: { state: "blocked" } },
    label: "Waiting at a prompt in the terminal",
    buttons: ["Show screen"],
  },
  {
    kind: "rate-limit",
    over: { status: { state: "rate-limited" } },
    label: "Rate limited",
    buttons: [],
  },
] as { kind: string; over: Partial<SessionInfo>; label: string; buttons: string[] }[])(
  "a non-Claude session with a $kind failure shows the banner with only its buttons",
  async (c) => {
    render(
      [
        session("s-2", "p", {
          ...c.over,
          harness: "other",
          failure: { kind: c.kind, label: c.label },
        }),
      ],
      "/agents/s-2",
      true,
    )
    const banner = within(await screen.findByRole("region", { name: "Session failure" }))
    expect(banner.getByText(c.label)).toBeTruthy()
    expect(banner.queryAllByRole("button").map((b) => b.textContent)).toEqual(c.buttons)
    expect(screen.queryByRole("button", { name: "New chat" })).toBeNull()
    expect(screen.getByText("Chat works for Claude and Codex chats only.")).toBeTruthy()
  },
)

test.each(["auth", "stalled"])(
  "a non-Claude session with a %s failure, which needs a transcript, or none, shows no banner",
  async (kind) => {
    render(
      [session("s-2", "p", { harness: "other", failure: { kind, label: "x" } })],
      "/agents/s-2",
      true,
    )
    await screen.findByText("Chat works for Claude and Codex chats only.")
    expect(screen.queryByRole("region", { name: "Session failure" })).toBeNull()
    cleanup()
    render([session("s-2", "p", { harness: "other" })], "/agents/s-2", true)
    await screen.findByText("Chat works for Claude and Codex chats only.")
    expect(screen.queryByRole("region", { name: "Session failure" })).toBeNull()
  },
)

test("a design session shows its plain chat, and links to its map's design page", async () => {
  const round = [
    { id: "q1", header: "Pick", question: "Which one?", options: [] },
  ] as unknown as SessionRoundCard[]
  render(
    [session("s-1", "p", { design: true, ticket: "gx:map/01" })],
    "/agents/s-1",
    true,
    chatOf(chat({ questions: roundCards(round) })),
  )
  fireEvent.click(await screen.findByRole("button", { name: "Chat" }))
  expect(screen.getByText("hello there")).toBeTruthy()
  expect(screen.getByRole("link", { name: "Open design page →" }).getAttribute("href")).toBe(
    "#/d/gx:map",
  )
  cleanup()
  render([session("s-1", "p", { ticket: "gx:map/01" })], "/agents/s-1", true, chatOf(chat()))
  await screen.findByText("hello there")
  expect(screen.queryByRole("link", { name: "Open design page →" })).toBeNull()
})

test("the draft is back after a remount, and one written through the store shows in the box", async () => {
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()))
  await type("draft")
  cleanup()
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()))
  expect((await composerBox()).value).toBe("draft")
  cleanup()
  localStorage.setItem("gx.draft.composer.s-2", "from the design page")
  render([session("s-2", "p")], "/agents/s-2", true, chatOf(chat()))
  expect((await composerBox()).value).toBe("from the design page")
})

const failureCases: {
  kind: string
  over: Partial<SessionInfo>
  label: string
  text?: string
  buttons: string[]
  reason?: string
  sendOff: boolean
}[] = [
  {
    kind: "crashed",
    over: { status: { state: "exited" }, exit: "crashed" },
    label: "Agent crashed",
    buttons: ["Restore", "Restart"],
    sendOff: true,
  },
  {
    kind: "ended",
    over: { status: { state: "exited" }, exit: "clean" },
    label: "Session ended",
    buttons: ["Restore"],
    reason: "Exited. Restore it to send.",
    sendOff: true,
  },
  {
    kind: "auth",
    over: {},
    label: "Not signed in",
    text: "Run /login",
    buttons: ["Retry"],
    sendOff: false,
  },
  {
    kind: "stalled",
    over: { status: { state: "working" } },
    label: "No progress for 15 min",
    buttons: ["Screen"],
    sendOff: true,
  },
  {
    kind: "blocked",
    over: { status: { state: "blocked" } },
    label: "Waiting at a prompt in the terminal",
    buttons: ["Show screen"],
    sendOff: false,
  },
  {
    kind: "rate-limit",
    over: { status: { state: "rate-limited" } },
    label: "Rate limited",
    text: "resets at 5pm",
    buttons: [],
    reason: "Rate limited. Send turns on when the chat is idle.",
    sendOff: true,
  },
]

test.each(failureCases)(
  "$kind failure: label, text, only its buttons, and the composer state",
  async (c) => {
    const failure = { kind: c.kind, label: c.label, text: c.text }
    render([session("s-1", "p", { ...c.over, failure })], "/agents/s-1", true, chatOf(chat()))
    const banner = within(await screen.findByRole("region", { name: "Session failure" }))
    expect(banner.getByText(c.label)).toBeTruthy()
    if (c.text) expect(banner.getByText(c.text)).toBeTruthy()
    expect(banner.queryAllByRole("button").map((b) => b.textContent)).toEqual(c.buttons)
    expect(screen.queryByRole("button", { name: "New chat" })).toBeNull()
    expect(screen.getByText("hello there")).toBeTruthy()
    if (c.kind === "crashed") {
      // A crashed session's box is locked: a reason line, no textarea, no Send.
      expect(screen.getByText("Messages are off until the session is restored.")).toBeTruthy()
      expect(screen.queryByRole("textbox")).toBeNull()
      expect(banner.getByText("The process exited. Your history is kept.")).toBeTruthy()
      return
    }
    await type("hi")
    if (c.reason) expect(screen.getByText(c.reason)).toBeTruthy()
    // A Working session shows Interrupt in place of Send.
    if (c.over.status?.state === "working")
      expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
    else expect(sendButton().disabled).toBe(c.sendOff)
  },
)

test("Retry on an auth failure posts continue with the last message id", async () => {
  prompts.length = 0
  stubPrompt(accepted)
  render(
    [session("s-1", "p", { failure: { kind: "auth", label: "Not signed in" } })],
    "/agents/s-1",
    true,
    chatOf(chat()),
  )
  fireEvent.click(await screen.findByRole("button", { name: "Retry" }))
  await vi.waitFor(() =>
    expect(prompts).toEqual([
      expect.objectContaining({ id: "s-1", text: "continue", last_message: "m1" }),
    ]),
  )
})

const driven = [
  { kind: "Queue", over: { queue: true } },
  { kind: "Design", over: { design: true } },
  { kind: "Triage", over: { flow: "triage", flow_key: "p" } },
]

test.each(driven)("a $kind agent opens with the composer off; confirm turns it on", async (c) => {
  prompts.length = 0
  stubPrompt(accepted)
  render([session("s-1", "p", c.over)], "/agents/s-1", true, chatOf(chat()))
  expect(await screen.findByText("gx is driving this session. Turn on to type here.")).toBeTruthy()
  expect(screen.queryByRole("textbox", { name: "Message" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Send" })).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Turn on composer" }))
  const dialog = within(
    await screen.findByRole("dialog", { name: `Turn on composer for ${c.kind} agent` }),
  )
  fireEvent.click(dialog.getByRole("button", { name: "Turn on composer" }))
  await type("hi")
  await vi.waitFor(() => expect(sendButton().disabled).toBe(false))
  expect(screen.queryByText("gx is driving this session. Turn on to type here.")).toBeNull()
  fireEvent.click(sendButton())
  await vi.waitFor(() =>
    expect(prompts).toEqual([expect.objectContaining({ id: "s-1", text: "hi" })]),
  )
})

test("Cancel keeps a Queue agent's composer off", async () => {
  render([session("s-1", "p", { queue: true })], "/agents/s-1", true, chatOf(chat()))
  fireEvent.click(await screen.findByRole("button", { name: "Turn on composer" }))
  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }))
  expect(screen.queryByRole("dialog")).toBeNull()
  expect(screen.getByText("gx is driving this session. Turn on to type here.")).toBeTruthy()
  expect(screen.queryByRole("textbox", { name: "Message" })).toBeNull()
})

test("a plain session shows no locked card", async () => {
  render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()))
  await composerBox()
  expect(screen.queryByRole("button", { name: "Turn on composer" })).toBeNull()
})

const canned = {
  degraded: false,
  entries: [
    { name: "compact", aliases: [], arg_hint: "", description: "Compact", source: "built-in" },
    { name: "context", aliases: [], arg_hint: "", description: "Context", source: "built-in" },
    { name: "help", aliases: [], arg_hint: "", description: "Help", source: "built-in" },
  ],
}

function stubCommands(
  commandsReply: () => Promise<Response> = async () => new Response(JSON.stringify(canned)),
) {
  clearCommandListCache()
  prompts.length = 0
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init: { body: string }) => {
      if (url.startsWith("/v1/sessions/commands")) return commandsReply()
      if (url === "/v1/sessions/prompt") {
        prompts.push(JSON.parse(init.body))
        return accepted()
      }
      return new Response("{}")
    }),
  )
}

const noMatchLine = (typed: string) =>
  screen.findByText(
    (_, el) =>
      el?.tagName === "P" && (el.textContent ?? "").startsWith(`No command matches ${typed}.`),
  )

const options = () => screen.queryAllByRole("option").map((o) => o.textContent)

const commandReads = () =>
  vi
    .mocked(globalThis.fetch)
    .mock.calls.filter(([url]) => String(url).startsWith("/v1/sessions/commands")).length

describe("completion menu", () => {
  test("no command read while the composer cannot send", async () => {
    stubCommands()
    render(
      [session("s-1", "p", { status: { state: "rate-limited" } })],
      "/agents/s-1",
      true,
      chatOf(chat()),
      true,
    )
    await composerBox()
    await type("/co")
    expect(commandReads()).toBe(0)
  })

  test("no command read on mount, one on the first /", async () => {
    stubCommands()
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await composerBox()
    expect(commandReads()).toBe(0)
    await type("/")
    await vi.waitFor(() => expect(commandReads()).toBe(1))
  })

  test("/ opens, /co filters, a space closes, Escape closes", async () => {
    stubCommands()
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("/")
    await vi.waitFor(() => expect(options()).toHaveLength(3))
    await type("/co")
    expect(options()).toHaveLength(2)
    await type("/co ")
    expect(screen.queryByRole("listbox")).toBeNull()
    await type("/co")
    expect(screen.queryByRole("listbox")).not.toBeNull()
    fireEvent.keyDown(await composerBox(), { key: "Escape" })
    expect(screen.queryByRole("listbox")).toBeNull()
  })

  test("Down then Enter fills and sends nothing; Cmd+Enter sends the typed text", async () => {
    stubCommands()
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("/co")
    await vi.waitFor(() => expect(options()).toHaveLength(2))
    const box = await composerBox()
    fireEvent.keyDown(box, { key: "ArrowDown" })
    fireEvent.keyDown(box, { key: "Enter" })
    expect(box.value).toBe("/context ")
    expect(prompts).toEqual([])
    await type("/co")
    fireEvent.keyDown(box, { key: "Enter", metaKey: true })
    await vi.waitFor(() => expect(prompts).toEqual([expect.objectContaining({ text: "/co" })]))
  })

  test("Down and Up move the selected row, and Tab fills like Enter", async () => {
    stubCommands()
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("/co")
    await vi.waitFor(() => expect(options()).toHaveLength(2))
    const box = await composerBox()
    const selected = () => screen.getAllByRole("option").map((o) => o.getAttribute("aria-selected"))
    expect(selected()).toEqual(["true", "false"])
    fireEvent.keyDown(box, { key: "ArrowDown" })
    expect(selected()).toEqual(["false", "true"])
    fireEvent.keyDown(box, { key: "ArrowUp" })
    expect(selected()).toEqual(["true", "false"])
    fireEvent.keyDown(box, { key: "Tab" })
    expect(box.value).toBe("/compact ")
    expect(prompts).toEqual([])
  })

  test("a click fills the row", async () => {
    stubCommands()
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("/h")
    fireEvent.click(await screen.findByRole("option"))
    expect((await composerBox()).value).toBe("/help ")
  })

  test("with no match Enter is not taken", async () => {
    stubCommands()
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("/zzz")
    expect(await noMatchLine("/zzz")).toBeTruthy()
    const box = await composerBox()
    const ev = createEvent.keyDown(box, { key: "Enter" })
    fireEvent(box, ev)
    expect(ev.defaultPrevented).toBe(false)
  })

  test("no match keeps the menu open with the text, until a space", async () => {
    stubCommands()
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("/zzz")
    await noMatchLine("/zzz")
    expect((await composerBox()).value).toBe("/zzz")
    await type("/zzz ")
    expect(screen.queryByText("Esc closes")).toBeNull()
  })

  test("loading shows one line while the list never arrives, and Send still posts the text", async () => {
    stubCommands(() => new Promise<Response>(() => {}))
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("/co")
    await screen.findByText("Loading commands…")
    expect(screen.queryByRole("listbox")).toBeNull()
    fireEvent.keyDown(await composerBox(), { key: "Enter", metaKey: true })
    await vi.waitFor(() => expect(prompts).toEqual([expect.objectContaining({ text: "/co" })]))
    expect(prompts[0]).not.toHaveProperty("slide")
  })

  test("a failing list shows the notice, and Send still posts the text", async () => {
    stubCommands(async () => new Response("{}", { status: 500 }))
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("/co")
    await screen.findByText("⚠ Skills could not load. Built-ins only.")
    fireEvent.keyDown(await composerBox(), { key: "Enter", metaKey: true })
    await vi.waitFor(() => expect(prompts).toEqual([expect.objectContaining({ text: "/co" })]))
  })

  test("a degraded list shows the built-ins under the notice", async () => {
    stubCommands(async () => new Response(JSON.stringify({ ...canned, degraded: true })))
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("/co")
    await screen.findByText("⚠ Skills could not load. Built-ins only.")
    await vi.waitFor(() => expect(options()).toHaveLength(2))
  })

  test("a composer that cannot send shows no menu", async () => {
    stubCommands()
    render(
      [session("s-1", "p", { status: { state: "working" } })],
      "/agents/s-1",
      true,
      chatOf(chat()),
      true,
    )
    await type("/co")
    expect(screen.queryByRole("listbox")).toBeNull()
  })

  test("$ opens nothing for a Claude session", async () => {
    stubCommands()
    render([session("s-1", "p")], "/agents/s-1", true, chatOf(chat()), true)
    await type("$ab")
    expect(screen.queryByRole("listbox")).toBeNull()
    expect(screen.queryByText(/Loading commands/)).toBeNull()
  })

  describe("Codex", () => {
    const builtIns = {
      degraded: false,
      entries: [
        { name: "compact", aliases: [], arg_hint: "", description: "Compact", source: "built-in" },
      ],
    }
    const skills = {
      degraded: false,
      entries: [
        {
          name: "gx-implement",
          aliases: [],
          arg_hint: "",
          description: "Implement",
          source: "skill",
        },
        { name: "gx-tdd", aliases: [], arg_hint: "", description: "TDD", source: "skill" },
      ],
    }
    const kinds: string[] = []
    const codex = () => {
      kinds.length = 0
      stubCommands(async () => new Response("{}"))
      const base = globalThis.fetch as unknown as (
        url: string,
        init: { body: string },
      ) => Promise<Response>
      vi.stubGlobal(
        "fetch",
        vi.fn(async (url: string, init: { body: string }) => {
          if (!url.startsWith("/v1/sessions/commands")) return base(url, init)
          const kind = new URL(url, "http://x").searchParams.get("kind") ?? ""
          kinds.push(kind)
          return new Response(JSON.stringify(kind === "$" ? skills : builtIns))
        }),
      )
      render([session("s-1", "p", { harness: "codex" })], "/agents/s-1", true, chatOf(chat()), true)
    }

    test("/ lists built-ins only", async () => {
      codex()
      await type("/")
      await vi.waitFor(() => expect(options()).toHaveLength(1))
      expect(options()[0]).toContain("/compact")
      expect(kinds).toEqual(["/"])
    })

    test("$ in a later word lists skills, and a click replaces only that word", async () => {
      codex()
      await type("use $gx-t")
      await vi.waitFor(() => expect(options()).toHaveLength(1))
      expect(options()[0]).toContain("$gx-tdd")
      fireEvent.click(screen.getByRole("option"))
      const box = await composerBox()
      expect(box.value).toBe("use $gx-tdd ")
      expect(box.selectionStart).toBe("use $gx-tdd ".length)
      expect(screen.queryByRole("listbox")).toBeNull()
      expect(prompts).toEqual([])
    })

    test("a draft starting with /gx- keeps the $ hint", async () => {
      codex()
      await type("/gx-tdd")
      expect(screen.getByText("Codex skills start with $. Type $gx-... instead.")).toBeTruthy()
    })
  })
})

test("a /clear echo leaves with the old conversation, though the old one began with its own /clear", async () => {
  stubPrompt(accepted)
  const at = "2026-01-01T00:00:00Z"
  const clear = (id: string) => ({ id, role: "person", kind: "command", text: "/clear", at })
  let next = chat({ messages: [clear("o1")] as SessionChatResponse["messages"] })
  const { emit } = render([session("s-1", "p")], "/agents/s-1", true, {
    chat: async () => ({ kind: "ok", detail: next }),
  })
  await type("/clear")
  fireEvent.click(sendButton())
  // The echo waits: the old conversation shows one /clear of its own, and the sent one.
  await vi.waitFor(() => expect(screen.getAllByText("/clear")).toHaveLength(2))
  next = chat({ conversation_id: "c2", messages: [clear("n1")] as SessionChatResponse["messages"] })
  emit("s-1")
  await vi.waitFor(() => expect(screen.getAllByText("/clear")).toHaveLength(1))
  expect(prompts.at(-1)?.text).toBe("/clear")
})

test("Codex /clear hides the old conversation before Codex reports the new conversation id", async () => {
  stubPrompt(accepted)
  let next = chat()
  const { emit } = render(
    [
      session("s-1", "p", {
        harness: "codex",
        usage: { estimated_cost: 0.08 },
      }),
    ],
    "/agents/s-1",
    true,
    { chat: async () => ({ kind: "ok", detail: next }) },
  )
  await screen.findByText("hello there")
  expect(screen.getByRole("button", { name: "Cost details" }).textContent).toBe("≈$0.08")

  await type("/clear ")
  fireEvent.click(sendButton())
  await vi.waitFor(() => expect(screen.queryByText("hello there")).toBeNull())
  expect(screen.queryByText("/clear")).toBeNull()
  expect(screen.queryByRole("button", { name: "Cost details" })).toBeNull()

  await vi.waitFor(async () => expect((await composerBox()).value).toBe(""))
  await type("first prompt")
  fireEvent.click(sendButton())
  await screen.findByText("first prompt")
  expect(screen.queryByText("hello there")).toBeNull()

  next = chat({
    conversation_id: "c2",
    messages: [
      {
        id: "n1",
        role: "person",
        kind: "prompt",
        text: "first prompt",
        at: "2026-01-01T00:00:00Z",
      },
    ],
  })
  emit("s-1")
  await vi.waitFor(() => expect(screen.getAllByText("first prompt")).toHaveLength(1))
})
