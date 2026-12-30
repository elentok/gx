# How to edit text on a scaled and fitted slide

Research for `gx:presentations-change-by-hand/01`, code read at `2b948553d`, 2026-12-30.

Marks on each fact: **measured** (probe on an Apple M6 Mac, headless Playwright 1.64.1: Chromium
156.0.8078.4 and WebKit 27.2, React 19.3.1), **read** (source named), **unknown**. Playwright's
WebKit with a phone viewport is not iOS Safari: it has no soft keyboard and no focus zoom. WebKit was
installed, so nothing below was skipped for lack of it.

The repo names no list of supported browsers (searched `webui/README.md`, `docs/text-boxes.md` and the
presentation specs), so this covers Chromium and WebKit.

## Answer

**Recommendation:** swap a plain `<textarea>` in for the drawn text, controlled by React state, showing
the marks as typed. On a phone, use a separate 16px text box outside the slide.

Why the textarea and not `contenteditable` (both placed the caret correctly):

- React 19 works with it as is. No ref-managed DOM, no paste handler, no clean-up of `<br>`, `<div>`
  and non-breaking spaces (measured below). Less code.
- It reads back the same text in both engines.
- It shows the source, so no serializer from styled text to marks is needed.

What it costs:

- While a field is being edited it shows `**bold**` and link URLs, so it can wrap and fit differently
  from the finished slide (follows from the fit measuring what is shown).
- The global rule `textarea { font-size: 16px !important }` on coarse pointers must get an exception
  for the slide field (read: `webui/src/ui/theme.ts`; measured: it forced 16px on the field at 390px).
- The lint guard refuses a raw `<textarea>`: it must go through `TextBox` or get an exemption (read:
  `docs/text-boxes.md`, "Lint guard").

If the Person wants styled text while typing, that is a different, larger job: see "Marks".

## Caret, selection and typing on the scaled canvas

Tested in the real `Slide` (so inside the real `SlideFrame` transform), at 1440px (scale 0.8) and
390px (scale 0.305). Four editors on one list item: `contenteditable="true"`, `plaintext-only`, a
textarea swapped in inside the canvas, and a textarea laid over it in screen pixels.

| Check (measured) | Result for all four, both engines, both widths |
| --- | --- |
| Click or tap before character 12 | caret at 12 |
| Arrow down, mouse drag from 12 to 30 | caret moves a line; 18 characters selected |
| Typing | text goes in at 12 |
| Caret after 208 typed characters with a fit after each | never lost |

- The textarea laid over the slide had the same line count as the slide's own text for all 69 texts
  (9, 25 and 35 on three slides), at both widths, in both engines. Bold and code were not in the
  textarea.
- At 390px a 30px canvas line draws its characters in a box about 12px high (font about 7.5px at
  k 0.82). Editing works, but it is very small. The real page adds padding, so 0.305 is the best case.
- Not tested: dragging selection handles by touch. **Read:** the slide's box has the swipe handlers of
  `useSlideSwipe` (`PresentationPage.tsx`, near line 468): a mostly horizontal touch move of 40px or
  more changes the slide, and `key={index}` remounts it. A selection drag would trigger this unless
  swipe is off while editing.
- **Read:** `isTextTarget` (`webui/src/shell/keys.ts`) already covers textarea and `contenteditable`,
  so the slide keys `h`, `l` and arrows stay out of the way.
- Without a fit, typing past the slide made a clipping box scroll by 20 to 24px to follow the caret
  (measured, `contenteditable`). Keep the fit running while typing.

## Fit while typing

**Cost of one fit** (measured: the real `useSlideFit` run on the real slide's DOM, mean of 100):

| Slide | Words | Sizes tried | Chromium | Chromium, CPU 4x slower | WebKit |
| --- | --- | --- | --- | --- | --- |
| opening | 10 | 2 | 0.08 ms | 0.15 ms | 0.03 ms |
| two bullets (grows to k 1.4) | 28 | 44 | 1.1 ms | 3.5 ms | 4.4 ms |
| full, two columns (k 0.82) | 102 | 13 | 1.2 ms | 3.8 ms | 3.5 ms |
| cards and table (k 0.64) | 68 | 22 | 2.4 ms | 7.3 ms | 8.2 ms |
| far too much (k 0.58) | 230 | 25 | 6.2 ms | 19.8 ms | 20.2 ms |

- So a fit per keystroke is within one 16ms frame on this Mac, except on an overfull slide in WebKit.
- **Read:** `useSlideFit` calls `measure()` twice per run (at once, and again after
  `loadSlideFonts()`). If each keystroke gives the hook a new `slide` object, the cost is two fits.
- **Unknown:** the cost on a real phone. The CPU slow-down is only a stand-in.

**The caret** stays, because a fit only changes CSS variables. **The text does jump** when the size
changes, because lines wrap again (measured, typing about 170 to 210 characters on the full slide):

| Caret move in one keystroke, same line | Chromium 1440 / 390 | WebKit 1440 / 390 |
| --- | --- | --- |
| size unchanged | 17 / 7 px | 17 / 6 px |
| size changed | 71 / 27 px | 122 / 47 px |

The size changed 7 to 10 times in 208 characters (k 0.82 to about 0.65). The edited element's top moved
at most 6px on desktop and 2px at 390px. Options for ticket 05: fit on each key (jumps as above), or
fit after a pause or on leaving the field (no jumps while typing, but the text can overflow meanwhile).

## iOS Safari focus zoom

**Read** from WebKit `main` (commit `717218dfd56d132a020e98f6e99066b0dfaec56e`, 2026-12-30):

- `Source/WebKit/WebProcess/WebPage/ios/WebPageIOS.mm:2466`: the size used is the focused element's
  `fontDescription().usedSize()`. That is the CSS font size (with text zoom and the minimum size,
  `FontDescription.h`). **A CSS transform is not part of it.**
- `Source/WebKit/UIProcess/API/ios/WKWebViewIOS.mm:1906` (`_zoomToFocusRect`): the target page scale
  is `16 / fontSize`, clamped to the viewport's minimum and maximum. A change under 10% is ignored.
- `WKContentViewInteraction.mm`, `_allowScalingToRevealFocusedElement`: it scales only on a small
  screen idiom that is not regular in both directions. So an iPhone, not an iPad.
- The maximum used ignores "always scalable", so `maximum-scale=1` in the viewport would cap it. That
  also limits zoom for other uses; `webui/index.html` sets neither today.

What follows for each way (from that code; not seen on a device):

| Field | CSS font size | Zoom on focus |
| --- | --- | --- |
| in the canvas, font 16px or more | 30px x k and so on | no zoom in |
| in the canvas, small k (table head 22 x 0.58 = 13px, card text 26 x 0.58 = 15px) | under 16 | small zoom in (1.25x), or none under 10% |
| laid over the slide in screen pixels, at 390px | about 7 to 10px | zooms in about 1.6x to 2.3x |
| separate box with the app's 16px rule | 16px | none |

- The same formula can zoom **out**: if the Person has pinched in and then focuses a field with a large
  CSS size, the target is below the current scale.
- For `contenteditable`, the size is that of the editable element itself, not of the text inside it.
- I found no Apple page that states a 16px rule (searched developer.apple.com and webkit.org).
  `docs/text-boxes.md:103` records the behaviour for gx.
- **Only a real iPhone can settle:** whether the shipping iOS matches this `main` code; zoom out after a
  pinch; where the page scrolls when the keyboard opens over a scaled slide; the caret and selection
  handles inside a transform; the word strip and AutoFill on a slide field. An iPad check covers the
  caret and keyboard, not zoom.

## Line breaks, paste and input methods

| (measured) | `contenteditable="true"` | `plaintext-only` | textarea |
| --- | --- | --- | --- |
| Enter, Chromium | `<br>` | `\n` in a text node | `\n` |
| Enter, WebKit | `<br>` | `<br>` (`textContent` loses it) | `\n` |
| Two or trailing spaces | NBSP left in Chromium's HTML; NBSP stays in WebKit | Chromium plain; NBSP stays in WebKit | plain spaces |
| Paste of rich text | keeps `<p>`, `<ul>`, `<a>`, inline styles | Chromium: plain text with `\n`; WebKit: plain text in `<div>`s | plain text |
| Cmd+B (Chromium) | wraps in `<b>` | nothing | nothing |

(In WebKit, Cmd+B changed nothing in either mode; that says nothing about a real Safari menu.)

- So `plaintext-only` still needs a read-back that turns `<br>`, `<div>` and NBSP into `\n` and spaces.
- **Format rules** (read, `presentations/check.go`): `text` and `lead` may not hold a blank line; list
  items, cards and titles may not be empty. The slide draws a single newline as a space, so Enter needs
  its own meaning (finish, or new bullet) in every way. That is ticket 05's choice.
- **Composition, Chromium** (CDP `Input.imeSetComposition`): one composition lasted through a fit in all
  three editors (`ab` + `日本` = `ab日本`). With React-owned children and state saved on input, the text
  came out as `日本にほにHenllo world`. A ref-filled element and a controlled textarea were correct.
- **Composition, WebKit: unknown.** Playwright gives no composition for WebKit.
- **Read:** Safari sent the Enter that ends a composition with `isComposing` false. WebKit bug 165004 is
  closed as a duplicate of 311717, fixed on `main` in April 2026
  (https://bugs.webkit.org/show_bug.cgi?id=165004). Which shipping iOS has the fix is unknown, so a
  handler for Enter should also check `keyCode === 229`.
- **Unknown, real device:** iOS dictation, autocorrect and keyboard paste.

## React 19

Measured with one paragraph that saves its text to state on each `input`, same result in both engines:

| How the element gets its text | Result |
| --- | --- |
| `{text}` or `{inline(text)}` as children | caret jumps to the start on each key (`XY` typed at 2 gave `YHeXllo`) |
| the same, then delete the whole `<strong>` | `NotFoundError` from `removeChild`; React reports an uncaught error |
| set once through a ref, no React children | correct, also across an unrelated re-render |
| `dangerouslySetInnerHTML` with an unchanged string | correct, also across an unrelated re-render |
| controlled `<textarea>` | correct |

- So with `contenteditable` React must own no children of the edited element, and must not feed the
  typed text back into it. **Read:** React says `children` with `contentEditable` "normally do not work
  together"; `suppressContentEditableWarning` only hides the warning
  (https://react.dev/reference/react-dom/components/common).
- With a textarea, React renders the field in place of the text. No special rule.
- In both ways, an Agent's save that replaces `slide` while a field is open needs a rule (ticket 04).
  `key={index}` on `Slide` also means a slide inserted before this one keeps the component and changes
  its content under the field (read, `PresentationPage.tsx`).

## Marks

Marks are drawn in `lead`, `text`, list items, card text and table cells. Titles, card titles,
subtitle, caption and the presentation title draw as written (read, `Slide.tsx`), so they need only a
plain field.

| Way | Shows while editing | To save |
| --- | --- | --- |
| textarea (any placement) | marks as typed | nothing |
| `contenteditable` filled with the source string | marks as typed | the plain-text read-back above |
| `contenteditable` on the drawn text | styled text | a serializer |

A serializer (styled DOM back to marks) takes:

- Walking the DOM: `strong`/`b` to `**`, `code` to backticks, `a` to `[label](url)`, nested as
  `inline()` nests them (measured: bold around code and a link).
- Escaping literal text. `inline()` reads `\` before `` \ ` * [ ] ( ) `` as a literal; the DOM holds
  only the character (measured: `2 \* 3` draws as `2 * 3`), so the serializer must decide which
  characters to escape. Escaping differs from what the Agent wrote unless untouched strings are kept.
- Handling what the browser adds: `<b>`, `<br>`, `<div>`, pasted styles, NBSP, typing at the end of
  bold staying inside it (measured), and no way to add a mark without its own buttons or keys.
- A link drawn with `plainLinks`, or with a non-web address, is a bare `<span>` with no URL (measured).
  The presentation page draws web links live and a save refuses other addresses (read,
  `presentations/links.go`), so this matters only for a hand-edited file or a `plainLinks` view.

## Other ways considered

- **Separate larger text box** (phone): an ordinary `TextBox` outside the slide. The slide redraws and
  fits as a preview, the caret is never in the fitted DOM, 16px means no zoom, and it has no canvas
  issue. It costs the in-place feel, and the Person must see which text the box edits. Cost per key is a
  `Slide` render plus two fits (render time not measured).
- **Textarea laid over the slide in screen pixels:** caret and wrap were fine, but its position and size
  must follow every fit and scroll, and it zooms on an iPhone. No gain over the swap.
- **EditContext API:** present in Chromium, absent in the WebKit build (measured, `"EditContext" in
  window`). MDN marks it limited availability
  (https://developer.mozilla.org/en-US/docs/Web/API/EditContext_API). Not usable.
- **A rich text editor library** (styled text with marks): a new dependency, not probed. CodeMirror, which
  gx already has, was not probed inside the scaled canvas.
- `field-sizing: content` (lets the textarea take the height of its text, so the fit sees it) is
  supported by both probed engines (measured). The first iOS version that has it was not checked.

## Probe commands

From a worktree at `2b948553d`. The four files below go in `webui/probe/` (throwaway, not committed).

```sh
WT=<worktree>
SHOTS=<empty dir for screenshots>
pnpm --dir "$WT/webui" install --frozen-lockfile
# in its own shell, from $WT/webui:
pnpm exec vite --port 5391 --strictPort
# from $WT/webui:
SHOTS="$SHOTS" timeout 500 node probe/run.mjs
timeout 500 node probe/more.mjs
node -e 'const {chromium,webkit}=require("@playwright/test");(async()=>{for(const [n,t] of Object.entries({chromium,webkit})){const b=await t.launch();const p=await b.newPage();console.log(n,await p.evaluate(()=>({editContext:"EditContext" in window,fieldSizing:CSS.supports("field-sizing","content")})));await b.close()}})()'
```

`webui/probe/index.html`:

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
    <div id="harness"></div>
    <script type="module" src="./main.tsx"></script>
  </body>
</html>
```

`webui/probe/main.tsx`:

```tsx
import { ChakraProvider } from "@chakra-ui/react"
import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { flushSync } from "react-dom"
import { createRoot } from "react-dom/client"
import { inline } from "../src/presentations/inline"
import { Slide } from "../src/presentations/Slide"
import { useSlideFit } from "../src/presentations/useSlideFit"
import "../src/ui/fonts.css"
import { system } from "../src/ui/theme"

const item = (i: number) => `Point ${i}: an **agent** reads the \`ticket\` and writes the code for it`
const list = (n: number) => ({
  id: "l",
  type: "list",
  items: Array.from({ length: n }, (_, i) => item(i + 1)),
})
const lead = { id: "x", type: "text", lead: "A lead line that says what this is", text: "Body text with a [link](https://example.com) and some more words to wrap onto two lines at least." }
const table = {
  id: "t",
  type: "table",
  head: ["Name", "What it does", "When"],
  rows: Array.from({ length: 5 }, (_, i) => [`Row ${i}`, "Reads the **file** and checks it", "Daily"]),
}
const cards = {
  id: "c",
  type: "cards",
  cards: [1, 2, 3].map((i) => ({ title: `Card ${i}`, text: "Some words about this card and what is in it." })),
}
const slides: Record<string, unknown> = {
  sparse: { id: "s", layout: "content", title: "Sparse slide", columns: [[list(2)]] },
  full: { id: "s", layout: "content", title: "A full slide with two columns", columns: [[list(6)], [lead]] },
  table: { id: "s", layout: "content", title: "Cards and a table", columns: [[cards, table]] },
  over: { id: "s", layout: "content", title: "Far too much on one slide", columns: [[list(14)], [lead, table]] },
  opening: { id: "s", layout: "opening", title: "gx: Agentic software factory", subtitle: "A subtitle that says more about it" },
}
const params = new URLSearchParams(location.search)
const slide = slides[params.get("slide") ?? "full"] as never
const w = window as never as Record<string, unknown>

// Runs the real fit hook on the DOM of the real slide.
function Fit({ el }: { el: HTMLElement }) {
  const root = useRef(el)
  const grid = useRef(el.children[1] as HTMLElement)
  const redraw = useSlideFit(root, slide, el.tagName === "DIV" && el.querySelector("h2") ? grid : undefined)
  useEffect(() => {
    w.fit = () => flushSync(redraw)
  }, [redraw])
  return null
}

// --- React 19 cases: one paragraph with marks, saved to state on each input. ---
const source = "Hello **bold** and `code` world"
let bump: () => void = () => {}
function Case({ kind }: { kind: string }) {
  const [text, setText] = useState(kind.startsWith("plain") ? "Hello world" : source)
  const [n, setN] = useState(0)
  bump = () => flushSync(() => setN((v) => v + 1))
  const ref = useRef<HTMLParagraphElement>(null)
  const initial = useRef(text)
  w.state = text
  useLayoutEffect(() => {
    if (kind === "plain-ref" && ref.current) ref.current.textContent = initial.current
  }, [kind])
  const common = {
    id: "ed",
    contentEditable: true,
    suppressContentEditableWarning: true,
    onInput: (e: React.FormEvent<HTMLElement>) => setText(e.currentTarget.textContent ?? ""),
    "data-n": n,
  }
  if (kind === "plain-children") return <p {...common}>{text}</p>
  if (kind === "marks-children") return <p {...common}>{inline(text, false)}</p>
  if (kind === "plain-html") return <p {...common} dangerouslySetInnerHTML={{ __html: initial.current }} />
  if (kind === "plain-ref") return <p {...common} ref={ref} />
  return <textarea id="ed" value={text} onChange={(e) => setText(e.target.value)} />
}

w.inlineHtml = (s: string, plain: boolean) => {
  const d = document.createElement("div")
  flushSync(() => createRoot(d).render(<ChakraProvider value={system}>{inline(s, plain)}</ChakraProvider>))
  return d
}
const reactCase = params.get("react")
const errors: string[] = []
w.errors = errors
w.bump = () => bump()
createRoot(document.getElementById("root")!, {
  onUncaughtError: (e) => errors.push(String(e)),
}).render(
  <ChakraProvider value={system}>
    {reactCase ? (
      <Case kind={reactCase} />
    ) : (
      <div id="box" style={{ width: "min(100vw, 1024px)" }}>
        <Slide slide={slide} presentationTitle="Probe" number={1} total={1} imageUrl={(s) => s} />
      </div>
    )}
  </ChakraProvider>,
)

if (!reactCase) {
  document.fonts.ready.then(() =>
    setTimeout(() => {
      const el = document.querySelector("#box h1, #box h2")!.parentElement!
      createRoot(document.getElementById("harness")!).render(<Fit el={el} />)
    }, 300),
  )
}
```

`webui/probe/run.mjs`:

```js
import { chromium, devices, webkit } from "@playwright/test"

const base = "http://127.0.0.1:5391/probe/index.html"
const engines = { chromium, webkit }
const phone = { viewport: { width: 390, height: 844 }, deviceScaleFactor: 3, isMobile: true, hasTouch: true, userAgent: devices["iPhone 13"].userAgent }
const desktop = { viewport: { width: 1440, height: 900 } }
const only = process.argv[2] ?? "fit,caret,typing,keys,paste,ime,react"
const out = (...a) => console.log(a.map((x) => (typeof x === "string" ? x : JSON.stringify(x))).join(" "))

async function open(browser, device, query = "slide=full") {
  const context = await browser.newContext(device)
  const page = await context.newPage()
  const logs = []
  page.on("pageerror", (e) => logs.push(e.message))
  await page.goto(`${base}?${query}`)
  if (!query.startsWith("react")) await page.waitForFunction(() => window.fit)
  else await page.waitForSelector("#ed")
  await page.evaluate(helpers)
  return { context, page, logs }
}

// Page helpers: character rectangles, the caret, and the editors under test.
const helpers = `
window.at = (el, i) => {
  const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
  for (let n = w.nextNode(); n; n = w.nextNode()) { if (i <= n.length) return [n, i]; i -= n.length }
  return [el, el.childNodes.length]
}
window.charRect = (el, i) => { const r = document.createRange(); const [n, o] = at(el, i); r.setStart(n, o); r.setEnd(n, o + 1); const b = r.getBoundingClientRect(); return { x: b.x, y: b.y, w: b.width, h: b.height } }
window.caret = (el) => {
  if (el.tagName === "TEXTAREA") return { offset: el.selectionStart }
  const s = getSelection(); if (!s.rangeCount || !el.contains(s.focusNode)) return null
  const r = document.createRange(); r.selectNodeContents(el); r.setEnd(s.focusNode, s.focusOffset)
  const c = s.getRangeAt(0).getClientRects()[0]
  return { offset: r.toString().length, x: c && c.x, y: c && c.y, h: c && c.height }
}
window.scale = () => { const c = document.querySelector("#box h2").parentElement.parentElement; return new DOMMatrix(getComputedStyle(c).transform).a }
window.make = (kind) => {
  const span = document.querySelectorAll("#box li > span")[2]
  if (kind === "true" || kind === "plaintext-only") { span.id = "ed"; span.textContent = span.textContent; span.setAttribute("contenteditable", kind); return }
  const cs = getComputedStyle(span)
  const rect = span.getBoundingClientRect()
  const t = document.createElement("textarea")
  t.id = "ed"; t.value = span.textContent; t.rows = 1
  const k = kind === "overlay" ? scale() : 1
  Object.assign(t.style, { fontFamily: cs.fontFamily, fontWeight: cs.fontWeight, lineHeight: parseFloat(cs.lineHeight) * k + "px", letterSpacing: cs.letterSpacing, color: cs.color, background: "transparent", border: "0", padding: "0", margin: "0", resize: "none", overflow: "hidden", display: "block", boxSizing: "border-box", overflowWrap: "anywhere", fieldSizing: "content", width: (kind === "overlay" ? rect.width : span.offsetWidth) + "px" })
  window.ruleSize = () => { t.style.removeProperty("font-size"); return getComputedStyle(t).fontSize }
  t.dataset.want = kind === "overlay" ? parseFloat(cs.fontSize) * k + "px" : "calc(30px * var(--k, 1))"
  if (kind === "overlay") { Object.assign(t.style, { position: "fixed", left: rect.x + "px", top: rect.y + "px", zIndex: 9 }); span.style.visibility = "hidden"; document.body.append(t) }
  else span.replaceWith(t)
}
`

for (const [engine, type] of Object.entries(engines)) {
  const browser = await type.launch()
  out(`\n##### ${engine} ${browser.version()}`)

  if (only.includes("fit")) {
    for (const slide of ["sparse", "full", "table", "over", "opening"]) {
      const { context, page, logs } = await open(browser, desktop, `slide=${slide}`)
      const run = () =>
        page.evaluate(() => {
          const root = document.querySelector("#box h1, #box h2").parentElement
          let tries = 0
          const set = root.style.setProperty.bind(root.style)
          root.style.setProperty = (...a) => (tries++, set(...a))
          window.fit()
          const once = tries
          const t0 = performance.now()
          for (let i = 0; i < 100; i++) window.fit()
          const ms = (performance.now() - t0) / 100
          return { ms: +ms.toFixed(2), sizesTried: once, t: root.style.getPropertyValue("--t"), k: root.style.getPropertyValue("--k"), words: root.textContent.split(/\s+/).length, elements: root.querySelectorAll("*").length }
        })
      out("fit", slide, await run())
      if (engine === "chromium") {
        const cdp = await context.newCDPSession(page)
        await cdp.send("Emulation.setCPUThrottlingRate", { rate: 4 })
        out("fit 4x-throttle", slide, (await run()).ms)
      }
      if (logs.length) out("errors", logs)
      await context.close()
    }
  }

  for (const [name, device] of [["desktop", desktop], ["phone390", phone]]) {
    for (const kind of ["true", "plaintext-only", "swap", "overlay"]) {
      if (only.includes("caret")) {
        const { context, page, logs } = await open(browser, device)
        // Character boxes of the styled text, taken as plain text before any editor exists.
        const chars = await page.evaluate(() => {
          const span = document.querySelectorAll("#box li > span")[2]
          span.textContent = span.textContent
          return { a: charRect(span, 12), b: charRect(span, 30), scale: scale() }
        })
        await page.evaluate((k) => window.make(k), kind)
        let rule
        if (kind === "swap" || kind === "overlay") {
          rule = await page.evaluate(() => window.ruleSize())
          await page.evaluate(() => { const t = document.querySelector("#ed"); t.style.setProperty("font-size", t.dataset.want, "important") })
        }
        const p = [chars.a.x + 0.5, chars.a.y + chars.a.h / 2]
        if (name === "phone390") await page.touchscreen.tap(...p)
        else await page.mouse.click(...p)
        const clicked = await page.evaluate(() => ({ focused: document.activeElement.id === "ed", ...caret(document.querySelector("#ed")) }))
        await page.keyboard.press("ArrowDown")
        const down = await page.evaluate(() => caret(document.querySelector("#ed"))?.offset)
        await page.mouse.move(...p)
        await page.mouse.down()
        await page.mouse.move(chars.b.x + 0.5, chars.b.y + chars.b.h / 2, { steps: 8 })
        await page.mouse.up()
        const dragged = await page.evaluate(() => { const e = document.querySelector("#ed"); return e.tagName === "TEXTAREA" ? [e.selectionStart, e.selectionEnd] : getSelection().toString().length })
        await page.mouse.click(...p)
        await page.keyboard.type("XYZ")
        const typed = await page.evaluate(() => { const e = document.querySelector("#ed"); const v = e.value ?? e.textContent; return { at: v.indexOf("XYZ"), height: Math.round(e.getBoundingClientRect().height * 10) / 10 } })
        const scrolled = await page.evaluate(() => [...document.querySelectorAll("#box, #box *")].filter((e) => e.scrollTop || e.scrollLeft).length)
        if (name === "phone390" && engine === "webkit") await page.screenshot({ path: `${process.env.SHOTS}/${kind}.png`, clip: { x: 0, y: 0, width: 390, height: 230 } })
        out("caret", name, kind, { scale: +chars.scale.toFixed(3), charPx: +chars.a.h.toFixed(1), ruleFontSize: rule, clickedFor12: clicked, downTo: down, drag12to30: dragged, typedAt: typed.at, boxHeight: typed.height, scrolled })
        if (logs.length) out("errors", logs)
        await context.close()
      }

      if (only.includes("typing") && kind !== "overlay") {
        const { context, page } = await open(browser, device)
        await page.evaluate((k) => window.make(k), kind)
        await page.evaluate(() => {
          const e = document.querySelector("#ed")
          if (e.tagName === "TEXTAREA") e.style.setProperty("font-size", e.dataset.want, "important")
          e.focus()
          if (e.tagName === "TEXTAREA") e.setSelectionRange(e.value.length, e.value.length)
          else getSelection().setPosition(e.firstChild, e.firstChild.length)
        })
        const stats = { typed: 0, caretLost: 0, sizeChanges: 0, maxTopJumpPx: 0, kFrom: null, kTo: null, maxScrolled: 0 }
        const read = () =>
          page.evaluate(() => {
            const e = document.querySelector("#ed")
            const root = document.querySelector("#box h2").parentElement
            return { c: document.activeElement === e ? caret(e)?.offset : -1, len: (e.value ?? e.textContent).length, k: +root.style.getPropertyValue("--k"), top: e.getBoundingClientRect().y, scrolled: [...document.querySelectorAll("#box, #box *")].reduce((m, x) => Math.max(m, x.scrollTop), 0) }
          })
        let prev = await read()
        stats.kFrom = prev.k
        for (const ch of " and then it goes on with many more words so that the column has to overflow and shrink, which takes quite a lot of text to reach on this slide, so here is even more of it to be sure that it does happen twice") {
          await page.keyboard.type(ch)
          await page.evaluate(() => window.fit())
          const now = await read()
          stats.typed++
          if (now.c !== now.len) stats.caretLost++
          if (now.k !== prev.k) {
            stats.sizeChanges++
            stats.maxTopJumpPx = Math.max(stats.maxTopJumpPx, +Math.abs(now.top - prev.top).toFixed(1))
          }
          stats.maxScrolled = Math.max(stats.maxScrolled, now.scrolled)
          prev = now
        }
        stats.kTo = prev.k
        out("typing+fit", name, kind, stats)
        await context.close()
      }
    }
  }

  if (only.includes("keys")) {
    for (const kind of ["true", "plaintext-only"]) {
      const { context, page } = await open(browser, desktop)
      const reset = (caretAt) =>
        page.evaluate(([k, caretAt]) => {
          const e = document.querySelector("#ed") ?? document.querySelectorAll("#box li > span")[2]
          e.id = "ed"
          e.innerHTML = "ab <strong>cd</strong> ef"
          e.setAttribute("contenteditable", k)
          e.focus()
          if (caretAt === "all") getSelection().selectAllChildren(e)
          else getSelection().setPosition(...at(e, caretAt))
        }, [kind, caretAt])
      const html = () => page.evaluate(() => document.querySelector("#ed").innerHTML.replace(/ (class|style)="[^"]*"/g, ""))
      const steps = [["Enter", 2, ["Enter"]], ["Shift+Enter", 2, ["Shift+Enter"]], ["Enter at end", 8, ["Enter", "z"]], ["type after bold", 5, ["z"]], ["Backspace at start", 0, ["Backspace"]], ["select all, type", "all", ["z"]], ["Meta+B", "all", ["Meta+b"]]]
      for (const [label, caretAt, keys] of steps) {
        await reset(caretAt)
        for (const key of keys) await page.keyboard.press(key)
        out("keys", kind, label, await html())
      }
      await context.close()
    }
  }

  if (only.includes("paste")) {
    for (const kind of ["true", "plaintext-only", "swap"]) {
      const { context, page } = await open(browser, desktop)
      await page.evaluate(() => {
        const s = document.createElement("div")
        s.id = "src"
        s.setAttribute("contenteditable", "true")
        s.style.cssText = "position:fixed;left:0;bottom:0"
        s.innerHTML = '<p><b>Bold</b> and <a href="https://example.com">a link</a></p><ul><li>one</li><li><i>two</i></li></ul>'
        document.body.append(s)
        s.focus()
        getSelection().selectAllChildren(s)
      })
      await page.keyboard.press("Meta+c")
      await page.evaluate((k) => window.make(k), kind)
      await page.evaluate(() => {
        const e = document.querySelector("#ed")
        window.types = []
        e.addEventListener("paste", (ev) => window.types.push(...ev.clipboardData.types))
        if (e.tagName === "TEXTAREA") { e.focus(); e.select() } else { e.focus(); getSelection().selectAllChildren(e) }
      })
      await page.keyboard.press("Meta+v")
      out("paste", kind, await page.evaluate(() => { const e = document.querySelector("#ed"); return { types: window.types, got: e.value ?? e.innerHTML } }))
      await context.close()
    }
  }

  if (only.includes("ime") && engine === "chromium") {
    for (const kind of ["true", "plaintext-only", "swap"]) {
      const { context, page } = await open(browser, desktop)
      await page.evaluate((k) => window.make(k), kind)
      await page.evaluate(() => {
        const e = document.querySelector("#ed")
        if (e.tagName === "TEXTAREA") { e.value = "ab"; e.focus(); e.setSelectionRange(2, 2) } else { e.textContent = "ab"; e.focus(); getSelection().setPosition(e.firstChild, 2) }
        window.events = []
        for (const t of ["compositionstart", "compositionend"]) e.addEventListener(t, (ev) => window.events.push(t + ":" + ev.data))
      })
      const cdp = await context.newCDPSession(page)
      const compose = (text) => cdp.send("Input.imeSetComposition", { text, selectionStart: text.length, selectionEnd: text.length })
      await compose("n")
      await compose("に")
      await page.evaluate(() => { const r = document.querySelector("#box h2").parentElement; r.style.setProperty("--k", "0.8"); window.fit() })
      await compose("にほ")
      await cdp.send("Input.insertText", { text: "日本" })
      out("ime", kind, await page.evaluate(() => ({ events: window.events, got: document.querySelector("#ed").value ?? document.querySelector("#ed").textContent, caret: caret(document.querySelector("#ed")).offset })))
      await context.close()
    }
  }

  if (only.includes("react")) {
    for (const kind of ["plain-children", "marks-children", "plain-html", "plain-ref", "textarea"]) {
      const { context, page, logs } = await open(browser, desktop, `react=${kind}`)
      const get = () => page.evaluate(() => { const e = document.querySelector("#ed"); return e ? { dom: e.value ?? e.textContent, state: window.state, caret: caret(e)?.offset, errors: window.errors.length } : { gone: true, errors: window.errors } })
      const place = (i) => page.evaluate((i) => { const e = document.querySelector("#ed"); e.focus(); if (e.tagName === "TEXTAREA") e.setSelectionRange(i, i); else getSelection().setPosition(...at(e, i)) }, i)
      await place(2)
      await page.keyboard.type("XY")
      out("react", kind, "type XY at 2", await get())
      await page.evaluate(() => window.bump())
      out("react", kind, "unrelated re-render", await get())
      await page.evaluate(() => { const e = document.querySelector("#ed"); if (!e) return; e.focus(); if (e.tagName === "TEXTAREA") e.select(); else getSelection().selectAllChildren(e) })
      await page.keyboard.type("new")
      out("react", kind, "select all, type", await get())
      if (logs.length) out("errors", logs.slice(0, 2))
      await context.close()
    }
  }
  await browser.close()
}
```

`webui/probe/more.mjs`:

```js
import { readFileSync } from "node:fs"
import { chromium, devices, webkit } from "@playwright/test"

const base = "http://127.0.0.1:5391/probe/index.html"
const phone = { viewport: { width: 390, height: 844 }, deviceScaleFactor: 3, isMobile: true, hasTouch: true, userAgent: devices["iPhone 13"].userAgent }
const desktop = { viewport: { width: 1440, height: 900 } }
const out = (...a) => console.log(a.map((x) => (typeof x === "string" ? x : JSON.stringify(x))).join(" "))
// The page helpers of run.mjs.
const helpers = readFileSync(new URL("run.mjs", import.meta.url), "utf8").match(/const helpers = `([\s\S]*?)\n`/)[1]

for (const [engine, type] of Object.entries({ chromium, webkit })) {
  const browser = await type.launch()
  out(`\n##### ${engine}`)
  const open = async (device, query = "slide=full") => {
    const context = await browser.newContext(device)
    const page = await context.newPage()
    const logs = []
    page.on("pageerror", (e) => logs.push(e.message))
    await page.goto(`${base}?${query}`)
    if (!query.startsWith("react")) await page.waitForFunction(() => window.fit)
    else await page.waitForSelector("#ed")
    await page.evaluate(helpers)
    return { context, page, logs }
  }
  const endOfItem = (page, kind) =>
    page.evaluate((k) => {
      make(k)
      const e = document.querySelector("#ed")
      e.focus()
      getSelection().setPosition(e.firstChild, e.firstChild.length)
    }, kind)

  // How far the caret moves in one keystroke, with and without a size change.
  for (const [name, device] of [["desktop", desktop], ["phone390", phone]]) {
    const { context, page } = await open(device)
    await endOfItem(page, "plaintext-only")
    const read = () => page.evaluate(() => ({ ...caret(document.querySelector("#ed")), k: document.querySelector("#box h2").parentElement.style.getPropertyValue("--k") }))
    let prev = await read()
    const max = { atSizeChange: { dx: 0, dy: 0 }, sameSize: { dx: 0, dy: 0 } }
    for (const ch of " and then it goes on with many more words so that the column has to overflow and shrink, which takes quite a lot of text to reach on this slide, so here is even more of it") {
      await page.keyboard.type(ch)
      await page.evaluate(() => fit())
      const now = await read()
      const m = now.k === prev.k ? max.sameSize : max.atSizeChange
      // A wrap to the next line is normal typing; count the vertical move and the small side moves.
      m.dy = Math.max(m.dy, +Math.abs(now.y - prev.y).toFixed(1))
      if (Math.abs(now.y - prev.y) < now.h / 2) m.dx = Math.max(m.dx, +Math.abs(now.x - prev.x).toFixed(1))
      prev = now
    }
    out("caret move px", name, max)
    await context.close()
  }

  // Typing past the slide with no fit: do the clipping boxes scroll to the caret?
  for (const kind of ["plaintext-only", "true"]) {
    const { context, page } = await open(desktop, "slide=over")
    await page.evaluate((k) => {
      const e = [...document.querySelectorAll("#box li > span")].at(-1)
      e.id = "ed"
      e.textContent = e.textContent
      e.setAttribute("contenteditable", k)
      e.focus()
      getSelection().setPosition(e.firstChild, e.firstChild.length)
    }, kind)
    await page.keyboard.type(" more words ".repeat(30))
    out("no fit, overflow", kind, await page.evaluate(() => [...document.querySelectorAll("#box, #box *")].filter((e) => e.scrollTop || e.scrollLeft).map((e) => ({ tag: e.tagName, top: e.scrollTop, left: e.scrollLeft }))))
    await context.close()
  }

  // Spaces, line breaks and what each way reads back.
  for (const kind of ["true", "plaintext-only", "swap"]) {
    const { context, page } = await open(desktop)
    await page.evaluate((k) => {
      make(k)
      const e = document.querySelector("#ed")
      e.focus()
      if (e.tagName === "TEXTAREA") e.select()
      else getSelection().selectAllChildren(e)
    }, kind)
    await page.keyboard.type("a  b ")
    const spaces = await page.evaluate(() => { const e = document.querySelector("#ed"); return JSON.stringify(e.value ?? e.textContent).replaceAll("\u00a0", "<NBSP>") })
    await page.keyboard.type("c")
    await page.keyboard.press("Enter")
    await page.keyboard.type("d")
    out("spaces and Enter", kind, spaces, await page.evaluate(() => { const e = document.querySelector("#ed"); return { html: e.tagName === "TEXTAREA" ? undefined : e.innerHTML, textContent: e.textContent, innerText: e.value ?? e.innerText } }))
    await context.close()
  }

  // Line breaks of a textarea laid over the slide in screen pixels, against the slide's own.
  for (const [name, device] of [["desktop", desktop], ["phone390", phone]]) {
    for (const slide of ["full", "table", "over"]) {
      const { context, page } = await open(device, `slide=${slide}`)
      out("overlay wrap", name, slide, await page.evaluate(() => {
        const s = scale()
        const els = [...document.querySelectorAll("#box h2, #box h3, #box li > span, #box p, #box td, #box th")]
        let differ = 0
        for (const el of els) {
          const cs = getComputedStyle(el)
          const lh = parseFloat(cs.lineHeight)
          const r = document.createRange()
          r.selectNodeContents(el)
          const lines = new Set([...r.getClientRects()].map((b) => Math.round((b.y - el.getBoundingClientRect().y) / (lh * s)))).size
          // A textarea holds no bold or code, so compare the same words in one style.
          const t = document.createElement("textarea")
          t.value = el.textContent
          t.rows = 1
          const content = el.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight)
          t.style.cssText = `position:fixed;left:0;top:0;border:0;padding:0;margin:0;resize:none;overflow:hidden;overflow-wrap:anywhere;font-family:${cs.fontFamily};font-weight:${cs.fontWeight};letter-spacing:${cs.letterSpacing};line-height:${lh * s}px;width:${content * s}px`
          t.style.setProperty("font-size", `${parseFloat(cs.fontSize) * s}px`, "important")
          document.body.append(t)
          if (Math.round(t.scrollHeight / (lh * s)) !== lines) differ++
          t.remove()
        }
        return { scale: +s.toFixed(3), texts: els.length, differentLineCount: differ }
      }))
      await context.close()
    }
  }

  // React: delete a whole marked element from children React owns, then save the state.
  for (const how of ["select strong node, Backspace", "select strong node, type"]) {
    const { context, page, logs } = await open(desktop, "react=marks-children")
    await page.evaluate(() => { const e = document.querySelector("#ed"); e.focus(); getSelection().selectAllChildren(e.querySelector("strong")) })
    await page.keyboard.press(how.endsWith("type") ? "q" : "Backspace")
    out("react marks", how, await page.evaluate(() => ({ dom: document.querySelector("#ed")?.textContent, html: document.querySelector("#ed")?.innerHTML.replace(/ (class|style)="[^"]*"/g, ""), state: window.state, errors: window.errors })), logs)
    await context.close()
  }

  if (engine === "chromium") {
    for (const kind of ["plain-children", "plain-ref", "textarea"]) {
      const { context, page } = await open(desktop, `react=${kind}`)
      await page.evaluate(() => { const e = document.querySelector("#ed"); e.focus(); if (e.tagName === "TEXTAREA") e.setSelectionRange(2, 2); else getSelection().setPosition(e.firstChild, 2) })
      const cdp = await context.newCDPSession(page)
      const compose = (text) => cdp.send("Input.imeSetComposition", { text, selectionStart: text.length, selectionEnd: text.length })
      await compose("n")
      await compose("に")
      await compose("にほ")
      await cdp.send("Input.insertText", { text: "日本" })
      out("react ime", kind, await page.evaluate(() => (document.querySelector("#ed").value ?? document.querySelector("#ed").textContent)))
      await context.close()
    }
  }

  // What inline() keeps in the DOM.
  const { context, page } = await open(desktop)
  for (const [s, plain] of [["[write](mailto:a@example.com)", false], ["[site](https://example.com)", true], ["2 \\* 3", false], ["a ** b", false], ["**a `b` [c](https://d.example)**", false]]) {
    out("inline", JSON.stringify(s), plain ? "plainLinks" : "", await page.evaluate(([s, p]) => inlineHtml(s, p).innerHTML.replace(/ (class|style|target|rel)="[^"]*"/g, ""), [s, plain]))
  }
  await context.close()
  await browser.close()
}
```

The WebKit source was read from a download of `main`:

```sh
B=https://raw.githubusercontent.com/WebKit/WebKit/main/Source
curl -sSfLO $B/WebKit/UIProcess/ios/WKContentViewInteraction.mm
curl -sSfLO $B/WebKit/UIProcess/API/ios/WKWebViewIOS.mm
curl -sSfLO $B/WebKit/WebProcess/WebPage/ios/WebPageIOS.mm
curl -s $B/WebCore/platform/graphics/FontDescription.h | rg -n "usedSize" -
```
