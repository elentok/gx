import { expect, test } from "vitest"
import { exactCount, shortCount } from "../ui/stat-card/format"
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
const tokens = (stats: Stats) =>
  costCardProps(
    stats,
    axisOf(stats),
    "Tokens",
    (g) => g.tokens,
    (h) => h.tokens,
    { short: shortCount, exact: exactCount },
    (stamps) => (stamps ? " · stamps" : ""),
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

test("one no-data group nulls the whole day and the card is partial", () => {
  const cost = {
    groups: [
      {
        group: "Queue",
        tokens: [amount(1000), amount(0, true), amount(2000)],
        spend: [],
        harness: [],
      },
      { group: "Other", tokens: [amount(5), amount(0), amount(0)], spend: [], harness: [] },
    ],
    sources: [],
    partial: false,
  }
  const props = tokens(statsOf(cost))
  expect(props.series.map((s) => s.values)).toEqual([
    [1000, null, 2000],
    [5, null, 0],
  ])
  expect(props.headline).toBe("3K")
  expect(props.partial).toBe(true)
})

test("the Triage group has its own colour", () => {
  const cost = {
    groups: [{ group: "Triage", tokens: [amount(7)], spend: [], harness: [] }],
    sources: [],
    partial: false,
  }
  const [series] = tokens(statsOf(cost, ["a"])).series
  expect(series.color).toBe("pink")
})

test("the Chat group is named Chat and has a colour; Interactive is gone", () => {
  const cost = {
    groups: [{ group: "Chat", tokens: [amount(7)], spend: [], harness: [] }],
    sources: [],
    partial: false,
  }
  const [series] = tokens(statsOf(cost, ["a"])).series
  expect(series.label).toBe("Chat")
  expect(series.color).toBe("green")
})

test("the Judge group has a colour no other group has", () => {
  const names = ["Queue", "Design", "Triage", "Judge", "One-off", "Other"]
  const cost = {
    groups: names.map((group) => ({ group, tokens: [amount(7)], spend: [], harness: [] })),
    sources: [],
    partial: false,
  }
  const colors = tokens(statsOf(cost, ["a"])).series.map((s) => s.color)
  expect(colors[3]).toBe("sand")
  expect(new Set(colors).size).toBe(names.length)
})

test("sources dim rebuilt and stamp days and note them; live and missing stay plain", () => {
  const cost = { groups: [], sources: ["live", "rebuilt", "stamp"], partial: false }
  const props = tokens(statsOf(cost, ["a", "b", "c", "d"]))
  expect(props.dayStyles).toEqual([undefined, "dim", "dim", undefined])
  expect(props.dayNotes).toEqual([
    undefined,
    ["rebuilt from transcripts"],
    ["ticket stamps only"],
    undefined,
  ])
  expect(props.small).toBe("0/day · stamps")
})

test("each day has a total, and the harness split is omitted when both are zero", () => {
  const cost = {
    groups: [
      {
        group: "Queue",
        tokens: [amount(1), amount(0)],
        spend: [],
        harness: [{ claude: { tokens: 700, dollars: 2 }, codex: { tokens: 300, dollars: 0 } }, {}],
      },
    ],
    sources: [],
    partial: true,
  }
  const props = tokens(statsOf(cost, ["a", "b"]))
  expect(props.extraRows).toEqual([
    [
      { label: "Total", value: "1" },
      { label: "Claude", value: "700" },
      { label: "Codex", value: "300" },
    ],
    [{ label: "Total", value: "0" }],
  ])
  expect(props.partial).toBe(true)
})
