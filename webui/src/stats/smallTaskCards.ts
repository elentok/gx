// The cards of the Small tasks group on Throughput.
import type { ChartColor } from "../ui/day-chart/DayChart"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import { exactCount, exactMoney, shortCount, shortMoney } from "../ui/stat-card/format"
import type { ChartCard } from "../ui/stat-card/StatCard"
import { formatDuration } from "./costCards"
import type { Stats } from "./stats"

type Day = Stats["throughput"]["small_tasks"]["days"][number]

const tasksOf = (d: Day) => d.delivered + d.stopped
const oneDecimal = (v: number) => (Math.round(v * 10) / 10).toString()
const percentOf = (part: number, whole: number) =>
  whole === 0 ? 0 : Math.round((part / whole) * 100)

// The server leaves the average out both with no task and with no known count.
function questionsOf(d: Day): number | null {
  if (d.no_data) return null
  if (tasksOf(d) === 0) return 0
  return d.questions ?? null
}

const countedTasks = (n: number) => `${exactCount(n)} ${n === 1 ? "task" : "tasks"}`

function taskNote(d: Day): string[] | undefined {
  if (d.no_data) return undefined
  const n = tasksOf(d)
  return [n === 0 ? "No small tasks" : countedTasks(n)]
}

// The number of tasks left out of the median matters more than the number of tasks.
function agentNote(d: Day): string[] | undefined {
  if (d.no_data || d.without_agent_time === 0) return taskNote(d)
  return [`${countedTasks(d.without_agent_time)} without agent time`]
}

function medianOf(d: Day, key: "elapsed_seconds" | "agent_seconds"): number | null {
  if (d.no_data) return null
  if (tasksOf(d) === 0) return 0
  return d[key] ?? null
}

// A median of an even number of tasks can fall between two seconds.
const duration = (seconds: number) => formatDuration(Math.round(seconds))

// In stack order.
const STEPS: { key: keyof Day["cost_by_step"]; label: string; color: ChartColor }[] = [
  { key: "grilling", label: "Grilling", color: "purple" },
  { key: "worktree", label: "Worktree", color: "blue-green" },
  { key: "plan", label: "Plan", color: "amber" },
  { key: "build", label: "Build", color: "blue" },
  { key: "check", label: "Check", color: "orange" },
  { key: "deliver", label: "Merge or PR", color: "green" },
  { key: "no_step", label: "No step", color: "gray" },
]

export function smallTaskCards(stats: Stats, axis: DayAxis): (ChartCard & { block: string })[] {
  const { days, range } = stats.throughput.small_tasks
  const known = (pick: (d: Day) => number) => days.map((d) => (d.no_data ? null : pick(d)))
  const block = "Small tasks"
  const timeCard = (
    id: string,
    title: string,
    key: "elapsed_seconds" | "agent_seconds",
    color: ChartColor,
    note: string,
    dayNote: (d: Day) => string[] | undefined,
  ) => {
    const median = range[key]
    return {
      id,
      "data-mock-part": id,
      title,
      block,
      axis,
      headline: median === undefined ? "—" : duration(median),
      small: `typical task (median) · ${note}`,
      series: [{ key, label: "Typical task", color, values: days.map((d) => medianOf(d, key)) }],
      formatValue: duration,
      dayNotes: days.map(dayNote),
    }
  }
  return [
    {
      id: "small-tasks",
      "data-mock-part": "small-tasks",
      title: "Tasks",
      block,
      axis,
      chart: "stacked",
      headline: shortCount(range.delivered + range.stopped),
      small: `${exactCount(range.delivered)} delivered · ${exactCount(range.stopped)} stopped`,
      series: [
        { key: "delivered", label: "Delivered", color: "green", values: known((d) => d.delivered) },
        { key: "stopped", label: "Stopped", color: "red", values: known((d) => d.stopped) },
      ],
    },
    timeCard(
      "small-elapsed",
      "Elapsed time per task",
      "elapsed_seconds",
      "blue",
      "includes waiting for you",
      taskNote,
    ),
    timeCard(
      "small-agent",
      "Agent time per task",
      "agent_seconds",
      "purple",
      "working time only",
      agentNote,
    ),
    {
      id: "small-cost",
      "data-mock-part": "small-cost",
      title: "Cost by step",
      block,
      axis,
      chart: "stacked",
      headline: shortMoney(range.total_cost),
      small: range.cost_per_task === undefined ? "" : `${shortMoney(range.cost_per_task)}/task`,
      series: STEPS.map((s) => ({ ...s, values: known((d) => d.cost_by_step[s.key]) })),
      formatValue: exactMoney,
      extraRows: days.map((d) => [
        { label: "Total", value: exactMoney(d.total_cost) },
        { label: "Of it subagents", value: exactMoney(d.subagent_cost) },
      ]),
    },
    {
      id: "small-subagents",
      "data-mock-part": "small-subagents",
      title: "Subagent cost",
      block,
      axis,
      chart: "stacked",
      headline: shortMoney(range.subagent_cost),
      small: `${percentOf(range.subagent_cost, range.total_cost)}% of ${shortMoney(range.total_cost)}`,
      series: [
        {
          key: "subagents",
          label: "Subagents",
          color: "cyan",
          values: known((d) => d.subagent_cost),
        },
        {
          key: "main",
          label: "Main agent",
          color: "gray",
          values: known((d) => d.total_cost - d.subagent_cost),
        },
      ],
      formatValue: exactMoney,
    },
    {
      id: "small-questions",
      "data-mock-part": "small-questions",
      title: "Questions per task",
      block,
      axis,
      headline: range.questions === undefined ? "—" : oneDecimal(range.questions),
      small: `average task · ${exactCount(range.questions_total)} in total`,
      series: [
        { key: "questions", label: "Average", color: "blue", values: days.map(questionsOf) },
      ],
      formatValue: oneDecimal,
      dayNotes: days.map(taskNote),
    },
  ]
}
