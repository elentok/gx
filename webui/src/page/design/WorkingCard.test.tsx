import { ChakraProvider } from "@chakra-ui/react"
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react"
import type { ComponentProps, ReactElement } from "react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import type { SessionTask } from "../../generated/server"
import { SubagentOriginContext } from "../../subagentOrigin"
import { system } from "../../ui/theme"
import {
  elapsedText,
  formatElapsed,
  taskCounts,
  taskDetails,
  tokenText,
} from "../../design/taskRows"
import { WorkingCard as WorkingCardBase } from "./WorkingCard"

const WorkingCard = (props: Omit<ComponentProps<typeof WorkingCardBase>, "sessionId">) => (
  <WorkingCardBase sessionId="s 1" {...props} />
)

const T0 = Date.parse("2026-01-01T12:00:00Z")
const at = (s: number) => new Date(T0 + s * 1000).toISOString()
const task = (over: Partial<SessionTask>): SessionTask => ({
  kind: "shell",
  label: "make",
  started_at: at(0),
  ...over,
})

// Without AppToaster: its timers do not mix with the fake clock.
const wrap = (ui: ReactElement) => <ChakraProvider value={system}>{ui}</ChakraProvider>
const renderThemed = (ui: ReactElement) => {
  const r = render(wrap(ui))
  return { ...r, rerender: (next: ReactElement) => r.rerender(wrap(next)) }
}

const list = () => screen.getByRole("list", { name: "Tasks" })
const rows = () => within(list()).getAllByRole("listitem")
const expandable = () =>
  within(list())
    .getAllByRole("button")
    .map((b) => b.getAttribute("aria-expanded"))

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(T0 + 65_000)
})
afterEach(() => {
  cleanup()
  localStorage.clear()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const KEY = "gx.working-card.v1.s 1"
const expanded = () => localStorage.setItem(KEY, "full")
const chevron = () => screen.getByRole("button", { name: /(Expand|Collapse) tasks/ })
const mixed = [
  task({ label: "run" }),
  task({ label: "ok1", finished: true, outcome: "success" }),
  task({ label: "ok2", finished: true, outcome: "success" }),
  task({ label: "bad", finished: true, outcome: "failure" }),
  task({ label: "plain", finished: true }),
]

const stop = <button type="button">Stop</button>
const card = () => document.querySelector("[data-mock-part='working-card']")!

test("one running task: the line shows its name, the elapsed time, Stop and a chevron", () => {
  renderThemed(<WorkingCard tasks={mixed} working={{ step: "Spec" }} action={stop} />)
  expect(card().textContent).toContain("run")
  expect(card().textContent).toContain("1m 05s")
  expect(card().textContent).not.toMatch(/done|ended|Tasks/)
  expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy()
  expect(chevron().getAttribute("aria-expanded")).toBe("false")
  expect(screen.queryByRole("list")).toBeNull()
})

test("several running tasks read as N running", () => {
  renderThemed(<WorkingCard tasks={[task({}), task({ label: "x" })]} />)
  expect(card().textContent).toContain("2 running")
})

test("the chevron toggles the list and the choice is saved per chat", () => {
  const tasks = [task({})]
  const first = renderThemed(<WorkingCard tasks={tasks} working={{ step: "Spec" }} />)
  fireEvent.click(chevron())
  expect(localStorage.getItem(KEY)).toBe("full")
  expect(rows()).toHaveLength(1)
  first.unmount()
  renderThemed(<WorkingCard tasks={tasks} working={{ step: "Spec" }} />)
  expect(chevron().getAttribute("aria-expanded")).toBe("true")
  fireEvent.click(chevron())
  expect(screen.queryByRole("list")).toBeNull()
  cleanup()

  const other = renderThemed(<WorkingCardBase tasks={tasks} working={{}} sessionId="other" />)
  expect(chevron().getAttribute("aria-expanded")).toBe("false")
  other.unmount()

  // An old level value reads as the one line.
  localStorage.setItem(KEY, "summary")
  renderThemed(<WorkingCard tasks={tasks} working={{ step: "Spec" }} />)
  expect(screen.queryByRole("list")).toBeNull()
})

test("the border is blue while working, red when a task failed, and a killed task keeps it blue", () => {
  const tone = (tasks: SessionTask[]) => {
    const { unmount } = renderThemed(<WorkingCard tasks={tasks} working={{}} />)
    const t = card().getAttribute("data-tone")
    unmount()
    return t
  }
  expect(tone([task({})])).toBe("running")
  expect(tone([task({}), task({ finished: true, outcome: "killed" })])).toBe("running")
  expect(tone([task({}), task({ finished: true, outcome: "failure" })])).toBe("paused")
})

test("a failure stops turning the card red once a later task succeeded, and folds into done", () => {
  const failed = task({ label: "a", started_at: at(0), finished: true, outcome: "failure" })
  const later = task({ label: "b", started_at: at(5), finished: true, outcome: "success" })
  const { unmount } = renderThemed(<WorkingCard tasks={[failed, later]} working={{}} />)
  expect(card().getAttribute("data-tone")).toBe("running")
  unmount()
  // A success that came before the failure does not recover it.
  const earlier = task({ label: "c", started_at: at(-5), finished: true, outcome: "success" })
  renderThemed(<WorkingCard tasks={[earlier, failed]} working={{}} />)
  expect(card().getAttribute("data-tone")).toBe("paused")
})

test("a failed task with nothing running shows the red dot, not Tasks alone", () => {
  renderThemed(<WorkingCard tasks={[task({ finished: true, outcome: "failure" })]} />)
  expect(within(card() as HTMLElement).getByRole("img", { name: "failed" })).toBeTruthy()
})

test("a Design working card with a failed task shows a dot, not the spinner", () => {
  renderThemed(
    <WorkingCard
      tasks={[task({ finished: true, outcome: "failure" })]}
      working={{ step: "Spec" }}
    />,
  )
  expect(within(card() as HTMLElement).getByRole("img", { name: "failed" })).toBeTruthy()
  expect(screen.queryByRole("status")).toBeNull()
})

test("a working turn with no tasks shows the line with no chevron", () => {
  renderThemed(<WorkingCard working={{ step: "Spec" }} action={stop} />)
  expect(screen.getByRole("status").textContent).toBe("Working: Spec")
  expect(screen.queryByRole("button", { name: /tasks/i })).toBeNull()
  expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy()
})

test("with nothing running the idle card is titled Tasks and opens to its rows", () => {
  renderThemed(
    <WorkingCard
      tasks={[
        task({ finished: true, outcome: "success" }),
        task({ label: "k", finished: true, outcome: "killed" }),
      ]}
    />,
  )
  expect(screen.getByText("Tasks")).toBeTruthy()
  expect(card().getAttribute("data-tone")).toBe("muted")
  expect(screen.queryByRole("list")).toBeNull()
  fireEvent.click(chevron())
  expect(rows()).toHaveLength(2)
})

test("task counts skip a zero count", () => {
  expect(taskCounts([task({})])).toMatchObject({ running: 1, ended: 0 })
  expect(taskCounts(mixed)).toEqual({
    running: 1,
    done: 2,
    failed: 1,
    killed: 0,
    finished: 1,
    ended: 4,
  })
})

test("the elapsed time on the line ticks at one line", () => {
  renderThemed(<WorkingCard tasks={[task({})]} />)
  expect(screen.getByText("1m 05s")).toBeTruthy()
  act(() => {
    vi.advanceTimersByTime(5000)
  })
  expect(screen.getByText("1m 10s")).toBeTruthy()
})

test("the card is named working-card in a page's mock", () => {
  const { container } = renderThemed(<WorkingCard tasks={[task({})]} />)
  expect(container.querySelectorAll("[data-mock-part='working-card']").length).toBe(1)
  expect(container.querySelector("[data-mock-part='card']")).toBeNull()
})

test("an idle turn shows no Working row", () => {
  expanded()
  renderThemed(<WorkingCard tasks={[task({})]} />)
  expect(rows().length).toBe(1)
  expect(screen.queryByRole("status")).toBeNull()
})

test("an idle turn with no tasks renders nothing", () => {
  const { container } = renderThemed(<WorkingCard tasks={[]} />)
  expect(container.textContent).toBe("")
  expect(container.querySelector("[data-tone]")).toBeNull()
})

test("expanded: running and failed rows first with a kind icon, the rest in one N done row", () => {
  expanded()
  renderThemed(
    <WorkingCard
      tasks={[
        task({ label: "a", finished: true, outcome: "failure", exit_code: 2, finished_at: at(12) }),
        task({ label: "b", kind: "subagent" }),
        task({ label: "c", kind: "monitor" }),
        task({ label: "d", finished: true }),
        task({ label: "e", kind: "call" }),
        task({ label: "f", finished: true, outcome: "success" }),
      ]}
    />,
  )
  expect(rows().map((r) => r.textContent)).toEqual([
    "b1m 05s",
    "c1m 05s",
    "e1m 05s",
    "aexit 2 · 12s",
    "2 done",
  ])
  const icon = (i: number) => within(rows()[i]!).getByRole("img").getAttribute("aria-label")
  expect([0, 1, 2, 3].map(icon)).toEqual(["robot", "file", "terminal", "terminal"])
  expect(within(rows()[3]!).getByRole("img").getAttribute("data-mark")).toBe("failed")
})

test("a killed task reads Stopped in the failed list, and with no finished task there is no done row", () => {
  expanded()
  renderThemed(
    <WorkingCard
      tasks={[task({ label: "dev", finished: true, outcome: "killed", finished_at: at(9) })]}
    />,
  )
  expect(rows().map((r) => r.textContent)).toEqual(["devStopped"])
  expect(screen.queryByText(/done/)).toBeNull()
})

test("the N done row opens a popover of the finished tasks and closes it again", async () => {
  vi.useRealTimers()
  expanded()
  renderThemed(
    <WorkingCard
      tasks={[
        task({ label: "ok1", finished: true, outcome: "success", finished_at: at(41) }),
        task({ label: "sub", kind: "subagent", call_id: "c1", finished: true, outcome: "success" }),
      ]}
    />,
  )
  const fold = screen.getByRole("button", { name: /2 done/ })
  fireEvent.click(fold)
  const dialog = await screen.findByRole("dialog", { name: "Finished" })
  expect(
    within(dialog)
      .getAllByRole("img")
      .map((i) => i.getAttribute("aria-label")),
  ).toEqual(["terminal", "robot"])
  expect(within(dialog).getByText("41s")).toBeTruthy()
  // A finished subagent has no link.
  expect(screen.queryByRole("link")).toBeNull()
  expect(dialog.querySelector("[data-part='arrow']")).toBeTruthy()
  fireEvent.click(fold)
  await vi.waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
})

test("a running subagent row links to its page and shows its current call", () => {
  expanded()
  const path = "tickets/frontier.go"
  renderThemed(
    <WorkingCard
      tasks={[
        task({
          kind: "subagent",
          label: "Explore",
          call_id: "toolu/1",
          model: "opus",
          current_call: `Read ${path}`,
          current_call_path: path,
        }),
        task({ kind: "subagent", label: "no call" }),
      ]}
    />,
  )
  const link = screen.getByRole("link", { name: "Explore" })
  expect(link.getAttribute("href")).toBe("#/agents/s%201/subagents/toolu%2F1")
  expect(rows()[0]!.textContent).toBe(`Explore1m 05sRead ${path}`)
  expect(rows()[0]!.querySelector("[data-part='call-file']")?.textContent).toBe("/frontier.go")
  // No call id: a plain name. No current call: no second line.
  expect(screen.getAllByRole("link").length).toBe(1)
  expect(rows()[1]!.textContent).toBe("no call1m 05s")
  expect(screen.queryByText(/↗/)).toBeNull()
  expect(rows()[1]!.querySelector("p")).toBeNull()
  expect(within(list()).queryByRole("button")).toBeNull()
})

test("a subagent row link carries the page's origin", () => {
  expanded()
  renderThemed(
    <SubagentOriginContext.Provider value="/d/demo">
      <WorkingCard tasks={[task({ kind: "subagent", label: "Explore", call_id: "c1" })]} />
    </SubagentOriginContext.Provider>,
  )
  expect(screen.getByRole("link", { name: "Explore" }).getAttribute("href")).toBe(
    "#/agents/s%201/subagents/c1?from=%2Fd%2Fdemo",
  )
})

test("shell, Monitor and call rows open and stay open across a tick and a header change", () => {
  const fetch = vi.fn()
  vi.stubGlobal("fetch", fetch)
  expanded()
  const tasks = [
    task({ label: "mon", kind: "monitor", event_count: 7, last_event_at: at(53) }),
    task({ label: "sh", output_bytes: 0 }),
    task({ label: "call", kind: "call", command: "ls\npwd" }),
    task({ label: "bare" }),
  ]
  const { rerender } = renderThemed(<WorkingCard tasks={tasks} working={{}} />)
  expect(expandable()).toEqual(["false", "false", "false"])
  for (const b of within(list()).getAllByRole("button")) fireEvent.click(b)
  expect(screen.getByText("7 events · last 12s ago")).toBeTruthy()
  expect(screen.getByText("0 B output")).toBeTruthy()
  expect(screen.getByTestId("task-command").textContent).toBe("lspwd")
  act(() => {
    vi.advanceTimersByTime(3000)
  })
  // The turn ends: the card changes its element tree, the rows stay open.
  rerender(<WorkingCard tasks={tasks} />)
  expect(expandable()).toEqual(["true", "true", "true"])
  expect(screen.getByText("7 events · last 15s ago")).toBeTruthy()
  rerender(<WorkingCard tasks={tasks} working={{}} />)
  expect(expandable()).toEqual(["true", "true", "true"])
  fireEvent.click(within(list()).getAllByRole("button")[0]!)
  expect(screen.queryByText(/7 events/)).toBeNull()
  expect(screen.getByText("0 B output")).toBeTruthy()
  expect(fetch).not.toHaveBeenCalled()
})

test("two identical rows open on their own, and a finished twin keeps its own open state", () => {
  expanded()
  const twin = (over: Partial<SessionTask> = {}) => task({ output_bytes: 0, ...over })
  const { rerender } = renderThemed(<WorkingCard tasks={[twin(), twin()]} />)
  expect(expandable()).toEqual(["false", "false"])
  fireEvent.click(within(list()).getAllByRole("button")[0]!)
  expect(expandable()).toEqual(["true", "false"])
  // The first launched twin finishes: it folds into N done, and the running twin keeps its own state.
  rerender(
    <WorkingCard
      tasks={[twin({ finished: true, outcome: "success", finished_at: at(3) }), twin()]}
    />,
  )
  expect(expandable().slice(0, 1)).toEqual(["false"])
  expect(screen.getByRole("button", { name: /1 done/ })).toBeTruthy()
})

test("a running row ticks and a finished row stays fixed", () => {
  expanded()
  renderThemed(
    <WorkingCard
      tasks={[
        task({ label: "run" }),
        task({ label: "fin", finished: true, outcome: "success", finished_at: at(41) }),
      ]}
    />,
  )
  const inList = within(list())
  expect(inList.getByText("1m 05s")).toBeTruthy()
  act(() => {
    vi.advanceTimersByTime(5000)
  })
  expect(inList.getByText("1m 10s")).toBeTruthy()
  expect(inList.queryByText("41s")).toBeNull()
})

test("the clock stops once the last row finished", () => {
  const { rerender } = renderThemed(<WorkingCard tasks={[task({}), task({ label: "x" })]} />)
  rerender(
    <WorkingCard
      tasks={[
        task({ finished: true, finished_at: at(3) }),
        task({ label: "x", finished: true, finished_at: at(4) }),
      ]}
    />,
  )
  expect(vi.getTimerCount()).toBe(0)
})

test("an agent call in the header shows its label with no waiting verb", () => {
  renderThemed(<WorkingCard working={{}} current={{ kind: "agent", label: "survey" }} />)
  expect(screen.getByRole("status").textContent).toBe("Working · survey")
})

test.each([
  [41_000, "41s"],
  [312_000, "5m 12s"],
  [188_000, "3m 08s"],
  [3_900_000, "1h 05m"],
  [-5_000, "0s"],
])("formatElapsed(%i) is %s", (ms, want) => {
  expect(formatElapsed(ms)).toBe(want)
})

test("the time cell of a finished row reads its outcome", () => {
  const fin = { finished: true, started_at: at(0), finished_at: at(12) }
  expect(elapsedText(task({ ...fin, outcome: "success" }), 0)).toBe("12s")
  expect(elapsedText(task({ ...fin, outcome: "failure", exit_code: 2 }), 0)).toBe("exit 2 · 12s")
  expect(elapsedText(task({ ...fin, outcome: "failure" }), 0)).toBe("failed · 12s")
  expect(elapsedText(task({ ...fin, outcome: "killed" }), 0)).toBe("Stopped")
  expect(elapsedText(task({ ...fin }), 0)).toBe("12s")
  expect(elapsedText(task({ finished: true, no_duration: true }), 0)).toBe("")
})

test.each([
  [412, "412"],
  [4200, "4.2k"],
  [41_000, "41k"],
  [1_200_000, "1.2M"],
])("tokenText(%i) is %s", (n, want) => {
  expect(tokenText(n)).toBe(want)
})

test("details lines per kind", () => {
  const now = T0 + 65_000
  const d = (over: Partial<SessionTask>) => taskDetails(task(over), now)?.text
  expect(d({ output_bytes: 4200, last_line: "✓ 214 tests passed" })).toBe(
    "4.2 KB output · last: ✓ 214 tests passed",
  )
  expect(d({ output_bytes: 0 })).toBe("0 B output")
  // A running shell quiet for a minute or more says so; a finished one does not.
  expect(d({ output_bytes: 10, last_event_at: at(3) })).toBe("10 B output · no output for 1m 02s")
  expect(d({ output_bytes: 10, last_event_at: at(30) })).toBe("10 B output")
  expect(d({ finished: true, output_bytes: 10, last_event_at: at(3) })).toBe("10 B output")
  expect(d({})).toBeUndefined()
  expect(d({ finished: true, exit_code: 0, output_bytes: 1100 })).toBe("exit 0 · 1.1 KB output")
  expect(d({ finished: true, exit_code: 0 })).toBe("exit 0")
  expect(d({ last_line: "x".repeat(200) })?.length).toBeLessThan(100)
  expect(d({ kind: "call" })).toBeUndefined()
  expect(d({ kind: "call", finished: true, exit_code: 3 })).toBe("exit 3")
  expect(d({ kind: "monitor", event_count: 7, last_event_at: at(53) })).toBe(
    "7 events · last 12s ago",
  )
  expect(d({ kind: "monitor", event_count: 1, last_event_at: at(53) })).toBe(
    "1 event · last 12s ago",
  )
  expect(d({ kind: "monitor" })).toBe("0 events")
  expect(
    taskDetails(task({ kind: "monitor", label: "mon", command: "tail -f x" }), now)?.command,
  ).toBe("tail -f x")
  expect(
    taskDetails(task({ kind: "monitor", label: "tail -f x", command: "tail -f x" }), now)?.command,
  ).toBeUndefined()
})

test("row labels use the standard font, even when the label is the command itself", () => {
  expanded()
  renderThemed(
    <WorkingCard
      tasks={[
        task({ kind: "call", label: "make test", command: "make test ./..." }),
        task({ kind: "call", label: "Read the glossary", command: "cat GLOSSARY.md" }),
      ]}
    />,
  )
  const font = (label: string) => getComputedStyle(screen.getByTitle(label)).fontFamily
  expect(font("make test")).not.toContain("mono")
  expect(font("Read the glossary")).not.toContain("mono")
})

test("the expanded card is capped to 40% of the screen and its list scrolls inside", () => {
  expanded()
  renderThemed(<WorkingCard tasks={[task({ label: "a" }), task({ label: "b" })]} />)
  expect(getComputedStyle(card()).maxHeight).toBe("40dvh")
  expect(getComputedStyle(list()).overflowY).toBe("auto")
})

const asks = (onAnswer = vi.fn()) => ({ line: "Allow go test?", onAnswer })

test("an open round turns the card amber with a plain dot, the first line and Answer", () => {
  const onAnswer = vi.fn()
  renderThemed(
    <WorkingCard working={{ step: "Spec" }} tasks={[task({})]} waiting={asks(onAnswer)} />,
  )
  expect(card().getAttribute("data-tone")).toBe("waiting")
  expect(screen.getByRole("img", { name: "waiting" })).toBeTruthy()
  expect(screen.queryByRole("progressbar")).toBeNull()
  expect(document.querySelector("[data-mock-part=waiting-question]")?.textContent).toContain(
    "Allow go test?",
  )
  fireEvent.click(screen.getByRole("button", { name: "Answer" }))
  expect(onAnswer).toHaveBeenCalledOnce()
})

test("an idle card with an open round shows the line and no Stop pill", () => {
  renderThemed(<WorkingCard waiting={asks()} />)
  expect(card().getAttribute("data-tone")).toBe("waiting")
  expect(screen.getByRole("button", { name: "Answer" })).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Stop" })).toBeNull()
})

test("amber wins over red, and red stays without an open round", () => {
  const failed = [task({ finished: true, outcome: "failure" })]
  const view = renderThemed(<WorkingCard tasks={failed} waiting={asks()} />)
  expect(card().getAttribute("data-tone")).toBe("waiting")
  view.rerender(<WorkingCard tasks={failed} />)
  expect(card().getAttribute("data-tone")).toBe("paused")
  view.rerender(
    <WorkingCard tasks={[task({ finished: true, outcome: "killed" })]} waiting={asks()} />,
  )
  expect(card().getAttribute("data-tone")).toBe("waiting")
})

test("once the round is answered the card is blue again", () => {
  const view = renderThemed(<WorkingCard working={{}} waiting={asks()} />)
  expect(card().getAttribute("data-tone")).toBe("waiting")
  view.rerender(<WorkingCard working={{}} />)
  expect(card().getAttribute("data-tone")).toBe("running")
  expect(screen.queryByRole("button", { name: "Answer" })).toBeNull()
})
