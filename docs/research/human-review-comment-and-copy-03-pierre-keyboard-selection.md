# Pierre keyboard selection (map ticket gx:human-review-comment-and-copy/03)

Question: can gx drive `@pierre/diffs` 1.6.4 line selection fully by keyboard on every Diff page kind (refs, epic range, worktree), and what must gx build? This tests Assumption A1.

Sources: the installed package's `dist/` (type files and JS, version 1.6.4) and gx's `webui/src/diff/`. Paths below are relative to the package's `dist/`. Facts marked "run" came from a jsdom probe against the real package (see `Probe commands`). Facts marked "source" were read from the code but not run. Nothing here ran in a real browser: jsdom has no layout, so scrolling and virtualization are source-only.

## Verdict

A1 holds, with one correction: Pierre has no keyboard cursor. It draws a selection you give it, but it handles no keys at all. gx must own the cursor and the selection state, and feed it to Pierre as a controlled `selectedLines`. Nothing in Pierre blocks this on any of the three page kinds. Two parts are source-only and need a browser check in implementation: scrolling inside the `Virtualizer`, and the row model for a virtualized large file.

## What works as is

- Controlled `selectedLines` draws with no mouse event (run). `PatchDiff` takes `selectedLines?: SelectedLineRange | null` (`react/types.d.ts:39`). Any value other than `undefined` turns on controlled mode (`react/utils/useFileDiffInstance.js:21`) and is written after every render (`:134`). The write ends in `InteractionManager.renderSelection` (`managers/InteractionManager.js:804-861`), which sets `data-selected-line` on the gutter cell and the code row for every row in the range. Values: `single`, or `first` / empty / `last` for a span. This is true with `enableLineSelection` off and no pointer option set.
- The selection is drawn even when its line sits in a collapsed region: no row is drawn and no error is thrown (run). After the user expands the gap, the same selection appears on the new row with no new prop (run: line 12 showed `sel=single` after the expand).
- `onLineSelected` fires for a prop-driven change (run). `setSelection` notifies whenever the range changed and `notify` is not `false` (`InteractionManager.js:94-106`). So the echo arrives once per change. `onLineSelectionChange` does not fire for it: it is the pointer-drag delta only (`:865-867`, run: zero calls). An instance write with `{ notify: false }` gives no callback (run).
- A selection can span a deleted line and an added line in unified view (run). `{ start: 5, side: "deletions", end: 6, endSide: "additions" }` drew the contiguous row span del5 (first), del6, add5, add6 (last). `endSide` is only needed when it differs from `side` (`buildSelectionRange`, `:914-921`). The range may also run backwards (`start` after `end`): the draw uses min and max of the row indexes (`:822-823`).
- In split view the same range marks the same row-index span in both columns (run): the row index is shared by the two columns.
- Row indexes are absolute and stable (run, source). Every row has `data-line-index="<unified>,<split>"` counted from the top of the file, including expanded context. `FileDiff.getLineIndex(lineNumber, side)` (`components/FileDiff.js:162-222`, public in `FileDiff.d.ts:173`) returns `[unified, split]` for any line, collapsed or not. After the expand it matched the DOM: line 12 gave `[13, 11]` and the row had `data-line-index="13,11"`.
- A saved comment or a composer can be drawn under a line (run). `lineAnnotations` plus `renderAnnotation` puts a React node in a light-DOM child `<div slot="annotation-<side>-<line>">` of the `diffs-container` host (`react/utils/renderDiffChildren.js:31-34`, `utils/getLineAnnotationName.js:3`). Pierre adds a `data-line-annotation` row after the line with a `<slot>` for it. A selection on that line also marks the annotation row (`last`), so the comment box sits inside the highlight (`InteractionManager.js:842-850`).
- Focus works in that node (run). A `<textarea>` in the annotation became `document.activeElement` and a `keydown` from it reached a `document` listener with `target` the textarea. The node is light DOM, so the shadow root does not retarget it.
- Pierre registers no key handlers in `FileDiff` or `InteractionManager` (`rg keydown` over `dist/` finds only the editor, its search panel, `CodeView` and a bundled worker). Shadow-root rows have no `tabindex` (run: zero). So Pierre will not fight gx's keys, and it gives no focus target of its own.
- `FileDiff` instances are reachable from React with no ref: the `onPostRender(node, instance, phase)` option (`FileDiff.d.ts:66`, `FileDiff.js:799-812`) passes the live instance on mount and on every update (run: it was set). The instance has public `setSelectedLines(range, { notify, activeLineSide, lineNumberOnly })`, `getLineIndex`, `isLineRenderable`, `getNearestRenderableLine`, `revealLine` and `expandHunk` (`FileDiff.d.ts:173-300`).

## What gx must build

1. A cursor model above `DiffBody`: `{ anchor, head }` as `{ lineNumber, side }` points. Plain arrows move both. Shift+arrows move `head`. The selection passed to Pierre is the normalised `SelectedLineRange` (`start` = anchor, `end` = head, `endSide` only when it differs). Pierre draws the selection as the cursor too (a one-line selection is the cursor row), so no second marker is needed. `setEditorActiveLine` exists (`FileDiff.js:302-308`) but belongs to the editor and mixes in the selection colour; do not use it as a cursor.
2. A pure row model of the patch: the ordered list of rows with `{ side, lineNumber, kind }` for unified and for split, built from the patch text gx already has (extend `lineAnchors` in `DiffBody.tsx:60-85`, which already tracks old and new numbers per hunk). Rules from Pierre, to copy and unit test:
   - Unified: one row per `-`, `+` and context line. A context row uses the new-file number and `side: "additions"` (the unified context row's `data-line` is the new number; run, and `getAnnotationSide` defaults to additions, `InteractionManager.js:1175-1181`).
   - Split: a change block of d deletions and a additions makes `max(d, a)` rows. Row i holds deletion i (if i < d) and addition i (if i < a). A context row is in both columns, with the old number on the left and the new number on the right (run). gx should pick `additions` for context in both views.
   - Up and down in split: move by row index, and keep the side if the next row has that side, else use the other side.
   - Cross hunks: skip the separator and the "no newline" marker. They have no `data-line-index` (run: `data-separator`, `data-content-buffer`).
3. Gap rows. Between hunks, before the first and after the last, the rows exist only after an expand. Ask Pierre instead of tracking expansion: `instance.isLineRenderable(n)` (new-file numbers; false only for a line inside a collapsed gap) and `getNearestRenderableLine(n, "up" | "down")` (`FileDiff.js:1145-1167`, built for "sequential caret motion ... like code folds"). The file's line count for the leading and trailing gap comes from the blobs gx already loads in `loadDiffFiles` (`DiffBody.tsx:122-131`): keep the count when it resolves. Partial expansion (up or down slices) is covered by `isLineRenderable`.
4. Keyboard expand. The expand button is `<div role="button" data-expand-button>` with no `tabindex` and no key handler (run; `InteractionManager.js:981-992`). Keyboard users cannot press it. Call `instance.expandHunk(hunkIndex, direction)` (`FileDiff.js:536-540`; `hunkIndex` is the `data-expand-index`, the last index is the trailing gap) when the cursor reaches a separator. It calls `loadFilesIfNecessary`, so it triggers `loadDiffFiles` itself. Do not use `revealLine` first: it returns `false` while the diff is partial (run), and a patch-only diff is partial until the blobs load.
5. Scroll into view.
   - Plain (not virtualized) view: the rows are real elements. Query the host's `shadowRoot` for `[data-line-index="<u>,<s>"]` (open shadow root: `attachShadow({ mode: "open" })`, `components/web-components.js:11`) and call `scrollIntoView({ block: "nearest" })`. The host is the `diffs-container` element under gx's wrapper. Re-run it from `onPostRender`, since rows can appear one render later after an expand.
   - Virtualized view (`large` files, `DiffBody.tsx:138`): rows outside the window are not in the DOM, so a DOM query fails (source). Use the instance method `getLinePosition(lineNumber, side)` (`components/VirtualizedFileDiff.js:267-342`, public in `VirtualizedFileDiff.d.ts:44`), which returns `{ top, height }` from layout, with no DOM. Get the instance from `onPostRender` (it is a `VirtualizedFileDiff` under a `Virtualizer`). Get the `Virtualizer` with `useVirtualizer()` (exported from `@pierre/diffs/react`, `react/Virtualizer.js:29`) called in a child of gx's `<Virtualizer>`. Then `virtualizer.scrollTo({ top: virtualizer.getOffsetInScrollContainer(host) + position.top - margin })` (`components/Virtualizer.js:189-192, 378-392`; both public in `Virtualizer.d.ts:55, 69`). `scrollTo` queues the render, so the row appears one render later; finish with the DOM query from `onPostRender`. Source-only: confirm in a browser.
   - Pierre's own `CodeView.scrollTo({ type: "line", ... })` does this, but it is a different component (multi-file, owns its items and layout). gx's page shows one file at a time through `PatchDiff`, so changing component is more than this feature needs.
6. Annotations only where needed. Pass `lineAnnotations` for lines that hold a composer or a saved comment, and a `renderAnnotation`. Note the current `DiffBody` passes an anchor for every changed line (`DiffBody.tsx:110, 136`) with no `renderAnnotation`: by source, Pierre still adds an annotation row per anchor (`renderers/DiffHunksRenderer.js:1082-1105, 1150-1177`), and any annotation switches the virtualizer to measure every row (`VirtualizedFileDiff.js:169`). That is a side effect to check and stop when comments are added.
7. Event echo handling. Prefer the controlled prop. Treat `onLineSelected` as idempotent: ignore a range equal to gx's own state. Or write through `instance.setSelectedLines(range, { notify: false })`.
8. Mouse parity (optional, same state). With `enableLineSelection: true` and a controlled prop, a pointer drag only proposes a range (`proposedSelectedRange`, `InteractionManager.js:732`) and does not draw it. It reports through `onLineSelectionChange` (live) and `onLineSelected` (on release). gx sets its state from those and the prop draws it. So mouse and keyboard share one state. A textarea inside an annotation does not start a selection: `startLineSelectionFromPointerDown` requires a number-column target (`:306-310`).
9. A key handler at the document or the diff wrapper level, ignoring events whose target is an editable element (the composer textarea), because the shadow rows are not focusable.

## Patch changes under a selection

- Pierre keeps the selection only as line numbers in its instance (`InteractionManager.selectedRange`), re-drawn on every render against the new patch (`setup` calls `setSelectionDirty`, `:63-86`). It does not remap or clear it (run: after a different patch, the old range `5..6` matched no row and nothing was drawn; no error).
- A range past the end of the new patch draws nothing and throws nothing (getLineIndex extrapolates, `FileDiff.js:185-190`). A patch with no hunks (a binary patch) renders no `pre` at all, so the selection is not drawn and nothing throws (run, with `disableErrorHandling: true`).
- So gx must reconcile its own state when the patch changes: clear the selection, or remap it from the line's text or its hunk. Pierre will not do it.
- gx's own data flow already unmounts Pierre on a new patch key. `DiffFileCard` keys the patch fetch by `project, firstSha, secondSha, path, narrowKey, nonce` (`DiffFileCard.tsx:60`), and `useKeyedFetch` returns `undefined` for a new key (`useKeyedFetch.ts:37`), so `Body` shows the spinner and `DiffBody` is unmounted. The Pierre instance, its selection, and any `<textarea>` in an annotation die with it. Cursor, selection and composer drafts must live above `DiffBody` (in the page or the card), keyed by diff source, not inside the annotation.

## Blockers per diff kind

- Refs (`first..second`): no blocker. The patch key is stable. Expand rows work through `loadBlobs`, so the gap rows in the build list apply.
- Epic range: no blocker. It is a ref range with epic context. In a narrowed view (`commits` set), the card renders one `DiffBody` per commit (`DiffFileCard.tsx:90-116`), each with its own patch and its own line numbers. The cursor needs a part index in its point (`{ part, lineNumber, side }`), a range cannot span parts, and up and down must step from the last row of one part to the first row of the next. Narrowed parts have `narrowed` set, so no loader and `hunkSeparators: "simple"`: no expand rows, no gap rows, `expandHunk` not needed (`DiffBody.tsx:111, 132`).
- Worktree: no Pierre blocker, one gx hazard. A window focus event refetches the worktree (`useDiffData.ts:121-126`). New snapshot SHAs give a new patch key, so the card falls back to the spinner and remounts. Unless the state is hoisted as above, a refetch with new SHAs wipes the cursor, the selection, a half-typed comment, and the scroll position (the pane is keyed by file only). The "uncommitted" pick (`uncommittedPicked`) is one more patch range with its own SHAs. A selection must also record which SHAs it was made on, so a saved comment on a snapshot that has changed can be marked stale rather than shown on the wrong line.
- Large and generated files: the card shows "Load diff" first (`DiffFileCard.tsx:162`), so there are no rows until it is loaded; the cursor must skip the file or trigger the load. A loaded large file is virtualized: scrolling needs `getLinePosition` plus `Virtualizer.scrollTo` (not browser-verified), and the DOM holds only a window of rows, so the row list must come from the model, not from the DOM.
- Binary and image files (`ImageDiff.tsx`): no `PatchDiff`, so no lines to select; any comment there is file-level.

## Notes

- Pierre's jsdom run prints `sheet.replaceSync is not a function` from `web-components.ts:24`: jsdom lacks constructed stylesheets. It is harmless for these probes.
- `isLineRenderable`, `getNearestRenderableLine` and `revealLine` use new-file numbers only. A deleted line is always inside a hunk, so it never needs them.
- The unified context row is reported on the new-file number; an annotation for a context line must use `side: "additions"` with the new number to land under the row in both views.
- No follow-up was filed: no gx tool misbehaved and no gx data sources disagreed.

## Probe commands

The probes ran in a throwaway worktree with the web dependencies borrowed from another worktree that has `@pierre/diffs` 1.6.4 installed. `pnpm exec` and `pnpm run` try to install into a symlinked `node_modules` and fail, so Vitest is started with `node` directly.

```sh
SCRATCH=<scratchpad dir>
REPO=<gx repo worktree>
DEPS=<a worktree whose webui/node_modules has @pierre/diffs 1.6.4 installed>
git -C "$REPO" worktree add -b research/pierre-keyboard-selection "$SCRATCH/wt-pierre" HEAD
ln -s "$DEPS/webui/node_modules" "$SCRATCH/wt-pierre/webui/node_modules"
```

Write the three files below to `$SCRATCH/wt-pierre/webui/src/diff/`, then run each one:

```sh
cd "$SCRATCH/wt-pierre/webui"
node ./node_modules/vitest/vitest.mjs run src/diff/pierreProbe.test.tsx
node ./node_modules/vitest/vitest.mjs run src/diff/pierreProbe2.test.tsx
node ./node_modules/vitest/vitest.mjs run src/diff/pierreProbe3.test.tsx
```

Do not commit the symlink or the probe files; remove the worktree when done (`git -C "$REPO" worktree remove --force "$SCRATCH/wt-pierre"`). Probe 2 ran in two passes: the first with the expand done by `revealLine` (it returned `false`, which is the finding), the second with the click shown below.

`pierreProbe.test.tsx`: selection draw, callbacks, a range across del and add, a patch change, an annotation row.

```tsx
import { render, waitFor } from "@testing-library/react"
import { PatchDiff } from "@pierre/diffs/react"
import type { SelectedLineRange } from "@pierre/diffs"
import { expect, test, vi } from "vitest"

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
@@ -3,5 +3,6 @@
 keep1
 keep2
-old1
-old2
+new1
+new2
+new3
 keep3
@@ -20,3 +21,3 @@
 k20
-gone
+here
 k22
`

const PATCH2 = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,2 +1,2 @@
-x
+y
 z
`

function rows(host: HTMLElement) {
  const root = host.querySelector("diffs-container")?.shadowRoot
  const out: string[] = []
  for (const code of root?.querySelectorAll("pre > code") ?? []) {
    const kind = code.hasAttribute("data-deletions")
      ? "del"
      : code.hasAttribute("data-additions")
        ? "add"
        : "uni"
    for (const el of code.children[1]?.children ?? []) {
      const e = el as HTMLElement
      out.push(
        `${kind} idx=${e.getAttribute("data-line-index")} line=${e.getAttribute("data-line")} type=${e.getAttribute("data-line-type")} sel=${e.getAttribute("data-selected-line")} ann=${e.hasAttribute("data-line-annotation")}`,
      )
    }
  }
  return out
}

for (const diffStyle of ["unified", "split"] as const) {
  test(`probe ${diffStyle}`, async () => {
    const onLineSelected = vi.fn()
    const onLineSelectionChange = vi.fn()
    const sel: SelectedLineRange = { start: 5, side: "deletions", end: 6, endSide: "additions" }
    const opts = {
      diffStyle,
      disableFileHeader: true,
      hunkSeparators: "simple" as const,
      onLineSelected,
      onLineSelectionChange,
    }
    const { container, rerender } = render(
      <PatchDiff patch={PATCH} options={opts} selectedLines={sel} />,
    )
    await waitFor(() => expect(rows(container).length).toBeGreaterThan(3), { timeout: 10000 })
    console.log(diffStyle, "ROWS\n" + rows(container).join("\n"))
    console.log(diffStyle, "onLineSelected calls", JSON.stringify(onLineSelected.mock.calls))
    console.log(diffStyle, "onLineSelectionChange calls", JSON.stringify(onLineSelectionChange.mock.calls))

    // patch changes under the selection
    rerender(<PatchDiff patch={PATCH2} options={opts} selectedLines={sel} />)
    await waitFor(() => expect(rows(container).length).toBeGreaterThan(0))
    await new Promise((r) => setTimeout(r, 300))
    console.log(diffStyle, "AFTER PATCH2\n" + rows(container).join("\n"))

    // annotation row
    rerender(
      <PatchDiff
        patch={PATCH}
        options={opts}
        selectedLines={{ start: 5, side: "additions", end: 5 }}
        lineAnnotations={[{ side: "additions", lineNumber: 5, metadata: undefined }]}
        renderAnnotation={() => <textarea data-testid="box" />}
      />,
    )
    await new Promise((r) => setTimeout(r, 500))
    console.log(diffStyle, "WITH ANNOTATION\n" + rows(container).join("\n"))
    const host = container.querySelector("diffs-container")
    console.log(
      diffStyle,
      "slot children",
      Array.from(host?.children ?? []).map((c) => c.outerHTML.slice(0, 120)),
    )
  })
}
```

`pierreProbe2.test.tsx`: expand through a click, line index against the DOM, a selection inside a collapsed gap, a patch with no hunks.

```tsx
import { render, waitFor } from "@testing-library/react"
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
@@ -3,5 +3,6 @@
 l3
 l4
-l5
-l6
+n5
+n6
+n7
 l7
@@ -20,3 +21,3 @@
 l20
-l21
+m21
 l22
`

const oldLines = Array.from({ length: 25 }, (_, i) => `l${i + 1}`)
const newLines = [
  "l1", "l2", "l3", "l4", "n5", "n6", "n7", "l7",
  ...Array.from({ length: 12 }, (_, i) => `l${i + 8}`),
  "l20", "m21", "l22", "l23", "l24", "l25",
]

function rows(host: HTMLElement) {
  const root = host.querySelector("diffs-container")?.shadowRoot
  const out: string[] = []
  for (const code of root?.querySelectorAll("pre > code") ?? []) {
    const kind = code.hasAttribute("data-deletions")
      ? "del"
      : code.hasAttribute("data-additions")
        ? "add"
        : "uni"
    for (const el of code.children[1]?.children ?? []) {
      const e = el as HTMLElement
      if (e.getAttribute("data-line-index") == null) {
        out.push(`${kind} <${e.tagName.toLowerCase()} ${Array.from(e.attributes).map((a) => a.name).join(" ")}>`)
        continue
      }
      out.push(
        `${kind} idx=${e.getAttribute("data-line-index")} line=${e.getAttribute("data-line")} type=${e.getAttribute("data-line-type")} sel=${e.getAttribute("data-selected-line")}`,
      )
    }
  }
  return out
}

for (const diffStyle of ["unified", "split"] as const) {
  test(`expand ${diffStyle}`, async () => {
    let inst: FileDiff<unknown, unknown> | undefined
    let loads = 0
    const opts = {
      diffStyle,
      disableFileHeader: true,
      onPostRender: (_n: HTMLElement, i: FileDiff<unknown, unknown>) => {
        inst = i
      },
      loadDiffFiles: async () => {
        loads++
        return {
          oldFile: { name: "a.go", contents: oldLines.join("\n") + "\n" },
          newFile: { name: "a.go", contents: newLines.join("\n") + "\n" },
        }
      },
    }
    // Line 12 (new file) sits in the collapsed gap; line 21 is a context row after the gap.
    const sel: SelectedLineRange = { start: 12, side: "additions", end: 12 }
    const { container } = render(<PatchDiff patch={PATCH} options={opts} selectedLines={sel} />)
    await waitFor(() => expect(rows(container).length).toBeGreaterThan(3), { timeout: 10000 })
    console.log(diffStyle, "BEFORE EXPAND\n" + rows(container).join("\n"))
    console.log(diffStyle, "renderable(12)", inst?.isLineRenderable(12), "getLineIndex(12,add)", JSON.stringify(inst?.getLineIndex(12, "additions")), "getLineIndex(21,add)", JSON.stringify(inst?.getLineIndex(21, "additions")))
    const root = container.querySelector("diffs-container")?.shadowRoot
    const sepHtml = Array.from(root?.querySelectorAll("[data-separator]") ?? []).map((e) => e.outerHTML.slice(0, 300))
    console.log(diffStyle, "separators", sepHtml)
    const btn = root?.querySelector("[data-expand-button]") as HTMLElement | null
    console.log(diffStyle, "expand button", btn?.outerHTML.slice(0, 200))
    console.log(diffStyle, "revealLine(12) before hydrate ->", inst?.revealLine(12))
    const both = root?.querySelector('[data-expand-index="1"] [data-expand-button]') as HTMLElement
    both.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }))
    await waitFor(() => expect(loads).toBeGreaterThan(0), { timeout: 5000 })
    await new Promise((r) => setTimeout(r, 800))
    console.log(diffStyle, "AFTER REVEAL\n" + rows(container).join("\n"))
    console.log(diffStyle, "renderable(12)", inst?.isLineRenderable(12), "getLineIndex(12,add)", JSON.stringify(inst?.getLineIndex(12, "additions")), "getLineIndex(21,add)", JSON.stringify(inst?.getLineIndex(21, "additions")))
  })
}

test("selection on a patch with no hunks", async () => {
  const empty = `diff --git a/b.bin b/b.bin
index 111..222 100644
Binary files a/b.bin and b/b.bin differ
`
  const { container } = render(
    <PatchDiff
      patch={empty}
      options={{ diffStyle: "unified", disableFileHeader: true, disableErrorHandling: true }}
      selectedLines={{ start: 3, side: "additions", end: 3 }}
    />,
  )
  await new Promise((r) => setTimeout(r, 800))
  const root = container.querySelector("diffs-container")?.shadowRoot
  console.log("EMPTY shadow html", root?.innerHTML.replace(/<style[\s\S]*?<\/style>/g, "").slice(0, 600))
})
```

`pierreProbe3.test.tsx`: focus and key events in an annotation textarea, instance write with and without the echo, `tabindex` count.

```tsx
import { render, waitFor } from "@testing-library/react"
import { PatchDiff } from "@pierre/diffs/react"
import type { FileDiff } from "@pierre/diffs"
import { expect, test, vi } from "vitest"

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
@@ -3,5 +3,6 @@
 l3
 l4
-l5
-l6
+n5
+n6
+n7
 l7
`

test("focus in an annotation textarea, key events, instance selection without echo", async () => {
  let inst: FileDiff<unknown, unknown> | undefined
  const onLineSelected = vi.fn()
  const keys: string[] = []
  document.addEventListener("keydown", (e) => {
    keys.push(`${(e.target as HTMLElement).tagName}`)
  })
  const { container } = render(
    <PatchDiff
      patch={PATCH}
      options={{
        diffStyle: "unified",
        disableFileHeader: true,
        hunkSeparators: "simple",
        onLineSelected,
        onPostRender: (_n: HTMLElement, i: FileDiff<unknown, unknown>) => {
          inst = i
        },
      }}
      lineAnnotations={[{ side: "additions", lineNumber: 5, metadata: undefined }]}
      renderAnnotation={() => <textarea data-testid="box" />}
    />,
  )
  await waitFor(() => expect(inst).toBeDefined(), { timeout: 5000 })
  await new Promise((r) => setTimeout(r, 300))
  const box = container.querySelector("textarea") as HTMLTextAreaElement
  box.focus()
  console.log("activeElement", document.activeElement?.tagName, document.activeElement === box)
  box.dispatchEvent(new KeyboardEvent("keydown", { key: "j", bubbles: true, composed: true }))
  console.log("keydown targets seen at document", keys)
  inst?.setSelectedLines({ start: 5, side: "additions", end: 6 }, { notify: false })
  await new Promise((r) => setTimeout(r, 100))
  console.log("onLineSelected after instance write with notify:false", onLineSelected.mock.calls.length)
  inst?.setSelectedLines({ start: 4, side: "additions", end: 4 })
  console.log("onLineSelected after instance write default", JSON.stringify(onLineSelected.mock.calls))
  const root = container.querySelector("diffs-container")?.shadowRoot
  console.log(
    "selected attrs",
    Array.from(root?.querySelectorAll("[data-selected-line]") ?? []).map(
      (e) => `${e.tagName} ${e.getAttribute("data-line") ?? e.getAttribute("data-column-number")}=${e.getAttribute("data-selected-line")}`,
    ),
  )
  console.log("pre attrs", Array.from(root?.querySelector("pre")?.attributes ?? []).map((a) => a.name))
  console.log("tabindex rows", root?.querySelectorAll("[tabindex]").length)
})
```

Key output, abridged: unified rows for the del5..add6 selection were `idx=4,4 sel=first`, `5,5 sel=""`, `6,4 sel=""`, `7,5 sel=last`; `onLineSelected` calls `[[{"start":5,"side":"deletions","end":6,"endSide":"additions"}]]`; `onLineSelectionChange` calls `[]`; after the click expand, row `idx=13,11 line=12 type=context-expanded sel=single` and `getLineIndex(12, "additions")` `[13,11]`; `revealLine(12)` before hydration `false`; focus `activeElement TEXTAREA true`, `tabindex rows 0`; `notify:false` write gave 0 callbacks.
