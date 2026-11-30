import { expect, test } from "vitest"
import type { EpicDetail, EpicDetailRow } from "./detail"
import {
  cardLook,
  type CardLook,
  cardMeta,
  designStatParts,
  loopStatParts,
  indentRows,
  rowChips,
  rowContext,
} from "./rows"

const detailOf = (kind: EpicDetail["kind"], rows: EpicDetailRow[]): EpicDetail => ({
  address: "gx:e",
  kind,
  summary: "",
  done: 0,
  total: rows.length,
  agent_time: 0,
  cost_total: 0,
  stats: {},
  rows,
  queueable: false,
  queued: false,
})

const row = (over: Partial<EpicDetailRow>): EpicDetailRow => ({
  address: "gx:e/03",
  title: "t",
  rendered_status: "open",
  ...over,
})
const NOW = Date.parse("2026-01-01T00:10:00Z")

test.each([
  ["waiting, follows the default", { harness_note: "follows default" }, undefined],
  [
    "waiting, pinned",
    { harness: "codex", harness_note: "pinned" },
    { harness: "codex", tierLabel: "", model: "", effort: "", note: "pinned" },
  ],
  [
    "running",
    {
      rendered_status: "claimed",
      harness: "claude",
      tier: "worker",
      model: "claude-sonnet-5-5",
      effort: "medium",
    },
    {
      harness: "claude",
      tierLabel: "Worker",
      model: "Claude Sonnet 5.5",
      effort: "medium",
      note: "",
    },
  ],
  [
    "running, no model yet",
    { rendered_status: "claimed", harness: "claude", tier: "worker" },
    { harness: "claude", tierLabel: "Worker", model: "Claude CLI default", effort: "", note: "" },
  ],
  ["a done row", { rendered_status: "done", harness: "codex", harness_note: "pinned" }, undefined],
  ["a map row with no fields", {}, undefined],
])("rowChips: %s", (_name, over, want) => {
  expect(rowChips(row(over))).toEqual(want)
})

test.each([
  ["an open row with no blockers", { rendered_status: "open" }, "ready"],
  ["a blocked row", { rendered_status: "blocked", blockers: ["01", "02"] }, "after 01 and 02"],
  [
    "a row blocked by three",
    { rendered_status: "blocked", blockers: ["01", "02", "03"] },
    "after 01, 02 and 03",
  ],
  [
    "a row blocked by more than three",
    { rendered_status: "blocked", blockers: ["01", "02", "03", "04", "05"] },
    "after 01, 02, 03 + 2 more",
  ],
  [
    "a paused row keeps its reason and no link word",
    { rendered_status: "paused", reason: "needs a person" },
    "paused · needs a person",
  ],
  ["a failed row", { rendered_status: "error" }, "error"],
  [
    "a running row",
    { rendered_status: "claimed", elapsed: 180, cost: 0.4 },
    "running · 3m · $0.40",
  ],
  ["a running row without cost", { rendered_status: "claimed", elapsed: 180 }, "running · 3m"],
  [
    "a done row",
    { rendered_status: "done", elapsed: 300, cost: 1.5, parent: "gx:e/07" },
    "5m · $1.50",
  ],
  ["a cancelled row", { rendered_status: "cancelled", elapsed: 300, cost: 1.5 }, "cancelled"],
  [
    "an open row that went back with time and cost",
    { rendered_status: "open", elapsed: 300, cost: 1.5 },
    "ready",
  ],
  [
    "a blocked row that went back with time and cost",
    { rendered_status: "blocked", blockers: ["01"], elapsed: 300, cost: 1.5 },
    "after 01",
  ],
  ["an open row that has blockers", { rendered_status: "open", blockers: ["01"] }, "after 01"],
  ["a blocked row with no blockers", { rendered_status: "blocked" }, "blocked"],
  [
    "a running Codex row",
    { rendered_status: "claimed", elapsed: 180, harness: "codex" },
    "running · 3m · —",
  ],
  [
    "a running Claude row",
    { rendered_status: "claimed", elapsed: 180, harness: "claude", cost: 0.4 },
    "running · 3m · $0.40",
  ],
  [
    "a done row that had Codex",
    { rendered_status: "done", elapsed: 180, cost: 0.4, had_codex: true },
    "3m · —",
  ],
  [
    "a needs-answer row",
    { rendered_status: "needs-answer", needs_answer: true, elapsed: 90, cost: 1.5 },
    "needs answer",
  ],
  [
    "a needs-repair row",
    { rendered_status: "needs-repair", reason: "Run failed" },
    "needs-repair · Run failed",
  ],
] as [string, Partial<EpicDetailRow>, string][])("loop meta of %s", (_n, over, text) => {
  const r = row(over)
  expect(cardMeta(r, rowContext(detailOf("loop", [r]), NOW))).toBe(text)
})

test.each([
  ["ready", { type: "prototype" }, false, "prototype · ready"],
  [
    "blocked",
    { type: "grilling", rendered_status: "blocked", blockers: ["04"] },
    false,
    "grilling · after 04",
  ],
  [
    "needs answer",
    { type: "spec", rendered_status: "needs-answer", needs_answer: true },
    false,
    "needs answer",
  ],
  [
    "a running row with a live session",
    { type: "spec", rendered_status: "claimed", claimed_at: "2026-01-01T00:00:00Z" },
    true,
    "spec · running · 10m",
  ],
  [
    "a running row with no live session",
    { type: "spec", rendered_status: "claimed", claimed_at: "2026-01-01T00:00:00Z" },
    false,
    "spec · running",
  ],
] as [string, Partial<EpicDetailRow>, boolean, string][])(
  "Design meta of %s",
  (_n, over, live, text) => {
    const r = row(over)
    expect(cardMeta(r, rowContext(detailOf("map", [r]), NOW, live))).toBe(text)
  },
)

test.each([
  [
    "an asking row",
    { needs_answer: true, question: "Which?" },
    { kind: "note", text: "Which?", answerPath: "/t/gx:e/03" },
  ],
  ["a needs-repair row", { rendered_status: "needs-repair" }, { kind: "note", fix: true }],
  ["a running row", { rendered_status: "claimed" }, { kind: "link" }],
] as [string, Partial<EpicDetailRow>, CardLook][])("card look of %s", (_n, over, look) => {
  expect(cardLook(row(over))).toEqual(look)
})

const draftImpl = (rows: EpicDetailRow[]): EpicDetail => ({
  ...detailOf("loop", rows),
  address: "gx:e-impl",
  draft: true,
  state: "waiting",
})
const nOf = (n: number, status = "open") =>
  Array.from({ length: n }, (_, i) => row({ address: `gx:e-impl/${i}`, rendered_status: status }))
const PUBLISHING = { text: "Publishing tickets", bright: true }

test.each([
  ["no rows", [], [PUBLISHING]],
  ["one row", nOf(1), [PUBLISHING, { text: "1 ticket so far" }]],
  ["seven rows", nOf(7), [PUBLISHING, { text: "7 tickets so far" }]],
  [
    "cancelled rows left out",
    [...nOf(2), ...nOf(3, "cancelled")],
    [PUBLISHING, { text: "2 tickets so far" }],
  ],
] as [string, EpicDetailRow[], unknown[]][])("a draft -impl epic with %s", (_n, rows, parts) => {
  expect(
    loopStatParts({ ...draftImpl(rows), wall_clock: 60, cost_total: 2, agent_time: 30 }),
  ).toEqual(parts)
})

test("a finished epic reads Merged, in the done tone", () => {
  expect(loopStatParts({ ...detailOf("loop", []), state: "finished" })[0]).toEqual({
    text: "Merged",
    tone: "done",
  })
})

test("the Design step part is bright and has no tone", () => {
  const d = {
    ...detailOf("map", []),
    steps: [{ step: "spec", label: "spec", state: "current" }],
  } as unknown as EpicDetail
  expect(designStatParts(d, false, NOW)[0]).toEqual({ text: "spec", bright: true })
})

const fork = (id: string, parent?: string) =>
  row({ address: `gx:e/${id}`, parent: parent && `gx:e/${parent}` })

test.each([
  [
    "keeps the input order",
    [fork("10"), fork("02"), fork("09")],
    [
      ["10", 0],
      ["02", 0],
      ["09", 0],
    ],
  ],
  [
    "indents a three-level fork, capped at 2",
    [fork("01"), fork("02", "01"), fork("03", "02"), fork("04", "03")],
    [
      ["01", 0],
      ["02", 1],
      ["03", 2],
      ["04", 2],
    ],
  ],
  ["puts a row with an unknown parent at the top level", [fork("02", "99")], [["02", 0]]],
])("indentRows %s", (_n, rows, want) => {
  expect(indentRows(rows).map((r) => [r.row.address.slice("gx:e/".length), r.indent])).toEqual(want)
})
