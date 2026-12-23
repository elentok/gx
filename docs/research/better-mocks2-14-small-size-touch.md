# Touch on and hover off at the small sizes

Research for `gx:better-mocks2/14`, 2026-12-23. Code at `eb867451f`. `@playwright/cli` 0.1.23 with
`playwright-core` 1.65.0-alpha-2026-10-30 (both Apache-2.0), headless Chromium 157.0.8103.15. The
repo's own `@playwright/test` is 1.64.1. Fixture `mixed`, sizes 390x844 and 744x1133. Each statement
is marked **confirmed** (file:line, probe output or official page) or **inferred**.

## Short answer

- **Yes, the spec can require it.** Touch emulation gives `(hover: none)`, `(pointer: coarse)` and
  `(any-hover: none)`, on a new page and on an open one.
- There is no separate "hover off" switch. Touch emulation turns both on. Emulating the media
  features directly does nothing.
- **It is not enough for saved mocks.** A saved mock keeps the app's `@media (hover …)` and
  `(pointer …)` rules. A person who opens it with a mouse gets the mouse look: the "..." button of
  the epic card disappears. `capture.js` must settle those rules at save time.
- `gx mock look` cannot see that difference. It reported `40 ok, 0 diff` for it.

## Ways to turn touch on

The repo config pins Chromium (`.playwright/cli.config.json:3-5`). All rows are **confirmed** by
probe.

| Way | New page | Open page | hover / pointer | Limits |
| --- | --- | --- | --- | --- |
| CDP `Emulation.setTouchEmulationEnabled {enabled, maxTouchPoints}` through `context.newCDPSession(page)` in `run-code` | yes, before the first `goto` | **yes**, no reload | none / coarse | Chromium only. That page only. Gone when the session detaches |
| `browser.newContext({ hasTouch: true, ... })` in `run-code` | yes | no | none / coarse | a second context: needs `storageState`, `ignoreHTTPSErrors`, `serviceWorkers` again |
| Config `browser.contextOptions.hasTouch`, `open --config=<file>` | yes | no | none / coarse | the whole session, so desktop states too |
| `open --mobile` (Pixel 10) or `open --device="iPad Mini"` | yes | no | none / coarse | the whole session. Also `isMobile`, dpr 3 or 2, mobile user agent |
| CDP `Emulation.setEmulatedMedia` with `hover` / `pointer` features | - | - | **no change** (hover / fine) | does not work |
| `page.emulateMedia()`, `set-media` and the other `set-*` verbs | - | - | no option | documented options hold no hover or pointer |

Notes:

- `playwright-cli resize`, `gx mock save` and `gx mock look` do not turn touch on by themselves.
- Under `isMobile`, a page with no `viewport` meta lays out 980px wide (`about:blank` read
  `980x2121`). `hasTouch` alone does not do that.
- `isMobile` is not needed for the media queries.

## Does the app follow

**Confirmed** on the `mixed` fixture, `#/epics`, at both sizes:

| | mouse | touch |
| --- | --- | --- |
| `(hover: none)`, `(pointer: coarse)` | false, false | true, true |
| epic card "More actions" slot opacity (`webui/src/ui/Star.tsx:91-99`) | 0 | 1 |
| `navigator.maxTouchPoints` | 0 | what was asked (5 here; 1 with `hasTouch`) |

- Screenshots agree: the "..." button is on the phone card only with touch.
- `matchMedia` `change` events fire when CDP switches an open page, so the React hooks in
  `webui/src/useWide.ts:16-27` update with no reload. **Confirmed** for the events; the hook update
  is **inferred** from that code.
- Other users of these queries (**confirmed** by search, not each one driven): `useCoarsePointer` in
  `DevPill.tsx`, `useInlineEditor.ts`, `LargeEditor.tsx`; both hooks in `files/FileLink.tsx:13-18`
  (sheet, not hover card); CSS in `ui/theme.ts:49-51`, `epic/FoldRow.tsx:33`,
  `design/chatTimed.tsx:42`, `ui/Star.tsx`.
- `platform.ts:11` calls a Mac with `maxTouchPoints > 1` iOS. So ask for **1** touch point, or the
  app may show iOS-only UI (install mode, push reason). **Inferred** from the code and the readings.
- `ontouchstart` appears on `window` only after a navigation or reload. The app does not read it.

## What survives

All **confirmed**, for CDP on the session page, with the CDP session left attached:

| Event | Touch stays |
| --- | --- |
| a later `run-code` call, `playwright-cli reload` | yes |
| `goto` about:blank and back, another origin (`sandbox.invalid`) | yes |
| `resize`, `setViewportSize`, full page screenshot, `emulateMedia` | yes |
| `gx mock save` (all its steps) | yes |
| a new page in the same context (the mock page of `look.js:137`) | **no** |
| `cdp.detach()` | **no** (`ontouchstart` stays until a reload) |
| `playwright-cli close` | no |

One trap: a second CDP session that sends `enabled: false` wins only until the next navigation. Then
the first session's `enabled: true` comes back. So gx must keep **one** session and detach it. A
session kept as a property of `page` survives between `run-code` calls and can be detached later.

## Saved mock page

- **Save works with touch on.** `gx mock save` of three states (two sizes and one open menu) passed
  with no code change. Its render check showed the "..." button.
- **Viewing loses it.** The same file, shot by `gx mock shot` in a browser without touch, shows no
  "..." button. The file holds 19 `@media (hover|pointer …)` conditions per state. The stored mock is
  opened in the person's own browser, so the person's pointer decides (**inferred** for the person;
  confirmed for a mouse browser).
- **Trial fix, not committed.** In `capture.js`, replace each `(hover…)` and `(pointer…)` feature of a
  `CSSMediaRule` with an always-true or always-false width test, as `matchMedia` answers at capture
  time. The re-saved mock had none of those features left, and a mouse browser showed the "..."
  button. The trial covered `@media` rules only. `sheet.media` and `@import` media
  (`capture.js:143,179`) need the same.
- This is the same idea `capture.js:40-44,108-111` already uses for hover and focus.

## Hover and focus capture

- Touch emulation does **not** stop `:hover`. After `hover()` or `click()` the element still matches
  it. "Hover off" means the media query only (**confirmed**).
- Menu opened at 390px: mouse click and touch click give the same counts (hover 17, focus 1,
  focus-within 4, active 0). So `data-mock-ps-` is not affected by touch emulation (**confirmed**).
- `tap()` also leaves `:active` on 16 elements, which `capture.js` would freeze into the mock. Keep
  `click()` (**confirmed** counts, **inferred** effect).
- `tap()` needs a `hasTouch` context. With CDP only it fails: "The page does not support tap"
  (`coreBundle.js:25757-25758`). Clicks stay `pointerType: "mouse"` under CDP touch (**confirmed**).

## Playwright interfaces and limits

- [`browser.newContext`](https://playwright.dev/docs/api/class-browser#browser-new-context):
  `hasTouch` "Specifies if viewport supports touch events. Defaults to false." `isMobile` is "Whether
  the `meta viewport` tag is taken into account and touch events are enabled." Both are context
  options: they cannot be changed on an open context.
- [Emulation guide](https://playwright.dev/docs/emulation) and
  [`page.emulateMedia`](https://playwright.dev/docs/api/class-page#page-emulate-media): no hover or
  pointer feature (first 100,000 characters of the API page read).
- [`newCDPSession`](https://playwright.dev/docs/api/class-browsercontext#browser-context-new-cdp-session):
  "CDP sessions are only supported on Chromium-based browsers."
- [CDP Emulation domain](https://raw.githubusercontent.com/ChromeDevTools/devtools-protocol/master/pdl/domains/Emulation.pdl):
  `setTouchEmulationEnabled` "Enables touch on platforms which do not support them";
  `maxTouchPoints` defaults to one.
- [CLI configuration](https://playwright.dev/agent-cli/configuration): `browser.contextOptions` in the
  config file; `--device` and `--mobile` as flags or `PLAYWRIGHT_MCP_DEVICE` /
  `PLAYWRIGHT_MCP_MOBILE`.
- Installed source: `--mobile` picks Pixel 10 or iPhone 17 and refuses `--device`
  (`coreBundle.js:75181-75191`); Chromium pages of a `hasTouch` context get the same CDP call
  (`coreBundle.js:39399-39400`); `setEmulatedMedia` sends only color scheme, reduced motion, forced
  colors and contrast (`coreBundle.js:39819-39825`).
- Terms: these are local Apache-2.0 tools. I found no usage terms that limit this use, and did not
  look further than the package licences and the pages above.
- In the repo: `webui/e2e/fixture.ts:894` already uses `{ hasTouch: true, isMobile: true }`.

## What gx needs changed

Today nothing in `mockcapture` sets touch: `openScript` only sets the viewport (`save.go:20-28`),
`shoot.js` and `look.js` only set the viewport, `saveState` has no touch field and refuses unknown
keys (`save.go:57-64,148`), and the section stores only name, width and height (`save.go:225-229`).

**Recommended.** One rule, in one Go function: a state at a small size (width 744 or less) is a touch
state.

1. `capture.js` settles the hover and pointer media features (above). Saved mocks then look the same
   in every browser, and `shot` and `look` need no emulation for them.
2. `gx mock save` captures each state in its **own context**, with `hasTouch` set from the rule. One
   script does open, settle, clicks and capture, with `storageState` from the session. This is the
   documented interface, leaves no state on the session page, and fits the future "gx opens the built
   page itself".
3. A mock page that is not saved form (hand-written, with media queries) gets the same context in
   `shoot.js` and `look.js`.
4. `gx mock look` on a page the Agent drove cannot rebuild it in a new context. It refuses a small
   state when the page does not report `(hover: none)` and `(pointer: coarse)`, and a new command
   turns touch on and off (CDP, one session kept on `page`, 1 touch point). The Agent turns it on
   **before** driving.
5. The stored section records the choice (for example `data-mock-touch`).

Costs of point 2: `sessionStorage` and `page.route` mocks set on the session page do not reach the
new context (**inferred**, not tried). `--persistent` sessions were not tried.

**Alternative.** CDP only: `save` turns touch on and off on the session page per state, with one kept
session, and detaches at the end. It is a much smaller change and keeps the session's routes and
storage. It is Chromium only, uses a raw protocol call, and can leave a browser in touch mode when a
run fails half way. Points 1, 4 and 5 stay the same.

**Not recommended.** `--mobile`, `--device` or a config file: they apply to the whole session, so
desktop states would be captured as touch.

**Also noted.** `look.go:432-456` compares no opacity, so it misses the show and hide rules that
touch changes most. The opacity sits on a wrapper that `look.js` looks through
(`look.js:47-50`), so a fix needs the effective opacity of each compared element.

## Not tried

- The `capture.js` trial on the other app pages, on `sheet.media` or `@import`.
- A full `gx mock save` rewritten to one context per state.
- Firefox or WebKit sessions, `--persistent` sessions, a real phone or iPad.

## Probe commands

Set these first. `W` is a new worktree at `eb867451f`, `S` an empty scratch folder. `<n>` is the
name of `W`'s directory (the browser session). `PORT` comes from the fixture.

```sh
W=<new worktree>
S=<scratch folder>
pnpm --dir $W/webui install --frozen-lockfile
cd $W
gx brief web-build
go run ./testutil/gxfixture --hold mixed > $S/fx.json        # background call
go run ./testutil/gxfixture open mixed
playwright-cli -s=<n> run-code --filename=$S/<script>.js     # each script below
```

Between scripts that must start clean: `playwright-cli -s=<n> close`, then `gxfixture open mixed`
again. `run-code` scripts cannot take arguments: put the full path of `$S` where a script says `$S`.

`probe-open.js` (what survives; run first):

```js
async page => {
  const read = p => p.evaluate(() => {
    const q = s => matchMedia(s).matches;
    return [`${innerWidth}x${innerHeight}`,
      q('(hover: none)') ? 'hover:none' : 'hover:hover', q('(pointer: coarse)') ? 'coarse' : 'fine',
      `any-hover:${q('(any-hover: hover)') ? 'hover' : 'none'}`,
      `mtp:${navigator.maxTouchPoints}`, `ontouch:${'ontouchstart' in window}`].join(' ');
  });
  const out = {};
  const base = page.url();
  const context = page.context();
  out.browser = context.browser()?.browserType().name() + ' ' + context.browser()?.version();
  await page.setViewportSize({ width: 390, height: 844 });
  out.before = await read(page);
  const cdp = await context.newCDPSession(page);
  await cdp.send('Emulation.setEmulatedMedia', {
    features: [{ name: 'hover', value: 'none' }, { name: 'pointer', value: 'coarse' }] });
  out.emulatedMediaOnly = await read(page);
  await cdp.send('Emulation.setEmulatedMedia', { features: [] });
  await page.evaluate(() => {
    window.__heard = [];
    for (const s of ['(hover: none)', '(pointer: coarse)'])
      matchMedia(s).addEventListener('change', e => window.__heard.push(s + '=' + e.matches));
  });
  await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 });
  await page.evaluate(() => new Promise(d => requestAnimationFrame(() => requestAnimationFrame(d))));
  out.touch = await read(page);
  out.events = await page.evaluate(() => window.__heard);
  await page.reload(); out.reload = await read(page);
  await page.goto('about:blank'); await page.goto(base); out.goto = await read(page);
  await page.setViewportSize({ width: 744, height: 1133 }); out.resize = await read(page);
  await page.screenshot({ fullPage: true }); out.fullPage = await read(page);
  await page.emulateMedia({ colorScheme: 'dark' }); out.emulateMedia = await read(page);
  await page.emulateMedia({ colorScheme: null });
  const other = await context.newPage(); await other.goto(base); out.newPage = await read(other);
  await other.close();
  await cdp.detach(); out.detached = await read(page);
  return out;
}
```

`enable.js` (leaves touch on):

```js
async page => {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 });
  return 'enabled, session left attached';
}
```

After `enable.js`, in separate calls: `read.js`, `playwright-cli -s=<n> resize 390 844`,
`playwright-cli -s=<n> reload`, `read.js`.

```js
async page => page.evaluate(() => {
  const q = s => matchMedia(s).matches;
  return [`${innerWidth}x${innerHeight}`,
    q('(hover: none)') ? 'hover:none' : 'hover:hover', q('(pointer: coarse)') ? 'coarse' : 'fine',
    `mtp:${navigator.maxTouchPoints}`, `ontouch:${'ontouchstart' in window}`, `dpr:${devicePixelRatio}`].join(' ');
})
```

`probe-app.js` (the app, on a fresh browser):

```js
async page => {
  const base = new URL(page.url()).origin;
  const read = () => page.evaluate(() => {
    const q = s => matchMedia(s).matches;
    const more = document.querySelector('.menu-slot button');
    return [`${innerWidth}`,
      q('(hover: none)') ? 'hover:none' : 'hover:hover', q('(pointer: coarse)') ? 'coarse' : 'fine',
      `moreActionsOpacity:${more && getComputedStyle(more.closest('.menu-slot').lastElementChild).opacity}`,
      `platform:${navigator.userAgentData?.platform}`, `mtp:${navigator.maxTouchPoints}`].join(' ');
  });
  const out = [];
  const cdp = await page.context().newCDPSession(page);
  for (const touch of [false, true]) {
    await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: touch, maxTouchPoints: 5 });
    for (const [width, height] of [[390, 844], [744, 1133]]) {
      await page.setViewportSize({ width, height });
      await page.goto('about:blank');
      await page.goto(base + '/#/epics');
      await page.getByRole('heading', { name: 'Epics' }).waitFor();
      await page.locator('.menu-slot button').first().waitFor({ state: 'attached' });
      await page.mouse.move(0, 0);
      out.push(`touch=${touch} ${await read()}`);
      await page.screenshot({ scale: 'css', path: `$S/epics-${width}-${touch ? 'touch' : 'mouse'}.png` });
    }
  }
  await cdp.detach();
  return out;
}
```

Config and preset probes. `cfg-touch.json`; `cfg-mobile.json` is the same with `"isMobile": true`
added next to `"hasTouch"`:

```json
{
  "browser": {
    "browserName": "chromium",
    "launchOptions": { "channel": "chromium" },
    "contextOptions": { "ignoreHTTPSErrors": true, "serviceWorkers": "block", "hasTouch": true }
  }
}
```

```sh
playwright-cli -s=probe open about:blank --config=$S/cfg-touch.json   # then each of the others:
#   --config=$S/cfg-mobile.json    --device="iPad Mini"    --mobile
playwright-cli --raw -s=probe run-code --filename=$S/probe-context.js
playwright-cli -s=probe close
```

`probe-context.js`:

```js
async page => {
  const state = p => p.evaluate(() => {
    const q = s => matchMedia(s).matches;
    return [`${innerWidth}x${innerHeight}`,
      q('(hover: none)') ? 'hover:none' : 'hover:hover', q('(pointer: coarse)') ? 'coarse' : 'fine',
      `mtp:${navigator.maxTouchPoints}`, `ontouch:${'ontouchstart' in window}`, `dpr:${devicePixelRatio}`,
      `uaMobile:${/Mobile|Android|iPhone|iPad/.test(navigator.userAgent)}`].join(' ');
  });
  const out = { browser: page.context().browser()?.browserType().name() };
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('about:blank'); out.blankNoViewportMeta = await state(page);
  await page.setContent('<meta name="viewport" content="width=device-width, initial-scale=1"><p>x</p>');
  out.withViewportMeta = await state(page);
  await page.setViewportSize({ width: 1280, height: 800 }); out.resized = await state(page);
  const other = await page.context().newPage();
  await other.setViewportSize({ width: 744, height: 1133 }); out.newPage = await state(other);
  await other.close();
  return out;
}
```

`probe-new.js` (second context, tap, pointer type; the page must be on the fixture):

```js
async page => {
  const url = new URL(page.url()).origin + '/#/epics';
  const state = p => p.evaluate(() => {
    const q = s => matchMedia(s).matches;
    return `${innerWidth} ${q('(hover: none)') ? 'hover:none' : 'hover:hover'} ${q('(pointer: coarse)') ? 'coarse' : 'fine'} mtp:${navigator.maxTouchPoints}`;
  });
  const out = {};
  const context = await page.context().browser().newContext({
    viewport: { width: 390, height: 844 }, hasTouch: true, ignoreHTTPSErrors: true,
    serviceWorkers: 'block', storageState: await page.context().storageState() });
  try {
    const p = await context.newPage();
    await p.goto(url);
    await p.getByRole('heading', { name: 'Epics' }).waitFor();
    out.newContext = await state(p);
    out.originalPage = await state(page);
  } finally { await context.close(); }
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(url);
  const select = page.getByRole('button', { name: 'Select', exact: true }).last();
  await select.waitFor();
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 });
  out.cdpOnly = await state(page);
  out.tap = await select.tap({ timeout: 2000 }).then(() => 'ok', e => e.message.split('\n')[0]);
  await page.evaluate(() => {
    window.__types = [];
    addEventListener('pointerdown', e => window.__types.push(e.pointerType), true);
  });
  await select.hover();
  out.hoverPseudo = await select.evaluate(el => el.matches(':hover'));
  await select.click();
  out.pointerType = await page.evaluate(() => window.__types);
  await cdp.send('Emulation.setTouchEmulationEnabled', { enabled: false });
  out.cdpOff = await state(page);
  await cdp.detach();
  return out;
}
```

`probe-misc.js` (new page, other origin, two sessions):

```js
async page => {
  const web = new URL(page.url()).origin + '/#/epics';
  const state = p => p.evaluate(() => {
    const q = s => matchMedia(s).matches;
    return `${innerWidth} client:${document.documentElement.clientWidth} ${q('(hover: none)') ? 'hover:none' : 'hover:hover'} ${q('(pointer: coarse)') ? 'coarse' : 'fine'} mtp:${navigator.maxTouchPoints} ontouch:${'ontouchstart' in window}`;
  });
  const long = '<meta name="viewport" content="width=device-width"><div style="height:3000px">x</div>';
  const on = async p => {
    const s = await p.context().newCDPSession(p);
    await s.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 });
    return s;
  };
  const out = {};
  const other = await page.context().newPage();
  try {
    await other.route('https://sandbox.invalid/', r => r.fulfill({ contentType: 'text/html', body: long }));
    await other.setViewportSize({ width: 390, height: 844 });
    await other.goto('https://sandbox.invalid/'); out.newPageMouse = await state(other);
    await other.goto('about:blank');
    await on(other);
    await other.goto('https://sandbox.invalid/'); out.newPageCdpBeforeGoto = await state(other);
    await other.goto(web); out.otherOrigin = await state(other);
  } finally { await other.close(); }
  await page.setViewportSize({ width: 390, height: 844 });
  const first = await on(page);
  const second = await page.context().newCDPSession(page);
  await second.send('Emulation.setTouchEmulationEnabled', { enabled: false });
  out.secondSaysOff = await state(page);
  await page.reload(); out.afterReload = await state(page);
  await first.detach(); out.firstDetached = await state(page);
  await second.detach();
  return out;
}
```

`probe-marks.js` (hover and focus after a click or a tap):

```js
async page => {
  const web = new URL(page.url()).origin + '/#/epics';
  const out = {};
  for (const [name, hasTouch, act] of [['mouse click', false, 'click'], ['touch click', true, 'click'], ['touch tap', true, 'tap']]) {
    const context = await page.context().browser().newContext({
      viewport: { width: 390, height: 844 }, hasTouch, ignoreHTTPSErrors: true, serviceWorkers: 'block',
      storageState: await page.context().storageState() });
    try {
      const p = await context.newPage();
      await p.goto(web);
      const more = p.locator('button[aria-label="More actions"] >> visible=true');
      await more.waitFor({ state: 'attached' });
      await more[act]();
      await p.getByRole('menu').waitFor();
      out[name] = await p.evaluate(() => Object.fromEntries(
        ['hover', 'focus', 'focus-visible', 'focus-within', 'active'].map(s => [s, document.querySelectorAll(':' + s).length])));
    } finally { await context.close(); }
  }
  return out;
}
```

`touch-switch.js` (on, then off in a second call):

```js
async page => {
  if (page.__gxTouch) {
    await page.__gxTouch.detach();
    delete page.__gxTouch;
    await page.reload();
    return 'off ' + await page.evaluate(() => matchMedia('(pointer: coarse)').matches);
  }
  page.__gxTouch = await page.context().newCDPSession(page);
  await page.__gxTouch.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 });
  return 'on ' + await page.evaluate(() => matchMedia('(pointer: coarse)').matches);
}
```

Save, view and compare. `states.json`:

```json
[
  {"name": "epics-phone", "width": 390, "height": 844, "url": "https://127.0.0.1:PORT/#/epics", "clicks": []},
  {"name": "epics-ipad-mini", "width": 744, "height": 1133, "url": "https://127.0.0.1:PORT/#/epics", "clicks": []},
  {"name": "menu-phone", "width": 390, "height": 844, "url": "https://127.0.0.1:PORT/#/epics", "clicks": ["button[aria-label='More actions'] >> visible=true"]}
]
```

```sh
playwright-cli -s=<n> run-code --filename=$S/enable.js
go run . mock save $S/states.json --out $S/touch.html --shots $S/shots-touch -s <n>
playwright-cli -s=<n> close && go run ./testutil/gxfixture open mixed
go run . mock shot $S/touch.html --out $S/shots-viewed-mouse -s <n>
```

Trial fix: add this in `mockcapture/capture.js` inside `rule()`, after the `@scope` line of the
`CSSGroupingRule` branch, run the four commands again with `frozen.html`, then
`git restore mockcapture/capture.js`:

```js
      if (r instanceof CSSMediaRule) {
        prelude = prelude.replace(/\((?:any-)?(?:hover|pointer)(?:\s*:\s*[a-z]+)?\)/gi, (f) =>
          matchMedia(f).matches ? "(min-width: 0px)" : "(max-width: 0px)",
        )
      }
```

```sh
rg -c "\((any-)?(hover|pointer)\s*:" $S/frozen.html          # no match
playwright-cli -s=<n> run-code --filename=$S/enable.js
playwright-cli -s=<n> goto https://127.0.0.1:PORT/#/epics
playwright-cli -s=<n> resize 390 844
go run . mock look $S/touch.html --out $S/look-unfrozen -s <n> --state epics-phone    # 40 ok, 0 diff
go run . mock look $S/frozen.html --out $S/look-frozen -s <n> --state epics-phone     # 40 ok, 0 diff
```

Cleanup:

```sh
playwright-cli -s=<n> close
go run ./testutil/gxfixture stop <pid>
```
