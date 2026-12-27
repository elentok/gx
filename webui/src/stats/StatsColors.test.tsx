import { cleanup, fireEvent, within } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import type { StatsFriction } from "../generated/server"
import { amount, cardEl, costOf, renderStats, statsOf } from "./StatsPage.testutil"

afterEach(cleanup)

const chartColor = (value: string | null | undefined) =>
  value?.match(/^var\(--chakra-colors-chart-([a-z-]+)\)$/)?.[1] ?? value

const legendOf = async (title: string) =>
  [...(await within(await cardEl(title)).findByLabelText("Legend")).querySelectorAll("li")].map(
    (li) => [li.textContent, chartColor(li.querySelector<HTMLElement>("span")?.style.background)],
  )

// One color per series key, read from the drawn bars.
const barColors = async (title: string) =>
  Object.fromEntries(
    [...(await cardEl(title)).querySelectorAll("[data-bar]")].map((r) => [
      r.getAttribute("data-series"),
      chartColor(r.getAttribute("fill")),
    ]),
  )

const burnDays = {
  days: [0, 1, 2].map((i) => ({ date: `d${i}`, burn: 3, no_data: false, reset_day: false })),
  sum: 9,
  average: 3,
}
const groups = ["Queue", "Design", "Triage", "Judge", "One-off", "Other", "Mystery"]
const reasons = ["r1", "r2", "r3", "r4", "r5"]
const events = [
  "conflict-hit",
  "ticket-started-over",
  "manual-merge",
  "recovery-escalated",
  "paused-rate-limit",
  "launch-failed",
  "brand-new-type",
]
const ones = (keys: string[]) => Object.fromEntries(keys.map((k) => [k, 1]))

const colorStats = () => {
  const full = [amount(1), amount(1), amount(1)]
  return statsOf(
    {},
    {
      cost: costOf(Object.fromEntries(groups.map((g) => [g, { tokens: full, spend: full }]))),
      tokens_spend: {
        days: full.map(() => ({ claude: "observed", codex: "observed" })),
        groups: groups.map((group) => ({ group, tokens: full, spend: full, harness: [] })),
      },
      limit_burn: {
        claude_weekly: burnDays,
        codex_weekly: burnDays,
        claude_5h: burnDays,
        codex_5h: burnDays,
      },
      grilling: { words: full, questions: full, epic_avg: full, epic_p95: full },
      friction: {
        pause_reasons: [...reasons, "other"],
        pauses_by_reason: [ones([...reasons, "folded"]), {}, {}],
        run_events: [ones(events), {}, {}],
        pause_endings: [ones(["web", "tui", "cli", "gx", "unknown"]), {}, {}],
      },
      mental_health: {
        break_starts: [1, 1, 1],
        break_unlocks: [1, 1, 1],
        bedtime_unlocks: [1, 1, 1],
      },
      launch: {
        count: 3,
        median_ms: 15000,
        target_ms: 15000,
        days: [amount(14000), amount(15000), amount(16000)],
        step_median_ms: {},
      },
    },
  )
}

const groupColors = {
  Queue: "blue",
  Design: "purple",
  Triage: "pink",
  Judge: "sand",
  "One-off": "cyan",
  Other: "gray",
  Mystery: "gray",
}
const eventColors = {
  "conflict-hit": "blue",
  "ticket-started-over": "purple",
  "manual-merge": "pink",
  "recovery-escalated": "cyan",
  "paused-rate-limit": "light-gray",
  "launch-failed": "sand",
  "brand-new-type": "gray",
}
const endingColors = {
  web: "green",
  gx: "blue-green",
  tui: "amber",
  cli: "orange",
  unknown: "gray",
}

const SERIES_COLORS: [string, string, Record<string, string>][] = [
  ["Tickets merged", "throughput", { tickets: "blue" }],
  ["Epics merged", "throughput", { epics: "blue" }],
  ["Designs completed", "throughput", { designs: "blue" }],
  ["Words read", "grilling", { count: "blue" }],
  ["Questions asked", "grilling", { count: "blue" }],
  ["Lines of code", "throughput", { added: "blue", removed: "purple" }],
  ["Follow-ups", "throughput", { created: "blue", finished: "green" }],
  ["Forked tickets", "throughput", { "code-review": "pink", verify: "cyan", other: "gray" }],
  ["Claude weekly burn", "cost", { burn: "blue" }],
  ["Claude 5-hour burn", "cost", { burn: "blue" }],
  ["Codex weekly burn", "cost", { burn: "purple" }],
  ["Codex 5-hour burn", "cost", { burn: "purple" }],
  ["Tokens", "cost", groupColors],
  ["Spend (est.)", "cost", groupColors],
  [
    "Pauses",
    "friction",
    { r1: "blue", r2: "purple", r3: "pink", r4: "cyan", r5: "light-gray", other: "gray" },
  ],
  ["Run events", "friction", eventColors],
  ["Pause endings", "friction", endingColors],
  [
    "Breaks and unlocks",
    "mental-health",
    { breaks: "green", "break-unlocks": "amber", "bedtime-unlocks": "red" },
  ],
]

test.each(SERIES_COLORS)(
  "%s draws its series in their chart colors",
  async (title, slug, colors) => {
    renderStats(async () => colorStats(), `/stats/${slug}`)
    expect(await barColors(title)).toEqual(colors)
    if (Object.keys(colors).length > 1) {
      const swatches = (await legendOf(title)).map(([, color]) => color)
      expect([...swatches].sort()).toEqual(Object.values(colors).sort())
    }
  },
)

test("Waiting for design draws its line and points in blue", async () => {
  renderStats(async () => colorStats(), "/stats/throughput")
  const card = await cardEl("Waiting for design")
  expect(chartColor(card.querySelector("[data-segment]")?.getAttribute("stroke"))).toBe("blue")
  expect(chartColor(card.querySelector("[data-point]")?.getAttribute("fill"))).toBe("blue")
})

test.each([
  ["throughput", "Follow-ups"],
  ["cost", undefined],
  ["grilling", undefined],
  ["friction", "Pause endings"],
  ["launch", "Launch time"],
  ["mental-health", "Breaks and unlocks"],
])(
  "green, amber and red bars appear only on cards that judge good or bad (%s)",
  async (slug, judged) => {
    renderStats(async () => colorStats(), `/stats/${slug}`)
    const judging = new Set<Element>()
    if (judged) judging.add(await cardEl(judged))
    else await cardEl(slug === "cost" ? "Tokens" : "Words read")
    const loud = [...document.querySelectorAll("[data-bar], [data-point]")].filter((mark) =>
      ["green", "amber", "red"].includes(chartColor(mark.getAttribute("fill")) ?? ""),
    )
    if (judged) expect(loud.length).toBeGreaterThan(0)
    expect(loud.filter((m) => !judging.has(m.closest("[data-tone]")!))).toEqual([])
  },
)

test("a run event type keeps its color when other types are absent", async () => {
  const friction: StatsFriction = {
    pause_reasons: [],
    pauses_by_reason: [{}, {}, {}],
    run_events: [ones(["paused-rate-limit"]), {}, {}],
    pause_endings: [{}, {}, {}],
  }
  renderStats(async () => statsOf({}, { friction }), "/stats/friction")
  expect(await barColors("Run events")).toEqual({ "paused-rate-limit": "light-gray" })
})

test("Pause endings lists Web, gx, TUI, CLI, Unknown and stacks Web on the baseline", async () => {
  renderStats(async () => colorStats(), "/stats/friction")
  expect((await legendOf("Pause endings")).map(([label]) => label)).toEqual([
    "Web",
    "gx",
    "TUI",
    "CLI",
    "Unknown",
  ])
  const card = await cardEl("Pause endings")
  const bars = [...card.querySelectorAll("[data-bar='0']")]
  const bottom = (r: Element) => Number(r.getAttribute("y")) + Number(r.getAttribute("height"))
  expect(bars[0].getAttribute("data-series")).toBe("web")
  expect(bottom(bars[0])).toBe(Number(card.querySelector("[data-baseline]")!.getAttribute("y1")))
})

test("Launch time judges each day against the target, with its own two-item legend", async () => {
  renderStats(async () => colorStats(), "/stats/launch")
  const card = await cardEl("Launch time")
  expect(
    [...card.querySelectorAll("[data-bar]")].map((r) => chartColor(r.getAttribute("fill"))),
  ).toEqual(["green", "green", "red"])
  fireEvent.mouseEnter(card.querySelector("[data-hit='2']")!)
  const swatch = within(card).getByRole("tooltip").querySelector<HTMLElement>("p span")!
  expect(chartColor(swatch.style.background)).toBe("red")
  expect(await legendOf("Launch time")).toEqual([
    ["At or under target", "green"],
    ["Over target", "red"],
  ])
})
