import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { Line, SessionCost, SessionCostGroup, Window } from "../generated/server"
import { limitLine } from "./SpendPage"
import type { FetchSpend, Spend } from "./spend"
import { byContent, gatewayWindow, renderSpend, spendOf, spendWindow } from "./spend.testutil"

afterEach(() => {
  cleanup()
  sessionStorage.clear()
})

const win = (harness: string, bar_minutes: number, over: Partial<Window> = {}): Window =>
  spendWindow({ harness, limit_id: `${harness}-${bar_minutes}`, bar_minutes, ...over })

const three = [win("Claude", 15), win("Claude", 60), win("Codex", 60)]
const noCodex5h: Line = {
  harness: "codex",
  text: "Codex has no 5-hour limit on this account, so only the weekly window shows.",
}

test("a cost jump's path opens the Spend section with no filter and no range", async () => {
  const fetchSpend = vi.fn<FetchSpend>(async () => spendOf(three))
  const { router } = renderSpend(fetchSpend, "desktop", "/stats/spend?jump=claude:Evolve")
  await screen.findByText("Claude · 5-hour window")
  expect(router.state.location.search).toBe("?jump=claude:Evolve")
  expect(screen.getAllByRole("button", { name: /^All/ }).length).toBeGreaterThan(0)
  expect(screen.queryByText(/custom range/)).toBeNull()
})

const bothCosts = () =>
  spendOf(three, {
    cost_per_session: [
      costOf("Claude", [costGroup("Evolve", [[0, 1, 1]])]),
      costOf("Codex", [costGroup("Verify", [[0, 1, 1]])]),
    ],
  })

/** jsdom has no `scrollIntoView`. The result lists the harness cards scrolled to, in order. */
function watchScrolls() {
  const scroll = vi.fn()
  Element.prototype.scrollIntoView = scroll
  return () =>
    (scroll.mock.contexts as Element[]).map((el) =>
      el.querySelector('[data-mock-part$="-cost-per-session"]')?.getAttribute("data-mock-part"),
    )
}

test.each([
  ["claude", "Evolve"],
  ["codex", "Verify"],
])("a %s warning's path scrolls to its cost card once the data loads", async (key, group) => {
  const scrolled = watchScrolls()
  let release: (s: Spend) => void = () => {}
  const fetchSpend = vi.fn<FetchSpend>(() => new Promise<Spend>((res) => (release = res)))
  renderSpend(fetchSpend, "desktop", `/stats/spend?jump=${key}:${group}`)
  await waitFor(() => expect(fetchSpend).toHaveBeenCalled())
  expect(scrolled()).toEqual([])
  const focused = document.activeElement
  act(() => release(bothCosts()))
  await waitFor(() => expect(scrolled()).toEqual([`${key}-cost-per-session`]))
  expect(document.activeElement).toBe(focused)
})

test("a warning's path waits for the read behind cached numbers", async () => {
  renderSpend(async () => bothCosts())
  await screen.findByText("Claude · average cost per session")
  cleanup()
  const scrolled = watchScrolls()
  let release: (s: Spend) => void = () => {}
  renderSpend(
    () => new Promise<Spend>((res) => (release = res)),
    "desktop",
    "/stats/spend?jump=claude:Evolve",
  )
  await screen.findByText("Claude · average cost per session")
  expect(scrolled()).toEqual([])
  act(() => release(bothCosts()))
  await waitFor(() => expect(scrolled()).toEqual(["claude-cost-per-session"]))
})

test("a warning's path scrolls when Retry loads after a failed first load", async () => {
  const scrolled = watchScrolls()
  const fetchSpend = vi
    .fn<FetchSpend>()
    .mockRejectedValueOnce(new Error("offline"))
    .mockResolvedValue(bothCosts())
  renderSpend(fetchSpend, "desktop", "/stats/spend?jump=codex:Verify")
  const retry = await screen.findByRole("button", { name: "Retry" })
  expect(scrolled()).toEqual([])
  fireEvent.click(retry)
  await waitFor(() => expect(scrolled()).toEqual(["codex-cost-per-session"]))
})

test("each open scrolls again; a refetch and a control change do not", async () => {
  const scrolled = watchScrolls()
  const fetchSpend = vi.fn<FetchSpend>(async () => bothCosts())
  const { router, emit } = renderSpend(fetchSpend)
  await screen.findByText("Claude · average cost per session")
  const open = (path: string) => act(() => router.navigate(path))
  await open("/stats/spend?jump=gemini:Evolve")
  expect(scrolled()).toEqual([])

  await open("/stats/spend?jump=claude:Evolve")
  await waitFor(() => expect(scrolled()).toHaveLength(1))
  await open("/stats/spend?jump=claude:Evolve")
  await waitFor(() => expect(scrolled()).toHaveLength(2))
  await open("/stats/spend?jump=codex:Verify")
  await waitFor(() => expect(scrolled()).toHaveLength(3))
  expect(scrolled()).toEqual([
    "claude-cost-per-session",
    "claude-cost-per-session",
    "codex-cost-per-session",
  ])

  const reads = fetchSpend.mock.calls.length
  vi.useFakeTimers({ toFake: ["Date"], now: Date.now() + 6 * 60_000 })
  emit()
  vi.useRealTimers()
  await waitFor(() => expect(fetchSpend.mock.calls.length).toBeGreaterThan(reads))

  fireEvent.click(screen.getByRole("button", { name: /^Agent group/ }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Step" }))
  await waitFor(() => expect(router.state.location.search).toBe("?split=step"))
  await screen.findByText("Claude · average cost per session")
  expect(scrolled()).toHaveLength(3)
})

test("three windows show titles, bar sizes, totals and the limit line", async () => {
  renderSpend(async () => spendOf(three, { lines: [noCodex5h] }))
  await screen.findByText("Claude · 5-hour window")
  expect(screen.getByText("Claude · weekly window")).toBeTruthy()
  expect(screen.getByText("Codex · weekly window")).toBeTruthy()
  expect(screen.getAllByText(/15-minute bars/)).toHaveLength(1)
  expect(screen.getAllByText(/Hourly bars/)).toHaveLength(2)
  expect(screen.getAllByText("estimated spend in this window")).toHaveLength(3)
  expect(screen.getAllByText("$12.50")).toHaveLength(3)
  expect(
    screen.getAllByText(/^Limit at 40% · resets in .* · \$0\.31 per limit point$/),
  ).toHaveLength(3)
})

const subtitles = {
  phone: "Estimated dollars · all projects · times on your local clock",
  desktop: "Estimated dollars · all projects · times on your local clock",
}

test("the phone gets a shorter subtitle and both keep the cards in order", async () => {
  for (const device of ["phone", "desktop"] as const) {
    cleanup()
    renderSpend(async () => spendOf(three), device)
    await screen.findByText("Claude · 5-hour window")
    expect(screen.getByText(subtitles[device])).toBeTruthy()
    const titles = screen.getAllByText(/ · (5-hour|weekly) window$/).map((e) => e.textContent)
    expect(titles).toEqual([
      "Claude · 5-hour window",
      "Claude · weekly window",
      "Codex · weekly window",
    ])
    const [picker] = screen.getAllByRole("button", { name: /^All/ })
    expect(picker.closest('[data-mock-part="group-filter"]')?.textContent).toContain("Agent group")
  }
})

test("the phone limit line is the short one", async () => {
  const w = win("Claude", 60)
  expect(limitLine(w, Date.now(), true, true)).toMatch(/\$0\.31 per point$/)
  renderSpend(async () => spendOf([w]), "phone")
  await screen.findByText(/^Limit at 40% · resets in .* · \$0\.31 per point$/)
})

test("a Codex weekly-only response prints the no 5-hour line and no 5-hour card", async () => {
  renderSpend(async () => spendOf(three, { lines: [noCodex5h] }))
  await screen.findByText(noCodex5h.text)
  expect(screen.queryByText("Codex · 5-hour window")).toBeNull()
})

test("a Codex 5-hour window gives its card and no such line", async () => {
  renderSpend(async () => spendOf([...three, win("Codex", 15)]))
  await screen.findByText("Codex · 5-hour window")
  expect(screen.queryByText(/no 5-hour limit/)).toBeNull()
})

test("an empty harness shows its line and no card", async () => {
  renderSpend(async () =>
    spendOf([win("Claude", 15)], {
      lines: [{ harness: "codex", text: "No limit readings yet for Codex." }],
    }),
  )
  await screen.findByText("No limit readings yet for Codex.")
  expect(screen.queryByText(/^Codex ·/)).toBeNull()
})

test("a line files under its own harness even when its text names another harness", async () => {
  const text = "No limit readings yet for Codex, unlike Claude."
  renderSpend(async () => spendOf([], { lines: [{ harness: "codex", text }] }))
  const line = await screen.findByText(text)
  expect(within(screen.getByRole("region", { name: "Codex" })).queryByText(text)).toBe(line)
  expect(within(screen.getByRole("region", { name: "Claude" })).queryByText(text)).toBeNull()
})

test("windows and lines file by the harness key, whatever the display name", async () => {
  renderSpend(async () =>
    spendOf([win("Anthropic", 15, { harness_key: "claude" })], {
      lines: [
        { harness: "claude", text: "A Claude line." },
        { harness: "codex", text: "A Codex line." },
      ],
    }),
  )
  const claude = within(await screen.findByRole("region", { name: "Claude" }))
  expect(claude.getByText(/^Anthropic ·/)).toBeTruthy()
  expect(claude.getByText("A Claude line.")).toBeTruthy()
  expect(claude.queryByText("A Codex line.")).toBeNull()
})

test("a 0% window reads Limit at 0% with no per-point part", () => {
  expect(limitLine(win("Claude", 15, { percent: 0 }), Date.now())).toBe("Limit at 0%")
  expect(limitLine(win("Claude", 15, { show_dollars: false }), Date.now())).not.toContain(
    "per limit point",
  )
})

test("a past window with no reading says so and drops the per-point figure", () => {
  const past = win("Claude", 15, { next_start: 5000, no_reading: true, show_dollars: false })
  expect(limitLine(past, Date.now())).toBe("No limit reading")
  expect(limitLine(win("Claude", 15, { next_start: 5000 }), Date.now())).toBe(
    "Limit at 40% · $0.31 per limit point",
  )
})

test("Previous, Next and Current step one limit in the URL beside group", async () => {
  const current = win("Claude", 15, { previous_start: 1000 })
  const older = win("Claude", 15, { next_start: 5000, no_reading: true })
  const fetchSpend = vi.fn<FetchSpend>(async ({ steps }) =>
    spendOf(steps.length > 0 ? [older, win("Codex", 60)] : [current, win("Codex", 60)]),
  )
  const { router } = renderSpend(fetchSpend, "desktop", "/stats/spend?group=Design")
  await screen.findByText("Claude · 5-hour window")
  // The range inputs have their own "Current"; these are the cards' step buttons.
  const buttons = (name: string) =>
    (screen.getAllByRole("button", { name }) as HTMLButtonElement[]).filter((b) =>
      b.closest('[data-testid="spend-step"]'),
    )
  expect(buttons("Previous").map((b) => b.disabled)).toEqual([false, true])
  expect(buttons("Next").every((b) => b.disabled)).toBe(true)
  expect(buttons("Current").every((b) => b.disabled)).toBe(true)

  fireEvent.click(buttons("Previous")[0])
  await waitFor(() =>
    expect(fetchSpend).toHaveBeenLastCalledWith(
      expect.objectContaining({ group: "Design", steps: ["Claude-15@1000"] }),
    ),
  )
  expect(router.state.location.search).toBe("?group=Design&step=Claude-15%401000")
  await screen.findByTestId("spend-no-reading")
  expect(buttons("Previous")[0].disabled).toBe(true)

  fireEvent.click(buttons("Next")[0])
  await waitFor(() => expect(router.state.location.search).toContain("step=Claude-15%405000"))

  fireEvent.click(buttons("Current")[0])
  await waitFor(() => expect(router.state.location.search).toBe("?group=Design"))
})

test("a URL with a step loads that window", async () => {
  const fetchSpend = vi.fn<FetchSpend>(async () => spendOf(three))
  renderSpend(fetchSpend, "desktop", "/stats/spend?step=Claude-15%401000&step=Codex-60%402000")
  await screen.findByText("Claude · 5-hour window")
  expect(fetchSpend).toHaveBeenCalledWith({
    group: "",
    steps: ["Claude-15@1000", "Codex-60@2000"],
    range: undefined,
    split: "",
    stepKey: "",
  })
})

const filters = [
  { name: "no filter", query: "", words: "", shown: [] },
  { name: "group only", query: "group=Design", words: "Design ", shown: [["Design", "group"]] },
  { name: "step only", query: "step_key=merge", words: "Merge ", shown: [["Merge", "step"]] },
  {
    name: "group and step",
    query: "group=Design&step_key=merge",
    words: "Design Merge ",
    shown: [
      ["Design", "group"],
      ["Merge", "step"],
    ],
  },
]

const fetchFiltered: FetchSpend = async () =>
  spendOf([win("Claude", 15)], { steps: [{ key: "merge", label: "Merge" }] })

test.each(filters)("a window card words its filter: $name", async ({ query, words, shown }) => {
  renderSpend(fetchFiltered, "desktop", `/stats/spend?${query}`)
  await screen.findByText(`estimated ${words}spend in this window`)
  for (const [name, kind] of shown)
    expect(
      screen.getByText(
        new RegExp(`Showing ${name} only\\. The limit line still counts every ${kind}\\.`),
      ),
    ).toBeTruthy()
  expect(screen.queryAllByText(/Showing/)).toHaveLength(shown.length ? 1 : 0)
})

test.each(filters)("a range card words its filter: $name", async ({ query, words, shown }) => {
  renderSpend(fetchFiltered, "desktop", `/stats/spend?from=2026-12-01&to=2026-12-03&${query}`)
  await screen.findByText(`estimated ${words}spend in this range`)
  const note = shown.map(([name]) => `Showing ${name} only.`).join(" ")
  if (note) expect(screen.getByText(note)).toBeTruthy()
  else expect(screen.queryByText(/Showing/)).toBeNull()
})

const rangeWin = (harness: string, over: Partial<Window> = {}) =>
  win(harness, 60, { limit_id: "", bar_minutes: 60, show_dollars: false, ...over })

test("From and To put the range and group in the URL, fetch it and draw one card per harness", async () => {
  const fetchSpend = vi.fn<FetchSpend>(async ({ range }) =>
    range
      ? spendOf([
          rangeWin("Claude"),
          rangeWin("Codex", { empty: "No Codex spend in this range", total: 0 }),
        ])
      : spendOf(three),
  )
  const { router } = renderSpend(fetchSpend, "desktop", "/stats/spend?group=Design")
  await screen.findByText("Claude · 5-hour window")
  fireEvent.change(screen.getByLabelText("From"), { target: { value: "2026-12-01" } })
  expect(fetchSpend).toHaveBeenCalledTimes(1)
  fireEvent.change(screen.getByLabelText("To"), { target: { value: "2026-12-03" } })
  await screen.findByText("Claude · custom range")
  expect(fetchSpend).toHaveBeenLastCalledWith(
    expect.objectContaining({ group: "Design", range: { from: "2026-12-01", to: "2026-12-03" } }),
  )
  expect(router.state.location.search).toBe("?group=Design&from=2026-12-01&to=2026-12-03")
  expect(screen.getAllByText("Hourly bars")).toHaveLength(2)
  expect(screen.getByText("Codex · custom range")).toBeTruthy()
  expect(screen.getByText("No Codex spend in this range")).toBeTruthy()
  expect(screen.queryByText(/Limit at/)).toBeNull()
  expect(screen.queryByRole("button", { name: "Previous" })).toBeNull()

  fireEvent.click(screen.getByRole("button", { name: "Current" }))
  await screen.findByText("Claude · 5-hour window")
  expect(router.state.location.search).toBe("?group=Design")
})

test("a reload with from and to in the URL shows the same range", async () => {
  const fetchSpend = vi.fn<FetchSpend>(async () =>
    spendOf([rangeWin("Claude", { bar_minutes: 1440 })]),
  )
  renderSpend(fetchSpend, "desktop", "/stats/spend?from=2026-10-01&to=2026-10-30")
  await screen.findByText("Claude · custom range")
  expect(screen.getByText("Daily bars")).toBeTruthy()
  expect((screen.getByLabelText("From") as HTMLInputElement).value).toBe("2026-10-01")
})

test.each([
  ["a range over 90 days", "2026-01-01", "2026-04-02", "The range is longer than 90 days"],
  ["a To before From", "2026-12-05", "2026-12-01", "To is before From"],
  ["a To after today", "2026-12-01", "2999-01-01", "To is after today"],
])("%s shows an inline error, no chart and no fetch", async (_n, from, to, message) => {
  const fetchSpend = vi.fn<FetchSpend>(async () => spendOf(three))
  renderSpend(fetchSpend, "desktop", `/stats/spend?from=${from}&to=${to}`)
  await screen.findByText(message)
  expect(screen.queryByTestId("spend-chart")).toBeNull()
  expect(fetchSpend).not.toHaveBeenCalled()
})

test("a failed first load shows Retry, and a retry loads the cards", async () => {
  const fetchSpend = vi
    .fn<FetchSpend>()
    .mockRejectedValueOnce(new Error("boom"))
    .mockResolvedValue(spendOf(three))
  renderSpend(fetchSpend)
  await screen.findByText("Could not load spend")
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  await screen.findByText("Claude · 5-hour window")
})

test("old numbers stay on screen while a refetch is held", async () => {
  let release: (s: Spend) => void = () => {}
  const fetchSpend = vi
    .fn<FetchSpend>()
    .mockResolvedValueOnce(spendOf(three))
    .mockImplementationOnce(() => new Promise<Spend>((res) => (release = res)))
  const { emit } = renderSpend(fetchSpend)
  await screen.findByText("Claude · 5-hour window")
  vi.useFakeTimers({ toFake: ["Date"], now: Date.now() + 6 * 60_000 })
  emit()
  vi.useRealTimers()
  await waitFor(() => expect(fetchSpend).toHaveBeenCalledTimes(2))
  expect(screen.getByText("Claude · 5-hour window")).toBeTruthy()
  release(spendOf(three))
})

const at1405 = () => {
  const d = new Date()
  d.setHours(14, 5, 0, 0)
  return d.toISOString()
}

const showGateway = async (w: Window, path = "/stats/spend", lines: Line[] = []) => {
  const fetchSpend = vi.fn<FetchSpend>(async () => spendOf([w], { lines }))
  const view = renderSpend(fetchSpend, "desktop", path)
  await screen.findByText(`Claude · ${w.gateway?.period} gateway period`)
  return { ...view, fetchSpend }
}

test.each(["monthly", "weekly", "daily"])("a %s gateway period gets its title", async (period) => {
  await showGateway(gatewayWindow({}, { period }))
  expect(screen.queryByText(/No limit readings yet/)).toBeNull()
})

test("the gateway head shows the amount, sample time, gx total, share, bars and limit line", async () => {
  await showGateway(gatewayWindow({}, { sample_at: at1405() }))
  expect(screen.getByText(byContent("$215.13 of $250.00 at 14:05"))).toBeTruthy()
  expect(screen.getByText("gx counted $201.40 · 94%")).toBeTruthy()
  expect(screen.getByText(/^Daily bars · /)).toBeTruthy()
  expect(screen.getByText("Limit at 86% · resets in 12d 4h")).toBeTruthy()
})

test("an older sample shows a date instead of the time", async () => {
  const old = new Date(Date.now() - 3 * 86_400_000)
  await showGateway(gatewayWindow({}, { sample_at: old.toISOString() }))
  const date = old.toLocaleDateString("en-US", { month: "short", day: "numeric" })
  expect(screen.getByText(byContent(`$215.13 of $250.00 on ${date}`))).toBeTruthy()
})

test("the head shows the span end, not the later sample time", async () => {
  const end = new Date(Date.now() - 3 * 86_400_000)
  await showGateway(gatewayWindow({}, { sample_at: at1405(), span_end: end.toISOString() }))
  const date = end.toLocaleDateString("en-US", { month: "short", day: "numeric" })
  expect(screen.getByText(byContent(`$215.13 of $250.00 on ${date}`))).toBeTruthy()
})

test("an early reset says so, a gap says at least", async () => {
  await showGateway(gatewayWindow({ at_least: true }, { early: true }))
  expect(
    screen.getByText("gx counted at least $201.40 · at least about 94% since early reset"),
  ).toBeTruthy()
})

test.each([
  ["a zero gateway amount", { used: 0, has_share: false }],
  ["a non-dollar symbol", { symbol: "€", has_share: false }],
])("%s drops the share and keeps each currency", async (_name, head) => {
  await showGateway(gatewayWindow({}, head))
  expect(screen.getByText("gx counted $201.40")).toBeTruthy()
  expect(screen.queryByText(/%\s*$/, { selector: "p" })).toBeNull()
})

test("a period with no reading shows gx's total and No limit reading, no gateway amount", async () => {
  await showGateway(gatewayWindow({ no_reading: true }, { no_reading: true, has_share: false }))
  expect(screen.getByText("gx counted $201.40")).toBeTruthy()
  expect(screen.getAllByText("No limit reading").length).toBeGreaterThan(0)
  expect(screen.queryByText(/of \$250\.00/)).toBeNull()
})

test("a picked group is named while the head keeps every group", async () => {
  await showGateway(gatewayWindow({ total: 5 }), "/stats/spend?group=Design")
  expect(screen.getByText(/Showing Design only\./)).toBeTruthy()
  expect(screen.getByText("gx counted $201.40 · 94%")).toBeTruthy()
})

test("an ended gateway period says No open period yet and still offers Previous", async () => {
  await showGateway(gatewayWindow({ open: false, previous_start: 900 }))
  expect(screen.getByText("No open period yet")).toBeTruthy()
  expect((screen.getByRole("button", { name: "Previous" }) as HTMLButtonElement).disabled).toBe(
    false,
  )
})

test("Previous steps the gateway limit in the URL with replaced history", async () => {
  const { router, fetchSpend } = await showGateway(gatewayWindow({ previous_start: 900 }))
  fireEvent.click(screen.getByRole("button", { name: "Previous" }))
  await waitFor(() => expect(router.state.location.search).toBe("?step=gateway%40900"))
  expect(router.state.historyAction).toBe("REPLACE")
  await waitFor(() =>
    expect(fetchSpend).toHaveBeenLastCalledWith(
      expect.objectContaining({ steps: ["gateway@900"] }),
    ),
  )
})

test("a machine with a gateway limit that has no card shows its line and no card", async () => {
  const line = "The Claude gateway limit has no period."
  renderSpend(async () => spendOf([], { lines: [{ harness: "claude", text: line }] }))
  await screen.findByText(line)
  expect(screen.queryByText(/gateway period/)).toBeNull()
})

const costDays = ["2026-12-19", "2026-12-20", "2026-12-21", "2026-12-22"]

/** One harness's chart data; `shaded` maps a day to its coverage. */
const costOf = (
  harness: string,
  groups: SessionCostGroup[],
  shaded: Record<string, string> = {},
): SessionCost => ({
  harness,
  days: costDays.map((day) => ({ day, coverage: shaded[day] ?? "observed" })),
  groups,
})

/** `days` are [index into costDays, average, sessions]. */
const costGroup = (
  group: string,
  days: [number, number, number][],
  over: Partial<SessionCostGroup> = {},
): SessionCostGroup => ({
  group,
  days: days.map(([i, average, sessions]) => ({ day: costDays[i], average, sessions })),
  ...over,
})

const showCost = async (costs: SessionCost[], path = "/stats/spend") => {
  const fetchSpend = vi.fn<FetchSpend>(async () => spendOf(three, { cost_per_session: costs }))
  const view = renderSpend(fetchSpend, "desktop", path)
  await screen.findByText("Claude · average cost per session")
  return { ...view, fetchSpend }
}

const part = (name: string) => document.querySelector<HTMLElement>(`[data-mock-part="${name}"]`)
const card = (harness: "claude" | "codex") => within(part(`${harness}-cost-per-session`)!)
const panels = () =>
  [...document.querySelectorAll('[data-mock-part^="claude-panel-"]')].map((el) =>
    el.getAttribute("data-mock-part"),
  )

test("each harness gets a cost per session card below its window cards", async () => {
  await showCost([
    costOf("Claude", [costGroup("Design", [[0, 1, 1]])]),
    costOf("Codex", [costGroup("Chat", [[0, 1, 1]])]),
  ])
  expect(card("claude").getByText("Dec 19 to Dec 22 · all projects")).toBeTruthy()
  expect(card("codex").getByText("Codex · average cost per session")).toBeTruthy()
  const last = part("claude-weekly-card")!
  expect(
    last.compareDocumentPosition(part("claude-cost-per-session")!) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy()
  expect(card("claude").queryByRole("button")).toBeNull()
})

test("a harness's line comes after its cost card", async () => {
  renderSpend(async () =>
    spendOf(three, {
      lines: [noCodex5h],
      cost_per_session: [costOf("Codex", [costGroup("Chat", [[0, 1, 1]])])],
    }),
  )
  const line = await screen.findByText(noCodex5h.text)
  expect(
    part("codex-cost-per-session")!.compareDocumentPosition(line) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy()
})

test("warned groups come first, then by the average of all sessions in the range", async () => {
  await showCost([
    costOf("Claude", [
      // Mean of the daily averages is 5.5, over all sessions 1.9.
      costGroup("Evolve", [
        [0, 10, 1],
        [1, 1, 9],
      ]),
      costGroup("Judge", [[0, 3, 1]]),
      costGroup("One off", [[0, 0.5, 1]], {
        warnings: [{ day: costDays[0], recent_mean: 1, base_mean: 0.2 }],
      }),
    ]),
  ])
  expect(panels()).toEqual(["claude-panel-one-off", "claude-panel-judge", "claude-panel-evolve"])
})

test("a warned group with no sessions in the range comes last among the warned", async () => {
  const warned = { warnings: [{ day: costDays[0], recent_mean: 1, base_mean: 0.2 }] }
  await showCost([
    costOf("Claude", [
      costGroup("Evolve", [], warned),
      costGroup("Judge", [[0, 1, 1]], warned),
      costGroup("Design", [[0, 3, 1]], warned),
    ]),
  ])
  expect(document.body.textContent).not.toMatch(/Infinity|NaN/)
  expect(within(part("claude-panel-evolve")!).getByText("▼ jumped Dec 19")).toBeTruthy()
  expect(panels()).toEqual(["claude-panel-design", "claude-panel-judge", "claude-panel-evolve"])
})

test("each warning day gets a jump mark and the group name shows the latest date", async () => {
  const warning = (i: number) => ({ day: costDays[i], recent_mean: 1, base_mean: 0.2 })
  await showCost(
    [
      costOf("Claude", [
        costGroup(
          "Judge",
          [
            [1, 1, 1],
            [3, 2, 1],
          ],
          { warnings: [warning(3), warning(1)] },
        ),
        costGroup("Design", [[0, 1, 1]]),
      ]),
    ],
    "/stats/spend?group=Judge",
  )
  const judge = within(part("claude-panel-judge")!)
  expect(judge.getAllByRole("img", { name: "Cost jump" })).toHaveLength(2)
  expect(judge.getByText("▼ jumped Dec 22")).toBeTruthy()
  const design = within(part("claude-panel-design")!)
  expect(design.queryByRole("img", { name: "Cost jump" })).toBeNull()
  expect(design.queryByText(/jumped/)).toBeNull()
})

test("each group shows its latest 2-day average and its own top value", async () => {
  await showCost([
    costOf("Claude", [
      costGroup("Design", [[0, 25.4, 1]], { latest: 3.5 }),
      costGroup("Judge", [[0, 2.5, 1]]),
    ]),
  ])
  const design = within(part("claude-panel-design")!)
  expect(design.getByText("$3.50")).toBeTruthy()
  expect(design.getByText("$25")).toBeTruthy()
  const judge = within(part("claude-panel-judge")!)
  expect(judge.getByText("—")).toBeTruthy()
  expect(judge.getByText("$2.50")).toBeTruthy()
})

test("a day with no sessions is a gap, and partial and unavailable days are shaded", async () => {
  await showCost([
    costOf(
      "Claude",
      [
        costGroup("Design", [
          [0, 1, 1],
          [1, 2, 1],
          [3, 1, 1],
        ]),
      ],
      { "2026-12-20": "partial", "2026-12-22": "unavailable" },
    ),
  ])
  const design = within(part("claude-panel-design")!)
  expect(design.getAllByTestId("cost-point")).toHaveLength(3)
  expect(design.getAllByTestId("cost-segment")).toHaveLength(1)
  expect(design.getAllByTestId("cost-shaded")).toHaveLength(2)
  expect(part("claude-design-partial-day")).toBe(design.getAllByTestId("cost-shaded")[0])
})

const base =
  "Estimated dollars. The number by a group is its average over the last 2 days. A session counts on the day it starts."

test.each<[string, string[], Record<string, string>, string]>([
  ["no shaded day", ["Design"], {}, ""],
  [
    "one shaded day and Chat",
    ["Chat"],
    { "2026-12-21": "partial" },
    " The shaded day, Dec 21, may be incomplete. Chat never warns.",
  ],
  [
    "two shaded days and Other",
    ["Other"],
    { "2026-12-20": "partial", "2026-12-21": "unavailable" },
    " Shaded days may be incomplete. Other never warns.",
  ],
  ["Chat and Other", ["Other", "Chat"], {}, " Chat and Other never warn."],
])("the footnote with %s", async (_name, groups, shaded, rest) => {
  await showCost([
    costOf(
      "Claude",
      groups.map((g) => costGroup(g, [[0, 1, 1]])),
      shaded,
    ),
  ])
  expect(card("claude").getByText(base + rest)).toBeTruthy()
})

test("a picked group shows only its chart and the other card has no sessions", async () => {
  const { fetchSpend } = await showCost(
    [costOf("Claude", [costGroup("Design", [[0, 1, 1]])]), costOf("Codex", [])],
    "/stats/spend?group=Design",
  )
  expect(fetchSpend).toHaveBeenCalledWith(expect.objectContaining({ group: "Design" }))
  expect(panels()).toEqual(["claude-panel-design"])
  expect(card("codex").getByText("No sessions in this range")).toBeTruthy()
  expect(card("codex").queryByText(/Estimated dollars/)).toBeNull()
})

test("the cost card follows From and To, and a rejected range removes it", async () => {
  const fetchSpend = vi.fn<FetchSpend>(async ({ range }) => {
    const cost = costOf("Claude", [])
    if (range) cost.days = [{ day: range.from, coverage: "observed" }, ...cost.days.slice(1)]
    return spendOf(three, { cost_per_session: [cost] })
  })
  renderSpend(fetchSpend)
  await screen.findByText("Dec 19 to Dec 22 · all projects")
  fireEvent.change(screen.getByLabelText("From"), { target: { value: "2026-12-01" } })
  fireEvent.change(screen.getByLabelText("To"), { target: { value: "2026-12-22" } })
  await screen.findByText("Dec 1 to Dec 22 · all projects")
  fireEvent.change(screen.getByLabelText("To"), { target: { value: "2999-01-01" } })
  await screen.findByText("To is after today")
  expect(part("claude-cost-per-session")).toBeNull()
})

test("a failed load shows Retry and no cost card until the retry loads it", async () => {
  const fetchSpend = vi
    .fn<FetchSpend>()
    .mockRejectedValueOnce(new Error("boom"))
    .mockResolvedValue(spendOf(three, { cost_per_session: [costOf("Claude", [])] }))
  renderSpend(fetchSpend)
  await screen.findByText("Could not load spend")
  expect(part("claude-cost-per-session")).toBeNull()
  fireEvent.click(screen.getByRole("button", { name: "Retry" }))
  await screen.findByText("Claude · average cost per session")
})

test("Split by and the step filter change nothing on the cost card", async () => {
  await showCost(
    [costOf("Claude", [costGroup("Design", [[0, 1, 1]])])],
    "/stats/spend?split=step&step_key=merge",
  )
  expect(panels()).toEqual(["claude-panel-design"])
})

const showTooltipCharts = () =>
  showCost([
    costOf(
      "Claude",
      [
        costGroup(
          "Design",
          [
            [0, 2.1, 6],
            [2, 1, 1],
            [3, 5.9, 2],
          ],
          { warnings: [{ day: costDays[3], recent_mean: 5.9, base_mean: 3.5 }] },
        ),
      ],
      { "2026-12-21": "partial" },
    ),
    costOf("Codex", [costGroup("Chat", [[0, 1, 1]])], { "2026-12-20": "unavailable" }),
  ])

const slider = (name = "Claude Design") =>
  screen.getByRole("slider", { name: `${name}, average cost per session` })
const dayHit = (chart: HTMLElement, i: number) => within(chart).getAllByTestId("cost-day")[i]
const tooltipLines = () =>
  [...(screen.queryByRole("tooltip")?.children ?? [])].map((el) => el.textContent)

const normalDay = ["Sat, Dec 19", "$2.10 a session · 6 sessions"]
const emptyDay = ["Sun, Dec 20", "No sessions this day"]
const partialDay = ["Mon, Dec 21", "$1.00 a session · 1 session", "Spend may be incomplete"]
const warningDay = [
  "Tue, Dec 22",
  "$5.90 a session · 2 sessions",
  "Jumped: $5.90 over 2 days, 1.7x the $3.50 of the 7 days before",
]

test("hover shows each kind of day's words and leaving closes them", async () => {
  await showTooltipCharts()
  const chart = slider()
  for (const [i, lines] of [normalDay, emptyDay, partialDay, warningDay].entries()) {
    fireEvent.pointerEnter(dayHit(chart, i))
    expect(tooltipLines()).toEqual(lines)
    fireEvent.pointerLeave(dayHit(chart, i))
    expect(screen.queryByRole("tooltip")).toBeNull()
  }
  fireEvent.pointerEnter(dayHit(slider("Codex Chat"), 1))
  expect(tooltipLines()).toEqual([...emptyDay, "No spend data"])
  expect(dayHit(chart, 3).hasAttribute("data-jump-day")).toBe(true)
  expect(dayHit(chart, 2).hasAttribute("data-jump-day")).toBe(false)
})

test("a tap shows the tapped day, focuses the chart and closes on a tap elsewhere", async () => {
  await showTooltipCharts()
  const chart = slider()
  fireEvent.pointerDown(dayHit(chart, 0))
  fireEvent.click(dayHit(chart, 0))
  expect(document.activeElement).toBe(chart)
  expect(tooltipLines()).toEqual(normalDay)
  fireEvent.pointerDown(document.body)
  expect(screen.queryByRole("tooltip")).toBeNull()
  fireEvent.click(dayHit(chart, 2))
  expect(tooltipLines()).toEqual(partialDay)
})

test("each chart is one slider the keyboard reads day by day", async () => {
  await showTooltipCharts()
  const chart = slider()
  const key = (name: string) => fireEvent.keyDown(chart, { key: name })
  const shows = (lines: string[]) => {
    expect(tooltipLines()).toEqual(lines)
    expect(chart.getAttribute("aria-valuetext")).toBe(lines.join(". "))
  }
  expect(chart.getAttribute("tabindex")).toBe("0")
  expect(screen.queryByRole("tooltip")).toBeNull()
  act(() => chart.focus())
  shows(warningDay)
  key("ArrowRight")
  shows(warningDay)
  key("ArrowLeft")
  shows(partialDay)
  fireEvent.pointerEnter(dayHit(chart, 0))
  expect(tooltipLines()).toEqual(normalDay)
  fireEvent.pointerLeave(dayHit(chart, 0))
  shows(partialDay)
  key("ArrowLeft")
  key("ArrowLeft")
  key("ArrowLeft")
  shows(normalDay)
  for (const arrow of ["ArrowLeft", "ArrowRight"]) {
    key("Escape")
    expect(screen.queryByRole("tooltip")).toBeNull()
    expect(document.activeElement).toBe(chart)
    key(arrow)
    shows(normalDay)
  }
  act(() => chart.blur())
  expect(screen.queryByRole("tooltip")).toBeNull()
  act(() => chart.focus())
  shows(warningDay)
  expect(card("claude").queryByRole("button")).toBeNull()
})

test("Split by shows Agent group by default; choosing Step changes the cards at once", async () => {
  const bars = [{ at: new Date().toISOString(), dollars: 3, groups: { design: 3 } }]
  const ws = [win("Claude", 15, { bars }), gatewayWindow({ bars })]
  const fetchSpend = vi.fn<FetchSpend>(async ({ split }) =>
    spendOf(ws, {
      split: split || "group",
      entries: split === "step" ? [{ key: "design", label: "Spec grilling" }] : [],
    }),
  )
  renderSpend(fetchSpend, "desktop")
  const control = await screen.findByTestId("spend-split")
  expect(control.textContent).toContain("Agent group")
  fireEvent.click(screen.getByRole("button", { name: /^Agent group/ }))
  fireEvent.click(await screen.findByRole("menuitem", { name: "Step" }))
  await waitFor(() =>
    expect(fetchSpend).toHaveBeenLastCalledWith(expect.objectContaining({ split: "step" })),
  )
  await waitFor(() => expect(screen.getAllByText("Spec grilling")).toHaveLength(2))
})
