# Reordering slides with a mouse, touch and keys

Research for `gx:presentations-change-by-hand/02`, at commit `2b948553d`, 2026-12-30.

Each fact is marked **measured** (run here, see [Probe commands](#probe-commands)), **read** (with
its source) or **unknown**.

## Recommendation

1. **"Move up" and "Move down" controls on each slide of a list**, always. WCAG 2.2 AA needs a way
   to reorder without dragging (below). They also cover the keyboard.
2. **Drag on top, with `@hello-pangea/dnd`**, in a one-column slide list. Mouse, long-press touch,
   keyboard, screen reader text and auto-scroll come built in, so gx writes the least code.
3. **The list draws the real `Slide`**, small. The cost is low at 40 slides.

Trade-offs of point 2:

- It adds 30 KiB gzip. `@dnd-kit/core` adds 16 KiB but needs more wiring, and its stable line has
  had no release since 2024-12 while its successor is still 0.x.
- It does not support grid layouts. If the Design wants a grid of slides, take `@dnd-kit/core` +
  `@dnd-kit/sortable`, which passed the same probes.
- Its last release is 18.0.1 (2025-02-09).

Point 1 alone is the least code and meets the rules. Whether drag is wanted at all is the Person's
call.

## Libraries compared

Versions, dates and licences: **read**, `https://registry.npmjs.org/<package>`. Sizes: **measured**,
minified and gzipped with esbuild, React left out.

| Library | Latest, date | Licence | gzip KiB | Keyboard | Screen reader text | React 19 |
|---|---|---|---|---|---|---|
| `@hello-pangea/dnd` | 18.0.1, 2025-02-09 | Apache-2.0 | 30.0 | yes, built in | yes, built in | in peers |
| `@dnd-kit/core` + `sortable` + `utilities` | 6.3.1 / 10.0.0 / 3.2.2, 2024-12 | MIT | 16.2 | yes, sensor | yes, built in | peers `>=16.8` |
| `@dnd-kit/react` | 0.5.4, 2026-12-12 | MIT | 38.1 | yes, built in | yes | in peers, open bug |
| `@atlaskit/pragmatic-drag-and-drop` (+ hitbox, live region) | 4.0.2, 2026-12-20 | Apache-2.0 | 7.4 | no | you write it | no React peer |
| `react-aria-components` (GridList) | 1.23.0, 2026-12-02 | Apache-2.0 | 73.0 | yes, built in | yes, built in | in peers |
| `motion` (`Reorder`) | 15.0.4, 2026-12-30 | MIT | 60.3 | yes, new in 14.x | not documented | in peers |
| `sortablejs` | 1.15.7, 2026-02-11 | MIT | 12.6 | none in README | none in README | `react-sortablejs` last 2022-05 |
| `@formkit/drag-and-drop` | 0.9.0, 2026-11-24 | MIT | 9.6 | none in README | none in README | not checked |
| `swapy` | 1.0.5, 2025-01-19 | GPL-3.0 | not measured | not checked | not checked | not checked |

`motion` 15.0.3 was the version bundled for the size.

Notes, all **read**:

- `@hello-pangea/dnd`: keyboard and screen reader support and touch are listed in its
  [README](https://github.com/hello-pangea/dnd). Grid layouts are "not supported (yet)" (same
  README). Touch starts on a long press, and a finger that moves before it scrolls
  ([touch.md](https://github.com/hello-pangea/dnd/blob/main/docs/sensors/touch.md)). A drag handle
  that is a `<button>` needs `disableInteractiveElementBlocking`
  ([draggable.md](https://github.com/hello-pangea/dnd/blob/main/docs/api/draggable.md)); without it
  nothing drags and nothing is logged (**measured**).
- `@dnd-kit/react`: [issue #2116](https://github.com/clauderic/dnd-kit/issues/2116), open, says a
  React 19 app in `StrictMode` can keep a destroyed manager. gx web renders in `StrictMode`
  (`webui/src/main.tsx`).
- Pragmatic: it "does not enable accessible controls automatically" and asks for buttons and menus
  ([accessibility guidelines](https://github.com/atlassian/pragmatic-drag-and-drop/blob/main/packages/documentation/constellation/09-accessibility-guidelines/index.mdx)).
  It uses the browser's drag and drop. Open reports:
  [#13](https://github.com/atlassian/pragmatic-drag-and-drop/issues/13) (on iOS a long press on an
  image can open the image action instead),
  [#124](https://github.com/atlassian/pragmatic-drag-and-drop/issues/124) (the iOS long-press delay
  cannot be changed),
  [#143](https://github.com/atlassian/pragmatic-drag-and-drop/issues/143) (does not work in Samsung
  Internet).
- React Aria: mouse and touch use the browser's drag and drop, keyboard and screen reader use a
  separate path ([docs](https://react-aria.adobe.com/dnd)). It also brings its own list components.
- `motion`: keyboard keys are documented, screen reader behavior is not
  ([docs](https://motion.dev/docs/react-reorder)).

## Drag probes

A 20-row list in a scrolling box, with a `window` keydown listener that stands for the page's arrow
keys. All **measured**. Touch is Chromium's emulated Pixel 7 with real touch input through the
DevTools protocol, not a real phone.

| Probe | `@hello-pangea/dnd` | `@dnd-kit/core` | Pragmatic |
|---|---|---|---|
| Mouse drag, Chromium and WebKit | reorders | reorders | reorders |
| Space, Down, Down, Space | reorders, page keys silent | reorders, page keys silent | no keyboard drag, page gets the arrows |
| Screen reader text | position numbers | ids by default | none |
| Touch drag on the handle | reorders | reorders | did not start |
| Finger swipe on a row outside the handle | list scrolls | list scrolls | list scrolls |

- The Pragmatic touch row is **not** proof that it fails on a phone: the emulation may not start a
  browser drag. Real devices: **unknown**.
- Not probed: long press on a whole row (no handle), auto-scroll at the list's edge, and dragging a
  row that holds a real slide.

## The browser's own drag and drop

- iOS Safari: works by touch from iOS 15. **Read**:
  [caniuse data](https://github.com/Fyrd/caniuse/blob/main/features-json/dragndrop.json);
  [WebKit bug 223596](https://bugs.webkit.org/show_bug.cgi?id=223596), resolved fixed, with a user's
  comment that it works on iOS 15. (MDN's compat data gives iOS 4.2 for the `draggable` attribute,
  which does not match either.)
- Android Chrome: works by touch. **Read**: caniuse (not on Android 6 or older); Chromium's
  `kTouchDragAndDrop` is on by default on Android
  ([ui_base_features.cc](https://github.com/chromium/chromium/blob/main/ui/base/ui_base_features.cc)).
- It starts with a long press, and competes with the long-press menu on links and images
  ([gesture_manager.cc](https://github.com/chromium/chromium/blob/main/third_party/blink/renderer/core/input/gesture_manager.cc),
  `HandleGestureLongPress`). Slides hold images.
- It gives no keyboard support.
- How it feels on a real iPhone, iPad or Android phone, and how the drag image of a scaled slide
  looks: **unknown**.

## Own code on pointer events

- **Read**, [Pointer Events 3](https://www.w3.org/TR/pointerevents3/): a pan is stopped with
  `touch-action`, not by cancelling a pointer event; when the browser takes the touch to scroll it
  sends `pointercancel`. So a row that must both scroll and drag needs a handle with
  `touch-action: none`, or a long press that blocks `touchmove`.
- gx would also write: auto-scroll, the gap animation, the drop position, Escape to cancel, keyboard
  moves and the announcements. That is more code than any library above needs.

## Buttons or menu entries with no drag

- Meets WCAG 2.5.7 by itself, and works the same with mouse, finger and keyboard.
- Moving a slide far takes many presses. "Move to top/bottom" or "Move to position" would help.
- gx has a menu part (`webui/src/ui/menu/`). The page's arrow keys already stay out while a menu is
  open (`OPEN_POPUP` in `PresentationPage.tsx`).
- The WAI listbox example uses <kbd>Alt</kbd>+<kbd>Up</kbd>/<kbd>Down</kbd> to move an entry
  ([APG](https://www.w3.org/WAI/ARIA/apg/patterns/listbox/examples/listbox-rearrangeable/)). The
  page's key handler ignores any key with <kbd>Alt</kbd>, so these are free (**read**).

## Where a slide list comes from

- The show response already holds every slide (`PresentationPage.tsx`, `presentation.slides`). A
  list needs no new route.
- The Presentations page draws one real `<Slide>` per card, the first slide, with `plainLinks`
  (`PresentationsPage.tsx`, `Card`), up to 50 cards (`DefaultListLimit`). There is no separate
  thumbnail code or stored picture.
- `Slide` draws a 1280 x 720 canvas and scales it (`SlideFrame.tsx`), so any width works.

Rules for a list of small slides:

- Make each drawn slide `aria-hidden` and `inert`, and name the entry itself. It holds `h1`/`h2`
  headings and image `alt` text that would repeat (**read**, `Slide.tsx`, `SlideMedia.tsx`).
- Do not first draw it under `display: none`. The fit then measures nothing and stays at `--k: 1`
  instead of, for example, 1.26, and nothing measures again when it is shown (**measured**; **read**,
  `useSlideFit.ts` depends only on the slide and on parts drawn).
- `content-visibility: auto` gave the same fit values (**measured**, Chromium).
- Keep `plainLinks`.
- Diagrams: 40 drawn copies held no `id` inside their SVG, so no clash between copies
  (**measured**, flowcharts only).

## Cost of many small slides

**Measured** with the real `Slide` in a production build, 200 px wide, on an Apple M6 laptop that
was also busy with other work (load average about 5). Medians of 3 runs. "Commit" is the React
render with the fit; "ready" is until every image and diagram is in. Chromium ran with the CPU
slowed 4 times. Times in ms.

| Slides | Chromium 4x: commit / ready | WebKit: commit / ready | DOM nodes |
|---|---|---|---|
| 11 text, list, cards, table | 101 / 289 | 52 / 111 | 276 |
| 40 text, list, cards, table | 147 / 355 | 122 / 252 | 996 |
| 11 with an image each | 57 / 216 | 25 / 67 | 233 |
| 40 with an image each | 79 / 224 | 47 / 108 | 813 |
| 11 with a diagram each | 46 / 192 | 18 / 65 | 651 |
| 40 with a diagram each | 60 / 272 | 34 / 91 | 2304 |
| 11, the real presentation | 87 / 299 | 48 / 116 | 210 |
| 40, the real presentation repeated | 163 / 373 | 96 / 201 | 723 |

- Small differences here are noise: 1 slide already reads 165 to 250 ms "ready" (load of fonts and
  chunks).
- Memory is the real cost, and it comes from images. Renderer plus GPU processes went from 225 MB
  (1 slide, no image) to 417 MB (the real 11) and 454 MB (40).
- The real presentation's 8 images are up to 2880 x 1800, about 133 MiB decoded in all (computed
  from their sizes). A small slide loads and decodes the full image; there is no small copy.
- 40 slides cost little more than 11, likely because Chromium does not decode far off-screen images.
  That reason is an inference.
- The image route sends no cache header (`server/presentationlist/images.go`).
- Memory and speed on a real iPhone or iPad: **unknown**.

## Drag, swipe, scrolling and arrow keys

All **read** from the code unless marked.

- `useSlideSwipe` is only on the shown slide's box and on the full screen overlay. A list outside
  them never changes slides by swipe. Do not put the list inside those boxes.
- The sidebar swipe (`shell/useSidebarSwipe.ts`) listens on `document`. A mostly horizontal right
  swipe over 40 px opens the sidebar. A vertical list is safe. A horizontal strip or grid needs
  `data-no-sidebar-swipe`, unless it is a horizontal scroller that overflows.
- The arrow keys and `h`/`l` are a `window` listener that skips `defaultPrevented` events.
  `@hello-pangea/dnd` and `@dnd-kit/core` prevent the default during a keyboard drag, so the slide
  does not change (**measured**). Own code must do the same.
- With a list entry focused but no drag, the arrows still change the shown slide.
- After a reorder the page stays on the same slide, by id (`useFollowedIndex`), and a moved slide
  does not count as changed (`docs/specs/presentations-change-by-chat.md`).
- Scrolling: with a handle, the rest of the row scrolls as normal (**measured**, emulated touch).

## What WCAG 2.2 asks besides a drag

**Read**,
[Understanding 2.5.7 Dragging Movements](https://www.w3.org/WAI/WCAG22/Understanding/dragging-movements.html),
level AA:

- "All functionality that uses a dragging movement for operation can be achieved by a single pointer
  without dragging", unless dragging is essential.
- A keyboard way alone does **not** meet it. It needs something to click or tap.
- Its sortable list example: controls next to the item that move it up or down.
- Swiping or flicking cannot be the only other way.
- Normal touch scrolling is not a "drag" here.

Also: keyboard operation is its own rule (2.1.1), and pointer targets need 24 x 24 CSS px or enough
space ([2.5.8](https://www.w3.org/WAI/WCAG22/Understanding/target-size-minimum.html)).

## Unknown, needs a real iPhone or iPad

- Long-press drag feel, against page scrolling and the image and link menus.
- Auto-scroll while dragging in the slide list.
- Memory and speed with a list of image slides.
- VoiceOver with the drag library.

## Probe commands

`$W` is a worktree at `2b948553d`, `$P` an empty scratch folder. The real presentation was copied,
never written.

```sh
W=<worktree>; P=<scratch>
pnpm --dir $W/webui install --frozen-lockfile
mkdir -p $P/libs $W/webui/probe-tmp/public/real
cp -R <docs folder>/<project>/<presentation>/. $W/webui/probe-tmp/public/real/
# Write probe-tmp/public/real/images.json: a JSON array of the file names in real/images.
```

Library sizes and drag probes, in `$P/libs` with
`package.json` = `{"name":"sizeprobe","private":true,"version":"0.0.0"}`:

```sh
pnpm add --ignore-scripts react@19 react-dom@19 @dnd-kit/core @dnd-kit/sortable @dnd-kit/utilities \
  @dnd-kit/react @atlaskit/pragmatic-drag-and-drop @atlaskit/pragmatic-drag-and-drop-hitbox \
  @atlaskit/pragmatic-drag-and-drop-live-region @hello-pangea/dnd react-aria-components react-aria \
  motion sortablejs @formkit/drag-and-drop esbuild
node size.mjs
node drag.mjs $W/webui/node_modules/@playwright/test/index.mjs
```

Slide cost, in `$W/webui`:

```sh
pnpm exec vite build --config probe-tmp/vite.config.ts
pnpm exec vite preview --config probe-tmp/vite.config.ts --port 4417 --strictPort --host 127.0.0.1
node probe-tmp/measure.mjs http://127.0.0.1:4417   # in a second shell
```

`size.mjs`:

```js
import { gzipSync } from "node:zlib"
import { build } from "esbuild"

const entries = {
  "dnd-kit core+sortable+utilities": `
    export { DndContext, closestCenter, PointerSensor, TouchSensor, KeyboardSensor, useSensor, useSensors, DragOverlay } from "@dnd-kit/core"
    export { SortableContext, useSortable, verticalListSortingStrategy, sortableKeyboardCoordinates, arrayMove } from "@dnd-kit/sortable"
    export { CSS } from "@dnd-kit/utilities"`,
  "@dnd-kit/react": `
    export { DragDropProvider } from "@dnd-kit/react"
    export { useSortable } from "@dnd-kit/react/sortable"`,
  "pragmatic (adapter only)": `
    export { draggable, dropTargetForElements, monitorForElements } from "@atlaskit/pragmatic-drag-and-drop/element/adapter"`,
  "pragmatic + hitbox + live region": `
    export { draggable, dropTargetForElements, monitorForElements } from "@atlaskit/pragmatic-drag-and-drop/element/adapter"
    export { attachClosestEdge, extractClosestEdge } from "@atlaskit/pragmatic-drag-and-drop-hitbox/closest-edge"
    export { announce } from "@atlaskit/pragmatic-drag-and-drop-live-region"`,
  "@hello-pangea/dnd": `export { DragDropContext, Droppable, Draggable } from "@hello-pangea/dnd"`,
  "react-aria-components GridList": `export { GridList, GridListItem, useDragAndDrop, DropIndicator, Button } from "react-aria-components"`,
  "motion Reorder": `export { Reorder, useDragControls } from "motion/react"`,
  sortablejs: `export { default } from "sortablejs"`,
  "@formkit/drag-and-drop": `export { useDragAndDrop } from "@formkit/drag-and-drop/react"`,
}

for (const [name, contents] of Object.entries(entries)) {
  const out = await build({
    stdin: { contents, resolveDir: process.cwd(), loader: "js" },
    bundle: true,
    minify: true,
    format: "esm",
    write: false,
    external: ["react", "react-dom", "react/jsx-runtime", "react-dom/client"],
    define: { "process.env.NODE_ENV": '"production"' },
    logLevel: "error",
  })
  const code = out.outputFiles[0].contents
  const kib = (n) => (n / 1024).toFixed(1)
  console.log(`${name}\tmin ${kib(code.length)}\tgzip ${kib(gzipSync(code, { level: 9 }).length)}`)
}
```

`drag.jsx`:

```jsx
import { draggable, dropTargetForElements, monitorForElements } from "@atlaskit/pragmatic-drag-and-drop/element/adapter"
import { closestCenter, DndContext, KeyboardSensor, MouseSensor, TouchSensor, useSensor, useSensors } from "@dnd-kit/core"
import { arrayMove, SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable"
import { CSS } from "@dnd-kit/utilities"
import { DragDropContext, Draggable, Droppable } from "@hello-pangea/dnd"
import { useEffect, useRef, useState } from "react"
import { createRoot } from "react-dom/client"

const lib = new URLSearchParams(location.search).get("lib")
window.log = { pageKeys: [], said: [] }
window.addEventListener("keydown", (e) => {
  if (!e.defaultPrevented && /Arrow/.test(e.key)) window.log.pageKeys.push(e.key)
})
new MutationObserver(() => {
  for (const el of document.querySelectorAll("[aria-live]")) {
    const t = el.textContent.trim()
    if (t && window.log.said.at(-1) !== t) window.log.said.push(t)
  }
}).observe(document.documentElement, { subtree: true, childList: true, characterData: true })

const start = Array.from({ length: 20 }, (_, i) => `s${i + 1}`)
const row = { height: 60, margin: 4, background: "#ddd", display: "flex", listStyle: "none" }
const handle = { width: 44, height: 44, touchAction: "none" }
const box = { height: 500, width: 260, overflowY: "auto", padding: 0 }

function KitRow({ id }) {
  const s = useSortable({ id })
  return (
    <li id={id} ref={s.setNodeRef} style={{ ...row, transform: CSS.Transform.toString(s.transform), transition: s.transition }}>
      <button type="button" data-handle ref={s.setActivatorNodeRef} style={handle} {...s.attributes} {...s.listeners}>=</button>
      {id}
    </li>
  )
}

function Kit({ items, set }) {
  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 4 } }),
    useSensor(TouchSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )
  return (
    <DndContext
      sensors={sensors}
      collisionDetection={closestCenter}
      onDragEnd={({ active, over }) => over && set(arrayMove(items, items.indexOf(active.id), items.indexOf(over.id)))}
    >
      <SortableContext items={items} strategy={verticalListSortingStrategy}>
        <ol style={box}>{items.map((id) => <KitRow key={id} id={id} />)}</ol>
      </SortableContext>
    </DndContext>
  )
}

function Pangea({ items, set }) {
  return (
    <DragDropContext onDragEnd={({ source, destination }) => destination && set(arrayMove(items, source.index, destination.index))}>
      <Droppable droppableId="list">
        {(d) => (
          <ol ref={d.innerRef} {...d.droppableProps} style={box}>
            {items.map((id, i) => (
              <Draggable key={id} draggableId={id} index={i} disableInteractiveElementBlocking>
                {(p) => (
                  <li id={id} ref={p.innerRef} {...p.draggableProps} style={{ ...row, ...p.draggableProps.style }}>
                    <button type="button" data-handle style={handle} {...p.dragHandleProps}>=</button>
                    {id}
                  </li>
                )}
              </Draggable>
            ))}
            {d.placeholder}
          </ol>
        )}
      </Droppable>
    </DragDropContext>
  )
}

function PragRow({ id }) {
  const el = useRef(null)
  const h = useRef(null)
  useEffect(() => {
    const a = draggable({ element: el.current, dragHandle: h.current, getInitialData: () => ({ id }) })
    const b = dropTargetForElements({ element: el.current, getData: () => ({ id }) })
    return () => {
      a()
      b()
    }
  }, [id])
  return (
    <li id={id} ref={el} style={row}>
      <button type="button" data-handle ref={h} style={{ width: 44, height: 44 }}>=</button>
      {id}
    </li>
  )
}

function Pragmatic({ items, set }) {
  useEffect(
    () =>
      monitorForElements({
        onDrop: ({ source, location }) => {
          const over = location.current.dropTargets[0]
          if (over) set(arrayMove(items, items.indexOf(source.data.id), items.indexOf(over.data.id)))
        },
      }),
    [items, set],
  )
  return <ol style={box}>{items.map((id) => <PragRow key={id} id={id} />)}</ol>
}

function App() {
  const [items, set] = useState(start)
  window.log.order = items.slice(0, 5).join(" ")
  const List = { kit: Kit, pangea: Pangea, pragmatic: Pragmatic }[lib]
  return <List items={items} set={set} />
}

createRoot(document.getElementById("root")).render(<App />)
```

`drag.mjs`:

```js
import { build } from "esbuild"

const { chromium, webkit, devices } = await import(process.argv[2])
const out = await build({
  entryPoints: ["drag.jsx"],
  bundle: true,
  write: false,
  jsx: "automatic",
  format: "iife",
  define: { "process.env.NODE_ENV": '"production"' },
  logLevel: "error",
})
const html = `<!doctype html><meta name=viewport content="width=device-width"><div id=root></div><script>${out.outputFiles[0].text.replaceAll("</script", "<\\/script")}</script>`
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function open(engine, lib, options) {
  const browser = await engine.launch()
  const page = await (await browser.newContext(options)).newPage()
  page.on("pageerror", (e) => console.log("pageerror", lib, e.message.slice(0, 200)))
  await page.route("http://probe.test/**", (r) => r.fulfill({ contentType: "text/html", body: html }))
  await page.goto(`http://probe.test/?lib=${lib}`)
  await page.waitForSelector("#s1")
  return { browser, page }
}
const state = (page) =>
  page.evaluate(() => ({ ...window.log, scroll: document.querySelector("ol").scrollTop }))
const center = async (page, selector) => {
  const b = await page.locator(selector).boundingBox()
  return { x: b.x + b.width / 2, y: b.y + b.height / 2 }
}

async function mouse(engine, name, lib) {
  const { browser, page } = await open(engine, lib, {})
  const a = await center(page, "#s1 [data-handle]")
  const b = await center(page, "#s3 [data-handle]")
  await page.mouse.move(a.x, a.y)
  await page.mouse.down()
  for (let i = 1; i <= 20; i++) {
    await page.mouse.move(a.x, a.y + ((b.y - a.y + 5) * i) / 20)
    await sleep(20)
  }
  await sleep(200)
  await page.mouse.up()
  await sleep(600)
  console.log(name, lib, "mouse", (await state(page)).order)
  await browser.close()
}

async function keyboard(lib) {
  const { browser, page } = await open(chromium, lib, {})
  await page.focus("#s1 [data-handle]")
  for (const key of ["Space", "ArrowDown", "ArrowDown", "Space"]) {
    await page.keyboard.press(key)
    await sleep(400)
  }
  const s = await state(page)
  console.log("chromium", lib, "keyboard", JSON.stringify({ order: s.order, pageKeys: s.pageKeys, said: s.said }))
  await browser.close()
}

// Real touch input through the DevTools protocol, so the browser can scroll or start a drag.
async function touch(lib, from, dy, holdMs) {
  const { browser, page } = await open(chromium, lib, devices["Pixel 7"])
  const cdp = await page.context().newCDPSession(page)
  const a = await center(page, from)
  const send = (type, y) =>
    cdp.send("Input.dispatchTouchEvent", { type, touchPoints: type === "touchEnd" ? [] : [{ x: a.x, y }] })
  await send("touchStart", a.y)
  await sleep(holdMs)
  for (let i = 1; i <= 20; i++) {
    await send("touchMove", a.y + (dy * i) / 20)
    await sleep(20)
  }
  await sleep(300)
  await send("touchEnd")
  await sleep(700)
  const s = await state(page)
  console.log("chromium-touch", lib, from, `dy=${dy} hold=${holdMs}ms`, "order:", s.order, "scroll:", s.scroll)
  await browser.close()
}

for (const lib of ["kit", "pangea", "pragmatic"]) {
  await mouse(chromium, "chromium", lib)
  await mouse(webkit, "webkit", lib)
  await keyboard(lib)
  await touch(lib, "#s1 [data-handle]", 135, 0)
  await touch(lib, "#s1 [data-handle]", 135, 800)
  await touch(lib, "#s6", -200, 0)
}
```

`probe-tmp/index.html`:

```html
<!doctype html>
<html lang="en" class="dark">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>probe</title>
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="./main.tsx"></script>
  </body>
</html>
```

`probe-tmp/vite.config.ts`:

```ts
import { dirname, join } from "node:path"
import { fileURLToPath } from "node:url"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

const here = dirname(fileURLToPath(import.meta.url))

export default defineConfig({
  root: here,
  plugins: [react()],
  build: { outDir: join(here, "dist"), emptyOutDir: true },
})
```

`probe-tmp/main.tsx`:

```tsx
import { ChakraProvider } from "@chakra-ui/react"
import { flushSync } from "react-dom"
import { createRoot } from "react-dom/client"
import "../src/ui/fonts.css"
import { Slide } from "../src/presentations/Slide"
import { system } from "../src/ui/theme"

const q = new URLSearchParams(location.search)
const deck = q.get("deck") ?? "text"
const n = Number(q.get("n") ?? 11)
const width = Number(q.get("w") ?? 200)
const wrap = q.get("wrap") ?? "none"

const list = {
  type: "list",
  items: ["One goal that fits one session", "The files the Agent will need", "How to check it"],
}
const text = { type: "text", lead: "A lead line for the slide", text: "A longer text ".repeat(12) }
const cards = {
  type: "cards",
  cards: ["One", "Two", "Three"].map((title) => ({ title, text: "A short card text here." })),
}
const table = {
  type: "table",
  head: ["Kind", "When", "Who"],
  rows: [1, 2, 3, 4].map((r) => [`Row ${r}`, "Always", "A Person"]),
}
const flow = (i: number) => ({
  type: "diagram",
  source: `flowchart LR\n  A[Idea ${i}] --> B[Plan]\n  B --> C[Tickets]\n  C --> D[Agent]\n  D --> E{Checks pass?}\n  E -->|yes| F[Merged]\n  E -->|no| D`,
})

// biome-ignore lint/suspicious/noExplicitAny: throwaway probe
async function slides(): Promise<any[]> {
  const content = (i: number, ...columns: unknown[][]) => ({
    id: `s${i}`,
    layout: "content",
    title: `Slide number ${i + 1}`,
    columns: columns.map((c, x) => c.map((p, y) => ({ id: `p${i}-${x}-${y}`, ...(p as object) }))),
  })
  if (deck === "real") {
    const real = (await (await fetch("/real/slides.json")).json()).slides
    return Array.from({ length: n }, (_, i) => ({ ...real[i % real.length], id: `s${i}`, copy: i }))
  }
  const images: string[] = deck === "images" ? await (await fetch("/real/images.json")).json() : []
  return Array.from({ length: n }, (_, i) => {
    if (deck === "images") {
      const image = { type: "image", src: images[i % images.length], alt: "An image" }
      return content(i, [list], [image])
    }
    if (deck === "diagrams") return content(i, [flow(i)])
    return content(i, ...[[[list], [text]], [[cards]], [[table]]][i % 3])
  })
}

declare global {
  interface Window {
    probe?: Record<string, unknown>
  }
}

const frames = () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))

async function run() {
  const data = await slides()
  let longTasks = 0
  if (PerformanceObserver.supportedEntryTypes.includes("longtask"))
    new PerformanceObserver((l) => {
      for (const e of l.getEntries()) longTasks += e.duration
    }).observe({ type: "longtask" })
  const style =
    wrap === "cv"
      ? { contentVisibility: "auto" as const, containIntrinsicSize: `${width}px ${(width * 9) / 16}px` }
      : {}
  const host = document.getElementById("root") as HTMLElement
  if (wrap === "hidden") host.style.display = "none"
  const root = createRoot(host)
  const start = performance.now()
  flushSync(() =>
    root.render(
      <ChakraProvider value={system}>
        <ol style={{ listStyle: "none", margin: 0, padding: 0, width }}>
          {data.map((slide, i) => (
            <li key={slide.id} style={{ marginBottom: 8, ...style }}>
              <Slide
                slide={slide}
                presentationTitle="A probe presentation"
                number={i + 1}
                total={data.length}
                plainLinks
                // A query per slide, so each slide has its own decoded image as a real deck would.
                imageUrl={(name) => `/real/images/${name}?s=${slide.id}`}
              />
            </li>
          ))}
        </ol>
      </ChakraProvider>,
    ),
  )
  const commit = performance.now() - start
  await frames()
  const painted = performance.now() - start
  const diagrams = data.flatMap((s) => (s.columns ?? []).flat()).filter((p) => p.type === "diagram")
  const done = () =>
    [...document.images].every((i) => i.complete) &&
    document.querySelectorAll("li svg").length >= diagrams.length
  while (!done() && performance.now() - start < 60000) await new Promise((r) => setTimeout(r, 10))
  await document.fonts.ready
  await frames()
  const ready = performance.now() - start
  await new Promise((r) => setTimeout(r, 500))
  const ids = [...document.querySelectorAll("li svg [id]")].map((e) => e.id)
  window.probe = {
    commit,
    painted,
    ready,
    longTasks,
    nodes: document.getElementsByTagName("*").length,
    images: document.images.length,
    svgs: document.querySelectorAll("li svg").length,
    svgIds: ids.length,
    svgDuplicateIds: ids.length - new Set(ids).size,
    fit: [...document.querySelectorAll<HTMLElement>('li [style*="--"]')]
      .slice(0, 6)
      .map((e) => e.getAttribute("style")),
  }
}
void run()
```

`probe-tmp/measure.mjs`:

```js
import { execFileSync } from "node:child_process"
import { chromium, webkit } from "@playwright/test"

const base = process.argv[2]
const median = (xs) => xs.toSorted((a, b) => a - b)[Math.floor(xs.length / 2)]

async function once(engine, throttle, query) {
  const browser = await engine.launch()
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
  let cdp
  if (engine === chromium) {
    cdp = await page.context().newCDPSession(page)
    await cdp.send("Performance.enable")
    await cdp.send("Emulation.setCPUThrottlingRate", { rate: throttle })
  }
  await page.goto(`${base}/?${query}`)
  await page.waitForFunction(() => window.probe, null, { timeout: 90000 })
  const out = await page.evaluate(() => window.probe)
  if (cdp) {
    const { metrics } = await cdp.send("Performance.getMetrics")
    const m = Object.fromEntries(metrics.map((x) => [x.name, x.value]))
    out.heapMB = m.JSHeapUsedSize / 1048576
    out.layoutMs = m.LayoutDuration * 1000
    out.styleMs = m.RecalcStyleDuration * 1000
    out.scriptMs = m.ScriptDuration * 1000
    // Resident memory of this browser's renderer and GPU processes.
    const session = await browser.newBrowserCDPSession()
    const { processInfo } = await session.send("SystemInfo.getProcessInfo")
    const pids = processInfo.filter((p) => p.type !== "browser").map((p) => p.id)
    const rss = execFileSync("ps", ["-o", "rss=", "-p", pids.join(",")]).toString()
    out.rssMB = rss.trim().split("\n").reduce((a, b) => a + Number(b), 0) / 1024
  }
  await browser.close()
  return out
}

async function report(name, engine, throttle, query) {
  const runs = []
  for (let i = 0; i < 3; i++) runs.push(await once(engine, throttle, query))
  const out = { name, throttle, query }
  for (const [k, v] of Object.entries(runs[0]))
    out[k] = typeof v === "number" ? Math.round(median(runs.map((r) => r[k]))) : v
  if (!query.includes("wrap=")) delete out.fit
  console.log(JSON.stringify(out))
}

for (const throttle of [1, 4])
  for (const deck of ["text", "images", "diagrams", "real"])
    for (const n of [1, 11, 40]) await report("chromium", chromium, throttle, `deck=${deck}&n=${n}`)
for (const deck of ["text", "images", "diagrams", "real"])
  for (const n of [1, 11, 40]) await report("webkit", webkit, 1, `deck=${deck}&n=${n}`)
for (const wrap of ["none", "cv", "hidden"])
  for (const deck of ["text", "diagrams", "real"])
    await report("chromium-wrap", chromium, 4, `deck=${deck}&n=40&wrap=${wrap}`)
```
