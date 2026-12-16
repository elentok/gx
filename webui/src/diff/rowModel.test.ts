// @vitest-environment node
import { describe, expect, it } from "vitest"

import {
  MAX_RANGE_ROWS,
  annotationRows,
  buildModel,
  buildRows,
  clampHead,
  growRange,
  nearestRow,
  rangeLines,
  rangeSide,
  walk,
  type Row,
} from "./rowModel"

const BLOCK = ["@@ -1,4 +1,5 @@", " c1", "-d2", "-d3", "+a2", "+a3", "+a4", " c5"].join("\n")
const build = (patch: string, extra: object = {}) =>
  buildRows({ file: "f.ts", part: 0, patch, ...extra })
const shape = (rows: Row[]) =>
  rows.map((r) => `${r.kind[0]}${r.oldLine ?? "-"}/${r.newLine ?? "-"}`)
const ALL = { fromStart: 1000, fromEnd: 0 }

describe("cursor order", () => {
  it("lists deleted rows before added rows, with the same order in Unified and Split", () => {
    const rows = build(BLOCK)

    expect(rows.map((r) => r.kind)).toEqual([
      "context",
      "deleted",
      "deleted",
      "added",
      "added",
      "added",
      "context",
    ])
    expect(shape(rows)).toEqual(["c1/1", "d2/-", "d3/-", "a-/2", "a-/3", "a-/4", "c4/5"])
  })

  it("gives each row a Split row number, shared by a deleted and an added line drawn side by side", () => {
    const rows = build(BLOCK)

    expect(rows.map((r) => r.splitRow)).toEqual([0, 1, 2, 1, 2, 3, 4])
    expect(rows[1].splitRow).toBe(rows[3].splitRow)
    expect(rows[1]).not.toBe(rows[3])
  })

  it("gives each row its hunk index, and an expanded gap row its gap index", () => {
    const patch = "@@ -1,1 +1,1 @@\n a\n@@ -9,1 +9,1 @@\n b\n"
    const rows = buildRows({
      file: "f",
      part: 0,
      patch,
      expandedGaps: new Map([[1, ALL]]),
      newLineCount: 9,
    })
    expect(rows.map((r) => [r.gap, r.hunk])).toEqual([
      ["none", 0],
      ["expanded", 1],
      ["expanded", 1],
      ["expanded", 1],
      ["expanded", 1],
      ["expanded", 1],
      ["expanded", 1],
      ["expanded", 1],
      ["none", 1],
    ])
  })

  it("restarts numbers at each hunk and ignores the no-newline marker", () => {
    const rows = build(
      [
        "@@ -1,1 +1,1 @@",
        "-a",
        "\\ No newline at end of file",
        "+b",
        "@@ -10,1 +10,1 @@",
        " x",
      ].join("\n"),
    )

    expect(shape(rows)).toEqual(["d1/-", "a-/1", "c10/10"])
  })
})

describe("ranges", () => {
  it("has the new side from a context row and the old side from a deleted row", () => {
    const rows = build(BLOCK)

    expect(rangeSide(rows[0])).toBe("new")
    expect(rangeSide(rows[1])).toBe("old")
    expect(rangeSide(rows[3])).toBe("new")
  })

  it("lets an old-side range pass a context row with its old number and stop at the first added row", () => {
    const rows = build(["@@ -1,4 +1,3 @@", " c1", " c2", "-d3", "-d4", "+a3"].join("\n"))
    const anchor = 3
    let head = anchor

    head = growRange(rows, anchor, head, -1)!
    head = growRange(rows, anchor, head, -1)!
    head = growRange(rows, anchor, head, -1)!

    expect(rangeLines(rows, anchor, head)).toEqual({ side: "old", start: 1, end: 4 })
    expect(growRange(rows, anchor, anchor, 1)).toBeNull()
  })

  it("stops a new-side range from a context row at the first deleted row", () => {
    const rows = build(["@@ -1,3 +1,3 @@", " c1", "-d2", "+a2", " c3"].join("\n"))

    expect(growRange(rows, 0, 0, 1)).toBeNull()
  })

  it("never lets a new-side range hold a deleted row, over several change blocks", () => {
    const rows = build(
      [
        "@@ -1,9 +1,9 @@",
        " c1",
        "+a2",
        "-d2",
        " c3",
        "-d4",
        "+a4",
        "+a5",
        " c6",
        "-d7",
        " c8",
      ].join("\n"),
    )

    rows.forEach((r, anchor) => {
      if (r.kind === "deleted") return
      for (const dir of [1, -1] as const) {
        let head = anchor
        for (
          let next = growRange(rows, anchor, head, dir);
          next !== null;
          next = growRange(rows, anchor, head, dir)
        ) {
          head = next
          expect(rows[head].kind).not.toBe("deleted")
        }
      }
    })
  })

  it("never leaves its part", () => {
    const rows = buildModel([
      { file: "f.ts", part: 0, patch: "@@ -1,2 +1,2 @@\n c1\n c2" },
      { file: "f.ts", part: 1, patch: "@@ -1,2 +1,2 @@\n c1\n c2" },
    ])

    expect(growRange(rows, 0, 1, 1)).toBeNull()
    expect(growRange(rows, 2, 2, -1)).toBeNull()
    expect(walk(rows, 1, 1)).toBe(2)
  })

  it("stops at 200 rows in both directions", () => {
    const patch = [
      "@@ -1,300 +1,300 @@",
      ...Array.from({ length: 300 }, (_, i) => ` l${i + 1}`),
    ].join("\n")
    const rows = build(patch)

    expect(growRange(rows, 0, MAX_RANGE_ROWS - 2, 1)).toBe(MAX_RANGE_ROWS - 1)
    expect(growRange(rows, 0, MAX_RANGE_ROWS - 1, 1)).toBeNull()
    expect(growRange(rows, 299, 299 - (MAX_RANGE_ROWS - 2), -1)).toBe(299 - (MAX_RANGE_ROWS - 1))
    expect(growRange(rows, 299, 299 - (MAX_RANGE_ROWS - 1), -1)).toBeNull()
    expect(clampHead(rows, 0, 250)).toBe(MAX_RANGE_ROWS - 1)
  })
})

describe("gaps", () => {
  const PATCH = ["@@ -1,1 +1,1 @@", " a", "@@ -5,1 +5,1 @@", " e"].join("\n")

  it("gives a collapsed gap no row, so walking skips it", () => {
    const rows = build(PATCH)

    expect(shape(rows)).toEqual(["c1/1", "c5/5"])
    expect(walk(rows, 0, 1)).toBe(1)
  })

  it("gives an expanded gap rows", () => {
    const rows = build(PATCH, { expandedGaps: new Map([[1, ALL]]) })

    expect(shape(rows)).toEqual(["c1/1", "c2/2", "c3/3", "c4/4", "c5/5"])
    expect(rows[1].gap).toBe("expanded")
  })

  it("gives a gap only the lines revealed from its start and from its end", () => {
    const rows = build(PATCH, { expandedGaps: new Map([[1, { fromStart: 1, fromEnd: 1 }]]) })

    expect(shape(rows)).toEqual(["c1/1", "c2/2", "c4/4", "c5/5"])
  })

  it("opens a gap of more than one chunk in chunks, and never repeats a line", () => {
    const patch = "@@ -1,1 +1,1 @@\n a\n@@ -251,1 +251,1 @@\n b"
    const gapRows = (region: object) =>
      build(patch, { expandedGaps: new Map([[1, region]]) }).filter((r) => r.gap === "expanded")

    expect(gapRows({ fromStart: 100, fromEnd: 0 })).toHaveLength(100)
    expect(gapRows({ fromStart: 100, fromEnd: 100 })).toHaveLength(200)
    expect(gapRows({ fromStart: 200, fromEnd: 100 })).toHaveLength(249)
    expect(gapRows({ fromStart: 0, fromEnd: 100 })[0].newLine).toBe(151)
  })

  it("has no last-line row in a collapsed trailing gap until it is expanded", () => {
    const collapsed = build(PATCH, { newLineCount: 8 })
    const expanded = build(PATCH, { newLineCount: 8, expandedGaps: new Map([[2, ALL]]) })

    expect(collapsed.at(-1)?.newLine).toBe(5)
    expect(expanded.at(-1)?.newLine).toBe(8)
    expect(expanded.at(-1)?.oldLine).toBe(8)
  })

  it("expands the leading gap", () => {
    const rows = build("@@ -3,1 +3,1 @@\n c", { expandedGaps: new Map([[0, ALL]]) })

    expect(shape(rows)).toEqual(["c1/1", "c2/2", "c3/3"])
  })
})

describe("binary files", () => {
  it("gives no rows", () => {
    expect(build(BLOCK, { binary: true })).toEqual([])
  })
})

describe("refetch", () => {
  const rows = build(["@@ -1,4 +1,4 @@", " c1", "-d2", "+a2", "-d3", "+a3", " c4"].join("\n"))

  it("picks the nearest row on the same side when the old row is gone", () => {
    const old = build("@@ -10,1 +10,1 @@\n-x\n+y")

    expect(nearestRow(old, "old", 12)).toBe(0)
    expect(nearestRow(old, "new", 7)).toBe(1)
    expect(nearestRow(rows, "old", 3)).toBe(2)
    expect(nearestRow(rows, "new", 9)).toBe(5)
  })

  it("returns -1 for an empty model", () => {
    expect(nearestRow([], "new", 1)).toBe(-1)
  })
})

describe("annotations", () => {
  it("reports the rows that hold an annotation", () => {
    const rows = build(BLOCK)

    expect(
      annotationRows(rows, [
        { side: "old", line: 2 },
        { side: "new", line: 4 },
        { side: "new", line: 99 },
      ]),
    ).toEqual([1, 5])
  })
})
