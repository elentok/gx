import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { useState, type ComponentProps, type ReactNode } from "react"
import { createMemoryRouter, RouterProvider } from "react-router"
import { afterEach, expect, test, vi } from "vitest"
import type { FetchDefaultHarnesses } from "../../agents/newSession"
import { claudeDefaults, codexDefaults, loginConnection } from "../../claude/claudeTestKit"
import { ConnectionContext, type Connection, type ConnectionState } from "../../connection"
import { CheckScanSessionPrefix } from "../../generated/checkscan"
import type { ClaudeLoginState } from "../../generated/claudelogin"
import type { ScheduleShowResult, SessionInfo, SessionResult } from "../../generated/server"
import { agentPath } from "../../hrefs"
import type { PostCreate } from "../../schedules/schedules"
import type { PostSettings } from "../../settings/settingsApi"
import { renderThemed } from "../../ui/render"
import { WriteError } from "../../useWrite"
import { SetupDialog } from "./SetupDialog"
import type { SaveChecks, StartScan } from "../../checks/setup"
import type { ProjectChecks } from "../../checks/status"

afterEach(cleanup)

const defaults: Record<string, string> = {
  format: "gofmt / biome (or prettier) on changed files",
  lint: "go vet / eslint on changed files",
  typecheck: "go build / tsc on changed packages",
  test: "go test / vitest on changed packages",
}

const project = (over: Partial<ProjectChecks> = {}): ProjectChecks => ({
  project: "demo",
  missing: true,
  trunk: "main",
  save_targets: ["repo", "project.json"],
  error: "",
  has_daily_check: false,
  affected_verify: "full",
  kinds: ["format", "lint", "typecheck", "test"].map((kind) => ({
    kind,
    state: "gx-default",
    default: defaults[kind],
    candidates: [],
    ...(kind === "test"
      ? {
          recommended: { command: "make test", source: "Makefile · test" },
          candidates: [
            { command: "make test", source: "Makefile · test" },
            { command: "pnpm test", source: "package.json · test" },
          ],
        }
      : {}),
  })),
  ...over,
})

const scanStarted = { session: { id: "scan-1" } } as SessionResult

interface OpenOptions {
  startScan?: StartScan
  login?: ClaudeLoginState
  fetchDefaults?: FetchDefaultHarnesses
  /** Takes the dialog off the page on close, as the pages that host it do. */
  hosted?: boolean
  /** A snapshot with these sessions, in place of the login-only one. */
  connection?: ReturnType<typeof sessionsConnection>
}

/** A connection whose session list `set` changes, with a fixed Claude login. */
function sessionsConnection(initial: SessionInfo[], login?: ClaudeLoginState) {
  const listeners = new Set<() => void>()
  const snap = (sessions: SessionInfo[]) =>
    ({
      snapshot: { sessions, claude_login: login && { state: login } },
    }) as ConnectionState
  let state = snap(initial)
  const conn = {
    refresh: () => {},
    getState: () => state,
    subscribe: (l: () => void) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    onEvent: () => () => {},
  } as unknown as Connection
  const set = (sessions: SessionInfo[]) =>
    act(() => {
      state = snap(sessions)
      for (const l of listeners) l()
    })
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ConnectionContext.Provider value={conn}>{children}</ConnectionContext.Provider>
  )
  return { wrapper, set }
}

const chat = (id: string, project: string, state = "idle") =>
  ({
    id,
    project,
    name: CheckScanSessionPrefix + project,
    status: { state },
  }) as SessionInfo

function Host({ hosted, ...props }: ComponentProps<typeof SetupDialog> & { hosted?: boolean }) {
  const [shown, setShown] = useState(true)
  if (!shown) return null
  return (
    <SetupDialog
      {...props}
      onClose={() => {
        props.onClose()
        if (hosted) setShown(false)
      }}
    />
  )
}

function open(
  over: Partial<ProjectChecks> = {},
  impl: SaveChecks = async () => ({}),
  options: OpenOptions = {},
) {
  const save = vi.fn<SaveChecks>(impl)
  const saveSetting = vi.fn<PostSettings>(async () => ({}))
  const createSchedule = vi.fn<PostCreate>(async () => ({}) as ScheduleShowResult)
  const startScan = vi.fn<StartScan>(options.startScan ?? (async () => scanStarted))
  const onSaved = vi.fn()
  const onClose = vi.fn()
  const router = createMemoryRouter([
    {
      path: "*",
      element: (
        <Host
          hosted={options.hosted}
          project={project(over)}
          save={save}
          saveSetting={saveSetting}
          createSchedule={createSchedule}
          startScan={startScan}
          fetchDefaults={options.fetchDefaults ?? claudeDefaults}
          onSaved={onSaved}
          onClose={onClose}
        />
      ),
    },
  ])
  const conn = options.connection ?? loginConnection(options.login)
  renderThemed(
    <conn.wrapper>
      <RouterProvider router={router} />
    </conn.wrapper>,
  )
  const answer = (question: string, option: string) =>
    fireEvent.click(
      within(screen.getByRole("radiogroup", { name: question })).getByRole("radio", {
        name: option,
      }),
    )
  const row = (kind: string) =>
    screen.getByRole("group", { name: kind[0].toUpperCase() + kind.slice(1) })
  const field = (kind: string) => within(row(kind)).getByRole<HTMLInputElement>("combobox")
  const pick = (kind: string, mode: string) =>
    fireEvent.click(within(row(kind)).getByRole("radio", { name: mode }))
  const preview = () => screen.getByText(/^\/\/ /).textContent ?? ""
  return {
    save,
    saveSetting,
    createSchedule,
    startScan,
    router,
    onSaved,
    onClose,
    row,
    field,
    pick,
    preview,
    answer,
  }
}

const scanPanel = () =>
  within(document.querySelector<HTMLElement>('[data-mock-part="scan-panel"]')!)
const scanButton = () => screen.getByRole("button", { name: /Scan with an Agent/ })
const pressScan = () => {
  scanButton().focus()
  fireEvent.click(scanButton())
}
/** Off, but not natively disabled: that would drop the keyboard focus. */
const scanOff = () => scanButton().getAttribute("aria-disabled") === "true"

const save = () => fireEvent.click(screen.getByRole("button", { name: "Save" }))

test("the toggle and the daily run are two questions, each answered alone", async () => {
  const toggleOnly = open()
  toggleOnly.answer("Verify tests", "Affected")
  save()
  await waitFor(() => expect(toggleOnly.onClose).toHaveBeenCalled())
  expect(toggleOnly.saveSetting).toHaveBeenCalledWith("demo", [
    { key: "affected-verify", value: "affected" },
  ])
  expect(toggleOnly.createSchedule).not.toHaveBeenCalled()
  cleanup()

  const dailyOnly = open()
  dailyOnly.answer("Daily full run", "Yes")
  save()
  await waitFor(() => expect(dailyOnly.onClose).toHaveBeenCalled())
  expect(dailyOnly.saveSetting).not.toHaveBeenCalled()
  expect(dailyOnly.createSchedule).toHaveBeenCalledWith(
    expect.objectContaining({
      project: "demo",
      action: "daily-full-check",
      days: ["sun", "mon", "tue", "wed", "thu", "fri", "sat"],
      times: ["02:00"],
      late_limit_hours: 2,
    }),
  )
})

test("a no on the daily run creates nothing", async () => {
  const { createSchedule, onClose } = open()
  save()
  await waitFor(() => expect(onClose).toHaveBeenCalled())
  expect(createSchedule).not.toHaveBeenCalled()
})

test("a refused checks save creates no Schedule", async () => {
  const { answer, createSchedule, onClose } = open({}, async () => ({
    refused: true,
    message: "no",
  }))
  answer("Daily full run", "Yes")
  save()
  await screen.findByRole("alert")
  expect(createSchedule).not.toHaveBeenCalled()
  expect(onClose).not.toHaveBeenCalled()
})

test("a refused Verify tests setting still reads the list again and keeps the dialog open", async () => {
  const { answer, saveSetting, onSaved, onClose } = open()
  saveSetting.mockResolvedValue({ refused: true, reason: "Settings are locked" })
  answer("Verify tests", "Affected")
  save()
  expect((await screen.findByRole("alert")).textContent).toContain("Settings are locked")
  expect(onSaved).toHaveBeenCalledTimes(1)
  expect(onClose).not.toHaveBeenCalled()
})

test("a refused Schedule create still reads the list again and keeps the dialog open", async () => {
  const { answer, createSchedule, onSaved, onClose } = open()
  createSchedule.mockResolvedValue({ refused: true, reason: "Schedules are locked" } as never)
  answer("Daily full run", "Yes")
  save()
  expect((await screen.findByRole("alert")).textContent).toContain("Schedules are locked")
  expect(onSaved).toHaveBeenCalledTimes(1)
  expect(onClose).not.toHaveBeenCalled()
})

test("a Schedule create that throws still reads the list again and keeps the dialog open", async () => {
  const { answer, createSchedule, onSaved, onClose } = open()
  createSchedule.mockRejectedValue(new WriteError("scheduler is down"))
  answer("Daily full run", "Yes")
  save()
  expect((await screen.findByRole("alert")).textContent).toContain("scheduler is down")
  expect(onSaved).toHaveBeenCalledTimes(1)
  expect(onClose).not.toHaveBeenCalled()
})

test("the Daily full run note names the time the Schedule runs at", () => {
  open()
  expect(screen.getByText("Runs every test each day at 02:00.")).toBeTruthy()
})

test("a project with a Daily full check Schedule is not asked for one and gets no note", () => {
  open({ has_daily_check: true })
  expect(screen.queryByRole("radiogroup", { name: "Daily full run" })).toBeNull()
  expect(screen.queryByText(/daily full run is recommended/i)).toBeNull()
})

test("the note recommends a daily run without blocking the toggle", () => {
  const { answer } = open()
  expect(screen.getByText(/daily full run is recommended/i)).toBeTruthy()
  answer("Verify tests", "Affected")
  expect(
    within(screen.getByRole("radiogroup", { name: "Verify tests" })).getByRole<HTMLInputElement>(
      "radio",
      { name: "Affected" },
    ).checked,
  ).toBe(true)
  expect(screen.queryByRole("link")).toBeNull()
})

test("a found command is preset to Use command with Recommended and its source", () => {
  const { row, field } = open()
  const test = row("test")
  expect(within(test).getByRole<HTMLInputElement>("radio", { name: "Use command" }).checked).toBe(
    true,
  )
  expect(field("test").value).toBe("make test")
  expect(field("test").disabled).toBe(false)
  expect(within(test).getByText("Recommended")).toBeTruthy()
  expect(test.textContent).toContain("Found in Makefile · test")
})

test("a kind with nothing found is preset to gx default with an empty disabled field", () => {
  const { row, field } = open()
  for (const kind of ["format", "lint", "typecheck"]) {
    expect(
      within(row(kind)).getByRole<HTMLInputElement>("radio", { name: "gx default" }).checked,
    ).toBe(true)
    expect(field(kind).value).toBe("")
    expect(field(kind).disabled).toBe(true)
    expect(field(kind).placeholder).toBe("No command found")
    expect(within(row(kind)).getByText("Nothing found")).toBeTruthy()
    expect(row(kind).textContent).toContain(`Runs the gx default: ${defaults[kind]}`)
  }
})

test("rows come in the order format, lint, typecheck, test", () => {
  open()
  expect(
    screen
      .getAllByRole("group")
      .map((g) => g.getAttribute("aria-label"))
      .filter((l) => /^[A-Z][a-z]+$/.test(l ?? "")),
  ).toEqual(["Format", "Lint", "Typecheck", "Test"])
})

test("the field offers the other candidates with their sources", () => {
  const { row } = open()
  const options = [...row("test").querySelectorAll("datalist option")].map((o) => [
    o.getAttribute("value"),
    o.getAttribute("label"),
  ])
  expect(options).toEqual([["pnpm test", "package.json · test"]])
})

test("switching away from Use command disables the field but keeps its text", () => {
  const { field, pick } = open()
  pick("test", "gx default")
  expect(field("test").disabled).toBe(true)
  expect(field("test").value).toBe("make test")
  pick("test", "Use command")
  expect(field("test").disabled).toBe(false)
})

test("the preview is collapsed and shows the JSON for a mix of Use command, gx default and Off", () => {
  const { pick, field, preview } = open()
  expect(screen.getByText("Show the file").closest("details")?.open).toBe(false)
  pick("lint", "Off")
  pick("format", "Use command")
  fireEvent.change(field("format"), { target: { value: "make fmt" } })
  expect(preview()).toBe(
    `// checks key of .gx/config.json (committed on main)\n${JSON.stringify({ format: { full: "make fmt" }, lint: false, test: { full: "make test" } }, null, 2)}`,
  )
})

test("Save sends the rows to the repo and reports back", async () => {
  const { save, pick, onSaved, onClose } = open()
  pick("lint", "Off")
  fireEvent.click(screen.getByRole("button", { name: "Save" }))
  await vi.waitFor(() => expect(onClose).toHaveBeenCalled())
  expect(save).toHaveBeenCalledWith({
    project: "demo",
    target: "repo",
    checks: { lint: false, test: { full: "make test" } },
  })
  expect(onSaved).toHaveBeenCalledTimes(1)
  expect(onClose).toHaveBeenCalledTimes(1)
})

test("Keep gx defaults saves {} to the chosen target", async () => {
  const { save, onClose } = open()
  fireEvent.click(screen.getByRole("radio", { name: /Keep it in gx's project.json/ }))
  fireEvent.click(screen.getByRole("button", { name: "Keep gx defaults" }))
  await vi.waitFor(() => expect(onClose).toHaveBeenCalled())
  expect(save).toHaveBeenCalledWith({ project: "demo", target: "project.json", checks: {} })
})

test("the repo option names the trunk and is the default", () => {
  open({ trunk: "trunk" })
  const repo = screen.getByRole<HTMLInputElement>("radio", {
    name: /Commit \.gx\/config\.json on trunk/,
  })
  expect(repo.checked).toBe(true)
  expect(screen.getByText("One commit on trunk. Every clone and worktree sees it.")).toBeTruthy()
  expect(screen.getByText("Nothing goes in the repo. Only this machine's gx sees it.")).toBeTruthy()
})

test("a project with only project.json offers only that option", () => {
  const { preview } = open({ save_targets: ["project.json"] })
  expect(screen.queryByRole("radio", { name: /Commit/ })).toBeNull()
  expect(screen.getByRole<HTMLInputElement>("radio", { name: /project.json/ }).checked).toBe(true)
  expect(preview()).toContain("project.json")
})

test("a refused save shows its message in the dialog and keeps it open", async () => {
  const { onSaved, onClose } = open({}, async () => ({
    refused: true,
    message: "Uncommitted changes in .gx/checks.json",
  }))
  fireEvent.click(screen.getByRole("button", { name: "Save" }))
  const alert = await screen.findByRole("alert")
  expect(alert.textContent).toContain("Uncommitted changes in .gx/checks.json")
  expect(onClose).not.toHaveBeenCalled()
  expect(onSaved).not.toHaveBeenCalled()
})

test("a failed save shows the WriteError text, and a later good save clears it and closes", async () => {
  let calls = 0
  const { onClose } = open({}, async () => {
    if (calls++ === 0) throw new WriteError("trunk is locked")
    return {}
  })
  fireEvent.click(screen.getByRole("button", { name: "Save" }))
  expect((await screen.findByRole("alert")).textContent).toContain("trunk is locked")
  expect(onClose).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole("button", { name: "Save" }))
  await vi.waitFor(() => expect(onClose).toHaveBeenCalled())
  expect(screen.queryByRole("alert")).toBeNull()
})

test("the close button and Escape close without saving", () => {
  const { save, onClose } = open()
  fireEvent.click(screen.getByRole("button", { name: "Close" }))
  fireEvent.keyDown(window, { key: "Escape" })
  expect(onClose).toHaveBeenCalledTimes(2)
  expect(save).not.toHaveBeenCalled()
})

test("the scan panel offers a scan above the check rows", () => {
  open()
  expect(
    scanPanel().getByText(
      "An Agent reads the repo, tries the commands and proposes a config in a chat.",
    ),
  ).toBeTruthy()
  expect(scanOff()).toBe(false)
  const format = screen.getByRole("group", { name: "Format" })
  expect(scanButton().compareDocumentPosition(format)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
})

test("a starting scan turns only the scan button off, with a spinner and its focus", () => {
  const { startScan } = open({}, undefined, { startScan: () => new Promise(() => {}) })
  pressScan()
  expect(scanOff()).toBe(true)
  expect(scanButton().querySelector(".chakra-spinner")).toBeTruthy()
  expect(document.activeElement).toBe(scanButton())
  // fireEvent ignores `pointer-events`: on `none` a real click lands on the dialog and takes focus.
  expect(getComputedStyle(scanButton()).pointerEvents).not.toBe("none")
  for (const name of ["Save", "Keep gx defaults"]) {
    expect(screen.getByRole<HTMLButtonElement>("button", { name }).disabled).toBe(false)
  }
  fireEvent.click(scanButton())
  expect(startScan).toHaveBeenCalledTimes(1)
  expect(startScan).toHaveBeenCalledWith({ project: "demo" })
})

test.each([
  ["refused", async () => ({ refused: true, message: "No free agent slot" })],
  [
    "failed",
    async () => {
      throw new WriteError("No free agent slot")
    },
  ],
])("a %s scan start shows why and keeps the dialog and its edits", async (_, startScan) => {
  const { field, onClose } = open({}, undefined, { startScan })
  fireEvent.change(field("test"), { target: { value: "make quick" } })
  pressScan()
  expect((await scanPanel().findByRole("alert")).textContent).toBe("No free agent slot")
  expect(field("test").value).toBe("make quick")
  expect(onClose).not.toHaveBeenCalled()
  expect(scanOff()).toBe(false)
  expect(document.activeElement).toBe(scanButton())
})

test("a started scan closes the dialog and opens the chat without saving", async () => {
  const { router, save, onClose, field } = open()
  fireEvent.change(field("test"), { target: { value: "make quick" } })
  pressScan()
  await waitFor(() => expect(router.state.location.pathname).toBe(agentPath("scan-1")))
  expect(onClose).toHaveBeenCalledTimes(1)
  expect(save).not.toHaveBeenCalled()
})

test("Escape while a scan starts closes the dialog, and the chat still opens", async () => {
  let started = (_: SessionResult) => {}
  const { router } = open({}, undefined, {
    hosted: true,
    startScan: () => new Promise((resolve) => (started = resolve)),
  })
  pressScan()
  fireEvent.keyDown(window, { key: "Escape" })
  expect(screen.queryByRole("dialog")).toBeNull()
  await act(async () => started(scanStarted))
  expect(router.state.location.pathname).toBe(agentPath("scan-1"))
})

test("a logged-out Claude turns the scan off and offers the login", async () => {
  const { startScan } = open({}, undefined, { login: "logged-out" })
  expect(await scanPanel().findByText("Claude is logged out")).toBeTruthy()
  expect(scanPanel().getByRole("button", { name: "Log in to Claude" })).toBeTruthy()
  expect(scanOff()).toBe(true)
  fireEvent.click(scanButton())
  expect(startScan).not.toHaveBeenCalled()
})

const openChatButton = () => screen.getByRole("button", { name: "Open scan chat" })

test("a live scan chat is opened instead of starting a second scan", async () => {
  const { router, startScan, onClose } = open({}, undefined, {
    connection: sessionsConnection([chat("live-1", "demo")]),
  })
  expect(scanPanel().getByText("A scan chat for this project is already open.")).toBeTruthy()
  fireEvent.click(openChatButton())
  await waitFor(() => expect(router.state.location.pathname).toBe(agentPath("live-1")))
  expect(onClose).toHaveBeenCalledTimes(1)
  expect(startScan).not.toHaveBeenCalled()
})

test("a live scan chat stays usable while Claude is logged out", async () => {
  const fetchDefaults = vi.fn(claudeDefaults)
  open({}, undefined, {
    fetchDefaults,
    connection: sessionsConnection([chat("live-1", "demo")], "logged-out"),
  })
  await waitFor(() => expect(fetchDefaults).toHaveBeenCalled())
  await act(async () => {})
  expect(openChatButton().getAttribute("aria-disabled")).toBeNull()
  expect(screen.queryByText("Claude is logged out")).toBeNull()
})

test.each([
  ["an exited scan chat", chat("old-1", "demo", "exited")],
  ["another project's scan chat", chat("other-1", "other")],
])("%s does not count", (_, session) => {
  const connection = sessionsConnection([session])
  open({}, undefined, { connection })
  expect(scanButton()).toBeTruthy()
  connection.set([session, chat("live-1", "demo")])
  expect(openChatButton()).toBeTruthy()
})

test("a pending start keeps the starting state when its session shows up", async () => {
  const connection = sessionsConnection([])
  let answer = (_: SessionResult) => {}
  open({}, undefined, {
    connection,
    startScan: () => new Promise((resolve) => (answer = resolve)),
  })
  pressScan()
  connection.set([chat("live-1", "demo")])
  expect(scanButton().querySelector(".chakra-spinner")).toBeTruthy()
  await act(async () => answer({ refused: true, message: "No free agent slot" } as SessionResult))
  expect(openChatButton()).toBeTruthy()
})

test("a Codex project can scan while Claude is logged out", async () => {
  const fetchDefaults = vi.fn(codexDefaults)
  open({}, undefined, { login: "logged-out", fetchDefaults })
  await waitFor(() => expect(fetchDefaults).toHaveBeenCalled())
  await act(async () => {})
  expect(scanOff()).toBe(false)
  expect(screen.queryByText("Claude is logged out")).toBeNull()
})
