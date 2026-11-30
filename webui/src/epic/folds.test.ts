import { expect, test } from "vitest"
import type { EpicDetailRow } from "./detail"
import { type FoldItem, foldRows, toggleFold } from "./folds"

type Fold = Extract<FoldItem, { kind: "fold" }>

// A fork's id is its parent's plus one letter, as "04a" under "04". A ticket is done, unless its id
// ends in "*" (claimed) or "~" (cancelled).
function rows(ids: string, parents: Record<string, string> = {}): EpicDetailRow[] {
  return ids.split(" ").map((token) => {
    const id = token.replace(/[*~]$/, "")
    const parent = parents[id] ?? (/[a-z]$/.test(id) ? id.slice(0, -1) : undefined)
    return {
      address: `gx:e/${id}`,
      title: "t",
      rendered_status: token.endsWith("*") ? "claimed" : token.endsWith("~") ? "cancelled" : "done",
      parent: parent && `gx:e/${parent}`,
    }
  })
}

const idOf = (address: string) => address.slice("gx:e/".length)

// One line per item: the indent as dots, then the id, or the fold's state and hidden ids.
const draw = (items: FoldItem[]) =>
  items.map((item) => {
    const dots = ".".repeat(item.indent)
    if (item.kind === "row") return dots + idOf(item.row.address)
    return `${dots}${item.open ? "open" : "closed"} ${item.hidden.map(idOf).join(",")}`
  })

const folds = (items: FoldItem[]) => items.filter((i): i is Fold => i.kind === "fold")

const NONE: ReadonlySet<string> = new Set()

test.each([
  ["a run of 3 stays open", "01 02 03 04*", ["01", "02", "03", "04"]],
  ["a run of 4 hides 2", "01 02 03 04 05*", ["01", "closed 02,03", "04", "05"]],
  ["a cancelled ticket counts as closed", "01 02~ 03 04~ 05*", ["01", "closed 02,03", "04", "05"]],
  ["an unfinished ticket ends the run", "01 02 03* 04 05", ["01", "02", "03", "04", "05"]],
  [
    "a done ticket with an unfinished fork ends the run",
    "01 02 03 03a* 04 05",
    ["01", "02", "03", ".03a", "04", "05"],
  ],
  [
    "a done ticket with an unfinished fork of a fork ends the run",
    "01 02 03 03a 03aa* 04 05",
    ["01", "02", "03", ".03a", "..03aa", "04", "05"],
  ],
  [
    "the first and last keep their forks, and the count includes the hidden forks",
    "01 01a 02 02a 02aa 03 04 04a 05*",
    ["01", ".01a", "closed 02,02a,02aa,03", "04", ".04a", "05"],
  ],
  [
    "forks fold under the first and the last ticket",
    "01 01a 01b 01c 01d 02 03 04 04a 04b 04c 04d 05*",
    [
      "01",
      ".01a",
      ".closed 01b,01c",
      ".01d",
      "closed 02,03",
      "04",
      ".04a",
      ".closed 04b,04c",
      ".04d",
      "05",
    ],
  ],
  [
    "forks fold under a ticket that is not closed",
    "01* 01a 01b 01c 01d",
    ["01", ".01a", ".closed 01b,01c", ".01d"],
  ],
  [
    "forks fold at the indent cap",
    "01* 01a* 01aa* 01aaa 01aab 01aac 01aad",
    ["01", ".01a", "..01aa", "..01aaa", "..closed 01aab,01aac", "..01aad"],
  ],
])("foldRows: %s", (_name, ids, want) => {
  expect(draw(foldRows(rows(ids), NONE))).toEqual(want)
})

test("a finished epic returns every row and no fold item", () => {
  const items = foldRows(rows("01 02 02a 03~ 04 05"), NONE)
  expect(draw(items)).toEqual(["01", "02", ".02a", "03", "04", "05"])
})

test("a row whose parent is not in the epic is top level", () => {
  expect(draw(foldRows(rows("01* 02", { "02": "99" }), NONE))).toEqual(["01", "02"])
})

test("a fold is keyed by the first sibling of its run", () => {
  expect(folds(foldRows(rows("01 02 03 04 05*"), NONE))[0].key).toBe("gx:e/01")
})

// 01 and 05 frame the outer run; the hidden 03 has a run of closed forks of its own.
const NESTED = "01 02 03 03a 03b 03c 03d 04 05 06*"
const NESTED_SHUT = ["01", "closed 02,03,03a,03b,03c,03d,04", "05", "06"]
const NESTED_OUTER = [
  "01",
  "open 02,03,03a,03b,03c,03d,04",
  "02",
  "03",
  ".03a",
  ".closed 03b,03c",
  ".03d",
  "04",
  "05",
  "06",
]

test("opening the outer fold leaves the nested fold closed, and closing it closes both", () => {
  const list = rows(NESTED)
  const shut = foldRows(list, NONE)
  expect(draw(shut)).toEqual(NESTED_SHUT)

  const outer = toggleFold(NONE, folds(shut)[0])
  const opened = foldRows(list, outer)
  expect(draw(opened)).toEqual(NESTED_OUTER)
  expect([...outer].map(idOf)).toEqual(["02", "03", "03a", "03d", "04"])
  // An open fold still says what one click on it would reveal, with the nested folds closed.
  expect(folds(opened)[0].reveals).toEqual([...outer])

  const both = toggleFold(outer, folds(opened)[1])
  const bothOpen = foldRows(list, both)
  expect(folds(bothOpen).map((f) => f.open)).toEqual([true, true])
  expect(folds(bothOpen)[0].reveals).toEqual([...outer])

  const closed = toggleFold(both, folds(bothOpen)[0])
  expect(closed.size).toBe(0)
  expect(draw(foldRows(list, closed))).toEqual(NESTED_SHUT)
})

test("closing the nested fold leaves the outer one open", () => {
  const list = rows(NESTED)
  const outer = toggleFold(NONE, folds(foldRows(list, NONE))[0])
  const both = toggleFold(outer, folds(foldRows(list, outer))[1])
  const back = toggleFold(both, folds(foldRows(list, both))[1])
  expect(draw(foldRows(list, back))).toEqual(NESTED_OUTER)
})

test("toggleFold does not change its argument", () => {
  const revealed = new Set<string>()
  const list = rows("01 02 03 04 05*")
  const opened = toggleFold(revealed, folds(foldRows(list, revealed))[0])
  toggleFold(opened, folds(foldRows(list, opened))[0])
  expect(revealed.size).toBe(0)
  expect(opened.size).toBe(2)
})

test.each([
  [
    "the run grows",
    "01 02 03 04 05*",
    "01 02 03 04 05 06*",
    ["01", "open 02,03,04", "02", "03", "04", "05", "06"],
  ],
  [
    "five hidden tickets become four",
    "01 02 03 04 05 06 07 08*",
    "01 02 03 04 05 06 07* 08*",
    ["01", "open 02,03,04,05", "02", "03", "04", "05", "06", "07", "08"],
  ],
])("an open fold stays open when %s", (_name, before, after, want) => {
  const revealed = toggleFold(NONE, folds(foldRows(rows(before), NONE))[0])
  expect(draw(foldRows(rows(after), revealed))).toEqual(want)
})

test("an open fold stays open when its run joins another", () => {
  const split = rows("01 02 03 04 05* 06 07 08 09")
  const revealed = toggleFold(NONE, folds(foldRows(split, NONE))[1])
  const joined = foldRows(rows("01 02 03 04 05 06 07 08 09 10*"), revealed)
  expect(folds(joined).map((f) => [f.open, f.hidden.length])).toEqual([[true, 7]])
})
