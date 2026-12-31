import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import { toaster } from "../ui/toaster"
import { cardEl, days, pinsOf, renderStats, statsOf } from "./StatsPage.testutil"
import type { Stats } from "./stats"

afterEach(() => {
  cleanup()
  toaster.remove()
})

type SmallTasks = Stats["throughput"]["small_tasks"]

const { small_tasks: empty } = statsOf().throughput
const dayOf = (over: Partial<SmallTasks["days"][number]> = {}) => ({
  ...empty.days[0],
  no_data: false,
  ...over,
})
const smallTasksOf = (
  dayList: SmallTasks["days"],
  range: Partial<SmallTasks["range"]> = {},
): Stats => statsOf({ small_tasks: { days: dayList, range: { ...empty.range, ...range } } })

// One day before the data begins, one with no tasks and one with three.
const mixed = smallTasksOf(
  [dayOf({ no_data: true }), dayOf(), dayOf({ delivered: 2, stopped: 1, questions: 2.5 })],
  { delivered: 2, stopped: 1, questions: 2.5, questions_total: 5 },
)

// A save that never ends keeps the pin the person chose.
const show = (stats: Stats) =>
  renderStats(async () => stats, undefined, undefined, {
    postStatsPin: () => new Promise<never>(() => {}),
  })

const tooltipOf = (card: HTMLElement, day: number) => {
  fireEvent.mouseEnter(within(card).getByRole("button", { name: days[day] }))
  return within(card).getByRole("tooltip").textContent
}

const TITLES = [
  "Tasks",
  "Elapsed time per task",
  "Agent time per task",
  "Cost by step",
  "Subagent cost",
  "Questions per task",
]

test("the Small tasks group shows its six cards in order under Throughput", async () => {
  show(mixed)
  const group = await screen.findByRole("region", { name: "Small tasks" })
  expect(
    within(group)
      .getAllByRole("button", { name: /^Pin / })
      .map((b) => b.getAttribute("aria-label")),
  ).toEqual(TITLES.map((title) => `Pin ${title} · Small tasks`))
  const sections = screen
    .getAllByRole("region")
    .flatMap((r) => r.getAttribute("aria-labelledby") ?? [])
  expect(sections).toEqual(["stats-throughput", "stats-small-tasks"])
})

test("Tasks counts delivered and stopped tasks, with a no-data day marked partial", async () => {
  show(mixed)
  const card = await cardEl("Tasks")
  expect(within(card).getByText("3")).toBeTruthy()
  expect(within(card).getByText("2 delivered · 1 stopped")).toBeTruthy()
  expect(within(card).getByText("partial")).toBeTruthy()
  expect(tooltipOf(card, 0)).toContain("no data")
  expect(tooltipOf(card, 1)).toContain("Delivered: 0Stopped: 0")
  expect(tooltipOf(card, 2)).toContain("Delivered: 2Stopped: 1")
})

test("Questions shows the average and how many tasks each day has", async () => {
  show(mixed)
  const card = await cardEl("Questions per task")
  expect(within(card).getByText("2.5")).toBeTruthy()
  expect(within(card).getByText("average task · 5 in total")).toBeTruthy()
  expect(tooltipOf(card, 0)).toContain("no data")
  expect(tooltipOf(card, 1)).toContain("Average: 0No small tasks")
  expect(tooltipOf(card, 2)).toContain("Average: 2.53 tasks")
})

test("a day whose tasks have no question count is no data for Questions only", async () => {
  show(smallTasksOf([dayOf(), dayOf(), dayOf({ delivered: 1 })], { delivered: 1 }))
  const questions = await cardEl("Questions per task")
  expect(within(questions).getByText("partial")).toBeTruthy()
  expect(tooltipOf(questions, 2)).toContain("no data1 task")
  const tasks = await cardEl("Tasks")
  expect(within(tasks).queryByText("partial")).toBeNull()
})

test("a range with no small task shows zero counts and no question average", async () => {
  show(smallTasksOf([dayOf(), dayOf(), dayOf()]))
  const tasks = await cardEl("Tasks")
  expect(within(tasks).getByText("0 delivered · 0 stopped")).toBeTruthy()
  const questions = await cardEl("Questions per task")
  expect(within(questions).getByText("—")).toBeTruthy()
  expect(within(questions).getByText("average task · 0 in total")).toBeTruthy()
})

// The same three days, with times; one of the three tasks has no agent time.
const timed = smallTasksOf(
  [
    dayOf({ no_data: true }),
    dayOf(),
    dayOf({
      delivered: 2,
      stopped: 1,
      elapsed_seconds: 5400,
      agent_seconds: 420,
      without_agent_time: 1,
    }),
  ],
  { delivered: 2, stopped: 1, elapsed_seconds: 5400, agent_seconds: 420 },
)

test("Elapsed time shows the typical task and how many tasks each day has", async () => {
  show(timed)
  const card = await cardEl("Elapsed time per task")
  expect(within(card).getByText("1h 30m")).toBeTruthy()
  expect(within(card).getByText("typical task (median) · includes waiting for you")).toBeTruthy()
  expect(within(card).getByText("partial")).toBeTruthy()
  expect(tooltipOf(card, 0)).toContain("no data")
  expect(tooltipOf(card, 1)).toContain("Typical task: 0sNo small tasks")
  expect(tooltipOf(card, 2)).toContain("Typical task: 1h 30m3 tasks")
})

test("Agent time names the tasks without agent time in place of the task count", async () => {
  show(timed)
  const card = await cardEl("Agent time per task")
  expect(within(card).getByText("7m")).toBeTruthy()
  expect(within(card).getByText("typical task (median) · working time only")).toBeTruthy()
  expect(tooltipOf(card, 1)).toContain("Typical task: 0sNo small tasks")
  expect(tooltipOf(card, 2)).toContain("Typical task: 7m1 task without agent time")
  expect(tooltipOf(card, 2)).not.toContain("3 tasks")
})

test("a day where no task has a time is no data, and a range with none shows a dash", async () => {
  show(smallTasksOf([dayOf(), dayOf(), dayOf({ delivered: 2, without_agent_time: 2 })]))
  const elapsed = await cardEl("Elapsed time per task")
  expect(within(elapsed).getByText("—")).toBeTruthy()
  expect(within(elapsed).getByText("partial")).toBeTruthy()
  expect(tooltipOf(elapsed, 2)).toContain("no data2 tasks")
  const agent = await cardEl("Agent time per task")
  expect(within(agent).getByText("—")).toBeTruthy()
  expect(within(agent).getByText("partial")).toBeTruthy()
  expect(tooltipOf(agent, 2)).toContain("no data2 tasks without agent time")
})

const costOfDay = {
  cost_by_step: {
    grilling: 0.5,
    worktree: 0.25,
    plan: 1,
    build: 3,
    check: 2,
    deliver: 1.25,
    no_step: 0,
  },
  total_cost: 8,
  subagent_cost: 2,
}
const costly = smallTasksOf(
  [dayOf({ no_data: true }), dayOf(), dayOf({ delivered: 2, ...costOfDay })],
  { delivered: 2, cost_per_task: 4, ...costOfDay },
)

test("Cost by step shows the total, the cost per task and each step of a day", async () => {
  show(costly)
  const card = await cardEl("Cost by step")
  expect(within(card).getByText("$8.00")).toBeTruthy()
  expect(within(card).getByText("$4.00/task")).toBeTruthy()
  expect(within(card).getByText("partial")).toBeTruthy()
  expect(tooltipOf(card, 0)).toContain("no data")
  expect(tooltipOf(card, 1)).toContain("Total: $0.00Of it subagents: $0.00")
  expect(tooltipOf(card, 2)).toContain(
    "Grilling: $0.50Worktree: $0.25Plan: $1.00Build: $3.00Check: $2.00" +
      "Merge or PR: $1.25No step: $0.00Total: $8.00Of it subagents: $2.00",
  )
})

test("Subagent cost splits each day into subagents and the main agent", async () => {
  show(costly)
  const card = await cardEl("Subagent cost")
  expect(within(card).getByText("$2.00")).toBeTruthy()
  expect(within(card).getByText("25% of $8.00")).toBeTruthy()
  expect(within(card).getByText("partial")).toBeTruthy()
  expect(tooltipOf(card, 1)).toContain("Subagents: $0.00Main agent: $0.00")
  expect(tooltipOf(card, 2)).toContain("Subagents: $2.00Main agent: $6.00")
})

test("a range with no small task shows no money and no cost per task", async () => {
  show(smallTasksOf([dayOf(), dayOf(), dayOf()]))
  const byStep = await cardEl("Cost by step")
  expect(within(byStep).getByText("$0.00")).toBeTruthy()
  expect(within(byStep).queryByText(/\/(task|day)/)).toBeNull()
  const subagents = await cardEl("Subagent cost")
  expect(within(subagents).getByText("$0.00")).toBeTruthy()
  expect(within(subagents).getByText("0% of $0.00")).toBeTruthy()
})

test("a failed unpin brings Cost by step back to Pinned with focus on its pin button", async () => {
  renderStats(async () => costly, "/stats/pinned", undefined, {
    statsPins: pinsOf("small-cost"),
    postStatsPin: async () => {
      throw new Error("offline")
    },
  })
  const name = "Unpin Cost by step · Small tasks"
  const unpin = await screen.findByRole("button", { name })
  unpin.focus()
  fireEvent.click(unpin)
  expect(screen.queryByRole("button", { name })).toBeNull()
  await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("button", { name })))
})

test("with all six cards pinned there is no Small tasks heading", async () => {
  show(costly)
  for (const title of TITLES) {
    fireEvent.click(await screen.findByRole("button", { name: `Pin ${title} · Small tasks` }))
  }
  expect(screen.queryByRole("region", { name: "Small tasks" })).toBeNull()
  expect(screen.queryByRole("heading", { name: "Small tasks" })).toBeNull()
})

test.each([
  ["small-tasks", "Tasks · Small tasks"],
  ["small-elapsed", "Elapsed time per task · Small tasks"],
  ["small-agent", "Agent time per task · Small tasks"],
  ["small-cost", "Cost by step · Small tasks"],
  ["small-subagents", "Subagent cost · Small tasks"],
  ["small-questions", "Questions per task · Small tasks"],
])("pinning %s moves it to Pinned with its group in the title", async (id, title) => {
  const router = show(mixed)
  fireEvent.click(await screen.findByRole("button", { name: `Pin ${title}` }))
  expect(screen.queryByRole("button", { name: `Pin ${title}` })).toBeNull()
  await act(() => router.navigate("/stats/pinned"))
  const pinned = await screen.findByRole("region", { name: "Pinned" })
  expect(within(pinned).getByText(title)).toBeTruthy()
  expect(within(pinned).getByRole("button", { name: `Unpin ${title}` })).toBeTruthy()
  fireEvent.click(within(pinned).getByRole("button", { name: `Unpin ${title}` }))
  await act(() => router.navigate("/stats/throughput"))
  const group = await screen.findByRole("region", { name: "Small tasks" })
  expect(within(group).getByRole("button", { name: `Pin ${title}` }).dataset.pinId).toBe(id)
})
