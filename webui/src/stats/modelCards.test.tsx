import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import type { StatsTokenSpendDay } from "../generated/server"
import { modelColors } from "./modelCards"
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

test("the pie and its list split the whole range by model, biggest first, without $0 models", async () => {
  render()
  const card = await cardEl(CLAUDE)
  expect(card.textContent).toContain("$10.00")
  expect(card.textContent).toContain("partial")
  expect(legendOf(card)).toEqual(["Opus 5.6 60.0%", "Haiku 4.5 20.0%", "Unknown 20.0%"])
  const pie = within(card).getByRole("group", { name: `${CLAUDE}, whole range` })
  expect(
    within(pie)
      .getAllByRole("button")
      .map((s) => s.getAttribute("aria-label")),
  ).toEqual(["Opus 5.6: $6.00 (60.0%)", "Haiku 4.5: $2.00 (20.0%)", "Unknown: $2.00 (20.0%)"])
  expect(legendOf(await cardEl(CODEX))).toEqual(["GPT 6.2 Sol 100.0%"])
})

test.each([
  ["hover", (el: Element) => fireEvent.pointerMove(el)],
  ["focus", (el: Element) => fireEvent.focus(el)],
  ["tap", (el: Element) => fireEvent.click(el)],
  ["Enter", (el: Element) => fireEvent.keyDown(el, { key: "Enter" })],
])("a pie slice shows its details on %s", async (_name, act) => {
  render()
  act(within(await cardEl(CLAUDE)).getByRole("button", { name: /^Opus 5.6/ }))
  await waitFor(() => expect(screen.getByRole("tooltip").textContent).toBe("Opus 5.6$6.00 (60.0%)"))
})

test("the daily bars give each day's shares and mark partial and missing days", async () => {
  render()
  const card = await cardEl(CLAUDE)
  expect(dayTip(card, days[0])).toBe(
    `${days[0]}Opus 5.6: $6.00 (85.7%)Haiku 4.5: $1.00 (14.3%)Total: $7.00`,
  )
  expect(dayTip(card, days[1])).toBe(
    `${days[1]}Haiku 4.5: $1.00 (33.3%)Unknown: $2.00 (66.7%)Total: $3.00Incomplete coverage`,
  )
  expect(card.querySelector('[data-bar="1"]')?.getAttribute("data-style")).toBe("dim")
  expect(dayTip(card, days[2])).toBe(`${days[2]}no dataUsage unavailable`)
  expect(card.querySelector('[data-bar="2"]')).toBeNull()
})

test("a model has one color in the pie, the list and the bars", async () => {
  render()
  const card = await cardEl(CLAUDE)
  const slice = within(card).getByRole("button", { name: /^Opus 5.6/ })
  const swatch = within(card).getByRole("list", { name: "Legend" }).querySelector("span")!
  const color = card.querySelector('[data-series="Opus 5.6"]')!.getAttribute("fill")
  expect(slice.style.fill).toBe(color)
  expect(swatch.style.background).toBe(color)
})

test("older models in a longer range leave the newer models' colors alone", () => {
  const short = ["Opus 5.6", "Sonnet 5.6", "Haiku 5.5", "Unknown"]
  const before = modelColors(short)
  const after = modelColors(["Opus 4.7", "Haiku 4.5", "Sonnet 5", "Opus 5", ...short])
  for (const name of short) expect(after.get(name), name).toBe(before.get(name))
  expect(new Set(after.values()).size).toBe(after.size)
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
