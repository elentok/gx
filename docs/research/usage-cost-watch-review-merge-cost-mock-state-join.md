# Can saved mock states be joined into one file that looks like the live app?

Research for `usage-cost-watch-review-merge-cost/14`. Run on 2026-12-07, repo at `b146da488`,
`playwright-cli` 0.1.23, macOS, headless Chromium. The pages came from the gx `mixed` fixture.

## Answer

Yes, one file can hold all the states, but not in the form `skills/gx-prototype/UI.md` implies today
(the state's elements placed directly in a box). Each `<section data-mock-state>` must hold an
`<iframe srcdoc>` with the whole saved document of that state.

| Question | Answer |
| --- | --- |
| What must go into a section? | The whole document: `<html>` and `<body>` attributes, every body child (portals included), its own CSS, form values, and markers for hover, focus and scroll. |
| How do rules from different states combine? | They do not. Each iframe is its own document with its own style sheet. |
| Do part crops match the live app pixel for pixel? | Yes, when the check loads the state's `srcdoc` as the page. 126 of 130 shots were identical. The other 4 differ only in anti-aliasing. No when the check shoots through the iframe: 78 of 130, and a part taller than the frame is cut off. |
| Does a fixed or portal element leave its box? | No. An iframe clips its content. |
| Smallest format change | The section holds an iframe, gets `data-mock-height`, and the part and state shots load the `srcdoc` first. |

## Test setup

Nine states, each saved from the live app at its own size.

| State | Size | What it tests |
| --- | --- | --- |
| `epics` | 1280x800 | plain page |
| `epics-phone` | 390x800 | phone layout |
| `hover-button` | 1280x800 | `:hover` |
| `gear-menu` | 1280x800 | open menu, portal child of `body` |
| `filter-typed` | 900x800 | typed input value, focus |
| `jump-search` | 900x700 | `position: fixed` dialog with a typed value |
| `new-workspace` | 1280x800 | modal in a portal with a full-screen overlay and a typed value |
| `stats-phone` | 390x700 | 9354 px tall page, 39 parts |
| `stats-scrolled` | 390x700 | the same page scrolled to 2000 px |

The save script of this probe is `capture.js` below. The joined files were served on a made-up URL
with the hosted-file policy `sandbox allow-scripts; frame-ancestors 'self'; connect-src 'none'`
(`server/web/filesheaders.go`). The page made no other request and logged no console error.

## What each state's document must carry

| Part of the document | Seen in the run | How to save it |
| --- | --- | --- |
| `<html>` attributes | `lang`, `data-input` (`pointer` or `keyboard`), a `style` with `--shell-strips-height` and `--page-header-bottom` that differs per state | clone `document.documentElement` |
| `<body>` attributes | none in gx | the same clone |
| Portal nodes | the menu popper and the modal are direct children of `body`, next to `#root` | the same clone, never `#root` only |
| CSS | 142 to 187 rules per state | serialize `document.styleSheets` into one `<style data-mock-inlined>` and inline every `url()` |
| Input values | React already set the `value` attribute of its text inputs. The Stats `<select>` and checkbox had none. | copy `value`, `checked`, `selected` and textarea text from the live elements |
| `:hover`, `:focus`, `:focus-visible`, `:focus-within`, `:active` | present in 9 of 9 states (at least `:hover`) | set `data-mock-ps-<name>` on matching elements and rewrite the selectors to that attribute |
| Adjacent text nodes | 8 to 18 per state | put an empty comment between them |
| Scroll position | 2000 px in `stats-scrolled` | see below |
| Part names | a closed menu stays in the DOM with its `data-mock-part` | drop the marker from elements that are not rendered, then fail on a duplicate |

Notes:

- `outerHTML` joins adjacent text nodes, which moves glyphs by a fraction of a pixel. The first run,
  without the comments, had differences such as 34 pixels in one character of the version menu item.
  With them, those differences were gone.
- The closed menus with a repeated `data-mock-part="menu"` showed up while exploring the live page
  (a locator matched two hidden menus).
- The run did not include a control without the hover and focus rewrite. A static file cannot
  hold those states by itself.

Scroll has two ways without a click:

| Way | Run | Browsers |
| --- | --- | --- |
| A 1 px element at the offset with `scroll-initial-target: nearest` | the frame loaded at 2000 px, the outer page stayed at 0 | Chrome 133 and later only. Firefox and Safari do not support it ([MDN compat data](https://github.com/mdn/browser-compat-data/blob/main/css/properties/scroll-initial-target.json)). |
| `<script>scrollTo(0, 2000)</script>` in the `srcdoc` | the frame loaded at 2000 px under the hosted policy, the outer page stayed at 0 | any browser that runs scripts. Only Chromium was run. `testutil/mocklint` refuses every `<script>` today. |

## How rules combine

- The nine states held 308 distinct rules. Only 86 were in every state.
- Emotion adds a rule when a component renders, so the order differs between states. 50 adjacent
  rule pairs were out of order against one merged list.
- With one iframe per state nothing is merged, so no state can change another.
- The cost is size. The nine-state file was 2,937,544 bytes. Each state carries its own fonts
  (108,853 base64 characters). The merged file was 1,422,089 bytes.

`go run ./testutil/mocklint/cmd` passed the joined file with no finding. With a single-quoted
`srcdoc` (only `&` and `'` escaped), `data-mock-part="x"` stays literal in the file, so the name
search in `tickets/mockcheck/names.go` and the `rg` command in `MOCK-CHECK.md` still find the names.

## Pixel results

Each live shot (9 viewports and 121 part crops) was compared with the same shot of the joined file.

| How the file was shot | Identical | Worst difference |
| --- | --- | --- |
| `top`: the state's `srcdoc` loaded as the page, at its width and height | 126 of 130 | anti-aliasing, channel delta up to 45 on a few pixels |
| `frame`: through the iframe, window at the state's size | 78 of 130 | `metric-cards` (1199 px tall in a 700 px frame) is cut off |
| `wide`: through the iframe, window at 1280x900 | 91 of 130 | the same cut |
| `flat`: one merged document, window at the state's size | 16 of 130 | the same cut. Most others are delta 1. |

The 4 `top` differences:

- `epics--page` (139 px) and `filter-typed` (78 px) are on rounded button corners and the three-dot
  icon. A marked-up copy of each showed no other pixel.
- `jump-search--palette` (56 px) and `jump-search` (13 px) are the live app's own variation.

Two captures of the live app alone gave 117 of 130 identical shots. They differed in the mascot icon
(527 px), the same 56 and 13 px in `jump-search`, a sidebar button (40 px) and the web performance
numbers on the Stats page. A pixel check needs this tolerance even between two live shots.

Through the iframe, most of the other differences are delta 1. `jump-search` differs by up to 19
under the dialog's shadow. Two viewport shots differ by up to 40.

## Fixed and portal elements

In the iframe form, the fixed dialog sat at 220,84 (460x162) inside its 900x700 frame, and the modal
overlay was exactly 1280x800. The phone sidebar sits at x -344, off screen, as in the live app.
Nothing can paint outside an iframe.

Two traps:

- The `[data-mock-state="s"] [data-mock-part="p"]` selector of `UI.md` and `MOCK-CHECK.md` matches
  nothing, because a CSS selector does not cross into a frame. Playwright needs
  `locator('[data-mock-state="s"] iframe').contentFrame().locator('[data-mock-part="p"]')`.
- `playwright-cli screenshot` through a frame that is off screen timed out at "waiting for element
  to be stable". It worked after a scroll to the iframe. The cause (the browser pausing frames that
  are off screen) is inferred.

## Why one merged document does not work

The flat file put each state's body in a box with `overflow: hidden` and `transform`, which keeps
fixed elements inside the box.

- Media queries and viewport units follow the window, not the box. gx has rules with
  `min-width: 48rem`, `64rem`, `30rem`, `max-width: 29.9975rem` and `vw`/`vh`/`dvh` units. Seen in a
  1280x900 window, `stats-phone` showed three narrow columns instead of one, with overlapping axis
  labels. `jump-search` differed from the live shot by 44,837 pixels.
- The merged style sheet cannot keep each state's rule order.
- `<html>` attributes and `body` rules exist once per document.
- A part taller than the box is cut off.

A declarative shadow root per state would separate the CSS, but media queries and viewport units
would still follow the window. This was not run.

## Format change

One self-contained file stays. The change to the stored format:

```html
<section data-mock-state="gear-menu" data-mock-width="1280" data-mock-height="800">
  <iframe title="gear-menu" width="1280" height="800" srcdoc='<!doctype html><html ...>'></iframe>
</section>
```

- The section holds only the iframe (the probe also put a caption above it).
- `data-mock-height` is new. Menus, dialogs and `dvh` layouts depend on it.
- A part or state shot loads the `srcdoc` as the page at `data-mock-width` by `data-mock-height`.
  The part selector is then `[data-mock-part="p"]`, the same as on the built page. A state shot is
  the viewport.
- This touches the "Mark up the stored file" and "Render check" parts of `UI.md`, and steps 4 and 6
  of `skills/gx-ui-check/MOCK-CHECK.md`.

A hand-written standalone mock has its parts directly in the section. The shot step can serve both:
load the `srcdoc` when the section has an iframe, otherwise use the section.

## What the mock command must do

1. Save each state at its own width and height, with everything in the table above.
2. Write the iframe form, with single-quoted `srcdoc`.
3. Shoot stored states by loading the `srcdoc` as the page. Offer this as a gx command, so the
   render check and the mock check share it and no Agent writes the frame handling.
4. Fail on a duplicate rendered part name and on a failed asset fetch.
5. Compare live and stored shots with a tolerance, or show both to the Agent. An exact-match gate
   would fail on live-app noise.

## Not probed

- Safari, Firefox and a real phone. Media features such as `hover`, `pointer` and
  `prefers-color-scheme` come from the viewer's browser, so a viewer on another device may see small
  differences (inferred).
- Scrolled inner containers (none of the nine states had one), `canvas`, native `<dialog>` or
  `popover` in the top layer (gx used none here), shadow roots, video and nested iframes.
- A project other than gx.
- The real `gx files url` page, which needs the person's login. The policy header was copied.

## Probe commands

Variables used below. In the scripts, replace `__P__` with the value of `P` and `__WEB__` with the
fixture's `web_url`.

```
REPO=<gx worktree at b146da488>
P=<empty scratch directory>
S=<browser session, the worktree directory name>
```

Setup. Run the fixture as a background shell call.

```
cd $REPO && gx brief web-build
cd $REPO && go run ./testutil/gxfixture mixed > $P/fx.json
until [ -s $P/fx.json ]; do sleep 2; done
cd $REPO && go run ./testutil/gxfixture open mixed
mkdir -p $P/shots
```

`$P/diff/go.mod` is `module probe` and `go 1.24`. Runs, in order:

```
cd $REPO && playwright-cli --raw -s=$S run-code --filename=$P/capture.js > $P/states.json
python3 -I $P/join.py $P/states.json $P
cd $REPO && playwright-cli --raw -s=$S run-code --filename=$P/compare.js > $P/report.json
go -C $P/diff run . $P/shots
cd $REPO && playwright-cli --raw -s=$S run-code --filename=$P/extra.js
go -C $P/diff run . $P/shots -v
cd $REPO && playwright-cli --raw -s=$S run-code --filename=$P/scroll-script.js
cd $REPO && go run ./testutil/mocklint/cmd $P/joined-frames.html $P/joined-flat.html
cd $REPO && playwright-cli -s=$S screenshot "[data-mock-state=\"gear-menu\"] iframe >> internal:control=enter-frame >> [data-mock-part=\"menu\"]" --filename=$P/verb.png
python3 -I $P/media.py $P/states.json
cp -r $P/shots $P/shots-run2
cd $REPO && playwright-cli --raw -s=$S run-code --filename=$P/capture.js > $P/states3.json
go -C $P/diff run . noise $P/shots-run2 $P/shots
go -C $P/diff run . mask $P/shots-run2/live-filter-typed.png $P/shots-run2/top-filter-typed.png $P/mask-filter.png
go -C $P/diff run . mask $P/shots-run2/live-epics--page.png $P/shots-run2/top-epics--page.png $P/mask-epics.png
```

The `screenshot` verb failed with the timeout right after `extra.js`, and passed after
`await page.locator('[data-mock-state="gear-menu"] iframe').scrollIntoViewIfNeeded()`.

Cleanup:

```
cd $REPO && playwright-cli -s=$S close
cd $REPO && go run ./testutil/gxfixture stop <pid>
```

`$P/capture.js`:

```js
// For each state: drive the live app, save the whole document, then screenshot the live
// viewport and every visible data-mock-part. Returns [{name,width,height,doc,...}].
async page => {
  const OUT = '__P__/shots';
  const base = '__WEB__/';
  const shot = { scale: 'css', animations: 'disabled', caret: 'hide' };
  const settle = () => page.evaluate(async () => {
    await document.fonts.ready;
    await Promise.all(document.getAnimations()
      .filter(a => a.effect.getComputedTiming().endTime !== Infinity)
      .map(a => a.finished.catch(() => {})));
    await new Promise(ok => requestAnimationFrame(() => requestAnimationFrame(ok)));
  });
  const heading = () => page.getByRole('heading').first().waitFor();

  const states = [
    { name: 'epics', width: 1280, height: 800, hash: '#/epics' },
    { name: 'epics-phone', width: 390, height: 800, hash: '#/epics' },
    { name: 'hover-button', width: 1280, height: 800, hash: '#/epics', act: async () => {
      await page.getByRole('button', { name: 'New design' }).hover(); } },
    { name: 'gear-menu', width: 1280, height: 800, hash: '#/epics', act: async () => {
      await page.getByRole('button', { name: 'Menu', exact: true }).click();
      await page.getByRole('menu', { name: 'Menu' }).waitFor(); } },
    { name: 'filter-typed', width: 900, height: 800, hash: '#/epics', act: async () => {
      await page.getByRole('searchbox', { name: 'Filter epics' }).fill('nothing here'); } },
    { name: 'jump-search', width: 900, height: 700, hash: '#/epics', act: async () => {
      await page.keyboard.press('Meta+k');
      if (!await page.getByRole('combobox').isVisible()) await page.keyboard.press('Control+k');
      await page.getByRole('combobox').fill('mix'); } },
    { name: 'new-workspace', width: 1280, height: 800, hash: '#/epics', act: async () => {
      await page.getByRole('button', { name: /^Workspace:/ }).click();
      await page.getByRole('menuitem', { name: /New workspace/ }).click();
      await page.getByRole('dialog').getByRole('textbox').first().fill('Side quests'); } },
    { name: 'stats-phone', width: 390, height: 700, hash: '#/stats' },
    { name: 'stats-scrolled', width: 390, height: 700, hash: '#/stats', act: async () => {
      await page.evaluate(() => window.scrollTo(0, 2000)); } },
  ];

  const out = [];
  for (const s of states) {
    await page.setViewportSize({ width: s.width, height: s.height });
    await page.goto(base + s.hash);
    await page.reload();
    await heading();
    await page.mouse.move(0, 0);
    // Cards load after the heading; wait until the page height stops changing.
    let last = -1;
    for (let i = 0; i < 40; i++) {
      const h = await page.evaluate(() => document.documentElement.scrollHeight);
      if (h === last) break;
      last = h;
      await page.waitForTimeout(500);
    }
    if (s.act) await s.act();
    await page.waitForTimeout(600);
    await settle();

    const saved = await page.evaluate(async () => {
      // Parts the app does not carry itself (portal content).
      const mark = (el, n) => { if (el && !el.dataset.mockPart) el.dataset.mockPart = n; };
      mark(document.querySelector('[role="menu"][data-state="open"]'), 'open-menu');
      document.querySelectorAll('[role="dialog"]').forEach(d => { if (d.getClientRects().length) mark(d, 'open-dialog'); });
      mark(document.querySelector('h1')?.parentElement?.parentElement, 'page-head');

      const PSEUDO = ['focus-visible', 'focus-within', 'focus', 'hover', 'active'];
      const marked = [];
      for (const p of PSEUDO) for (const el of document.querySelectorAll(':' + p)) {
        el.setAttribute('data-mock-ps-' + p, ''); marked.push([el, 'data-mock-ps-' + p]);
      }

      const ser = r => {
        if (r.cssRules && !r.style) return r.cssText.slice(0, r.cssText.indexOf('{') + 1) + [...r.cssRules].map(ser).join(' ') + ' }';
        if (!r.style || ![...r.style].some(p => r.style.getPropertyValue(p) === '')) return r.cssText;
        let el = null;
        try { el = document.querySelector(r.selectorText); } catch {}
        const decls = [...r.style].map(p => {
          let v = r.style.getPropertyValue(p);
          if (v === '' && el) v = getComputedStyle(el).getPropertyValue(p);
          return v === '' ? '' : p + ': ' + v + (r.style.getPropertyPriority(p) ? ' !important' : '') + ';';
        });
        return r.selectorText + ' { ' + decls.filter(Boolean).join(' ') + ' }';
      };
      const rules = [];
      for (const ss of [...document.styleSheets, ...document.adoptedStyleSheets]) for (const r of ss.cssRules) rules.push(ser(r));

      const dataURL = async u => {
        const res = await fetch(u);
        if (!res.ok) throw new Error('asset ' + u + ' ' + res.status);
        const blob = await res.blob();
        return await new Promise((ok, no) => { const f = new FileReader(); f.onload = () => ok(f.result); f.onerror = no; f.readAsDataURL(blob); });
      };
      let css = rules.join('\n');
      for (const u of [...new Set([...css.matchAll(/url\("?([^")]+)"?\)/g)].map(m => m[1]))]) {
        if (u.startsWith('data:') || u.startsWith('#')) continue;
        css = css.split(u).join(await dataURL(u));
      }
      const dyn = /(?<!\\):(focus-visible|focus-within|focus|hover|active)(?![\w-])/g;
      css = css.replace(dyn, '[data-mock-ps-$1]');

      const clone = document.documentElement.cloneNode(true);
      // Form state lives in properties, not attributes.
      const live = [...document.querySelectorAll('input,textarea,select')];
      const copy = [...clone.querySelectorAll('input,textarea,select')];
      const values = [];
      live.forEach((el, i) => {
        const c = copy[i];
        if (el.tagName === 'TEXTAREA') c.textContent = el.value;
        else if (el.tagName === 'SELECT') [...c.options].forEach((o, j) => o.toggleAttribute('selected', el.options[j].selected));
        else if (el.type === 'checkbox' || el.type === 'radio') c.toggleAttribute('checked', el.checked);
        else if (el.type !== 'file' && el.type !== 'password') c.setAttribute('value', el.value);
        if (el.value) values.push({ value: el.value, attrBefore: el.getAttribute('value') });
      });
      // A part that is not rendered here (a closed menu) must not claim its name.
      const liveParts = [...document.querySelectorAll('[data-mock-part]')];
      const copyParts = [...clone.querySelectorAll('[data-mock-part]')];
      const dropped = [];
      liveParts.forEach((el, i) => {
        const r = el.getBoundingClientRect();
        if (!el.getClientRects().length || !r.width || !r.height || getComputedStyle(el).visibility === 'hidden') {
          dropped.push(el.dataset.mockPart);
          copyParts[i].removeAttribute('data-mock-part');
          el.removeAttribute('data-mock-part');
        }
      });
      clone.querySelectorAll('script,style,link').forEach(e => e.remove());
      for (const img of clone.querySelectorAll('img[src]')) {
        if (!img.getAttribute('src').startsWith('data:')) img.setAttribute('src', await dataURL(img.getAttribute('src')));
      }
      // outerHTML joins adjacent text nodes, which moves glyphs; a comment keeps them apart.
      const walker = document.createTreeWalker(clone, NodeFilter.SHOW_TEXT);
      const joined = [];
      for (let t = walker.nextNode(); t; t = walker.nextNode()) {
        if (t.nextSibling?.nodeType === Node.TEXT_NODE && !t.parentElement.closest('textarea,title,style,option')) joined.push(t);
      }
      joined.forEach(t => t.after(document.createComment('')));
      if (window.scrollY) {
        const m = document.createElement('div');
        m.setAttribute('data-mock-scroll', '');
        m.setAttribute('style', `position:absolute;left:0;top:${window.scrollY}px;width:1px;height:1px;scroll-initial-target:nearest;scroll-snap-align:start`);
        clone.querySelector('body').appendChild(m);
      }
      const style = document.createElement('style');
      style.setAttribute('data-mock-inlined', '');
      style.textContent = css;
      clone.querySelector('head').appendChild(style);
      marked.forEach(([el, a]) => el.removeAttribute(a));

      const parts = [...document.querySelectorAll('[data-mock-part]')].map(e => e.dataset.mockPart);
      const attrs = el => Object.fromEntries([...el.attributes].map(a => [a.name, a.value]));
      return {
        doc: '<!doctype html>' + clone.outerHTML,
        rules,
        htmlAttrs: attrs(document.documentElement),
        bodyAttrs: attrs(document.body),
        bodyKids: [...document.body.children].filter(e => e.tagName !== 'SCRIPT').map(e => e.id || e.tagName),
        values,
        pseudo: marked.map(([el, a]) => a.slice(13) + ':' + el.tagName),
        scrollY: window.scrollY,
        scrollHeight: document.documentElement.scrollHeight,
        innerScrolled: [...document.querySelectorAll('body *')].filter(e => e.scrollTop || e.scrollLeft).length,
        parts, dropped,
        duplicates: parts.filter((p, i) => parts.indexOf(p) !== i),
        joinedTextNodes: joined.length,
      };
    });

    await page.screenshot({ ...shot, path: `${OUT}/live-${s.name}.png` });
    const crops = [];
    for (const p of [...new Set(saved.parts)]) {
      const el = page.locator(`[data-mock-part="${p}"]`);
      if (await el.count() !== 1) continue;
      const box = await el.boundingBox();
      try {
        await el.screenshot({ ...shot, path: `${OUT}/live-${s.name}--${p}.png`, timeout: 5000 });
        crops.push({ part: p, h: Math.round(box.height), below: box.y + box.height > s.height });
      } catch (e) { crops.push({ part: p, error: e.message.split('\n')[0] }); }
      if (s.name === 'stats-scrolled' || s.name === 'stats-phone') await page.evaluate(y => window.scrollTo(0, y), saved.scrollY);
    }
    out.push({ name: s.name, width: s.width, height: s.height, crops, ...saved });
  }
  return JSON.stringify(out);
}
```

`$P/join.py`:

```python
"""Join captured states into one file two ways, and report what differs between states.

Usage: python3 -I join.py <states.json> <outdir>
  joined-frames.html  one <section> per state holding an <iframe srcdoc> of the whole saved document
  joined-flat.html    one <section> per state in one document, all CSS rules merged
"""
import html
import json
import sys

states = json.loads(json.loads(open(sys.argv[1], encoding="utf-8").read()))
out = sys.argv[2]

OUTER = (
    "body{margin:0}section{margin:0 0 24px}h2{margin:0;height:24px;line-height:24px;font-size:14px}"
    "iframe{border:0;display:block}"
)


def attr_single(s):
    # Single-quoted attribute: only & and ' need escaping, so data-mock-part="x" stays literal.
    return s.replace("&", "&amp;").replace("'", "&#39;")


def head(title):
    return ('<!doctype html><html lang="en"><head><meta charset="utf-8">'
            '<meta name="viewport" content="width=device-width,initial-scale=1">'
            f"<title>{title}</title>")


frames = [head("joined, one frame per state"), f"<style>{OUTER}</style></head><body>"]
for s in states:
    frames.append(
        f'<section data-mock-state="{s["name"]}" data-mock-width="{s["width"]}" data-mock-height="{s["height"]}">'
        f"<h2>{s['name']} ({s['width']}x{s['height']})</h2>"
        f'<iframe title="{s["name"]}" width="{s["width"]}" height="{s["height"]}" srcdoc=\''
        f"{attr_single(s['doc'])}'></iframe></section>"
    )
frames.append("</body></html>")
open(f"{out}/joined-frames.html", "w", encoding="utf-8").write("".join(frames))

merged, seen = [], set()
for s in states:
    css = s["doc"].split("<style data-mock-inlined=\"\">", 1)[1].split("</style>", 1)[0]
    for line in css.split("\n"):
        if line not in seen:
            seen.add(line)
            merged.append(line)
flat = [head("joined flat"), "<style data-mock-inlined>" + "\n".join(merged) + "</style>",
        "<style>section{position:relative;overflow:hidden;transform:translateZ(0);margin:0 0 24px}</style></head><body>"]
for s in states:
    body = s["doc"].split("<body", 1)[1].split(">", 1)[1].rsplit("</body>", 1)[0]
    style = s["htmlAttrs"].get("style", "")
    data_input = s["htmlAttrs"].get("data-input", "")
    flat.append(
        f'<section data-mock-state="{s["name"]}" data-mock-width="{s["width"]}" data-input="{data_input}" '
        f'style="width:{s["width"]}px;height:{s["height"]}px;{html.escape(style)}">{body}</section>'
    )
flat.append("</body></html>")
open(f"{out}/joined-flat.html", "w", encoding="utf-8").write("".join(flat))

print("name width htmlAttrs bodyAttrs bodyKids rules scrollY scrollHeight innerScrolled bytes")
for s in states:
    print(s["name"], s["width"], s["htmlAttrs"], s["bodyAttrs"], s["bodyKids"], len(s["rules"]),
          s["scrollY"], s["scrollHeight"], s["innerScrolled"], len(s["doc"].encode()))
    print("   values", s["values"], "pseudo", sorted(set(s["pseudo"])), "joinedTextNodes", s["joinedTextNodes"])
    print("   parts", len(s["parts"]), "dropped", s["dropped"], "duplicates", s["duplicates"])
    print("   crops", [(c["part"], c.get("h"), "below" if c.get("below") else "", c.get("error", "")) for c in s["crops"]])

all_rules = [r for s in states for r in s["rules"]]
common = set(states[0]["rules"]).intersection(*[set(s["rules"]) for s in states[1:]])
print("distinct rules", len(set(all_rules)), "in every state", len(common))
# Same two rules in a different order in two states: a merged sheet cannot keep both orders.
swaps = 0
first = {r: i for i, r in enumerate(dict.fromkeys(all_rules))}
for s in states:
    order = [first[r] for r in dict.fromkeys(s["rules"])]
    swaps += sum(1 for a, b in zip(order, order[1:]) if a > b)
print("adjacent rule pairs whose order differs from the merged order", swaps)
for s in states:
    font_bytes = sum(len(part.split('"', 1)[0]) for part in s["doc"].split("data:font/")[1:])
    print("font bytes", s["name"], font_bytes)
    break
```

`$P/compare.js`:

```js
// Screenshot every state and part of the joined files, served under the hosted-file CSP.
// frame-: outer viewport = the state's size. wide-: outer viewport 1280x900 for every state.
// top-: the state's srcdoc loaded as the page itself. flat-: the merged one-document file.
async page => {
  const P = '__P__';
  const OUT = P + '/shots';
  const CSP = "sandbox allow-scripts; frame-ancestors 'self'; connect-src 'none'";
  const shot = { scale: 'css', animations: 'disabled', caret: 'hide', timeout: 5000 };
  const serve = async (url, opts) => {
    await page.unroute(url);
    await page.route(url, r => r.fulfill({ contentType: 'text/html; charset=utf-8', headers: { 'content-security-policy': CSP }, ...opts }));
  };
  const FRAMES = 'https://sandbox.invalid/frames.html', FLAT = 'https://sandbox.invalid/flat.html', TOP = 'https://sandbox.invalid/top.html';
  await serve(FRAMES, { path: P + '/joined-frames.html' });
  await serve(FLAT, { path: P + '/joined-flat.html' });
  const requests = [], errors = [];
  const onReq = r => { if (!r.url().startsWith('data:') && !r.url().startsWith('https://sandbox.invalid/') && !r.url().startsWith('about:')) requests.push(r.url().slice(0, 100)); };
  const onCon = m => { if (m.type() === 'error') errors.push(m.text().slice(0, 160)); };
  page.on('request', onReq); page.on('console', onCon);
  const settle = frame => frame.evaluate(async () => {
    await document.fonts.ready;
    await Promise.all(document.getAnimations().filter(a => a.effect.getComputedTiming().endTime !== Infinity).map(a => a.finished.catch(() => {})));
    await new Promise(ok => requestAnimationFrame(() => requestAnimationFrame(ok)));
  });

  await page.goto(FRAMES);
  const states = await page.$$eval('[data-mock-state]', els => els.map(e => ({ name: e.dataset.mockState, width: +e.dataset.mockWidth, height: +e.dataset.mockHeight })));
  const report = {};

  for (const s of states) {
    const r = report[s.name] = {};
    const sel = `[data-mock-state="${s.name}"] iframe`;
    for (const [mode, vp] of [['frame', { width: s.width, height: s.height }], ['wide', { width: 1280, height: 900 }]]) {
      await page.setViewportSize(vp);
      await page.goto(FRAMES);
      await page.mouse.move(0, 0);
      const el = page.locator(sel);
      await el.scrollIntoViewIfNeeded();
      const frame = await (await el.elementHandle()).contentFrame();
      await settle(frame);
      if (mode === 'frame') {
        r.fonts = await frame.evaluate(() => [...document.fonts].map(f => f.status).join(','));
        r.inner = await frame.evaluate(() => [innerWidth, innerHeight, document.documentElement.scrollHeight, scrollY]);
        r.offset = await el.boundingBox();
        r.leaves = await frame.evaluate(() => [...document.querySelectorAll('body *')].filter(e => getComputedStyle(e).position === 'fixed' && e.getClientRects().length).map(e => { const b = e.getBoundingClientRect(); return [e.dataset.mockPart || e.tagName, Math.round(b.x), Math.round(b.y), Math.round(b.width), Math.round(b.height)]; }));
        r.parts = await frame.$$eval('[data-mock-part]', els => els.map(e => e.dataset.mockPart));
        r.outerScrollY = await page.evaluate(() => scrollY);
      }
      await el.screenshot({ ...shot, path: `${OUT}/${mode}-${s.name}.png` });
      for (const p of [...new Set(r.parts)]) {
        const part = page.frameLocator(sel).locator(`[data-mock-part="${p}"]`);
        try {
          await frame.evaluate(() => scrollTo(0, 0));
          await part.screenshot({ ...shot, path: `${OUT}/${mode}-${s.name}--${p}.png` });
        } catch (e) { (r[mode + 'Errors'] ||= []).push(p + ': ' + e.message.split('\n')[0]); }
      }
    }

    // The state's own document as the page.
    await page.goto(FRAMES);
    const srcdoc = await page.locator(sel).getAttribute('srcdoc');
    await page.setViewportSize({ width: s.width, height: s.height });
    await serve(TOP, { body: srcdoc });
    await page.goto(TOP);
    await settle(page);
    await page.screenshot({ ...shot, path: `${OUT}/top-${s.name}.png` });
    for (const p of [...new Set(r.parts)]) {
      try { await page.locator(`[data-mock-part="${p}"]`).screenshot({ ...shot, path: `${OUT}/top-${s.name}--${p}.png` }); }
      catch (e) { (r.topErrors ||= []).push(p + ': ' + e.message.split('\n')[0]); }
    }

    // Flat file at the state's own size.
    await page.goto(FLAT);
    await page.mouse.move(0, 0);
    await settle(page);
    const section = page.locator(`[data-mock-state="${s.name}"]`);
    try { await section.screenshot({ ...shot, path: `${OUT}/flat-${s.name}.png` }); }
    catch (e) { r.flatSection = e.message.split('\n')[0]; }
    r.flatLeaves = await section.evaluate(sec => { const s = sec.getBoundingClientRect(); return [...sec.querySelectorAll('*')].filter(e => ['fixed', 'absolute'].includes(getComputedStyle(e).position) && e.getClientRects().length).filter(e => { const b = e.getBoundingClientRect(); return b.width > 1 && b.height > 1 && (b.left < s.left - 1 || b.top < s.top - 1 || b.right > s.right + 1 || b.bottom > s.bottom + 1); }).map(e => e.dataset.mockPart || e.tagName + '.' + String(e.className).slice(0, 20)).slice(0, 6); });
    for (const p of [...new Set(r.parts)]) {
      try { await section.locator(`[data-mock-part="${p}"]`).screenshot({ ...shot, timeout: 1500, path: `${OUT}/flat-${s.name}--${p}.png` }); }
      catch (e) { (r.flatErrors ||= []).push(p + ': ' + e.message.split('\n')[0].slice(0, 80)); }
    }
    r.partsCount = r.parts.length; delete r.parts;
  }
  page.off('request', onReq); page.off('console', onCon);
  return JSON.stringify({ report, requests: [...new Set(requests)], errors: [...new Set(errors)] });
}
```

`$P/extra.js`:

```js
// 1. The flat file seen in one 1280x900 window (flatwide-*.png).
// 2. The frames file freshly loaded: does a saved scroll position move the outer page?
// 3. Does the UI.md part selector reach into a frame?
async page => {
  const P = '__P__';
  const FRAMES = 'https://sandbox.invalid/frames.html', FLAT = 'https://sandbox.invalid/flat.html';
  const shot = { scale: 'css', animations: 'disabled', caret: 'hide', timeout: 3000 };
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(FLAT);
  await page.evaluate(() => document.fonts.ready.then(() => 1));
  const flat = {};
  for (const name of ['epics-phone', 'filter-typed', 'jump-search', 'stats-phone']) {
    const section = page.locator(`[data-mock-state="${name}"]`);
    await section.screenshot({ ...shot, path: `${P}/shots/flatwide-${name}.png` });
    flat[name] = await section.evaluate(s => [...s.querySelectorAll('[data-mock-part]')].map(e => { const b = e.getBoundingClientRect(); return e.dataset.mockPart + ' ' + Math.round(b.width) + 'x' + Math.round(b.height); }).slice(0, 4));
  }
  await page.goto(FRAMES);
  await page.waitForTimeout(1000);
  const frame = await (await page.$('[data-mock-state="stats-scrolled"] iframe')).contentFrame();
  const scroll = { outer: await page.evaluate(() => scrollY), inner: await frame.evaluate(() => scrollY) };
  const noPierce = await page.locator('[data-mock-state="gear-menu"] [data-mock-part="menu"]').count();
  const through = await page.locator('[data-mock-state="gear-menu"] iframe >> internal:control=enter-frame >> [data-mock-part="menu"]').count();
  return JSON.stringify({ flat, scroll, noPierce, through });
}
```

`$P/scroll-script.js`:

```js
// Under the hosted CSP, swap the CSS scroll marker for a one-line script and read the scroll offset.
async page => {
  await page.goto('https://sandbox.invalid/frames.html');
  const el = page.locator('[data-mock-state="stats-scrolled"] iframe');
  await el.evaluate(f => {
    f.srcdoc = f.getAttribute('srcdoc')
      .replace(/<div data-mock-scroll[^>]*><\/div>/, '<script data-mock-scroll>scrollTo(0, 2000)</scr' + 'ipt>');
  });
  await page.waitForTimeout(1500);
  const frame = await (await el.elementHandle()).contentFrame();
  return JSON.stringify({ inner: await frame.evaluate(() => scrollY), outer: await page.evaluate(() => scrollY), marker: await frame.evaluate(() => document.querySelector('[data-mock-scroll]')?.tagName) });
}
```

`$P/media.py`:

```python
import collections
import json
import re
import sys

states = json.loads(json.loads(open(sys.argv[1], encoding="utf-8").read()))
conditions = collections.Counter()
units = collections.Counter()
for rule in {r for s in states for r in s["rules"]}:
    for m in re.findall(r"@media ([^{]+)\{", rule):
        conditions[m.strip()] += 1
    for m in re.findall(r"[0-9.]+(dvh|svh|lvh|vh|vw|vmin|vmax)\b", rule):
        units[m] += 1
print("media", dict(conditions))
print("viewport units", dict(units))
```

`$P/diff/main.go`:

```go
// Compare each live-<name>.png in a directory with <mode>-<name>.png.
// Usage: go run . <dir> [-v] | noise <dirA> <dirB> | mask <a.png> <b.png> <out.png>
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func load(p string) (image.Image, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

// differ returns the number of different pixels, the largest 8-bit channel delta and the bounding box.
func differ(x, y image.Image) (int, int, image.Rectangle) {
	n, delta, box := 0, 0, image.Rectangle{}
	b := x.Bounds()
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			r1, g1, b1, a1 := x.At(px, py).RGBA()
			r2, g2, b2, a2 := y.At(px, py).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				n++
				box = box.Union(image.Rect(px, py, px+1, py+1))
				for _, c := range [][2]uint32{{r1, r2}, {g1, g2}, {b1, b2}} {
					delta = max(delta, int(c[0]>>8)-int(c[1]>>8), int(c[1]>>8)-int(c[0]>>8))
				}
			}
		}
	}
	return n, delta, box
}

// noise compares the live-*.png files of two capture runs: the live app's own variation.
func noise(a, b string) {
	files, _ := filepath.Glob(filepath.Join(a, "live-*.png"))
	same := 0
	for _, f := range files {
		x, err := load(f)
		if err != nil {
			panic(err)
		}
		y, err := load(filepath.Join(b, filepath.Base(f)))
		if err != nil || x.Bounds() != y.Bounds() {
			fmt.Println("  ", filepath.Base(f), "missing or other size")
			continue
		}
		if n, delta, box := differ(x, y); n > 0 {
			fmt.Printf("   %s %d px in %v max delta %d\n", filepath.Base(f), n, box, delta)
			continue
		}
		same++
	}
	fmt.Printf("== live against live: %d of %d identical\n", same, len(files))
}

// mask writes b with every pixel that differs from a painted magenta.
func mask(a, b, out string) {
	x, err := load(a)
	if err != nil {
		panic(err)
	}
	y, err := load(b)
	if err != nil {
		panic(err)
	}
	img := image.NewRGBA(y.Bounds())
	draw.Draw(img, y.Bounds(), y, y.Bounds().Min, draw.Src)
	for py := 0; py < y.Bounds().Dy(); py++ {
		for px := 0; px < y.Bounds().Dx(); px++ {
			r1, g1, b1, _ := x.At(px, py).RGBA()
			r2, g2, b2, _ := y.At(px, py).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				img.Set(px, py, color.RGBA{255, 0, 255, 255})
			}
		}
	}
	f, err := os.Create(out)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

func main() {
	if os.Args[1] == "mask" {
		mask(os.Args[2], os.Args[3], os.Args[4])
		return
	}
	if os.Args[1] == "noise" {
		noise(os.Args[2], os.Args[3])
		return
	}
	dir := os.Args[1]
	verbose := len(os.Args) > 2
	live, _ := filepath.Glob(filepath.Join(dir, "live-*.png"))
	sort.Strings(live)
	for _, mode := range []string{"frame", "wide", "top", "flat", "flatwide"} {
		total, same, missing, worst := 0, 0, 0, 0
		var bad []string
		for _, l := range live {
			name := strings.TrimPrefix(filepath.Base(l), "live-")
			total++
			x, err := load(l)
			if err != nil {
				panic(err)
			}
			y, err := load(filepath.Join(dir, mode+"-"+name))
			if err != nil {
				missing++
				bad = append(bad, name+" no shot")
				continue
			}
			if x.Bounds() != y.Bounds() {
				bad = append(bad, fmt.Sprintf("%s size %v vs %v", name, x.Bounds().Size(), y.Bounds().Size()))
				continue
			}
			if n, delta, box := differ(x, y); n > 0 {
				worst = max(worst, delta)
				bad = append(bad, fmt.Sprintf("%s %d px of %d in %v max delta %d", name, n, x.Bounds().Dx()*x.Bounds().Dy(), box, delta))
				continue
			}
			same++
		}
		fmt.Printf("== %s: %d of %d identical, %d without a shot, largest channel delta %d\n", mode, same, total, missing, worst)
		limit := 40
		if verbose {
			limit = len(bad)
		}
		for i, b := range bad {
			if i == limit {
				fmt.Println("   ...", len(bad)-limit, "more")
				break
			}
			fmt.Println("  ", b)
		}
	}
}
```
