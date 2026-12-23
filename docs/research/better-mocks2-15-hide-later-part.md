# Hiding a later ticket's part in a mock (gx:better-mocks2/15)

Read at `aabcc7574` (main). Every number below is a count of rows that are not `ok` in the
`look.tsv` that the real `gx mock look` wrote (`gx v0.62.0-2-gaabcc7574-dirty`).

## Short answer

- **Yes, gx can do this.** It works only if the hidden part is really gone from the page. CSS hiding
  is not enough.
- **Best result: hide in the running app before saving.** Hide the part, click to the state, let the
  app lay itself out, then leave the part out of the captured page. Of 17 cases, 15 gave 0 rows. One
  gave 1 row (a mouse highlight). The one case with an unnamed wrapper gave 7, and 0 once the name
  covered the wrapper.
- **Cheaper: remove the part from the stored mock at check time.** Good for normal layout. It fails
  where the app placed a popover with JavaScript, because a stored page cannot place it again.
- **Do not use `display:none` or `visibility:hidden` on the stored mock.** They left 79 and 134 rows
  in total.

## How it was measured

- I did not compare the old `gx:model-select` mocks with a build. Their sample data differs from the
  app (`gx:better-mocks2/02`), which would hide the effect of the hiding.
- Instead I saved a fresh mock with `gx mock save` from the current app on the `model-picker` fixture.
  It has the model picker parts that the `gx:model-select` mocks name. Three states: a chat page with
  the popover above the composer (1280x800), the same on a phone (390x844), and New chat with the
  popover below its button (1280x800).
- "A build that lacks the part" is the same app with the part not rendered at all (a React
  condition, switched by `localStorage`). These probe edits are not committed.
- Three parts are made up for the probe: `subline` (a line in a column), `badge` (an absolute box on
  top) and the `cancel` name on an existing button.
- Baseline, full mock against full build: **0 rows** in all three states.
- Each run compares every named part of the state except the hidden one and the parts inside it.
  A ticket compares only its own parts, so a real ticket check reports the same rows or fewer.

## Counts

Columns:

- **today**: nothing hidden.
- **display**, **visibility**: a CSS rule added to the stored mock.
- **remove**: `element.remove()` run in the stored mock.
- **remove+anchor**: remove, then move a popover that sits above its anchor down by the height it
  lost.
- **app, kept**: hidden in the running app before the clicks, then captured. The part stays in the
  stored page, hidden.
- **app, removed**: the same, and the part is left out of the stored page.

| Part (layout) | State | today | display | visibility | remove | remove+anchor | app, kept | app, removed |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| cancel (row) | chat | 3 | 0 | 0 | 0 | 0 | 0 | 0 |
| expand-button (row) | chat | 1 | 0 | 0 | 0 | 0 | 0 | 0 |
| harness (row) | new chat | 5 | 1 | 2 | 0 | 0 | 1 | 0 |
| subline (column, page) | chat | 31 | 9 | 27 | 8 | 8 | 1 | 0 |
| subline (column, dialog) | new chat | 21 | 10 | 18 | 9 | 9 | 1 | 0 |
| latest-model (column, popover above) | chat | 20 | 8 | 18 | 7 | 0 | 1 | 0 |
| more-models (column, popover above) | chat | 7 | 7 | 5 | 7 | 0 | 0 | 0 |
| effort (column, popover above) | chat | 8 | 7 | 6 | 7 | 0 | 0 | 0 |
| effort, build also lacks its wrapper | chat | 9 | 10 | 7 | 10 | 7 | 7 | 7 |
| disabled-reason (column, popover above) | chat | 15 | 10 | 12 | 9 | 2 | 1 | 0 |
| effort (column, popover above) | phone | 8 | 7 | 6 | 7 | 0 | 0 | 0 |
| latest-model (column, popover above) | phone | 20 | 8 | 18 | 7 | 0 | 2 | 1 |
| latest-model (column, popover below) | new chat | 13 | 0 | 11 | 0 | 0 | 0 | 0 |
| more-models (column, popover below) | new chat | 2 | 0 | 0 | 0 | 0 | 0 | 0 |
| effort (column, popover below) | new chat | 4 | 0 | 2 | 0 | 0 | 0 | 0 |
| badge (on top) | chat | 2 | 1 | 1 | 0 | 0 | 1 | 0 |
| badge (on top) | new chat | 2 | 1 | 1 | 0 | 0 | 1 | 0 |
| whole popover (on top) | chat | 8 | 0 | 0 | 0 | 0 | not run | not run |
| whole popover (on top) | new chat | 9 | 0 | 0 | 0 | 0 | not run | not run |
| **Total** | | **188** | **79** | **134** | **71** | **26** | **16** (17 cases) | **8** (17 cases) |

One extra run: the effort case with the wrapper hidden and left out too, in the app, gave **0**.

## What each way gets wrong

- **CSS hiding keeps the element.** `look.js` compares `child-count` from `childElementCount`, which
  counts hidden children. The container of a hidden part always reports one row.
- **`visibility:hidden` also keeps the space.** Everything after the part stays where it was, and the
  parent keeps its size. It was the worst of the three in most column cases.
- **A stored page cannot place a popover again.** The app's popover is placed by JavaScript. The
  capture holds the result as numbers (`top: 0; left: 0; transform: translate3d(var(--x), var(--y), 0)`).
  Remove a row from a popover that opens upwards and its top stays put, so every row below the gap
  reads as moved. `gx:model-select`'s saved mock holds 24 positioners of this kind.
- **The anchor fix covers only one half of that.** It handles a popover that shrinks. It does not
  handle a popover whose anchor moves because the hidden part is outside the popover (the `subline`
  cases, 8 and 9 rows). The stored page does not say which element a popover is attached to (here the
  app passes its own anchor rectangle).
- **Hiding in the app must happen before the clicks.** When I hid the part after the popover had
  opened, the chat `subline` case still had 9 rows: the app did not move the open popover.
- **The capture drops the name of a hidden part.** `capture.js` removes `data-mock-part` from an
  element that is not visible. So a stylesheet by part name stops matching in the saved page, and the
  hidden element comes back. gx must leave the element out during capture.

## Differences no hiding removes

- **Something the later ticket adds that has no name.** The effort row sits in a box with a border
  and padding. A build without the box is 13px shorter and lacks the divider: 7 rows or more in every
  way of hiding. **Do not skip these by rule**: they look exactly like a real missing border. Fix it at the
  source. The part name must cover everything the ticket adds, wrapper included. With that, 0 rows.
- **Mouse highlight.** A different row can be under the pointer after the layout changes (2 rows
  in `disabled-reason`, 1 in the phone `latest-model` case). `gx:better-mocks2/06` already decided
  that gx removes mouse highlights from both sides. `gx mock look` does not do it yet.
- **A parent that changes size is not a problem.** When the part is removed, the parent shrinks on
  both sides. No rule to skip parent sizes is needed, and such a rule would hide real errors.
- **A state that only the later part can reach.** If a click goes through a hidden part, or the whole
  state is the later part, this ticket cannot check that state. gx should skip it for this ticket.

## Recommendation

**Capture the hidden variant from the running app. Never hide with CSS.**

1. `gx mock save` takes a list of part names to leave out. It hides them before the clicks and
   `capture.js` drops them from the saved page. A state can then hold one variant per set of later
   parts.
2. Do this at ticket creation. `gx:better-mocks2/04` already re-saves the mock from the prototype
   then, and gx then knows which ticket builds which part (`## Mock check` parts).
3. The ticket's `look` and `shot` use the variant for the parts of tickets that are not done. The end
   check uses the full mock.
4. Add one line to `mock-parts.md`: a part name covers everything that ticket adds, wrapper and
   divider included.

Cost, stated plainly:

- The prototype must run at ticket creation, and again if tickets later move parts between them.
- Each variant of a state is about 300 KB (the 3-state probe mock is 925 KB).
- The set of hidden parts must be known at creation. That holds only if tickets that share a mock
  **state** are chained with `blocked_by`. Today `mock-parts.md` asks this only for tickets that edit
  one shared component.
- `gx mock save` must be able to leave parts out. None of this is built. I tried it by hiding the
  element from a script and removing it from the saved page with a second script, not by changing
  `capture.js`.

**The cheaper choice** is to remove the parts from the stored mock at check time. It needs no
prototype and works for any set of parts. In normal layout it gives 0 rows. With popovers placed by
JavaScript it gives false rows (26 in total here with the anchor fix, 71 without), and an Agent may
try to "fix" them.

## Open points

- Not tried: grid layouts, spacing set by sibling selectors (`space-y`, `:last-child`), text that
  wraps differently, popovers placed left or right, scrolled lists, and the `gx:better-mocks2`
  review mock.
- Not tried: the hidden variant for the whole-popover cases (not opening it gives the same page).
- A probe case first showed 8 false rows of 250px because the built page was scrolled and the mock
  was not. Filed as `gx:follow-ups/2433`.

## Probe commands

Set up:

```
WT=<a worktree of this repo at aabcc7574>
WORK=<an empty scratch directory>
git -C <repo> worktree add -b <branch> $WT main
pnpm --dir $WT/webui install --frozen-lockfile
```

Probe edits (never commit). New file `webui/src/probeOmit.ts`:

```ts
export const omit = (name: string) => (localStorage.getItem("probe-omit") ?? "").split(",").includes(name)
```

Then, importing `omit` in each file:

- `shell/ModelPopover.tsx`: add `!omit("latest-model") &&` to the `topRow` row, `!omit("more-models")`
  to `showMore`, `!omit("effort")` to `showEffort`, `!omit("effort-section")` to the
  `(showEffort || harness)` box, and `{!omit("harness") && (...)}` around the `harness` tablist.
- `shell/LatestModelBanner.tsx`: `if (!latest || omit("latest-model")) return null`.
- `shell/ModelPickerHost.tsx`: wrap the Cancel button in `!omit("cancel")` and give it
  `data-mock-part="cancel"`; add `!omit("disabled-reason")` to that text's condition.
- `design/Composer.tsx`: add `!omit("expand-button") &&` before `band(<Button ... expand-button>)`.
- `ui/expandable-text/PromptBox.tsx`: `const expandButton = omit("expand-button") ? null : (...)`;
  give `HeaderBand`'s box `position="relative"` and add after `{children}`:

```tsx
{!omit("subline") && (
  <Box data-mock-part="subline" fontSize="xs" color="text.dim">Probe line</Box>
)}
{!omit("badge") && (
  <Box data-mock-part="badge" position="absolute" top="4px" left="50%" w="40px" h="14px" bg="red.500" />
)}
```

Run:

```
gx brief -C $WT web-build
cd $WT && go run ./testutil/gxfixture --env model-picker > $WORK/fx.env    # background
cd $WT && go run ./testutil/gxfixture open <GXF_PID>
# put GXF_WEB_URL and the session id of GXF_PAGE_SESSION_1 into $WORK/states.json
cd $WT && gx mock save $WORK/states.json --out $WORK/mock/full.html -s <GXF_BROWSER_SESSION>
python3 -I $WORK/run.py  $WT $WORK <GXF_BROWSER_SESSION>
python3 -I $WORK/live.py $WT $WORK <GXF_BROWSER_SESSION>                          # part hidden after the clicks
env HIDE_BEFORE_CLICKS=1 python3 -I $WORK/live.py $WT $WORK <GXF_BROWSER_SESSION> # the "app" columns
python3 -I $WORK/wrapper.py $WT $WORK <GXF_BROWSER_SESSION>
cd $WT && go run ./testutil/gxfixture stop <GXF_PID>
playwright-cli -s=<GXF_BROWSER_SESSION> close
```

The `app` columns are `live=` and `live-remove=` of the `HIDE_BEFORE_CLICKS=1` run.

`states.json` (`URL` is `GXF_WEB_URL`, `SID` the session id):

```json
[
  {"name": "session", "width": 1280, "height": 800, "url": "URL#/agents/SID",
   "clicks": ["[data-model-button] >> nth=0"]},
  {"name": "newchat", "width": 1280, "height": 800, "url": "URL#/stats",
   "clicks": ["role=button[name=/New$/] >> nth=0", "role=menuitem[name='New chat']",
              "[role=dialog] [data-mock-part=session-header] button >> nth=0"]},
  {"name": "phone", "width": 390, "height": 844, "url": "URL#/agents/SID",
   "clicks": ["[data-model-button] >> nth=0"]}
]
```

`run.py`:

```python
"""Count gx mock look differences per way of hiding.
usage: python3 -I run.py <worktree> <workdir> <session> [state ...]
"""
import html, json, os, re, subprocess, sys

WT, WORK, SESSION = sys.argv[1], sys.argv[2], sys.argv[3]
ONLY = sys.argv[4:]
states = {s["name"]: s for s in json.load(open(f"{WORK}/states.json"))}
full = open(f"{WORK}/mock/full.html").read()

FRAME = re.compile(r'(<section data-mock-state="([^"]+)".*?srcdoc=\')(.*?)(\'></iframe>)', re.S)
docs = {m.group(2): m.group(3).replace("&#39;", "'").replace("&amp;", "&") for m in FRAME.finditer(full)}
PARTS = {n: re.findall(r'data-mock-part="([^"]+)"', d.split("<body", 1)[1]) for n, d in docs.items()}

FOOT = ["switch-bar", "cancel", "disabled-reason"]
NESTED = {"model-picker": ["picker-filter", "latest-model", "tier-row-light", "tier-row-strongest",
                           "more-models", "effort", "harness-row", "harness"] + FOOT}
# (label, state, hidden mock part, probe-omit value or None for "do not open the popover", layout)
CASES = [
    ("cancel", "session", "cancel", "cancel", "row"),
    ("expand-button", "session", "expand-button", "expand-button", "row"),
    ("harness", "newchat", "harness", "harness", "row"),
    ("subline", "session", "subline", "subline", "column, page"),
    ("subline", "newchat", "subline", "subline", "column, dialog"),
    ("latest-model", "session", "latest-model", "latest-model", "column, popover above"),
    ("more-models", "session", "more-models", "more-models", "column, popover above"),
    ("effort", "session", "effort", "effort", "column, popover above"),
    ("effort+wrapper", "session", "effort", "effort-section", "column, popover above"),
    ("disabled-reason", "session", "disabled-reason", "disabled-reason", "column, popover above"),
    ("effort", "phone", "effort", "effort", "column, popover above"),
    ("latest-model", "phone", "latest-model", "latest-model", "column, popover above"),
    ("latest-model", "newchat", "latest-model", "latest-model", "column, popover below"),
    ("more-models", "newchat", "more-models", "more-models", "column, popover below"),
    ("effort", "newchat", "effort", "effort", "column, popover below"),
    ("badge", "session", "badge", "badge", "on top"),
    ("badge", "newchat", "badge", "badge", "on top"),
    ("model-picker", "session", "model-picker", None, "on top"),
    ("model-picker", "newchat", "model-picker", None, "on top"),
]


def inject(doc, method, part):
    sel = f'[data-mock-part="{part}"]'
    if method in ("display", "visibility"):
        rule = "display:none" if method == "display" else "visibility:hidden"
        return doc.replace("</head>", f"<style>{sel}{{{rule}!important}}</style></head>", 1)
    if method == "remove":
        js = f"document.querySelector('{sel}')?.remove()"
    elif method == "anchor":
        # remove, then keep the lower edge of a popover that sits above its anchor
        js = (f"const el=document.querySelector('{sel}');"
              "const pos=el?.closest('[data-part=positioner]');"
              "const h=pos?.offsetHeight;el?.remove();"
              "if(pos&&pos.querySelector('[data-placement^=top]'))"
              "pos.style.setProperty('--y',(parseFloat(pos.style.getPropertyValue('--y'))+h-pos.offsetHeight)+'px')")
    else:
        return doc
    at = doc.rfind("</body>")
    return doc[:at] + f"<script>{js}</script>" + doc[at:]


def variant(state, method, part):
    def sub(m):
        if m.group(2) != state:
            return m.group(0)
        doc = inject(docs[state], method, part)
        return m.group(1) + doc.replace("&", "&amp;").replace("'", "&#39;") + m.group(4)
    path = f"{WORK}/mock/{state}-{part}-{method}.html"
    open(path, "w").write(FRAME.sub(sub, full))
    return path


def run(cmd):
    r = subprocess.run(cmd, cwd=WT, capture_output=True, text=True, timeout=120)
    return r.returncode, r.stdout + r.stderr


def open_built(state, omit, click_popover=True, css=""):
    s = states[state]
    clicks = s["clicks"] if click_popover else s["clicks"][:-1]
    js = f"""async page => {{
  await page.setViewportSize({{ width: {s['width']}, height: {s['height']} }});
  await page.goto('about:blank');
  await page.goto({json.dumps(s['url'])});
  await page.evaluate(v => localStorage.setItem('probe-omit', v), {json.dumps(omit)});
  // A blank page in between: reload() would restore the old scroll position.
  await page.goto('about:blank');
  await page.goto({json.dumps(s['url'])});
  await page.mouse.move(0, 0);
  await page.waitForTimeout(1200);
  if ({json.dumps(css)}) await page.addStyleTag({{ content: {json.dumps(css)} }});
  for (const sel of {json.dumps(clicks)}) await page.locator(sel).click({{ timeout: 5000 }});
  await page.waitForTimeout(1200);
  await page.evaluate(() => window.scrollTo(0, 0));
}}
"""
    path = f"{WORK}/open.js"
    open(path, "w").write(js)
    code, out = run(["playwright-cli", f"-s={SESSION}", "run-code", f"--filename={path}"])
    if code or "### Error" in out:
        sys.exit(f"open {state} omit={omit}: {out}")


def look(state, mock, exclude, outdir):
    cmd = ["gx", "mock", "look", mock, "--out", outdir, "-s", SESSION, "--state", state]
    for p in PARTS[state]:
        if p not in exclude:
            cmd += ["--part", p]
    code, out = run(cmd)
    if not os.path.exists(f"{outdir}/look.tsv"):
        sys.exit(f"look failed: {out}")
    rows = [l.split("\t") for l in open(f"{outdir}/look.tsv").read().splitlines()[1:]]
    bad = [r for r in rows if len(r) == 6 and r[5] != "ok"]
    if code:
        print(out, file=sys.stderr)
    return bad


results = []
for name in states:
    if ONLY and name not in ONLY:
        continue
    open_built(name, "")
    bad = look(name, f"{WORK}/mock/full.html", [], f"{WORK}/out/{name}-baseline")
    print(f"BASELINE {name}: {len(bad)} rows, {len(PARTS[name])} parts", flush=True)

for label, state, part, omit, layout in CASES:
    if ONLY and state not in ONLY:
        continue
    if part not in PARTS[state]:
        print(f"SKIP {state} {label}: not in mock {PARTS[state]}")
        continue
    exclude = [part] + NESTED.get(part, [])
    open_built(state, omit or "", click_popover=omit is not None)
    counts = {}
    for method in ("none", "display", "visibility", "remove", "anchor"):
        mock = f"{WORK}/mock/full.html" if method == "none" else variant(state, method, part)
        # "none" lists the hidden part too: that is what happens today
        skip = [] if method == "none" else exclude
        bad = look(state, mock, skip, f"{WORK}/out/{state}-{label}-{method}")
        counts[method] = len(bad)
    results.append((state, label, layout, counts))
    print(f"{state}\t{label}\t{layout}\t" + "\t".join(f"{k}={v}" for k, v in counts.items()), flush=True)

json.dump(results, open(f"{WORK}/results{'-' + '-'.join(ONLY) if ONLY else ''}.json", "w"), indent=1)
open_built(next(iter(states)), "")
```

`live.py`:

```python
"""Hide the part in the running app, capture with gx's capture.js, compare with the build.
usage: python3 -I live.py <worktree> <workdir> <session>
"""
import json, os, re, sys

# Reuse run.py's helpers without running its main loop.
src = open(os.path.join(sys.argv[2], "run.py")).read().split("results = []")[0]
exec(src)

capture = open(f"{WT}/mockcapture/capture.js").read()
BEFORE = os.environ.get("HIDE_BEFORE_CLICKS") == "1"


def capture_hidden(state, part):
    open_built(state, "", css=f'[data-mock-part="{part}"]{{display:none!important}}' if BEFORE else "")
    # Inline style and a marker: capture.js drops data-mock-part from a hidden element.
    mark = ("e => { e.style.setProperty('display', 'none', 'important');"
            " e.setAttribute('data-probe-omit', '') }")
    js = f"""async page => {{
  await page.locator({json.dumps(f'[data-mock-part="{part}"]')}).evaluate({mark});
  await page.waitForTimeout(1200);
  return await page.evaluate({json.dumps("(" + capture + chr(10) + ")()")});
}}
"""
    path = f"{WORK}/capture-run.js"
    open(path, "w").write(js)
    code, out = run(["playwright-cli", f"-s={SESSION}", "--raw", "run-code", f"--filename={path}"])
    if code:
        sys.exit(out)
    return json.loads(out)["doc"]


for label, state, part, omit, layout in CASES:
    if omit is None:
        continue
    doc = capture_hidden(state, part)
    open_built(state, omit)
    counts = []
    for method in ("live", "live-remove"):
        d = doc
        if method == "live-remove":
            at = d.rfind("</body>")
            d = d[:at] + "<script>document.querySelectorAll('[data-probe-omit]').forEach(e=>e.remove())</script>" + d[at:]

        def sub(m, d=d, state=state):
            if m.group(2) != state:
                return m.group(0)
            return m.group(1) + d.replace("&", "&amp;").replace("'", "&#39;") + m.group(4)

        mock = f"{WORK}/mock/{state}-{label}-{method}.html"
        open(mock, "w").write(FRAME.sub(sub, full))
        bad = look(state, mock, [part] + NESTED.get(part, []), f"{WORK}/out/{state}-{label}-{method}")
        counts.append(f"{method}={len(bad)}")
    print(f"{state}\t{label}\t{layout}\t" + "\t".join(counts), flush=True)
    for r in bad:
        print("    " + " | ".join(x[:70] for x in r[1:5]))
open_built(next(iter(states)), "")
```

`wrapper.py`:

```python
"""What if the part name covered the wrapper too?
usage: python3 -I wrapper.py <worktree> <workdir> <session>
"""
import json, os, sys

src = open(os.path.join(sys.argv[2], "run.py")).read().split("results = []")[0]
exec(src)

capture = open(f"{WT}/mockcapture/capture.js").read()
sel = ':has(> [data-mock-part="effort"])'
open_built("session", "", css=f"div{sel}{{display:none!important}}")
js = f"""async page => {{
  await page.locator({json.dumps("div" + sel)}).evaluate(e => e.setAttribute('data-probe-omit', ''));
  return await page.evaluate({json.dumps("(" + capture + chr(10) + ")()")});
}}
"""
open(f"{WORK}/capture-run.js", "w").write(js)
code, out = run(["playwright-cli", f"-s={SESSION}", "--raw", "run-code", f"--filename={WORK}/capture-run.js"])
if code:
    sys.exit(out)
doc = json.loads(out)["doc"]
at = doc.rfind("</body>")
doc = doc[:at] + "<script>document.querySelectorAll('[data-probe-omit]').forEach(e=>e.remove())</script>" + doc[at:]


def sub(m):
    if m.group(2) != "session":
        return m.group(0)
    return m.group(1) + doc.replace("&", "&amp;").replace("'", "&#39;") + m.group(4)


mock = f"{WORK}/mock/session-wrapper.html"
open(mock, "w").write(FRAME.sub(sub, full))
open_built("session", "effort-section")
bad = look("session", mock, ["effort"], f"{WORK}/out/session-wrapper")
print(f"session effort, hook on wrapper: {len(bad)}")
for r in bad:
    print("    " + " | ".join(x[:70] for x in r[1:5]))
```

## Claims

All read at `aabcc7574`.

| Claim | Proof |
| --- | --- |
| `gx mock look` has no way to hide or leave out a part of the mock. | `gx mock look --help`; `mockcapture/look.go` (`LookRequest`, `lookJob`). |
| Listing a part that the build lacks gives a `missing` row. | `mockcapture/look.go` (`compare`); the "today" column. |
| `child-count` counts hidden children; the tree walk skips hidden ones. | `mockcapture/look.js` (`childElementCount`, `descendants`). |
| The capture drops `data-mock-part` from an element that is not visible. | `mockcapture/capture.js:84-90`; the first `live.py` try, where a stylesheet by name had no effect on the saved page. |
| A saved popover holds its position as fixed numbers. | `rg 'data-part="positioner"'` on the probe mock and on `model-select/mocks/08-picker-mock-review-update.html` (24 matches). |
| `gx mock save` has no option to hide a part, and a state list takes only name, width, height, url and clicks. | `mockcapture/save.go` (`saveState`, `SaveRequest`). |
| gx already reads which parts each ticket builds, per mock file, state and width. | `tickets/mockmisses/units.go` (`Units`). |
| Chaining is asked only for tickets that edit one shared component. | `skills/gx-to-tickets/mock-parts.md` ("Tickets that edit one shared component are chained with `blocked_by`"). |
| `look` removes no mouse highlight. | `mockcapture/look.go`, `look.js`; the 2 rows in the `disabled-reason` case, with `:hover` true on a different row (probe in the page). |
| The counts above. | `run.py`, `live.py`, `wrapper.py` in `Probe commands`. The two new-chat columns come from the run at scroll 0. |
