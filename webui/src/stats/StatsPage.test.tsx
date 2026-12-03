import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { StatsFriction } from "../generated/server"
import { REFETCH_DEBOUNCE_MS } from "../refetch"
import { deferred } from "../restart/restart.testutil"
import { toaster } from "../ui/toaster"
import { WriteError } from "../useWrite"
import type { FetchStats, Stats } from "./stats"
import { eventConn, pinsOf, renderStats, statsOf } from "./StatsPage.testutil"
import type { FetchStatsPins, PostStatsPin } from "./statsPins"

afterEach(() => {
  cleanup()
  toaster.remove()
  vi.useRealTimers()
})

const never = () => new Promise<never>(() => {})

const cardText = async (title: string) => {
  return (await cardEl(title)).textContent ?? ""
}

test("the page has a Stats heading whose subtitle names the project and range", async () => {
  renderStats(async () => statsOf(), "/stats?range=30&project=gx")
  expect(await screen.findByRole("heading", { level: 1, name: "Stats" })).toBeTruthy()
  expect(screen.getByTestId("page-header-subtitle").textContent).toBe("gx · last 30 days")
})

test("the Throughput cards follow their headline rules", async () => {
  renderStats(async () => statsOf())
  expect(await cardText("Tickets merged")).toContain("6")
  expect(await cardText("Tickets merged")).toContain("2/day")
  expect(await cardText("Tickets merged")).not.toContain("2.0/day")
  expect(await cardText("Epics merged")).toContain("1")
  expect(await cardText("Designs completed")).toContain("3")
  const loc = await cardText("Lines of code")
  expect(loc).toContain("+60 −6")
  expect(loc).not.toContain("/day")
  const followUps = await cardText("Follow-ups")
  expect(followUps).toContain("2 created · 2 finished")
  expect(followUps).toContain("0.7/day created · 0.7/day finished")
  const waiting = await cardText("Waiting for design")
  expect(waiting).toContain("7")
  expect(waiting).toContain("maps open now")
  expect(waiting).not.toContain("/day")
  const forks = await cardText("Forked tickets")
  expect(forks).toContain("8")
  expect(forks).toContain("2.7/day")
  const legend = within(await cardEl("Forked tickets")).getByLabelText("Legend")
  for (const label of ["Code review", "Verify", "Other"])
    expect(within(legend).getByText(label)).toBeTruthy()
})

const cardEl = async (title: string) => {
  return (await screen.findByText(title)).closest<HTMLElement>("[data-tone]")!
}

test.each([
  [14, "tickets-merged"],
  [30, "tickets-merged-30d"],
  [90, "tickets-merged-90d"],
])("on range %s the Tickets merged card carries the mock part %s", async (range, name) => {
  renderStats(async () => statsOf({}, { range }), `/stats?range=${range}`)
  const card = await cardEl("Tickets merged")
  expect(card.getAttribute("data-mock-part")).toBe(name)
})

test("with no pins, each part of the mock carries its name", async () => {
  renderStats(async () => statsOf({}, { range: 14 }))
  const part = (name: string) => document.querySelector(`[data-mock-part="${name}"]`)
  const cards = {
    "tickets-merged": "Tickets merged",
    "epics-merged": "Epics merged",
    "designs-completed": "Designs completed",
    "lines-of-code": "Lines of code",
    "follow-ups": "Follow-ups",
    "forked-tickets": "Forked tickets",
    "waiting-for-design": "Waiting for design",
    "claude-weekly-burn": "Claude weekly burn",
    "codex-weekly-burn": "Codex weekly burn",
    "claude-5-hour-burn": "Claude 5-hour burn",
    "codex-5-hour-burn": "Codex 5-hour burn",
    tokens: "Tokens",
    "spend-est": "Spend (est.)",
    "words-read": "Words read",
    "questions-asked": "Questions asked",
    pauses: "Pauses",
    "run-events": "Run events",
    "pause-endings": "Pause endings",
    "launch-time": "Launch time",
    "breaks-and-unlocks": "Breaks and unlocks",
  }
  for (const [name, title] of Object.entries(cards)) {
    const card = await cardEl(title)
    expect(part(name), name).toBe(card)
  }

  const headings = {
    "heading-throughput": "Throughput",
    "heading-cost": "Cost and effort",
    "heading-grilling": "Grilling",
    "heading-friction": "Friction",
    "heading-launch": "Launch",
    "heading-mental": "Mental health",
  }
  for (const [name, title] of Object.entries(headings)) {
    const heading = screen.getByRole("heading", { level: 2, name: title })
    expect(part(name), name).toBe(heading.parentElement)
    expect(part(name)?.children, name).toHaveLength(1)
  }

  expect(part("header")?.contains(screen.getByRole("heading", { level: 1 }))).toBe(true)
  expect(part("header")?.contains(screen.getByTestId("page-header-subtitle"))).toBe(true)
  expect(part("filters")).toBe(screen.getByLabelText("Project").parentElement)
  expect(part("median-per-step")).toBe(screen.getByTestId("launch-steps"))
})

const amount = (value: number, no_data = false) => ({ value, no_data })

type Series = { tokens: ReturnType<typeof amount>[]; spend: ReturnType<typeof amount>[] }
const costOf = (groups: Record<string, Series>) => ({
  groups: Object.entries(groups).map(([group, v]) => ({ group, ...v, harness: [] })),
  sources: [],
  partial: false,
})

test("the Cost cards mark a no-data day and say partial", async () => {
  const cost = costOf({
    Design: {
      tokens: [amount(100), amount(0, true), amount(300)],
      spend: [amount(1), amount(0, true), amount(2)],
    },
    Queue: {
      tokens: [amount(1000), amount(0, true), amount(2000)],
      spend: [amount(3), amount(0, true), amount(4.5)],
    },
  })
  renderStats(async () => statsOf({}, { cost }))
  const tokens = await cardText("Tokens")
  expect(tokens).toContain("3.4K")
  expect(tokens).toContain("partial")
  expect((await cardEl("Tokens")).querySelectorAll("[data-nodata]")).toHaveLength(1)
  const spend = await cardText("Spend (est.)")
  expect(spend).toContain("$10.50")
  expect(spend).toContain("older days count Codex as $0")
  expect(spend).toContain("Design")
  expect(spend).toContain("Queue")
})

test("a stamp day where only one group is no-data is marked whole", async () => {
  const zero = [amount(0), amount(0)]
  const cost = costOf({
    Queue: { tokens: [amount(5), amount(0, true)], spend: [amount(1), amount(0, true)] },
    Design: { tokens: zero, spend: zero },
    "One-off": { tokens: zero, spend: zero },
    Other: { tokens: zero, spend: zero },
  })
  renderStats(async () => statsOf({}, { cost }))
  const card = await cardEl("Tokens")
  expect(card.querySelectorAll("[data-nodata]")).toHaveLength(1)
  expect(card.querySelectorAll("[data-nodata='1']")).toHaveLength(1)
})

test("Cost cards with data on every day are not partial", async () => {
  const full = [amount(1), amount(1), amount(1)]
  renderStats(async () =>
    statsOf(
      {},
      {
        cost: costOf({
          Design: { tokens: full, spend: full },
          Queue: { tokens: full, spend: full },
        }),
      },
    ),
  )
  expect(await cardText("Tokens")).not.toContain("partial")
})

test("the Cost cards draw rebuilt and stamp days lighter, say partial and split Claude and Codex in the tooltip", async () => {
  const claudeCodex = { claude: { tokens: 700, dollars: 2 }, codex: { tokens: 300, dollars: 0 } }
  const cost = {
    groups: [
      {
        group: "Queue",
        tokens: [amount(1000), amount(500), amount(0, true)],
        spend: [amount(2), amount(1), amount(0, true)],
        harness: [claudeCodex, {}, {}],
      },
      {
        group: "Design",
        tokens: [amount(0), amount(0), amount(0, true)],
        spend: [amount(0), amount(0), amount(0, true)],
        harness: [{}, {}, {}],
      },
    ],
    sources: ["live", "rebuilt", "stamp"],
    partial: true,
  }
  renderStats(async () => statsOf({}, { cost }))
  expect(await cardText("Tokens")).toContain("partial")
  const card = await cardEl("Tokens")
  expect(card.querySelectorAll("[data-style='dim']").length).toBeGreaterThan(0)
  expect(card.querySelectorAll("[data-bar='0'][data-style='dim']")).toHaveLength(0)
  expect(card.querySelectorAll("[data-nodata]")).toHaveLength(1)
  fireEvent.mouseEnter(card.querySelector("[data-hit='0']") as Element)
  const tooltip = within(card).getByRole("tooltip")
  expect(within(tooltip).getByText("Queue: 1,000")).toBeTruthy()
  expect(within(tooltip).getByText("Total: 1,000")).toBeTruthy()
  expect(within(tooltip).getByText("Claude: 700")).toBeTruthy()
  expect(within(tooltip).getByText("Codex: 300")).toBeTruthy()
  fireEvent.mouseEnter(card.querySelector("[data-hit='1']") as Element)
  expect(within(card).getByRole("tooltip").textContent).toContain("rebuilt from transcripts")
  fireEvent.mouseEnter(card.querySelector("[data-hit='2']") as Element)
  expect(within(card).getByRole("tooltip").textContent).toContain("ticket stamps only")
  const spend = await cardEl("Spend (est.)")
  fireEvent.mouseEnter(spend.querySelector("[data-hit='0']") as Element)
  expect(within(spend).getByRole("tooltip").textContent).toContain("Claude: $2.00")
})

// Replaces e2e flow 183: the legend follows the server's group order, and a quiet live day is a zero bar.
test("the Cost legend lists the groups in order and a quiet live day is a zero bar, not marked no-data", async () => {
  const live = [amount(900), amount(0)]
  const quiet = [amount(0), amount(0)]
  const cost = costOf({
    Queue: { tokens: live, spend: live },
    Design: { tokens: quiet, spend: quiet },
    "One-off": { tokens: quiet, spend: quiet },
    Other: { tokens: quiet, spend: quiet },
  })
  renderStats(async () => statsOf({}, { cost }))
  for (const title of ["Tokens", "Spend (est.)"]) {
    const card = await cardEl(title)
    expect(within(card).getByLabelText("Legend").textContent).toBe("QueueDesignOne-offOther")
  }
  const tokens = await cardEl("Tokens")
  expect(tokens.querySelectorAll("[data-nodata]")).toHaveLength(0)
  fireEvent.mouseEnter(tokens.querySelector("[data-hit='1']") as Element)
  const tip = within(tokens).getByRole("tooltip").textContent ?? ""
  expect(tip).toContain("Queue: 0")
  expect(tip).not.toContain("no data")
})

test("the Grilling section sits between Cost and effort and Friction", async () => {
  renderStats(async () => statsOf())
  await screen.findByText("Words read")
  // The toaster's own container is a region too; only the sections name themselves.
  const names = screen
    .getAllByRole("region")
    .map((r) => r.getAttribute("aria-labelledby"))
    .filter((n) => n !== null)
  expect(names).toEqual([
    "stats-throughput",
    "stats-cost",
    "stats-grilling",
    "stats-friction",
    "stats-launch",
    "stats-design",
    "stats-web-performance",
    "stats-mental-health",
  ])
  expect(screen.getByText("Questions asked")).toBeTruthy()
})

test("the Mental health card totals Breaks and unlocks and splits unlocks in the legend", async () => {
  const mh = { break_starts: [2, 3, 1], break_unlocks: [1, 0, 1], bedtime_unlocks: [0, 2, 0] }
  renderStats(async () => statsOf({}, { mental_health: mh }))
  const text = await cardText("Breaks and unlocks")
  expect(text).toContain("6 Breaks · 4 unlocks")
  expect(text).toContain("2/day Breaks · 1.3/day unlocks · 2 Break, 2 Bedtime")
  expect(text).not.toContain("2.0/day")
  expect(text).toContain("ignores the project filter")
  expect(text).toContain("Break unlocks")
  expect(text).toContain("Bedtime unlocks")
})

test("the Mental health card ignores the project filter", async () => {
  const mh = { break_starts: [1, 1, 1], break_unlocks: [0, 0, 0], bedtime_unlocks: [0, 0, 0] }
  renderStats(async () => statsOf({}, { mental_health: mh }), "/stats?project=gx")
  expect(await cardText("Breaks and unlocks")).toContain("3 Breaks · 0 unlocks")
})

test("the Grilling cards skip no-data days in the total and average and mark them", async () => {
  const grilling = {
    words: [amount(1000), amount(0, true), amount(2500)],
    questions: [amount(4), amount(0, true), amount(6)],
  }
  renderStats(async () => statsOf({}, { grilling }))
  const words = await cardText("Words read")
  expect(words).toContain("3.5K")
  expect(words).toContain("1.8K/day")
  fireEvent.mouseEnter((await cardEl("Words read")).querySelector("[data-hit='2']") as Element)
  expect(within(await cardEl("Words read")).getByRole("tooltip").textContent).toContain(
    "Words: 2,500",
  )
  expect(words).toContain("partial")
  expect((await cardEl("Words read")).querySelectorAll("[data-nodata]")).toHaveLength(1)
  const questions = await cardText("Questions asked")
  expect(questions).toContain("10")
  expect(questions).toContain("5/day")
  expect((await cardEl("Questions asked")).querySelectorAll("[data-nodata]")).toHaveLength(1)
})

test("money from $1,000 is compact in the headline and exact with cents in the popup", async () => {
  const cost = costOf({ Queue: { tokens: [amount(1)], spend: [amount(1234.56)] } })
  renderStats(async () => statsOf({}, { cost }))
  const spend = await cardText("Spend (est.)")
  expect(spend).toContain("$1.2K")
  const card = await cardEl("Spend (est.)")
  fireEvent.mouseEnter(card.querySelector("[data-hit='0']") as Element)
  const tip = within(card).getByRole("tooltip")
  expect(within(tip).getByText("Queue: $1,234.56")).toBeTruthy()
  expect(within(tip).getByText("Total: $1,234.56")).toBeTruthy()
})

test("composed headlines and a folded pause reason use compact and exact counts", async () => {
  const throughput = {
    ...statsOf().throughput,
    lines_added: [179400, 0, 0],
    lines_removed: [31200, 0, 0],
    follow_ups_created: [1500, 0, 0],
    follow_ups_finished: [1200, 0, 0],
    waiting_for_design: [0, 0, 999],
  }
  const mental_health = {
    break_starts: [3000, 0, 0],
    break_unlocks: [2000, 0, 0],
    bedtime_unlocks: [1000, 0, 0],
  }
  const friction: StatsFriction = {
    pause_reasons: ["question", "other"],
    pauses_by_reason: [{ question: 1, stalled: 1500 }, {}, {}],
    run_events: [{}, {}, {}],
    pause_endings: [{}, {}, {}],
  }
  renderStats(async () => statsOf({}, { throughput, mental_health, friction }))
  expect(await cardText("Lines of code")).toContain("+179.4K −31.2K")
  const followUps = await cardText("Follow-ups")
  expect(followUps).toContain("1.5K created · 1.2K finished")
  expect(followUps).toContain("500/day created · 400/day finished")
  expect(await cardText("Waiting for design")).toContain("999")
  const breaks = await cardText("Breaks and unlocks")
  expect(breaks).toContain("3K Breaks · 3K unlocks")
  expect(breaks).toContain("1K/day Breaks · 1K/day unlocks · 2K Break, 1K Bedtime")
  const pauses = await cardEl("Pauses")
  fireEvent.mouseEnter(pauses.querySelector("[data-hit='0']") as Element)
  expect(within(screen.getByRole("tooltip")).getByText("stalled: 1,500")).toBeTruthy()
})

test("the Pauses tooltip lists a reason folded into other", async () => {
  const friction: StatsFriction = {
    pause_reasons: ["question", "other"],
    pauses_by_reason: [{ question: 2, stalled: 1 }, {}, { question: 1 }],
    run_events: [{}, {}, {}],
    pause_endings: [{}, {}, {}],
  }
  renderStats(async () => statsOf({}, { friction }))
  const card = await cardEl("Pauses")
  expect(card.textContent).toContain("other")
  fireEvent.mouseEnter(card.querySelector("[data-hit='0']") as Element)
  const tip = within(screen.getByRole("tooltip"))
  expect(tip.getByText("question: 2")).toBeTruthy()
  expect(tip.getByText("other: 1")).toBeTruthy()
  expect(tip.getByText("stalled: 1")).toBeTruthy()
  expect(card.querySelectorAll("[data-bar][data-series='stalled']")).toHaveLength(0)
})

test("Pause endings headline is the web share with the median on the small line", async () => {
  const friction: StatsFriction = {
    pause_reasons: [],
    pauses_by_reason: [{}, {}, {}],
    run_events: [{}, {}, {}],
    pause_endings: [{ web: 5, tui: 2, gx: 4 }, {}, { web: 0, cli: 1 }],
    web_share: 0.625,
    median_resume_secs: 270,
  }
  renderStats(async () => statsOf({}, { friction }))
  const ending = await cardText("Pause endings")
  expect(ending).toContain("63% web")
  expect(ending).toContain("median 5m to resume")
  expect(ending).not.toContain("partial")
})

test("the Launch section shows the median, share under target, per-day chart and step medians", async () => {
  const launch = {
    count: 4,
    median_ms: 12500,
    share_under_target: 0.75,
    target_ms: 15000,
    days: [amount(12000), amount(0, true), amount(13000)],
    step_median_ms: { worktree: 800, agent: 9000 },
  }
  renderStats(async () => statsOf({}, { launch }))
  const card = await cardText("Launch time")
  expect(card).toContain("12.5s")
  expect(card).toContain("75% under 15.0s")
  expect((await cardEl("Launch time")).querySelectorAll("[data-nodata]")).toHaveLength(1)
  const steps = (await screen.findByTestId("launch-steps")).textContent ?? ""
  expect(steps).toContain("agent9.0s")
  expect(steps).toContain("worktree0.8s")
  const chart = await cardEl("Launch time")
  fireEvent.mouseEnter(chart.querySelector("[data-hit='0']") as Element)
  expect(within(chart).getByRole("tooltip").textContent).toContain("Median: 12.0s")
})

test("the Launch section shows a dash with no launches", async () => {
  renderStats(async () => statsOf())
  const card = await cardText("Launch time")
  expect(card).toContain("—")
  expect(card).not.toContain("0.0s")
  expect((await screen.findByTestId("launch-steps")).textContent).toContain("—")
})

test("the URL filters drive the fetch and the controls", async () => {
  const fetchStats = vi.fn<FetchStats>(async () => statsOf())
  renderStats(fetchStats, "/stats?range=90&project=gx")
  await screen.findByText("Tickets merged")
  expect(fetchStats).toHaveBeenCalledWith({ range: 90, project: "gx", includeDev: false })
  expect((screen.getByLabelText("Range") as HTMLSelectElement).value).toBe("90")
  await waitFor(() =>
    expect(
      within(screen.getByLabelText("Project"))
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["All projects", "gx", "web"]),
  )
  expect((screen.getByLabelText("Project") as HTMLSelectElement).value).toBe("gx")
})

test("changing a control rewrites the URL and refetches", async () => {
  const fetchStats = vi.fn<FetchStats>(async () => statsOf())
  const router = renderStats(fetchStats)
  await screen.findByText("Tickets merged")
  expect(fetchStats).toHaveBeenLastCalledWith({ range: 14, project: "", includeDev: false })
  const options = within(screen.getByLabelText("Range")).getAllByRole("option")
  expect(options.map((o) => o.textContent)).toEqual(["2 weeks", "30d", "90d"])
  expect((screen.getByLabelText("Range") as HTMLSelectElement).value).toBe("14")
  expect(screen.getByTestId("page-header-subtitle").textContent).toBe(
    "All projects · last week and this week",
  )
  fireEvent.change(screen.getByLabelText("Range"), { target: { value: "90" } })
  await waitFor(() =>
    expect(fetchStats).toHaveBeenLastCalledWith({ range: 90, project: "", includeDev: false }),
  )
  expect(router.state.location.search).toBe("?range=90")
})

const perfCard = (
  metric: string,
  count: number,
  over: Partial<Stats["web_performance"]["hard_loads"][number]> = {},
) => ({ metric, count, has_threshold: ["lcp", "inp", "cls", "fcp"].includes(metric), ...over })

const perfStats = (wp: Partial<Stats["web_performance"]> = {}) =>
  statsOf({}, { web_performance: { ...statsOf().web_performance, ...wp } })

test("the Web performance cards show value, pill, the server's change and the definition", async () => {
  renderStats(
    async () =>
      perfStats({
        hard_loads: [
          perfCard("lcp", 412, { p75: 2310, status: "good", change_pct: -7.2 }),
          perfCard("inp", 96, { p75: 168, status: "needs-improvement" }),
          perfCard("cls", 412, { p75: 0.04, status: "poor", change_pct: 0 }),
          perfCard("app_ready", 412, { p75: 1840 }),
          perfCard("fcp", 14, { p75: 1120, status: "good", change_pct: -11 }),
        ],
      }),
    "/stats?range=30",
  )
  const lcp = (await screen.findByTestId("perf-card-lcp")).textContent ?? ""
  expect(lcp).toContain("2.31 s")
  expect(lcp).toContain("412 samples")
  expect(lcp).toContain("good")
  expect(lcp).toContain("-7% vs previous 30d")
  expect(lcp).toContain("Largest Contentful Paint")
  const inp = screen.getByTestId("perf-card-inp").textContent ?? ""
  expect(inp).toContain("168 ms")
  expect(inp).toContain("needs improvement")
  expect(inp).not.toContain("%")
  expect(inp).toContain("—")
  const cls = screen.getByTestId("perf-card-cls").textContent ?? ""
  expect(cls).toContain("0.04")
  expect(cls).toContain("poor")
  expect(cls).toContain("0% vs previous 30d")
  const app = screen.getByTestId("perf-card-app_ready").textContent ?? ""
  expect(app).toContain("no standard threshold")
  expect(app).not.toContain("good")
  const fcp = screen.getByTestId("perf-card-fcp")
  expect(fcp.textContent).toContain("not enough samples")
  expect(fcp.textContent).not.toContain("good")
  expect(fcp.dataset.low).toBe("true")
})

test("a Web performance sample count of 1,000 or more is compact", async () => {
  renderStats(async () => perfStats({ hard_loads: [perfCard("lcp", 1412, { p75: 2310 })] }))
  expect((await screen.findByTestId("perf-card-lcp")).textContent).toContain("1.4K samples")
})

test("a card's has_threshold flag decides whether it says there is no standard threshold", async () => {
  renderStats(async () =>
    perfStats({
      hard_loads: [
        perfCard("lcp", 412, { p75: 2310, has_threshold: false }),
        perfCard("app_ready", 412, { p75: 1840, has_threshold: true }),
      ],
    }),
  )
  expect((await screen.findByTestId("perf-card-lcp")).textContent).toContain(
    "no standard threshold",
  )
  expect(screen.getByTestId("perf-card-app_ready").textContent).not.toContain(
    "no standard threshold",
  )
})

test("a project filter leaves the Web performance values unchanged and the scope text says so", async () => {
  const wp = perfStats({
    hard_loads: [perfCard("lcp", 412, { p75: 2310, status: "good", change_pct: -7.2 })],
  }).web_performance
  // Like the server: the project narrows the other sections, never Web performance.
  const fetchStats = vi.fn<FetchStats>(async ({ project }) =>
    statsOf({ tickets_merged: project ? [9, 9, 9] : [1, 2, 3] }, { web_performance: wp }),
  )
  const sectionText = async () => (await screen.findByTestId("perf-card-lcp")).textContent ?? ""

  renderStats(fetchStats, "/stats")
  const unfiltered = await sectionText()
  expect(await cardText("Tickets merged")).toContain("6")
  cleanup()
  sessionStorage.clear()

  renderStats(fetchStats, "/stats?project=gx")
  expect(await sectionText()).toBe(unfiltered)
  expect(unfiltered).toContain("2.31 s")
  expect(await cardText("Tickets merged")).toContain("27")
  expect(fetchStats).toHaveBeenLastCalledWith({ range: 14, project: "gx", includeDev: false })
  expect(screen.getByText(/All projects, ignores the project filter/)).toBeTruthy()
})

test("the Route changes tab shows its cards and round-trips through the URL", async () => {
  const router = renderStats(async () =>
    perfStats({
      hard_loads: [perfCard("lcp", 30, { p75: 2000, status: "good" })],
      route_changes: [perfCard("route_ready", 50, { p75: 420 })],
    }),
  )
  await screen.findByTestId("perf-card-lcp")
  expect(screen.queryByTestId("perf-card-route_ready")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Route changes" }))
  expect(await screen.findByTestId("perf-card-route_ready")).toBeTruthy()
  expect(router.state.location.search).toBe("?perf=route")
  fireEvent.click(screen.getByRole("button", { name: "Hard loads" }))
  await screen.findByTestId("perf-card-lcp")
  expect(router.state.location.search).toBe("")
})

test("Include dev refetches with includeDev and lives in the URL", async () => {
  const fetchStats = vi.fn<FetchStats>(async () => perfStats())
  const router = renderStats(fetchStats)
  await screen.findByText("Web performance")
  const toggle = screen.getByLabelText("Include dev") as HTMLInputElement
  expect(toggle.checked).toBe(false)
  fireEvent.click(toggle)
  await waitFor(() =>
    expect(fetchStats).toHaveBeenLastCalledWith({ range: 14, project: "", includeDev: true }),
  )
  expect(router.state.location.search).toBe("?dev=1")
  expect((screen.getByLabelText("Include dev") as HTMLInputElement).checked).toBe(true)
})

// A filter change moves to a new query id, and the page cache holds only the old id's entry,
// so the new id has no cache. The fetch for it is held by the test.
function heldSecondFetch() {
  let release: (s: Stats) => void = () => {}
  let fail: (e: Error) => void = () => {}
  const fetchStats = vi.fn<FetchStats>().mockResolvedValueOnce(perfStats())
  fetchStats.mockImplementationOnce(
    () =>
      new Promise<Stats>((res, rej) => {
        release = res
        fail = rej
      }),
  )
  return { fetchStats, release: (s: Stats) => release(s), fail: (e: Error) => fail(e) }
}

test("Include dev keeps the same checkbox mounted while the new numbers load (story 39a)", async () => {
  const { fetchStats, release } = heldSecondFetch()
  renderStats(fetchStats)
  await screen.findByText("Web performance")
  const toggle = screen.getByLabelText("Include dev") as HTMLInputElement
  fireEvent.click(toggle)
  await waitFor(() => expect(fetchStats).toHaveBeenCalledTimes(2))
  expect(toggle.isConnected).toBe(true)
  expect(screen.queryByRole("status", { name: "Loading stats" })).toBeNull()
  const body = screen.getByText("Web performance").closest("[aria-busy]")
  expect(body?.getAttribute("aria-busy")).toBe("true")
  release(perfStats())
  await waitFor(() => expect(body?.getAttribute("aria-busy")).toBe("false"))
  expect(screen.getByLabelText("Include dev")).toBe(toggle)
})

test("a range or project change keeps the previous cards while the new fetch loads", async () => {
  const { fetchStats, release } = heldSecondFetch()
  const router = renderStats(fetchStats)
  await screen.findByText("Tickets merged")
  await router.navigate("/stats?range=30&project=gx")
  await waitFor(() => expect(fetchStats).toHaveBeenCalledTimes(2))
  expect(screen.getByText("Tickets merged")).toBeTruthy()
  expect(screen.queryByRole("status", { name: "Loading stats" })).toBeNull()
  release(perfStats())
  await waitFor(() =>
    expect(
      screen.getByText("Tickets merged").closest("[aria-busy]")?.getAttribute("aria-busy"),
    ).toBe("false"),
  )
})

test("a failed filter-change refetch keeps the old numbers undimmed, with an error banner and Retry", async () => {
  const { fetchStats, fail } = heldSecondFetch()
  fetchStats.mockResolvedValue(perfStats())
  const router = renderStats(fetchStats)
  await screen.findByText("Tickets merged")
  await router.navigate("/stats?range=30")
  await waitFor(() => expect(fetchStats).toHaveBeenCalledTimes(2))
  fail(new Error("boom"))
  await screen.findByText("Could not load stats")
  const body = screen.getByText("Tickets merged").closest("[aria-busy]")
  expect(body?.getAttribute("aria-busy")).toBe("false")
  expect(screen.queryByRole("status", { name: "Loading stats" })).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  await waitFor(() => expect(screen.queryByText("Could not load stats")).toBeNull())
  expect(fetchStats).toHaveBeenLastCalledWith({ range: 30, project: "", includeDev: false })
  expect(screen.getByText("Tickets merged")).toBeTruthy()
})

test("with no samples the section shows the empty state, and says dev samples are hidden", async () => {
  renderStats(async () => perfStats({ dev_hidden: true }))
  const empty = (await screen.findByTestId("perf-empty")).textContent ?? ""
  expect(empty).toContain("No web performance samples in this range.")
  expect(empty).toContain("Dev samples are hidden.")
  expect(screen.getByLabelText("Include dev")).toBeTruthy()
})

test("the empty state leaves out the dev line when no dev samples are hidden", async () => {
  renderStats(async () => perfStats())
  const empty = (await screen.findByTestId("perf-empty")).textContent ?? ""
  expect(empty).not.toContain("Dev samples")
})

const trendStats = () =>
  statsOf(
    {},
    {
      days: ["2026-11-12", "2026-11-13", "2026-11-14"],
      web_performance: {
        ...statsOf().web_performance,
        hard_loads: [perfCard("lcp", 30, { p75: 2000, status: "good" })],
        route_changes: [perfCard("route_ready", 50, { p75: 420 })],
        trend: [
          {
            metric: "lcp",
            days: [{ count: 5, p75: 2100 }, { count: 0 }, { count: 40, p75: 2300 }],
          },
          {
            metric: "cls",
            days: [{ count: 30, p75: 0.04 }, { count: 30, p75: 0.05 }, { count: 30 }],
          },
        ],
        slowest_routes: [
          { route: "ticket", p75: 780, count: 141 },
          { route: "epic", p75: 640, count: 212 },
          { route: "stats", p75: 610, count: 6 },
        ],
      },
    },
  )

test("the trend shades low-sample days, skips empty days and ignores the tab", async () => {
  renderStats(async () => trendStats())
  const svg = await screen.findByRole("img", { name: "daily p75 LCP" })
  expect(svg.textContent).toContain("fewer than 20 samples")
  expect(svg.querySelectorAll("[data-testid=trend-low-day]").length).toBe(2)
  expect(svg.querySelectorAll("[data-testid=trend-point]").length).toBe(2)
  fireEvent.click(screen.getByRole("button", { name: "Route changes" }))
  await screen.findByTestId("perf-card-route_ready")
  expect(screen.getByRole("img", { name: "daily p75 LCP" })).toBeTruthy()
})

test("the trend draws the data days only, with no places for coming days", async () => {
  const s = trendStats()
  renderStats(async () => ({ ...s, coming_days: ["2026-11-15", "2026-11-16"] }))
  const svg = await screen.findByRole("img", { name: "daily p75 LCP" })
  const labels = [...svg.querySelectorAll("text")].map((t) => t.textContent)
  expect(labels.slice(-2)).toEqual(["Nov 12", "Nov 14"])
  expect(svg.querySelectorAll("[data-testid=trend-point]").length).toBe(2)
})

test.each([
  ["/stats", "vs previous 2 weeks"],
  ["/stats?range=30", "vs previous 30d"],
  ["/stats?range=90", "vs previous 90d"],
])("a Web performance change on %s reads %s", async (url, text) => {
  renderStats(
    async () => perfStats({ hard_loads: [perfCard("lcp", 30, { p75: 2000, change_pct: -7 })] }),
    url,
  )
  const lcp = await screen.findByTestId("perf-card-lcp")
  expect(lcp.textContent).toContain(`-7% ${text}`)
})

test("the trend picker shows one metric with its own unit and is not in the URL", async () => {
  const router = renderStats(async () => trendStats())
  expect((await screen.findByRole("img", { name: "daily p75 LCP" })).textContent).toContain(" s")
  fireEvent.click(screen.getByRole("button", { name: "CLS" }))
  const cls = screen.getByRole("img", { name: "daily p75 CLS" })
  expect(cls.textContent).not.toMatch(/ms| s$/)
  expect(cls.textContent).toContain("0.05")
  expect(router.state.location.search).toBe("")
  for (const l of ["LCP", "INP", "CLS", "FCP", "App ready", "Route ready"]) {
    expect(screen.getByRole("button", { name: l })).toBeTruthy()
  }
})

test("the slowest routes table keeps the server's order and dims routes under 20 samples", async () => {
  renderStats(async () => trendStats())
  const table = await screen.findByTestId("slowest-routes")
  expect([...table.querySelectorAll("tbody tr")].map((r) => r.getAttribute("data-testid"))).toEqual(
    ["route-row-ticket", "route-row-epic", "route-row-stats"],
  )
  const stats = screen.getByTestId("route-row-stats")
  expect(stats.getAttribute("data-low")).toBe("true")
  expect(stats.textContent).toContain("6 · not enough")
  expect(screen.getByTestId("route-row-ticket").getAttribute("data-low")).toBeNull()
})

test("with no slowest routes the section shows a dash and no table", async () => {
  const s = trendStats()
  renderStats(async () => ({ ...s, web_performance: { ...s.web_performance, slowest_routes: [] } }))
  const box = await screen.findByTestId("slowest-routes")
  expect(box.querySelector("table")).toBeNull()
  expect(box.textContent).toContain("—")
})

test("an old 7-day link opens the two-week view", async () => {
  const fetchStats = vi.fn<FetchStats>(async () => statsOf())
  renderStats(fetchStats, "/stats?range=7")
  await screen.findByText("Tickets merged")
  expect(fetchStats).toHaveBeenCalledWith({ range: 14, project: "", includeDev: false })
  expect((screen.getByLabelText("Range") as HTMLSelectElement).value).toBe("14")
})

test("shows the spinner first, then an error with Retry when the fetch fails", async () => {
  const fetchStats = vi
    .fn<FetchStats>()
    .mockRejectedValueOnce(new Error("boom"))
    .mockResolvedValue(statsOf())
  renderStats(fetchStats)
  expect(screen.getByRole("status", { name: "Loading stats" })).toBeTruthy()
  fireEvent.click(await screen.findByRole("button", { name: "Retry" }))
  await screen.findByText("Tickets merged")
})

test("repaints from the page cache before the fetch lands", async () => {
  renderStats(async () => statsOf())
  await screen.findByText("Tickets merged")
  cleanup()
  renderStats(() => new Promise<Stats>(() => {}), "/stats", undefined, { statsPins: never })
  expect(screen.queryByRole("status", { name: "Loading stats" })).toBeNull()
  expect(screen.getByText("Tickets merged")).toBeTruthy()
})

test("server events trigger one refetch, once the 5 minute limit has passed", async () => {
  vi.useFakeTimers()
  const { conn, emit } = eventConn()
  const fetchStats = vi.fn<FetchStats>(async () => statsOf())
  renderStats(fetchStats, "/stats", conn)
  await act(async () => {})
  const before = fetchStats.mock.calls.length
  act(() => {
    emit()
    emit()
  })
  await act(async () => {
    vi.advanceTimersByTime(5 * 60 * 1000 - 1)
  })
  expect(fetchStats).toHaveBeenCalledTimes(before)
  await act(async () => {
    vi.advanceTimersByTime(1)
  })
  expect(fetchStats).toHaveBeenCalledTimes(before + 1)
})

const buildStats = (wp: Partial<Stats["web_performance"]> = {}) =>
  perfStats({
    hard_loads: [perfCard("lcp", 30, { p75: 2000, status: "good" })],
    build_strip: {
      current: { build_id: "b-a91cdead", web_version: "0.14.2" },
      previous: { build_id: "b-5be0beef", web_version: "0.14.1" },
      lcp_change_pct: -12.4,
      inp_change_pct: undefined,
      js_change_pct: -31,
    },
    ...wp,
  })

test("the build strip names both builds and shows the changes, a null change as a dash", async () => {
  renderStats(async () => buildStats())
  const strip = (await screen.findByTestId("perf-build-strip")).textContent ?? ""
  expect(strip).toContain("Current build0.14.2 · a91c")
  expect(strip).toContain("Compared with0.14.1 · 5be0")
  expect(strip).toContain("LCP p75 -12% · INP — · JS transfer -31%")
})

test("with no previous build the strip shows only the current build", async () => {
  renderStats(async () =>
    buildStats({ build_strip: { current: { build_id: "b-a91cdead", web_version: "0.14.2" } } }),
  )
  const strip = (await screen.findByTestId("perf-build-strip")).textContent ?? ""
  expect(strip).toContain("0.14.2 · a91c")
  expect(strip).toContain("no earlier build in range")
  expect(strip).not.toContain("Compared with")
  expect(strip).not.toContain("%")
})

test("Why slow? is collapsed, then shows rows that dim under 20 samples and dash per the rule", async () => {
  renderStats(async () =>
    buildStats({
      why_slow: [
        { metric: "ttfb", count: 50, p75: 210, previous_p75: 240, change_pct: -12 },
        { metric: "api_latency", count: 5, p75: 320, previous_p75: 390 },
        { metric: "js_bytes", count: 50, p75: 286000, previous_p75: 412000, change_pct: -31 },
        { metric: "css_bytes", count: 50, p75: 41000 },
      ],
      poor_inp: {
        count: 40,
        input_delay_p75: 30,
        processing_p75: 120,
        presentation_delay_p75: 45,
        top_actions: [
          { action: "click:merge", count: 9 },
          { action: "key:j", count: 4 },
        ],
        worst_chunk: "app.js",
      },
    }),
  )
  await screen.findByTestId("perf-build-strip")
  expect(screen.queryByTestId("why-row-ttfb")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: /Why slow\? Diagnostics/ }))
  const ttfb = screen.getByTestId("why-row-ttfb")
  expect(ttfb.textContent).toBe("TTFB210 ms240 ms")
  expect(ttfb.dataset.low).toBeUndefined()
  const api = screen.getByTestId("why-row-api_latency")
  expect(api.textContent).toBe("Blocking API latencynot enough—")
  expect(api.dataset.low).toBe("true")
  expect(screen.getByTestId("why-row-js_bytes").textContent).toContain("286 KB412 KB")
  expect(screen.getByTestId("why-row-css_bytes").textContent).toBe("CSS transferred41.0 KB—")
  const poor = screen.getByTestId("perf-poor-inp").textContent ?? ""
  expect(poor).toContain("(40 samples)")
  expect(poor).toContain("Processing120 ms")
  expect(poor).toContain("Slow action: click:merge9 poor")
  expect(poor).toContain("Worst-frame chunkapp.js")
})

test("JSON nulls from the server render as dashes, not 0%", async () => {
  const nulls = (v: object) => v as never
  renderStats(async () =>
    perfStats({
      hard_loads: [nulls(perfCard("lcp", 9, { p75: 3840, change_pct: null as never }))],
      build_strip: nulls({
        current: { build_id: "b-a91cdead", web_version: "1.0.0" },
        previous: null,
        lcp_change_pct: null,
        inp_change_pct: null,
        js_change_pct: null,
      }),
      trend: nulls([
        {
          metric: "lcp",
          days: [
            { count: 0, p75: null },
            { count: 5, p75: 3800 },
          ],
        },
      ]),
    }),
  )
  const card = await screen.findByTestId("perf-card-lcp")
  expect(card.textContent).not.toContain("%")
  expect(card.textContent).toContain("—")
  const strip = screen.getByTestId("perf-build-strip").textContent ?? ""
  expect(strip).toContain("no earlier build in range")
  expect(strip).not.toContain("%")
  expect(screen.getAllByTestId("trend-point").length).toBe(1)
})

test("the trend picker goes back to LCP on a new render", async () => {
  renderStats(async () => trendStats())
  await screen.findByRole("img", { name: "daily p75 LCP" })
  fireEvent.click(screen.getByRole("button", { name: "CLS" }))
  expect(screen.getByRole("img", { name: "daily p75 CLS" })).toBeTruthy()
  cleanup()
  renderStats(async () => trendStats())
  expect(await screen.findByRole("img", { name: "daily p75 LCP" })).toBeTruthy()
})

test("the poor-INP block dims with not enough below 20 poor samples", async () => {
  renderStats(async () =>
    buildStats({ poor_inp: { count: 6, top_actions: [], processing_p75: 100 } }),
  )
  await screen.findByTestId("perf-build-strip")
  fireEvent.click(screen.getByRole("button", { name: /Why slow\? Diagnostics/ }))
  const poor = screen.getByTestId("perf-poor-inp")
  expect(poor.dataset.low).toBe("true")
  expect(poor.textContent).toContain("not enough")
  expect(poor.textContent).not.toContain("Processing")
})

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
      limit_burn: {
        claude_weekly: burnDays,
        codex_weekly: burnDays,
        claude_5h: burnDays,
        codex_5h: burnDays,
      },
      grilling: { words: full, questions: full },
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

const SERIES_COLORS: [string, Record<string, string>][] = [
  ["Tickets merged", { tickets: "blue" }],
  ["Epics merged", { epics: "blue" }],
  ["Designs completed", { designs: "blue" }],
  ["Words read", { count: "blue" }],
  ["Questions asked", { count: "blue" }],
  ["Lines of code", { added: "blue", removed: "purple" }],
  ["Follow-ups", { created: "blue", finished: "green" }],
  ["Forked tickets", { "code-review": "pink", verify: "cyan", other: "gray" }],
  ["Claude weekly burn", { burn: "blue" }],
  ["Claude 5-hour burn", { burn: "blue" }],
  ["Codex weekly burn", { burn: "purple" }],
  ["Codex 5-hour burn", { burn: "purple" }],
  ["Tokens", groupColors],
  ["Spend (est.)", groupColors],
  ["Pauses", { r1: "blue", r2: "purple", r3: "pink", r4: "cyan", r5: "light-gray", other: "gray" }],
  ["Run events", eventColors],
  ["Pause endings", endingColors],
  ["Breaks and unlocks", { breaks: "green", "break-unlocks": "amber", "bedtime-unlocks": "red" }],
]

test.each(SERIES_COLORS)("%s draws its series in their chart colors", async (title, colors) => {
  renderStats(async () => colorStats())
  expect(await barColors(title)).toEqual(colors)
  if (Object.keys(colors).length > 1) {
    const swatches = (await legendOf(title)).map(([, color]) => color)
    expect([...swatches].sort()).toEqual(Object.values(colors).sort())
  }
})

test("Waiting for design draws its line and points in blue", async () => {
  renderStats(async () => colorStats())
  const card = await cardEl("Waiting for design")
  expect(chartColor(card.querySelector("[data-segment]")?.getAttribute("stroke"))).toBe("blue")
  expect(chartColor(card.querySelector("[data-point]")?.getAttribute("fill"))).toBe("blue")
})

test("green, amber and red bars appear only on cards that judge good or bad", async () => {
  renderStats(async () => colorStats())
  const judged = ["Follow-ups", "Pause endings", "Launch time", "Breaks and unlocks"]
  const judging = new Set<Element>()
  for (const title of judged) judging.add(await cardEl(title))
  const loud = [...document.querySelectorAll("[data-bar], [data-point]")].filter((mark) =>
    ["green", "amber", "red"].includes(chartColor(mark.getAttribute("fill")) ?? ""),
  )
  expect(loud.length).toBeGreaterThan(0)
  expect(loud.filter((m) => !judging.has(m.closest("[data-tone]")!))).toEqual([])
})

test("a run event type keeps its color when other types are absent", async () => {
  const friction: StatsFriction = {
    pause_reasons: [],
    pauses_by_reason: [{}, {}, {}],
    run_events: [ones(["paused-rate-limit"]), {}, {}],
    pause_endings: [{}, {}, {}],
  }
  renderStats(async () => statsOf({}, { friction }))
  expect(await barColors("Run events")).toEqual({ "paused-rate-limit": "light-gray" })
})

test("Pause endings lists Web, gx, TUI, CLI, Unknown and stacks Web on the baseline", async () => {
  renderStats(async () => colorStats())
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
  renderStats(async () => colorStats())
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

test.each([
  ["with coming days", ["2026-10-24", "2026-10-25"], 5],
  ["from an old cached copy", undefined, 3],
])("a range-14 payload %s draws its places", async (_, coming_days, places) => {
  renderStats(async () => ({ ...statsOf(), range: 14, coming_days }))
  for (const title of ["Tickets merged", "Waiting for design"]) {
    const card = await cardEl(title)
    expect(card.querySelectorAll("[data-slot]")).toHaveLength(places)
    expect(card.querySelectorAll("[data-day-label]")).toHaveLength(places)
    expect(card.querySelectorAll("[data-week-band]")).toHaveLength(1)
    // The last data day, not a coming one.
    expect(card.querySelector("[data-today]")!.textContent).toBe("23")
  }
})

const CHART_TITLES = [
  "Tickets merged",
  "Epics merged",
  "Designs completed",
  "Lines of code",
  "Follow-ups",
  "Forked tickets",
  "Waiting for design",
  "Claude weekly burn",
  "Codex weekly burn",
  "Claude 5-hour burn",
  "Codex 5-hour burn",
  "Tokens",
  "Spend (est.)",
  "Words read",
  "Questions asked",
  "Pauses",
  "Run events",
  "Pause endings",
  "Launch time",
  "Breaks and unlocks",
]

const pinsIn = (name: string) =>
  within(screen.getByRole("region", { name }))
    .queryAllByRole("button", { name: /^(Pin|Unpin) / })
    .map((b) => b.getAttribute("aria-label"))
const button = (name: string) => screen.getByRole("button", { name })
const press = (name: string) => fireEvent.click(button(name))
const queryRegion = (name: string) => screen.queryByRole("region", { name })

async function renderPinned(
  ids: string[] = [],
  opts: { statsPins?: FetchStatsPins; postStatsPin?: PostStatsPin } = {},
) {
  renderStats(async () => statsOf(), "/stats", undefined, { statsPins: pinsOf(...ids), ...opts })
  await screen.findByText("Tickets merged")
}

test("with no pins every chart card has a pin button and there is no Pinned section", async () => {
  await renderPinned()
  const names = screen
    .getAllByRole("button", { name: /^(Pin|Unpin) / })
    .map((b) => b.getAttribute("aria-label"))
  expect(names.sort()).toEqual(CHART_TITLES.map((t) => `Pin ${t}`).sort())
  expect(queryRegion("Pinned")).toBeNull()
  expect(button("Pin Tickets merged").getAttribute("aria-pressed")).toBe("false")
})

test("pinned charts are drawn once, in pin order, in a first Pinned section", async () => {
  await renderPinned(["tokens", "no-such-card", "epics-merged"])
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens", "Unpin Epics merged"])
  expect(screen.getAllByText("Tokens")).toHaveLength(1)
  expect(screen.getAllByText("Epics merged")).toHaveLength(1)
  const first = screen.getAllByRole("region").find((r) => r.getAttribute("aria-labelledby"))
  expect(first!.getAttribute("aria-labelledby")).toBe("stats-pinned")
})

test("the Pinned heading and the moved cards carry their mock parts", async () => {
  renderStats(async () => statsOf({}, { range: 14 }), "/stats?range=14", undefined, {
    statsPins: pinsOf("tickets-merged", "pause-endings"),
  })
  const part = (name: string) => document.querySelector(`[data-mock-part="${name}"]`)
  const pinned = await screen.findByRole("region", { name: "Pinned" })
  const heading = within(pinned).getByRole("heading", { level: 2, name: "Pinned" })
  expect(part("heading-pinned")).toBe(heading.parentElement)
  for (const [name, title] of [
    ["tickets-merged", "Tickets merged"],
    ["pause-endings", "Pause endings"],
  ]) {
    const card = await cardEl(title!)
    expect(pinned.contains(card), name).toBe(true)
    expect(part(name!), name).toBe(card)
  }
})

test("only unknown pinned ids give no Pinned section", async () => {
  await renderPinned(["no-such-card"])
  expect(button("Pin Tickets merged")).toBeTruthy()
  expect(queryRegion("Pinned")).toBeNull()
})

test("a click moves the card before the write ends, and unpinning restores its place", async () => {
  const post = vi.fn<PostStatsPin>(never)
  await renderPinned([], { postStatsPin: post })
  const before = pinsIn("Throughput")
  press("Pin Epics merged")
  expect(pinsIn("Pinned")).toEqual(["Unpin Epics merged"])
  expect(pinsIn("Throughput")).not.toContain("Pin Epics merged")
  await act(async () => {})
  expect(post.mock.calls).toEqual([[{ id: "epics-merged", pinned: true }]])
  press("Unpin Epics merged")
  expect(queryRegion("Pinned")).toBeNull()
  expect(pinsIn("Throughput")).toEqual(before)
})

test("a burn card pins like the others", async () => {
  const post = vi.fn<PostStatsPin>(async () => {})
  await renderPinned([], { postStatsPin: post })
  press("Pin Codex 5-hour burn")
  expect(pinsIn("Pinned")).toEqual(["Unpin Codex 5-hour burn"])
  expect(pinsIn("Cost and effort")).not.toContain("Pin Codex 5-hour burn")
  await act(async () => {})
  expect(post.mock.calls).toEqual([[{ id: "codex-5h-burn", pinned: true }]])
})

test("an emptied section loses its heading, but Launch keeps the step medians", async () => {
  await renderPinned()
  press("Pin Breaks and unlocks")
  expect(queryRegion("Mental health")).toBeNull()
  press("Pin Launch time")
  expect(
    within(screen.getByRole("region", { name: "Launch" })).getByText("Median per step"),
  ).toBeTruthy()
})

test("two quick pins on different cards both stick", async () => {
  await renderPinned([], { postStatsPin: never })
  press("Pin Tickets merged")
  press("Pin Tokens")
  expect(pinsIn("Pinned")).toEqual(["Unpin Tickets merged", "Unpin Tokens"])
})

test("two quick clicks on one card reach the server in click order", async () => {
  const finish: (() => void)[] = []
  const post = vi.fn<PostStatsPin>(() => new Promise<void>((resolve) => finish.push(resolve)))
  await renderPinned([], { postStatsPin: post })
  press("Pin Tokens")
  press("Unpin Tokens")
  await act(async () => {})
  expect(post.mock.calls).toEqual([[{ id: "tokens", pinned: true }]])
  await act(async () => finish[0]())
  expect(post.mock.calls[1]).toEqual([{ id: "tokens", pinned: false }])
  expect(queryRegion("Pinned")).toBeNull()
})

test.each([
  ["the read after it answers", async () => ({ ids: ["tokens"] })],
  [
    "the read after it fails",
    async () => {
      throw new Error("down")
    },
  ],
])("a saved pin stays when %s", async (_, second) => {
  const statsPins = vi.fn<FetchStatsPins>(second).mockImplementationOnce(pinsOf())
  await renderPinned([], { statsPins })
  press("Pin Tokens")
  await waitFor(() => expect(statsPins).toHaveBeenCalledTimes(2))
  await act(async () => {})
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a read after the save wins over the local choice", async () => {
  // Another device unpinned it again before this read.
  await renderPinned()
  press("Pin Tokens")
  await waitFor(() => expect(queryRegion("Pinned")).toBeNull())
})

test("focus follows the card's pin button through a pin and an unpin", async () => {
  await renderPinned([], { postStatsPin: never })
  button("Pin Tokens").focus()
  press("Pin Tokens")
  expect(document.activeElement).toBe(button("Unpin Tokens"))
  press("Unpin Tokens")
  expect(document.activeElement).toBe(button("Pin Tokens"))
})

test.each([
  ["stats", never, pinsOf()],
  ["pins", async () => statsOf(), never],
])("the spinner stays while %s are pending", async (_, stats, statsPins) => {
  renderStats(stats, "/stats", undefined, { statsPins })
  await screen.findByRole("status", { name: "Loading stats" })
  await act(async () => {})
  expect(screen.getByRole("status", { name: "Loading stats" })).toBeTruthy()
  expect(screen.queryByText("Tickets merged")).toBeNull()
})

test.each(["stats", "pins"])(
  "Retry after a failed first load of %s fetches it again",
  async (broken) => {
    let down = true
    const read = <T,>(name: string, answer: T) =>
      vi.fn(async () => {
        if (down && name === broken) throw new Error("down")
        return answer
      })
    const stats = read("stats", statsOf())
    const statsPins = read("pins", { ids: [] })
    renderStats(stats, "/stats", undefined, { statsPins })
    const retry = await screen.findByRole("button", { name: "Retry" })
    expect(screen.getByText("Could not load stats")).toBeTruthy()
    await act(async () => {})
    expect(statsPins).toHaveBeenCalled()
    const calls = [stats.mock.calls.length, statsPins.mock.calls.length]
    down = false
    fireEvent.click(retry)
    await screen.findByText("Tickets merged")
    expect([stats.mock.calls.length, statsPins.mock.calls.length]).toEqual(
      broken === "stats" ? [calls[0] + 1, calls[1]] : [calls[0], calls[1] + 1],
    )
  },
)

test("a reload repaints the pinned cards from the cache", async () => {
  await renderPinned(["tokens"])
  cleanup()
  renderStats(never, "/stats", undefined, { statsPins: never })
  expect(screen.queryByRole("status", { name: "Loading stats" })).toBeNull()
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("changing the range keeps the same cards pinned", async () => {
  await renderPinned(["tokens"])
  fireEvent.change(screen.getByLabelText("Range"), { target: { value: "90" } })
  await act(async () => {})
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

/** A pin write whose answers the test gives, one `writes` entry per sent request. */
function heldPosts() {
  const writes: ReturnType<typeof deferred<void>>[] = []
  const post = vi.fn<PostStatsPin>(() => {
    const write = deferred<void>()
    writes.push(write)
    return write.promise
  })
  const answer = async (i: number, error?: Error) => {
    // A write is sent a microtask after its click, or after the write before it.
    await act(async () => {})
    await act(async () => (error ? writes[i].reject(error) : writes[i].resolve()))
  }
  return { post, answer }
}

const focusWindow = () =>
  act(async () => {
    fireEvent(window, new Event("focus"))
  })

const UNREACHABLE = "Could not reach gx. Try again."

test("a window focus reads the pins again, not the stats", async () => {
  const stats = vi.fn(async () => statsOf())
  const statsPins = vi.fn<FetchStatsPins>(pinsOf("tokens")).mockImplementationOnce(pinsOf())
  renderStats(stats, "/stats", undefined, { statsPins })
  await screen.findByText("Tickets merged")
  await focusWindow()
  expect(statsPins).toHaveBeenCalledTimes(2)
  expect(stats).toHaveBeenCalledTimes(1)
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a connection event reads the pins again", async () => {
  const { conn, emit } = eventConn()
  const statsPins = vi.fn<FetchStatsPins>(pinsOf("tokens")).mockImplementationOnce(pinsOf())
  renderStats(async () => statsOf(), "/stats", conn, { statsPins })
  await screen.findByText("Tickets merged")
  vi.useFakeTimers()
  act(emit)
  await act(() => vi.advanceTimersByTimeAsync(REFETCH_DEBOUNCE_MS))
  expect(statsPins).toHaveBeenCalledTimes(2)
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("focus follows the card's pin button back when the save fails", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  button("Pin Tokens").focus()
  press("Pin Tokens")
  await answer(0, new Error("offline"))
  expect(queryRegion("Pinned")).toBeNull()
  expect(document.activeElement).toBe(button("Pin Tokens"))
})

test("a failed save does not take focus from another control", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  button("Pin Tokens").focus()
  press("Pin Tokens")
  screen.getByLabelText("Range").focus()
  await answer(0, new Error("offline"))
  expect(document.activeElement).toBe(screen.getByLabelText("Range"))
})

test("a rejected pin goes back and shows the server's message", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  const before = pinsIn("Throughput")
  press("Pin Epics merged")
  await answer(0, new WriteError("pins are read-only"))
  expect(queryRegion("Pinned")).toBeNull()
  expect(pinsIn("Throughput")).toEqual(before)
  expect(await screen.findByText("pins are read-only")).toBeTruthy()
})

test("a rejected unpin goes back to its old position", async () => {
  const { post, answer } = heldPosts()
  await renderPinned(["tokens", "epics-merged"], { postStatsPin: post })
  press("Unpin Tokens")
  expect(pinsIn("Pinned")).toEqual(["Unpin Epics merged"])
  await answer(0, new Error("offline"))
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens", "Unpin Epics merged"])
  expect(await screen.findByText(UNREACHABLE)).toBeTruthy()
})

test("a failed save undoes only its own card, and the next write waits for it", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  press("Pin Tickets merged")
  press("Pin Tokens")
  await act(async () => {})
  expect(post.mock.calls).toEqual([[{ id: "tickets-merged", pinned: true }]])
  await answer(0, new Error("offline"))
  expect(post.mock.calls[1]).toEqual([{ id: "tokens", pinned: true }])
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a newer click on the same card wins over an older save that fails", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  press("Pin Tokens")
  press("Unpin Tokens")
  await answer(0, new Error("offline"))
  expect(queryRegion("Pinned")).toBeNull()
  expect(post.mock.calls[1]).toEqual([{ id: "tokens", pinned: false }])
  await answer(1)
  expect(queryRegion("Pinned")).toBeNull()
})

test("a rejected unpin after a saved pin leaves the card pinned", async () => {
  let server: string[] = []
  const { post, answer } = heldPosts()
  await renderPinned([], {
    statsPins: async () => ({ ids: server }),
    postStatsPin: post,
  })
  press("Pin Tokens")
  await act(async () => {})
  server = ["tokens"]
  await answer(0)
  press("Unpin Tokens")
  await answer(1, new Error("offline"))
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a read during a save keeps the card moved, and a failure then shows that read", async () => {
  const { post, answer } = heldPosts()
  // Another device pinned Tokens; this click's save is not in the answer.
  const statsPins = vi.fn<FetchStatsPins>(pinsOf("tokens")).mockImplementationOnce(pinsOf())
  await renderPinned([], { statsPins, postStatsPin: post })
  press("Pin Epics merged")
  await focusWindow()
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens", "Unpin Epics merged"])
  await answer(0, new Error("offline"))
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a read from before the save that answers late does not undo it", async () => {
  const { post, answer } = heldPosts()
  const late = deferred<{ ids: string[] }>()
  const statsPins = vi
    .fn<FetchStatsPins>(never)
    .mockImplementationOnce(pinsOf())
    .mockImplementationOnce(() => late.promise)
  await renderPinned([], { statsPins, postStatsPin: post })
  press("Pin Tokens")
  await focusWindow()
  await answer(0)
  await act(async () => late.resolve({ ids: [] }))
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})
