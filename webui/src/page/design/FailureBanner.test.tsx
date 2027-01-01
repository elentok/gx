import { ChakraProvider } from "@chakra-ui/react"
import {
  act,
  cleanup,
  fireEvent,
  render as renderWith,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import type { SignInApi } from "../../claude/api"
import { BLOCKED_LOGINS, loginConnection, OPEN_LOGINS } from "../../claude/claudeTestKit"
import { closeClaudeSignIn, useClaudeSignInOpen } from "../../claude/signInOpen"
import { ConnectionContext, type Connection, type ConnectionState } from "../../connection"
import type { ClaudeCheckResult } from "../../generated/claudelogin"
import type {
  FailureLogin,
  MapStep,
  SessionChatResponse,
  SessionFailure,
  SessionInfo,
  SessionResult,
} from "../../generated/server"
import { designRoutes } from "../../design/designRoutes"
import { shellRoutes } from "../../shell/shellRoutes"
import { renderThemed } from "../../ui/render"
import { system } from "../../ui/theme"
import { WriteError } from "../../useWrite"
import { FailureBanner } from "./FailureBanner"
import type { PostKeys } from "../../design/keys"
import { roundCards } from "../../design/roundFixture"
import type { FetchPermission } from "../../design/permission"
import { stateToken, type OpenDesign, type ResumeSession } from "../../design/open"
import type { PostPrompt } from "../../design/prompt"
import type { FetchScreen } from "../../design/screen"

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const session = (state: string, failure?: SessionFailure, harness = "claude"): SessionInfo => ({
  id: "s-a",
  project: "gx",
  dir: "/x",
  harness,
  ticket: "gx:a/01",
  design: true,
  status: { state } as SessionInfo["status"],
  status_changed_at: new Date().toISOString(),
  run_started_at: new Date().toISOString(),
  unread: {},
  actionable: {},
  auto_advance: true,
  auto_queue: false,
  cost_orange_limit: 5,
  cost_red_limit: 15,
  failure,
})

const chat: SessionChatResponse = {
  conversation_id: "c1",
  messages: [{ id: "m9", role: "agent", kind: "text", text: "hi", at: new Date().toISOString() }],
  questions: [],
  links: [],
}

const ok: SessionResult = { session: session("idle") }

const steps = (done: boolean): MapStep[] => [
  { step: "chart", label: "Chart", state: "done" },
  { step: "done", label: "Done", state: done ? "done" : "todo" },
]

function render(
  s: SessionInfo,
  opts: {
    done?: boolean
    post?: PostPrompt
    resume?: ResumeSession
    openDesign?: OpenDesign
    screen?: FetchScreen
    chat?: SessionChatResponse
  } = {},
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
    refresh: () => {},
  } as unknown as Connection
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
            rows: [],
            queueable: false,
            queued: false,
            steps: steps(!!opts.done),
            slices: [{ address: "gx:a-impl", exists: true, archived: false }],
          },
        }),
        chat: async () => ({ kind: "ok", detail: opts.chat ?? chat }),
        prompt: opts.post,
        resume: opts.resume,
        openDesign: opts.openDesign,
        screen: opts.screen,
      },
      designRoutes,
    ),
    { initialEntries: ["/d/gx:a"] },
  )
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <RouterProvider router={router} />
    </ConnectionContext.Provider>,
  )
}

const banner = () => screen.findByRole("region", { name: "Session failure" })
const buttonsOf = (el: HTMLElement) =>
  within(el)
    .queryAllByRole("button")
    .map((b) => b.textContent)
const composer = () => screen.queryByRole("form", { name: "Composer" })

test.each([
  ["crashed", "exited", "Crashed", ["Restore", "Restart"], true],
  ["ended", "exited", "Ended", ["Restore", "Restart"], true],
  ["auth", "blocked", "Signed out", ["Retry"], false],
  ["rate-limit", "blocked", "Rate limited", [], false],
  ["stalled", "working", "Stalled", ["Screen", "Restart"], false],
  ["blocked", "blocked", "Blocked", ["Show screen"], false],
])(
  "a %s failure shows its label, text and buttons",
  async (kind, state, label, buttons, replaces) => {
    render(session(state, { kind, label, text: `${kind} text` }))
    const el = await banner()
    expect(within(el).getByText(label)).toBeTruthy()
    expect(within(el).getByText(`${kind} text`)).toBeTruthy()
    expect(buttonsOf(el)).toEqual(buttons)
    await waitFor(() => expect(composer() === null).toBe(replaces))
  },
)

test("a live failure keeps the composer, disabled unless the session is Idle", async () => {
  render(session("rate-limited", { kind: "auth", label: "Signed out" }))
  await banner()
  fireEvent.click(await screen.findByRole("button", { name: "Add a note" }))
  expect(((await screen.findByLabelText("Message")) as HTMLTextAreaElement).disabled).toBe(true)
})

test("a Blocked failure keeps the composer and offers Show screen", async () => {
  render(session("blocked", { kind: "blocked", label: "Blocked", why: "permission" }))
  expect(buttonsOf(await banner())).toEqual(["Show screen"])
  await waitFor(() => expect(composer()).not.toBeNull())
})

test.each(["crashed", "ended"])(
  "a %s session shows Restore and Restart and a disabled message box with its reason",
  async (kind) => {
    render(session("exited", { kind, label: "Session failed" }))
    expect(buttonsOf(await banner())).toEqual(["Restore", "Restart"])
    const box = await screen.findByLabelText("Composer disabled")
    expect(box.textContent).toContain("Message box off: the session stopped.")
  },
)

/** The banner as the presentation page draws it, with "New chat". */
function renderWithNewChat(
  failure: SessionFailure,
  resume?: ResumeSession,
  onNewChat: () => void = () => {},
) {
  const state = { connected: true, tick: 0 } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    refresh: () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <FailureBanner
        failure={failure}
        session={session("exited", failure)}
        address=""
        newSession={false}
        resume={resume}
        onNewChat={onNewChat}
      />
    </ConnectionContext.Provider>,
  )
}

const ended = { kind: "ended", label: "Session ended" } as SessionFailure

test("an ended chat shows Restore and New chat", async () => {
  const onNewChat = vi.fn()
  renderWithNewChat(ended, undefined, onNewChat)
  const el = await banner()
  expect(buttonsOf(el)).toEqual(["Restore", "New chat"])
  fireEvent.click(within(el).getByRole("button", { name: "New chat" }))
  expect(onNewChat).toHaveBeenCalledOnce()
})

test("an ended chat with Restore off shows New chat alone", async () => {
  renderWithNewChat({ ...ended, recrashed: true })
  expect(buttonsOf(await banner())).toEqual(["New chat"])
})

test("an ended chat whose Restore is refused for good shows New chat alone", async () => {
  renderWithNewChat(ended, async () => refusal("no-resume"))
  fireEvent.click(await screen.findByRole("button", { name: "Restore" }))
  await waitFor(async () => expect(buttonsOf(await banner())).toEqual(["New chat"]))
})

test("a crashed chat shows no New chat", async () => {
  renderWithNewChat({ kind: "crashed", label: "Crashed" } as SessionFailure)
  expect(buttonsOf(await banner())).toEqual(["Restore"])
})

test("a rate limit without text shows its label alone", async () => {
  render(session("blocked", { kind: "rate-limit", label: "Rate limited" }))
  const el = await banner()
  expect(el.textContent).toBe("Rate limited")
})

test("Retry on a rate-limited Codex Design requests the failed turn", async () => {
  const row = session("rate-limited", { kind: "rate-limit", label: "Rate limited" }, "codex")
  const post = vi.fn<PostPrompt>(async () => ok)
  render(row, { post })
  fireEvent.click(within(await banner()).getByRole("button", { name: "Retry" }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith({
      id: row.id,
      text: "",
      last_message: "m9",
      retry_rate_limit: stateToken(row),
    }),
  )
})

test("Retry sends continue with the last message id", async () => {
  const post = vi.fn<PostPrompt>(async () => ok)
  render(session("blocked", { kind: "auth", label: "Signed out" }), { post })
  fireEvent.click(await screen.findByRole("button", { name: "Retry" }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith({ id: "s-a", text: "continue", last_message: "m9" }),
  )
})

test("a Done Design hides the composer and the ended banner and links the implementation epic", async () => {
  render(session("exited", { kind: "ended", label: "Ended" }), { done: true })
  expect(await screen.findByRole("link", { name: /Open implementation epic/ })).toBeTruthy()
  expect(screen.queryByRole("region", { name: "Session failure" })).toBeNull()
  expect(composer()).toBeNull()
})

test("a Done Design still shows a crashed banner", async () => {
  render(session("exited", { kind: "crashed", label: "Crashed" }), { done: true })
  expect(buttonsOf(await banner())).toEqual(["Restore", "Restart"])
  expect(composer()).toBeNull()
})

test("a non-Claude session shows the kinds that need no transcript", async () => {
  render(session("exited", { kind: "crashed", label: "Crashed" }, "other"))
  expect(buttonsOf(await banner())).toEqual(["Restore", "Restart"])
  cleanup()
  render(session("blocked", { kind: "auth", label: "Signed out" }, "other"))
  await screen.findByText(/Chat works for Claude and Codex sessions only/)
  expect(screen.queryByRole("region", { name: "Session failure" })).toBeNull()
})

const crashed = (recrashed?: boolean) =>
  session("exited", { kind: "crashed", label: "Crashed", recrashed })
const refusal = (reason: string): SessionResult => ({
  refused: true,
  reason,
  message: `refused ${reason}`,
})

test("Restore sends the state token and keeps a half-answered round's draft", async () => {
  const resume = vi.fn<ResumeSession>(async () => ok)
  const round: SessionChatResponse = {
    ...chat,
    questions: roundCards([{ label: "1", title: "Name", body: "What name?", kind: "text" }]),
  }
  render(crashed(), { resume, chat: round })
  const answer = (await screen.findByLabelText("Answer to question 1")) as HTMLTextAreaElement
  fireEvent.change(answer, { target: { value: "half an answer" } })
  fireEvent.click(await screen.findByRole("button", { name: "Restore" }))
  await waitFor(() => expect(resume).toHaveBeenCalledTimes(1))
  const body = resume.mock.calls[0][0]
  expect(body.id).toBe("s-a")
  expect(body.state).toMatch(/^s-a:exited:\d+$/)
  expect(
    ((await screen.findByLabelText("Answer to question 1")) as HTMLTextAreaElement).value,
  ).toBe("half an answer")
})

test("an ended session's New session opens a new one without a state token", async () => {
  const openDesign = vi.fn<OpenDesign>(async () => ok)
  render(crashed(), { openDesign })
  fireEvent.click(within(await banner()).getByRole("button", { name: "Restart" }))
  await waitFor(() => expect(openDesign).toHaveBeenCalledWith({ epic: "gx:a", new: true }))
})

test("a stalled live session's New session confirms, then sends the state token", async () => {
  const openDesign = vi.fn<OpenDesign>(async () => ok)
  const confirm = vi.spyOn(window, "confirm").mockReturnValue(true)
  render(session("working", { kind: "stalled", label: "Stalled" }), { openDesign })
  fireEvent.click(within(await banner()).getByRole("button", { name: "Restart" }))
  await waitFor(() => expect(openDesign).toHaveBeenCalledTimes(1))
  expect(confirm).toHaveBeenCalled()
  const body = openDesign.mock.calls[0][0]
  expect(body.new).toBe(true)
  expect(body.state).toMatch(/^s-a:working:\d+$/)
  confirm.mockRestore()
})

test("a quick re-crash hides Restore and makes New session primary", async () => {
  render(crashed(true))
  const el = await banner()
  expect(buttonsOf(el)).toEqual(["Restart"])
  expect(within(el).getByRole("button", { name: "Restart" }).getAttribute("data-tone")).toBe(
    "running",
  )
})

test.each(["dir-gone", "no-resume", "project-not-registered"])(
  "a %s refusal hides Restore, says why and makes New session primary",
  async (reason) => {
    const resume = vi.fn<ResumeSession>(async () => refusal(reason))
    render(crashed(), { resume })
    fireEvent.click(await screen.findByRole("button", { name: "Restore" }))
    await waitFor(() =>
      expect(buttonsOf(screen.getByRole("region", { name: "Session failure" }))).toEqual([
        "Restart",
      ]),
    )
    expect(within(await banner()).getByRole("alert").textContent).toBe(`refused ${reason}`)
    expect(screen.queryByRole("dialog")).toBeNull()
  },
)

test("an unarchive-failed refusal keeps Restore for a second try", async () => {
  const resume = vi.fn<ResumeSession>(async () => ok)
  resume.mockResolvedValueOnce(refusal("unarchive-failed"))
  render(crashed(), { resume })
  fireEvent.click(await screen.findByRole("button", { name: "Restore" }))
  const el = await banner()
  await waitFor(() =>
    expect(within(el).getByRole("alert").textContent).toBe("refused unarchive-failed"),
  )

  await act(async () => void fireEvent.click(within(el).getByRole("button", { name: "Restore" })))

  expect(resume).toHaveBeenCalledTimes(2)
  expect(within(el).queryByRole("alert")).toBeNull()
})

const goneRefusal = { ...refusal("dir-gone"), gone_dir: "/src/gone" }

/** Restore of a plain chat whose folder is gone, up to the open folder dialog. */
async function openFolderDialog(afterPick: SessionResult[] = [ok]) {
  vi.stubGlobal("fetch", async (input: RequestInfo | URL) =>
    String(input).startsWith("/v1/projects/worktrees")
      ? new Response(
          JSON.stringify([
            { project: "gx", root: "/src/gx", worktrees: ["/src/wt/feature", "/src/wt/main"] },
          ]),
        )
      : new Response("not found", { status: 404 }),
  )
  const resume = vi.fn<ResumeSession>(async () => afterPick.shift() ?? ok)
  resume.mockResolvedValueOnce(goneRefusal)
  render({ ...crashed(), name: "Fish prompt" }, { resume })
  fireEvent.click(await screen.findByRole("button", { name: "Restore" }))
  const dialog = await screen.findByRole("dialog", { name: "Restore Fish prompt" })
  const submit = () => within(dialog).getByRole<HTMLButtonElement>("button", { name: "Restore" })
  await waitFor(() => expect(submit().disabled).toBe(false))
  return { resume, dialog, submit }
}

// The open dialog hides the page from the accessibility tree.
const pageBanner = () => screen.getByRole("region", { name: "Session failure", hidden: true })

test("a plain chat with a gone folder picks a new one in a dialog and keeps Restore", async () => {
  const { resume, dialog } = await openFolderDialog()
  expect(
    within(dialog).getByText("Its folder /src/gone is gone. Pick where the chat continues."),
  ).toBeTruthy()
  expect(within(pageBanner()).queryByRole("alert", { hidden: true })).toBeNull()
  expect(within(pageBanner()).getByRole("button", { name: "Restore", hidden: true })).toBeTruthy()

  const picker = within(dialog).getByRole("combobox", { name: "Worktree" })
  await act(async () => picker.focus())
  fireEvent.change(picker, { target: { value: "feature" } })
  fireEvent.click(screen.getByRole("option", { name: /feature/ }))
  fireEvent.click(within(dialog).getByRole("button", { name: "Restore" }))

  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  expect(resume.mock.calls[1][0]).toEqual({
    id: "s-a",
    state: expect.stringMatching(/^s-a:exited:\d+$/),
    dir: "/src/wt/feature",
  })
})

test("a refusal shows in the folder dialog only, and a second try works", async () => {
  const { resume, dialog, submit } = await openFolderDialog([refusal("session-live")])
  fireEvent.click(submit())
  await waitFor(() =>
    expect(within(dialog).getByRole("alert").textContent).toBe("refused session-live"),
  )
  expect(within(pageBanner()).queryByRole("alert", { hidden: true })).toBeNull()

  fireEvent.click(submit())
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  expect(resume).toHaveBeenCalledTimes(3)
})

test("a refusal in the folder dialog that no retry can fix hides the page's Restore", async () => {
  const { dialog, submit } = await openFolderDialog([refusal("no-resume")])
  fireEvent.click(submit())
  await waitFor(() =>
    expect(within(dialog).getByRole("alert").textContent).toBe("refused no-resume"),
  )
  expect(within(pageBanner()).queryByRole("button", { name: "Restore", hidden: true })).toBeNull()
})

test.each(["Cancel", "Escape"])(
  "%s closes the folder dialog, changes nothing and focuses Restore",
  async (how) => {
    const { resume, dialog } = await openFolderDialog()
    if (how === "Cancel") fireEvent.click(within(dialog).getByRole("button", { name: how }))
    else fireEvent.keyDown(document.body, { key: how })
    expect(screen.queryByRole("dialog")).toBeNull()
    const el = await banner()
    expect(buttonsOf(el)).toEqual(["Restore", "Restart"])
    expect(within(el).queryByRole("alert")).toBeNull()
    expect(document.activeElement).toBe(within(el).getByRole("button", { name: "Restore" }))
    expect(resume).toHaveBeenCalledTimes(1)
  },
)

test("another refusal stays in the banner, and a second try clears it", async () => {
  let answer: (res: SessionResult) => void = () => {}
  const resume = vi.fn<ResumeSession>(() => new Promise((resolve) => (answer = resolve)))
  render(crashed(), { resume })
  const restore = () => screen.getByRole<HTMLButtonElement>("button", { name: "Restore" })
  fireEvent.click(await screen.findByRole("button", { name: "Restore" }))
  await act(async () => answer(refusal("session-live")))

  expect(within(await banner()).getByRole("alert").textContent).toBe("refused session-live")
  expect(restore().disabled).toBe(false)

  fireEvent.click(restore())
  expect(restore().disabled).toBe(true)
  expect(within(await banner()).queryByRole("alert")).toBeNull()
  await act(async () => answer(ok))

  expect(resume).toHaveBeenCalledTimes(2)
  expect(within(await banner()).queryByRole("alert")).toBeNull()
})

test("a failed launch shows the server's error in the banner", async () => {
  render(crashed(), {
    resume: async () => {
      throw new WriteError("claude did not start")
    },
  })
  fireEvent.click(await screen.findByRole("button", { name: "Restore" }))
  const alert = await within(await banner()).findByRole("alert")
  expect(alert.textContent).toBe("claude did not start")
})

test("Show screen shows the rows and Refresh fetches them again", async () => {
  const fetchRows = vi
    .fn<FetchScreen>()
    .mockResolvedValueOnce({ kind: "ok", detail: { rows: ["first row", "second"] } })
    .mockResolvedValueOnce({ kind: "ok", detail: { rows: ["changed row"] } })
  render(session("blocked", { kind: "blocked", label: "Blocked" }), { screen: fetchRows })
  fireEvent.click(await screen.findByRole("button", { name: "Show screen" }))
  const dialog = await screen.findByRole("dialog", { name: "Screen" })
  await within(dialog).findByText(/first row/)
  expect(fetchRows).toHaveBeenCalledWith("s-a")
  fireEvent.click(within(dialog).getByRole("button", { name: "Refresh" }))
  await within(dialog).findByText(/changed row/)
  expect(fetchRows).toHaveBeenCalledTimes(2)
})

test("the Screen of a Blocked session has the key bar; a Queue agent's offers Enable typing first", async () => {
  const blocked = session("blocked", { kind: "blocked", label: "Blocked" })
  render(blocked, { screen: async () => ({ kind: "ok", detail: { rows: ["r"] } }) })
  fireEvent.click(await screen.findByRole("button", { name: "Show screen" }))
  expect(
    within(await screen.findByRole("dialog", { name: "Screen" })).getByRole("button", {
      name: "Esc",
    }),
  ).toBeTruthy()
  cleanup()
  render(
    { ...blocked, queue: true },
    { screen: async () => ({ kind: "ok", detail: { rows: ["r"] } }) },
  )
  fireEvent.click(await screen.findByRole("button", { name: "Show screen" }))
  const dialog = await screen.findByRole("dialog", { name: "Screen" })
  expect(within(dialog).getByRole("button", { name: "Enable typing" })).toBeTruthy()
  expect(within(dialog).queryByRole("button", { name: "Esc" })).toBeNull()
})

function renderBanner(s: SessionInfo, keys: PostKeys, read?: FetchPermission) {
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
    refresh: () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <FailureBanner
        failure={s.failure!}
        session={s}
        address=""
        restore={false}
        keys={keys}
        readPermission={read}
      />
    </ConnectionContext.Provider>,
  )
}

const blockedOn = (why: string, queue = false): SessionInfo => ({
  ...session("blocked", { kind: "blocked", why, label: "Waiting at a prompt in the terminal" }),
  queue,
})

test.each([
  ["dialog", false, ["Show screen", "Close dialog"]],
  ["question", false, ["Show screen", "Close dialog"]],
  ["permission", false, ["Show screen"]],
  ["error", false, ["Show screen"]],
  ["dialog", true, ["Show screen"]],
])("a Blocked %s (queue %s) shows %j", (why, queue, buttons) => {
  renderBanner(
    blockedOn(why, queue),
    vi.fn<PostKeys>(async () => ({})),
  )
  expect(buttonsOf(screen.getByRole("region", { name: "Session failure" }))).toEqual(buttons)
})

test("Close dialog posts Esc only while Blocked", async () => {
  const keys = vi.fn<PostKeys>(async () => ({}))
  renderBanner(blockedOn("dialog"), keys)
  expect(
    screen.getByText("Close dialog sends Esc. Use Show screen to pick an option instead."),
  ).toBeTruthy()
  fireEvent.click(screen.getByRole("button", { name: "Close dialog" }))
  await waitFor(() =>
    expect(keys).toHaveBeenCalledWith({ id: "s-a", key: "esc", only_blocked: true }),
  )
})

test.each(["not-blocked", "not-delivered"])("Close dialog shows the %s refusal", async (reason) => {
  renderBanner(blockedOn("dialog"), async () => ({
    refused: true,
    reason,
    message: `refused ${reason}`,
  }))
  fireEvent.click(screen.getByRole("button", { name: "Close dialog" }))
  expect((await screen.findByRole("alert")).textContent).toBe(`refused ${reason}`)
})

function renderPermission(
  read: FetchPermission,
  keys: PostKeys = vi.fn<PostKeys>(async () => ({})),
  queue = false,
  harness = "claude",
) {
  const s = { ...blockedOn("permission", queue), harness }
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
    refresh: () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <FailureBanner
        failure={s.failure!}
        session={s}
        address=""
        restore={false}
        keys={keys}
        readPermission={read}
      />
    </ConnectionContext.Provider>,
  )
  return keys
}
const region = () => screen.getByRole("region", { name: "Session failure" })
const prompt = (kind = "prompt", request_id = "r1"): FetchPermission =>
  vi.fn(async () => ({ kind, text: "Run rm -rf build?", request_id }))

test("a permission notice shows the prompt text with Show screen, Deny and Allow once", async () => {
  const read = prompt()
  renderPermission(read)
  expect(await screen.findByText(/Run rm -rf build\?/)).toBeTruthy()
  expect(buttonsOf(region())).toEqual(["Show screen", "Deny", "Allow once"])
  expect(read).toHaveBeenCalledTimes(1)
})

test.each([false, true])(
  "a Codex permission block (queue %s) shows only the headline and Show screen",
  async (queue) => {
    const read = prompt()
    renderPermission(read, undefined, queue, "codex")
    expect(region().textContent).toContain("Codex is asking for permission on its own screen.")
    await Promise.resolve()
    expect(buttonsOf(region())).toEqual(["Show screen"])
    expect(region().textContent).not.toMatch(/Allow once|Close dialog|Agents tab|rm -rf/)
    expect(read).not.toHaveBeenCalled()
  },
)

test.each([
  ["Allow once", "allow"],
  ["Deny", "deny"],
])("%s posts the answer with the request id, only while Blocked", async (name, permission) => {
  const keys = renderPermission(prompt())
  fireEvent.click(await screen.findByRole("button", { name }))
  await waitFor(() =>
    expect(keys).toHaveBeenCalledWith({
      id: "s-a",
      only_blocked: true,
      permission,
      request_id: "r1",
    }),
  )
})

test.each<[string, FetchPermission]>([
  ["an unreadable prompt", async () => ({ kind: "unreadable", text: "", request_id: "" })],
  ["a read with no answer", async () => undefined],
  ["a failed read", () => Promise.reject(new Error("offline"))],
])("%s shows a plain notice with Show screen only", async (_, fetch) => {
  const read = vi.fn(fetch)
  renderPermission(read)
  await act(async () => {})
  expect(read).toHaveBeenCalledTimes(1)
  expect(region().textContent).toContain("The session asks for permission.")
  expect(buttonsOf(region())).toEqual(["Show screen"])
  expect(region().textContent).not.toMatch(/Allow once|Close dialog|Agents tab/)
})

// Far longer than every retry delay together.
const pastRetries = () => act(() => vi.advanceTimersByTimeAsync(60_000))

test.each<[string, FetchPermission]>([
  ["unreadable", async () => ({ kind: "unreadable", text: "", request_id: "" })],
  ["unanswered", async () => undefined],
  ["failed", () => Promise.reject(new Error("offline"))],
])("a first read that is %s is read again until it is readable", async (_, first) => {
  vi.useFakeTimers()
  const read = prompt()
  vi.mocked(read).mockImplementationOnce(first)
  renderPermission(read)
  await pastRetries()
  expect(buttonsOf(region())).toEqual(["Show screen", "Deny", "Allow once"])
  expect(read).toHaveBeenCalledTimes(2)
})

test("a readable prompt is not read again", async () => {
  vi.useFakeTimers()
  const read = prompt()
  renderPermission(read)
  await pastRetries()
  expect(read).toHaveBeenCalledTimes(1)
})

test("a prompt that stays unreadable stops being read", async () => {
  vi.useFakeTimers()
  const read = vi.fn<FetchPermission>(async () => undefined)
  renderPermission(read)
  await pastRetries()
  const calls = read.mock.calls.length
  expect(calls).toBeGreaterThan(1)
  await pastRetries()
  expect(read).toHaveBeenCalledTimes(calls)
})

test("a plan approval offers Show screen and Close dialog instead", async () => {
  renderPermission(prompt("plan"))
  await screen.findByRole("button", { name: "Close dialog" })
  expect(buttonsOf(region())).toEqual(["Show screen", "Close dialog"])
})

const closeHelp = "Close dialog sends Esc. Use Show screen to pick an option instead."
const unread: FetchPermission = () => new Promise(() => {})

test.each([
  ["dialog", unread, "The session shows a dialog and waits for a key.", closeHelp],
  ["question", unread, "The session asks a question and waits for a key.", closeHelp],
  [
    "permission",
    prompt(),
    "The session asks for permission.",
    "Allow once answers yes this time only. Deny declines.",
  ],
  ["permission", prompt("plan"), "The session asks you to approve a plan.", closeHelp],
])("a Blocked %s notice says what it waits for", async (why, read, headline, help) => {
  renderBanner(
    blockedOn(why),
    vi.fn<PostKeys>(async () => ({})),
    read,
  )
  await screen.findByText(help)
  expect(screen.getByTestId("blocked-notice-text").textContent).toBe(`Blocked. ${headline}`)
})

test("an unread permission notice says it asks for permission and nothing else", () => {
  renderPermission(unread)
  expect(region().textContent).toBe("Blocked. The session asks for permission.Show screen")
})

test("a Queue agent keeps Show screen only and reads nothing", () => {
  const read = prompt()
  renderPermission(read, undefined, true)
  expect(buttonsOf(region())).toEqual(["Show screen"])
  expect(read).not.toHaveBeenCalled()
})

test.each([
  ["permission", "The session is asking for permission on its own screen."],
  ["question", "The session asks a question and waits for a key."],
  ["dialog", "The session shows a dialog and waits for a key."],
  ["error", "Waiting at a prompt in the terminal"],
])("a Queue agent's %s block offers Show screen only", (why, headline) => {
  renderBanner(blockedOn(why, true), vi.fn<PostKeys>())
  expect(region().textContent).toContain(headline)
  expect(buttonsOf(region())).toEqual(["Show screen"])
  expect(region().textContent).not.toMatch(/TUI|Agents tab|Close dialog|Allow once/)
})

test.each([
  ["not-approvable", /key bar/],
  ["not-delivered", /did not reach/],
  ["not-blocked", /not waiting/],
])("an Allow once refused as %s shows its message and reads once", async (reason, text) => {
  const read = prompt()
  renderPermission(read, async () => ({ refused: true, reason, message: "server text" }))
  fireEvent.click(await screen.findByRole("button", { name: "Allow once" }))
  expect((await screen.findByRole("alert")).textContent).toMatch(text)
  expect(read).toHaveBeenCalledTimes(1)
})

test("a request-changed refusal reads the new prompt, keeps the alert and answers it", async () => {
  const read = prompt()
  vi.mocked(read)
    .mockResolvedValueOnce({ kind: "prompt", text: "Run ls?", request_id: "r1" })
    .mockResolvedValueOnce({ kind: "prompt", text: "Run make?", request_id: "r2" })
  const keys = vi
    .fn<PostKeys>(async () => ({}))
    .mockResolvedValueOnce({ refused: true, reason: "request-changed", message: "server text" })
  renderPermission(read, keys)
  fireEvent.click(await screen.findByRole("button", { name: "Allow once" }))
  await screen.findByText("Run make?")
  expect(screen.getByRole("alert").textContent).toMatch(/something else/)
  expect(screen.queryByText("Run ls?")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Allow once" }))
  await waitFor(() =>
    expect(keys).toHaveBeenLastCalledWith(expect.objectContaining({ request_id: "r2" })),
  )
})

function renderAuth(login?: FailureLogin) {
  const check = vi.fn<SignInApi["check"]>()
  const refresh = vi.fn()
  const conn = { refresh } as unknown as Connection
  const banner = (row: Partial<SessionFailure>) => {
    const failure = { kind: "auth", label: "Row title", ...row }
    return (
      <ChakraProvider value={system}>
        <ConnectionContext.Provider value={conn}>
          <FailureBanner
            failure={failure}
            session={session("blocked", failure)}
            address=""
            check={check}
          />
        </ConnectionContext.Provider>
      </ChakraProvider>
    )
  }
  const view = renderWith(banner({ text: "Row text.", login }))
  return { check, refresh, show: (row: Partial<SessionFailure>) => view.rerender(banner(row)) }
}
const button = (name: string) => screen.getByRole<HTMLButtonElement>("button", { name })

test.each<[string, FailureLogin | undefined, string[], boolean]>([
  ["logged out", "logged-out", ["Retry", "Log in to Claude"], true],
  ["locked keychain", "keychain-locked", ["Retry", "Check again"], true],
  ["retry", "retry", ["Retry"], false],
  ["no login", undefined, ["Retry"], false],
])("an auth failure with a %s row shows its buttons", (_, login, buttons, disabled) => {
  renderAuth(login)
  expect(within(region()).getByText("Row title")).toBeTruthy()
  expect(within(region()).getByText("Row text.")).toBeTruthy()
  expect(buttonsOf(region())).toEqual(buttons)
  expect(button("Retry").disabled).toBe(disabled)
})

test("Log in to Claude opens the sign-in dialog", () => {
  const open = renderHook(useClaudeSignInOpen)
  renderAuth("logged-out")
  expect(open.result.current).toBe(false)
  act(() => void fireEvent.click(button("Log in to Claude")))
  expect(open.result.current).toBe(true)
  act(closeClaudeSignIn)
})

test("Check again waits, shows its message and refreshes until the login state changes", async () => {
  const { check, refresh, show } = renderAuth("keychain-locked")
  let answer!: (r: ClaudeCheckResult) => void
  check.mockReturnValue(new Promise((resolve) => (answer = resolve)))
  fireEvent.click(button("Check again"))
  await waitFor(() => expect(button("Check again").disabled).toBe(true))
  expect(refresh).not.toHaveBeenCalled()
  await act(async () => answer({ result: "still-locked", message: "Still locked." }))
  expect(within(region()).getByText("Still locked.")).toBeTruthy()
  expect(refresh).toHaveBeenCalledTimes(1)
  expect(button("Check again").disabled).toBe(false)

  show({ login: "retry", text: "Claude login works again. Retry to continue." })
  expect(screen.queryByText("Still locked.")).toBeNull()
  expect(buttonsOf(region())).toEqual(["Retry"])
  expect(button("Retry").disabled).toBe(false)
})

test("a gx-raised Actionable shows why gx stopped, above the composer", async () => {
  render({
    ...session("idle"),
    actionable: { reason: "Continue failed: step 0: prompt never went working", gx_raised: true },
  })
  const el = await screen.findByRole("region", { name: "gx stopped" })
  expect(within(el).getByText("Continue failed: step 0: prompt never went working")).toBeTruthy()
  expect(composer()).toBeTruthy()
})

function gatedBanner(
  login: Parameters<typeof loginConnection>[0],
  failure: Partial<SessionFailure> = {},
  harness = "claude",
) {
  const { wrapper: Login } = loginConnection(login)
  const crashed = { kind: "crashed", label: "Crashed", ...failure } as SessionFailure
  const shown = session("exited", crashed, harness)
  renderThemed(
    <Login>
      <FailureBanner failure={crashed} session={shown} address="gx:a" />
    </Login>,
  )
}
const bannerButton = (name: string) => screen.getByRole("button", { name }) as HTMLButtonElement
const fixButtons = () => screen.queryAllByRole("button", { name: /Log in to Claude|Check again/ })

test.each(BLOCKED_LOGINS)(
  "%s disables the box's New session, with the reason and its fix, and keeps Restore",
  (login, title, fix) => {
    gatedBanner(login)
    expect(bannerButton("Restart").disabled).toBe(true)
    expect(screen.getByText(title)).toBeTruthy()
    expect(bannerButton(fix)).toBeTruthy()
    expect(bannerButton("Restore").disabled).toBe(false)
  },
)

test.each(OPEN_LOGINS)("a %s login leaves the box's New session enabled", (login) => {
  gatedBanner(login)
  expect(bannerButton("Restart").disabled).toBe(false)
  expect(fixButtons()).toEqual([])
})

test("a Codex session's box keeps New session enabled while Claude is logged out", () => {
  gatedBanner("logged-out", {}, "codex")
  expect(bannerButton("Restart").disabled).toBe(false)
  expect(fixButtons()).toEqual([])
})

test("a login failure box shows one fix button and no second note", () => {
  gatedBanner("logged-out", { login: "logged-out" as FailureLogin })
  expect(bannerButton("Restart").disabled).toBe(true)
  expect(fixButtons()).toHaveLength(1)
  expect(screen.queryByText("Claude is logged out")).toBeNull()
})

test("an agent-raised Actionable shows no gx stopped banner", async () => {
  render({ ...session("idle"), actionable: { reason: "Grilling: waiting for your answers" } })
  await screen.findByRole("form", { name: "Composer" })
  expect(screen.queryByRole("region", { name: "gx stopped" })).toBeNull()
})
