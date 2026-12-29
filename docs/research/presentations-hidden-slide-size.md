# A hidden slide's size, and what the slide fit does with it

Research for map ticket gx:presentations-change-by-chat/08 (claim C28). Code read at `ac2718da4`.
Browser checks ran on 2026-12-29, Chromium through `playwright-cli`, scenario `presentations`,
presentation `gx:epic`, window 1280×800.

## Short answer

- C28 is **true for `display: none`**: every size reads 0. It is **not true for `visibility: hidden`**,
  which keeps every size.
- gx web's tab switch does **neither**: it removes the view that is not shown. A slide that is removed
  cannot be measured wrong, and it is measured again when it is drawn.
- A slide kept in the page with `display: none` gets `--t: 1` and `--k: 1` on any new fetch, even of an
  unchanged presentation. It keeps them when it shows, so a full slide is cut off.
- Recommendation: draw the slides only while the "Slides" tab shows. `useSlideFit` then needs no change.

## How a tab hides a view today

The nearest existing control is `ViewSwitch` (`webui/src/page/stepped/ViewSwitch.tsx`). Its callers
render only the chosen view:

- `webui/src/stepped/SteppedPage.tsx`: `{view === "slices" && slices?.content}`,
  `{view !== "status" && view !== "slices" && <DesignChat …/>}` and `{view === "status" && status}`.
- `webui/src/agents/AgentChat.tsx`: `{questions ? <CardSheet/> : <ChatMessages/>}`.

One part is kept and hidden instead: the message box, "Hidden, not unmounted, so the draft stays"
(`webui/src/agents/SessionView.tsx`). A slide holds no typed text, so that reason does not apply.

The chat prototype also removed the slides on the chat tab (`{tabs?.on && …tabs.node}` in
`SessionView.tsx` on `prototype/presentations-chat-beside-slides`, `d7e70e636`).

The presentation page itself already redraws the slide often: `Slide` is keyed by the slide number, and
full screen draws it in another place (`webui/src/presentations/PresentationPage.tsx`).

## Sizes of a hidden slide

Measured on the slide that was already drawn and fitted. "root" is the slide's grid (`clientWidth`,
`clientHeight`, `scrollWidth`, `scrollHeight`).

| Slide 11 (full text) | visible | `visibility: hidden` | `display: none` | shown again |
| --- | --- | --- | --- | --- |
| title `offsetHeight` / `offsetTop` | 62 / 56 | 62 / 56 | 0 / 0 | 62 / 56 |
| root | 1280,720,1280,720 | same | 0,0,0,0 | same as visible |
| column client height / scroll height | 479 / 479 | 479 / 479 | 0 / 0 | 479 / 479 |
| column width (client, scroll) | 1136, 1136 | same | 0, 0 | 1136, 1136 |
| last part's `offsetTop + offsetHeight` | 476 | 476 | 0 | 476 |
| canvas scale | 0.665 | 0.665 | `scale(0)` | 0.665 |

Slides 1 (opening), 2 and 5 behave the same way. The sizes are right again when the slide shows, with no
new measure.

## What the fit writes while the slide is hidden

With all sizes 0, `fitSlide` (`webui/src/presentations/useSlideFit.ts`, `fit.ts`) does this:

- `--t`: `title.offsetHeight <= 240` (or, on an opening slide, `0 <= 608` and `0 <= 0`) is true at once,
  so it writes `1`.
- `--k`: `0 > 0 + 1` is false, so nothing "overflows". Each column's fill is `0 / 0 = NaN`, and
  `NaN < 0.65` is false, so it does not grow either. It writes `1`. (Read from the code, not run: a slide
  whose columns are all empty would get 1.4.)

Measured in the running app, with the real hook:

| Case | written while hidden | right values (visible) | after showing |
| --- | --- | --- | --- |
| Slide 11, same version fetched again | `--t 1`, `--k 1` | `--t 1`, `--k 0.78` | stays 1 / 1; column scroll height 901 in 479 |
| Slide 2 (large text), same version | `--k 1` | `--k 1.2` | stays 1; text is smaller than it should be |
| Slide 2, new version with more text and a long title | `--t 1`, `--k 1` | `--t 0.96`, `--k 0.48` | stays 1 / 1; column scroll height 901 in 295 |
| Opening slide, new version with a long title | `--t 1` | `--t 0.72` | stays 1; title height 1061, top -232 |
| Slide 11 first drawn while hidden | `--t 1`, `--k 1` | `--k 0.78` | stays 1 / 1; cut off |

An unchanged presentation is enough: each fetch parses new objects, so `slide` changes identity and the
effect runs again (`useFetched.ts`, the deps of `useSlideFit`).

How the "new version" was made: the page has no live update yet. A probe patch (not committed) added
`refetchOnFocus: true` to the page's `useFetched`, and `page.route` changed the server's answer.

## What measures again today

`useSlideFit` runs from a layout effect with deps `[root, slide, drawn]`, and once more when
`loadSlideFonts()` resolves. `drawn` changes when a diagram or an image is drawn. There is no
`ResizeObserver` and no `resize` listener in the fit.

| Event | `ResizeObserver` on the slide root | on the outer box | window `resize` | fit writes |
| --- | --- | --- | --- | --- |
| hide (`display: none`) | fires | fires | no | none |
| show | fires | fires | no | none |
| window 1280 → 1100 | does not fire | fires | fires | none |

The only observer today is in `SlideFrame.tsx`, on the outer box. It sets the canvas scale (0 while
hidden, right again on show). Its state change does not re-render the slide's content, and nothing calls
the fit.

The slide root is a fixed 1280×720 canvas, so an observer on it would fire only when the slide is hidden
or shown.

## The spec sentence

"The slide fit does not measure a slide that has no size, and measures again when the slide gets one."

As a behaviour it is right for a slide that stays in the page and is hidden: skipping and measuring again
would fix every row above. It is not needed, and not enough to build from:

- It does not say how the "Slides" tab hides the slides, which decides whether there is a problem at all.
- It invites a size check and an observer in `useSlideFit` for a state the tab layout does not have to
  create.

Replace it with this, next to the tabs rule in the spec:

> On a phone and an upright tablet the slides are in the page only while the "Slides" tab shows, as the
> views of today's tab switch are. Opening the tab draws the current slide and fits it. A new version that
> arrives on another tab is kept, and is fitted when "Slides" opens. A drawn slide is never hidden with
> `display: none`, so the slide fit does not change.

Points for the builder:

- A diagram is drawn again and an image is asked for again on each return to the tab, as when paging today.
- The slide number is in `?n=`, and the changed-slide state belongs to the page, so both outlive the tab.
  A slide must not count as seen while the slides are not drawn.
- The page's key handler lives in the page, not in the slide, so "keys do nothing while the slides are
  behind a tab" still needs its own check.
- A page test can assert that the slide is not in the page on the "Chat" tab. The new e2e flow can save a
  longer slide while on "Chat" at 390 px, open "Slides" and check that the column does not overflow.

If a later design must keep a hidden slide in the page, the rule needs both halves: write nothing while
`root.clientHeight` is 0 (the search writes `--t` and `--k` as it goes, so the check comes first), and
observe the root with a `ResizeObserver` to measure when it shows. That is more code than not drawing it.

## Claim list

All read or run at `ac2718da4`, unless another commit is named.

| # | Claim | Proof |
| --- | --- | --- |
| 1 | With `display: none` on an ancestor, every size the fit reads is 0 | probe, `displayNone` |
| 2 | With `visibility: hidden` the sizes are unchanged | probe, `visibilityHidden` |
| 3 | gx web's tab switch renders only the chosen view | `SteppedPage.tsx`, `AgentChat.tsx` |
| 4 | A fit of a zero-size slide writes `--t 1` and `--k 1` | probe, `hiddenAfter…` and `mounted hidden`; `fit.ts` |
| 5 | Showing the slide restores the sizes but does not fit again | probe, `shownAfter…`, `onShow.writes` = 0 |
| 6 | A refetch of an unchanged presentation fits again | probe, `hiddenAfterSameVersion` |
| 7 | A window resize does not fit again | probe, `onWindowResize.writes` = 0; `useSlideFit.ts` |
| 8 | A `ResizeObserver` on the slide root fires on hide and on show, not on a window resize | probe, `onHide`, `onShow`, `onWindowResize` |
| 9 | A slide drawn while visible is fitted right | probe, `visible`, `newVersionVisible`, `remounted` |
| 10 | The prototype removed the slides on the chat tab | `SessionView.tsx` at `d7e70e636` |

Not checked: a real phone, and Safari (WebKit).

## Probe commands

`--web-build` is needed in a fresh worktree: without it the fixture served "This build has no web UI",
though the `gx-ui-check` doc says `start` builds a missing UI. Filed as gx:follow-ups/3011.

```
WT=<a worktree of this branch>
pnpm -C "$WT/webui" install --frozen-lockfile
```

Temporary probe patch in `webui/src/presentations/PresentationPage.tsx` (revert after):
`{ id: address },` → `{ id: address, refetchOnFocus: true },`

```
go -C "$WT" run ./testutil/gxfixture --web-build start presentations   # in the background; prints the pid
cd "$WT" && go run ./testutil/gxfixture open <pid>
```

Save the script below as `$WT/.playwright-cli/probe.js`, then:

```
cd "$WT" && playwright-cli --raw -s=<browser_session> run-code --filename="$WT/.playwright-cli/probe.js"
cd "$WT" && playwright-cli -s=<browser_session> close
cd "$WT" && go run ./testutil/gxfixture stop <pid>
```

```js
async (page) => {
  const base = new URL(page.url()).origin
  const address = "gx%3Aepic"
  await page.setViewportSize({ width: 1280, height: 800 })

  // "New version": the next show answer gets a long title and the dense slide's columns on every slide.
  let changed = false
  await page.route("**/v1/presentations/show?**", async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    if (changed) {
      const dense = body.slides[10]
      body.slides = body.slides.map((s, i) =>
        i === 0
          ? { ...s, title: "A very long opening title that needs many lines ".repeat(6) }
          : { ...s, title: "A much longer slide title than before, ".repeat(5), columns: dense.columns },
      )
    }
    await route.fulfill({ response, json: body })
  })

  const frames = () =>
    page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))))

  const read = () =>
    page.evaluate(() => {
      const box = document.querySelector('[data-mock-part^="slide-"]')
      const frame = box.firstElementChild
      const canvas = frame.firstElementChild
      const root = canvas.firstElementChild
      const title = root.querySelector("h1, h2")
      const columns = [...root.querySelectorAll('[data-testid="slide-column"]')]
      return {
        t: root.style.getPropertyValue("--t"),
        k: root.style.getPropertyValue("--k"),
        scale: canvas.style.transform,
        frameClientWidth: frame.clientWidth,
        titleOffsetHeight: title.offsetHeight,
        titleOffsetTop: title.offsetTop,
        root: [root.clientWidth, root.clientHeight, root.scrollWidth, root.scrollHeight],
        columns: columns.map((c) => ({
          client: [c.clientWidth, c.clientHeight],
          scroll: [c.scrollWidth, c.scrollHeight],
          lastBottom: c.lastElementChild
            ? c.lastElementChild.offsetTop + c.lastElementChild.offsetHeight
            : null,
        })),
      }
    })

  const open = async (n) => {
    await page.goto(`${base}/#/presentations`)
    await page.getByRole("heading", { name: "Presentations" }).first().waitFor()
    await page.goto(`${base}/#/presentations/${address}?n=${n}`)
    await page.locator(`[data-mock-part="slide-${n}"] h1, [data-mock-part="slide-${n}"] h2`).waitFor()
    await page.evaluate(() => document.fonts.ready)
    await page.waitForTimeout(800)
  }

  // Counts fit writes (style changes on the slide root) and size callbacks.
  const watch = () =>
    page.evaluate(() => {
      const box = document.querySelector('[data-mock-part^="slide-"]')
      const frame = box.firstElementChild
      const root = frame.firstElementChild.firstElementChild
      const w = { writes: 0, rootResize: 0, frameResize: 0, windowResize: 0 }
      window.__w = w
      new MutationObserver((l) => (w.writes += l.length)).observe(root, { attributeFilter: ["style"] })
      new ResizeObserver(() => w.rootResize++).observe(root)
      new ResizeObserver(() => w.frameResize++).observe(frame)
      window.addEventListener("resize", () => w.windowResize++)
    })
  const counts = async () => {
    const c = await page.evaluate(() => ({ ...window.__w }))
    await page.evaluate(() => Object.keys(window.__w).forEach((k) => (window.__w[k] = 0)))
    return c
  }

  const setHidden = async (style) => {
    await page.evaluate((style) => {
      const box = document.querySelector('[data-mock-part^="slide-"]')
      box.style.display = style.display ?? ""
      box.style.visibility = style.visibility ?? ""
    }, style)
    await frames()
    await page.waitForTimeout(300)
  }

  const refetch = async () => {
    const done = page.waitForResponse("**/v1/presentations/show?**")
    await page.evaluate(() => window.dispatchEvent(new Event("focus")))
    await done
    await frames()
    await page.waitForTimeout(500)
  }

  const out = {}
  for (const n of [1, 2, 5, 11]) {
    changed = false
    await open(n)
    const r = (out[`slide ${n}`] = {})
    r.visible = await read()
    await watch()
    await frames()
    await counts()

    await setHidden({ visibility: "hidden" })
    r.visibilityHidden = await read()
    await setHidden({})
    await counts()

    await setHidden({ display: "none" })
    r.displayNone = await read()
    r.onHide = await counts()

    await setHidden({})
    r.shownNoChange = await read()
    r.onShow = await counts()

    await setHidden({ display: "none" })
    await refetch()
    r.hiddenAfterSameVersion = await read()
    await setHidden({})
    r.shownAfterSameVersion = await read()

    changed = true
    await setHidden({ display: "none" })
    await refetch()
    r.hiddenAfterNewVersion = await read()
    await setHidden({})
    r.shownAfterNewVersion = await read()
    await counts()

    // A window resize after showing: does it measure again?
    await page.setViewportSize({ width: 1100, height: 800 })
    await frames()
    await page.waitForTimeout(400)
    r.afterWindowResize = await read()
    r.onWindowResize = await counts()
    await page.setViewportSize({ width: 1280, height: 800 })

    // The same new version measured while visible: the right answer.
    await refetch()
    r.newVersionVisible = await read()
  }

  // A slide mounted while hidden (paging from a hidden slide box).
  changed = false
  await open(10)
  await setHidden({ display: "none" })
  await page.keyboard.press("l")
  await page.waitForTimeout(800)
  const paged = (out["mounted hidden: slide 11"] = { hidden: await read() })
  await setHidden({})
  paged.shown = await read()
  // Full screen mounts the slide anew, which is a fresh visible measure.
  await page.getByRole("button", { name: "Full screen" }).click()
  await page.waitForTimeout(800)
  paged.remounted = await page.evaluate(() => {
    const root = document.querySelector("h2").parentElement
    return { t: root.style.getPropertyValue("--t"), k: root.style.getPropertyValue("--k") }
  })
  await page.keyboard.press("Escape")
  await page.unroute("**/v1/presentations/show?**")
  return JSON.stringify(out)
}
```
