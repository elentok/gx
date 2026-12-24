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

## Probe commands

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
