import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { StatsFriction } from "../generated/server"
import { toaster } from "../ui/toaster"
import type { FetchStats, Stats } from "./stats"
import { amount, cardEl, eventConn, never, renderStats, statsOf } from "./StatsPage.testutil"

afterEach(() => {
  cleanup()
  toaster.remove()
  vi.useRealTimers()
})

const cardText = async (title: string) => {
  return (await cardEl(title)).textContent ?? ""
}

test("the page has a Stats heading whose subtitle names the project and range", async () => {
  renderStats(async () => statsOf(), "/stats/throughput?range=30&project=gx")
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

test("Claude spend comes before the burn cards, and only with spend data", async () => {
  const days = ["2026-10-21", "2026-10-22", "2026-10-23"].map((date) => ({
    date,
    amount: 5,
    no_data: false,
  }))
  renderStats(
    async () =>
      statsOf(
        {},
        { claude_spend: { has_samples: true, currency: "$", days, sum: 15, average: 5 } },
      ),
    "/stats/cost",
  )
  const spend = await cardEl("Claude spend")
  const burn = await cardEl("Claude weekly burn")
  expect(spend.compareDocumentPosition(burn) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(spend.getAttribute("data-mock-part")).toBe("spend-daily-card")
  cleanup()
  renderStats(async () => statsOf(), "/stats/cost")
  await cardEl("Claude weekly burn")
  expect(screen.queryByText("Claude spend")).toBeNull()
})

test.each([
  [14, "tickets-merged"],
  [30, "tickets-merged-30d"],
  [90, "tickets-merged-90d"],
])("on range %s the Tickets merged card carries the mock part %s", async (range, name) => {
  renderStats(async () => statsOf({}, { range }), `/stats/throughput?range=${range}`)
  const card = await cardEl("Tickets merged")
  expect(card.getAttribute("data-mock-part")).toBe(name)
})

test("with no pins, each part of the mock carries its name", async () => {
  const part = (name: string) => document.querySelector(`[data-mock-part="${name}"]`)
  // Each section is opened by its own path; its cards and heading carry the mock parts.
  const sections: {
    slug: string
    heading: [string, string]
    cards: Record<string, string>
  }[] = [
    {
      slug: "throughput",
      heading: ["heading-throughput", "Throughput"],
      cards: {
        "tickets-merged": "Tickets merged",
        "epics-merged": "Epics merged",
        "designs-completed": "Designs completed",
        "lines-of-code": "Lines of code",
        "follow-ups": "Follow-ups",
        "forked-tickets": "Forked tickets",
        "waiting-for-design": "Waiting for design",
      },
    },
    {
      slug: "cost",
      heading: ["heading-cost", "Cost and effort"],
      cards: {
        "claude-weekly-burn": "Claude weekly burn",
        "codex-weekly-burn": "Codex weekly burn",
        "claude-5-hour-burn": "Claude 5-hour burn",
        "codex-5-hour-burn": "Codex 5-hour burn",
        tokens: "Tokens",
        "spend-est": "Spend (est.)",
      },
    },
    {
      slug: "grilling",
      heading: ["heading-grilling", "Grilling"],
      cards: {
        "words-read": "Words read",
        "questions-asked": "Questions asked",
        "questions-per-epic": "Questions per epic",
      },
    },
    {
      slug: "friction",
      heading: ["heading-friction", "Friction"],
      cards: { pauses: "Pauses", "run-events": "Run events", "pause-endings": "Pause endings" },
    },
    {
      slug: "launch",
      heading: ["heading-launch", "Launch"],
      cards: { "launch-time": "Launch time" },
    },
    {
      slug: "mental-health",
      heading: ["heading-mental", "Mental health"],
      cards: { "breaks-and-unlocks": "Breaks and unlocks" },
    },
  ]
  for (const {
    slug,
    heading: [headingPart, headingTitle],
    cards,
  } of sections) {
    renderStats(async () => statsOf({}, { range: 14 }), `/stats/${slug}`)
    for (const [name, title] of Object.entries(cards)) {
      const card = await cardEl(title)
      expect(part(name), name).toBe(card)
    }
    const heading = screen.getByRole("heading", { level: 2, name: headingTitle })
    expect(part(headingPart), headingPart).toBe(heading.parentElement)
    expect(part(headingPart)?.children, headingPart).toHaveLength(1)

    expect(part("header")?.contains(screen.getByRole("heading", { level: 1 }))).toBe(true)
    expect(part("header")?.contains(screen.getByTestId("page-header-subtitle"))).toBe(true)
    expect(part("filters")).toBe(screen.getByLabelText("Project").parentElement)
    if (slug === "launch") expect(part("median-per-step")).toBe(screen.getByTestId("launch-steps"))
    cleanup()
    sessionStorage.clear()
  }
})

const seen = { claude: "observed", codex: "observed" }
const none = { claude: "unavailable", codex: "unavailable", no_bar: true }
const tsGroup = (group: string, tokens: number[], dollars: number[]) => ({
  group,
  tokens: tokens.map((v) => amount(v)),
  spend: dollars.map((v) => amount(v)),
  harness: [],
})

test("the Tokens and Spend cards read spend.db: no-bar days are marked and the card says partial", async () => {
  const tokens_spend = {
    days: [seen, none, seen],
    groups: [
      tsGroup("Design", [100, 0, 300], [1, 0, 2]),
      tsGroup("Queue", [1000, 0, 2000], [3, 0, 4.5]),
    ],
  }
  renderStats(async () => statsOf({}, { tokens_spend }), "/stats/cost")
  const tokens = await cardText("Tokens")
  expect(tokens).toContain("3.4K")
  expect(tokens).toContain("partial")
  expect((await cardEl("Tokens")).querySelectorAll("[data-nodata]")).toHaveLength(1)
  const spend = await cardText("Spend (est.)")
  expect(spend).toContain("$10.50")
  expect(spend).toContain("Design")
  expect(spend).toContain("Queue")
})

test("the Tokens and Spend cards have no undercount note, stamp or rebuilt text", async () => {
  renderStats(async () => statsOf(), "/stats/cost")
  for (const title of ["Tokens", "Spend (est.)"]) {
    const card = await cardEl(title)
    expect(within(card).queryByTestId("codex-undercount-note"), title).toBeNull()
    expect(card.textContent, title).not.toContain("undercount")
    expect(card.textContent, title).not.toContain("older days")
    expect(card.querySelector("a[href='#/stats/spend']"), title).toBeNull()
  }
})

test("with a project picked the Tokens and Spend cards show an Unassigned line, never a bar", async () => {
  const tokens_spend = {
    days: [seen, seen, seen],
    groups: [tsGroup("Queue", [10, 20, 30], [1, 2, 3]), tsGroup("Design", [1, 1, 1], [1, 1, 1])],
    unassigned: { tokens: 400, dollars: 7 },
  }
  renderStats(async () => statsOf({}, { tokens_spend }), "/stats/cost?project=gx")
  const tokens = await cardEl("Tokens")
  expect(tokens.textContent).toContain("Unassigned 400")
  fireEvent.mouseEnter(tokens.querySelector("[data-hit='0']") as Element)
  expect(within(tokens).getByRole("tooltip").textContent).toContain("Unassigned")
  expect(within(tokens).getByLabelText("Legend").textContent).toBe("QueueDesign")
})

test("with All projects the Tokens and Spend cards have no Unassigned line", async () => {
  const tokens_spend = {
    days: [seen, seen, seen],
    groups: [tsGroup("Queue", [10, 20, 30], [1, 2, 3])],
  }
  renderStats(async () => statsOf({}, { tokens_spend }), "/stats/cost")
  const tokens = await cardEl("Tokens")
  fireEvent.mouseEnter(tokens.querySelector("[data-hit='0']") as Element)
  expect(tokens.textContent).not.toContain("Unassigned")
})

test("the One-off and Judge spend cards keep drawing the old cost data", async () => {
  const quiet = [amount(0), amount(0), amount(0)]
  const cost = {
    groups: [
      {
        group: "One-off",
        tokens: quiet,
        spend: [amount(1), amount(2), amount(0)],
        harness: [
          { claude: { tokens: 10, dollars: 1 } },
          { claude: { tokens: 10, dollars: 2 } },
          {},
        ],
      },
      {
        group: "Judge",
        tokens: quiet,
        spend: [amount(0), amount(0), amount(4)],
        harness: [{}, {}, { claude: { tokens: 10, dollars: 4 } }],
      },
    ],
    sources: ["live", "live", "live"],
    partial: false,
  } as unknown as Stats["cost"]
  renderStats(
    async () => statsOf({}, { cost, tokens_spend: { days: [none, none, none], groups: [] } }),
    "/stats/cost",
  )
  expect(await cardText("One-off spend (est.)")).toContain("$3.00")
  expect(await cardText("Judge spend (est.)")).toContain("$4.00")
})

test("the header has no Spend button", async () => {
  renderStats(async () => statsOf())
  await screen.findByRole("heading", { level: 1, name: "Stats" })
  await cardEl("Tickets merged")
  expect(screen.queryByTestId("page-header-actions")).toBeNull()
  const header = document.querySelector<HTMLElement>('[data-mock-part="header"]')!
  expect(within(header).queryByRole("link", { name: "Spend" })).toBeNull()
})

test("Tokens and Spend cards with full coverage on every day are not partial", async () => {
  const tokens_spend = {
    days: [seen, seen, seen],
    groups: [tsGroup("Queue", [1, 1, 1], [1, 1, 1])],
  }
  renderStats(async () => statsOf({}, { tokens_spend }), "/stats/cost")
  expect(await cardText("Tokens")).not.toContain("partial")
})

test("the Tokens and Spend cards draw gap days lighter, name the harness and split Claude and Codex", async () => {
  const claudeCodex = { claude: { tokens: 700, dollars: 2 }, codex: { tokens: 300, dollars: 0 } }
  const tokens_spend = {
    days: [
      seen,
      { claude: "observed", codex: "partial", incomplete: ["codex"] },
      { claude: "unavailable", codex: "observed", incomplete: ["claude"] },
    ],
    groups: [{ ...tsGroup("Queue", [1000, 500, 200], [2, 1, 1]), harness: [claudeCodex, {}, {}] }],
  }
  renderStats(async () => statsOf({}, { tokens_spend }), "/stats/cost")
  expect(await cardText("Tokens")).toContain("partial")
  const card = await cardEl("Tokens")
  expect(card.querySelectorAll("[data-bar='0'][data-style='dim']")).toHaveLength(0)
  expect(card.querySelectorAll("[data-style='dim']").length).toBeGreaterThan(0)
  expect(card.querySelectorAll("[data-nodata]")).toHaveLength(0)
  fireEvent.mouseEnter(card.querySelector("[data-hit='0']") as Element)
  const tooltip = within(card).getByRole("tooltip")
  expect(within(tooltip).getByText("Queue: 1,000")).toBeTruthy()
  expect(within(tooltip).getByText("Total: 1,000")).toBeTruthy()
  expect(within(tooltip).getByText("Claude: 700")).toBeTruthy()
  expect(within(tooltip).getByText("Codex: 300")).toBeTruthy()
  fireEvent.mouseEnter(card.querySelector("[data-hit='1']") as Element)
  expect(within(card).getByRole("tooltip").textContent).toContain("may be incomplete: Codex")
  fireEvent.mouseEnter(card.querySelector("[data-hit='2']") as Element)
  expect(within(card).getByRole("tooltip").textContent).toContain("may be incomplete: Claude")
  const spend = await cardEl("Spend (est.)")
  fireEvent.mouseEnter(spend.querySelector("[data-hit='0']") as Element)
  expect(within(spend).getByRole("tooltip").textContent).toContain("Claude: $2.00")
})

// Replaces e2e flow 183: the legend follows the server's group order, and a quiet live day is a zero bar.
test("the Cost legend lists the groups in order and a quiet live day is a zero bar, not marked no-data", async () => {
  const tokens_spend = {
    days: [seen, seen],
    groups: [tsGroup("Design", [0, 5], [0, 5]), tsGroup("Queue", [900, 0], [900, 0])],
  }
  renderStats(async () => statsOf({}, { tokens_spend }), "/stats/cost")
  for (const title of ["Tokens", "Spend (est.)"]) {
    const card = await cardEl(title)
    expect(within(card).getByLabelText("Legend").textContent).toBe("QueueDesign")
  }
  const tokens = await cardEl("Tokens")
  expect(tokens.querySelectorAll("[data-nodata]")).toHaveLength(0)
  fireEvent.mouseEnter(tokens.querySelector("[data-hit='1']") as Element)
  const tip = within(tokens).getByRole("tooltip").textContent ?? ""
  expect(tip).toContain("Queue: 0")
  expect(tip).not.toContain("no data")
})

test.each([
  ["throughput", "stats-throughput", "Tickets merged"],
  ["cost", "stats-cost", "Tokens"],
  ["grilling", "stats-grilling", "Words read"],
  ["friction", "stats-friction", "Pauses"],
  ["launch", "stats-launch", "Launch time"],
  ["design", "stats-design", "Design"],
  ["web-performance", "stats-web-performance", "Web performance"],
  ["mental-health", "stats-mental-health", "Breaks and unlocks"],
])("/stats/%s draws only its own section", async (slug, id, text) => {
  renderStats(async () => statsOf(), `/stats/${slug}`)
  // The switcher also names each section, so the text can match more than once.
  await screen.findAllByText(text)
  // The toaster's own container is a region too; only the sections name themselves.
  const names = screen
    .getAllByRole("region")
    .map((r) => r.getAttribute("aria-labelledby"))
    .filter((n) => n !== null)
  expect(names).toEqual(slug === "throughput" ? [id, "stats-small-tasks"] : [id])
  if (slug === "grilling") expect(screen.getByText("Questions asked")).toBeTruthy()
})

test("the Mental health card totals Breaks and unlocks and splits unlocks in the legend", async () => {
  const mh = { break_starts: [2, 3, 1], break_unlocks: [1, 0, 1], bedtime_unlocks: [0, 2, 0] }
  renderStats(async () => statsOf({}, { mental_health: mh }), "/stats/mental-health")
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
  renderStats(async () => statsOf({}, { mental_health: mh }), "/stats/mental-health?project=gx")
  expect(await cardText("Breaks and unlocks")).toContain("3 Breaks · 0 unlocks")
})

test("the Grilling cards skip no-data days in the total and average and mark them", async () => {
  const grilling = {
    words: [amount(1000), amount(0, true), amount(2500)],
    questions: [amount(4), amount(0, true), amount(6)],
    epic_avg: [],
    epic_max: [],
  }
  renderStats(async () => statsOf({}, { grilling }), "/stats/grilling")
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

test("Questions per epic draws avg and max lines with gaps and headlines the range", async () => {
  const series = (a: number, b: number) => [amount(a), amount(b), amount(0, true)]
  const grilling = {
    words: [],
    questions: [],
    epic_avg: series(3, 4),
    epic_max: series(5, 8),
    range_epic_avg: 4.25,
    range_epic_max: 12,
  }
  renderStats(async () => statsOf({}, { grilling }), "/stats/grilling")
  expect(await cardText("Questions per epic")).toContain("avg 4.3 · max 12")
  const card = await cardEl("Questions per epic")
  expect(card.textContent).toContain("Max")
  for (const line of ["avg", "max"]) {
    const drawn = card.querySelector(`g[data-series='${line}']`)!
    expect(drawn.querySelectorAll("[data-point]")).toHaveLength(2)
    expect(drawn.querySelectorAll("[data-segment]")).toHaveLength(1)
  }
  expect(card.querySelectorAll("[data-nodata]")).toHaveLength(1)
})

test("money from $1,000 is compact in the headline and exact with cents in the popup", async () => {
  const tokens_spend = { days: [seen], groups: [tsGroup("Queue", [1], [1234.56])] }
  renderStats(async () => statsOf({}, { tokens_spend }), "/stats/cost")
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
  const fetchStats = async () => statsOf({}, { throughput, mental_health, friction })
  renderStats(fetchStats, "/stats/throughput")
  expect(await cardText("Lines of code")).toContain("+179.4K −31.2K")
  const followUps = await cardText("Follow-ups")
  expect(followUps).toContain("1.5K created · 1.2K finished")
  expect(followUps).toContain("500/day created · 400/day finished")
  expect(await cardText("Waiting for design")).toContain("999")
  cleanup()
  renderStats(fetchStats, "/stats/mental-health")
  const breaks = await cardText("Breaks and unlocks")
  expect(breaks).toContain("3K Breaks · 3K unlocks")
  expect(breaks).toContain("1K/day Breaks · 1K/day unlocks · 2K Break, 1K Bedtime")
  cleanup()
  renderStats(fetchStats, "/stats/friction")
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
  renderStats(async () => statsOf({}, { friction }), "/stats/friction")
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
  renderStats(async () => statsOf({}, { friction }), "/stats/friction")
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
  renderStats(async () => statsOf({}, { launch }), "/stats/launch")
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
  renderStats(async () => statsOf(), "/stats/launch")
  const card = await cardText("Launch time")
  expect(card).toContain("—")
  expect(card).not.toContain("0.0s")
  expect((await screen.findByTestId("launch-steps")).textContent).toContain("—")
})

test("the URL filters drive the fetch and the controls", async () => {
  const fetchStats = vi.fn<FetchStats>(async () => statsOf())
  renderStats(fetchStats, "/stats/throughput?range=90&project=gx")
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

// Opens the Web performance section.
const renderPerf = (fetchStats: FetchStats, path = "/stats/web-performance") =>
  renderStats(fetchStats, path)

test("the Web performance cards show value, pill, the server's change and the definition", async () => {
  renderPerf(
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
    "/stats/web-performance?range=30",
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
  renderPerf(async () => perfStats({ hard_loads: [perfCard("lcp", 1412, { p75: 2310 })] }))
  expect((await screen.findByTestId("perf-card-lcp")).textContent).toContain("1.4K samples")
})

test("a card's has_threshold flag decides whether it says there is no standard threshold", async () => {
  renderPerf(async () =>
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

  renderPerf(fetchStats, "/stats/web-performance")
  const unfiltered = await sectionText()
  cleanup()
  sessionStorage.clear()

  renderPerf(fetchStats, "/stats/web-performance?project=gx")
  expect(await sectionText()).toBe(unfiltered)
  expect(unfiltered).toContain("2.31 s")
  expect(fetchStats).toHaveBeenLastCalledWith({ range: 14, project: "gx", includeDev: false })
  expect(screen.getByText(/All projects, ignores the project filter/)).toBeTruthy()
  cleanup()
  sessionStorage.clear()

  // The project does narrow the other sections.
  renderStats(fetchStats, "/stats/throughput")
  expect(await cardText("Tickets merged")).toContain("6")
  cleanup()
  sessionStorage.clear()
  renderStats(fetchStats, "/stats/throughput?project=gx")
  expect(await cardText("Tickets merged")).toContain("27")
})

test("the Route changes tab shows its cards and round-trips through the URL", async () => {
  const router = renderPerf(async () =>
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
  const router = renderStats(fetchStats, "/stats/web-performance")
  const toggle = (await screen.findByLabelText("Include dev")) as HTMLInputElement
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
  renderStats(fetchStats, "/stats/web-performance")
  const toggle = (await screen.findByLabelText("Include dev")) as HTMLInputElement
  fireEvent.click(toggle)
  await waitFor(() => expect(fetchStats).toHaveBeenCalledTimes(2))
  expect(toggle.isConnected).toBe(true)
  expect(screen.queryByRole("status", { name: "Loading stats" })).toBeNull()
  const body = toggle.closest("[aria-busy]")
  expect(body?.getAttribute("aria-busy")).toBe("true")
  release(perfStats())
  await waitFor(() => expect(body?.getAttribute("aria-busy")).toBe("false"))
  expect(screen.getByLabelText("Include dev")).toBe(toggle)
})

test("a range or project change keeps the previous cards while the new fetch loads", async () => {
  const { fetchStats, release } = heldSecondFetch()
  const router = renderStats(fetchStats)
  await screen.findByText("Tickets merged")
  await router.navigate("/stats/throughput?range=30&project=gx")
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
  await router.navigate("/stats/throughput?range=30")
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
  renderPerf(async () => perfStats({ dev_hidden: true }))
  const empty = (await screen.findByTestId("perf-empty")).textContent ?? ""
  expect(empty).toContain("No web performance samples in this range.")
  expect(empty).toContain("Dev samples are hidden.")
  expect(screen.getByLabelText("Include dev")).toBeTruthy()
})

test("the empty state leaves out the dev line when no dev samples are hidden", async () => {
  renderPerf(async () => perfStats())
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
  renderPerf(async () => trendStats())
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
  renderPerf(async () => ({ ...s, coming_days: ["2026-11-15", "2026-11-16"] }))
  const svg = await screen.findByRole("img", { name: "daily p75 LCP" })
  const labels = [...svg.querySelectorAll("text")].map((t) => t.textContent)
  expect(labels.slice(-2)).toEqual(["Nov 12", "Nov 14"])
  expect(svg.querySelectorAll("[data-testid=trend-point]").length).toBe(2)
})

test.each([
  ["/stats/web-performance", "vs previous 2 weeks"],
  ["/stats/web-performance?range=30", "vs previous 30d"],
  ["/stats/web-performance?range=90", "vs previous 90d"],
])("a Web performance change on %s reads %s", async (url, text) => {
  renderPerf(
    async () => perfStats({ hard_loads: [perfCard("lcp", 30, { p75: 2000, change_pct: -7 })] }),
    url,
  )
  const lcp = await screen.findByTestId("perf-card-lcp")
  expect(lcp.textContent).toContain(`-7% ${text}`)
})

test("the trend picker shows one metric with its own unit and is not in the URL", async () => {
  const router = renderPerf(async () => trendStats())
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
  renderPerf(async () => trendStats())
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
  renderPerf(async () => ({ ...s, web_performance: { ...s.web_performance, slowest_routes: [] } }))
  const box = await screen.findByTestId("slowest-routes")
  expect(box.querySelector("table")).toBeNull()
  expect(box.textContent).toContain("—")
})

test("an old 7-day link opens the two-week view", async () => {
  const fetchStats = vi.fn<FetchStats>(async () => statsOf())
  renderStats(fetchStats, "/stats/throughput?range=7")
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
  renderStats(() => new Promise<Stats>(() => {}), "/stats/throughput", undefined, {
    statsPins: never,
  })
  expect(screen.queryByRole("status", { name: "Loading stats" })).toBeNull()
  expect(screen.getByText("Tickets merged")).toBeTruthy()
})

test("server events trigger one refetch, once the 5 minute limit has passed", async () => {
  vi.useFakeTimers()
  const { conn, emit } = eventConn()
  const fetchStats = vi.fn<FetchStats>(async () => statsOf())
  renderStats(fetchStats, "/stats/throughput", conn)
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
  renderPerf(async () => buildStats())
  const strip = (await screen.findByTestId("perf-build-strip")).textContent ?? ""
  expect(strip).toContain("Current build0.14.2 · a91c")
  expect(strip).toContain("Compared with0.14.1 · 5be0")
  expect(strip).toContain("LCP p75 -12% · INP — · JS transfer -31%")
})

test("with no previous build the strip shows only the current build", async () => {
  renderPerf(async () =>
    buildStats({ build_strip: { current: { build_id: "b-a91cdead", web_version: "0.14.2" } } }),
  )
  const strip = (await screen.findByTestId("perf-build-strip")).textContent ?? ""
  expect(strip).toContain("0.14.2 · a91c")
  expect(strip).toContain("no earlier build in range")
  expect(strip).not.toContain("Compared with")
  expect(strip).not.toContain("%")
})

test("Why slow? is collapsed, then shows rows that dim under 20 samples and dash per the rule", async () => {
  renderPerf(async () =>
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
  renderPerf(async () =>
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
  renderPerf(async () => trendStats())
  await screen.findByRole("img", { name: "daily p75 LCP" })
  fireEvent.click(screen.getByRole("button", { name: "CLS" }))
  expect(screen.getByRole("img", { name: "daily p75 CLS" })).toBeTruthy()
  cleanup()
  renderPerf(async () => trendStats())
  expect(await screen.findByRole("img", { name: "daily p75 LCP" })).toBeTruthy()
})

test("the poor-INP block dims with not enough below 20 poor samples", async () => {
  renderPerf(async () =>
    buildStats({ poor_inp: { count: 6, top_actions: [], processing_p75: 100 } }),
  )
  await screen.findByTestId("perf-build-strip")
  fireEvent.click(screen.getByRole("button", { name: /Why slow\? Diagnostics/ }))
  const poor = screen.getByTestId("perf-poor-inp")
  expect(poor.dataset.low).toBe("true")
  expect(poor.textContent).toContain("not enough")
  expect(poor.textContent).not.toContain("Processing")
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

const LABELS = [
  "Spend",
  "Throughput",
  "Cost and effort",
  "Grilling",
  "Friction",
  "Launch",
  "Checks",
  "Design",
  "Web performance",
  "Mental health",
]

test("/stats opens Throughput", async () => {
  const router = renderStats(async () => statsOf(), "/stats")
  expect(await screen.findByText("Tickets merged")).toBeTruthy()
  expect(router.state.location.pathname).toBe("/stats/throughput")
})

test("an unknown slug is replaced by Throughput, so Back does not return to it", async () => {
  const router = renderStats(async () => statsOf(), "/stats/cost")
  await screen.findByText("Tokens")
  await act(async () => {
    await router.navigate("/stats/nope")
  })
  await screen.findByText("Tickets merged")
  expect(router.state.location.pathname).toBe("/stats/throughput")
  await act(async () => {
    await router.navigate(-1)
  })
  expect(router.state.location.pathname).toBe("/stats/cost")
})

test("the sidebar lists the ten sections and marks the current one", async () => {
  renderStats(async () => statsOf(), "/stats/friction")
  const nav = await screen.findByRole("navigation", { name: "Sections" })
  const links = within(nav).getAllByRole("link")
  expect(links.map((l) => l.textContent)).toEqual(LABELS)
  const current = links.filter((l) => l.getAttribute("aria-current") === "page")
  expect(current.map((l) => l.textContent)).toEqual(["Friction"])
})

test("on a phone the switcher is a Section dropdown with the same ten entries", async () => {
  const original = window.matchMedia
  window.matchMedia = ((query: string) => ({
    matches: false,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  })) as unknown as typeof window.matchMedia
  try {
    const router = renderStats(async () => statsOf(), "/stats/friction")
    const select = (await screen.findByLabelText("Section")) as HTMLSelectElement
    expect(select.value).toBe("friction")
    expect([...select.options].map((o) => o.textContent)).toEqual(LABELS)
    expect(screen.queryByRole("navigation", { name: "Sections" })).toBeNull()
    fireEvent.change(select, { target: { value: "launch" } })
    await waitFor(() => expect(router.state.location.pathname).toBe("/stats/launch"))
  } finally {
    window.matchMedia = original
  }
})

test("a section change carries project and range and drops dev, perf and group", async () => {
  const router = renderStats(
    async () => statsOf(),
    "/stats/web-performance?project=gx&range=30&dev=1&perf=route&group=x",
  )
  const nav = await screen.findByRole("navigation", { name: "Sections" })
  fireEvent.click(within(nav).getByRole("link", { name: "Cost and effort" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/stats/cost"))
  expect(router.state.location.search).toBe("?project=gx&range=30")
  fireEvent.click(within(nav).getByRole("link", { name: "Spend" }))
  await waitFor(() => expect(router.state.location.pathname).toBe("/stats/spend"))
  expect(router.state.location.search).toBe("")
})

test("a Throughput to Cost to Friction walk fetches once", async () => {
  const fetchStats = vi.fn<FetchStats>(async () => statsOf())
  renderStats(fetchStats)
  const nav = await screen.findByRole("navigation", { name: "Sections" })
  await screen.findByText("Tickets merged")
  fireEvent.click(within(nav).getByRole("link", { name: "Cost and effort" }))
  await screen.findByText("Tokens")
  fireEvent.click(within(nav).getByRole("link", { name: "Friction" }))
  await screen.findByText("Pauses")
  expect(fetchStats).toHaveBeenCalledTimes(1)
})

test("Spend shows no Project select and no back link", async () => {
  const fetchStats = vi.fn<FetchStats>(async () => statsOf())
  renderStats(fetchStats, "/stats/spend")
  await screen.findByRole("heading", { level: 1, name: "Spend" })
  expect(screen.queryByLabelText("Project")).toBeNull()
  expect(screen.queryByRole("link", { name: "← Stats" })).toBeNull()
  expect(fetchStats).not.toHaveBeenCalled()
})
