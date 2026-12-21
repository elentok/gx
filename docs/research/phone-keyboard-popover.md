# Phone keyboard and popover (ticket gx:model-select/06, claim C28)

Claim C28: on a phone, a popover sized to the visual viewport stays fully visible above the
on-screen keyboard.

## Verdict

- **C28: NOT VERIFIED with a real keyboard.** Headless Chromium (playwright-cli) cannot open an iOS
  keyboard, and it has no keyboard that shrinks only the visual viewport.
- What the run did show, with a synthetic stand-in: when the visual viewport reports 508px
  while the layout viewport stays 844px, today's session model popover is 567px tall and is NOT
  fully visible (bottom 575 > 508). The same popover capped at `visualViewport.height - 16` (492px)
  IS fully inside the visual viewport (top 8, bottom 500). So the geometry of the claim holds
  **if the browser reports the keyboard through `visualViewport.height`**. Whether real iOS Safari
  reports it that way, and what its `offsetTop` does while the page scrolls, was not tested.
- Proof wording suggestion: "Not verified on a real keyboard. Headless Chromium at 390x844 with
  `visualViewport.height` overridden to 508 showed a popover capped at the visual viewport height
  fits (8..500); the uncapped one overflows by 67px. Needs a real iPhone check."

## Setup of the run

- Worktree built with `gx brief web-build`; fixture `composer-states` (idle chat `#/agents/<id>`
  for "idle chat") and `chat-draft` (`#/chat-drafts/<id>`), one at a time, each stopped by pid.
- Browser: `playwright-cli`, plain Chromium, desktop engine, viewport 390x844 (`resize 390 844`).
  No touch or mobile emulation, no CDP device-metrics override.
- `playwright-cli` sessions are tied to the cwd: run every `playwright-cli -s=<session>` call from
  the worktree directory that `gxfixture open` ran in, or it says "browser is not open".

## Emulations used, and what each is

- **A. Real viewport shrink**: `page.setViewportSize({390, 508})`. Both layout and visual viewport
  become 508px. This is the Android "resizes content" keyboard, NOT iOS.
- **B. Synthetic iOS-like**: layout viewport stays 844, and `Object.defineProperty(window.visualViewport,
  "height", { get: () => 508 })` plus a dispatched `resize` event on `visualViewport`. This only
  feeds the page a number. It is not a keyboard: no focus scroll, no `offsetTop` change, no real
  keyboard animation.
- Neither opened a keyboard. The filter field had real focus (`INPUT`) in the C runs, which is the
  condition that would open one on a phone.

## Today's code: visualViewport use

`rg visualViewport webui/src` (non-test hits):

- `ui/modal/useVisualViewportHeight.ts` (BottomSheet height and overlay follow the visual viewport)
- `ui/command-menu/useMenuRoom.ts` (CommandMenu caps its height at the room to the visual viewport edge)
- `page/useKeyboardOpen.ts` (keyboard = `innerHeight - vv.height * vv.scale >= 150` and a text field has focus)
- `page/useFillHeight.ts`, `ui/top-bar/StickyTopContainer.tsx`, `shell/ConfirmHost.tsx`
- NOT used in `shell/ModelPickerHost.tsx` or `design/ChatDraftSettings.tsx`.

## Session model popover (`ModelPickerHost.tsx`, anchored)

Idle chat at 390x844, opened from the composer "Opus" button:

- Settled, no keyboard: popover top 85, bottom 652, 567px tall, inside the viewport. Its CSS cap is
  `maxH: min(680px, calc(100dvh - 160px))` (`dvh` is the layout viewport, not the visual one).
  Positioning is Zag/floating-ui `fitViewport` with `overflowPadding: 8`.
- The Filter field (`input[name=model-filter]`) is focused on a click (and by `ref={focusFirst}`).
- **A (viewport 390x508)**: popover top 8, bottom 356, 348px tall, `maxHeight` 348px. Fits. The form
  scrolls inside; the footer (Cancel, Switch) sits at y=565, below the popover bottom, so it is
  reached by scrolling inside the popover, not sticky.
- **B (synthetic vv 508, layout 844)**: popover shifted to top 8 and bottom 575. It stayed 567px
  tall (maxHeight still 680px). Bottom is 67px below the visual viewport. Switch button bottom 565
  is below 508. So under an iOS-like report the footer is hidden by the keyboard.
- **C2 (B plus a cap of `vv.height - 16`)**: popover top 8, bottom 500, 492px, inside the visual
  viewport. Inner form scrolls (scrollH 565, clientH 490). The Switch button is inside the scroll
  area, not visible until scrolled.
- Side finding: the popover re-positions itself on a `visualViewport` resize (it moved from top 85
  to top 8), but does not shrink. A first measurement taken while it animates in is wrong (it read
  bottom 931); wait about 600ms.

## Draft popover (`DraftLaunchPicker`, `ChatDraftSettings.tsx`)

Chat draft page at 390x844, trigger "Chat settings":

- It holds three native `<select>`s (Harness, Model, Effort) and no text field. No filter. On iOS a
  select opens a native wheel, not the text keyboard. A composer field (Brief) is the only
  text field on the page.
- Opened, no keyboard: top 158, bottom 414, 256px tall. Under the synthetic vv 508 and under the
  real 390x508 resize it stayed top 158, bottom 414: inside both. Small popovers like this fit
  without any visual-viewport code. This run did not focus the Brief field first, so it did not
  show whether focus plus the keyboard moves the popover.
- Width is `min(320px, calc(100vw - 32px))`; it has no height cap.

## What was NOT shown

- A real keyboard of any kind, iOS Safari's focus scroll, `visualViewport.offsetTop` changes, or
  the keyboard's animation. Real behavior on a phone is untested.
- Mobile/touch emulation (`isMobile`) and WebKit were not used.
- The draft popover with the Brief field focused.

## Probe commands

```sh
SCRATCH=<scratchpad dir>      # holds fx.env and the probe-*.js files below
WT=<worktree of branch research/phone-keyboard-popover>
cd "$WT"
gx brief web-build
go run ./testutil/gxfixture --env composer-states > "$SCRATCH/fx.env"   # background shell call
# read GXF_PID, GXF_WEB_URL and the idle chat's page from $SCRATCH/fx.env (the session whose name is "idle chat")
go run ./testutil/gxfixture open <pid>
playwright-cli -s=wt resize 390 844            # from $WT, the session is cwd-scoped
playwright-cli -s=wt goto "<web_url>#/agents/<idle chat id>"
playwright-cli -s=wt run-code --filename="$SCRATCH/probe-open.js"
playwright-cli --raw -s=wt run-code --filename="$SCRATCH/probe-kbd.js"
playwright-cli --raw -s=wt run-code --filename="$SCRATCH/probe-cap.js"
go run ./testutil/gxfixture stop <pid>
go run ./testutil/gxfixture --env chat-draft > "$SCRATCH/fx2.env"       # background shell call
go run ./testutil/gxfixture open <pid>
playwright-cli -s=wt resize 390 844
playwright-cli -s=wt goto "<web_url>#/chat-drafts/<id>"
playwright-cli --raw -s=wt run-code --filename="$SCRATCH/probe-draft.js"
go run ./testutil/gxfixture stop <pid>
playwright-cli -s=wt close
```

`probe-open.js` (opens the model popover, measures once; the result of the first read was taken mid-animation):

```js
async page => {
  await page.getByRole('button', { name: 'Opus' }).first().click()
  await page.getByRole('dialog', { name: 'Switch model' }).waitFor()
  return 'opened'
}
```

`probe-kbd.js` (the `measure` helper is shared with the later scripts; A and B emulations):

```js
async page => {
  const measure = () => page.evaluate(() => {
    const dlg = document.querySelector('[role=dialog][aria-label="Switch model"]')
    const vv = window.visualViewport
    const r = dlg && dlg.getBoundingClientRect()
    const a = document.activeElement
    const filter = dlg && dlg.querySelector('input')
    const fr = filter && filter.getBoundingClientRect()
    const btns = dlg ? [...dlg.querySelectorAll('button')].map(b => ({ t: (b.textContent || '').trim().slice(0, 12), bottom: Math.round(b.getBoundingClientRect().bottom) })).filter(b => b.t === 'Switch' || b.t === 'Cancel') : []
    return {
      inner: [window.innerWidth, window.innerHeight],
      vv: { h: vv.height, top: vv.offsetTop, scale: vv.scale },
      popover: r && { top: Math.round(r.top), bottom: Math.round(r.bottom), h: Math.round(r.height) },
      maxHeight: dlg && getComputedStyle(dlg).maxHeight,
      active: a && (a.tagName + ' ' + (a.getAttribute('aria-label') || a.name || '')),
      filterBottom: fr && Math.round(fr.bottom),
      footerButtons: btns,
      fullyInsideVisualViewport: r ? (r.top >= vv.offsetTop && r.bottom <= vv.offsetTop + vv.height) : null,
    }
  })
  const settle = () => page.waitForTimeout(600)
  const out = {}
  await settle()
  out.A0_open_settled = await measure()
  await page.setViewportSize({ width: 390, height: 508 })
  await settle()
  out.A1_viewport_resized_390x508 = await measure()
  await page.setViewportSize({ width: 390, height: 844 })
  await settle()
  out.A2_restored = await measure()
  await page.evaluate(() => {
    const vv = window.visualViewport
    Object.defineProperty(vv, 'height', { get: () => 508, configurable: true })
    vv.dispatchEvent(new Event('resize'))
  })
  await settle()
  out.B1_synthetic_vv_508_layout_844 = await measure()
  await page.evaluate(() => { delete window.visualViewport.height; window.visualViewport.dispatchEvent(new Event('resize')) })
  return JSON.stringify(out, null, 1)
}
```

`probe-cap.js` (filter focus, synthetic vv 508, then a vv-sized cap):

```js
async page => {
  const measure = () => page.evaluate(() => {
    const dlg = document.querySelector('[role=dialog][aria-label="Switch model"]')
    const vv = window.visualViewport
    const r = dlg.getBoundingClientRect()
    const form = dlg.querySelector('form')
    const a = document.activeElement
    const sw = [...dlg.querySelectorAll('button')].find(b => (b.textContent || '').trim() === 'Switch')
    const sr = sw.getBoundingClientRect()
    const fr = form.getBoundingClientRect()
    return {
      inner: [window.innerWidth, window.innerHeight],
      vvH: vv.height,
      active: a.tagName + ' ' + (a.getAttribute('aria-label') || ''),
      popover: { top: Math.round(r.top), bottom: Math.round(r.bottom), h: Math.round(r.height) },
      formScroll: { scrollH: form.scrollHeight, clientH: form.clientHeight },
      switchButtonBottom: Math.round(sr.bottom),
      switchButtonVisible: sr.bottom <= Math.min(fr.bottom, vv.offsetTop + vv.height),
      popoverInsideVv: r.top >= vv.offsetTop && r.bottom <= vv.offsetTop + vv.height,
    }
  })
  const settle = () => page.waitForTimeout(600)
  const out = {}
  await page.getByRole('searchbox', { name: 'Filter models' }).click()
  await settle()
  out.C0_filter_focused_390x844 = await measure()
  await page.evaluate(() => {
    const vv = window.visualViewport
    Object.defineProperty(vv, 'height', { get: () => 508, configurable: true })
    vv.dispatchEvent(new Event('resize'))
  })
  await settle()
  out.C1_filter_focused_synthetic_vv508 = await measure()
  await page.evaluate(() => {
    const dlg = document.querySelector('[role=dialog][aria-label="Switch model"]')
    dlg.style.maxHeight = (window.visualViewport.height - 16) + 'px'
  })
  await settle()
  out.C2_after_vv_sized_cap = await measure()
  await page.evaluate(() => { delete window.visualViewport.height; window.visualViewport.dispatchEvent(new Event('resize')) })
  return JSON.stringify(out)
}
```

`probe-draft.js` (draft popover; trigger "Chat settings"):

```js
async page => {
  const measure = () => page.evaluate(() => {
    const dlg = document.querySelector('[role=dialog]')
    const vv = window.visualViewport
    const r = dlg && dlg.getBoundingClientRect()
    const a = document.activeElement
    return {
      inner: [window.innerWidth, window.innerHeight],
      vvH: vv.height,
      active: a.tagName + ' ' + (a.getAttribute('aria-label') || ''),
      popover: r && { top: Math.round(r.top), bottom: Math.round(r.bottom), h: Math.round(r.height) },
      popoverInsideVv: r ? (r.top >= vv.offsetTop && r.bottom <= vv.offsetTop + vv.height) : null,
    }
  })
  const settle = () => page.waitForTimeout(600)
  const out = {}
  await page.getByRole('button', { name: 'Chat settings' }).click()
  await page.getByRole('dialog').first().waitFor()
  await settle()
  out.D0_open_390x844 = await measure()
  await page.evaluate(() => {
    const vv = window.visualViewport
    Object.defineProperty(vv, 'height', { get: () => 508, configurable: true })
    vv.dispatchEvent(new Event('resize'))
  })
  await settle()
  out.D1_synthetic_vv508 = await measure()
  await page.evaluate(() => { delete window.visualViewport.height; window.visualViewport.dispatchEvent(new Event('resize')) })
  await page.setViewportSize({ width: 390, height: 508 })
  await settle()
  out.D2_viewport_resized_390x508 = await measure()
  return JSON.stringify(out)
}
```
