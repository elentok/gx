import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { StatsTokenSpendDay } from "../generated/server"
import type { PostStatsPin } from "./statsPins"
import { cardEl, days, eventConn, pinsOf, renderStats, statsOf } from "./StatsPage.testutil"

afterEach(cleanup)

const CLAUDE = "Claude models (est. USD)"
const CODEX = "Codex models (est. USD)"

const DAYS: StatsTokenSpendDay[] = [
  {
    claude: "observed",
    codex: "observed",
    models: {
      claude: { "claude-opus-5-6": 6, "claude-haiku-4-5-20251001": 1, "claude-sonnet-5": 0 },
      codex: { "gpt-6.2-sol": 4 },
    },
  },
  {
    claude: "partial",
    codex: "observed",
    models: { claude: { "claude-haiku-4-5": 1, "": 2 } },
  },
  { claude: "unavailable", codex: "observed" },
]

const render = (tokenDays = DAYS, path = "/stats/cost", pins = pinsOf(), post?: PostStatsPin) =>
  renderStats(
    async () => statsOf({}, { tokens_spend: { days: tokenDays, groups: [] } }),
    path,
    eventConn().conn,
    { statsPins: pins, postStatsPin: post },
  )

const legendOf = (card: HTMLElement) =>
  [...within(card).getByRole("list", { name: "Legend" }).querySelectorAll("li")].map(
    (li) => li.textContent,
  )

const dayTip = (card: HTMLElement, day: string) => {
  fireEvent.click(within(card).getByRole("button", { name: day }))
  return within(card).getByRole("tooltip").textContent
}

test("the pie and its list split the whole range by tier, then version, without $0 models", async () => {
  render()
  const card = await cardEl(CLAUDE)
  expect(card.textContent).toContain("$10.00")
  expect(card.textContent).toContain("partial")
  // A lone version is named on the tier's own row.
  expect(legendOf(card)).toEqual(["Opus 5.6 60.0%", "Haiku 4.5 20.0%", "Unknown 20.0%"])
  const pie = within(card).getByRole("group", { name: `${CLAUDE}, whole range` })
  expect(
    within(pie)
      .getAllByRole("button")
      .map((s) => s.getAttribute("aria-label")),
  ).toEqual(["Opus: $6.00 (60.0%)", "Haiku: $2.00 (20.0%)", "Unknown: $2.00 (20.0%)"])
  expect(legendOf(await cardEl(CODEX))).toEqual(["GPT 6.2 Sol 100.0%"])
})

test("tiers come in a fixed order, and a model with no tier name is Other", async () => {
  const codex = {
    "codex-auto-review": 40,
    "gpt-5.5": 30,
    "gpt-6-mini": 20,
    "gpt-6.2-sol": 9.99,
    "gpt-6-astra": 0.01,
    "gpt-6-luna": 0.001,
  }
  const claude = { "claude-unheard-of-9": 1, "claude-fable-5": 1, "claude-3-5-sonnet-20241022": 1 }
  render([{ claude: "observed", codex: "observed", models: { claude, codex } }])
  const card = await cardEl(CODEX)
  expect(legendOf(card).filter((row) => /^(Astra|Sol|Luna|Mini|Other)/.test(row!))).toEqual([
    "Other 70.0%Codex auto review 40.0%GPT 5.5 30.0%",
  ])
  expect(legendOf(card)).toContain("GPT 6.2 Sol 10.0%")
  expect(legendOf(card)).toContain("GPT 6 Mini 20.0%")
  expect(dayTip(card, days[0])).toContain(
    "Other: $70.00 (70.0%)Codex auto review: $40.00GPT 5.5: $30.00",
  )
  // Luna would read 0.0%, so it has no row.
  expect(card.textContent).not.toContain("Luna 0.0%")
  expect(
    [...card.querySelectorAll('[data-bar="0"]')].map((r) => r.getAttribute("data-series")),
  ).toEqual(["Astra", "Sol", "Luna", "Mini", "Other"])
  const claudeCard = await cardEl(CLAUDE)
  expect(
    [...claudeCard.querySelectorAll('[data-bar="0"]')].map((r) => r.getAttribute("data-series")),
  ).toEqual(["Fable", "Sonnet", "Other"])
})

test.each([
  ["hover", (el: Element) => fireEvent.pointerMove(el)],
  ["focus", (el: Element) => fireEvent.focus(el)],
  ["tap", (el: Element) => fireEvent.click(el)],
  ["Enter", (el: Element) => fireEvent.keyDown(el, { key: "Enter" })],
])("a pie slice shows its details on %s", async (_name, act) => {
  render()
  act(within(await cardEl(CLAUDE)).getByRole("button", { name: /^Opus/ }))
  await waitFor(() => expect(screen.getByRole("tooltip").textContent).toBe("Opus$6.00 (60.0%)"))
})

test("the daily bars give each day's dollars and mark partial and missing days", async () => {
  render()
  const card = await cardEl(CLAUDE)
  expect(dayTip(card, days[0])).toBe(
    `${days[0]}Opus 5.6: $6.00 (85.7%)Haiku 4.5: $1.00 (14.3%)Total: $7.00`,
  )
  expect(dayTip(card, days[1])).toBe(
    `${days[1]}Haiku 4.5: $1.00 (33.3%)Unknown: $2.00 (66.7%)Total: $3.00Incomplete coverage`,
  )
  expect([...card.querySelectorAll("[data-dot]")].map((d) => d.getAttribute("data-dot"))).toEqual([
    "1",
  ])
  expect(card.querySelector('[data-bar="1"]')?.getAttribute("fill-opacity")).toBeNull()
  expect(card.textContent).toContain("a dot under a day means its cost is partial")
  expect(card.querySelector("[data-tick]")?.textContent).toBe("$0")
  expect(dayTip(card, days[2])).toBe(`${days[2]}no dataUsage unavailable`)
  expect(card.querySelector('[data-bar="2"]')).toBeNull()
})

test("a tier has one color in the pie, the list and the bars", async () => {
  render()
  const card = await cardEl(CLAUDE)
  const slice = within(card).getByRole("button", { name: /^Opus/ })
  const swatch = within(card)
    .getByRole("list", { name: "Legend" })
    .querySelector<HTMLElement>("span span")!
  const color = card.querySelector('[data-series="Opus"]')!.getAttribute("fill")
  expect(slice.style.fill).toBe(color)
  expect(swatch.style.background).toBe(color)
})

test("a harness with no dollars has no card", async () => {
  render([DAYS[1], DAYS[1], DAYS[1]])
  await cardEl(CLAUDE)
  expect(screen.queryByText(CODEX)).toBeNull()
})

test("the card pins by its id and shows under Pinned", async () => {
  const post = vi.fn<PostStatsPin>(async () => {})
  render(DAYS, "/stats/pinned", pinsOf("codex-models"), post)
  const card = await cardEl(CODEX)
  fireEvent.click(card.querySelector('[data-pin-id="codex-models"]')!)
  await waitFor(() => expect(post).toHaveBeenCalledWith({ id: "codex-models", pinned: false }))
})
