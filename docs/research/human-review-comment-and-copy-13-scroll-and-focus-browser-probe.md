# Cursor scroll and textarea focus in a real browser (map ticket gx:human-review-comment-and-copy/13)

Question: do the two behaviours the spec rests on hold in Chromium with `@pierre/diffs` 1.6.4? C18: the two-step scroll (Pierre `getLinePosition` plus `Virtualizer.scrollTo`, then `scrollIntoView({ block: "nearest" })`) keeps the cursor row in view. C16: a `<textarea>` inside a `renderAnnotation` node takes focus, typing and clicks. Earlier probes: `docs/research/human-review-comment-and-copy-10-cursor-scroll-into-view.md` (branch `research/human-review-cursor-scroll`) and `docs/research/human-review-comment-and-copy-03-pierre-keyboard-selection.md` (branch `research/pierre-keyboard-selection`).

Sources: `@pierre/diffs` 1.6.4 `dist/` (paths below are relative to `node_modules/@pierre/diffs/dist/`), gx `webui/src/diff/`, and the probe runs in `Probe commands`. Facts marked "run" came from the browser. Facts marked "source" were read from code only.

## Verdict

| Case | Result | Measured (run) |
| --- | --- | --- |
| C18 (a) row next to an open comment box (annotation row) | PASS with both steps and the padding | 13 jumps around a 150 px composer and a 60 px card. Step 1 alone: 12 of 13 (the row under the composer ended 3 px below the box). Both steps: 13 of 13. Pane shorter than the box: both steps without padding 11 of 13 (2 upward jumps under the path header), with padding 13 of 13. |
| C18 (b) trailing collapsed gap | PASS for rows that exist, FAIL for a cursor on a gap line | Last row before the gap, rows before and after it, and the end of file after the gap is expanded: all visible (hdr 40 and 400). A cursor on a gap line has no row: nothing is drawn or scrolled to, in the patch-only state and after the blobs load. The spec's "gaps skipped" is required, and `isLineRenderable` cannot be trusted for it. |
| C18 (c) narrowed parts, a second part below | PASS with the padding | 11 jumps over two large parts: 11 of 11 with the padding, 8 of 11 without it (3 upward jumps under the path header). Each part has its own instance, host and `Virtualizer`. |
| C18 (d) worktree refetch with the cursor on a row | FAIL as the spec words it ("cursor stays") | The refetched patch remounts the diff body: the box and pane scroll tops go to 0 and the library selection is gone. The cursor row is not in view until the page runs the scroll again. After the page re-runs the two steps: 4 of 4 visible. |
| C18 (e) no-wrap file that scrolls sideways | FAIL on the horizontal side effect, PASS vertically | `scrollIntoView` moves the code scroller sideways by the gutter width (scrollLeft 0 to 55), which hides the first 47 px (about 6 characters) of every line under the sticky line-number gutter. `scroll-padding-left` equal to the gutter width keeps scrollLeft at 0. A reviewer's own sideways scroll (600 px) is kept by all later jumps. |
| `scroll-padding-top` equal to the path header height | Fixes every upward jump | Each case below lists the count without and with it. Never harmful. |
| C16 textarea focus, typing, click | PASS | Focus, typing (`j`, `k`, `v`, `J`, space, Enter), `Esc`, `Ctrl+Enter`, click, double click and clicks beside it all reach the textarea. The library does not take keys or focus. |
| C16 on a large (virtualized) file | FAIL for focus when the annotated row leaves the drawn window | The textarea keeps its text but loses focus once the cursor moves about 300 or more lines away, or the box is wheel-scrolled away. Focus does not come back by itself. A file that is not virtualized keeps focus in every move. |

## Setup that was run

- Not run on the `epic-diff` fixture. Reasons: its `src/gen/big.go` is a new file (`A` in the range, one 5000-line hunk, no unchanged gaps; `testutil/gxfixture/spec/epicdiff/epicdiff.go:262`, `testutil/gxfixture/webflows/epicdiff_test.go:144`), so it has no gap and no worktree; the product has no `renderAnnotation`, no cursor and no hook to reach the library instances (the same reason as in ticket 10). A probe page was used instead. It mounts the real `DiffFileCard`, the real `DiffBody`, the real `Virtualizer` and the real sticky `PathLine`, inside the same wrapper shape as `DiffPage` (a flex or grid box with a `data-testid="diff-pane"` box with `overflowY="auto"`, `webui/src/diff/DiffPage.tsx:381-404`). The `epic-diff` shape (one 5000-line added file) was also run as case `pureadd` and passed (below).
- Local, uncommitted change to `DiffBody.tsx` only, in a throwaway worktree: it registers each body's instance, host and virtualizer in `window.__P`, holds the selection in component state (the page does that in the product), draws a composer (textarea, 150 px) and a saved card (60 px) through `renderAnnotation`, and can turn on `enableLineSelection`. The full diff is in `Probe commands`.
- Data: a generated patch of 6000 old lines with a change block every 20 lines (3 deletions, 4 additions, 3 context lines each side, 11 unmodified lines between blocks), about 4000 rows in the box. Big files are `large`, so each body is a `Virtualizer` of height 70vh. `fetchPatch`, `fetchBlob` and `fetchCommitPatches` are mocks. Case `gap`: the last block is at line 4004, so the file has a trailing gap. Case `narrow`: two parts (commit one: blocks from line 4 to 2404, commit two: lines 3004 to 5504). Case `nowrap`: lines of 700 characters on every fifth line, wrap off.
- Chromium through `playwright-cli`, 1280x720. `hdr` pads the page above the diff: `hdr=40` gives a pane (648 px) taller than the box (504 px); `hdr=400` gives a pane of 288 px, shorter than the box, so the pane scrolls too. The sticky path header was 29 px tall (pane top 416, header bottom 445 at `hdr=400`).
- The jump helper is the one from ticket 10 (`__jump` in `webui/src/probe/main.tsx`): `getLinePosition` plus `virtualizer.scrollTo` (step 1), wait per animation frame for the row to be in the shadow root, then `row.scrollIntoView({ block: "nearest" })` (step 2). Mechanisms: `A` step 1 only, `AC` both steps, `ACP` both steps with `scroll-padding-top` on `diff-pane` set to the header height. "Visible" means the row is inside the box, inside the pane, and not under the path header.
- The `inX` flag in raw output tests the row element's left edge. With the reviewer scrolled sideways it is false although the row is on screen. Ignore `inX` there; the sideways facts are in case (e).

## C18 (a): a row next to an open comment box

Run: composer on added line 2105, card on added line 5255 (large file, unified, wrap off), 13 jumps: the first line, the row under the composer, the composer's own row, the row above it, `j`-style single steps through the block and onto the context row, then the card's three rows, back up to the row under the composer, and the top.

| Pane | `A` | `AC` | `ACP` |
| --- | --- | --- | --- |
| taller than the box (`hdr=40`) | 12 of 13 | 13 of 13 | 13 of 13 |
| shorter than the box (`hdr=400`) | 3 of 13 | 11 of 13 (2 under the path header) | 13 of 13 |
| not virtualized (`large=0`), `hdr=400` | not applicable | 11 of 13 (2 under the path header) | 13 of 13 |

- The one miss of step 1 alone with a tall pane was the row under the composer: row 573-592 against a box bottom of 589. The layout height of an annotation is an estimate until the browser measures it (`managers/ResizeManager.js:77-81` measures the `[data-line-annotation]` elements after they are drawn), so `getLinePosition` is off by a few pixels in files with annotations. Step 2 closed it in all runs. This confirms the spec's "both steps are needed".
- The composer row and the rows around it are drawn after 20 to 280 ms (`ms=` column). The row under the composer is not drawn before the jump from far away (`pre=0`).
- With long no-wrap lines the composer is sized to the visible width (877 px of a 5413 px scroller) and stays in view when the reviewer scrolls sideways by 600 px (textarea x 393-1172 both times). The annotation content is `position: relative` and the row is not stretched to the longest line (`style.js`, `[data-annotation-content]` rule).

## C18 (b): a trailing collapsed gap

Run: the last hunk ends at line 4210 (new numbering) and the file goes on to line 6201, so a trailing gap follows. Patch-only state first, then the blobs loaded with the real expand button on the trailing separator, then the gap fully expanded with `expandHunk(201, "up", 5000)`.

- Rows that exist: all visible. Last block, last row before the gap (4210), a row inside the newly expanded part (4260), a context row of a middle block, the top: `OK` at `hdr=40` and `hdr=400` with the padding. At `hdr=400` without the padding 3 of the 10 steps ended under the path header (upward jumps), with it none.
- The trailing separator in the patch-only state reads "More unchanged context may be available" (`data-separator-last`, `data-expand-index="201"`). Its size is unknown until the blobs load.
- A cursor on a gap line (4211): no row is drawn (0 rows with `data-selected-line`), `getLinePosition` scrolls the separator into the box instead, and `ms=null` (no row appeared in 700 ms). `isLineRenderable(4211)` was `true` and `getNearestRenderableLine(4211, "down")` and `("up")` were both `4211` in the patch-only state, and the same after the blobs loaded and the first expand click revealed that line. So the library gives no way to know that the next cursor line is inside a collapsed gap in the partial state. The row model must own it (spec: "gaps skipped").
- After the blobs load and before the trailing gap is expanded, the end of file (6201) is inside the gap: no row (`ms=null`). `isLineRenderable(6201)` was `false`. After `expandHunk(201, "up", 5000)`, the end of file was visible at `hdr=40` and `hdr=400`, and four more jumps between the end, 4300 and 4210 all passed (66 to 162 ms to draw).

## C18 (c): narrowed parts with a second part below

Run: `DiffFileCard` with `commits` set, so two `DiffBody` parts under one sticky path header, each a large file with its own 70vh `Virtualizer` (`DiffFileCard.tsx:90-115`, `DiffBody.tsx:137-138`). The pane scrolls (scroll height 1098 against 648 and 288). 11 jumps: part 0 top and middle, part 1 top (below the fold), middle, last block, back up into part 0, part 0 last block, part 1 first block, part 0 top, part 1 middle, part 0 near the top again.

| Pane | `AC` | `ACP` |
| --- | --- | --- |
| `hdr=40`, large parts | 8 of 11 (3 under the path header) | 11 of 11 |
| `hdr=400`, large parts | 8 of 11 (3 under the path header) | 11 of 11 |
| `hdr=400`, parts not virtualized (`large=0`) | 8 of 11 (3 under the path header) | 11 of 11 |

- Each helper call must use the target part's own instance, host and virtualizer. The probe resolved them by DOM order of the bodies; the spec's row model carries a part index, which is enough. `getOffsetInScrollContainer(node)` is relative to that part's own virtualizer, so the two parts do not share an offset.
- When the pane has to scroll to bring part 1 into view, step 1 scrolls only the part's own box and step 2 scrolls the pane (pane scroll top 87 to 707 across the run). Step 1 alone would leave the row outside the pane.

## C18 (d): a worktree refetch while the cursor is on a row

Run: cursor on added line 5255 of a large file, then the card is given a new `secondSha` (what a refetch with new SHAs does, `useDiffData.ts` `useHeld`) and the new patch has one more added row in block 200, so the numbering below it moves by one (the same row is now 5256). Repeated at `hdr=40` and `hdr=400`.

- Before: box scroll top 76602, pane scroll top 0 (`hdr=40`) or 49 (`hdr=400`), the row selected and in view.
- After the new patch drew (84 ms and 141 ms later): the `DiffBody` is a new instance (registry id 1 became 2, the host node changed), box scroll top 0, pane scroll top 0, no row selected, 100 rows drawn. The old cursor line (5255) is not in the drawn rows. The cursor row is not in view. FAIL for "the cursor stays visible after a refetch" without extra work.
- The cause is in gx, not in Pierre. The patch fetch key holds the SHAs and a refetch with new SHAs is a new key (`DiffFileCard.tsx:58-70`); `useKeyedFetch` returns undefined until the new key settles (`useKeyedFetch.ts:17-37`); `Body` then draws the spinner in place of the whole body (`DiffFileCard.tsx:71-77`), which unmounts the `DiffBody`, its host and its virtualizer. The spinner frame was not seen in the run (the mock answers at once), so the unmount is shown by the changed instance and the reset scroll tops, plus this source. The pane's scroll top went to 0 because the content collapsed while the spinner was shown. A refetch with the same SHAs has the same key (`DiffFileCard.tsx:60`) and is not asked again; that was not run.
- With the page's own selection state (the probe keeps it inside the body, so it was lost), the page must run the scroll again once the new patch has drawn. The two steps on the same row (new number 5256) and on the old number (5255, the nearest same-side row) passed 4 of 4 (`AC` and `ACP` both, at `hdr=400` the row ended at 685-704 and 666-685 in a pane that ends at 704). Because the new instance has no `data-selected-line` until the page passes `selectedLines` again, the page must also pass the cursor to the new body.

## C18 (e): a no-wrap file that scrolls sideways

Run: wrap off, long lines (700 characters on every fifth old line, so deleted and context rows are long). The scroller is `code[data-code]` (`scrollWidth` 5413 against `clientWidth` 932), with a gutter `[data-gutter]` that is `position: sticky; left: 0` and 55 px wide (`style.js`: `[data-gutter]{position:sticky;left:0}`). Seven jumps, `hdr=40`.

- Vertical: all rows visible, in the box, in the pane, not under the header. The same holds at `hdr=400`: `AC` 1 under the path header, `ACP` 0.
- Side effect without a fix: the first `scrollIntoView` set `code.scrollLeft` from 0 to 55 and every later jump kept it at 55 (the first jump of every run, in every case above, shows `hs=[["code[data-code]",55,932,...]]`). The line text starts 7 px inside the content, so with scrollLeft 55 the text begins 47 px under the sticky gutter: the first 6 or 7 characters of every line are covered (`textHiddenUnderGutterPx=47`). This happens in any file whose widest row is wider than the box with wrap off, not only in files with very long lines (the dense probe file with 160-character lines had it too). A row wider than the scroller makes `scrollIntoView` align the row's start to the scroller's start, and the row starts after the gutter.
- With `scroll-padding-left: var(--diffs-column-number-width)` on `code[data-code]` (the probe added it as a `<style>` in the host's shadow root; gx can pass the same rule through the `unsafeCSS` option that `DiffBody.tsx:52-57` already uses): `scrollLeft` stayed 0 in all jumps and the text start was 62 px from the scroller's left against a gutter right edge of 55 px (nothing covered).
- When the reviewer had scrolled sideways to 600 px, the next four jumps (a short row, a far down jump, a far up jump, the long row again) left `scrollLeft` at 600. So the sideways position is kept and the row's vertical position is right. The gutter stays on screen, so the row's number is readable.
- Sideways scroll does not move the open composer: it stayed at x 393-1172 with `scrollLeft` at 600.

## The `epic-diff` shape (`pureadd`)

A new file of 5000 lines in one hunk, large, unified. Ten jumps (1, 2500, 5000, 4999, 3000, 1200, 2, 4000, 5000, 1): `hdr=40` with `ACP` 10 of 10; `hdr=400` with `AC` 6 of 10 (4 under the path header), with `ACP` 10 of 10. This is the flow the spec's Keyboard review runs on `big.go`, and it holds there too.

## C16: a textarea inside a `renderAnnotation` node

Run: real mouse and keyboard through Playwright on the composer at added line 2105, with `enableLineSelection` off (what gx has now) and on. A key logger sat on `window` (capture) and on the textarea.

| Action | Result |
| --- | --- |
| `textarea.focus()` | `document.activeElement` is the textarea (the node is in the light DOM, so no shadow-root lookup is needed) |
| mouse click inside | focus stays in the textarea |
| typing `jkv Jk hello` | the text is exactly `jkv Jk hello`; each key reached the textarea and `window` with `target` = TEXTAREA and `defaultPrevented` false |
| `Esc` | delivered to the textarea's own `keydown`; focus and text unchanged (the library does not blur or handle it) |
| `Ctrl+Enter` | delivered to the textarea's own `keydown` with `ctrlKey` true; the text is unchanged |
| `Enter`, space | a newline and a space were typed |
| double click on a word | the browser selected the word (caret 14-15); the library selection did not change |
| cursor moved to the next row (the page changes `selectedLines`) | focus and text kept; only the selected row changed |
| shift+click inside | the browser's text selection; no library event |
| click on the box's own padding | focus went to the body (a click on a non-focusable area blurs the textarea) |
| `j`, `v` typed with focus on the body | reach `window` with target BODY, so a page handler can tell them from keys typed in the box |

- With `enableLineSelection` on, a click inside the textarea logged no `onLineSelected`; only a click on a line-number cell did (it logged the clicked number while the controlled `selectedLines` stayed on 2105). A click on the code text of a row logged nothing either way. Source: pointer-down on the `pre` starts a selection only with `enableLineSelection` and only from the number column (`managers/InteractionManager.js:294-312`, `requireNumberColumn: true` at `:308`). gx does not set `enableLineSelection`, so the line numbers do nothing on click.
- `onLineSelected` fires when the page itself changes `selectedLines` (the log held an `onLineSelected` for every jump of the probe, with `enableLineSelection` off too). It is an echo of the controlled selection, not a user event. The page must not treat it as input.
- No key handler in the library touches this: `keydown` appears only in `editor/editor.js`, `editor/searchPanel.js`, `components/CodeView.js` (a component gx does not use) and the worker bundle, never in `managers/InteractionManager.js` or `components/FileDiff.js`.
- FAIL on a large file (virtualized): the annotation row is drawn only while it is in the drawn window (`FileDiff.js:679-702` render range, `utils/createAnnotationElement.js:6-16` slot in the annotation row, `VirtualizedFileDiff.js`). When it leaves the window the textarea has no box (height 0) and loses focus. Run: typed `draft`, then moved the cursor by growing distances.

| Cursor moved away by | Large file | Not large (`large=0`) |
| --- | --- | --- |
| about 100 lines | focus kept | focus kept |
| about 300 lines and more (up to 3600) | focus lost (active element BODY), text `draft` kept | focus kept |
| back on the annotated row | text kept, focus not back | focus kept |
| mouse wheel of 4000 px | focus lost | focus kept |

  The text survives because the textarea node stays mounted in the light DOM (React keeps the slotted child). Only focus is lost.

## What the spec must change

1. Keep the two steps and the `scroll-padding-top` rule, and say that the padding is not optional: in every pane-shorter-than-box run the two steps without it left 2 to 4 rows under the path header in 10 to 13 jumps, with it none. (Spec "Scroll into view", third bullet; this confirms it.)
2. Refetch (case d): replace "the cursor stays" with a rule: after a refetch the diff body is a new instance with scroll tops at 0 and no selection, so the page passes `selectedLines` to the new body and runs the two-step scroll once the new patch has drawn (use `onPostRender` of the new instance, or a per-frame wait with a cap). The scroll to the nearest same-side row (the spec's refetch rule) is the target. Alternatively keep the old body mounted until the new patch arrives (`useHeld`-style for the patch); the spec has to pick one.
3. No-wrap (case e): add `scroll-padding-left` equal to the gutter width (`var(--diffs-column-number-width)`, 55 px at the current font) on `code[data-code]` through `unsafeCSS`, or restore `scrollLeft` after step 2. Without it the first jump hides about 6 characters of every line under the sticky gutter. This applies to every no-wrap diff with a row wider than the box, not only to long-line files. Add a check to the no-wrap browser test: `scrollLeft` stays 0 after a jump, and the line text starts right of the gutter.
4. Gap lines (case b): keep "gaps skipped" and say the row model, not `isLineRenderable` or `getNearestRenderableLine`, decides it (the library answers `true` for a gap line in the patch-only state and after an expand click). The cursor never sits on a line with no row; the end of file in a still-collapsed trailing gap is not a cursor stop until the gap is expanded.
5. Annotation heights (case a): the scroll helper must always run step 2 (step 1 alone missed a row under a composer by 3 px). No extra rule is needed for the composer's height.
6. Focus in the box on a large file (C16): add a rule. When the annotated row leaves the drawn window the textarea loses focus. Either refocus the textarea when its row is drawn again (in `onPostRender`, when the draft box is open and was focused), or close the focus claim on `Esc` or on moving the cursor away and say that scrolling away drops focus. The draft text is kept either way. Also say that a click on the box's padding blurs the textarea (stop it with `preventDefault` on `mousedown` for non-input parts of the box, or accept it).
7. C16 itself holds: the box handles its own `Esc` and `Ctrl+Enter` on the textarea's `keydown`; the page-level handler ignores keys whose `event.target` is the textarea (the light-DOM textarea is the event target, no `composedPath` lookup needed). Do not use `onLineSelected` as a user event; it echoes the controlled selection.
8. Test sizing: the Required browser regression tests in the spec list stay as written, plus the three new checks above (padding-left, refetch re-scroll, focus after the row leaves the window). The spec's own sentence that the `epic-diff` big file needs no probe page holds for the plain jumps (case `pureadd`), but the annotation, gap, narrowed, refetch and no-wrap cases need scenario content (the spec already says so).

## Not run

- Split view for these five cases (ticket 10 ran Split for plain jumps), a phone layout (390 px), and wrap on, with annotations. The padding mechanism does not depend on them.
- A refetch with the same SHAs (by source nothing is refetched).
- A real gx server and a real worktree: the refetch used the same patch swap through the card's props, not `window.focus`.
- iOS focus and keyboard behaviour (the spec's 16 px rule is unchanged).

## Notes

- Nothing from the probe is committed except this file. The probe used the dependencies of another worktree through a symlinked `node_modules` (`@pierre/diffs` 1.6.4, checked in its `package.json`), and a Vite config with its own cache directory so the shared dependency cache was not touched.
- No gx tool misbehaved and no gx data sources disagreed, so no follow-up was filed.

## Probe commands

Everything below ran from a throwaway worktree of the design branch (`research/human-review-scroll-focus`). Only this file is committed. Pick a worktree whose `webui/node_modules` has `@pierre/diffs` 1.6.4 and the packages of the current `package.json` (some older worktrees lack `@shikijs/langs`, `highlight.js`, `web-vitals` and `pele`, and then Vite cannot start).

```sh
SCRATCH=<scratchpad dir>
REPO=<gx repo worktree on the design branch>
DEPS=<a worktree whose webui/node_modules has @pierre/diffs 1.6.4 and the current dependencies>
git -C "$REPO" worktree add -b research/human-review-scroll-focus "$SCRATCH/wt" HEAD
ln -s "$DEPS/webui/node_modules" "$SCRATCH/wt/webui/node_modules"
playwright-cli -s=preflight open about:blank
playwright-cli -s=preflight close
```

Local change to `webui/src/diff/DiffBody.tsx` (do not commit). Output of `git diff`:

```diff
@@ -1,9 +1,48 @@
 import { registerCustomCSSVariableTheme } from "@pierre/diffs"
 import type { DiffLineAnnotation, FileDiffLoadedFiles, FileDiffMetadata } from "@pierre/diffs"
-import { PatchDiff, Virtualizer } from "@pierre/diffs/react"
-import { useMemo } from "react"
+import type { SelectedLineRange } from "@pierre/diffs"
+import { PatchDiff, Virtualizer, useVirtualizer } from "@pierre/diffs/react"
+import { useEffect, useMemo, useState } from "react"
 import type { DiffBlobsBody } from "./api"
 
+/* PROBE ONLY: registry of each DiffBody (instance, host, virtualizer, selection setter). */
+type Probe = Record<string, Record<string, unknown>>
+const W = window as unknown as { __P: Probe; __cfg: Record<string, unknown>; __log: string[] }
+W.__P = W.__P ?? {}
+W.__log = W.__log ?? []
+let seq = 0
+function reg(id: string, patch: Record<string, unknown>) {
+  W.__P[id] = { ...W.__P[id], ...patch }
+}
+function ProbeHook({ id }: { id: string }) {
+  const v = useVirtualizer()
+  useEffect(() => reg(id, { virt: v }), [id, v])
+  return null
+}
+type Ann = { kind: "composer" | "card"; h: number }
+function renderAnn(a: DiffLineAnnotation<Ann>) {
+  if (a.metadata.kind === "composer") {
+    return (
+      <div data-probe-ann="composer" style={{ height: a.metadata.h, background: "#223", padding: 6 }}>
+        <textarea
+          data-probe-ta
+          rows={3}
+          style={{ width: "90%", fontSize: 16 }}
+          onKeyDown={(e) => {
+            W.__log.push(`ta-keydown ${e.key} ctrl=${e.ctrlKey} prevented=${e.defaultPrevented}`)
+          }}
+        />
+        <button data-probe-btn>Save</button>
+      </div>
+    )
+  }
+  return (
+    <div data-probe-ann="card" style={{ height: a.metadata.h, background: "#232", padding: 6 }}>
+      saved comment {a.lineNumber}
+    </div>
+  )
+}
+
 export type DiffView = "split" | "unified"
@@ -107,7 +146,19 @@ export function DiffBody({
   narrowed?: boolean
   loadBlobs?: () => Promise<DiffBlobsBody>
 }) {
-  const lineAnnotations = useMemo(() => lineAnchors(patch, path), [patch, path])
+  const [id] = useState(() => String(++seq))
+  const [sel, setSel] = useState<SelectedLineRange | null>(null)
+  useEffect(() => {
+    reg(id, { setSel })
+    return () => {
+      delete W.__P[id]
+    }
+  }, [id])
+  const cfg = W.__cfg ?? {}
+  const lineAnnotations = useMemo(
+    () => (cfg.ann ? (cfg.ann as DiffLineAnnotation<Ann>[]) : (lineAnchors(patch, path) as never)),
+    [patch, path, cfg.ann],
+  )
   const expandable = !narrowed && !!loadBlobs
   const options = useMemo(
     () => ({
@@ -117,6 +168,9 @@ export function DiffBody({
       themeType: "dark" as const,
       disableFileHeader: true,
       unsafeCSS: UNSAFE_CSS,
+      onPostRender: (node: HTMLElement, inst: unknown) => reg(id, { node, inst }),
+      enableLineSelection: !!cfg.lineSel,
+      onLineSelected: (r: unknown) => W.__log.push("onLineSelected " + JSON.stringify(r)),
       ...(expandable && loadBlobs
         ? {
             loadDiffFiles: async (meta: FileDiffMetadata): Promise<FileDiffLoadedFiles> => {
@@ -131,9 +185,24 @@ export function DiffBody({
           }
         : { hunkSeparators: "simple" as const }),
     }),
-    [view, wrap, expandable, loadBlobs],
+    [view, wrap, expandable, loadBlobs, id, cfg.lineSel],
+  )
+  const diff = (
+    <PatchDiff
+      patch={patch}
+      options={options}
+      lineAnnotations={lineAnnotations}
+      selectedLines={sel}
+      renderAnnotation={cfg.ann ? (renderAnn as never) : undefined}
+    />
+  )
+  if (!large) return <div data-probe={id}>{diff}</div>
+  return (
+    <div data-probe={id}>
+      <Virtualizer style={{ height: "70vh", overflow: "auto" }}>
+        <ProbeHook id={id} />
+        {diff}
+      </Virtualizer>
+    </div>
   )
-  const diff = <PatchDiff patch={patch} options={options} lineAnnotations={lineAnnotations} />
-  if (!large) return diff
-  return <Virtualizer style={{ height: "70vh", overflow: "auto" }}>{diff}</Virtualizer>
 }
```

`webui/probe.html`:

```html
<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>probe</title>
  </head>
  <body style="margin: 0">
    <div id="root"></div>
    <script type="module" src="/src/probe/main.tsx"></script>
  </body>
</html>
```

`webui/vite.probe.config.ts` (keeps the dependency cache out of the shared `node_modules`; the cache directory must be inside the worktree, or Vite cannot resolve Pierre's own imports):

```ts
import { mergeConfig } from "vite"
import base from "./vite.config"

// Probe only: keeps the dep cache out of the shared node_modules.
export default mergeConfig(base, {
  cacheDir: process.env.PROBE_CACHE,
})
```

`webui/src/probe/main.tsx` (query: `case=plain|annotation|gap|narrow|refetch|nowrap|focus|pureadd`, `view=split|unified`, `wrap=1`, `large=0`, `long=1`, `linesel=1`, `hdr=<px above the diff>`, `mech=A|AC|ACP`, `fix=pad`):

```tsx
import { Box, ChakraProvider } from "@chakra-ui/react"
import { useState } from "react"
import { createRoot } from "react-dom/client"
import "../ui/fonts.css"
import { system } from "../ui/theme"
import { DiffFileCard } from "../diff/DiffFileCard"

/* eslint-disable */
const q = new URLSearchParams(location.search)
const kase = q.get("case") ?? "plain" // plain | annotation | gap | narrow | refetch | nowrap | focus
const view = q.get("view") === "split" ? "split" : "unified"
const wrap = q.get("wrap") === "1"
const large = q.get("large") !== "0"
const N = Number(q.get("n") ?? 6000)
const w = window as any

type B = { positions: number[]; add: (i: number) => number; shift: (i: number) => number }

// Old file: "line i". Block i replaces 3 old lines at p with add(i) new lines.
function build(opts: { n: number; from: number; to: number; step: number; extraAt?: number; long?: boolean; eof?: boolean }) {
  const { n, from, to, step, extraAt = -1, long = false, eof = true } = opts
  const positions: number[] = []
  for (let p = from; p <= to; p += step) positions.push(p)
  const add = (i: number) => (i === extraAt ? 5 : 4)
  const shiftBefore = (i: number) => {
    let s = 0
    for (let j = 0; j < i; j++) s += add(j) - 3
    return s
  }
  const mk = (i: number) => `line ${i} ` + "x".repeat(long ? (i % 5 === 0 ? 700 : 20) : i % 7 === 0 ? 160 : 10)
  const oldLines = Array.from({ length: n }, (_, i) => mk(i + 1))
  const newLines: string[] = []
  const patch: string[] = ["diff --git a/big.txt b/big.txt", "--- a/big.txt", "+++ b/big.txt"]
  let cursorOld = 1
  positions.forEach((p, i) => {
    for (let k = cursorOld; k < p - 3; k++) newLines.push(oldLines[k - 1])
    const ctxStart = p - 3
    const end = Math.min(n, p + 5)
    const hunk: string[] = []
    for (let k = ctxStart; k < p; k++) hunk.push(" " + oldLines[k - 1]), newLines.push(oldLines[k - 1])
    for (let k = p; k < p + 3; k++) hunk.push("-" + oldLines[k - 1])
    for (let k = 0; k < add(i); k++) {
      const t = `new ${p}.${k}`
      hunk.push("+" + t)
      newLines.push(t)
    }
    for (let k = p + 3; k <= end; k++) hunk.push(" " + oldLines[k - 1]), newLines.push(oldLines[k - 1])
    const oldLen = end - ctxStart + 1
    patch.push(`@@ -${ctxStart},${oldLen} +${ctxStart + shiftBefore(i)},${oldLen - 3 + add(i)} @@`)
    patch.push(...hunk)
    cursorOld = end + 1
  })
  for (let k = cursorOld; k <= n; k++) newLines.push(oldLines[k - 1])
  void eof
  const b: B = { positions, add, shift: shiftBefore }
  return {
    patch: patch.join("\n") + "\n",
    oldText: oldLines.join("\n") + "\n",
    newText: newLines.join("\n") + "\n",
    b,
    added: positions.reduce((s, _, i) => s + add(i), 0),
    deleted: positions.length * 3,
  }
}

const long = kase === "nowrap" || q.get("long") === "1"
const trailing = kase === "gap"
const lastPos = trailing ? 4004 : N - 5
let v1 = build({ n: N, from: 4, to: lastPos, step: 20, long })
if (kase === "pureadd") {
  // the epic-diff fixture's src/gen/big.go: a new file of 5000 lines, one hunk, no gaps
  const lines = Array.from({ length: 5000 }, (_, i) => `// generated ${i + 1}`)
  v1 = {
    ...v1,
    patch: ["diff --git a/big.go b/big.go", "new file mode 100644", "--- /dev/null", "+++ b/big.go", "@@ -0,0 +1,5000 @@", ...lines.map((l) => "+" + l)].join("\n") + "\n",
    oldText: "",
    newText: lines.join("\n") + "\n",
    added: 5000,
    deleted: 0,
  }
}
const v2 = build({ n: N, from: 4, to: lastPos, step: 20, long, extraAt: 200 })
const nA = build({ n: 3000, from: 4, to: 2400, step: 20 })
const nB = build({ n: 6000, from: 3004, to: 5500, step: 20 })
w.__B = { v1: v1.b, v2: v2.b, nA: nA.b, nB: nB.b }
/** additions line of block i row k; 'del' gives the old number */
w.__L = (b: string, i: number, k: number, kind = "add") => {
  const B: B = w.__B[b]
  const p = B.positions[i]
  if (kind === "del") return p + k
  if (kind === "after") return p + B.shift(i) + B.add(i) + k // k-th context row after the block (new numbers)
  return p + B.shift(i) + k
}
w.__log = w.__log ?? []

// Composer and saved card, placed by block (focus + annotation cases).
const annOn = kase === "annotation" || kase === "focus"
if (annOn) {
  w.__cfg = {
    lineSel: q.get("linesel") === "1",
    ann: [
      { side: "additions", lineNumber: w.__L("v1", 100, 1), metadata: { kind: "composer", h: 150 } },
      { side: "additions", lineNumber: w.__L("v1", 250, 1), metadata: { kind: "card", h: 60 } },
    ],
  }
} else w.__cfg = {}

addEventListener(
  "keydown",
  (e) => {
    const t = (e.composedPath()[0] as HTMLElement)?.tagName
    w.__log.push(`win-keydown ${e.key} ctrl=${e.ctrlKey} target=${t} prevented=${e.defaultPrevented}`)
  },
  true,
)

const file = (data: { added: number; deleted: number }) => ({
  path: "big.txt",
  status: "M",
  added: data.added,
  deleted: data.deleted,
  large,
})
const phone = innerWidth < 700

function App() {
  const [second, setSecond] = useState("b")
  w.__refetch = () => setSecond("b2")
  const data = second === "b2" ? v2 : v1
  const range = { project: "p", firstSha: "a", secondSha: second }
  const narrow = kase === "narrow"
  const card = (
    <DiffFileCard
      file={file(narrow ? nA : data)}
      range={range}
      view={view}
      wrap={wrap}
      commits={narrow ? ["c1", "c2"] : undefined}
      fetchCommitPatches={async () => [
        { subject: "commit one", patch: nA.patch },
        { subject: "commit two", patch: nB.patch },
      ]}
      fetchPatch={async () => data.patch}
      fetchBlob={async () => ({
        merge_base: "a",
        tip: "b",
        old: { kind: "text", text: data.oldText },
        new: { kind: "text", text: data.newText },
      })}
    />
  )
  return (
    <Box h="100vh" display="flex" flexDirection="column" p="4">
      <Box style={{ height: Number(q.get("hdr") ?? 40) }}>header</Box>
      <Box
        flex="1"
        minH="0"
        display={phone ? "flex" : "grid"}
        gridTemplateColumns="300px minmax(0, 1fr)"
        gridTemplateRows="minmax(0, 1fr)"
        gap="4"
        flexDirection="column"
      >
        {!phone && <Box overflowY="auto">tree</Box>}
        <Box data-testid="diff-pane" minW="0" minH="0" overflowY="auto" flex="1">
          <Box data-testid="diff-area">{card}</Box>
        </Box>
      </Box>
    </Box>
  )
}

// ---- the jump helper under test: two steps ---------------------------------------------
const frames = () => new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r())))
const parts = () => [...document.querySelectorAll("[data-probe]")].map((e) => w.__P[e.getAttribute("data-probe")!])
w.__parts = () => parts().length
w.__jump = async (o: { part?: number; line: number; side?: string; mech?: string; cap?: number }) => {
  const { part = 0, line, side = "additions", mech = "ACP" } = o
  const ps = parts()
  const p = ps[part]
  ps.forEach((s, i) => s.setSel(i === part ? { start: line, end: line, side } : null))
  await frames()
  const pane = document.querySelector("[data-testid=diff-pane]") as HTMLElement
  const pathEl = document.querySelector("[data-testid=file-path]") as HTMLElement
  const node: HTMLElement = p.node
  const rowOf = () => {
    const all = [...node.shadowRoot!.querySelectorAll(`[data-line="${line}"]`)].filter((e) => {
      const t = e.getAttribute("data-line-type") ?? ""
      return side === "deletions" ? t === "change-deletion" : t !== "change-deletion"
    })
    return (all[0] as HTMLElement) ?? null
  }
  const res: any = { part, line, side, mech, renderedBefore: !!rowOf() }
  const virt = p.virt
  const inst = p.inst
  const root = virt?.getRoot() as HTMLElement | undefined
  if (virt && mech.startsWith("A")) {
    const pos = inst.getLinePosition(line, side)
    res.pos = pos
    if (pos) {
      const cur = virt.getScrollTop()
      const viewH = root!.clientHeight
      const top = virt.getOffsetInScrollContainer(node) + pos.top
      const pad = 19 * 2
      let target = cur
      if (top < cur + pad) target = top - pad
      else if (top + pos.height > cur + viewH - pad) target = top + pos.height - viewH + pad
      if (target !== cur) virt.scrollTo({ top: target })
    }
  }
  const t0 = performance.now()
  let row: HTMLElement | null = null
  while (performance.now() - t0 < (o.cap ?? 2500)) {
    await frames()
    row = rowOf()
    if (row) break
  }
  res.ms = row ? Math.round(performance.now() - t0) : null
  await frames()
  row = rowOf()
  if (row && mech.includes("C")) {
    if (mech.includes("P")) pane.style.scrollPaddingTop = Math.ceil(pathEl.getBoundingClientRect().height) + "px"
    else pane.style.scrollPaddingTop = ""
    row.scrollIntoView({ block: "nearest" })
    await frames()
    row = rowOf()
  }
  if (row) {
    const rr = row.getBoundingClientRect()
    const pb = pane.getBoundingClientRect()
    const pl = pathEl.getBoundingClientRect()
    const bb = root?.getBoundingClientRect()
    res.row = [Math.round(rr.top), Math.round(rr.bottom)]
    res.pane = [Math.round(pb.top), Math.round(pb.bottom)]
    res.path = Math.round(pl.bottom)
    if (bb) res.box = [Math.round(bb.top), Math.round(bb.bottom)]
    res.inBox = bb ? rr.top >= bb.top - 1 && rr.bottom <= bb.bottom + 1 : true
    res.inPane = rr.top >= pb.top - 1 && rr.bottom <= pb.bottom + 1
    res.underPath = rr.top < pl.bottom - 1
    res.sel = row.getAttribute("data-selected-line")
    // horizontal: the line-number cell and the row's left edge inside the pane
    res.inX = rr.left >= pb.left - 1 && rr.left < pb.right
    res.visible = res.inBox && res.inPane && !res.underPath && res.inX
  } else res.visible = false
  res.boxST = root ? Math.round(root.scrollTop) : null
  res.paneST = Math.round(pane.scrollTop)
  res.paneSL = Math.round(pane.scrollLeft)
  // any horizontal scroller inside the shadow root
  const hs: any[] = []
  node.shadowRoot!.querySelectorAll("*").forEach((e) => {
    const el = e as HTMLElement
    if (el.scrollWidth > el.clientWidth + 1 && el.scrollLeft !== undefined) {
      const ox = getComputedStyle(el).overflowX
      if (ox === "auto" || ox === "scroll") hs.push([el.tagName.toLowerCase() + (el.getAttribute("data-code") != null ? "[data-code]" : ""), Math.round(el.scrollLeft), el.clientWidth, el.scrollWidth])
    }
  })
  res.hs = hs.slice(0, 3)
  return res
}
w.__fmt = (r: any) =>
  `${r.visible ? "OK  " : "FAIL"} ${r.side[0]}${r.line} p${r.part} ${r.mech} pre=${r.renderedBefore ? 1 : 0} ms=${r.ms} row=${r.row?.join("-")} box=${r.box?.join("-") ?? "-"} pane=${r.pane?.join("-")} path=${r.path} bST=${r.boxST} pST=${r.paneST} sel=${r.sel}${r.visible ? "" : ` inBox=${r.inBox} inPane=${r.inPane} underPath=${r.underPath} inX=${r.inX}`} hs=${JSON.stringify(r.hs)}`

createRoot(document.getElementById("root")!).render(
  <ChakraProvider value={system}>
    <App />
  </ChakraProvider>,
)
```

Start Vite as a background shell call, saving its PID so it is stopped by that PID only (never by name). `--force` rebuilds the dependency cache; load the page twice after the first start, because Vite re-optimizes dependencies on first use and answers 504 "Outdated Optimize Dep" until then:

```sh
cd "$SCRATCH/wt/webui" && PROBE_CACHE="$SCRATCH/wt/webui/.vite-probe" sh -c 'echo $$ > "$SCRATCH/vite.pid"; exec ./node_modules/.bin/vite --config vite.probe.config.ts --port 5199 --strictPort --force' > "$SCRATCH/vite.log" 2>&1
```

Scripts for `playwright-cli run-code --filename`. Run `playwright-cli` from the same directory that opened the session.

`load.js` (click "Load diff", wait for every body to register):

```js
async page => {
  const btn = page.getByRole('button', { name: 'Load diff' });
  if (await btn.count()) await btn.click();
  await page.waitForFunction(() => window.__parts && window.__parts() > 0 && [...document.querySelectorAll('[data-probe]')].every(e => window.__P[e.getAttribute('data-probe')]?.node && window.__P[e.getAttribute('data-probe')]?.setSel), null, { timeout: 15000 });
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  return await page.evaluate(() => {
    const pane = document.querySelector('[data-testid=diff-pane]');
    const roots = [...document.querySelectorAll('[data-probe]')].map(e => window.__P[e.getAttribute('data-probe')]?.virt?.getRoot()?.clientHeight);
    return { vh: innerHeight, vw: innerWidth, paneH: pane.clientHeight, paneScrollH: pane.scrollHeight, boxH: roots, parts: window.__parts() };
  });
}
```

`annotation.js` (case a):

```js
async page => {
  const M = new URL(page.url()).searchParams.get("mech") ?? "ACP";
  const out = [];
  const L = (b, i, k, kind) => page.evaluate(([b, i, k, kind]) => window.__L(b, i, k, kind), [b, i, k, kind]);
  const steps = [
    ["top block0 k0", 0, 0, "add", 0],
    ["row below composer (k2)", 100, 2, "add", 0],
    ["composer's own row (k1)", 100, 1, "add", 0],
    ["row above composer (k0)", 100, 0, "add", 0],
    ["k1 again (j from k0)", 100, 1, "add", 0],
    ["k2 (j from k1)", 100, 2, "add", 0],
    ["k3 (j)", 100, 3, "add", 0],
    ["ctx after block (j)", 100, 0, "after", 0],
    ["row below card (k2)", 250, 2, "add", 0],
    ["card's own row (k1)", 250, 1, "add", 0],
    ["row above card (k0)", 250, 0, "add", 0],
    ["back up: row below composer", 100, 2, "add", 0],
    ["top again", 0, 0, "add", 0],
  ];
  for (const [name, i, k, kind, part] of steps) {
    const line = await L("v1", i, k, kind);
    const r = await page.evaluate((o) => window.__jump(o), { part, line, side: "additions", mech: M });
    out.push(name + " :: " + (await page.evaluate((r) => window.__fmt(r), r)));
  }
  return out;
}
```

`gap.js` (case b, patch-only and then blobs loaded):

```js
async page => {
  const M = new URL(page.url()).searchParams.get("mech") ?? "ACP";
  const out = [];
  const L = (b, i, k, kind) => page.evaluate(([b, i, k, kind]) => window.__L(b, i, k, kind), [b, i, k, kind]);
  const jump = async (name, line, side = "additions", cap) => {
    const r = await page.evaluate((o) => window.__jump(o), { part: 0, line, side, mech: M, cap });
    out.push(name + " :: " + (await page.evaluate((r) => window.__fmt(r), r)));
    return r;
  };
  const state = (name) =>
    page.evaluate((name) => {
      const P = Object.values(window.__P)[0];
      const sr = P.node.shadowRoot;
      const root = P.virt.getRoot().getBoundingClientRect();
      const seps = [...sr.querySelectorAll("[data-separator]")];
      const last = seps[seps.length - 1];
      const lr = last?.getBoundingClientRect();
      return `${name} :: lastSep=${last ? last.textContent.trim().slice(0, 40) : "none"} sepRect=${lr ? Math.round(lr.top) + "-" + Math.round(lr.bottom) : "-"} box=${Math.round(root.top)}-${Math.round(root.bottom)} selectedAttrs=${sr.querySelectorAll("[data-selected-line]").length}`;
    }, name);
  const lastCtx = await L("v1", 200, 2, "after"); // last row of the last hunk, then the trailing gap
  await jump("top", await L("v1", 0, 0, "add"));
  await jump("last block first add row", await L("v1", 200, 0, "add"));
  await jump("last row before the trailing gap", lastCtx);
  out.push(await state("partial diff, cursor on last row"));
  await jump("line inside trailing gap (partial)", lastCtx + 1, "additions", 700);
  out.push(await state("partial diff, cursor on gap line"));
  out.push(
    "partial renderable: " +
      (await page.evaluate((l) => { const i = Object.values(window.__P)[0].inst; return JSON.stringify([i.isLineRenderable(l + 1), i.getNearestRenderableLine(l + 1, "down"), i.getNearestRenderableLine(l + 1, "up")]); }, lastCtx)),
  );
  // load the blobs with the real expand button on the trailing separator
  await page.locator("diffs-container").locator("[data-separator-last] [data-expand-button]").first().click();
  await page.waitForFunction(() => { const P = Object.values(window.__P)[0]; const t = P.node.shadowRoot.querySelectorAll("[data-separator-last]"); return t.length === 0 || !/More unchanged/.test(t[0].textContent); }, null, { timeout: 8000 }).catch(() => out.push("blobs-load wait timed out"));
  await page.evaluate(() => new Promise((r) => setTimeout(r, 600)));
  out.push(await state("after blobs loaded + first expand click"));
  out.push(
    "loaded renderable: " +
      (await page.evaluate((l) => { const i = Object.values(window.__P)[0].inst; return JSON.stringify([i.isLineRenderable(l + 1), i.getNearestRenderableLine(l + 1, "down"), i.getNearestRenderableLine(l + 1, "up"), i.isLineRenderable(6201)]); }, lastCtx)),
  );
  await jump("top", await L("v1", 0, 0, "add"));
  await jump("last row before gap (blobs loaded)", lastCtx);
  out.push(await state("after jump to last row (blobs loaded)"));
  await jump("row in the newly expanded part", lastCtx + 50, "additions", 1500);
  await jump("end of file", 6201, "additions", 1500);
  await jump("back up to last hunk row", lastCtx);
  await jump("row in a middle gap area after expand (block 100 ctx)", await L("v1", 100, 0, "after"));
  return out;
}
```

`gap2.js` (case b, trailing gap fully expanded):

```js
async page => {
  const o = [];
  await page.evaluate((l) => window.__jump({ part: 0, line: l, mech: "ACP" }), await page.evaluate(() => window.__L("v1", 200, 2, "after")));
  await page.locator("diffs-container").locator("[data-separator-last] [data-expand-button]").first().click();
  await page.evaluate(() => new Promise((r) => setTimeout(r, 800)));
  await page.evaluate(() => Object.values(window.__P)[0].inst.expandHunk(201, "up", 5000));
  await page.evaluate(() => new Promise((r) => setTimeout(r, 1500)));
  for (const [l, c] of [[6201, 3000], [4300, 3000], [6201, 3000], [4210, 3000], [6201, 3000]]) {
    const r = await page.evaluate((o) => window.__jump(o), { part: 0, line: l, side: "additions", mech: "ACP", cap: c });
    o.push(await page.evaluate((r) => window.__fmt(r), r));
  }
  o.push(await page.evaluate(() => { const i = Object.values(window.__P)[0].inst; return "renderable(6201)=" + i.isLineRenderable(6201) + " nearest(5000,down)=" + i.getNearestRenderableLine(5000, "down"); }));
  return o;
}
```

`narrow.js` (case c):

```js
async page => {
  const M = new URL(page.url()).searchParams.get("mech") ?? "ACP";
  const out = [];
  const L = (b, i, k, kind) => page.evaluate(([b, i, k, kind]) => window.__L(b, i, k, kind), [b, i, k, kind]);
  const nB = await page.evaluate(() => window.__B.nB.positions.length);
  const nA = await page.evaluate(() => window.__B.nA.positions.length);
  out.push("parts=" + (await page.evaluate(() => window.__parts())) + " blocksA=" + nA + " blocksB=" + nB);
  const steps = [
    ["part0 top", 0, "nA", 0, 0],
    ["part0 mid", 0, "nA", 60, 1],
    ["part1 top (second part below)", 1, "nB", 0, 0],
    ["part1 mid", 1, "nB", 60, 2],
    ["part1 last block", 1, "nB", nB - 1, 1],
    ["part0 mid (up, other part)", 0, "nA", 60, 1],
    ["part0 last block", 0, "nA", nA - 1, 1],
    ["part1 first block (down)", 1, "nB", 0, 1],
    ["part0 top (up)", 0, "nA", 0, 0],
    ["part1 mid again", 1, "nB", 60, 2],
    ["part0 top (up from part1)", 0, "nA", 1, 0],
  ];
  for (const [name, part, b, i, k] of steps) {
    const line = await L(b, i, k, "add");
    const r = await page.evaluate((o) => window.__jump(o), { part, line, side: "additions", mech: M });
    out.push(name + " :: " + (await page.evaluate((r) => window.__fmt(r), r)));
  }
  return out;
}
```

`refetch.js` (case d; the page is loaded with `case=refetch`):

```js
async page => {
  const M = new URL(page.url()).searchParams.get("mech") ?? "ACP";
  const out = [];
  const snap = (name) =>
    page.evaluate((name) => {
      const ids = Object.keys(window.__P);
      const P = window.__P[ids[0]];
      const pane = document.querySelector("[data-testid=diff-pane]");
      const sr = P?.node?.shadowRoot;
      const sel = sr ? [...sr.querySelectorAll("[data-selected-line]")].map((e) => e.getAttribute("data-line")) : [];
      const spinner = !!document.querySelector("[aria-label='Loading patch']");
      return `${name} :: ids=${ids.join(",")} node#=${P?.node?.__nid ?? (P && (P.node.__nid = Math.random().toString(36).slice(2, 6)))} spinner=${spinner} boxST=${P?.virt ? Math.round(P.virt.getRoot().scrollTop) : "-"} paneST=${Math.round(pane.scrollTop)} selectedRows=${JSON.stringify(sel)} rows=${sr ? sr.querySelectorAll("[data-line]").length : 0}`;
    }, name);
  const L = (b, i, k, kind) => page.evaluate(([b, i, k, kind]) => window.__L(b, i, k, kind), [b, i, k, kind]);
  const jump = async (name, line) => {
    const r = await page.evaluate((o) => window.__jump(o), { part: 0, line, side: "additions", mech: M });
    out.push(name + " :: " + (await page.evaluate((r) => window.__fmt(r), r)));
  };
  // Cursor after the block that the refetch changes (block 200 gains a row), so its line number shifts by 1.
  const before = await L("v1", 250, 1, "add");
  const afterNum = await L("v2", 250, 1, "add");
  out.push(`cursor line before=${before}, same row after refetch=${afterNum}`);
  await jump("cursor on row before refetch", before);
  out.push(await snap("before refetch"));
  await page.evaluate(() => window.__refetch());
  const t0 = Date.now();
  const seen = [];
  for (let i = 0; i < 40; i++) {
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
    const s = await snap(`t+${Date.now() - t0}ms`);
    if (!seen.length || s.replace(/^t\+\d+ms/, "") !== seen[seen.length - 1].replace(/^t\+\d+ms/, "")) seen.push(s);
    if (i > 12 && seen.length > 1 && !/spinner=true/.test(s)) break;
  }
  out.push(...seen);
  // The old cursor line number still exists in the new patch (it is now the row above).
  const rowNow = await page.evaluate((line) => {
    const P = Object.values(window.__P)[0];
    const sr = P.node.shadowRoot;
    const row = [...sr.querySelectorAll(`[data-line="${line}"]`)].find((e) => e.getAttribute("data-line-type") !== "change-deletion");
    if (!row) return "old cursor line not rendered";
    const rr = row.getBoundingClientRect();
    const bb = P.virt.getRoot().getBoundingClientRect();
    const pb = document.querySelector("[data-testid=diff-pane]").getBoundingClientRect();
    return `old-number row rendered rect=${Math.round(rr.top)}-${Math.round(rr.bottom)} box=${Math.round(bb.top)}-${Math.round(bb.bottom)} pane=${Math.round(pb.top)}-${Math.round(pb.bottom)} text=${row.textContent}`;
  }, before);
  out.push("after refetch, no scroll helper run: " + rowNow);
  await jump("page re-runs the scroll for the same row (new number)", afterNum);
  await jump("page re-runs the scroll for the old number (nearest row)", before);
  out.push(await snap("end"));
  return out;
}
```

`nowrap.js` (case e; `fix=pad` in the URL adds the scroll-padding-left rule):

```js
async page => {
  const M = new URL(page.url()).searchParams.get("mech") ?? "ACP";
  const fix = new URL(page.url()).searchParams.get("fix") ?? "none"; // none | pad
  const out = [];
  const L = (b, i, k, kind) => page.evaluate(([b, i, k, kind]) => window.__L(b, i, k, kind), [b, i, k, kind]);
  const horiz = (name, line, side) =>
    page.evaluate(([name, line, side]) => {
      const P = Object.values(window.__P)[0];
      const sr = P.node.shadowRoot;
      const code = sr.querySelector("code[data-code]");
      const gut = sr.querySelector("[data-gutter]");
      const row = [...sr.querySelectorAll(`[data-line="${line}"]`)].find((e) => (side === "deletions" ? e.getAttribute("data-line-type") === "change-deletion" : e.getAttribute("data-line-type") !== "change-deletion"));
      const span = row?.firstElementChild;
      const cr = code.getBoundingClientRect();
      const gr = gut.getBoundingClientRect();
      const sp = span?.getBoundingClientRect();
      const gpos = getComputedStyle(gut).position;
      // the text start is hidden when it lies left of the gutter's right edge
      const hidden = sp ? Math.round(gr.right - sp.left) : null;
      return `${name} :: scrollLeft=${Math.round(code.scrollLeft)} gutter=${gpos} textLeft=${sp ? Math.round(sp.left - cr.left) : "-"} gutterRight=${Math.round(gr.right - cr.left)} textHiddenUnderGutterPx=${hidden}`;
    }, [name, line, side]);
  const jump = async (name, line, side = "additions") => {
    const r = await page.evaluate((o) => window.__jump(o), { part: 0, line, side, mech: M });
    out.push(name + " :: " + (await page.evaluate((r) => window.__fmt(r), r)));
    out.push("   " + (await horiz("horizontal", line, side)));
  };
  if (fix === "pad") {
    // stands in for unsafeCSS `code[data-code] { scroll-padding-left: <gutter width> }` inside Pierre's shadow root
    await page.evaluate(() => { const P = Object.values(window.__P)[0]; const s = document.createElement("style"); s.textContent = "code[data-code]{scroll-padding-left:var(--diffs-column-number-width)}"; P.node.shadowRoot.appendChild(s); });
  }
  await jump("top row", await L("v1", 0, 0, "add"));
  await jump("long deletion row (old side)", await L("v1", 100, 1, "del"), "deletions");
  await jump("short addition row", await L("v1", 100, 1, "add"));
  // the reviewer scrolls right to read a long line, then moves the cursor
  await page.evaluate(() => { const P = Object.values(window.__P)[0]; P.node.shadowRoot.querySelector("code[data-code]").scrollLeft = 600; });
  out.push("   user scrolled right to 600");
  await jump("next row after user scrolled right (k2)", await L("v1", 100, 2, "add"));
  await jump("jump far down after user scrolled right", await L("v1", 250, 1, "add"));
  await jump("jump far up", await L("v1", 5, 0, "add"));
  await jump("long deletion row again", await L("v1", 100, 1, "del"), "deletions");
  return out;
}
```

`pureadd.js` (the `epic-diff` shape):

```js
async page => {
  const M = new URL(page.url()).searchParams.get("mech") ?? "ACP";
  const out = [];
  for (const line of [1, 2500, 5000, 4999, 3000, 1200, 2, 4000, 5000, 1]) {
    const r = await page.evaluate((o) => window.__jump(o), { part: 0, line, side: "additions", mech: M });
    out.push(await page.evaluate((r) => window.__fmt(r), r));
  }
  return out;
}
```

`focus.js` (C16; run with `linesel=0` and `linesel=1`):

```js
async page => {
  const out = [];
  const url = new URL(page.url());
  out.push("linesel option = " + (url.searchParams.get("linesel") ?? "0"));
  const st = (name) =>
    page.evaluate((name) => {
      const a = document.activeElement;
      const ta = document.querySelector("[data-probe-ta]");
      const P = Object.values(window.__P)[0];
      const sel = [...P.node.shadowRoot.querySelectorAll("[data-selected-line]")].map((e) => e.getAttribute("data-line"));
      return `${name} :: active=${a?.tagName}${a?.matches?.("[data-probe-ta]") ? "(composer textarea)" : ""} value=${JSON.stringify(ta?.value)} caret=${ta?.selectionStart}-${ta?.selectionEnd} taInDom=${!!ta} selectedRows=${JSON.stringify(sel)}`;
    }, name);
  const drainLog = async (name) => out.push(name + " log: " + JSON.stringify(await page.evaluate(() => window.__log.splice(0))));
  const line = await page.evaluate(() => window.__L("v1", 100, 1));
  await page.evaluate((l) => window.__jump({ line: l, mech: "ACP" }), line);
  out.push(await st("cursor on annotated row, nothing focused"));
  // programmatic focus, as the page does when the box opens
  await page.evaluate(() => document.querySelector("[data-probe-ta]").focus({ preventScroll: true }));
  out.push(await st("after ta.focus()"));
  await page.evaluate(() => { document.activeElement.blur(); });
  // a real click inside the box
  const ta = page.locator("[data-probe-ta]");
  await ta.click();
  out.push(await st("after mouse click inside the textarea"));
  await drainLog("click");
  await page.keyboard.type("jkv Jk hello");
  out.push(await st("after typing 'jkv Jk hello'"));
  await drainLog("typing");
  await page.keyboard.press("Escape");
  out.push(await st("after Esc"));
  await drainLog("Esc");
  await page.keyboard.press("Control+Enter");
  out.push(await st("after Ctrl+Enter"));
  await drainLog("Ctrl+Enter");
  await page.keyboard.press("Enter");
  await page.keyboard.type("x");
  out.push(await st("after Enter + x (newline in the box)"));
  await page.keyboard.press("Space");
  out.push(await st("after Space"));
  // double click selects a word inside the textarea: no library selection should take it
  await ta.dblclick();
  out.push(await st("after double click inside the textarea"));
  await drainLog("dblclick");
  // the cursor moves elsewhere (page state change) while the box holds focus and a draft
  await page.evaluate(() => document.querySelector("[data-probe-ta]").focus());
  await page.evaluate((l) => window.__jump({ line: l, mech: "ACP" }), line + 1);
  out.push(await st("cursor moved to the next row (re-render) while the box had focus"));
  await page.evaluate(() => window.__jump({ line: 4, mech: "ACP" }));
  out.push(await st("cursor jumped to line 4 (annotated row leaves the drawn window)"));
  await page.evaluate((l) => window.__jump({ line: l, mech: "ACP" }), line);
  out.push(await st("cursor back on the annotated row"));
  // click on a line number (library selection when enabled) while the draft exists
  const num = page.locator("diffs-container").locator(`[data-column-number="${line - 1}"]`).first();
  if (await num.count()) {
    await num.click();
    out.push(await st("after clicking the line number of the row above"));
    await drainLog("line number click");
  } else out.push("line number cell not found");
  // click on the code text of another row
  await page.locator("diffs-container").locator(`[data-line="${line - 1}"]`).first().click();
  out.push(await st("after clicking the code text of the row above"));
  await drainLog("code click");
  // click in the box padding (not the textarea) and on the Save button area
  await page.locator("[data-probe-ann=composer]").click({ position: { x: 3, y: 100 } });
  out.push(await st("after clicking the box padding"));
  await drainLog("padding click");
  // shift+click on the box
  await ta.click({ modifiers: ["Shift"] });
  out.push(await st("after shift+click in the textarea"));
  await drainLog("shift click");
  // typing j/k/v after the box lost focus goes to the page handler (control)
  await page.evaluate(() => document.activeElement.blur());
  await page.keyboard.type("jv");
  await drainLog("typing with focus on the page body");
  return out;
}
```

`focus2.js` (C16 focus loss on a large file; run with `large=1` and `large=0`):

```js
async page => {
  const out = [];
  const line = await page.evaluate(() => window.__L("v1", 100, 1));
  const state = (name) =>
    page.evaluate((name) => {
      const a = document.activeElement;
      const ta = document.querySelector("[data-probe-ta]");
      return `${name} :: active=${a?.tagName} taValue=${JSON.stringify(ta?.value)} taRect=${ta ? Math.round(ta.getBoundingClientRect().height) : "-"}`;
    }, name);
  await page.evaluate((l) => window.__jump({ line: l, mech: "ACP" }), line);
  await page.locator("[data-probe-ta]").click();
  await page.keyboard.type("draft");
  out.push(await state("typing in the box"));
  // Move the cursor by growing distances; see when focus drops.
  for (const d of [20, 60, 120, 240, 480, 720]) {
    await page.evaluate(() => document.querySelector("[data-probe-ta]").focus());
    await page.evaluate((l) => window.__jump({ line: l, mech: "ACP" }), line + 0); // back to annotated row
    await page.evaluate(() => document.querySelector("[data-probe-ta]").focus());
    const target = await page.evaluate(([i]) => window.__L("v1", i, 1), [100 + Math.round(d / 4)]);
    await page.evaluate((l) => window.__jump({ line: l, mech: "ACP" }), target);
    out.push(await state(`cursor ${Math.round(d / 4)} blocks away (about ${Math.round(d / 4) * 20} lines)`));
  }
  // return: does the draft come back with focus?
  await page.evaluate((l) => window.__jump({ line: l, mech: "ACP" }), line);
  out.push(await state("back on the annotated row"));
  await page.evaluate(() => document.querySelector("[data-probe-ta]").focus({ preventScroll: true }));
  out.push(await state("ta.focus() again"));
  // wheel scroll the box away and back while typing
  await page.mouse.move(700, 300);
  await page.mouse.wheel(0, 4000);
  await page.evaluate(() => new Promise((r) => setTimeout(r, 400)));
  out.push(await state("after mouse wheel 4000px down"));
  return out;
}
```

The runs. Each URL is opened, then `load.js`, then the case script. `jq -r '.[]'` prints the returned array one entry per line:

```sh
B=http://127.0.0.1:5199/probe.html
playwright-cli -s=probe open "$B?case=annotation&hdr=40"      # the first load after a Vite start may be blank: goto it again
run() { # run <case> <script> <query...>
  c=$1; script=$2; shift 2; q=$(IFS='&'; echo "$*")
  playwright-cli -s=probe goto "$B?case=$c&$q" >/dev/null
  playwright-cli --raw -s=probe run-code --filename="$SCRATCH/load.js"
  playwright-cli --raw -s=probe run-code --filename="$SCRATCH/$script" | jq -r '.[]'
}
for m in A AC ACP; do run annotation annotation.js hdr=40 mech=$m; run annotation annotation.js hdr=400 mech=$m; done
run annotation annotation.js hdr=400 large=0 mech=AC
run annotation annotation.js hdr=400 large=0 mech=ACP
run gap gap.js hdr=40 mech=ACP
run gap gap.js hdr=400 mech=ACP
run gap gap.js hdr=400 mech=AC
run gap gap2.js hdr=40            # gap2 needs a fresh page (it clicks the expand button itself)
run gap gap2.js hdr=400
run narrow narrow.js hdr=40 mech=ACP
run narrow narrow.js hdr=40 mech=AC
run narrow narrow.js hdr=400 mech=ACP
run narrow narrow.js hdr=400 mech=AC
run narrow narrow.js hdr=400 large=0 mech=ACP
run narrow narrow.js hdr=400 large=0 mech=AC
run refetch refetch.js hdr=40 mech=ACP
run refetch refetch.js hdr=400 mech=ACP
run refetch refetch.js hdr=400 mech=AC
run nowrap nowrap.js hdr=40 mech=ACP fix=none
run nowrap nowrap.js hdr=40 mech=ACP fix=pad
run nowrap nowrap.js hdr=400 mech=AC fix=pad
run nowrap nowrap.js hdr=400 mech=ACP fix=pad
run pureadd pureadd.js hdr=40 mech=ACP
run pureadd pureadd.js hdr=400 mech=AC
run pureadd pureadd.js hdr=400 mech=ACP
run focus focus.js linesel=0 hdr=40 mech=ACP
run focus focus.js linesel=1 hdr=40 mech=ACP
run focus focus2.js large=1 hdr=40 mech=ACP
run focus focus2.js large=0 hdr=40 mech=ACP
```

The long-line composer check (annotation case, no-wrap, long lines), run with `playwright-cli --raw -s=probe eval` after `load.js` on `case=annotation&long=1&hdr=40&mech=ACP`:

```js
async () => { const out=[]; for (const [i,k] of [[100,1],[100,2],[100,1]]) { const r = await window.__jump({line: window.__L('v1',i,k), mech:'ACP'}); const ta = document.querySelector('[data-probe-ta]'); const P=Object.values(window.__P)[0]; const code=P.node.shadowRoot.querySelector('code[data-code]'); const cr=code.getBoundingClientRect(); const tr=ta.getBoundingClientRect(); const ann=document.querySelector('[data-probe-ann]').getBoundingClientRect(); out.push(window.__fmt(r).slice(0,160)+' | scrollLeft='+Math.round(code.scrollLeft)+' code='+Math.round(cr.left)+'-'+Math.round(cr.right)+' ta='+Math.round(tr.left)+'-'+Math.round(tr.right)+' annW='+Math.round(ann.width)); } return out }
```

then, to see that sideways scroll does not move the composer:

```js
async () => { const P=Object.values(window.__P)[0]; const code=P.node.shadowRoot.querySelector('code[data-code]'); code.scrollLeft=600; await new Promise(r=>setTimeout(r,200)); const ta=document.querySelector('[data-probe-ta]').getBoundingClientRect(); const cr=code.getBoundingClientRect(); return {scrollLeft: code.scrollLeft, ta: [Math.round(ta.left),Math.round(ta.right)], code:[Math.round(cr.left),Math.round(cr.right)]} }
```

Clean up (stop Vite by its saved PID; close the browser; remove the worktree with the symlink removed first):

```sh
kill "$(cat "$SCRATCH/vite.pid")"
playwright-cli -s=probe close
rm "${SCRATCH:?}/wt/webui/node_modules"
git -C "$REPO" worktree remove --force "$SCRATCH/wt"
```
