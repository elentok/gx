# Split view row order (map ticket gx:human-review-comment-and-copy/12, claim C19)

Question: does the line order of Pierre's split view (`@pierre/diffs` 1.6.4, used by `webui/src/diff/DiffBody.tsx`) match the cursor row order in `docs/specs/human-review-comment-and-copy.md` (stories 2 and 7, "Row model and cursor")?

Sources: the installed package 1.6.4, run in jsdom against the real `PatchDiff`. Every fact below marked "run" came from the probe in `Probe commands`. jsdom has no layout, so what the Person sees on screen is derived from the DOM order and the row index, not from a screenshot. Ticket 03's research (`research/pierre-keyboard-selection`, `docs/research/human-review-comment-and-copy-03-pierre-keyboard-selection.md`) is the base: its split row rule is confirmed and refined here.

## Verdict

The spec's walking rule is a valid cursor rule, but it is not Pierre's split order. It is Pierre's unified order.

- Pierre unified order: per change block, all deleted rows, then all added rows. This is exactly the spec's rule (run).
- Pierre split order: one row per old/new pair. Row i of a block holds deletion i on the left and addition i on the right. Deleted rows and added rows share rows (run).
- So `j` through d3, d4, d5, a3 (spec) goes down three split rows and then back up to the row of d3. The cursor is not "the next row down" on screen. The same happens in every block that has both deletions and additions.
- The spec's other split rules hold: a context row is one row in both columns, and the library draws the same split row span in both columns for any range (run).
- The one real defect: a controlled range in split view paints whole split rows, so the other column's cell on a paired row is marked selected too. The spec must say gx owns the tint (it already says gx draws the cursor and the range tint) and must not rely on the library's draw to show a one-side range.

## Fixture patch

One hunk, 14 old lines and 13 new lines, with every block shape (old/new numbers in brackets):

```
 c1               [1/1]
 c2               [2/2]
-d3 -d4 -d5       [3,4,5/-]   block A: 3 deletions
+a3               [-/3]       block A: 1 addition
 c6 c7            [6,7/4,5]
+x6               [-/6]       block B: additions only
 c8 c9            [8,9/7,8]
-y10              [10/-]      block C: deletions only
 c11              [11/9]
-p12 -q13         [12,13/-]   block D: 2 deletions
+r10 +s11 +t12    [-/10,11,12] block D: 3 additions
 c14              [14/13]
```

## Finding 1: a change block with unequal deletions and additions

Probe: `splitRowProbe.test.tsx`, test `split none` (and `unified none`) in `Probe commands`.

Unified (one row per line, `data-line-index="<unified>,<split>"`): block A is rows d3 `2,2`, d4 `3,3`, d5 `4,4`, a3 `5,2`. Deleted rows first, then added rows, which is the spec's rule. Block D is p12 `13,12`, q13 `14,13`, r10 `15,12`, s11 `16,13`, t12 `17,14`.

Split: the same two numbers say what the pairing is. d3 and a3 both have split index 2 (`2,2` and `5,2`). d4 is split row 3 and d5 is split row 4, and their right cells are empty. In block D, p12 and r10 share split row 12, q13 and s11 share row 13, and t12 is alone on row 14 with an empty left cell. So the on-screen order is, row by row: d3|a3, d4|-, d5|-, and p12|r10, q13|s11, -|t12.

Meaning for the spec: with "deleted rows first, then added rows" the cursor walks d3, d4, d5, a3. In split view that is row 2, 3, 4, then row 2 again. For block D it walks p12 (row 12), q13 (13), r10 (12), s11 (13), t12 (14): a zigzag. The Person sees the cursor jump back up. The order is the same in both views, as story 2 asks, but it is not the order of Pierre's split rows.

## Finding 2: deletions-only and additions-only blocks

Probe: same test, blocks B and C.

- Additions-only (x6): one split row (`8,7`). The left column holds a filler `<div>` with no `data-line-index` and no `data-line`. The unified row is `8,7` too.
- Deletions-only (y10): one split row (`11,10`). The right column holds a filler `<div>` with no `data-line-index`.
- The fillers carry no index, so a row model built from `data-line-index` never sees them. In these blocks the two orders agree: one row per line, deleted rows and added rows never share a row.

So the order differs from the cursor rule only where a block has both deletions and additions.

## Finding 3: context rows between blocks

Probe: same test.

- A context row is one row in split view and one row in unified view. `c6` is `6,5` in unified and in both split columns. The two columns show the same row index.
- The context row's `data-line` depends on the column: unified and the split right column give the new number (c6 is `4`), the split left column gives the old number (c6 is `6`).
- `getLineIndex(old 6, "deletions")` and `getLineIndex(new 4, "additions")` both return `[6,5]` (run, all 14 lines in the probe output). So for a context row either side names the same row, as ticket 03 found.
- Unified `data-line-index` counts every line (deleted and added separately). The split index counts pair rows. After a block the split index is lower than the unified index by the number of lines that were paired (c6 is `6,5`; c14 is `18,15`).
- Row order across a context row and the next block is the same in both views: context rows keep their place between blocks.

## Finding 4: what the library draws for a controlled range

Probe: `splitRowProbe.test.tsx`, tests `S1` to `S6` in both view styles. Each prints `data-selected-line` (`first`, empty for the middle, `last`) per row and column.

- Draw rule: the library marks the contiguous row span from the start row to the end row, by row index. Unified uses the unified index, split uses the split index (run, S2 and S4). A range that starts on a context row and ends on an added row draws first and last on the right rows (S1, S2). The side only picks which line number is looked up.
- S1, start on unchanged c2 (side `additions`) and end on added a3. Split: c2 is `first` in both columns, a3 is `last` in the right column, and d3 is also `last` in the left column, because d3 and a3 are the same split row. Unified draws d3, d4, d5 as middle rows between c2 and a3 (the unified span runs through all three deleted rows).
- S2, new-side c9 (new 8) to added r10 (new 10), across deleted y10 and context c11. The span runs through y10, c11 and p12. Split draws p12 `last` on the left, in the same row as r10. The range is "new side" but the library paints a deleted row (y10) and a deleted cell (p12) as part of it. This is the case the spec's line 132 wants to forbid (`j` stops at the first deleted row), so the keys never produce it. A mouse drag or a saved Comment can still pass such a range in, and the library draws it without a complaint.
- S5, new-side a3 to new 7 (c8). Split marks d3 `first`, d4, d5 and c6 and c7 in the middle, c8 `last` in the left column, plus the right column cells a3, c6, c7, x6, c8. So the left column highlights deleted lines d3 to d5 that are not part of a new-side range.
- S3, old-side d4 (old 4) to old 8 (c8), through context c6, c7 using old numbers. Both views draw it with no error. Split marks d4 `first`, d5, c6, c7 in the middle, c8 `last` on the left, and the same context rows on the right. The added rows a3 and x6 are not in the split span of S3 (a3 shares row 2, before d4; x6 is the filler row, on the right only). Unified is different: its span includes a3 (unified index 5) and x6 (index 8) as middle rows, because they sit between d4 and c8 in the unified order.
- S4, old-side y10 (old 10) to old 13 (q13), through c11 using its old number 11. Split marks the right column too: c11, r10 and s11 (`last`), because p12|r10 and q13|s11 are shared rows. Unified marks only y10, c11, p12 and q13, because r10 to t12 come after q13 in the unified order.
- S6, new-side x6 (new 6) to new 8 (c9). Right column: x6 `first`, c8, c9 `last`. Left column: c8 and c9 (`last`) are marked as the same rows. No error.

Meaning for the spec: the library draws a range by row index, not by line. Any range in split view that covers a paired row marks the other column's cell. So the spec's line 134 ("The diff library's controlled line selection draws the range") is true but the draw is too wide for one-side ranges in split view. gx must draw its own tint per cell (for example from a CSS rule on `[data-line-type]` and the row model), or accept that the other column's cell is tinted on a paired row.

## Finding 5: one row per pair, and what `data-line-index` and `getLineIndex` give

Probe: `split none`, including the `getLineIndex` table at the end of it.

- Split view has one DOM row per old/new pair in each column's `code` element, with a filler `<div>` (no `data-line-index`) where one side is empty. Both columns hold the same number of children, so the row at position i is the same visual row.
- `data-line-index="<unified>,<split>"`. The second number is the visual row of split view. Two lines have the same second number exactly when they share a split row (d3 `2,2` and a3 `5,2`).
- `FileDiff.getLineIndex(lineNumber, side)` returns `[unified, split]` and agrees with the DOM for every line in the fixture (old 1..14 on `deletions`, new 1..14 on `additions`; both rows printed in `unified none` and `split none`). It does not depend on `diffStyle`.
- So a row model can look up a line's visual row with `getLineIndex(n, side)[1]` and compare two lines to see whether they sit on one split row.

## What the spec gets wrong, and suggested wording

1. Line 129, "Row order in a change block: deleted rows first, then added rows, in both views." This is Pierre's unified order. In split view Pierre's rows are old/new pairs, so the cursor order is not the order of rows down the screen. Suggested:

   > Row order in a change block: deleted rows first, then added rows, in both views. This is the order of Unified rows. In Split view the library draws a deleted row and an added row side by side (row i of the block holds deletion i and addition i), so after the last deleted row the cursor moves back up to the first added row. The model keeps this one order for both views so that `j` and `k` do not depend on the view. The model also records each row's Split row number (`getLineIndex(line, side)[1]`) for scrolling.

2. Story 2 holds as written ("the same row order in Unified and Split view"). The words "rows" in the story and in line 129 should read "lines" or "cursor positions". In Split view one screen row can hold two cursor positions.
3. Story 7, "the cursor draws in the column of its row". True, with one addition: gx draws the cursor and the range in the cursor line's own column, and must not use the library's range draw alone, because the library marks the other column's cell on a paired row (Finding 4: S1, S4, S5). Suggested added sentence to line 134: "In Split view the library marks whole rows, so a range on one side also tints the paired cell of the other side; gx draws its own tint per cell and does not rely on the library's range draw."
4. Line 131 and 132 (range stops at a row of the other side; a new-side range from a context row above a block with deleted rows stops at the first deleted row). These stay right as cursor rules. In Split view the stop is easy to see on screen: the range cannot enter the left cell of a pair row. No change in wording, but add a test that the model's range never produces a new-side range that crosses a deleted row, because the library would draw one (S2) if a mouse drag or an old saved Comment gave it.
5. The model should carry the split row number per row. `data-line-index` is needed to scroll to a row (ticket 03, step 5), and in Split view two cursor positions share one scroll target.

No gx tool misbehaved and no gx data sources disagreed, so no follow-up was filed.

## Probe commands

The probe ran in a throwaway worktree of the repo, with the `node_modules` of a worktree that has `@pierre/diffs` 1.6.4 installed (`pnpm exec` and `pnpm run` try to install into a symlinked `node_modules`, so Vitest is started with `node` directly, as ticket 03 did). One test file, run once.

```sh
SCRATCH=<scratchpad dir>
REPO=<gx repo worktree>
DEPS=<a worktree whose webui/node_modules has @pierre/diffs 1.6.4 installed>
git -C "$REPO" worktree add -b research/human-review-split-row-order "$SCRATCH/wt-split" HEAD
ln -s "$DEPS/webui/node_modules" "$SCRATCH/wt-split/webui/node_modules"
```

Write the file below to `$SCRATCH/wt-split/webui/src/diff/splitRowProbe.test.tsx`, then run it and read the printed blocks (each starts with `### <diffStyle> | <case>`):

```sh
cd "$SCRATCH/wt-split/webui"
node ./node_modules/vitest/vitest.mjs run src/diff/splitRowProbe.test.tsx > "$SCRATCH/out.txt" 2>&1
rg -v "replaceSync|^\s*at |^$|^stdout|^stderr" "$SCRATCH/out.txt"
```

Do not commit the symlink or the probe file. Remove the worktree when done (`git -C "$REPO" worktree remove --force "$SCRATCH/wt-split"`). The `replaceSync is not a function` noise is jsdom lacking constructed stylesheets and is harmless.

`splitRowProbe.test.tsx`: the fixture patch, every row of both views with `data-line-index`, `data-line` and `data-line-type`, a `getLineIndex` table, and six controlled ranges.

```tsx
import { render, waitFor, cleanup } from "@testing-library/react"
import { PatchDiff } from "@pierre/diffs/react"
import type { FileDiff, SelectedLineRange } from "@pierre/diffs"
import { expect, test } from "vitest"

class RO {
  observe() {}
  unobserve() {}
  disconnect() {}
}
class IO {
  observe() {}
  unobserve() {}
  disconnect() {}
  takeRecords() {
    return []
  }
}
;(globalThis as unknown as Record<string, unknown>).ResizeObserver = RO
;(globalThis as unknown as Record<string, unknown>).IntersectionObserver = IO

const PATCH = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,14 +1,13 @@
 c1
 c2
-d3
-d4
-d5
+a3
 c6
 c7
+x6
 c8
 c9
-y10
 c11
-p12
-q13
+r10
+s11
+t12
 c14
`

function rows(host: HTMLElement) {
  const root = host.querySelector("diffs-container")?.shadowRoot
  const out: string[] = []
  for (const code of root?.querySelectorAll("pre > code") ?? []) {
    const kind = code.hasAttribute("data-deletions")
      ? "del-col"
      : code.hasAttribute("data-additions")
        ? "add-col"
        : "uni"
    // children[0] is the gutter, children[1] the content
    for (const el of code.children[1]?.children ?? []) {
      const e = el as HTMLElement
      if (e.getAttribute("data-line-index") == null) {
        out.push(`${kind} <${e.tagName.toLowerCase()} no-index>`)
        continue
      }
      out.push(
        `${kind} idx=${e.getAttribute("data-line-index")} line=${e.getAttribute("data-line")} type=${e.getAttribute("data-line-type")} text=${JSON.stringify((e.textContent ?? "").trim())} sel=${e.getAttribute("data-selected-line")}`,
      )
    }
  }
  return out
}

const SELS: Record<string, SelectedLineRange | null> = {
  none: null,
  "S1 new ctx c2(2) -> added a3(3)": { start: 2, side: "additions", end: 3 },
  "S2 new ctx c9(8) -> added r10(10) across deleted y10": { start: 8, side: "additions", end: 10 },
  "S3 old del d4(4) -> old del d5..: old 4..8 across ctx c6,c7,c8 (old numbers)": { start: 4, side: "deletions", end: 8 },
  "S4 old y10(10) -> old q13(13) across ctx c11 (old 11)": { start: 10, side: "deletions", end: 13 },
  "S5 new added a3(3) -> new 7 (c8 ctx, new numbers) ": { start: 3, side: "additions", end: 7 },
  "S6 new x6(6) -> new 8 (c9)": { start: 6, side: "additions", end: 8 },
}

for (const diffStyle of ["unified", "split"] as const) {
  for (const [name, sel] of Object.entries(SELS)) {
    test(`${diffStyle} ${name}`, async () => {
      let inst: FileDiff<unknown, unknown> | undefined
      const opts = {
        diffStyle,
        disableFileHeader: true,
        hunkSeparators: "simple" as const,
        onPostRender: (_n: HTMLElement, i: FileDiff<unknown, unknown>) => {
          inst = i
        },
      }
      const { container } = render(<PatchDiff patch={PATCH} options={opts} selectedLines={sel} />)
      await waitFor(() => expect(rows(container).length).toBeGreaterThan(8), { timeout: 10000 })
      await new Promise((r) => setTimeout(r, 200))
      console.log(`### ${diffStyle} | ${name}\n` + rows(container).join("\n"))
      if (name === "none") {
        const li: string[] = []
        for (let n = 1; n <= 14; n++) {
          li.push(`old ${n}: ${JSON.stringify(inst?.getLineIndex(n, "deletions"))}  new ${n}: ${JSON.stringify(inst?.getLineIndex(n, "additions"))}`)
        }
        console.log(`### ${diffStyle} getLineIndex\n` + li.join("\n"))
      }
      cleanup()
    })
  }
}
```
