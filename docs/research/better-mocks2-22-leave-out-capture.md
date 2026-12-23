# Leaving out a later ticket's part: the real capture run (gx:better-mocks2/22)

Read at `aabcc7574` (main). Each number is a count of rows that are not `ok` in the `look.tsv` that
the real `gx mock look` wrote. `gx mock save` and `gx mock look` were built from this branch with a
throwaway change to `mockcapture/capture.js` and `mockcapture/save.go` (diff in `Probe commands`).

## Short answer

- **It works. The decision of `gx:better-mocks2/15` holds.**
- **0 false rows** in all 18 cases where the part name covered everything the part adds: row, column,
  popover above and below, on top, grid, sibling-selector borders, submenu popovers left and right.
- **7 rows** in the one case where the name did not cover the part's wrapper. No capture change
  removes these. The name must cover the wrapper.
- **The saved state lacks the part.** It holds no `data-mock-part` for it and not gx's hiding rule.
  gx removes only the named element. A wrapper around it stays.
- **Scrolled box inside the page: not covered.** `gx mock save` drops the scroll of such a box, with
  or without leaving a part out (`gx:follow-ups/2448`).

## How it was measured

- One case is three runs of `gx mock look`:
  - **baseline**: full mock against full build.
  - **today**: full mock against a build that lacks the part.
  - **left out**: mock saved with `omit` against the same build.
- "A build that lacks the part" is the same app with the part not rendered (a React condition,
  switched by `localStorage`). These probe edits are not committed.
- Each case is a fresh `gx mock save`. No mock was edited after saving.
- Names the app does not have (cards, rows, menu items) were added by probe edits.
- Two sources of noise that are not about leaving parts out had to be removed:
  - The Stats page changes on each load (the browser's own performance samples). The stats response
    was frozen. Without this, the grid cases showed 7 to 36 rows of data differences.
  - Timers and spinners on the Design pages. The clock was fixed and animations turned off.
    Without this, the menu and table cases showed 3 to 54 rows.

## Counts

| Case | Layout | baseline | today | left out |
| --- | --- | --- | --- | --- |
| Cancel button | row | 0 | 3 | **0** |
| Harness tabs, New chat | row | 0 | 5 | **0** |
| Latest model row | column, popover above | 0 | 20 | **0** |
| "Pick another model" line | column, popover above | 0 | 15 | **0** |
| Effort row | column, popover above | 1 | 8 | **0** |
| Latest model row, New chat | column, popover below | 0 | 13 | **0** |
| Badge | on top (absolute) | 0 | 2 | **0** |
| Metric card, middle | grid (`auto-fill`) | 0 | 13 | **0** |
| Metric card, first | grid | 0 | 15 | **0** |
| Metric card, 700px wide | grid | 0 | 12 | **0** |
| Notification kind, first row | `_notFirst` divider | 0 | 23 | **0** |
| Notification kind, middle row | same | 0 | 18 | **0** |
| Ticket table, last row of card 1 | `_last` border | 0 | 17 | **0** |
| Ticket table, last row of card 2 | same | 0 | 6 | **0** |
| Menu item, submenu open to the left | popover left | 0 | 11 | **0** |
| Submenu item, to the left | popover left | 0 | 4 | **0** |
| Menu item, submenu open to the right | popover right | 0 | 10 | **0** |
| Submenu item, to the right | popover right | 0 | 4 | **0** |
| Effort row, build also lacks its bordered box | column, popover above | 1 | 10 | **7** |

## What the remaining rows are

- **The 7 wrapper rows.** The effort row sits in a box with a border and padding. The build lacks
  the box, the mock keeps it: `model-picker` `box` 438px against 425px, `box-y` 171px against 184px
  (the popover opens upwards), `child-count` 5 against 4, one `missing` `div`, and `box-y` of
  `picker-filter`, `latest-model` and `more-models`, each by 13px.
- **The 1 baseline row** in the two effort cases is one button's background, which reads as a mouse
  highlight (an inference). It came and went between runs.

## Cases the app does not have, and cases not run

- **`space-y`, `> * + *`, Chakra `Stack separator`, `divideY`:** none in `webui/src` (searched with
  `rg`). The sibling rules the app does use are `_notFirst`, `_last` and `& + &`. The first two ran.
- **A popover placed left or right** exists only as a menu submenu (`Menu.tsx`, `right-start`, which
  flips to the left when there is no room). No other `left` or `right` placement in `webui/src`.
- **Scrolled list.** The capture does not keep the scroll of a box inside the page. The chat at
  1280x380 had `scrollTop` 157; full mock against the same page gave `chat-text` `box-y` 151.7px
  against -5.3px. This is in the baseline, so leaving out a part cannot be measured on such a box.
  It differs from `gx:follow-ups/2433` (window scroll and fixed parts). Filed as
  `gx:follow-ups/2448`.
- **A whole popover as the left-out part** was not run again: a state that only the later part can
  reach is skipped for the earlier ticket (`gx:better-mocks2/15`).
- **A phone viewport** was not run for the popover cases (15 ran it with a simulated capture).
- **Text that wraps differently** and the `gx:better-mocks2` review mock were not tried.

## Faults found on the way

- `gx mock save` cannot save a Settings page: two parts are named `sidebar`. Already promoted
  (`gx:follow-ups-archived/2292`, to `gx:ready-follow-ups-6/49`, open). The probe renamed one part.
- `gx mock save` must refuse a desktop menu with an open submenu: both panels are named `menu`.
  Filed as `gx:follow-ups/2449`. The probe renamed the submenu panel.

## Recommendation

**Keep the decision of `gx:better-mocks2/15`: capture the variant from the running app, with the
part left out of the saved page. Never hide with CSS in the stored mock.** No change to
`gx mock look` is needed: it compares only the parts the mock holds.

The spec should say exactly this:

1. **State list.** A state takes an optional `omit`: a list of part names. It is per state.
2. **Hide before the first click.** After the page loads and settles, gx adds its own style sheet,
   marked `data-mock-omit`, with `[data-mock-part="<name>"]{display:none!important}` per name
   (`CSS.escape` the name). Never `visibility:hidden`. The app then lays out and places popovers
   without the part.
3. **The capture gets the same names.** Before any other step, `capture.js` removes from its clone
   every element with one of these names, with everything inside it. Removing (not hiding) is what
   lets `:first-of-type`, `:last-of-type`, grid and flex gap apply again in the stored page.
4. **The capture skips gx's own style sheet**, so the names do not reach the stored page.
5. **Fail loudly** when an element to be left out is still visible at capture (for example a click
   reloaded the page and dropped the style sheet).
6. **Fail when a name matched in no state** of the list (a typo or a renamed part). A name may be
   absent from some states. The capture already returns the names it removed; this check in `save.go`
   is not built in the probe.
7. **The part name covers everything the ticket adds**, wrapper, border and divider included. gx
   cannot guess the wrapper.
8. A click that goes through a left-out part fails (the element is hidden). That state is skipped
   for that ticket, as 15 said.

Points 1 to 5 are what ran here. Points 6 to 8 are rules; 8 follows from Playwright's click waiting
for a visible element and was not run.

One limit to state in the spec: in the running app the hidden element still counts for sibling
selectors, so a popover is measured with those rules applied to it. No case here showed a difference
from this. It was not tested with a popover whose size depends on such a rule.

## Claims

All read at `aabcc7574`.

| Claim | Proof |
| --- | --- |
| A state list takes only name, width, height, url and clicks today. | `mockcapture/save.go` (`saveState`, `DisallowUnknownFields`). |
| The capture drops only the name, not the element, of a hidden part today. | `mockcapture/capture.js:84-90`. |
| The capture edits a clone and inlines the CSSOM's sheets, so an added sheet would reach the mock unless skipped. | `mockcapture/capture.js:31-36`, `177-180`. |
| The capture refuses two visible parts with one name. | `mockcapture/capture.js:89-90`; the Settings run: `two rendered parts are named "sidebar"`. |
| The capture keeps only the window scroll. | `mockcapture/capture.js:37-38`, `274-283`; the chat run at 1280x380. |
| `look` compares only the parts the mock holds (and those asked for). | `mockcapture/look.go` (`lookState`). |
| The saved variant holds no `data-mock-part` of the left-out name and no `data-mock-omit`. | `run.py` counts (`trace`, `data-mock-omit`, `omit-selector` all 0 in each case). |
| `gx mock save` refuses a web build older than `webui/src`. | Probe: `refusing to save a mock from a stale web build`. |
| Two elements are named `sidebar` on a Settings page. | `webui/src/shell/AppShell.tsx:248`, `webui/src/settings/SettingsShell.tsx:154`. |
| Menu and submenu panels share the name `menu`. | `webui/src/ui/menu/Menu.tsx` (`Panel`, `data-mock-part="menu"`). |
| The counts. | `run.py` and the case files in `Probe commands`. |

## Probe commands

Set up:

```
WT=<a worktree of this repo at aabcc7574>
WORK=<an empty scratch directory>
git -C <repo> worktree add -b <branch> $WT main
pnpm --dir $WT/webui install --frozen-lockfile
```

The throwaway capture change (not committed as code; apply with `git apply`):

```diff
--- a/mockcapture/capture.js
+++ b/mockcapture/capture.js
@@ -1,5 +1,6 @@
 // Turns the page, as it looks now, into one standalone document. Run it as `(<this file>)()`.
 // It returns { doc, sample } and throws on anything it cannot carry over. It edits a clone only.
-async () => {
+// THROWAWAY (better-mocks2/22): `omit` names parts to leave out; the page already hides them.
+async (omit = []) => {
   const SWITCHER = ".mk-sw, mk-sw"
   const SWITCHER_SELECTOR = /\.mk-sw(?![\w-])/
@@ -44,4 +45,19 @@ async () => {
   }
 
+  const omitted = new Set()
+  const gone = new Set()
+  for (const el of live) {
+    const name = el.getAttribute("data-mock-part")
+    if (name === null || !omit.includes(name) || el.closest(SWITCHER)) continue
+    if (el.checkVisibility()) {
+      throw new Error(`part "${name}" is to be left out but the page still shows it`)
+    }
+    omitted.add(name)
+    gone.add(el)
+    for (const inner of el.querySelectorAll("*")) gone.add(inner)
+    copyOf.get(el).remove()
+  }
+  for (const el of gone) copyOf.delete(el)
+
   const images = []
   const partNames = new Set()
@@ -162,5 +178,6 @@ async () => {
   }
   const sheet = (s, base) => {
-    if (s.disabled) return ""
+    // gx's own hiding rule names the left-out parts, so it must not reach the mock.
+    if (s.disabled || s.ownerNode?.hasAttribute("data-mock-omit")) return ""
     let rules
     try {
@@ -283,4 +300,4 @@ async () => {
     doc = doc.slice(0, at) + line + doc.slice(at)
   }
-  return { doc, sample: clone.querySelector("[data-mock-sample]") !== null }
+  return { doc, sample: clone.querySelector("[data-mock-sample]") !== null, omitted: [...omitted] }
 }
--- a/mockcapture/save.go
+++ b/mockcapture/save.go
@@ -26,4 +26,15 @@ const (
   await page.mouse.move(0, 0);
   return true;
+}`
+	// THROWAWAY (better-mocks2/22): hides the left-out parts before the clicks, so
+	// the app lays out and places popovers without them.
+	omitScript = `async page => {
+  await page.evaluate(names => {
+    const style = document.createElement('style');
+    style.setAttribute('data-mock-omit', '');
+    style.textContent = names.map(n => '[data-mock-part="' + CSS.escape(n) + '"]{display:none!important}').join('');
+    document.head.append(style);
+  }, __JOB__);
+  return true;
 }`
 	clickScript = `async page => {
@@ -62,9 +73,11 @@ type saveState struct {
 	URL    string   `json:"url"`
 	Clicks []string `json:"clicks"`
+	Omit   []string `json:"omit,omitempty"` // THROWAWAY (better-mocks2/22)
 }
 
 type capturedState struct {
-	Doc    string `json:"doc"`
-	Sample bool   `json:"sample"`
+	Doc     string   `json:"doc"`
+	Sample  bool     `json:"sample"`
+	Omitted []string `json:"omitted"`
 }
 
@@ -199,4 +212,9 @@ func captureState(b Browser, s saveState) (capturedState, error) {
 		return got, err
 	}
+	if len(s.Omit) > 0 {
+		if err := step(omitScript, s.Omit); err != nil {
+			return got, err
+		}
+	}
 	for _, selector := range s.Clicks {
 		if err := step(clickScript, selector); err != nil {
@@ -210,5 +228,9 @@ func captureState(b Browser, s saveState) (capturedState, error) {
 	}
 	// The script is one function expression, called here inside the page.
-	call, err := json.Marshal("(" + captureScript + "\n)()")
+	omit, err := json.Marshal(append([]string{}, s.Omit...))
+	if err != nil {
+		return got, err
+	}
+	call, err := json.Marshal("(" + captureScript + "\n)(" + string(omit) + ")")
 	if err != nil {
 		return got, err
```

Probe edits to the app. New file `webui/src/probeOmit.ts`:

```ts
export const omit = (name: string) =>
  (localStorage.getItem("probe-omit") ?? "").split(",").includes(name)
```

Then, importing `omit` in each file (`<x>` is the item's id or label):

- `shell/LatestModelBanner.tsx`: `if (!latest || omit("latest-model")) return null`.
- `shell/ModelPopover.tsx`: `!omit("latest-model") &&` on the `topRow` row; `!omit("effort-section")`
  on the `(showEffort || harness)` box; `!omit("effort")` on `showEffort`; wrap the `harness` tablist
  in `{!omit("harness") && (...)}`.
- `shell/ModelPickerHost.tsx`: wrap Cancel in `!omit("cancel")` and give it `data-mock-part="cancel"`;
  `!omit("disabled-reason")` on that line's condition.
- `ui/expandable-text/PromptBox.tsx`: give `HeaderBand`'s box `position="relative"` and add after
  `{children}`, under `!omit("badge")`: `<Box data-mock-part="badge" position="absolute" top="4px"
  left="50%" w="40px" h="14px" bg="red.500" />`.
- `stats/WebPerformance.tsx`: `data-mock-part={`perf-${card.metric}`}` on `MetricCard`'s box; filter
  `cards` by `omit`.
- `settings/NotificationsOverview.tsx`: `data-mock-part={`kind-${k.id}`}` on each row; filter `kinds`.
- `design/WriterStatus.tsx`: `data-mock-part={`wr-${ticket.number}`}` on each `tr`; filter `tickets`.
- `workspaces/itemActions.tsx`: in `groupsOf` filter actions by `omit("item-<x>")`; in `entryOf` set
  `mockPart` to `item-<x>`, and give submenu items `mockPart: "sub-<x>"`, filtered by `omit`.
- `ui/menu/Menu.tsx`: `Panel` takes a `part` prop (default `menu`); the submenu passes `submenu`.
- `settings/SettingsShell.tsx`: rename the nav part `sidebar` to `settings-sidebar`.

Run. `gx mock save` refuses a stale web build, so rebuild and restart the fixture after each probe
edit:

```
cd $WT && gx brief web-build
cd $WT && go run ./testutil/gxfixture --env model-picker > $WORK/fx.env      # background
# also: --env stats-page, and --env --shape writing ticket-writers; one fixture per session at a time
cd $WT && go run ./testutil/gxfixture open <GXF_PID>
python3 -I $WORK/run.py $WT $WORK <GXF_BROWSER_SESSION> <GXF_GX> $WORK/<cases>.json
cd $WT && go run ./testutil/gxfixture stop <GXF_PID>
```

`run.py`:

```python
"""Save mocks with and without left-out parts, then count gx mock look rows.
usage: python3 -I run.py <worktree> <workdir> <session> <gx> <cases.json> [case ...]
A case: {name, url, width, height, clicks, omit: [mock parts], build: [names the built page lacks]}
"""
import json, os, re, subprocess, sys

WT, WORK, SESSION, GX, CASES = sys.argv[1:6]
ONLY = sys.argv[6:]


def run(cmd):
    r = subprocess.run(cmd, cwd=WT, capture_output=True, text=True, timeout=240)
    return r.returncode, r.stdout + r.stderr


def code(js, raw=False):
    path = f"{WORK}/step.js"
    open(path, "w").write(js)
    cmd = ["playwright-cli", f"-s={SESSION}"] + (["--raw"] if raw else []) + ["run-code", f"--filename={path}"]
    c, out = run(cmd)
    if c or "### Error" in out:
        raise RuntimeError(out[:1500])
    return out


def open_built(case, build):
    return code(f"""async page => {{
  await page.setViewportSize({{ width: {case['width']}, height: {case['height']} }});
  await page.goto('about:blank');
  await page.goto({json.dumps(case['url'])});
  await page.evaluate(v => localStorage.setItem('probe-omit', v), {json.dumps(",".join(build))});
  await page.goto('about:blank');
  await page.goto({json.dumps(case['url'])});
  await page.mouse.move(0, 0);
  await page.waitForTimeout(1500);
  for (const sel of {json.dumps(case['clicks'])}) await page.locator(sel).click({{ timeout: 5000 }});
  await page.waitForTimeout(1500);
}}""")


def save(case, omit, out):
    state = {k: case[k] for k in ("name", "width", "height", "url", "clicks")}
    if omit:
        state["omit"] = omit
    lst = out + ".states.json"
    json.dump([state], open(lst, "w"))
    c, text = run([GX, "mock", "save", lst, "--out", out, "-s", SESSION, "--shots", out + ".shots"])
    if c:
        raise RuntimeError("save: " + text[:1500])


def look(mock, outdir):
    c, text = run([GX, "mock", "look", mock, "--out", outdir, "-s", SESSION])
    tsv = f"{outdir}/look.tsv"
    if not os.path.exists(tsv):
        raise RuntimeError("look: " + text[:1500])
    rows = [l.split("\t") for l in open(tsv).read().splitlines()[1:]]
    return [r for r in rows if len(r) == 6 and r[5] != "ok"]


for case in json.load(open(CASES)):
    name = case["name"]
    if ONLY and name not in ONLY:
        continue
    build = case.get("build", case["omit"])
    d = f"{WORK}/c/{name}"
    os.makedirs(d, exist_ok=True)
    try:
        open_built(case, [])
        save(case, [], f"{d}/full.html")
        save(case, case["omit"], f"{d}/omit.html")
        doc = open(f"{d}/omit.html").read()
        full = open(f"{d}/full.html").read()
        trace = {p: (full.count(f'data-mock-part="{p}"'), doc.count(f'data-mock-part="{p}"'),
                     doc.count(f'data-mock-part=&quot;{p}')) for p in case["omit"]}
        marks = doc.count("data-mock-omit")
        sel = sum(doc.count(f'[data-mock-part="{p}"]') for p in case["omit"])
        open_built(case, [])
        base = look(f"{d}/full.html", f"{d}/base")
        open_built(case, build)
        today = look(f"{d}/full.html", f"{d}/today")
        rows = look(f"{d}/omit.html", f"{d}/left-out")
    except Exception as e:
        print(f"{name}: ERROR {e}", flush=True)
        continue
    print(f"{name}: baseline={len(base)} today={len(today)} left-out={len(rows)} "
          f"trace(full,omit,escaped)={trace} data-mock-omit={marks} omit-selector={sel}", flush=True)
    for r in (base[:4] if base else []):
        print("    base: " + " | ".join(x[:60] for x in r[1:6]))
    for r in rows[:25]:
        print("    " + " | ".join(x[:60] for x in r[1:6]))
```

Cases. `$M`, `$S` and `$T` are the `GXF_WEB_URL` of the `model-picker`, `stats-page` and
`ticket-writers` fixtures; `$SID` and `$TID` are the session ids of `GXF_PAGE_SESSION_1`. Each row
is one case object (`name`, size, `url`, `clicks`, `omit`):

| name | size | url | clicks | omit |
| --- | --- | --- | --- | --- |
| row-cancel | 1280x800 | `$M#/agents/$SID` | PICK | cancel |
| row-harness-newchat | 1280x800 | `$M#/stats` | NEW | harness |
| col-latest-popover-above | 1280x800 | `$M#/agents/$SID` | PICK | latest-model |
| col-reason-popover-above | 1280x800 | `$M#/agents/$SID` | PICK | disabled-reason |
| col-effort-popover-above | 1280x800 | `$M#/agents/$SID` | PICK | effort |
| col-latest-popover-below | 1280x800 | `$M#/stats` | NEW | latest-model |
| top-badge | 1280x800 | `$M#/agents/$SID` | PICK | badge |
| wrapper-not-named (`build`: effort, effort-section) | 1280x800 | `$M#/agents/$SID` | PICK | effort |
| grid-middle-card | 1280x900 | `$S#/stats/web-performance` | none | perf-cls |
| grid-first-card | 1280x900 | `$S#/stats/web-performance` | none | perf-lcp |
| grid-phone | 700x900 | `$S#/stats/web-performance` | none | perf-inp |
| sibling-first-row | 1280x900 | `$S#/settings/s/notifications` | none | kind-session-alert |
| sibling-middle-row | 1280x900 | `$S#/settings/s/notifications` | none | kind-paused-ticket |
| last-child-row-13 | 1280x900 | `$T#/d/demo:design-epic` | STATUS | wr-13 |
| last-child-row-14 | 1280x900 | `$T#/d/demo:design-epic` | STATUS | wr-14 |
| popover-left-parent | 1280x800 | `$T#/agents/$TID` | LEFT | item-star |
| popover-left-sub | 1280x800 | `$T#/agents/$TID` | LEFT | sub-Probe two |
| popover-right-parent | 1280x800 | `$T#/agents/$TID` | RIGHT | item-star |
| popover-right-sub | 1280x800 | `$T#/agents/$TID` | RIGHT | sub-Probe two |
| scrolled-chat-baseline | 1280x380 | `$T#/agents/$TID` | none | badge |

```
PICK   = ["[data-model-button] >> nth=0"]
NEW    = ["role=button[name=/New$/] >> nth=0", "role=menuitem[name='New chat']",
          "[role=dialog] [data-mock-part=session-header] button >> nth=0"]
STATUS = ["text=Status >> nth=0"]
LEFT   = ["role=button[name=\"More actions\"] >> nth=1", "[data-scope=menu][data-part=trigger-item]"]
RIGHT  = ["role=button[name=\"More actions\"] >> nth=0", "[data-scope=menu][data-part=trigger-item]"]
```

Before the `stats-page` grid cases, run once with
`playwright-cli -s=<session> run-code --filename=$WORK/freeze-stats.js`:

```js
async page => {
  let body = null;
  await page.context().route(/\/v1\/stats\?range=/, async r => {
    if (body === null) {
      const res = await r.fetch();
      body = { status: res.status(), headers: res.headers(), body: await res.body() };
    }
    await r.fulfill(body);
  });
}
```

Before the `ticket-writers` cases, make a second workspace and freeze time, each with `run-code`
(put the fixture's URL and session id in):

```js
async page => {
  await page.goto('<T>#/agents/<TID>');
  await page.waitForTimeout(2000);
  await page.locator('role=button[name=/^Workspace:/]').click();
  await page.locator('role=menuitem[name=/New workspace/]').click();
  await page.locator('role=dialog >> input').first().fill('Probe two');
  await page.keyboard.press('Enter');
  await page.waitForTimeout(2000);
}
```

```js
async page => {
  await page.context().clock.setFixedTime(new Date());
  await page.context().addInitScript(() => {
    addEventListener('DOMContentLoaded', () => {
      const s = document.createElement('style');
      s.textContent = '*,*::before,*::after{animation:none!important;transition:none!important}';
      document.head.append(s);
    });
  });
}
```

The chat's scroll was read on the 1280x380 page with:

```js
[...document.querySelectorAll('*')].filter(e => e.scrollTop > 0).map(e => e.tagName + ' ' + e.scrollTop)
```
