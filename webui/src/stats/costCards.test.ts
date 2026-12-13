import { expect, test } from "vitest"
import { exactCount, exactMoney, shortCount, shortMoney } from "../ui/stat-card/format"
import { costCardProps, formatDuration, groupSpendCard } from "./costCards"
import { axisOf, type Stats } from "./stats"

test("formatDuration carries rounded-up minutes into hours", () => {
  expect(formatDuration(255570)).toBe("71h 0m")
  expect(formatDuration(3600 + 29 * 60)).toBe("1h 29m")
  expect(formatDuration(3599)).toBe("1h 0m")
  expect(formatDuration(3510)).toBe("59m")
})

const amount = (value: number, no_data = false) => ({ value, no_data })
const statsOf = (cost: unknown, days = ["a", "b", "c"]) => ({ days, cost }) as unknown as Stats

type Day = { claude?: string; codex?: string; no_bar?: boolean; incomplete?: string[] }
const seen: Day = { claude: "observed", codex: "observed" }
const spendStatsOf = (
  groups: unknown[],
  days: Day[],
  unassigned?: { tokens: number; dollars: number },
) =>
  ({
    days: days.map((_, i) => String(i)),
    tokens_spend: { days, groups, unassigned },
  }) as unknown as Stats
const group = (
  name: string,
  tokens: number[],
  harness: Record<string, { tokens: number; dollars: number }>[] = [],
) => ({
  group: name,
  tokens: tokens.map((value) => amount(value)),
  spend: tokens.map((value) => amount(value / 100)),
  harness,
})
const tokens = (stats: Stats, project = "") =>
  costCardProps(
    stats,
    axisOf(stats),
    "Tokens",
    (g) => g.tokens,
    (h) => h.tokens,
    { short: shortCount, exact: exactCount },
    project,
  )
const spend = (stats: Stats) =>
  costCardProps(
    stats,
    axisOf(stats),
    "Spend (est.)",
    (g) => g.spend,
    (h) => h.dollars,
    { short: shortMoney, exact: exactMoney },
    "",
  )

test.each(["One-off", "Judge"] as const)("%s spend keeps missing prices distinct", (group) => {
  const stats = statsOf(
    {
      groups: [
        {
          group: group === "Judge" ? "One-off" : "Judge",
          spend: [amount(90)],
          harness: [{ claude: { tokens: 100, dollars: 90 } }],
        },
        {
          group,
          spend: [amount(0), amount(3), amount(2), amount(0)],
          harness: [
            {},
            { claude: { tokens: 10, dollars: 1 }, codex: { tokens: 20, dollars: 2 } },
            { claude: { tokens: 20, dollars: 2 }, codex: { tokens: 10, dollars: 0 } },
            {},
          ],
        },
      ],
      sources: ["stamp", "rebuilt", "live", "live"],
      partial: true,
    },
    ["a", "b", "c", "d"],
  )
  const card = groupSpendCard(stats, axisOf(stats), group)

  expect(card.headline).toBe("$5.00")
  expect(card.partial).toBe(true)
  expect(card.series.map((entry) => [entry.key, entry.values])).toEqual([
    ["claude", [null, 1, 2, 0]],
    ["codex", [null, 2, null, 0]],
  ])
  expect(card.dayStyles).toEqual([undefined, "dim", undefined, undefined])
  expect(card.dayNotes?.[2]).toEqual(["Codex usage has no recorded price"])
})

test("a day has no bar only when both harnesses are unavailable", () => {
  const stats = spendStatsOf(
    [group("Queue", [1000, 7, 2000])],
    [seen, { claude: "unavailable", codex: "unavailable", no_bar: true }, seen],
  )
  const props = tokens(stats)
  expect(props.series.map((s) => s.values)).toEqual([[1000, null, 2000]])
  expect(props.headline).toBe("3K")
  expect(props.partial).toBe(true)
})

test("a partial or mixed day keeps lighter bars and a note naming the harness with the gap", () => {
  const stats = spendStatsOf(
    [group("Queue", [5, 6, 7])],
    [
      seen,
      { claude: "observed", codex: "partial", incomplete: ["codex"] },
      { claude: "unavailable", codex: "observed", incomplete: ["claude"] },
    ],
  )
  const props = tokens(stats)
  expect(props.series[0].values).toEqual([5, 6, 7])
  expect(props.dayStyles).toEqual([undefined, "dim", "dim"])
  expect(props.dayNotes).toEqual([
    undefined,
    ["may be incomplete: Codex"],
    ["may be incomplete: Claude"],
  ])
  expect(props.partial).toBe(true)
})

test("days with full coverage are plain and the card is not partial", () => {
  const props = tokens(spendStatsOf([group("Queue", [5, 6])], [seen, seen]))
  expect(props.dayStyles).toEqual([undefined, undefined])
  expect(props.dayNotes).toEqual([undefined, undefined])
  expect(props.partial).toBe(false)
})

test("Tokens sums what the server gives and Spend (est.) the stored dollars", () => {
  const stats = spendStatsOf([group("Queue", [1000, 500])], [seen, seen])
  expect(tokens(stats).headline).toBe("1.5K")
  expect(spend(stats).headline).toBe("$15.00")
})

test("the Triage group has its own colour", () => {
  const [series] = tokens(spendStatsOf([group("Triage", [7])], [seen])).series
  expect(series.color).toBe("pink")
})

test("the Chat group is named Chat and has a colour; Interactive is gone", () => {
  const [series] = tokens(spendStatsOf([group("Chat", [7])], [seen])).series
  expect(series.label).toBe("Chat")
  expect(series.color).toBe("green")
})

test("the Judge group has a colour no other group has", () => {
  const names = ["Queue", "Design", "Triage", "Judge", "One-off", "Other"]
  const groups = names.map((name) => group(name, [7]))
  const colors = tokens(spendStatsOf(groups, [seen])).series.map((s) => s.color)
  expect(colors[3]).toBe("sand")
  expect(new Set(colors).size).toBe(names.length)
})

test("only the groups the server sends are drawn", () => {
  const props = tokens(spendStatsOf([group("Chat", [7])], [seen]))
  expect(props.series.map((s) => s.label)).toEqual(["Chat"])
})

test("each day has a total, and the harness split is omitted when both are zero", () => {
  const stats = spendStatsOf(
    [
      group(
        "Queue",
        [1, 0],
        [{ claude: { tokens: 700, dollars: 2 }, codex: { tokens: 300, dollars: 0 } }, {}],
      ),
    ],
    [seen, seen],
  )
  expect(tokens(stats).extraRows).toEqual([
    [
      { label: "Total", value: "1" },
      { label: "Claude", value: "700" },
      { label: "Codex", value: "300" },
    ],
    [{ label: "Total", value: "0" }],
  ])
})

test("a picked project shows an Unassigned line, never a bar; All projects has none", () => {
  const stats = spendStatsOf([group("Queue", [10])], [seen], { tokens: 40, dollars: 1 })
  const picked = tokens(stats, "gx")
  expect(picked.series.map((s) => s.label)).toEqual(["Queue"])
  expect(picked.headline).toBe("10")
  expect(picked.small).toBe("10/day · Unassigned 40")
  expect(picked.extraRows?.[0]).toContainEqual({ label: "Unassigned (whole range)", value: "40" })
  const all = tokens(stats)
  expect(all.small).toBe("10/day")
  expect(JSON.stringify(all.extraRows)).not.toContain("Unassigned")
})
