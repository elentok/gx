# Slide rendering: a library or gx's own components

Research for `gx:presentations-create-and-view/01`, 2026-12-24.

## Recommendation

Draw the slides with **gx's own React components on a fixed-size canvas** (for example 1280×720), styled with the app's Chakra theme tokens. Add no slide library. Use Pele for diagrams.

Reasons:

- The library part gx needs is small: one scale factor, one key handler, one full-screen toggle. The seven components and their look are gx's work with any choice.
- Spectacle costs about 426 KB gzip, takes over keys and the URL, and two of its problems cannot be turned off through its public props (see [Spectacle](#spectacle)).
- reveal.js is the only library here worth a second look. It is small and has `h`/`l` keys built in. But it owns the slide DOM and brings its own stylesheet, so gx would fight it for a few dozen lines of saved code.
- A later one-file export stays simple: React, the theme, the slide components and the JSON.

Keep the slide components free of the router, the stores and the server: JSON in, DOM out. Then the export can bundle them, and a library could still go under them if the Animations Milestone needs one.

## Spectacle

Source read at commit `0a3305c` of [FormidableLabs/spectacle](https://github.com/FormidableLabs/spectacle). Paths are under `packages/spectacle/src/`.

**Release and licence**

- 10.2.4, released 2026-10-27. MIT. The repo is not archived; last commit on the default branch 2026-11-23. (npm registry, `git log`, `gh api repos/FormidableLabs/spectacle`)

**React 19**

- `peerDependencies` say `react >=18.0.0` (`packages/spectacle/package.json`). Its own development uses React 18.3.1.
- 10.2.2 fixed a React 19 break, `defaultProps` (`CHANGELOG.md`, PR #1351).
- Probe: a three-slide deck rendered with React 19.3.1 with no console error or warning at load (dev build, no StrictMode; gx uses StrictMode, so that is not tested).
- But three of its dependencies do not list React 19 as a peer: `react-spring@9.7.5`, `use-resize-observer@9.1.0` (`16.8.0 - 18`) and, through `kbar`, `react-virtual@2.10.4`. `pnpm peers check` fails.
- The install also pulled in `react-native`, through the `react-spring` umbrella package (`pnpm why react-native`).

**Embedding in one route of a bigger app**

- It can sit in a sized box. The default backdrop is `position: fixed; 100vw × 100vh` (`components/deck/deck.tsx:135-141`), and `theme.backdropStyle` overrides it. In the probe a 640×480 box held a 640×360 slide, centred.
- URL: it writes `?slideIndex=&stepIndex=` with its own `history` object and pushes one entry per slide (`hooks/use-location-sync.ts:58-121`). Probe: after Right, the address bar changed but React Router still reported the old location.
- A bad value such as `?slideIndex=abc` throws (`location-map-fns/query-string.ts:28-31`). In the probe, with no error boundary, the whole app went blank.
- Keys: `left` and `right` only, bound globally with Mousetrap (`components/deck/deck.tsx:257-265`). No `h`/`l`. Probe: Right inside a text input did nothing to the deck.
- It always wraps the deck in a `kbar` command bar (`components/deck/index.tsx:60-67`). That takes Cmd/Ctrl+K, which gx's jump palette uses (`webui/src/shell/JumpPalette.tsx:329`). Probe: Cmd+K showed Spectacle's "Presenter Mode" list. It is gone after the deck unmounts.
- Cmd/Ctrl+Shift+P, O, R and E switch modes and reload the page by setting `window.location.search` (`components/deck/index.tsx:46-58`, `hooks/use-modes.ts:36-48`). Probe: Cmd+Shift+O put `overviewMode=true` in the URL.
- `disableInteractivity` turns off the arrows and the URL sync, but it is an internal prop (`components/deck/deck.tsx:558-566`), and it does not remove the command bar or the mode shortcuts.
- It also joins a `BroadcastChannel` named `spectacle_presenter_bus`, shared by every tab of the origin (`components/deck/default-deck.tsx:27-42`).

**Styling and size**

- Styling is `styled-components` 5 plus `styled-system`, a second styling system beside Chakra and Emotion.
- Minified and gzipped, without React and ReactDOM: `Deck` + `Slide` alone is 1,354 KB min, **426 KB gzip**. All of Spectacle is 428 KB gzip, so it does not tree-shake.

**JSON input and what it adds**

- JSON works: map an array to `<Slide>` elements. The probe did this. Spectacle does not care where the data comes from.
- Its theme has its own colours, fonts and sizes (`theme/default-theme.ts`), and each slide defaults to a `tertiary` background (`components/slide/slide.tsx:97`). gx would override all of it and write its own components.
- Beyond scaling, switching and full screen it gives: transitions, step animations (`Appear`, `Stepper`), overview, presenter mode with notes, print and PDF mode, swipe, a progress bar, Markdown and code panes, and `FitText` (`index.ts`). The first version needs none of these. Swipe is the one a phone user may miss.

## Other libraries

**reveal.js 6.0.2 with `@revealjs/react` 0.2.2** (both MIT; source read at tag `6.0.2`; not run in a browser)

- The official React wrapper takes `<Deck>` and `<Slide>` children, so JSON maps onto it (`@revealjs/react` README). Peers are `react >=18`.
- Size: 46 KB gzip of JavaScript plus 11 KB gzip of `reveal.css`.
- Keys include `h`, `l` and the arrows (`js/controllers/keyboard.js`). It listens on `document`; `keyboard: false` or `keyboardCondition` limits it. `embedded: true` keeps it inside its own element (`js/reveal.js`, `setViewport`).
- Full screen is the `f` key, with the same browser limits as below (`js/utils/util.ts`, `enterFullscreen`).
- It relayouts on window `resize` only (`js/reveal.js`), so a box that changes size needs a call to `layout()`.
- It owns the slide elements: it sets `hidden`, `inert`, `display` and `transform` on them (`js/reveal.js`, `layout` and `destroy`).
- It has fragments and auto-animate, useful for the Animations Milestone. It has no one-file export.

**Marp** (`@marp-team/marp-core` 4.4.0) takes Markdown (Marpit), not JSON. It would add a JSON-to-Markdown step and give up component control.

## gx's own canvas

**Scaling**

- Lay every slide out at one fixed size. Watch the outer box with a `ResizeObserver` and set `transform: translate(-50%, -50%) scale(min(w / W, h / H))` on the canvas. Spectacle and reveal.js do the same arithmetic (`hooks/use-aspect-ratio-fitting.ts:24-38`; reveal `js/reveal.js`, `layout`).
- The web UI already uses this pattern (`webui/src/stats/SpendChart.tsx:29-37`).
- Probe: a 1280×720 canvas in a 640×480 box scaled by 0.5, and a slot inside it measured exactly half.
- A fixed canvas does not stop overflow. A long list or a wide table is still clipped. The format or the look has to set limits.

**Keys**

- One `window` `keydown` listener for Left, Right, `h`, `l`. Skip it when `defaultPrevented`, when a modifier is held, when `isTextTarget(e.target)` (`webui/src/shell/keys.ts:4`), or when `hasLayer()` is true, as `webui/src/select/pageKeys.ts:38-43` does.
- The sidebar uses `h`/`l` and Left/Right only while one of its rows has focus, and it calls `preventDefault` (`webui/src/shell/SidebarKeys.ts:91-124`).
- Spectacle and reveal.js also give swipe. With gx's own view, swipe is extra work if wanted; the on-screen switcher covers phones without it.

**Full screen**

- Call `requestFullscreen()` on the view's own element, from a click or key press (it needs user activation and returns a promise; [MDN](https://developer.mozilla.org/en-US/docs/Web/API/Element/requestFullscreen)). Follow `fullscreenchange`, because the browser can leave full screen on its own.

## Full screen on iPhone and iPad

- **iPhone Safari: no element full screen.** MDN's compat data marks `Element.requestFullscreen` for iOS Safari as partial: "Only available on iPad, not on iPhone" ([browser-compat-data `api/Element.json`](https://github.com/mdn/browser-compat-data/blob/main/api/Element.json)). The request to add it, [WebKit bug 206854](https://bugs.webkit.org/show_bug.cgi?id=206854), is still NEW. The WebKit posts for [Safari 27.0](https://webkit.org/blog/18325/webkit-features-for-safari-27-0/) and the [Safari 27.3 notes](https://developer.apple.com/documentation/safari-release-notes/safari-27_3-release-notes) announce no change.
- **iPad:** supported from iPadOS 16.4 (prefixed from 12). Safari shows an exit button that cannot be hidden, and a swipe down leaves full screen (same compat data).
- **iPhone Home Screen web app:** not stated by a source. Expect no element full screen, since it is the same engine. gx's manifest already has `display: standalone` (`webui/public/manifest.webmanifest`), so there are no browser bars there.
- **iPad Home Screen web app:** not confirmed. No source found either way. Feature-detect and keep the fallback.
- **Fallback:** when `requestFullscreen` is missing or rejects, show the view as an overlay over the whole page: `position: fixed; inset: 0; height: 100dvh`, app chrome hidden, with its own close button. To reach under the notch, add `viewport-fit=cover` to the viewport meta and pad with `env(safe-area-inset-*)` ([WebKit](https://webkit.org/blog/7929/designing-websites-for-iphone-x/)). `webui/index.html:5` does not set it today. That change affects every page, so it needs its own check.
- In a Safari tab on iPhone the browser bars stay with this fallback. Nothing in a web page removes them.

## Pele diagrams in a slide box

Pele 1.13.0, MIT, no runtime dependencies (`pele/package.json`, README).

- **Scaling works.** The SVG has a `viewBox`. Set its CSS `width: 100%; height: 100%` and it grows or shrinks to the box and keeps its shape. `renderMermaid.ts` needs no change: it returns natural size (`responsive: false`), and CSS can override the size.
- `responsive: true` is not enough: it adds `max-width:100%;height:auto`, so it only shrinks (probe).
- Probe, in a slot of 1120×480 canvas pixels shown at half size: a small diagram (160×152) was enlarged about 3.2 times in canvas pixels, and a tall seven-step one (65×640) shrank to 0.75. So cap the enlargement (for example `max-width` of natural width × 2), and expect tall diagrams to be hard to read on a wide slide.
- **Theme colours** are CSS variables on any parent: `--pele-bg`, `--pele-fg`, `--pele-muted`, `--pele-line`, `--pele-surface`, `--pele-surface-alt`, `--pele-border`, `--pele-accent`, `--pele-font`, `--pele-radius`, and `--pele-series-1` to `-8` for charts (README, Theme). `webui/src/page/files/MermaidDiagram.tsx:62-75` already maps them to theme tokens.
- **Fonts:** Pele measures text when it renders (`RenderOptions.fontFamily`, `measurer` in `dist/types.d.ts`). If slides set `--pele-font` to a web font (gx uses Saira, `webui/src/ui/fonts.css`), pass the same `fontFamily` and render after the font has loaded, or labels may not fit. Not tested.
- Size: all diagram chunks together are 274 KB gzip. The web UI loads them lazily today.

## Export and animations

| | gx's own | Spectacle | reveal.js |
|---|---|---|---|
| JavaScript a one-file export carries, gzip, besides gx's components | React 69 KB, Chakra and Emotion about 65 KB | React 69 KB, Spectacle 426 KB | React 69 KB, reveal 46 KB + 11 KB CSS, plus what gx's components use |
| One-file export | a small viewer build with the JSON inlined | the same, much larger; arrow keys, URL and command bar come along | the same, plus reveal's CSS inlined |
| Animations later | CSS transitions and a step index, written by gx | built in (`react-spring`, `Appear`) | built in (fragments, auto-animate) |

- No candidate exports one HTML file. Spectacle and reveal.js print to PDF.
- A diagram adds Pele (274 KB gzip) to the export, unless the export copies the SVG the browser already drew. That SVG needs only the `--pele-*` variables set on a parent.
- Images have to be inlined as data URLs, and the fonts too.
- Chakra size: `ChakraProvider`, `defaultSystem`, `Box`, `Flex`, `Text`, `Heading`, `List`, `Table`, `Image` from 3.38.0. gx's theme adds a little. So plain CSS is not needed just to keep the export small.

## Not confirmed

- Nothing was run on a real iPhone or iPad. The Safari facts come from sources.
- Full screen in a Home Screen web app on iPad or iPhone (see above).
- reveal.js was read, not run.
- Spectacle under StrictMode.
- Pele label fit with the Saira web font, and several diagrams of one kind on one page (the flowchart SVG had no `id` attributes; other types were not checked).

## Probe commands

Run from an empty folder. Scripts are below in full.

```sh
M=/some/empty/folder        # measurement folder
# write $M/package.json: { "name": "slide-measure", "private": true, "type": "module" }
pnpm --dir $M add --ignore-scripts --ignore-workspace spectacle@10.2.4 react@19.3.1 react-dom@19.3.1 react-router@8 pele@1.13.0 esbuild
pnpm --dir $M add --ignore-scripts --ignore-workspace reveal.js@6.0.2 @revealjs/react@0.2.2
pnpm --dir $M add --ignore-scripts --ignore-workspace @chakra-ui/react@3 @emotion/react@11
pnpm --dir $M peers check
pnpm --dir $M why react-native
node $M/pele-probe.mjs
node $M/size.mjs
node $M/size2.mjs
node $M/size3.mjs
$M/node_modules/.bin/esbuild $M/app.jsx --bundle --jsx=automatic --outfile=$M/out/app.js '--define:process.env.NODE_ENV="development"' --log-level=warning
$M/node_modules/.bin/esbuild $M/own.jsx --bundle --format=iife --outfile=$M/out/own.js --log-level=warning
node $M/serve.mjs &          # prints the URL; put its port in probe.js
# playwright-cli writes .playwright-cli/ into the current folder, so run it from $M
cd $M && playwright-cli -s=slideprobe open about:blank
playwright-cli -s=slideprobe run-code --filename=probe.js
playwright-cli -s=slideprobe run-code --filename=probe-own.js
playwright-cli -s=slideprobe close
```

`pele-probe.mjs`:

```js
import { renderAsync } from "pele/lazy"

const source = "flowchart LR\n  A[Ask in chat] --> B[Agent saves JSON] --> C[gx web draws slides]"
for (const responsive of [false, true]) {
  const r = await renderAsync(source, { responsive, autoDirection: false })
  console.log("responsive", responsive, "size", r.width, r.height)
  console.log(r.svg.match(/<svg[^>]*>/)[0])
}
```

`size.mjs`:

```js
import { gzipSync } from "node:zlib"
import { build } from "esbuild"

const cases = {
  "Deck+Slide": 'export { Deck, Slide } from "spectacle"',
  "Deck+Slide+Heading+Text+lists+Table+Image":
    'export { Deck, Slide, Heading, Text, UnorderedList, ListItem, Table, Image } from "spectacle"',
  "all of spectacle": 'export * from "spectacle"',
}
for (const [name, contents] of Object.entries(cases)) {
  const result = await build({
    stdin: { contents, resolveDir: import.meta.dirname },
    bundle: true,
    minify: true,
    format: "esm",
    write: false,
    logLevel: "error",
    external: ["react", "react-dom"],
    define: { "process.env.NODE_ENV": '"production"' },
  })
  const code = result.outputFiles[0].contents
  console.log(name, "min", code.length, "gzip", gzipSync(code).length)
}
```

`size2.mjs`:

```js
import { readFileSync } from "node:fs"
import { gzipSync } from "node:zlib"
import { build } from "esbuild"

const cases = {
  "react + react-dom client": 'export { createRoot } from "react-dom/client"\nexport * from "react"',
  "reveal.js + @revealjs/react": 'export { Deck, Slide } from "@revealjs/react"',
  "spectacle Deck+Slide": 'export { Deck, Slide } from "spectacle"',
  "pele/lazy (all chunks in one file)": 'export { renderAsync } from "pele/lazy"',
}
for (const [name, contents] of Object.entries(cases)) {
  const result = await build({
    stdin: { contents, resolveDir: import.meta.dirname },
    bundle: true,
    minify: true,
    format: "esm",
    write: false,
    logLevel: "error",
    external: name.startsWith("react +") ? [] : ["react", "react-dom"],
    define: { "process.env.NODE_ENV": '"production"' },
  })
  const code = result.outputFiles[0].contents
  console.log(name, "min", code.length, "gzip", gzipSync(code).length)
}
for (const file of ["reveal.js/dist/reveal.css", "pele/dist/pele.global.js", "spectacle/lib/index.global.js"]) {
  const code = readFileSync(new URL("node_modules/" + file, import.meta.url))
  console.log(file, "file", code.length, "gzip", gzipSync(code).length)
}
```

`size3.mjs`:

```js
import { gzipSync } from "node:zlib"
import { build } from "esbuild"

const contents = 'export { ChakraProvider, defaultSystem, Box, Flex, Text, Heading, List, Table, Image } from "@chakra-ui/react"'
const result = await build({
  stdin: { contents, resolveDir: import.meta.dirname },
  bundle: true,
  minify: true,
  format: "esm",
  write: false,
  logLevel: "error",
  external: ["react", "react-dom"],
  define: { "process.env.NODE_ENV": '"production"' },
})
const code = result.outputFiles[0].contents
console.log("chakra slide set", "min", code.length, "gzip", gzipSync(code).length)
```

`app.jsx`:

```jsx
import { createRoot } from "react-dom/client"
import { BrowserRouter, useLocation, useNavigate } from "react-router"
import { Deck, Slide, Heading, Text } from "spectacle"

const slides = [
  { title: "One", text: "first" },
  { title: "Two", text: "second" },
  { title: "Three", text: "third" },
]

function Page() {
  const location = useLocation()
  const navigate = useNavigate()
  window.__navigate = navigate
  return (
    <div>
      <header id="appbar">
        app header. router sees: <code id="router">{location.pathname + location.search}</code>
        <input id="filter" />
      </header>
      {location.pathname.endsWith("/other") ? (
        <p id="other">other page</p>
      ) : (
        <div id="box" style={{ position: "relative", width: 640, height: 480 }}>
          <Deck theme={{ backdropStyle: { position: "absolute", inset: 0 } }}>
            {slides.map((s) => (
              <Slide key={s.title}>
                <Heading>{s.title}</Heading>
                <Text>{s.text}</Text>
              </Slide>
            ))}
          </Deck>
        </div>
      )}
    </div>
  )
}

const errors = []
window.__errors = errors
for (const level of ["error", "warn"]) {
  const real = console[level]
  console[level] = (...args) => {
    errors.push(level + ": " + args.map(String).join(" ").slice(0, 200))
    real(...args)
  }
}

createRoot(document.getElementById("root")).render(
  <BrowserRouter>
    <Page />
  </BrowserRouter>,
)
```

`serve.mjs`:

```js
import { readFileSync } from "node:fs"
import { createServer } from "node:http"

const dir = new URL(".", import.meta.url)
createServer((req, res) => {
  if (req.url.startsWith("/app.js")) {
    res.setHeader("content-type", "text/javascript")
    return res.end(readFileSync(new URL("out/app.js", dir)))
  }
  res.setHeader("content-type", "text/html; charset=utf-8")
  res.end('<!doctype html><body style="margin:0"><div id="root"></div><script src="/app.js"></script>')
}).listen(0, "127.0.0.1", function () {
  console.log("http://127.0.0.1:" + this.address().port)
})
```

`probe.js` (replace `PORT`):

```js
async (page) => {
  const url = "http://127.0.0.1:PORT/deck"
  const out = {}
  await page.setViewportSize({ width: 1000, height: 700 })
  await page.goto(url)
  await page.waitForTimeout(1500)
  const state = () =>
    page.evaluate(() => ({
      url: location.pathname + location.search,
      router: document.getElementById("router")?.textContent,
      history: history.length,
    }))
  out.load = await state()
  out.errorsAtLoad = await page.evaluate(() => window.__errors.slice(0, 12))
  out.layout = await page.evaluate(() => {
    const box = document.getElementById("box")
    const rect = (e) => {
      const r = e.getBoundingClientRect()
      return [r.x, r.y, r.width, r.height].map(Math.round)
    }
    return {
      box: rect(box),
      backdrop: rect(box.firstElementChild),
      portal: rect(box.firstElementChild.firstElementChild),
    }
  })
  await page.keyboard.press("ArrowRight")
  await page.waitForTimeout(900)
  out.afterRight = await state()
  await page.goBack()
  await page.waitForTimeout(900)
  out.afterBack = await state()
  await page.click("#filter")
  await page.keyboard.press("ArrowRight")
  await page.waitForTimeout(500)
  out.rightInInput = await state()
  await page.evaluate(() => document.activeElement.blur())
  await page.keyboard.press("Meta+k")
  await page.waitForTimeout(700)
  out.commandBar = await page.evaluate(() => document.body.innerText.includes("Presenter Mode"))
  await page.keyboard.press("Escape")
  await page.waitForTimeout(500)
  await page.evaluate(() => window.__navigate("/deck/other"))
  await page.waitForTimeout(500)
  await page.keyboard.press("Meta+k")
  await page.waitForTimeout(500)
  out.commandBarAfterLeave = await page.evaluate(() =>
    document.body.innerText.includes("Presenter Mode"),
  )
  await page.goto(url + "?slideIndex=abc")
  await page.waitForTimeout(800)
  out.badQuery = await page.evaluate(() => ({
    rootChildren: document.getElementById("root").childElementCount,
    errors: window.__errors.slice(0, 2),
  }))
  await page.goto(url)
  await page.waitForTimeout(800)
  await page.keyboard.press("Meta+Shift+o")
  await page.waitForTimeout(1200)
  out.afterModShiftO = await state()
  return out
}
```

`own.jsx`:

```jsx
import { renderAsync } from "pele/lazy"

const W = 1280
const H = 720
document.body.innerHTML = `
  <div id="stage" style="position:relative;width:640px;height:480px;overflow:hidden;background:#000">
    <div id="canvas" style="position:absolute;left:50%;top:50%;width:${W}px;height:${H}px;background:#123">
      <div id="slot" style="position:absolute;left:80px;top:160px;width:1120px;height:480px"></div>
    </div>
  </div>`
const stage = document.getElementById("stage")
const canvas = document.getElementById("canvas")
new ResizeObserver(([e]) => {
  const { width, height } = e.contentRect
  const s = Math.min(width / W, height / H)
  canvas.style.transform = `translate(-50%, -50%) scale(${s})`
}).observe(stage)

window.draw = async (source) => {
  const slot = document.getElementById("slot")
  const r = await renderAsync(source, { responsive: false, autoDirection: false })
  slot.innerHTML = r.svg
  const svg = slot.firstElementChild
  svg.style.width = "100%"
  svg.style.height = "100%"
  slot.style.setProperty("--pele-bg", "#123456")
  const rect = (e) => {
    const b = e.getBoundingClientRect()
    return [Math.round(b.width), Math.round(b.height)]
  }
  return {
    natural: [r.width, r.height],
    slot: rect(slot),
    svg: rect(svg),
    screenScale: svg.getScreenCTM().a,
    bgVar: getComputedStyle(svg).getPropertyValue("--_bg"),
    ids: [...svg.querySelectorAll("[id]")].map((e) => e.id).slice(0, 6),
  }
}
```

`probe-own.js`:

```js
async (page) => {
  await page.goto("about:blank")
  await page.setContent("<!doctype html><body style='margin:0'></body>")
  await page.addScriptTag({ path: "out/own.js" }).catch(() => {})
  const wide = "flowchart LR\n  A[Ask in chat] --> B[Agent saves JSON] --> C[gx web draws slides]"
  const tall = "flowchart TD\n  A --> B --> C --> D --> E --> F --> G"
  const flow = "flowchart LR\n  A --> B\n  A --> C"
  const out = {}
  for (const [name, source] of Object.entries({ wide, tall, flow })) {
    out[name] = await page.evaluate((s) => window.draw(s), source)
  }
  return out
}
```
