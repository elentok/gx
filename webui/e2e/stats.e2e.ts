import { appendFile, mkdir } from "node:fs/promises"
import { dirname } from "node:path"
import type { Locator, Page } from "@playwright/test"
import { expect, nav, renderedText, test } from "./fixture"

// Seeded totals are in the grilling-stats comment in testutil/gxfixture/scenarios.go.
const grilling = (page: import("@playwright/test").Page) =>
  page.getByRole("region", nav("Grilling"))
const statCard = (page: import("@playwright/test").Page, title: string) =>
  grilling(page).locator("[data-tone]").filter({ hasText: title })

// The limit-burn `stats` shape is relative to today: day 0 of a 30-day range is 29 days ago, history starts
// at day 7, the weekly windows reset at days 12, 19 and 26, the 5-hour windows at 15 and 29. The ledger has
// stamp-only days 0-8 (day 4 an unstamped ticket), rebuilt days 9-18, live days 19-29 (day 24 quiet).
const costCard = (page: Page, title: RegExp) =>
  page.getByRole("region", nav("Cost and effort")).locator("[data-tone]").filter({ hasText: title })
const LIMIT_CARDS = [
  /^Claude weekly burn/,
  /^Codex weekly burn/,
  /^Claude 5-hour burn/,
  /^Codex 5-hour burn/,
]

async function tip(card: Locator, day: number): Promise<string> {
  await card.locator(`[data-hit="${day}"]`).hover({ force: true })
  return renderedText(card.getByRole("tooltip"))
}

// The section heading has a tone too; only a chart card has a pin button.
const chartCards = (section: Locator) =>
  section
    .locator("[data-tone]")
    .filter({ has: section.page().getByRole("button", { name: /^(Pin|Unpin) / }) })

// The grid columns come from the first three Throughput cards; bars are measured on the whole page.
async function chartLayout(page: Page) {
  const throughput = page.getByRole("region", nav("Throughput"))
  const boxes = async (found: Locator) =>
    Promise.all((await found.all()).map(async (one) => (await one.boundingBox())!))
  const cards = (await boxes(chartCards(throughput))).slice(0, 3)
  // A card has small icons with the same role; the chart is the one that holds bars.
  const charts = await boxes(
    throughput.getByRole("img").filter({ has: page.locator("[data-bar]") }),
  )
  const bars = await page
    .locator("[data-bar]")
    .evaluateAll((all) => all.map((bar) => bar.getBoundingClientRect().width))
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  )
  return {
    columns: new Set(cards.map((b) => b.x)).size,
    chartHeights: [...new Set(charts.map((b) => b.height))],
    measuredBars: bars.length > 0,
    wideBars: bars.filter((w) => w > 22),
    sideways: overflow > 0,
  }
}

// Moved to vitest: 57 (Grilling section, StatsPage.test.tsx), 182 (limit burn, LimitBurnCards.test.tsx and
// the Go shaping tests), 183 (tokens and spend by group, StatsPage.test.tsx). Also covers 182 phone.
test("184. Live token ledger (and 182. Stats limit burn, phone)", async ({ page, start }) => {
  test.setTimeout(120_000)
  const fixture = await start("limit-burn", { shape: "live", reloads: 1 })
  const groups = { queue: "Queue", design: "Design", one_off: "One-off", other: "Other" }
  const append = async (tokens: number) => {
    for (const path of Object.values(fixture.transcripts)) {
      await mkdir(dirname(path), { recursive: true })
      const line = {
        type: "assistant",
        timestamp: new Date().toISOString(),
        message: { model: "claude-sonnet-4-5", usage: { input_tokens: tokens, output_tokens: 0 } },
      }
      await appendFile(path, `${JSON.stringify(line)}\n`)
    }
  }
  // Today's tokens per group from the CLI, the same numbers the page reads.
  const today = async () => {
    const stats = JSON.parse(await fixture.cli("server", "stats", "--json", "--range", "14"))
    return Object.fromEntries(
      stats.cost.groups.map((g: { group: string; tokens: { value: number }[] }) => [
        g.group,
        g.tokens[g.tokens.length - 1].value,
      ]),
    ) as Record<string, number>
  }
  const waitFor = async (want: (t: Record<string, number>) => boolean) => {
    await expect.poll(async () => want(await today()), { timeout: 60_000 }).toBe(true)
    return today()
  }
  expect(Object.keys(fixture.transcripts).sort()).toEqual(Object.keys(groups).sort())

  // The first poll that sees a transcript only stores its total, so a baseline line goes in first.
  await append(1000)
  await new Promise((r) => setTimeout(r, 3000))
  const before = await today()

  await append(250_000)
  const afterFirst = await waitFor((t) =>
    Object.values(groups).every((g) => t[g] - before[g] === 250_000),
  )

  // Navigate by hash: the one reload this flow declares comes later, before the Web performance counts.
  await page.evaluate(() => (location.hash = "#/stats?range=30"))
  const tokens = costCard(page, /^Tokens/)
  await tokens.waitFor()
  const check = async (totals: Record<string, number>) => {
    const tooltip = await tip(tokens, 29)
    for (const g of Object.values(groups)) {
      expect(tooltip).toContain(`${g}: ${totals[g].toLocaleString("en-US")}`)
    }
  }
  await check(afterFirst)

  // The old Tokens and Spend cards say their Codex totals undercount and link to the Spend page; the
  // tooltip totals checked above are the CLI's, so the numbers are unchanged.
  for (const title of [/^Tokens/, /^Spend \(est\.\)/]) {
    const note = costCard(page, title).getByTestId("codex-undercount-note")
    await expect(note).toContainText("undercount")
    await expect(note.getByRole("link")).toHaveAttribute("href", "#/stats/spend")
  }

  // Only the delta is added.
  await append(100_000)
  const afterSecond = await waitFor((t) =>
    Object.values(groups).every((g) => t[g] - afterFirst[g] === 100_000),
  )
  await page.evaluate(() => (location.hash = "#/"))
  await page.evaluate(() => (location.hash = "#/stats?range=30"))
  await tokens.waitFor()
  // The pointer still rests on the old bar; move it off so the new bar sees a fresh hover.
  await page.mouse.move(0, 0)
  await check(afterSecond)

  // The limit-burn scenario seeds finished launches: a median, a share under target and per-step medians, no "—".
  const launch = page.getByRole("region", nav("Launch"))
  const launchCard = launch.locator("[data-tone]").filter({ hasText: "Launch time" })
  await expect(launchCard).toContainText(/\d+(\.\d+)?s/)
  await expect(launchCard).toContainText(/\d+% under/)
  await expect(launchCard).not.toContainText("—")
  const steps = launch.getByTestId("launch-steps")
  await expect(steps).toContainText("worktree")
  await expect(steps).not.toContainText("—")

  // Web performance: the browser sends its own samples when the page is hidden. Run this first, a section
  // with no samples shows only the empty state, with no tabs or cards.
  const perfCounts = async () => {
    const stats = JSON.parse(
      await fixture.cli("server", "stats", "--json", "--range", "14", "--include-dev"),
    )
    const wp = stats.web_performance
    const by = (cards: { metric: string; count: number }[], m: string) =>
      cards.find((c) => c.metric === m)?.count ?? 0
    return [
      by(wp.hard_loads, "lcp"),
      by(wp.hard_loads, "fcp"),
      by(wp.hard_loads, "cls"),
      by(wp.hard_loads, "app_ready"),
      by(wp.hard_loads, "inp") + by(wp.route_changes, "inp"),
    ]
  }
  // The fixture's first load lands on "/", which redirects to /epics and uses up the hard span, so no app_ready is
  // ever queued. Reload on the stats route (the one declared reload) to get a real hard load.
  await page.evaluate(() => (location.hash = "#/stats?range=30"))
  await page.reload()
  await expect(page.getByRole("region", nav("Web performance"))).toBeVisible()
  const perfBefore = await perfCounts()
  const perfNames = ["lcp", "fcp", "cls", "app_ready", "inp"]
  const describeCounts = (counts: number[]) =>
    perfNames.map((n, i) => `${n}=${counts[i]}`).join(" ")
  // Hide by hand: the queue flush and web-vitals both listen for visibilitychange on document.
  const setHidden = (hidden: boolean) =>
    page.evaluate((h) => {
      Object.defineProperty(document, "visibilityState", {
        value: h ? "hidden" : "visible",
        configurable: true,
      })
      Object.defineProperty(document, "hidden", { value: h, configurable: true })
      document.dispatchEvent(new Event("visibilitychange"))
    }, hidden)
  // The vitals observers start at idle, after the page loads. A click before that makes no INP sample. FCP is
  // reported when they start and the queue sends it when idle, so an FCP count that rises with the page still
  // visible proves they are running. Hiding first would make web-vitals ignore FCP.
  await expect
    .poll(async () => (await perfCounts())[1] > perfBefore[1], { timeout: 60_000 })
    .toBe(true)
  // An element with a gx action name gives INP a target.
  await page.locator("[data-gx-action]:visible").first().click()
  // LCP and INP entries reach the page's observers after a rendered frame; under load the hide can otherwise
  // run first and the sample is never queued. Two frames after the click settle both.
  await page.evaluate(
    () => new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))),
  )
  await setHidden(true)
  await expect
    .poll(
      async () => {
        const after = await perfCounts()
        const flat = perfNames.filter((_, i) => after[i] <= perfBefore[i])
        return flat.length === 0
          ? "all rose"
          : `flat: ${flat.join(", ")}; before: ${describeCounts(perfBefore)}; after: ${describeCounts(after)}`
      },
      { timeout: 60_000 },
    )
    .toBe("all rose")
  await setHidden(false)

  await page.evaluate(() => (location.hash = "#/stats?range=30"))
  const perf = page.getByRole("region", nav("Web performance"))
  await expect(perf).toBeVisible()
  const launchBox = (await launch.boundingBox())!
  const perfBox = (await perf.boundingBox())!
  expect(perfBox.y).toBeGreaterThan(launchBox.y)

  const dev = perf.getByRole("checkbox", { name: "Include dev" })
  await expect(dev).not.toBeChecked()
  // The box is driven by the URL and the router commits it after the click, so check()/uncheck() would read it
  // while it still shows the old state. Click, then assert with a retrying expect.
  await dev.click()
  await expect(dev).toBeChecked()
  await expect(page).toHaveURL(/[?&]dev=1/)
  await dev.click()
  await expect(dev).not.toBeChecked()
  await expect(page).not.toHaveURL(/dev=1/)

  const card = (m: string) => perf.getByTestId(`perf-card-${m}`)
  await perf.getByRole("button", { name: "Route changes" }).click()
  await expect(page).toHaveURL(/[?&]perf=route/)
  for (const m of ["route_ready", "inp", "cls"]) await expect(card(m)).toBeVisible()
  await expect(card("lcp")).toHaveCount(0)
  await perf.getByRole("button", { name: "Hard loads" }).click()
  await expect(page).not.toHaveURL(/perf=route/)
  for (const m of ["lcp", "inp", "cls", "fcp", "app_ready"]) await expect(card(m)).toBeVisible()

  // Pins go through the real server to a second page, which shares only the login cookie.
  await page.evaluate(() => (location.hash = "#/stats"))
  // The second page asks the server once per load or focus, so each write has to be saved before that.
  const clickPin = async (name: string) => {
    const saved = page.waitForResponse(
      (r) => r.url().endsWith("/v1/stats/pins") && r.request().method() === "POST",
    )
    await page.getByRole("button", { name, exact: true }).click()
    expect((await saved).ok()).toBe(true)
  }
  await clickPin("Pin Tickets merged")
  await clickPin("Pin Pause endings")
  const other = await page.context().newPage()
  await other.goto(page.url())
  const pinned = other.getByRole("region", nav("Pinned"))
  const pinnedCards = chartCards(pinned)
  await expect(pinnedCards).toHaveText([/Tickets merged/, /Pause endings/])
  await expect(
    pinned.getByRole("button", { name: "Unpin Tickets merged", exact: true, pressed: true }),
  ).toBeVisible()
  const focusOther = () => other.evaluate(() => window.dispatchEvent(new Event("focus")))
  await clickPin("Unpin Tickets merged")
  await focusOther()
  await expect(pinnedCards).toHaveText([/Pause endings/])
  await expect(
    other
      .getByRole("region", nav("Throughput"))
      .getByRole("button", { name: "Pin Tickets merged", exact: true, pressed: false }),
  ).toBeVisible()
  // Later steps read cards inside their own sections, so no pin stays behind.
  await clickPin("Unpin Pause endings")
  await other.close()
  await expect(page.getByRole("region", nav("Pinned"))).toHaveCount(0)

  // Claude Agent groups: the live shape seeds corrected usage (limitseed.ClaudeSeed) that no ticket maps, so all of
  // it is Other and unassigned: all projects shows it, any one project shows an empty selection. The CLI is the
  // oracle for dollars; the seed's day offsets (29 boundary, 20 observed zero, 12 interrupted; the
  // unavailable day is read from the CLI) pick the days. Exact arithmetic and further states are in StatsPage.test.tsx.
  type UsageDay = {
    day: string
    coverage: string
    groups: { dollars: number; reasons?: { reason: string; dollars: number }[] }[]
  }
  const usageDays = async (range: number) =>
    (
      JSON.parse(await fixture.cli("server", "stats", "--json", "--range", String(range))) as {
        claude_usage: { days: UsageDay[] }
      }
    ).claude_usage.days
  const money = (n: number) => `$${n.toFixed(2)}`
  const spend = (d: UsageDay) => d.groups.reduce((a, g) => a + g.dollars, 0)
  const weekOf = (key: string) => {
    const t = new Date(`${key}T00:00:00Z`)
    t.setUTCDate(t.getUTCDate() - t.getUTCDay())
    return t.toISOString().slice(0, 10)
  }
  const claude = costCard(page, /^Claude Agent groups/)
  const share = claude.getByTestId("claude-share")
  const claudeRange = async (range: number, project = "") => {
    await page.evaluate(
      (h) => (location.hash = h),
      `#/stats?range=${range}${project ? `&project=${project}` : ""}`,
    )
    await claude.waitFor()
  }

  await claudeRange(30)
  const days = await usageDays(30)
  const at = (ago: number) => days[days.length - 1 - ago]
  await expect.poll(() => tip(claude, 0)).toContain(at(29).day)
  // Day: the boundary date has spend, the observed zero has no coverage flag, the unavailable date is flagged and
  // has no data, the interrupted date shows its recovered spend and is flagged.
  expect(await tip(claude, 0)).toContain(`Other: ${money(spend(at(29)))}`)
  expect(at(20).coverage).toBe("observed")
  expect(await tip(claude, 9)).toBe(`${at(20).day}\n\nOther: $0.00`)
  const unavailableDays = days.filter((d) => d.coverage === "unavailable")
  expect(unavailableDays).toHaveLength(1)
  const unavailableAt = days.indexOf(unavailableDays[0])
  const unavailable = await tip(claude, unavailableAt)
  expect(unavailable).toContain("no data")
  expect(unavailable).toContain("Usage unavailable")
  expect(at(12).coverage).toBe("partial")
  const interrupted = await tip(claude, 17)
  expect(interrupted).toContain(`Other: ${money(spend(at(12)))}`)
  expect(interrupted).toContain("Incomplete coverage")

  // The pie is one Other share and its reasons add up to the CLI's.
  const pie = await renderedText(share)
  expect(pie).toContain(
    `Share of ${money(days.reduce((a, d) => a + spend(d), 0))} recovered estimated USD`,
  )
  expect(pie).toContain("Other 100.0%")
  expect(pie).toContain("Incomplete coverage: some dates partial or unavailable")
  await share.getByRole("button", { name: "Other 100.0%" }).click()
  const reasons = new Map<string, number>()
  for (const d of days)
    for (const g of d.groups)
      for (const r of g.reasons ?? [])
        reasons.set(r.reason, (reasons.get(r.reason) ?? 0) + r.dollars)
  const disclosure = await renderedText(
    claude.getByRole("region", { name: "Other attribution reasons" }),
  )
  expect([...reasons.keys()].length).toBeGreaterThan(1)
  for (const [reason, dollars] of reasons)
    expect(disclosure).toContain(`${reason}\n${money(dollars)}`)

  // Week starts on Sunday. The interrupted date's week keeps its summed spend with the plain flag, the unavailable
  // date's week names the unavailable dates, the zero date's week has no flag, and the sliced first week of the
  // range (its Sunday may precede the range) is complete. The pie does not change.
  await claude.getByRole("button", { name: "Week", exact: true }).click()
  const weeks = [...new Set(days.map((d) => weekOf(d.day)))]
  const weekTip = async (ago: number) => {
    const key = weekOf(at(ago).day)
    const sum = days.filter((d) => weekOf(d.day) === key).reduce((a, d) => a + spend(d), 0)
    const week = await tip(claude, weeks.indexOf(key))
    expect(week).toContain(`Week of ${key}`)
    if (sum > 0) expect(week).toContain(`Other: ${money(sum)}`)
    return week
  }
  expect(weeks.indexOf(weekOf(at(29).day))).toBe(0)
  expect(await weekTip(29)).not.toContain("Incomplete coverage")
  expect(await weekTip(20)).not.toContain("Incomplete coverage")
  const interruptedWeek = await weekTip(12)
  expect(interruptedWeek).toContain("Incomplete coverage")
  expect(interruptedWeek).not.toContain("some dates unavailable")
  expect(await weekTip(29 - unavailableAt)).toContain("Incomplete coverage: some dates unavailable")
  expect(await renderedText(share)).toContain(pie)

  // A project with no recovered usage shows an empty share and its coverage.
  const projectSelect = page.getByRole("combobox", { name: "Project", exact: true })
  await projectSelect.selectOption({ index: 1 })
  await expect(page).toHaveURL(/[?&]project=/)
  await expect(share).toContainText("No recovered usage in this selection")
  await expect(share).toContainText("Share of $0.00 recovered estimated USD")
  await expect(share).toContainText("Incomplete coverage: some dates partial or unavailable")
  await expect(share).not.toContainText("Other 100.0%")

  // A date change loads the two-week range from the server: its first date and total follow the CLI.
  await projectSelect.selectOption({ index: 0 })
  await expect(page).not.toHaveURL(/[?&]project=/)
  await claude.getByRole("button", { name: "Day", exact: true }).click()
  await page
    .getByRole("combobox", { name: "Range", exact: true })
    .selectOption({ label: "2 weeks" })
  await expect(page).toHaveURL(/[?&]range=14/)
  const twoWeeks = await usageDays(14)
  await expect.poll(() => tip(claude, 0)).toContain(twoWeeks[0].day)
  await expect(share).toContainText(
    `Share of ${money(twoWeeks.reduce((a, d) => a + spend(d), 0))} recovered estimated USD`,
  )
  await expect(share).toContainText("Other 100.0%")
  await claudeRange(30)

  for (const [width, columns] of [
    [1160, 3],
    [800, 2],
    [390, 1],
  ]) {
    await page.setViewportSize({ width, height: 900 })
    // The sidebar slides away on the way to phone width; measure after it has.
    if (width === 390)
      await expect(page.getByRole("complementary", { name: "Sidebar", exact: true })).toBeHidden()
    await expect
      .poll(() => chartLayout(page), { message: `layout at ${width}px` })
      .toEqual({ columns, chartHeights: [110], measuredBars: true, wideBars: [], sideways: false })
  }

  // 182 phone: the four limit cards stack in one column with no horizontal overflow.
  await page.setViewportSize({ width: 375, height: 812 })
  // The sidebar slides away on the way to phone width; measure after it has.
  await expect(page.getByRole("button", { name: "Show sidebar", exact: true })).toBeVisible()
  await expect(page.getByRole("complementary", { name: "Sidebar", exact: true })).toBeHidden()
  const boxes = []
  for (const t of LIMIT_CARDS) boxes.push((await costCard(page, t).boundingBox())!)
  for (const b of boxes.slice(1)) expect(b.x).toBe(boxes[0].x)
  for (let i = 1; i < boxes.length; i++) expect(boxes[i].y).toBeGreaterThan(boxes[i - 1].y)
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  )
  expect(overflow).toBeLessThanOrEqual(0)

  // The Claude card measured on its own, in both granularities: inside the phone width, no sideways scroll.
  for (const name of ["Week", "Day"]) {
    await claude.getByRole("button", { name, exact: true }).click()
    await expect(claude.getByRole("button", { name, exact: true, pressed: true })).toBeVisible()
    const box = (await claude.boundingBox())!
    expect(box.x).toBeGreaterThanOrEqual(0)
    expect(box.x + box.width).toBeLessThanOrEqual(375)
    const shareBox = (await share.boundingBox())!
    expect(shareBox.x + shareBox.width).toBeLessThanOrEqual(375)
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      ),
    ).toBeLessThanOrEqual(0)
  }
})

const DESIGN_BOXES = [
  "Speed and cost per ticket",
  "Per step",
  "Per writer",
  "Process faults",
  "Build quality",
]

// Which column and row each Design box sits in, so one assertion covers the whole grid.
async function designGrid(page: Page) {
  const region = page.getByRole("region", nav("Design"))
  const boxes = await Promise.all(
    DESIGN_BOXES.map(async (name) => (await region.getByRole("group", nav(name)).boundingBox())!),
  )
  const rank = (values: number[]) => {
    const sorted = [...new Set(values)].sort((a, b) => a - b)
    return values.map((v) => sorted.indexOf(v))
  }
  const sideways = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  )
  return {
    columns: rank(boxes.map((b) => b.x)),
    rows: rank(boxes.map((b) => b.y)),
    sideways: sideways > 0,
  }
}

// Kept as its own flow: the Grilling and Design sections only have values in design-stats, not in 184's.
test.describe("phone", () => {
  test.use({ viewport: { width: 390, height: 844 } })

  test("57. Stats, Grilling and Design sections, phone and wide", async ({ page, start }) => {
    await start("design-stats")
    await page.evaluate(() => (location.hash = "#/stats?range=30"))
    const first = (await statCard(page, "Words read").boundingBox())!
    const second = (await statCard(page, "Questions asked").boundingBox())!
    expect(second.x).toBe(first.x)
    expect(second.y).toBeGreaterThan(first.y)

    const design = page.getByRole("region", nav("Design"))
    for (const name of DESIGN_BOXES)
      await expect(design.getByRole("group", nav(name))).toBeVisible()
    await expect
      .poll(() => designGrid(page))
      .toEqual({ columns: [0, 0, 0, 0, 0], rows: [0, 1, 2, 3, 4], sideways: false })

    await page.setViewportSize({ width: 1440, height: 900 })
    await expect
      .poll(() => designGrid(page))
      .toEqual({ columns: [0, 1, 2, 0, 1], rows: [0, 0, 0, 1, 1], sideways: false })
  })
})
