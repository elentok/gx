# Cursor scroll into view in the virtualized large-file box (map ticket gx:human-review-comment-and-copy/10)

Question: does a keyboard line cursor stay visible in the Diff page's virtualized large-file box? Ticket 03 (`research/pierre-keyboard-selection`, `docs/research/human-review-comment-and-copy-03-pierre-keyboard-selection.md`, item 5) checked from source only that gx can scroll the cursor row into view. This note ran it in a real browser (Chromium through `playwright-cli`).

Sources: `@pierre/diffs` 1.6.4 `dist/` (paths below are relative to `node_modules/@pierre/diffs/dist/`), gx `webui/src/diff/`, and the probe runs in `Probe commands`. Facts marked "run" came from the browser probe. Facts marked "source" were read from code only.

## Verdict

Yes, with two required pieces and one trap. A cursor stays visible in the virtualized box if gx scrolls in two steps:

1. Pierre API step (needed for rows the virtualizer has not rendered): `virtualizer.scrollTo({ top })` with `top` from `instance.getLinePosition(line, side)`.
2. DOM step, once the row exists: `row.scrollIntoView({ block: "nearest" })` on the row in the diff's shadow root, with `scroll-padding-top` on `[data-testid="diff-pane"]` equal to the sticky `PathLine` height.

Step 1 alone fails in two cases (the pane is shorter than the box; wrap on). Step 2 alone cannot find an unrendered row. Step 2 without the padding hides the row under the sticky file path line when the cursor moves up. Both sides of this are run, not inferred.

## Setup that was run

- gx's own scenarios hold no large file: `Large` is set when a file's patch is over 2000 lines or 60 KiB (`git/rangediff/rangediff.go:18-20, 247`), and no fixture scenario has such a patch. So the probe is a temporary Vite page that mounts the real `DiffFileCard` (and so the real `DiffBody`, the real `Virtualizer`, the real sticky `PathLine`) inside the same wrapper shape as `DiffPage` (a grid with a `data-testid="diff-pane"` box with `overflowY="auto"`, `DiffPage.tsx:381-404, 421-436`). The patch is generated: 6000 old lines, 301 change blocks (3 deletions, 4 additions) with 3 context lines each side, 11 unmodified lines collapsed between blocks, and the last hunk reaching the end of the file. That is about 4000 rows in the box. `fetchPatch` and `fetchBlob` are mocked, so the expand rows work.
- The card first shows "Large diff, collapsed (2107 lines) Load diff" (`DiffFileCard.tsx:122-134, 162`). The probe clicks it, as a person must.
- Local, uncommitted change to `DiffBody.tsx` only to reach the controlled `selectedLines` and the instances (full diff in `Probe commands`): `selectedLines` from React state (`null` start), `onPostRender` stores the instance and host, and a child of the `<Virtualizer>` calls `useVirtualizer()`. Product code is not committed.
- Layout facts of the real page (source): the box is `<Virtualizer style={{ height: "70vh", overflow: "auto" }}>` (`DiffBody.tsx:138`), so there are two nested scroll containers: the inner 70vh box and the `diff-pane` (`DiffPage.tsx:382`). `PathLine` is `position: sticky; top: 0; z-index: 1` in the pane (`DiffFileCard.tsx:17-35`), above the box, not inside it.
- Viewports: 1280x720 and 390x800 (the phone layout in `DiffPage.tsx:405-420` is one column). `hdr` in the probe pads the page above the diff to make the pane shorter than the box. In gx the pane height depends on the real page chrome, so a pane shorter than `PathLine` + 70vh is plausible on a short window or a phone in landscape.

## Which mechanism scrolls the row into view

Exact calls that worked (all in `probe-steps.js`, mechanism "ACP"):

```js
// inst  = FileDiff instance from options.onPostRender(node, inst); under a Virtualizer it is a VirtualizedFileDiff
// node  = the `diffs-container` host (first argument of onPostRender)
// virt  = useVirtualizer() called in a child of gx's <Virtualizer>
const pos = inst.getLinePosition(line, side)            // { top, height } from layout, no DOM
const cur = virt.getScrollTop()
const viewH = virt.getRoot().clientHeight               // the 70vh box
const top = virt.getOffsetInScrollContainer(node) + pos.top
const pad = 19 * 2
let target = cur
if (top < cur + pad) target = top - pad
else if (top + pos.height > cur + viewH - pad) target = top + pos.height - viewH + pad
if (target !== cur) virt.scrollTo({ top: target })      // clamps, scrolls the box, queues a render
// after the row exists in node.shadowRoot (poll per animation frame):
pane.style.scrollPaddingTop = pathLine.getBoundingClientRect().height + "px"
row.scrollIntoView({ block: "nearest" })
```

- `getLinePosition(lineNumber, side)` is on `VirtualizedFileDiff` (`components/VirtualizedFileDiff.js:267-342`, public in `VirtualizedFileDiff.d.ts:44`). It walks the layout and returns `{ top, height }` for any line, rendered or not. The `onPostRender` instance is typed as `FileDiff`, so gx needs an `instanceof VirtualizedFileDiff` check or a cast. The probe's instance had the method (run).
- `Virtualizer.getOffsetInScrollContainer(element)` and `scrollTo({ top, behavior })` are public (`components/Virtualizer.js:189-191, 378-392`). `getScrollTop()` is public; `getRoot()` returns the scroll box (`Virtualizer.d.ts:49, 55, 67, 69`). `scrollTo` clamps the value, scrolls the root and queues the render on `requestAnimationFrame` (`managers/UniversalRenderingManager.js:4-6`).
- `useVirtualizer()` is exported by `@pierre/diffs/react` (`react/Virtualizer.js:29-31`).
- The row appears 20 to 280 ms after the `scrollTo` (run: `ms=` column in all runs), so the DOM step has to wait for it, for example in `onPostRender` or a per-frame poll with a cap.
- `FileDiff.revealLine(n)` is not a scroll. It only expands a collapsed gap (`components/FileDiff.js:1168-1206`) and returns `false` while the diff is partial (`:1171`). Do not use it for scrolling.
- `isLineRenderable` and `getNearestRenderableLine` return "renderable" / the same line for every line while the diff is partial (`utils/virtualDiffLayout.js:94, 130`). Run: with the patch only (blobs not loaded), `isLineRenderable(2515)` was `true` and `getNearestRenderableLine(2515, "down")` was `2515` for a line inside a collapsed gap. After `expandHunk` loaded the blobs, the same calls gave `false` and `2521` (down) for that gap line. So they can skip gaps only after the blobs load. This refines ticket 03 "What gx must build" item 3, which did not separate the partial state.

## Rows not yet rendered

Run, 1280x720, unified, no wrap, `hdr=40` (box inside the pane; all rows below were visible in the box and the pane, none under `PathLine`):

| Jump | Row in DOM before | Row after `getLinePosition` + `scrollTo` |
| --- | --- | --- |
| line 4 (top) | yes | visible |
| line 2104 (about 31,000 px down) | no | visible, 55 to 125 ms |
| line 5254 (about 76,000 px) | no | visible |
| line 6295 (last change block, about 91,000 px) | no | visible |
| line 6301 (last row of the file, context) | yes | visible, with the row 37 px above the box bottom (end of file reachable) |
| deletion line 5004 (back up, other side) | no | visible |
| line 2104 again (back up) | no | visible |
| line 1 (top) | no | visible |

- A DOM-only attempt fails for an unrendered row: `scrollIntoView` had nothing to call (`bFound=false` for line 2104 in the first run of the script with mechanism "B"; the row is not in the shadow root, so a query for `[data-line="2104"]` returns nothing). This is why ticket 03 pointed at `getLinePosition` (run, confirms item 5).
- The cursor is drawn: the row had `data-selected-line="first"` or `"single"` on arrival, so a controlled `selectedLines` set before the scroll shows on the row when it renders (run).
- Split view (1280x720, `hdr=400`, ACP) behaved the same, including the deletion line and the end of file (run).

## Cases where the cursor row ends up hidden

Each case below is run unless marked source.

1. Pane shorter than the box (the pane scrolls, the box is taller than what shows). The Pierre-only step scrolls only the inner box. In the run (`hdr=400`: pane 288 px, box 504 px) the row was in the box but outside the pane for 4 of 8 jumps (for example line 2104: row top 735, pane bottom 704). The cursor was invisible. The fix is the DOM step, which scrolls the pane too (run: all 8 visible).
2. Sticky `PathLine` covers the row. With the DOM step and no padding, jumping up put the row under `PathLine` in 3 of 8 jumps (row 416-435, path bottom 445, `underPath=true`). `scrollIntoView` does not know about sticky headers. Setting `scroll-padding-top` on `diff-pane` to the `PathLine` height fixed all 8 (run, "ACP": the row ended at 445-464, just below the header). The padding must be on the nearest scrolling ancestor that scrolls, here `diff-pane`.
3. Wrap on. Row heights are estimated until measured, so `getLinePosition` drifts. Run: 390 px wide, `wrap=1`, `hdr=10` (pane taller than the box), Pierre-only step: three downward jumps ended with the row below the box (row top 1921, 1921, 1496 against a box bottom of 615; `visible=false`). Adding the DOM step after the row appears made all 8 visible (run, "AC"). So the DOM step is not optional with wrap on. Source: estimated heights are used until the row is measured (`VirtualizedFileDiff.js:169, 267-342`); the drift itself was seen, its exact cause was not traced.
4. Collapsed gap (partial diff, blobs not loaded). For a line inside a gap there is no row. `getLinePosition` returns the separator's position (run: line 4515 gave `{ height: 32 }`, the "11 unmodified lines" row; source `VirtualizedFileDiff.js:294-308`), and the scroll brought the separator into the box. No `data-selected-line` is drawn anywhere (run: 0 marked elements), so the cursor is invisible while it sits on a gap line. gx must skip the gap or expand it (`expandHunk`, ticket 03 item 4), as ticket 03 said. A trailing collapsed gap behaves the same by source (`VirtualizedFileDiff.js:322-336`); the probe's last hunk reached the end of the file, so it was not run.
5. Narrow screen, phone layout (390x800, wrap on, `hdr=300`, pane 468 px, box 560 px): the two-step method kept all 8 jumps visible, with `PathLine` padding (run).
6. End of file and start of file: line 6301 (last row) and line 1 were visible after the two steps in every run (unified, split, wrap). Without the DOM step they were visible in the runs where the pane was taller than the box and wrap was off.
7. Page scroll vs inner box: gx's scroller is the inner box, not the page (`DiffBody.tsx:138`), and Pierre supports both (`Virtualizer.js:370-389` handles a `Document` root). Nothing above changes if the container changes, but the offset call must use the same `Virtualizer` instance that wraps the diff.

Not run: a cursor inside a saved-comment annotation row; the "narrowed" parts view (one `DiffBody` per commit, none of them virtualized unless `large`); a worktree refetch while the cursor sits in a large file; very long lines in no-wrap mode (horizontal scroll). Horizontal scroll was not checked.

## What this means for the design

- Build the scroll as a small helper that takes `(instance, virtualizer, host, pane, pathLine, line, side)` and does the two steps. The first step is skipped when the line is already inside the box with a margin. The second step waits for the row and then calls `scrollIntoView({ block: "nearest" })`.
- Set `scroll-padding-top` on the diff pane to the sticky header's height (it is a fixed `PathLine`, one line plus `pb="2"`, so about 29 px in the probe). Do not rely on `scrollIntoView` alone.
- Keep the row model in gx (ticket 03 item 2); do not read row positions from the DOM, because off-screen rows are not there.
- A non-large file is not virtualized and needs only the DOM step (source, `DiffBody.tsx:137`); it was not run here.

## Notes

- `FileDiff.getRenderedDiff()` is `protected` in the typings (`components/FileDiff.d.ts:236`); the probe called it once in a throwaway `eval` only; only `getLinePosition`, `isLineRenderable`, `getNearestRenderableLine`, `expandHunk`, `getLineIndex` and the virtualizer methods above were used in the final probe scripts.
- The probe used the dependencies of another worktree (`@pierre/diffs` 1.6.4, verified in its `package.json`), through a symlinked `node_modules`.
- No follow-up was filed: no gx tool misbehaved and no gx data sources disagreed.

## Probe commands

The probe ran in a throwaway worktree of the design branch. Nothing from it is committed except this file. Use `pnpm run`/`pnpm exec` normally if the worktree has its own installed `node_modules`; here a symlink to another worktree's `webui/node_modules` was used and Vite was started directly, because `pnpm` tries to install into a symlinked `node_modules`.

```sh
SCRATCH=<scratchpad dir>
REPO=<gx repo worktree on the design branch>
DEPS=<a worktree whose webui/node_modules has @pierre/diffs 1.6.4 installed>
git -C "$REPO" worktree add -b research/human-review-cursor-scroll "$SCRATCH/wt-cursor" HEAD
ln -s "$DEPS/webui/node_modules" "$SCRATCH/wt-cursor/webui/node_modules"
playwright-cli -s=preflight open about:blank
playwright-cli -s=preflight close
```

Apply the local `DiffBody.tsx` change (do not commit it):

```diff
--- a/webui/src/diff/DiffBody.tsx
+++ b/webui/src/diff/DiffBody.tsx
@@ -1,7 +1,12 @@
 import { registerCustomCSSVariableTheme } from "@pierre/diffs"
-import type { DiffLineAnnotation, FileDiffLoadedFiles, FileDiffMetadata } from "@pierre/diffs"
-import { PatchDiff, Virtualizer } from "@pierre/diffs/react"
-import { useMemo } from "react"
+import type {
+  DiffLineAnnotation,
+  FileDiffLoadedFiles,
+  FileDiffMetadata,
+  SelectedLineRange,
+} from "@pierre/diffs"
+import { PatchDiff, Virtualizer, useVirtualizer } from "@pierre/diffs/react"
+import { useEffect, useMemo, useState } from "react"
 import type { DiffBlobsBody } from "./api"
@@ (before `export const THEME_NAME`)
+function ProbeHook() {
+  const v = useVirtualizer()
+  useEffect(() => {
+    ;(window as unknown as Record<string, unknown>).__virt = v
+  }, [v])
+  return null
+}
+
@@ (in DiffBody, after `const lineAnnotations = ...`)
+  const [sel, setSel] = useState<SelectedLineRange | null>(null)
+  useEffect(() => {
+    ;(window as unknown as Record<string, unknown>).__setSel = setSel
+  }, [])
@@ (in the options object, after `unsafeCSS: UNSAFE_CSS,`)
+      onPostRender: (node: HTMLElement, inst: unknown) => {
+        const w = window as unknown as Record<string, unknown>
+        w.__node = node
+        w.__inst = inst
+      },
@@ (the end of DiffBody)
-  const diff = <PatchDiff patch={patch} options={options} lineAnnotations={lineAnnotations} />
+  const diff = (
+    <PatchDiff
+      patch={patch}
+      options={options}
+      lineAnnotations={lineAnnotations}
+      selectedLines={sel}
+    />
+  )
   if (!large) return diff
-  return <Virtualizer style={{ height: "70vh", overflow: "auto" }}>{diff}</Virtualizer>
+  return (
+    <Virtualizer style={{ height: "70vh", overflow: "auto" }}>
+      <ProbeHook />
+      {diff}
+    </Virtualizer>
+  )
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

`webui/src/probe/main.tsx` (query: `view=split|unified`, `wrap=1`, `mode=dense|sparse`, `hdr=<px above the diff>`):

```tsx
import { Box, ChakraProvider } from "@chakra-ui/react"
import { createRoot } from "react-dom/client"
import "../ui/fonts.css"
import { system } from "../ui/theme"
import { DiffFileCard } from "../diff/DiffFileCard"

const q = new URLSearchParams(location.search)
const view = q.get("view") === "split" ? "split" : "unified"
const wrap = q.get("wrap") === "1"
const mode = q.get("mode") ?? "dense" // dense: a change block every STEP lines
const N = 6000
const STEP = mode === "dense" ? 20 : 400

// Old file: "line i". Each block replaces 3 old lines at P with 4 new lines.
const positions: number[] = []
for (let p = 4; p <= N - 5; p += STEP) positions.push(p)
if (positions[positions.length - 1] !== N - 5) positions.push(N - 5)

function build() {
  const oldLines = Array.from({ length: N }, (_, i) => `line ${i + 1} ` + "x".repeat(i % 7 === 0 ? 160 : 10))
  const newLines: string[] = []
  const patch: string[] = ["diff --git a/big.txt b/big.txt", "--- a/big.txt", "+++ b/big.txt"]
  let cursorOld = 1
  let shift = 0
  for (const p of positions) {
    for (let i = cursorOld; i < p; i++) newLines.push(oldLines[i - 1])
    const ctxStart = p - 3
    const end = Math.min(N, p + 5)
    const hunk: string[] = []
    for (let i = ctxStart; i < p; i++) hunk.push(" " + oldLines[i - 1])
    for (let i = p; i < p + 3; i++) hunk.push("-" + oldLines[i - 1])
    for (let k = 0; k < 4; k++) {
      const t = `new ${p}.${k}`
      hunk.push("+" + t)
      newLines.push(t)
    }
    for (let i = p + 3; i <= end; i++) hunk.push(" " + oldLines[i - 1])
    patch.push(`@@ -${ctxStart},${end - ctxStart + 1} +${ctxStart + shift},${end - ctxStart + 2} @@`)
    patch.push(...hunk)
    shift += 1
    cursorOld = p + 3
  }
  for (let i = cursorOld; i <= N; i++) newLines.push(oldLines[i - 1])
  return { patch: patch.join("\n") + "\n", oldText: oldLines.join("\n") + "\n", newText: newLines.join("\n") + "\n" }
}
const data = build()

const file = { path: "big.txt", status: "M", added: positions.length * 4, deleted: positions.length * 3, large: true }
const range = { project: "p", firstSha: "a", secondSha: "b" }
const phone = innerWidth < 700

const card = (
  <DiffFileCard
    file={file}
    range={range}
    view={view}
    wrap={wrap}
    fetchPatch={async () => data.patch}
    fetchBlob={async () => ({
      merge_base: "a",
      tip: "b",
      old: { kind: "text", text: data.oldText },
      new: { kind: "text", text: data.newText },
    })}
  />
)
// Same shape as DiffPage: a grid with a left column and the overflowY pane that holds the card.
createRoot(document.getElementById("root")!).render(
  <ChakraProvider value={system}>
    <Box h="100vh" display="flex" flexDirection="column" p="4">
      <Box style={{ height: Number(q.get("hdr") ?? 40) }}>header</Box>
      <Box flex="1" minH="0" display={phone ? "flex" : "grid"} gridTemplateColumns="300px minmax(0, 1fr)" gridTemplateRows="minmax(0, 1fr)" gap="4" flexDirection="column">
        {!phone && <Box overflowY="auto">tree</Box>}
        <Box data-testid="diff-pane" minW="0" minH="0" overflowY="auto" flex="1">
          <Box data-testid="diff-area">{card}</Box>
        </Box>
      </Box>
    </Box>
  </ChakraProvider>,
)
```

Start Vite as a background shell call, and save its task id so it is stopped by that id only (never by name):

```sh
cd "$SCRATCH/wt-cursor/webui" && ./node_modules/.bin/vite --port 5199 --strictPort
```

`probe-load.js` (click "Load diff", wait for the instances, report sizes):

```js
async page => {
  await page.getByRole('button', { name: 'Load diff' }).click();
  await page.waitForFunction(() => !!window.__inst && !!window.__virt && !!window.__setSel && !!document.querySelector('[data-testid=file-card]'));
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
  return await page.evaluate(() => {
    const pane = document.querySelector('[data-testid=diff-pane]');
    const root = window.__virt.getRoot();
    return { vh: innerHeight, vw: innerWidth, paneH: pane.clientHeight, paneScrollH: pane.scrollHeight, boxH: root.clientHeight };
  });
}
```

`probe-steps.js` (the jump sequence; mechanism from the page's `mech` query: `A` Pierre API only, `AC` plus `scrollIntoView`, `ACP` plus `scroll-padding-top`; `B` DOM-only, used in an earlier version of the script that had a line-2104 step, where the row was not found):

```js
async page => {
  const M = new URL(page.url()).searchParams.get("mech") ?? "A";
  const STEPS = [
    { line: 4, side: "additions", mech: M },
    { line: 2104, side: "additions", mech: M },
    { line: 5254, side: "additions", mech: M },
    { line: 6295, side: "additions", mech: M },
    { line: 6301, side: "additions", mech: M },
    { line: 5004, side: "deletions", mech: M },
    { line: 2104, side: "additions", mech: M },
    { line: 1, side: "additions", mech: M },
  ];
  const out = [];
  for (const s of STEPS) {
    out.push(
      await page.evaluate(async ({ line, side, mech }) => {
        const w = window;
        const inst = w.__inst, virt = w.__virt, node = w.__node, setSel = w.__setSel;
        const root = virt.getRoot();
        const pane = document.querySelector("[data-testid=diff-pane]");
        const pathEl = document.querySelector("[data-testid=file-path]");
        const rowOf = () => {
          const all = [...node.shadowRoot.querySelectorAll(`[data-line="${line}"]`)].filter((e) => {
            const t = e.getAttribute("data-line-type") ?? "";
            return side === "deletions" ? t === "change-deletion" : t !== "change-deletion";
          });
          return all[0] ?? null;
        };
        const frames = () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
        setSel({ start: line, end: line, side });
        await frames();
        const res = { line, side, mech, renderable: inst.isLineRenderable(line), renderedBefore: !!rowOf() };
        const pos = inst.getLinePosition(line, side);
        res.pos = pos;
        if (mech.startsWith("A") && pos) {
          const cur = virt.getScrollTop();
          const viewH = root.clientHeight;
          const top = virt.getOffsetInScrollContainer(node) + pos.top;
          const pad = 19 * 2;
          let target = cur;
          if (top < cur + pad) target = top - pad;
          else if (top + pos.height > cur + viewH - pad) target = top + pos.height - viewH + pad;
          res.target = Math.round(target);
          res.cur = Math.round(cur);
          if (target !== cur) virt.scrollTo({ top: target });
        } else if (mech === "B") {
          const r = rowOf();
          res.bFound = !!r;
          if (r) r.scrollIntoView({ block: "nearest" });
        }
        const t0 = performance.now();
        let row = null;
        while (performance.now() - t0 < 2000) {
          await frames();
          row = rowOf();
          if (row) break;
        }
        res.msToRow = row ? Math.round(performance.now() - t0) : null;
        await frames();
        row = rowOf();
        if (row && mech === "AC") {
          row.scrollIntoView({ block: "nearest" });
          await frames();
          row = rowOf();
        }
        if (row && mech === "ACP") {
          // scrollIntoView with the pane's scroll-padding-top set to the sticky header height
          pane.style.scrollPaddingTop = Math.ceil(pathEl.getBoundingClientRect().height) + "px";
          row.scrollIntoView({ block: "nearest" });
          await frames();
          row = rowOf();
        }
        if (row) {
          const rr = row.getBoundingClientRect();
          const bb = root.getBoundingClientRect();
          const pb = pane.getBoundingClientRect();
          const pl = pathEl.getBoundingClientRect();
          res.row = { top: Math.round(rr.top), bottom: Math.round(rr.bottom), h: Math.round(rr.height), sel: row.getAttribute("data-selected-line") };
          res.box = { top: Math.round(bb.top), bottom: Math.round(bb.bottom) };
          res.pane = { top: Math.round(pb.top), bottom: Math.round(pb.bottom) };
          res.pathBottom = Math.round(pl.bottom);
          res.inBox = rr.top >= bb.top - 1 && rr.bottom <= bb.bottom + 1;
          res.inPane = rr.top >= pb.top - 1 && rr.bottom <= pb.bottom + 1;
          res.underPath = rr.top < pl.bottom - 1;
          res.visible = res.inBox && res.inPane && !res.underPath;
        } else res.visible = false;
        res.boxScrollTop = Math.round(root.scrollTop);
        res.paneScrollTop = Math.round(pane.scrollTop);
        return res;
      }, s),
    );
  }
  return out.map((r) => `${r.side[0]}${r.line} ${r.mech} before=${r.renderedBefore} ms=${r.msToRow} visible=${r.visible} inBox=${r.inBox} inPane=${r.inPane} underPath=${r.underPath} row=${r.row ? r.row.top + "-" + r.row.bottom : "none"} box=${r.box ? r.box.top + "-" + r.box.bottom : ""} pane=${r.pane ? r.pane.top + "-" + r.pane.bottom : ""} path=${r.pathBottom} boxST=${r.boxScrollTop} paneST=${r.paneScrollTop}`);
}
```

`probe-gap.js` (a line inside a collapsed gap, before the blobs load):

```js
async page => {
  return await page.evaluate(async () => {
    const w = window;
    const inst = w.__inst, virt = w.__virt, node = w.__node;
    const root = virt.getRoot();
    const frames = () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
    const res = {};
    const line = 4515; // inside a collapsed gap (partial diff: blobs not loaded)
    w.__setSel({ start: line, end: line, side: "additions" });
    await frames();
    res.renderable = inst.isLineRenderable(line);
    res.nearestDown = inst.getNearestRenderableLine(line, "down");
    const pos = inst.getLinePosition(line, "additions");
    res.pos = pos;
    virt.scrollTo({ top: virt.getOffsetInScrollContainer(node) + pos.top - 100 });
    const t0 = performance.now();
    let sep = null;
    while (performance.now() - t0 < 2000) {
      await frames();
      const bb = root.getBoundingClientRect();
      const all = [...node.shadowRoot.querySelectorAll("[data-separator]")].filter((e) => {
        const r = e.getBoundingClientRect();
        return r.height > 0 && r.top >= bb.top && r.bottom <= bb.bottom;
      });
      if (all.length) { sep = all; break; }
    }
    res.separatorsInBox = sep ? sep.length : 0;
    res.sepTexts = sep ? sep.map((e) => e.textContent.trim().slice(0, 40)) : [];
    const bb = root.getBoundingClientRect();
    res.sepTop = sep ? Math.round(sep[0].getBoundingClientRect().top - bb.top) : null;
    res.selectedAttrs = [...node.shadowRoot.querySelectorAll("[data-selected-line]")].length;
    return res;
  });
}
```

The runs (each URL is opened, then `probe-load.js`, then `probe-steps.js`; `SCRIPTS` holds the four scripts above):

```sh
SCRATCH=<scratchpad dir>
SCRIPTS=<dir that holds probe-load.js, probe-steps.js, probe-gap.js>
B=http://127.0.0.1:5199/probe.html
playwright-cli -s=probe open "$B?mode=dense&hdr=40&mech=A"
playwright-cli --raw -s=probe run-code --filename="$SCRIPTS/probe-load.js"
playwright-cli --raw -s=probe run-code --filename="$SCRIPTS/probe-steps.js"
# gap line, before the blobs load (same page, fresh load):
playwright-cli --raw -s=probe run-code --filename="$SCRIPTS/probe-gap.js"
# the other runs: goto the URL, run probe-load.js, run probe-steps.js
playwright-cli -s=probe goto "$B?mode=dense&hdr=400&mech=A"      # pane shorter than box, API step only
playwright-cli -s=probe goto "$B?mode=dense&hdr=400&mech=AC"     # plus scrollIntoView (hidden under PathLine)
playwright-cli -s=probe goto "$B?mode=dense&hdr=400&mech=ACP"    # plus scroll-padding-top (fixed)
playwright-cli -s=probe goto "$B?mode=dense&hdr=400&view=split&mech=ACP"
playwright-cli -s=probe resize 390 800
playwright-cli -s=probe goto "$B?mode=dense&hdr=300&wrap=1&mech=ACP"   # phone layout
playwright-cli -s=probe goto "$B?mode=dense&hdr=10&wrap=1&mech=A"      # wrap, API step only (misses)
playwright-cli -s=probe goto "$B?mode=dense&hdr=10&wrap=1&mech=AC"     # wrap, both steps (all visible)
playwright-cli -s=probe resize 1280 720
```

The partial-vs-loaded check of `isLineRenderable` (page from the first run, after `probe-load.js`; line 2515 is inside a gap):

```sh
playwright-cli --raw -s=probe eval "async () => { const i = window.__inst; const before = [i.isLineRenderable(2515), i.getNearestRenderableLine(2515,'down')]; i.expandHunk(120, 'up', 1); await new Promise(r => setTimeout(r, 1500)); const j = window.__inst; return { before, after: [j.isLineRenderable(2515), j.getNearestRenderableLine(2515,'down'), j.getNearestRenderableLine(2515,'up')] } }"
```

Clean up (stop Vite by its saved task id; close the browser; remove the worktree with the symlink removed first):

```sh
playwright-cli -s=probe close
rm "$SCRATCH/wt-cursor/webui/node_modules"
git -C "$REPO" worktree remove --force "$SCRATCH/wt-cursor"
```
