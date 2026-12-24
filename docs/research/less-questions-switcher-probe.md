# The standard switcher in a pick file, under `sandbox allow-scripts`

Code read at commit `fc94f2de5f66c0fbf50b06dd41ae590bf078951a`. Probed on 2026-12-24 with
playwright-cli 0.1.23, Chromium 157.0.8103.15 and WebKit 27.2, at 390x844.

## Verdict

**C9: verified.** Under `sandbox allow-scripts`, the standard switcher shows one wrapper at a time,
and every `srcdoc` iframe in the shown wrapper renders. This held in Chromium and WebKit.

One thing C9 does not cover, and it matters for a pick file:

- **In Chromium, saved scroll positions of boxes are lost in any wrapper that is hidden when the page
  loads.** The content renders, but a scrolled box shows its top. In the probe, version B's list
  showed `row 0` instead of the saved `row 5`. After a reload on `#v=B`, version A lost it instead.
- WebKit 27.2 did not lose it.
- A one-line CSS rule fixed it in Chromium (tried, see below).

## What the code says

- The switcher collects every `[data-v]` element, shows one with the `hidden` attribute, keeps the
  choice in `#v=`, and reads `data-name` for the label
  (`skills/gx-prototype/switcher-snippet.html`).
- A saved state is `<section data-mock-state data-mock-width data-mock-height>` holding one `<iframe
  title width height srcdoc='…'>`. Only `&` and `'` are escaped in `srcdoc` (`mockcapture/save.go`,
  `writeSection`). The page head has no `<meta name="viewport">` (`writeMock`).
- A state with a scrolled box ends with `<script data-mock-scroll>`, which calls `scrollTo` at once,
  on `load` and when fonts are ready, and never again (`mockcapture/capture.js`; `ScrollRestore` in
  `save.go`). A box with no layout cannot be scrolled, which fits what Chromium did.
- Capture drops `.mk-sw` and every `<script>` from the saved documents (`capture.js`, `dropped`), so a
  state document brings no second switcher.
- Hosted files get `sandbox allow-scripts; frame-ancestors 'self'; connect-src <https://host or
  'none'>` (`server/web/filesheaders.go`, `FileCSP`).

## What was seen

The page had two wrappers, `data-v="A"` and `data-v="B"`, each with two states (`a-list`, `a-detail`,
`b-list`, `b-detail`). Each state document had its own colour and heading. Each `-list` state had a box
saved at scroll top 500. The header sent was `sandbox allow-scripts; frame-ancestors 'self';
connect-src https://sandbox.invalid`.

The same in both engines:

| Step | Hash | Pill label | Shown | Hidden |
| --- | --- | --- | --- | --- |
| Load | (none) | A of 2 / First draft | A | B |
| Press `›` | `#v=B` | B of 2 / Second draft | B | A |
| Press `‹` (back) | `#v=A` | A of 2 / First draft | A | B |
| Press `‹` (wraps) | `#v=B` | B of 2 / Second draft | B | A |
| Press `›` (wraps) | `#v=A` | A of 2 / First draft | A | B |
| Press `›`, reload | `#v=B` | B of 2 / Second draft | B | A |
| Press `‹` | `#v=A` | A of 2 / First draft | A | B |

- The shown wrapper was 1704px high and the hidden one 0px.
- In the page, `window.origin` was `null` and every `iframe.contentDocument` was `null`, so the sandbox
  was active.
- Each shown iframe had its own heading text, a 390x844 inner viewport and a heading with a real
  height (104px or 160px). Playwright read these from inside the frame, which the page itself cannot.
- Screenshots looked at: in Chromium, A's detail at load, both B states after `›` and A's list after
  `‹`; in WebKit, B's list after `›`; in Chromium with the fix, B's list after `›`. Each showed the
  right colour and heading. The other screenshots were not opened.

Saved box scroll (`scrollTop`, saved value 500) in the wrapper being shown:

| Case | Chromium | WebKit | Chromium with the fix |
| --- | --- | --- | --- |
| A at load (shown at load) | 500 | 500 | 500 |
| B after `›` (hidden at load) | **0** | 500 | 500 |
| B after reload on `#v=B` | 500 | 500 | 500 |
| A after `‹` (hidden at that load) | **0** | 500 | 500 |

### Console errors

- Chromium: none, with and without the fix.
- WebKit: two `pageerror` lines, `Blocked a frame at "https://sandbox.invalid" from accessing a frame
  at "null". Both frames are sandboxed and lack the "allow-same-origin" flag.` They come from the probe
  reading `contentDocument`: the same clicks and reload run through `errors.js`, which reads nothing,
  logged no error or warning.

## The tried fix

Tried in Chromium only. Add to the pick file, next to the switcher:

```html
<style>[data-v][hidden]{display:block!important;visibility:hidden;height:0;overflow:hidden}</style>
```

A hidden wrapper stays laid out, so its iframes have a size when their scripts run. All steps above
behaved the same, every box stayed at 500, and there were no console errors. It was not run in WebKit,
and arrow keys and screen readers were not checked with it.

Note that `gx mock shoot`, `look` and `compare` were not run on a pick file with or without this rule.

## Not checked

- A real phone. The stored page has no viewport meta and the probe did not emulate a mobile device,
  so the pill's size on an iPhone was not looked at.
- The real hosted URL, which needs the Person's web login. The header was added with
  `page.route`, as `skills/gx-prototype/MOCK.md` says.
- Window scroll of a state (`scrollTo(x, y)` of the whole document). Only a scrolled box was probed.
- The `gx mock` tools on a file with several versions. `Parse` in `mockcapture/mock.go` does not
  reject two states with the same name, so versions that reuse state names need a check.

## Second probe: the rules a pick file needs

Ticket gx:less-questions/07. Code read at commit `fc94f2de5f66c0fbf50b06dd41ae590bf078951a`. Probed on
2026-12-24 with playwright-cli, Chromium 157.0.8103.15 and WebKit 27.2 (both Playwright builds), under
the header `sandbox allow-scripts; frame-ancestors 'self'; connect-src https://sandbox.invalid`
(`server/web/filesheaders.go`, `FileCSP`). Pages reported `window.origin` as `null`.

Proven head and style, tested as written:

```html
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>[data-v][hidden]{display:block!important;visibility:hidden;height:0;overflow:hidden}</style>
<style>body{margin:0}[data-mock-state]{overflow-x:auto}</style>
```

With all three, in every profile and both engines: saved scroll held at load, after `›`, after a
reload on `#v=B`, after `‹` and after the right arrow key; the page was as wide as the device at scale
1; taps hit the arrows; no console errors were seen.

The third line is new. The first two are not enough for states wider than the phone (see below).

## Hidden variants keep their scroll with the keep-layout rule

`--keep-layout` of the first probe is the `[data-v][hidden]` rule. It works in WebKit too.

Profiles: desktop 390x844, iPhone 14, iPhone 15, Pixel 7, each in both engines. Saved values: a box at
`scrollTop` 500 and a whole document at `scrollY` 300.

| Variant hidden at load | Chromium | WebKit |
| --- | --- | --- |
| Without the rule (control) | box **0**, window **0**, in all four profiles | 500 and 300 kept |
| With the rule | 500 and 300 kept | 500 and 300 kept |

So the loss is Chromium only, for box scroll and window scroll, and the rule fixes it.

The same held for a pick file made from a real `gx mock save` output (below), at iPhone 14 and Pixel 7:
without the rule Chromium showed `Reply 01` to `07` in the hidden variant; with it, the saved rows.

## Mobile profiles and the viewport tag

| Page | Chromium mobile profiles | WebKit mobile profiles |
| --- | --- | --- |
| No tag, 390 states | layout 980px, scale 0.40 to 0.42; loads; taps work | layout 980px, same scale; loads; **tap on the arrow failed** |
| Tag, 390 states | layout = device width (390, 393, 412), scale 1; switches. At 390 and 393 the page is 402px wide (body margin) | the same; switches |
| Tag, 1280 states, no containment | layout = device width, but the page is 1292px wide and **the switcher sits at x 490 to 802, off screen**; tap fails | switcher in view, taps work, page scrolls sideways to 1292px |
| Tag, 390 or 1280 states, with `body{margin:0}[data-mock-state]{overflow-x:auto}` | page width = device width, scale 1, switcher in view, taps work | the same |

- The WebKit tap failure on the untagged pages: Playwright reported `<html> intercepts pointer
  events` for every tap, on a page shrunk to about 40%. It may be a fault of Playwright's WebKit; it was
  not checked on a real iPhone.
- Without the tag in Chromium, 1280 states gave scale 0.30 to 0.32, with the switcher in view.
- With the containment rule, a 1280 state shows at full size and scrolls sideways inside its own
  section (`scrollLeft` reached 872 to 894). It is not scaled down to fit the phone. Whether that is how a
  desktop state should look in a pick file is a design choice this probe does not make.
- `scripts` in each sandboxed `srcdoc` iframe ran in every profile: the saved positions come from them.

## A fixture list that scrolls by itself

**No existing scenario can be used. Write a new one, `long-chat`.**

- A chat page's message box scrolls to its end by itself (`webui/src/useFollowScroll.ts`, used by
  `ChatScroller` in `webui/src/page/design/ChatCore.tsx`).
- `agents-chat-times`, `session_1`, is the existing scenario with a long chat: its box was at its end
  (`scrollTop` 3078 of a 3621px box at 390x844). But `gx mock save` refuses it: `state "chat-phone":
  step failed: page.evaluate: Error: two rendered parts are named "chat-text"`. Every message the person
  sent carries `data-mock-part="chat-text"` (`ChatCore.tsx`), and `mockcapture/capture.js` refuses two
  rendered parts with one name. So a chat with two or more prompts cannot be saved at all.
- No other scenario seeds a long chat (searched `testutil/gxfixture` and `testutil/agentfake` for seed
  loops; only `bgtx/chattimes.go` writes many messages). `dev-build`'s output box also opens at its end,
  but it needs control files written while the server runs, which a `mock save` state list cannot do
  (`testutil/gxfixture/devbuildseed`).
- Not tried: a file page with `?line=` (`webui/src/files/CodeView.tsx` centres the line). Its route
  holds an absolute path, and no long file is seeded.

The new scenario, run for real with `gx mock save` and then removed (code under `Probe commands`):

- Scenario `long-chat`: one chat session in project `demo`, first prompt `hello`, then 40 agent
  messages `Reply 01` to `Reply 40`. Only one message is the person's, so there is one `chat-text`.
- Page `session_1`, no clicks, width 390, height 844.
- Expected in the message box: `Reply 30` to `Reply 40` visible, `Reply 40` last, `Reply 01` not visible.
- Saved: `data-mock-scroll-top="1635"` at 390x844, `"1659"` at 1280x800. `gx mock save` exited 0.
- At 1280x800 the screenshot showed `Reply 31` to `Reply 40`; in the saved file Chromium measured
  `Reply 31` to `39` as fully inside the box and WebKit (Pixel 7 profile) `31` to `40`. Use the 390
  state for an exact check.

For the spec's Verification: its two-state example uses scenario `ready`, which has no scrolled box. The
last check there (a scrolled box in the second variant) needs `long-chat`.

## Not checked by the second probe

- A real phone, and real Safari or Chrome on it. The device profiles are Playwright emulation.
- The real hosted URL, which needs the Person's web login. The header was added by a route.
- Pinch zoom, the on-screen keyboard, rotating the screen and screen readers.
- A finger swipe to scroll a wide state sideways (only `scrollLeft` was set by script).
- `gx mock shot`, `look` and `compare` on a file with these rules.
- Firefox.

## Probe commands

The first probe's commands come first; the second probe's follow under "Second probe commands".

`REPO` is a checkout at the commit above. `PROBE` is an empty folder outside the repo. Write the three
scripts below into `PROBE`, and replace `<PROBE>` inside `probe.js` with that folder's absolute path.

```bash
python3 -I "$PROBE/build.py" "$REPO/skills/gx-prototype/switcher-snippet.html" "$PROBE/page.html"
cd "$PROBE"
playwright-cli -s=lq06 open --browser=chromium
playwright-cli -s=lq06 --raw run-code --filename="$PROBE/probe.js"
playwright-cli -s=lq06 close

playwright-cli -s=lq06 open --browser=webkit
playwright-cli -s=lq06 --raw run-code --filename="$PROBE/probe.js"
# Same session: the route set by probe.js is still in place.
playwright-cli -s=lq06 --raw run-code --filename="$PROBE/errors.js"
playwright-cli -s=lq06 close

# The tried fix.
python3 -I "$PROBE/build.py" "$REPO/skills/gx-prototype/switcher-snippet.html" "$PROBE/page.html" --keep-layout
playwright-cli -s=lq06 open --browser=chromium
playwright-cli -s=lq06 --raw run-code --filename="$PROBE/probe.js"
playwright-cli -s=lq06 close
```

`build.py`:

```python
"""Build a pick file: two version wrappers, each with two saved states, plus the switcher.

usage: python3 -I build.py <switcher-snippet.html> <out.html> [--keep-layout]
"""
import html
import sys


def doc(title, color, scrolled=False):
    """A state document in the shape capture.js returns: inline style, optional scroll script."""
    head = (
        '<!doctype html><html lang="en"><head><meta charset="utf-8">'
        '<style data-mock-inlined="">'
        "html,body{margin:0}body{background:%s;color:#fff;font:700 32px/1.4 sans-serif}"
        "h1{font-size:40px;margin:0;padding:24px}"
        ".box{height:200px;width:300px;margin:24px;overflow:auto;background:#000}"
        ".row{height:100px}"
        "</style></head><body><h1>%s</h1>" % (color, title)
    )
    body, tail = "", ""
    if scrolled:
        rows = "".join('<div class="row">row %d</div>' % i for i in range(10))
        body = '<div class="box" data-mock-scroll-top="500">%s</div>' % rows
        # Same text as mockcapture.ScrollRestore.
        tail = (
            '<script data-mock-scroll>scrollTo(0, 0);(() => { const restore = () => { for (const el of '
            'document.querySelectorAll("[data-mock-scroll-left], [data-mock-scroll-top]")) el.scrollTo({ left: '
            'el.getAttribute("data-mock-scroll-left"), top: el.getAttribute("data-mock-scroll-top"), behavior: '
            '"instant" }) }; restore(); addEventListener("load", restore); document.fonts.ready.then(restore) })()'
            "</script>"
        )
    return head + body + tail + "</body></html>"


def section(name, document, width=390, height=844):
    """The bytes mockcapture/save.go writeSection writes."""
    name = html.escape(name)
    srcdoc = document.replace("&", "&amp;").replace("'", "&#39;")
    return (
        '<section data-mock-state="%s" data-mock-width="%d" data-mock-height="%d">\n'
        "  <iframe title=\"%s\" width=\"%d\" height=\"%d\" srcdoc='%s'></iframe>\n</section>\n"
        % (name, width, height, name, width, height, srcdoc)
    )


snippet = open(sys.argv[1], encoding="utf-8").read()
versions = [
    ("A", "First draft", [("a-list", "#7f1d1d", True), ("a-detail", "#14532d", False)]),
    ("B", "Second draft", [("b-list", "#1e3a8a", True), ("b-detail", "#581c87", False)]),
]
wrappers = ""
for key, label, states in versions:
    wrappers += '<section data-v="%s" data-name="%s">\n' % (key, label)
    for name, color, scrolled in states:
        wrappers += section(name, doc("Version %s: %s" % (key, name), color, scrolled))
    wrappers += "</section>\n"

# Head as save.go writeMock writes it (without the save stamp).
page = (
    '<!doctype html>\n<html lang="en">\n<head>\n<meta charset="utf-8">\n<title>Mock</title>\n</head>\n<body>\n'
    + wrappers
    + snippet
    # The tried fix: a hidden wrapper stays laid out (zero height, invisible), so its frames have a size.
    + ("<style>[data-v][hidden]{display:block!important;visibility:hidden;height:0;overflow:hidden}</style>\n"
       if sys.argv[3:] == ["--keep-layout"] else "")
    + "</body>\n</html>\n"
)
open(sys.argv[2], "w", encoding="utf-8").write(page)
```

`probe.js`:

```js
async page => {
  // Replace <PROBE> by hand: run-code cannot read the environment.
  const dir = '<PROBE>';
  // The value server/web/filesheaders.go FileCSP returns for an allowed host.
  const csp = "sandbox allow-scripts; frame-ancestors 'self'; connect-src https://sandbox.invalid";
  const errors = [];
  page.on('console', m => { if (['error', 'warning'].includes(m.type())) errors.push(m.type() + ': ' + m.text()); });
  page.on('pageerror', e => errors.push('pageerror: ' + e.message));
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route('https://sandbox.invalid/page.html', route => route.fulfill({
    path: dir + '/page.html',
    contentType: 'text/html',
    headers: { 'content-security-policy': csp, 'x-content-type-options': 'nosniff' },
  }));
  const engine = page.context().browser().browserType().name();
  const log = [];

  const measure = async step => {
    await page.waitForTimeout(500);
    const top = await page.evaluate(() => ({
      origin: window.origin,
      hash: location.hash,
      label: document.querySelector('.mk-label b').textContent + ' / ' + document.querySelector('.mk-label small').textContent,
      wrappers: [...document.querySelectorAll('[data-v]')].map(w => w.dataset.v + (w.hidden ? ':hidden' : ':shown') + ':' + Math.round(w.getBoundingClientRect().height) + 'px'),
      // True when the parent page cannot read the frame.
      parentBlocked: [...document.querySelectorAll('iframe')].every(f => f.contentDocument === null),
    }));
    const frames = [];
    for (const el of await page.locator('iframe').elementHandles()) {
      const title = await el.getAttribute('title');
      const visible = await el.isVisible();
      // The driver reads inside the sandboxed frame; the parent page cannot.
      const inner = await (await el.contentFrame()).evaluate(() => ({
        text: document.querySelector('h1').innerText,
        h1Height: Math.round(document.querySelector('h1').getBoundingClientRect().height),
        viewport: innerWidth + 'x' + innerHeight,
        boxScrollTop: document.querySelector('.box') ? document.querySelector('.box').scrollTop : null,
      }));
      if (visible) await el.screenshot({ path: `${dir}/${engine}-${step}-${title}.png` });
      frames.push({ title, visible, ...inner });
    }
    await page.screenshot({ path: `${dir}/${engine}-${step}-viewport.png` });
    log.push({ step, ...top, frames });
  };

  const response = await page.goto('https://sandbox.invalid/page.html');
  const sentCSP = response.headers()['content-security-policy'];
  await measure('1-load');
  await page.click('.mk-sw .next');
  await measure('2-next');
  await page.click('.mk-sw .prev');
  await measure('3-back');
  await page.click('.mk-sw .prev');
  await measure('4-back-wraps');
  await page.click('.mk-sw .next');
  await measure('5-next-wraps');
  // Load with B chosen, so A is hidden while its frames load.
  await page.click('.mk-sw .next');
  await page.reload();
  await measure('6-reload-on-B');
  await page.click('.mk-sw .prev');
  await measure('7-back-to-A');
  return JSON.stringify({ engine, version: page.context().browser().version(), sentCSP, errors, log }, null, 1);
}
```

`errors.js`:

```js
async page => {
  // Same kind of clicks as probe.js, but nothing reads into the frames.
  const errors = [];
  page.on('console', m => { if (['error', 'warning'].includes(m.type())) errors.push(m.type() + ': ' + m.text()); });
  page.on('pageerror', e => errors.push('pageerror: ' + e.message));
  const step = async name => { await page.waitForTimeout(500); errors.push('-- ' + name); };
  await page.goto('https://sandbox.invalid/page.html');
  await step('load');
  await page.click('.mk-sw .next');
  await step('next');
  await page.click('.mk-sw .prev');
  await step('prev');
  await page.reload();
  await step('reload');
  return JSON.stringify(errors);
}
```

### Second probe commands

`REPO` is a checkout at the commit above, `PROBE` an empty folder outside it, `SESSION` any
`playwright-cli` session name. Write the scripts below into `PROBE`, and replace `<PROBE>` in them with
its absolute path. `playwright-cli open --device="iphone 14"` did not change the viewport or touch in
this run, so the scripts make their own contexts with the descriptor values.

Synthetic pages, profiles and engines (questions 1 and 2):

```bash
python3 -I "$PROBE/build.py" "$REPO/skills/gx-prototype/switcher-snippet.html" "$PROBE"
cd "$PROBE"
playwright-cli -s=$SESSION open --browser=chromium
playwright-cli -s=$SESSION --raw run-code --filename=probe.js
playwright-cli -s=$SESSION close
playwright-cli -s=$SESSION open --browser=webkit
playwright-cli -s=$SESSION --raw run-code --filename=probe.js
playwright-cli -s=$SESSION close
```

The existing long chat (question 3). `find.js` needs the two session ids from the fixture's output in
`fx.json`; the ones below are from this run. It reads the base URL from the open page, where the copy
that ran had it written out.

```bash
cd "$REPO"
gx brief web-build
go run ./testutil/gxfixture agents-chat-times > "$PROBE/fx.json"   # background
go run ./testutil/gxfixture open agents-chat-times                 # prints browser_session
playwright-cli -s=<browser_session> --raw run-code --filename="$PROBE/find.js"
# Same session. states.json with scenario agents-chat-times failed on the duplicate part name.
go run . mock save "$PROBE/states.json" --out "$PROBE/saved.html" --shots "$PROBE/shots" -s <browser_session>
go run ./testutil/gxfixture stop <pid>
```

The new scenario. Add the two pieces of Go below to a throwaway checkout first, then, with the same
open session:

```bash
go run . mock save "$PROBE/states.json" --out "$PROBE/saved.html" --shots "$PROBE/shots" -s <browser_session>
python3 -I "$PROBE/pick.py" "$PROBE/saved.html" "$REPO/skills/gx-prototype/switcher-snippet.html" "$PROBE"
playwright-cli -s=<browser_session> close
cd "$PROBE"
playwright-cli -s=$SESSION open --browser=chromium
playwright-cli -s=$SESSION --raw run-code --filename=real.js
playwright-cli -s=$SESSION close
playwright-cli -s=$SESSION open --browser=webkit
playwright-cli -s=$SESSION --raw run-code --filename=real.js
playwright-cli -s=$SESSION close
```

`testutil/gxfixture/bgtx/longchat.go`:

```go
package bgtx

import (
	"fmt"
	"time"
)

// LongChatSeed is 40 agent replies after the launch prompt, so the chat box must scroll.
func LongChatSeed(now time.Time, p Paths) Seed {
	b := NewLines(now, p)
	for i := range 40 {
		say(b, now.Add(time.Duration(i-40)*time.Second), 1, fmt.Sprintf("Reply %02d", i+1))
	}
	return b.Seed()
}
```

In `testutil/gxfixture/catalog/scenarios.go`, import `testutil/gxfixture/bgtx` and add to `Scenarios`:

```go
"long-chat": {Chat: true, Sessions: []sessionSpec{{Project: project, Prompt: "hello", BgSeed: bgtx.LongChatSeed}}},
```

`states.json`:

```json
[
  {"name": "chat-phone", "width": 390, "height": 844, "scenario": "long-chat", "page": "session_1"},
  {"name": "chat-desktop", "width": 1280, "scenario": "long-chat", "page": "session_1"}
]
```

`build.py`:

```python
"""Build pick-file pages: two version wrappers, each with a scrolled-box state and a scrolled-window
state, plus the switcher. Writes one page per variant into <outdir>.

usage: python3 -I build.py <switcher-snippet.html> <outdir>
"""
import html
import sys

VIEWPORT = '<meta name="viewport" content="width=device-width, initial-scale=1">\n'
KEEP = "<style>[data-v][hidden]{display:block!important;visibility:hidden;height:0;overflow:hidden}</style>\n"
WIDE = "<style>body{margin:0}[data-mock-state]{overflow-x:auto}</style>\n"


def head(color):
    return (
        '<!doctype html><html lang="en"><head><meta charset="utf-8">'
        '<style data-mock-inlined="">'
        "html,body{margin:0}body{background:%s;color:#fff;font:700 32px/1.4 sans-serif}"
        "h1{font-size:40px;margin:0;padding:24px}"
        ".box{height:200px;width:300px;margin:24px;overflow:auto;background:#000}"
        ".row{height:100px}"
        "</style></head><body>" % color
    )


def rows():
    return "".join('<div class="row">row %d</div>' % i for i in range(20))


def box_doc(title, color):
    """A state with a scrolled box, with the script capture.js writes (mockcapture.ScrollRestore)."""
    return (
        head(color) + '<h1>%s</h1><div class="box" data-mock-scroll-top="500">%s</div>' % (title, rows())
        + '<script data-mock-scroll>scrollTo(0, 0);(() => { const restore = () => { for (const el of '
        'document.querySelectorAll("[data-mock-scroll-left], [data-mock-scroll-top]")) el.scrollTo({ left: '
        'el.getAttribute("data-mock-scroll-left"), top: el.getAttribute("data-mock-scroll-top"), behavior: '
        '"instant" }) }; restore(); addEventListener("load", restore); document.fonts.ready.then(restore) })()'
        "</script></body></html>"
    )


def window_doc(title, color):
    """A state whose whole document was scrolled."""
    return (
        head(color) + "<h1>%s</h1>%s" % (title, rows())
        + "<script data-mock-scroll>scrollTo(0, 300)</script></body></html>"
    )


def section(name, document, width, height=844):
    """The bytes mockcapture/save.go writeSection writes."""
    name = html.escape(name)
    srcdoc = document.replace("&", "&amp;").replace("'", "&#39;")
    return (
        '<section data-mock-state="%s" data-mock-width="%d" data-mock-height="%d">\n'
        "  <iframe title=\"%s\" width=\"%d\" height=\"%d\" srcdoc='%s'></iframe>\n</section>\n"
        % (name, width, height, name, width, height, srcdoc)
    )


snippet = open(sys.argv[1], encoding="utf-8").read()


def page(width, viewport="", extra=""):
    wrappers = ""
    for key, label, box, win in (("A", "First draft", "#7f1d1d", "#14532d"), ("B", "Second draft", "#1e3a8a", "#581c87")):
        low = key.lower()
        wrappers += '<section data-v="%s" data-name="%s">\n' % (key, label)
        wrappers += section(low + "-box", box_doc("Version %s box" % key, box), width)
        wrappers += section(low + "-window", window_doc("Version %s window" % key, win), width)
        wrappers += "</section>\n"
    return (
        '<!doctype html>\n<html lang="en">\n<head>\n<meta charset="utf-8">\n' + viewport
        + "<title>Mock</title>\n</head>\n<body>\n" + wrappers + snippet + extra + "</body>\n</html>\n"
    )


PAGES = {
    "plain-390": page(390),
    "keep-390": page(390, "", KEEP),
    "plain-vp-390": page(390, VIEWPORT),
    "keep-vp-390": page(390, VIEWPORT, KEEP),
    "keep-1280": page(1280, "", KEEP),
    "keep-vp-1280": page(1280, VIEWPORT, KEEP),
    "keep-vp-fit-390": page(390, VIEWPORT, KEEP + WIDE),
    "keep-vp-fit-1280": page(1280, VIEWPORT, KEEP + WIDE),
}
for name, text in PAGES.items():
    open("%s/%s.html" % (sys.argv[2], name), "w", encoding="utf-8").write(text)
```

`probe.js`:

```js
async page => {
  // Replace <PROBE> by hand: run-code cannot read the environment.
  const dir = '<PROBE>';
  // The value server/web/filesheaders.go FileCSP returns for an allowed host.
  const csp = "sandbox allow-scripts; frame-ancestors 'self'; connect-src https://sandbox.invalid";
  const names = ['plain-390', 'keep-390', 'plain-vp-390', 'keep-vp-390', 'keep-1280', 'keep-vp-1280',
    'keep-vp-fit-390', 'keep-vp-fit-1280'];
  // Values of the Playwright device descriptors of the same names (without the user agent).
  const mobile = (w, h, sh, dpr) => ({ viewport: { width: w, height: h }, screen: { width: w, height: sh },
    deviceScaleFactor: dpr, isMobile: true, hasTouch: true });
  const profiles = {
    'desktop-390': { viewport: { width: 390, height: 844 } },
    'iphone-14': mobile(390, 664, 844, 3),
    'iphone-15': mobile(393, 659, 852, 3),
    'pixel-7': mobile(412, 839, 915, 2.625),
  };
  const browser = page.context().browser();
  const engine = browser.browserType().name();
  const rows = [];

  for (const [profile, options] of Object.entries(profiles)) {
    const context = await browser.newContext(options);
    const p = await context.newPage();
    const errors = [];
    p.on('console', m => { if (['error', 'warning'].includes(m.type())) errors.push(m.type() + ': ' + m.text()); });
    p.on('pageerror', e => errors.push('pageerror: ' + e.message));
    await p.route('https://sandbox.invalid/*', route => route.fulfill({
      path: dir + '/' + new URL(route.request().url()).pathname.slice(1),
      contentType: 'text/html',
      headers: { 'content-security-policy': csp, 'x-content-type-options': 'nosniff' },
    }));
    for (const name of names) {
      errors.length = 0;
      await p.goto('about:blank');
      await p.goto('https://sandbox.invalid/' + name + '.html');
      const steps = [];
      // A real tap or click. When the arrow cannot be hit, record it and press by script, to go on.
      const press = async sel => {
        try {
          options.hasTouch ? await p.tap(sel, { timeout: 2500 }) : await p.click(sel, { timeout: 2500 });
        } catch (e) {
          steps.push('TAP-FAILED' + sel.slice(6));
          await p.evaluate(s => document.querySelector(s).click(), sel);
        }
      };
      const measure = async step => {
        await p.waitForTimeout(500);
        const shown = await p.evaluate(() => [...document.querySelectorAll('[data-v]')]
          .filter(w => !w.hidden).map(w => w.dataset.v).join());
        const scroll = [];
        for (const el of await p.locator('iframe').elementHandles()) {
          if (!(await el.isVisible())) continue;
          scroll.push(await (await el.contentFrame()).evaluate(() =>
            document.querySelector('.box') ? document.querySelector('.box').scrollTop : scrollY));
        }
        steps.push(`${step}:${shown}=${scroll.join('/')}`);
      };
      await p.waitForTimeout(500);
      const l = await p.evaluate(() => {
        const pill = document.querySelector('.mk-sw').getBoundingClientRect();
        return {
          origin: window.origin,
          touch: navigator.maxTouchPoints > 0 || 'ontouchstart' in window,
          dpr: devicePixelRatio,
          layout: document.documentElement.clientWidth,
          scrollW: document.documentElement.scrollWidth,
          visual: Math.round(visualViewport.width),
          scale: Math.round(visualViewport.scale * 1000) / 1000,
          pill: Math.round(pill.left) + '..' + Math.round(pill.right) + ' h' + Math.round(pill.height),
        };
      });
      await p.screenshot({ path: `${dir}/${engine}-${profile}-${name}.png` });
      await measure('load');
      await press('.mk-sw .next');
      await measure('next');
      await p.reload();
      await measure('reload');
      await press('.mk-sw .prev');
      await measure('prev');
      await p.keyboard.press('ArrowRight');
      await measure('arrow');
      rows.push(`${profile} ${name} | origin=${l.origin} touch=${l.touch} dpr=${l.dpr} layout=${l.layout} scrollW=${l.scrollW} visual=${l.visual} scale=${l.scale} pill=${l.pill} | ${steps.join(' ')}${errors.length ? ' | ' + [...new Set(errors)].join('; ') : ''}`);
    }
    await context.close();
  }
  return engine + ' ' + browser.version() + '\n' + rows.join('\n');
}
```

`find.js`:

```js
async page => {
  // Lists every box that scrolled on its own on the open page, and the first text rows visible in it.
  const out = [];
  const base = page.url().split('#')[0];
  for (const [w, h] of [[390, 844], [1280, 800]]) {
    await page.setViewportSize({ width: w, height: h });
    for (const id of ['560638', '2aec39']) {
      await page.goto('about:blank');
      await page.goto(base + '#/agents/' + id);
      await page.waitForTimeout(4000);
      out.push({ w, id, boxes: await page.evaluate(() => [...document.querySelectorAll('*')]
        .filter(el => el.scrollTop > 0 && el !== document.documentElement)
        .map(box => {
          const r = box.getBoundingClientRect();
          const seen = [];
          const walker = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
          for (let t = walker.nextNode(); t; t = walker.nextNode()) {
            const range = document.createRange();
            range.selectNodeContents(t);
            const b = range.getBoundingClientRect();
            if (t.textContent.trim() && b.top >= r.top && b.bottom <= r.bottom) seen.push(t.textContent.trim().slice(0, 70));
          }
          return { tag: box.tagName, scrollTop: box.scrollTop, scrollHeight: box.scrollHeight, clientHeight: box.clientHeight, first: seen.slice(0, 5), last: seen.slice(-4) };
        })), winY: await page.evaluate(() => scrollY) });
    }
  }
  return JSON.stringify(out);
}
```

`pick.py`:

```python
"""Make pick files from a real `gx mock save` output: its sections once per variant, plus the switcher.

usage: python3 -I pick.py <saved.html> <switcher-snippet.html> <outdir>
"""
import re
import sys

VIEWPORT = '<meta name="viewport" content="width=device-width, initial-scale=1">\n'
KEEP = "<style>[data-v][hidden]{display:block!important;visibility:hidden;height:0;overflow:hidden}</style>\n"
FIT = "<style>body{margin:0}[data-mock-state]{overflow-x:auto}</style>\n"

saved = open(sys.argv[1], encoding="utf-8").read()
snippet = open(sys.argv[2], encoding="utf-8").read()
sections = re.findall(r"<section data-mock-state=.*?</section>\n", saved, re.S)
assert len(sections) == 2, len(sections)

wrappers = ""
for key, label in (("A", "First draft"), ("B", "Second draft")):
    wrappers += '<section data-v="%s" data-name="%s">\n' % (key, label)
    for text in sections:
        wrappers += re.sub(r'(data-mock-state="|title=")(chat-[a-z]+)', lambda m: m.group(1) + key + "-" + m.group(2), text)
    wrappers += "</section>\n"

for name, extra in (("real-plain", ""), ("real-rules", KEEP + FIT)):
    page = (
        '<!doctype html>\n<html lang="en">\n<head>\n<meta charset="utf-8">\n' + VIEWPORT
        + "<title>Mock</title>\n</head>\n<body>\n" + wrappers + snippet + extra + "</body>\n</html>\n"
    )
    open("%s/%s.html" % (sys.argv[3], name), "w", encoding="utf-8").write(page)
```

`real.js`:

```js
async page => {
  // Replace <PROBE> by hand: run-code cannot read the environment.
  const dir = '<PROBE>';
  const csp = "sandbox allow-scripts; frame-ancestors 'self'; connect-src https://sandbox.invalid";
  const mobile = (w, h, sh, dpr) => ({ viewport: { width: w, height: h }, screen: { width: w, height: sh },
    deviceScaleFactor: dpr, isMobile: true, hasTouch: true });
  const profiles = { 'iphone-14': mobile(390, 664, 844, 3), 'pixel-7': mobile(412, 839, 915, 2.625) };
  const browser = page.context().browser();
  const engine = browser.browserType().name();
  const rows = [];
  for (const [profile, options] of Object.entries(profiles)) {
    const context = await browser.newContext(options);
    const p = await context.newPage();
    await p.route('https://sandbox.invalid/*', route => route.fulfill({
      path: dir + '/' + new URL(route.request().url()).pathname.slice(1), contentType: 'text/html',
      headers: { 'content-security-policy': csp, 'x-content-type-options': 'nosniff' },
    }));
    for (const name of ['real-plain', 'real-rules']) {
      await p.goto('about:blank');
      await p.goto('https://sandbox.invalid/' + name + '.html');
      const steps = [];
      const press = async sel => {
        try { await p.tap(sel, { timeout: 2500 }); } catch (e) {
          steps.push('TAP-FAILED' + sel.slice(6));
          await p.evaluate(s => document.querySelector(s).click(), sel);
        }
      };
      const measure = async step => {
        await p.waitForTimeout(800);
        const got = [];
        for (const el of await p.locator('iframe').elementHandles()) {
          if (!(await el.isVisible())) continue;
          const title = await el.getAttribute('title');
          got.push(title + ':' + await (await el.contentFrame()).evaluate(() => {
            const box = document.querySelector('[data-mock-scroll-top]');
            const r = box.getBoundingClientRect();
            const seen = [...box.querySelectorAll('p')].filter(e => {
              const b = e.getBoundingClientRect();
              return /^Reply/.test(e.textContent) && b.top >= r.top && b.bottom <= r.bottom;
            }).map(e => e.textContent.slice(6));
            return box.scrollTop + '[' + seen[0] + '-' + seen[seen.length - 1] + ']';
          }));
        }
        steps.push(step + ' ' + got.join(' '));
      };
      await p.waitForTimeout(500);
      const l = await p.evaluate(() => {
        const wide = [...document.querySelectorAll('[data-mock-state]')].find(s => s.querySelector('iframe').width === '1280' && s.offsetHeight);
        wide.scrollLeft = 10000;
        const state = `layout=${document.documentElement.clientWidth} scrollW=${document.documentElement.scrollWidth} scale=${visualViewport.scale} wideScrollLeft=${wide.scrollLeft}`;
        wide.scrollLeft = 0;
        return state;
      });
      await measure('load');
      await press('.mk-sw .next');
      await measure('next');
      await p.reload();
      await measure('reload');
      await press('.mk-sw .prev');
      await measure('prev');
      await p.screenshot({ path: `${dir}/${engine}-${profile}-${name}.png` });
      rows.push(`${profile} ${name} | ${l} | ${steps.join(' | ')}`);
    }
    await context.close();
  }
  return engine + ' ' + browser.version() + '\n' + rows.join('\n');
}
```
