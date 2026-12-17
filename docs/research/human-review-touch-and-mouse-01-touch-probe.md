# Touch and mouse on today's Diff page in mobile WebKit

Research for map ticket `gx:human-review-touch-and-mouse/01`. Library: `@pierre/diffs` 1.6.4 (the
version in `webui/pnpm-lock.yaml`; its `InteractionManager.js` is byte-identical to the copy in
`brief-index-rotation`). Browser: Playwright 1.64.1 `webkit` with the `iPhone 15` and `iPad Pro 11`
device profiles (`hasTouch`, `isMobile`), and a 1200x900 desktop WebKit with a mouse.

**Caveat.** Mobile WebKit in Playwright is an approximation of iOS Safari. Nothing here proves real iOS
behavior. Two limits matter most:

- Playwright's `page.touchscreen` has only `tap(x, y)`. It has no touch drag, so a real finger drag was
  not run. The "drag" rows below use synthetic `PointerEvent`s with `pointerType: "touch"`. They run
  the library's code path. They do not run the browser's scroll recogniser, so they cannot show or
  rule out `pointercancel`.
- In this emulation `navigator.maxTouchPoints` is `0`, although `(pointer: coarse)` is true and
  `(hover: hover)` is false.

gx fixture scenario `epic-diff`, file `internal/queue/claim.go` (new lines 40-49; 43-44 deleted, 43-46
added), unified view (the default at both 393px and 834px widths).

## Results, one line per ticket question

| # | Question | Result | Produced by |
|---|---|---|---|
| 1 | Tap on a line number selects, and `data-cursor` follows? | Yes. Tap on number 42: number cell and line get `data-selected-line`, `data-cursor` goes `0:new:40` -> `0:new:42`, `data-range-anchor` `0:new:42`. Events: `pointerdown:touch`, `touchstart`, `pointerup:touch`, `click`. Same on iPhone 15 and iPad Pro 11. | `probe.cjs`, step "tap number 42" |
| 2 | Finger drag down the numbers: range or page scroll? `touch-action`? | Library CSS sets `touch-action: none` on `[data-interactive-line-numbers] [data-column-number]` (computed `none` in WebKit for the number cell, `auto` for `[data-line]`). So a swipe that starts on a number cell is not claimed by the page scroll and gets no scroll `pointercancel`; a swipe on the code text scrolls as usual. A real finger drag was not run (no Playwright API). A synthetic touch-type drag 43 -> 46 on the number column selects 43-46, `data-cursor` `0:new:46`, `data-range-anchor` `0:new:43`. | `probe.cjs` css step and "synthetic touch drag"; `style.js` |
| 3 | Tap on code text selects? | No. Nothing changes (selection and `data-cursor` stay as they were). The library needs the press to start in the number column (`requireNumberColumn: true`). A synthetic touch drag that starts on code text 44 -> 46 also changes nothing. Mouse click and mouse drag on code text also change nothing. | `probe.cjs`, "tap code text of 45", "synthetic touch drag starting on code text" |
| 4 | Second tap on a selected single line unselects (`pendingSingleLineUnselect`)? | Library: yes. The selected highlight clears (about one frame later, `queueRender`) and `onLineSelected(null)` fires. gx: the cursor does **not** follow. `data-cursor` stays `0:new:42` and `data-range-anchor` stays `0:new:42`, because `useCursorBinding.onSelection` returns early on a `null` range (`useCursorBinding.ts` line 56). A tap on a different line replaces the selection. Mouse behaves the same. | `probe.cjs`, "second tap on 42" and "second click on 42" |
| 5 | Gutter utility on touch and mouse hover; can it render a button beside a selected range? | gx does not enable it: no `[data-gutter-utility-slot]` in the DOM on touch or on mouse hover. Library behavior, checked in a harness with the same `PatchDiff` (details below): yes, it renders beside a selected range. | `probe.cjs` (gx), `harness/probe.cjs` (harness) |
| 6 | Mouse for the record: click, drag, Shift+click | Click 42 selects 42 (`data-cursor` `0:new:42`). Second click unselects (cursor stays). Drag 43 -> 46 on numbers selects 43-46 (head `0:new:46`, anchor `0:new:43`). Shift+click 47 extends to 43-47 (head `0:new:47`, anchor stays `0:new:43`). Plain click 48 replaces with 48. | `probe.cjs` with `DEVICE=desktop` |

## Gutter utility, in detail

gx's `DiffBody` passes none of `enableGutterUtility`, `renderGutterUtility`, `onGutterUtilityClick`. The
rows below come from a harness (`PatchDiff`, `enableLineSelection`, a copy of the `claim.go` hunk), not
from the gx page. Source: `InteractionManager.js` in `@pierre/diffs` 1.6.4.

- **Enable.** `enableGutterUtility: true` is the only switch (`resolveEnableGutterUtilityOption`).
  `onGutterUtilityClick` alone does not render a button. `onGutterUtilityClick` together with
  `renderGutterUtility` throws "Cannot use both".
- **Where it sits.** The button (default `[data-utility-button]`, `1lh` square: 20x20 CSS px in the
  harness) is appended into the number cell of a line. With no selection it follows the mouse hover
  (`handlePointerMove`, `pointerType === "mouse"` only; touch never hovers). With a selection it sits on the
  **bottom** line of the selection and hover elsewhere does not move it (`placeUtilityFromSelection`
  wins over `hoveredLine`). Seen: hover 42 -> button on 42; click 45 then hover 48 -> button stays on 45;
  drag 43 -> 46 -> button on 46.
- **Touch.** A non-mouse `pointerdown` calls `revealUtilityFromGutterPath`: the button appears on the pressed
  number, or on the selection's bottom line if there is a selection. Seen on iPhone 15: tap 42 -> button on
  42; synthetic drag 43 -> 46 -> button on 46.
- **Default button without `onGutterUtilityClick`.** Inert. Tap, mouse click and mouse press-drag on it
  change nothing and fire nothing (the press is excluded from line selection).
- **Default button with `onGutterUtilityClick` (and `enableGutterUtility: true`).** A tap or click fires
  `onGutterUtilityClick` with the **current selection range** (`{start:42,end:42}`; after a 43-46 selection,
  `{start:43,end:46}`). Press on the button and drag to line 48 extends from the selection top to the line
  under the pointer and fires on release with `{start:43,end:48}` (real mouse; synthetic touch). It also
  calls `onLineSelected`.
- **Custom `renderGutterUtility`.** The returned node goes into a light-DOM slot inside the number cell.
  React renders it once. `getHoveredRow()` returns `{lineNumber, side}` of the hovered line, or of the
  selection's bottom line while a selection exists, not the range. A tap on the custom button fires its own
  `onClick` and leaves the selection unchanged. Dragging from it does not extend the range. The button
  needs its own `position: relative; z-index` (the default button has `z-index: 4`): without it the number
  text sits on top, and the tap lands on the number and toggles the line selection. The first harness run
  showed exactly that.
- **Touch action.** `[data-gutter-utility-slot]` and `[data-utility-button]` also set `touch-action: none`.
- **Size.** Number cell on iPhone 15 is 40.6 x 19 CSS px; the default button is 20 x 20. That is small for
  a finger (a measurement, not an iOS guideline claim).

## Library facts from the source (`InteractionManager.js`)

- `handlePointerDown` accepts touch and mouse (mouse only for button 0). `startLineSelectionFromPointerDown`
  needs `enableLineSelection` and a press on a number cell (`requireNumberColumn: true`).
- A press on the single selected line starts `pendingSingleLineUnselect`. Release without moving to
  another line unselects. Moving to another line turns it into a normal range drag.
- `handleDocumentPointerMove` uses `elementFromPoint` coordinates, so a drag follows the finger across
  rows. It calls `preventDefault()`.
- `handleDocumentPointerCancel` clears the session and the proposed selection. It does not fire
  `onLineSelectionEnd` or `onLineSelected`. gx's `onLineSelectionStart` and `onLineSelectionChange`
  already told the cursor about the moves, so the cursor keeps the last head.
- `handlePointerMove` returns for any non-mouse pointer: no hover highlight and no utility follow on touch.
- Shift is read from `event.shiftKey` on `pointerdown`; touch has none, so touch cannot extend a range
  with Shift. A touch range comes only from a drag (or from the gutter utility drag, if enabled).
- Number cells set `cursor: pointer; touch-action: none` only when `data-interactive-line-numbers` is on
  the `pre`, which gx's `enableLineSelection: true` turns on.

## Other things seen

- On the iPhone profile the Diff page shows Files / Diff / Comments tabs. The probe taps the file in the
  Files tab, then the Diff tab. The iPad Pro 11 profile (834px) shows the same flow and unified view.
- `data-cursor` format is `<part>:<side>:<line>` (for example `0:new:42`).
- Library draws a selection on the next animation frame, so the probe waits two frames before reading.

## Probe commands

All commands run from the worktree root unless noted. `PROBE` is a scratch directory.

```sh
PROBE=/path/to/scratch   # any empty directory
WEBUI=$(pwd)/webui
mkdir -p "$PROBE/fx" "$PROBE/probe" "$PROBE/harness"
pnpm install --frozen-lockfile --dir "$WEBUI"
```

Start the fixture (background shell call, one command) and source its env in the same shell as the probes:

```sh
go run ./testutil/gxfixture --web-build --env epic-diff > "$PROBE/fx/env.sh"
```

Probe on the real gx page (save the script below as `$PROBE/probe/probe.cjs`), one call per device:

```sh
source "$PROBE/fx/env.sh" && DEVICE="iPhone 15" WEBUI="$WEBUI" OUT="$PROBE/probe" node "$PROBE/probe/probe.cjs"
source "$PROBE/fx/env.sh" && DEVICE="iPad Pro 11" WEBUI="$WEBUI" OUT="$PROBE/probe" node "$PROBE/probe/probe.cjs"
source "$PROBE/fx/env.sh" && DEVICE=desktop WEBUI="$WEBUI" OUT="$PROBE/probe" node "$PROBE/probe/probe.cjs"
go run ./testutil/gxfixture stop "$GXF_PID"
```

Harness for the gutter utility (save `main.tsx` and `vite.config.mjs` below in `$PROBE/harness`, link
`node_modules`, build, then save `harness/probe.cjs`):

```sh
ln -s "$WEBUI/node_modules" "$PROBE/harness/node_modules"
cd "$WEBUI" && HARNESS="$PROBE/harness" pnpm exec vite build --config "$PROBE/harness/vite.config.mjs"
cd "$PROBE/harness" && DEVICE=desktop VARIANT=default WEBUI="$WEBUI" HARNESS="$PROBE/harness" OUT="$PROBE/probe" node probe.cjs
```

The last line repeats for `DEVICE` in `desktop`, `"iPhone 15"` and `VARIANT` in `default`, `click`, `custom`.
Pipe through `jq -c 'del(.defaultButtonBox)'` for shorter output.

`$PROBE/probe/probe.cjs`:

```js
// Usage: DEVICE="iPhone 15" | "iPad Pro 11" | desktop  node probe.cjs   (env from the fixture's --env output)
const { webkit, devices } = require(process.env.WEBUI + "/node_modules/@playwright/test")

const DEVICE = process.env.DEVICE || "iPhone 15"
const desktop = DEVICE === "desktop"

async function main() {
  const url = process.env.GXF_WEB_URL
  const cookie = process.env.GXF_WEB_COOKIE
  const name = cookie.split("=")[0]
  const value = cookie.split("=").slice(1).join("=")
  const browser = await webkit.launch()
  const ctxOpts = desktop ? { viewport: { width: 1200, height: 900 } } : devices[DEVICE]
  const ctx = await browser.newContext({ ...ctxOpts, ignoreHTTPSErrors: true, serviceWorkers: "block" })
  await ctx.addCookies([{ name, value, url, secure: true }])
  const page = await ctx.newPage()
  await page.addInitScript(() => {
    window.__ev = []
    for (const t of ["pointerdown", "pointerup", "pointercancel", "click", "touchstart", "touchend", "touchcancel"]) {
      document.addEventListener(t, (e) => window.__ev.push(`${t}:${e.pointerType || "-"}`), true)
    }
  })
  await page.goto(url + "#/e/demo:widgets-impl", { waitUntil: "domcontentloaded" })
  await page.getByRole("link", { name: "View diff" }).click()
  await page.getByTestId("diff-header").waitFor()
  await page.getByTestId("tree-file").filter({ hasText: "claim.go" }).click()
  const diffTab = page.getByRole("tab", { name: /^Diff/ })
  if (await diffTab.count()) await diffTab.click()
  const area = page.getByTestId("diff-area")
  await area.waitFor()
  await page.locator("[data-column-number]").first().waitFor()

  const num = (n, type) =>
    page.locator(`[data-column-number="${n}"]${type ? `[data-line-type="${type}"]` : ":not([data-line-type=change-deletion])"}`).first()
  const code = (n, type) =>
    page.locator(`[data-line="${n}"]${type ? `[data-line-type="${type}"]` : ":not([data-line-type=change-deletion])"}`).first()
  const centre = async (loc) => {
    await loc.scrollIntoViewIfNeeded()
    const b = await loc.boundingBox()
    return { x: b.x + b.width / 2, y: b.y + b.height / 2 }
  }
  const state = async (label) => {
    // The library draws the selection on the next animation frame; wait two frames, then read.
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(r, 50)))))
    const s = await page.evaluate(() => {
      const gut = [...document.querySelectorAll("diffs-container")].flatMap((c) =>
        [...c.shadowRoot.querySelectorAll("[data-column-number][data-selected-line]")].map(
          (e) => e.getAttribute("data-column-number") + (e.getAttribute("data-line-type") === "change-deletion" ? "d" : ""),
        ),
      )
      const slot = [...document.querySelectorAll("diffs-container")].flatMap((c) => [...c.shadowRoot.querySelectorAll("[data-gutter-utility-slot]")]).length
      const ev = window.__ev.splice(0)
      return { selectedNumbers: gut.join(","), utilitySlots: slot, events: ev.join(" ") }
    })
    s.cursor = await area.getAttribute("data-cursor")
    s.anchor = await area.getAttribute("data-range-anchor")
    console.log(JSON.stringify({ device: DEVICE, step: label, ...s }))
  }
  const css = await page.evaluate(() => {
    const c = document.querySelector("diffs-container")
    const n = c.shadowRoot.querySelector("[data-column-number]")
    const l = c.shadowRoot.querySelector("[data-line]")
    const cs = (e) => getComputedStyle(e)
    return {
      numberTouchAction: cs(n).touchAction,
      lineTouchAction: cs(l).touchAction,
      numberUserSelect: cs(n).userSelect || cs(n).webkitUserSelect,
      lineUserSelect: cs(l).userSelect || cs(l).webkitUserSelect,
      maxTouchPoints: navigator.maxTouchPoints,
      coarse: matchMedia("(pointer: coarse)").matches,
      hoverHover: matchMedia("(hover: hover)").matches,
      view: document.querySelector("[data-testid=diff-area]").getAttribute("data-view"),
      vw: innerWidth,
    }
  })
  console.log(JSON.stringify({ device: DEVICE, step: "css", ...css }))
  console.log("number cell box", JSON.stringify(await num(42).boundingBox()))
  await state("initial")

  if (!desktop) {
    // Real touch taps (touchscreen.tap dispatches touchstart/touchend).
    let p = await centre(num(42))
    await page.touchscreen.tap(p.x, p.y)
    await state("tap number 42")
    p = await centre(num(42))
    await page.touchscreen.tap(p.x, p.y)
    await state("second tap on 42")
    p = await centre(code(45))
    await page.touchscreen.tap(p.x, p.y)
    await state("tap code text of 45")
    p = await centre(num(45))
    await page.touchscreen.tap(p.x, p.y)
    await state("tap number 45")
    p = await centre(num(47))
    await page.touchscreen.tap(p.x, p.y)
    await state("tap number 47 (another line)")

    // Synthetic touch-type pointer drag: touchscreen has no drag API in Playwright. This runs the library's
    // code path; it does not run the browser's gesture recogniser, so it cannot show pointercancel.
    await page.evaluate(() => window.__ev.splice(0))
    const a = await centre(num(43, "change-addition"))
    const b = await centre(num(46))
    await page.evaluate(
      ({ a, b }) => {
        const c = document.querySelector("diffs-container")
        const start = c.shadowRoot.elementFromPoint(a.x, a.y)
        const mk = (type, pt) =>
          new PointerEvent(type, { pointerId: 7, pointerType: "touch", isPrimary: true, bubbles: true, composed: true, cancelable: true, clientX: pt.x, clientY: pt.y, button: 0 })
        start.dispatchEvent(mk("pointerdown", a))
        const mid = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }
        document.dispatchEvent(mk("pointermove", mid))
        document.dispatchEvent(mk("pointermove", b))
        document.dispatchEvent(mk("pointerup", b))
      },
      { a, b },
    )
    await state("synthetic touch drag 43 -> 46 on number column")
    // Drag that starts on code text (library requires number column to start). Reset to line 40 first.
    p = await centre(num(40))
    await page.touchscreen.tap(p.x, p.y)
    await state("tap number 40 (reset)")
    const c1 = await centre(code(44, "change-addition"))
    const c2 = await centre(code(46))
    await page.evaluate(
      ({ a, b }) => {
        const c = document.querySelector("diffs-container")
        const start = c.shadowRoot.elementFromPoint(a.x, a.y)
        const mk = (type, pt) =>
          new PointerEvent(type, { pointerId: 8, pointerType: "touch", isPrimary: true, bubbles: true, composed: true, cancelable: true, clientX: pt.x, clientY: pt.y, button: 0 })
        start.dispatchEvent(mk("pointerdown", a))
        document.dispatchEvent(mk("pointermove", b))
        document.dispatchEvent(mk("pointerup", b))
      },
      { a: c1, b: c2 },
    )
    await state("synthetic touch drag starting on code text 44 -> 46")
  } else {
    let p = await centre(num(42))
    await page.mouse.move(p.x, p.y)
    await state("hover number 42")
    await page.mouse.click(p.x, p.y)
    await state("click number 42")
    await page.mouse.click(p.x, p.y)
    await state("second click on 42")
    p = await centre(code(45))
    await page.mouse.click(p.x, p.y)
    await state("click code text of 45")
    p = await centre(num(43, "change-addition"))
    let q = await centre(num(46))
    await page.mouse.move(p.x, p.y)
    await page.mouse.down()
    await page.mouse.move((p.x + q.x) / 2, (p.y + q.y) / 2, { steps: 4 })
    await page.mouse.move(q.x, q.y, { steps: 4 })
    await page.mouse.up()
    await state("mouse drag 43 -> 46 on numbers")
    p = await centre(num(47))
    await page.keyboard.down("Shift")
    await page.mouse.click(p.x, p.y)
    await page.keyboard.up("Shift")
    await state("shift+click 47")
    p = await centre(num(48))
    await page.mouse.click(p.x, p.y)
    await state("click 48")
    p = await centre(num(40))
    await page.mouse.click(p.x, p.y)
    await state("click number 40 (reset)")
    p = await centre(code(44, "change-addition"))
    q = await centre(code(46))
    await page.mouse.move(p.x, p.y)
    await page.mouse.down()
    await page.mouse.move(q.x, q.y, { steps: 6 })
    await page.mouse.up()
    await state("mouse drag starting on code text 44 -> 46")
  }
  await page.screenshot({ path: `${process.env.OUT}/${DEVICE.replace(/ /g, "_")}.png` })
  await browser.close()
}
main().catch((e) => {
  console.error(e)
  process.exit(1)
})
```

`$PROBE/harness/main.tsx`:

```tsx
import { PatchDiff } from "@pierre/diffs/react"
import { createRoot } from "react-dom/client"
import { useState } from "react"

// A copy of claim.go's hunk from the epic-diff fixture (new lines 40-49, changes at 43-46).
const PATCH = `diff --git a/internal/queue/claim.go b/internal/queue/claim.go
index 1111111..2222222 100644
--- a/internal/queue/claim.go
+++ b/internal/queue/claim.go
@@ -40,10 +40,12 @@ func Claim() {
 	a := 1
 	b := 2
 	c := 3
-	d := 4
-	e := 5
+	d := 40
+	e := 50
+	f := 60
+	g := 70
 	h := 8
 	i := 9
 	j := 10
`

const variant = new URLSearchParams(location.search).get("v") ?? "default"

function App() {
  const [log, setLog] = useState<string[]>([])
  const push = (s: string) => {
    ;(window as unknown as { __log: string[] }).__log.push(s)
    setLog((l) => [...l, s])
  }
  const base = {
    diffStyle: "unified" as const,
    disableFileHeader: true,
    themeType: "dark" as const,
    enableLineSelection: true,
    onLineSelected: (r: unknown) => push("selected:" + JSON.stringify(r)),
    hunkSeparators: "simple" as const,
  }
  const opts =
    variant === "default"
      ? { ...base, enableGutterUtility: true }
      : variant === "click"
        ? { ...base, enableGutterUtility: true, onGutterUtilityClick: (r: unknown) => push("utility-click:" + JSON.stringify(r)) }
        : base
  const extra =
    variant === "custom"
      ? {
          renderGutterUtility: (get: () => unknown) => (
            <button
              data-testid="custom-utility"
              style={{ width: 20, height: 19, touchAction: "none", position: "relative", zIndex: 4 }}
              onClick={() => push("custom-click:" + JSON.stringify(get()))}
            >
              +
            </button>
          ),
        }
      : {}
  return <PatchDiff patch={PATCH} options={{ ...opts, ...(variant === "custom" ? { enableGutterUtility: true } : {}) }} {...extra} />
}

;(window as unknown as { __log: string[] }).__log = []
createRoot(document.getElementById("root")!).render(<App />)
```

`$PROBE/harness/vite.config.mjs`:

```js
export default {
  root: process.env.HARNESS,
  esbuild: { jsx: "automatic" },
  define: { "process.env.NODE_ENV": JSON.stringify("production") },
  build: {
    outDir: process.env.HARNESS + "/dist",
    emptyOutDir: true,
    lib: { entry: process.env.HARNESS + "/main.tsx", formats: ["iife"], name: "H", fileName: () => "h.js" },
  },
}
```

`$PROBE/harness/probe.cjs`:

```js
// Usage: DEVICE="iPhone 15"|desktop VARIANT=default|click|custom node probe.cjs
const { webkit, devices } = require(process.env.WEBUI + "/node_modules/@playwright/test")
const fs = require("node:fs")

const DEVICE = process.env.DEVICE || "iPhone 15"
const VARIANT = process.env.VARIANT || "default"
const desktop = DEVICE === "desktop"

async function main() {
  const browser = await webkit.launch()
  const ctxOpts = desktop ? { viewport: { width: 1200, height: 900 } } : devices[DEVICE]
  const ctx = await browser.newContext({ ...ctxOpts })
  const page = await ctx.newPage()
  const js = fs.readFileSync(process.env.HARNESS + "/dist/h.js", "utf8")
  await page.route("https://harness.test/**", (route) => {
    const u = route.request().url()
    if (u.includes("h.js")) return route.fulfill({ contentType: "text/javascript", body: js })
    return route.fulfill({
      contentType: "text/html",
      body: `<!doctype html><meta name=viewport content="width=device-width,initial-scale=1"><body style="margin:0;background:#111;color:#ddd"><div id=root></div><script src="/h.js"></script>`,
    })
  })
  await page.addInitScript(() => {
    document.addEventListener(
      "pointerdown",
      (e) => {
        const path = e.composedPath().filter((n) => n instanceof Element).slice(0, 6).map((n) => n.tagName.toLowerCase() + (n.getAttribute("slot") ? "[slot=" + n.getAttribute("slot") + "]" : "") + (n.hasAttribute("data-gutter-utility-slot") ? "[data-gutter-utility-slot]" : "") + (n.hasAttribute("data-column-number") ? "[data-column-number]" : ""))
        window.__log && window.__log.push("pointerdown-path:" + path.join(">"))
      },
      true,
    )
  })
  await page.goto(`https://harness.test/?v=${VARIANT}`)
  await page.locator("[data-column-number]").first().waitFor()

  const num = (n, type) =>
    page.locator(`[data-column-number="${n}"]${type ? `[data-line-type="${type}"]` : ":not([data-line-type=change-deletion])"}`).first()
  const centre = async (loc) => {
    const b = await loc.boundingBox()
    return { x: b.x + b.width / 2, y: b.y + b.height / 2 }
  }
  const state = async (label) => {
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(r, 50)))))
    const s = await page.evaluate(() => {
      const root = document.querySelector("diffs-container").shadowRoot
      const sel = [...root.querySelectorAll("[data-column-number][data-selected-line]")].map(
        (e) => e.getAttribute("data-column-number") + (e.getAttribute("data-line-type") === "change-deletion" ? "d" : ""),
      )
      const slots = [...root.querySelectorAll("[data-gutter-utility-slot]")].map((e) => {
        const p = e.closest("[data-column-number]")
        return p ? p.getAttribute("data-column-number") + (p.getAttribute("data-line-type") === "change-deletion" ? "d" : "") : "detached"
      })
      const btn = root.querySelector("[data-utility-button]")
      const lightBtn = document.querySelector("[data-testid=custom-utility]")
      const log = window.__log.splice(0)
      return {
        selectedNumbers: sel.join(","),
        utilityOnLine: slots.join(","),
        defaultButton: !!btn,
        defaultButtonBox: btn ? JSON.stringify(btn.getBoundingClientRect()) : null,
        customButton: !!lightBtn,
        log,
      }
    })
    console.log(JSON.stringify({ device: DEVICE, variant: VARIANT, step: label, ...s }))
  }
  const btnPoint = async () => {
    const loc = VARIANT === "custom" ? page.getByTestId("custom-utility") : page.locator("[data-utility-button]")
    if (!(await loc.count())) return null
    return centre(loc.first())
  }
  await state("initial")
  if (desktop) {
    let p = await centre(num(42))
    await page.mouse.move(p.x, p.y)
    await state("hover number 42")
    const h = await centre(num(45))
    await page.mouse.move(h.x, h.y)
    await state("hover number 45 (no selection)")
    await page.mouse.click(h.x, h.y)
    await state("click number 45")
    p = await centre(num(48))
    await page.mouse.move(p.x, p.y)
    await state("hover 48 while 45 is selected")
    const a = await centre(num(43, "change-addition"))
    const b = await centre(num(46))
    await page.mouse.move(a.x, a.y)
    await page.mouse.down()
    await page.mouse.move(b.x, b.y, { steps: 5 })
    await page.mouse.up()
    await state("mouse drag 43 -> 46")
    const bp = await btnPoint()
    if (bp) {
      const t = await centre(num(48))
      await page.mouse.move(bp.x, bp.y)
      await page.mouse.down()
      await page.mouse.move(t.x, t.y, { steps: 5 })
      await page.mouse.up()
      await state("mouse: press utility button, drag to 48, release")
      const bp2 = await btnPoint()
      await page.mouse.click(bp2.x, bp2.y)
      await state("mouse: plain click on the utility button")
    }
  } else {
    let p = await centre(num(42))
    await page.touchscreen.tap(p.x, p.y)
    await state("tap number 42")
    let bp = await btnPoint()
    console.log(JSON.stringify({ device: DEVICE, variant: VARIANT, buttonPoint: bp }))
    if (bp) {
      await page.touchscreen.tap(bp.x, bp.y)
      await state("tap on the utility button (42 selected)")
    }
    // Synthetic touch drag 43 -> 46 on the number column.
    const a = await centre(num(43, "change-addition"))
    const b = await centre(num(46))
    await page.evaluate(
      ({ a, b }) => {
        const root = document.querySelector("diffs-container").shadowRoot
        const start = root.elementFromPoint(a.x, a.y)
        const mk = (type, pt) =>
          new PointerEvent(type, { pointerId: 7, pointerType: "touch", isPrimary: true, bubbles: true, composed: true, cancelable: true, clientX: pt.x, clientY: pt.y, button: 0 })
        start.dispatchEvent(mk("pointerdown", a))
        document.dispatchEvent(mk("pointermove", { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }))
        document.dispatchEvent(mk("pointermove", b))
        document.dispatchEvent(mk("pointerup", b))
      },
      { a, b },
    )
    await state("synthetic touch drag 43 -> 46")
    bp = await btnPoint()
    if (bp) {
      await page.touchscreen.tap(bp.x, bp.y)
      await state("tap on the utility button (43-46 selected)")
      // Synthetic touch drag that starts on the utility button and ends on line 48.
      bp = await btnPoint()
      const t = await centre(num(48))
      await page.evaluate(
        ({ a, b }) => {
          const root = document.querySelector("diffs-container").shadowRoot
          const start = root.elementFromPoint(a.x, a.y)
          const mk = (type, pt) =>
            new PointerEvent(type, { pointerId: 9, pointerType: "touch", isPrimary: true, bubbles: true, composed: true, cancelable: true, clientX: pt.x, clientY: pt.y, button: 0 })
          start.dispatchEvent(mk("pointerdown", a))
          document.dispatchEvent(mk("pointermove", b))
          document.dispatchEvent(mk("pointerup", b))
        },
        { a: bp, b: t },
      )
      await state("synthetic touch drag from the utility button to 48")
    }
  }
  await page.screenshot({ path: `${process.env.OUT}/h_${VARIANT}_${DEVICE.replace(/ /g, "_")}.png` })
  await browser.close()
}
main().catch((e) => {
  console.error(e)
  process.exit(1)
})
```
