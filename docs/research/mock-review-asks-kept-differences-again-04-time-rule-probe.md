# The time rule in a real browser

Ticket: `gx:mock-review-asks-kept-differences-again/04`. Run at commit `3890f73bb`, with the swap
added to `mockcapture/look.js` for the run and then reverted. "Run" means a probe in
`Probe commands`. "Read" means source only.

## Short answers

- **Date forms work in the browser.** Every pair in the spec's clean and reported lists gave the
  wanted result through the real `Look` path. So did the extra web forms, with a UTC stamp.
- **The swap works on real fixture pages.** Two runs 2 to 3 minutes apart gave 13 differences
  without the rule and 0 with it, on two pages.
- **Boxes, text and scroll positions are kept**, also when the measuring throws.
- **The spec needs three changes.** As written, the rule hides real changes of counts such as
  "2 Decisions" to "3 Decisions", and it reports false differences in a scrolled box. Two existing
  ship gate cases also need new expected texts.
- The results above are for the swap **with both changes**, except where a failure is described.

## Failures and the spec changes they need

### 1. The month pattern matches ordinary words

The spec has `month = "(?:Jan|…|Dec)[a-z]*"`. With a number beside it, any word that starts with
those letters is read as a date.

| Mock | Built | Result with the spec pattern |
| --- | --- | --- |
| `2 Decisions` | `3 Decisions` | no difference (wrong) |
| `Decided 2` | `Decided 3` | no difference (wrong) |
| `4 Marked` | `5 Marked` | no difference (wrong) |
| `Separate 1` | `Separate 2` | no difference (wrong) |

**Spec change** ("The time rule", the `month` line). Allow only month names:

```js
const month = "(?:Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sep(?:t(?:ember)?)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)"
```

With it, all four pairs are reported and every date pair still passes (run). Add one such pair to
the reported list in the defect-pair and Verification sections.

### 2. Scroll anchoring moves a box during the swap

Chromium moves a scroll box in the same step when text above its view changes height. In a probe,
`scrollTop` 60 read as 40 right after the text changed, and as 60 after the text came back. The two
sides then are measured at different positions.

A 60px wide scroll box, stored position 60, with a time above the view that wraps on one side only
(`9s` against `2d 23h 59m`, both directions) gave nine false `box-y` rows of 20px each. The same
pairs were clean after the change below.

**Spec change** ("The time rule", the step): the script swaps, **puts every scroll position back**,
measures, puts the text back, and puts every scroll position back again. Add a clean pair: a time
that wraps above the view of a scrolled box.

Not reproduced, so not proven either way: a box whose position the real content had already
clamped below the stored one. Two "scrolled to the bottom" pairs passed. Positions put back are
the ones from before the swap, not the stored ones.

### 3. Two existing ship gate cases expect the real time words

`gx brief go-test ./mockcapture -run ShipGate -count=1` with the swap: every other gate passed, and
two cases of `TestShipGate_ElevenCases` failed (run). The rows are still found, with the same
verdict. Only the words in the value are now the fixed text.

| Case | Expected today | With the swap |
| --- | --- | --- |
| `p84`, `detail/p[4] element` | `… adds every ticket today.` | `… adds every ticket 00:00.` |
| `p29`, `spend-row/p[4] element` | `Forecast needs 3 days of data` | `Forecast needs 0m of data` |

**Spec change** (Testing Decisions or Verification): say that these two expected values change. Both
follow from the decision that every length and day word counts, also in a sentence.

## What ran and passed

### Date forms and layout pairs (run)

Through `Look` in the ship gate browser. Each side was a span beside a second span.

- **Spec clean pairs, all clean:** `gx · filed 36s ago`/`45s ago`; `dotfiles · 1s`/`3s`;
  `9s`/`10s`; `59s`/`1m`; `just now`/`2 min ago`; `5h limit`/`7d limit`; `14:05`/`09:30`;
  `Today 21:00`/`Tomorrow 08:30`; `Dec 12, 02:05 PM`/`Jan 3, 11:00 AM`; a new time equal to a
  neighbour's old time; a longer time that wraps in a 100px part; `9s` split into two text nodes,
  also split with words around it; a time outside a part that moves it.
- **Extra clean pairs:** `next start 2026-12-27T14:05:00Z`/`next start 2027-01-03T08:30:59.123Z`;
  `Last green 2026-12-26`/`2027-01-03`; `Today`/`Mon`; `Mon 14:02`/`Yesterday`;
  `12 Dec`/`3 Jan 2027`; `Fri, Oct 30`/`Monday, January 3`; `Archived Dec 12, 2026`/`Jan 3, 2027`;
  `last output 14:05:09`/`9:00:00`; `Runs out ~Mon 14:00`/`~Friday 9:00`; `04:37`/`0:07`;
  `in 9s`/`12s`; `1h 05m`/`41s`; `<1m ago`/`2d 3h ago`; `3 days`/`1 day`;
  `read 45s ago.`/`2m ago.`; `(8m)`/`(12m)`.
- **Spec reported pairs, all reported:** `filed 36s ago`/`added 36s ago` (exactly one `text` row);
  a missing time; `36s ago`/`14:05`; `36s`/`Dec 12`; `just now`/`Today`; `120 ms`/`130 ms`;
  `1.2 s`/`1.3 s`; `1.2M`/`1.3M`; `5-hour burn`/`7-hour burn`; `fix-5m-x`/`fix-7m-x`;
  `5 Mondays`/`6 Mondays`.
- A remaining difference shows the fixed text: `filed 0m ago` against `added 0m ago`.

### Two runs on real fixture pages (run)

A mock was saved from one fixture with `gx mock save`. The fixture was stopped, a new one started,
and `gx mock look` compared the mock with the new page.

| Page (scenario) | Matched parts | Installed `gx` (no rule) | With the swap |
| --- | --- | --- | --- |
| `#/follow-ups?project=gx` (`judge --shape board`) | 39 | 13 diff, all row ages | 0 diff |
| `#/schedules` (`schedules`) | 10 | 13 diff: clock texts, and boxes they moved | 0 diff |
| `#/schedules/demo:morning-pr-digest` (`schedules`) | 22 | 0 diff (no time in a text) | 0 diff |

### Boxes, text and scroll positions (run)

`look.js` itself was run on the fixture page, with checks just before and after the built page's
`extract` call. The viewport was 1280x600. The page was scrolled to 170, an added box with a
wrapping time to 60, and every app scroll box to its middle (`list` 303, `detail-scroll` 47).

| Check | Follow-ups | Schedules list |
| --- | --- | --- |
| Part boxes present / not fitting the real text | 39 / 0 | 10 / 0 |
| Parts the swap resized (so the fit check could fail) | 0 | 3, for example `next-run` 133.6px real, 74.3px measured |
| Every text node the same right after, and 300ms later | yes | yes |
| Every scroll position the same right after, and 300ms later | yes | yes |
| Both again when measuring throws while the text is swapped | yes | yes |
| `scroll` events seen by the page | 0 | 0 |

Only part boxes were compared with the real boxes. Child boxes come from the same pre-swap map.

### Each run seeds from the current time

Confirmed, by source and by the run.

- `testutil/gxfixture/main.go:233`: `now := time.Now()`, passed to `seed`
  (`testutil/gxfixture/startup.go:261`). Read.
- `testutil/gxfixture/main.go:128` and `:131` read `time.Now()` again for the `schedules` and
  `one-offs-page` scenarios, so line 232's "one clock reading" does not cover them.
  `testutil/gxfixture/spec/schedules.go:78-81` makes schedule times as `now` plus some hours. Read.
- Exception: the `spend` scenario takes `--now YYYY-MM-DD`, which pins the day
  (`testutil/gxfixture/spend.go:62-66`). Read.
- Two `schedules` fixtures showed `Next Today 11:01` and `Next Today 11:03`. Run.
- A row age also depends on how long the fixture has been running when it is read, not only on the
  seed.

## Notes for the implementer

- The new `try` block in the tested code is not re-indented.
- `skipped` moves above the swap, so the swap and the compare use one set.
- The tested swap records each element's box before the swap only when `measure` is set.
- `gx mock save` refuses `#/one-offs` and `#/schedules`, because each row repeats a part name
  (`two rendered parts are named "row-queued"`, `"schedule-row"`). For the `#/schedules` run, an
  init script in the browser kept each name on its first element only. This is why `#/one-offs` was
  not compared.

## Probe commands

Run from a checkout of `3890f73bb`. `$WT` is the checkout, `$S` any scratch directory.

### 1. The tested swap

Apply to `mockcapture/look.js` (do not commit it):

```diff
@@ -5,9 +5,72 @@ async page => {
   function extract({ names, section, measure }) {
     const root = section === null ? document : document.querySelectorAll('[data-mock-state]')[section];
     if (!root) throw new Error('mock state section was not found');
-    const origin = section === null
+    const originOf = () => section === null
       ? { left: -window.scrollX, top: -window.scrollY }
       : root.getBoundingClientRect();
+
+    // The time rule.
+    const unit = "(?:weeks?|days?|hours?|hrs?|minutes?|mins?|seconds?|secs?|w|d|h|m|s)";
+    const length = `<?\\d+\\s?${unit}(?:\\s?\\d+\\s?${unit})*`;
+    const clock = "\\d{1,2}:\\d{2}(?::\\d{2})?(?:\\s?[AP]M)?";
+    const month = "(?:Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sep(?:t(?:ember)?)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)";
+    const day = "(?:[Tt]oday|[Yy]esterday|[Tt]omorrow|(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun)(?:[a-z]*day)?)";
+    const date = `(?:\\d{4}-\\d{2}-\\d{2}(?:T\\d{2}:\\d{2}(?::\\d{2}(?:\\.\\d+)?)?Z?)?|${month} \\d{1,2}(?:, \\d{4})?|\\d{1,2} ${month}(?: \\d{4})?|${day})`;
+    const point = `(?:${date}|${clock})(?:,? (?:${date}|${clock}))*`;
+    const rule = new RegExp(`(?<![\\w.:-])(?:(${point})|just now|${length} ago|(${length}))(?![\\w:-])`, "g");
+    const fixed = (match, isPoint, isLength) =>
+      isPoint !== undefined ? '00:00' : isLength !== undefined ? '0m' : '0m ago';
+    const skipped = new Set(['script', 'style', 'defs', 'title', 'desc', 'template', 'noscript', 'link', 'meta', 'br']);
+
+    // Taken before the swap: the picture boxes and every scroll position.
+    const rects = new Map();
+    if (measure) {
+      const from = originOf();
+      for (const element of root.querySelectorAll('*')) {
+        const box = element.getBoundingClientRect();
+        rects.set(element, { x: box.left - from.left, y: box.top - from.top, width: box.width, height: box.height });
+      }
+    }
+    const scrolls = [[window, window.scrollX, window.scrollY]];
+    for (const element of document.querySelectorAll('*')) {
+      if (element.scrollLeft || element.scrollTop ||
+          element.scrollWidth > element.clientWidth || element.scrollHeight > element.clientHeight) {
+        scrolls.push([element, element.scrollLeft, element.scrollTop]);
+      }
+    }
+    const swapped = [];
+    // Neighbouring text nodes are one run; an element ends it.
+    const swap = parent => {
+      let run = [];
+      const flush = () => {
+        const text = run.map(node => node.data).join('');
+        const next = text.replace(rule, fixed);
+        if (next !== text) {
+          run.forEach((node, index) => {
+            swapped.push([node, node.data]);
+            node.data = index ? '' : next;
+          });
+        }
+        run = [];
+      };
+      for (const child of parent.childNodes) {
+        if (child.nodeType === 3) run.push(child);
+        if (child.nodeType !== 1) continue;
+        flush();
+        if (!skipped.has(child.localName)) swap(child);
+      }
+      flush();
+    };
+
+    const rescroll = () => {
+      for (const [target, left, top] of scrolls) target.scrollTo({ left, top, behavior: 'instant' });
+    };
+
+    try {
+    swap(root);
+    // Scroll anchoring moves a box when the text above its view changes height.
+    rescroll();
+    const origin = originOf();
     // offsetParent is null for a fixed element only when the viewport holds it.
     // SVG elements have no offsetParent, so their ancestors are asked instead.
     const holdsFixed = style =>
@@ -33,9 +96,7 @@ async page => {
       return { left: box.left - from.left, top: box.top - from.top };
     };
     // Where an element is on the picture of this side, fixed or not.
-    const rectOf = box => measure
-      ? { rect: { x: box.left - origin.left, y: box.top - origin.top, width: box.width, height: box.height } }
-      : {};
+    const rectOf = element => measure ? { rect: rects.get(element) } : {};
     const matches = new Map(names.map(name => [name, []]));
     for (const element of root.querySelectorAll('[data-mock-part]')) {
       matches.get(element.getAttribute('data-mock-part'))?.push(element);
@@ -46,7 +107,6 @@ async page => {
       const lineStyle = style.getPropertyValue(property + '-style');
       return lineStyle === 'none' || lineStyle === 'hidden' ? lineStyle : style.getPropertyValue(property);
     }).join(' | ');
-    const skipped = new Set(['script', 'style', 'defs', 'title', 'desc', 'template', 'noscript', 'link', 'meta', 'br']);
     const interactive = new Set(['button', 'a', 'input', 'select', 'textarea', 'img', 'svg', 'hr', 'canvas', 'video']);
     const controls = new Set(['input', 'select', 'textarea']);
     const ownText = node => Array.from(node.childNodes).filter(child => child.nodeType === 3)
@@ -157,7 +217,7 @@ async page => {
         }
         if (text) values.text = casedText(text, style);
         const words = shownWords(child);
-        out.push({ tag, values, words, moot, sample: inSample(child), kids: descendants(child, partAt), ...rectOf(box) });
+        out.push({ tag, values, words, moot, sample: inSample(child), kids: descendants(child, partAt), ...rectOf(child) });
       }
       return out;
     }
@@ -200,9 +260,13 @@ async page => {
         moot: some.moot,
         tree,
         sample: inSample(element),
-        ...rectOf(box),
+        ...rectOf(element),
       };
     });
+    } finally {
+      for (const [node, data] of swapped) node.data = data;
+      rescroll();
+    }
   }
 
   __SETTLE__
```

### 2. Pair probes

Save as `mockcapture/zz_probe04_shipgate_test.go` (do not commit it). For failure 1, put the spec's
`month` line back. For failure 2, remove the `rescroll()` call that follows `swap(root)`.

```go
package mockcapture

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

type probePair struct{ mock, built string }

func probeRows(t *testing.T, b Browser, c visibleCase) string {
	rows, err := c.rows(t, b)
	var out []string
	for _, r := range rows {
		if r.finding.Verdict != "ok" {
			out = append(out, fmt.Sprintf("%s %s: %q -> %q", r.finding.Part, r.finding.Property, r.expected, r.actual))
		}
	}
	if err != nil {
		out = append(out, "error: "+err.Error())
	}
	return strings.Join(out, "; ")
}

// Each text is a span beside a second span, so a width change moves a neighbour.
func probeText(s string) string {
	return `<div data-mock-part="row"><span>` + s + `</span> <span>Open</span></div>`
}

func TestShipGate_Probe04Pairs(t *testing.T) {
	b := openShipGateBrowser(t)
	clean := []probePair{
		{"gx · filed 36s ago", "gx · filed 45s ago"},
		{"dotfiles · 1s", "dotfiles · 3s"},
		{"9s", "10s"},
		{"59s", "1m"},
		{"just now", "2 min ago"},
		{"5h limit", "7d limit"},
		{"14:05", "09:30"},
		{"Today 21:00", "Tomorrow 08:30"},
		{"Dec 12, 02:05 PM", "Jan 3, 11:00 AM"},
		{"next start 2026-12-27T14:05:00Z", "next start 2027-01-03T08:30:59.123Z"},
		{"Last green 2026-12-26", "Last green 2027-01-03"},
		{"Today", "Mon"},
		{"Mon 14:02", "Yesterday"},
		{"12 Dec", "3 Jan 2027"},
		{"Fri, Oct 30", "Monday, January 3"},
		{"Archived Dec 12, 2026", "Archived Jan 3, 2027"},
		{"last output 14:05:09", "last output 9:00:00"},
		{"Runs out ~Mon 14:00", "Runs out ~Friday 9:00"},
		{"04:37", "0:07"},
		{"in 9s", "in 12s"},
		{"1h 05m", "41s"},
		{"&lt;1m ago", "2d 3h ago"},
		{"3 days", "1 day"},
		{"read 45s ago.", "read 2m ago."},
		{"(8m)", "(12m)"},
	}
	reported := []probePair{
		{"gx · filed 36s ago", "gx · added 36s ago"},
		{"filed 36s ago", "filed"},
		{"36s ago", "14:05"},
		{"36s", "Dec 12"},
		{"just now", "Today"},
		{"120 ms", "130 ms"},
		{"1.2 s", "1.3 s"},
		{"1.2M", "1.3M"},
		{"5-hour burn", "7-hour burn"},
		{"fix-5m-x", "fix-7m-x"},
		{"2 Decisions", "3 Decisions"},
		{"Decided 2", "Decided 3"},
		{"4 Marked", "5 Marked"},
		{"Separate 1", "Separate 2"},
		{"5 Mondays", "6 Mondays"},
	}
	run := func(kind string, pairs []probePair, wantClean bool) {
		for _, p := range pairs {
			got := probeRows(t, b, visibleCase{mock: probeText(p.mock), built: probeText(p.built)})
			verdict := "PASS"
			if (got == "") != wantClean {
				verdict = "FAIL"
				t.Errorf("%s %q / %q: %s", kind, p.mock, p.built, got)
			}
			t.Logf("%s %s %q / %q => %s", verdict, kind, p.mock, p.built, got)
		}
	}
	if os.Getenv("PROBE_LAYOUT") == "" {
		run("clean", clean, true)
		run("reported", reported, false)
	}

	layout := func(name, mock, built, then string, wantClean bool) {
		got := probeRows(t, b, visibleCase{mock: mock, built: built, then: then})
		verdict := "PASS"
		if (got == "") != wantClean {
			verdict = "FAIL"
			t.Errorf("%s: %s", name, got)
		}
		t.Logf("%s %s => %s", verdict, name, got)
	}
	pairRow := func(a, b string) string {
		return `<div data-mock-part="row"><p>` + a + `</p><p>` + b + `</p></div>`
	}
	layout("new time equals neighbour's old time", pairRow("2m ago", "5m ago"), pairRow("5m ago", "9m ago"), "", true)
	narrow := func(s string) string {
		return `<style>[data-mock-part="row"]{width:100px;height:auto;font:14px/20px sans-serif}</style><div data-mock-part="row">` + s + `</div>`
	}
	layout("longer time wraps in narrow part", narrow("gx · filed 9s ago"), narrow("gx · filed 1h 5m ago"), "", true)
	split := `await page.evaluate(() => { for (const e of document.querySelectorAll('[data-split]')) e.firstChild.splitText(Number(e.dataset.split)); });`
	layout("time split into two text nodes", probeText("9s"), `<div data-mock-part="row"><span data-split="1">8s</span> <span>Open</span></div>`, split, true)
	layout("time split at the unit, with words", probeText("filed 9s ago"), `<div data-mock-part="row"><span data-split="7">filed 45s ago</span> <span>Open</span></div>`, split, true)
	outside := func(s string) string {
		return `<style>[data-mock-part="row"]{display:inline-block;width:100px}</style><span>` + s + `</span><div data-mock-part="row">Open</div>`
	}
	layout("time outside a part moves it", outside("9s"), outside("1h 05m"), "", true)
	kept := `<div data-mock-part="row"><span>added 1h 05m ago</span> <span>Open</span></div>`
	rows := probeRows(t, b, visibleCase{mock: probeText("filed 9s ago"), built: kept})
	t.Logf("remaining difference values => %s", rows)
}
```

Save as `mockcapture/zz_probe04b_shipgate_test.go`:

```go
package mockcapture

import (
	"strings"
	"testing"
)

// A part that holds one scroll box: the time, then eight lines.
func probeScrollBox(attr, time string) string {
	return `<style>[data-mock-part="row"]{height:auto}.box{width:60px;height:60px;overflow:auto;font:14px/20px monospace}</style>` +
		`<div data-mock-part="row"><div class="box"` + attr + `><div>` + time + `</div>` +
		strings.Repeat(`<p style="margin:0">line</p>`, 8) + `</div></div>`
}

func probeBottomBox(attr, time string) string {
	return `<style>[data-mock-part="row"]{height:auto}.box{width:60px;height:60px;overflow:auto;font:14px/20px monospace}</style>` +
		`<div data-mock-part="row"><div class="box"` + attr + `>` +
		strings.Repeat(`<p style="margin:0">line</p>`, 8) + `<div>` + time + `</div></div></div>`
}

func TestShipGate_Probe04Scroll(t *testing.T) {
	b := openShipGateBrowser(t)
	const short, long = "9s", "2d 23h 59m" // long wraps to two lines
	// The mock's own scroll position is stored in an attribute; the compare
	// applies it to the built page.
	for _, c := range []struct {
		name  string
		box   func(string, string) string
		top   string
		mock  string
		built string
	}{
		{"middle, mock time short, built time wraps above", probeScrollBox, "60", short, long},
		{"middle, mock time wraps above, built time short", probeScrollBox, "60", long, short},
		{"middle, both short", probeScrollBox, "60", short, "12s"},
		{"bottom, mock time short, built time wraps", probeBottomBox, "120", short, long},
		{"bottom, mock time wraps, built time short", probeBottomBox, "140", long, short},
	} {
		attr := ` data-mock-scroll-top="` + c.top + `"`
		got := probeRows(t, b, visibleCase{mock: c.box(attr, c.mock), built: c.box("", c.built)})
		verdict := "PASS"
		if got != "" {
			verdict = "FAIL"
			t.Errorf("%s: %s", c.name, got)
		}
		t.Logf("%s %s => %s", verdict, c.name, got)
	}
}
```

```sh
gx brief go-test ./mockcapture -run ShipGate_Probe04Pairs -v -count=1
gx brief go-test ./mockcapture -run ShipGate_Probe04Scroll -v -count=1
gx brief go-test ./mockcapture -run ShipGate -count=1
```

### 3. Two runs on fixture pages

```sh
gx brief web-build
go build -o $S/gx-probe .
go run ./testutil/gxfixture judge --shape board     # background; also: schedules
go run ./testutil/gxfixture open judge              # prints web_url, signs in
playwright-cli -s=<browser_session> state-save $S/auth.json
```

`gx mock save` with `scenario` entries refused here (`main has webui/src commits that this branch
lacks`). So the URL form was used, from a directory outside the repo (`$S/urlsave`) that holds a
copy of `.playwright/cli.config.json` with `"viewport": {"width": 1280, "height": 800}` added to
`contextOptions`. `$S/urlsave/judge.json`:

```json
[{"name": "followups", "width": 1280, "height": 800, "url": "<web_url>/#/follow-ups?project=gx"}]
```

```sh
# in $S/urlsave
playwright-cli -s=p04 open about:blank
playwright-cli -s=p04 state-load $S/auth.json
$S/gx-probe mock save judge.json --out judge-mock.html --shots shots -s p04
# stop the fixture, start a new one, open it, save and load the state again
playwright-cli -s=p04 goto "<new web_url>/#/follow-ups?project=gx"
$S/gx-probe mock look judge-mock.html --out look-new -s p04 --rows
gx mock look judge-mock.html --out look-base -s p04 --rows
go run ./testutil/gxfixture stop judge
```

The other pages are `<web_url>/#/schedules/demo:morning-pr-digest` and `<web_url>/#/schedules`.
Before the save of `#/schedules`, run this with `playwright-cli -s=p04 run-code --filename=`:

```js
async page => {
  await page.context().addInitScript(() => {
    const dedupe = () => {
      const seen = new Set();
      for (const element of document.querySelectorAll('[data-mock-part]')) {
        const name = element.getAttribute('data-mock-part');
        if (seen.has(name)) element.removeAttribute('data-mock-part');
        seen.add(name);
      }
    };
    new MutationObserver(dedupe).observe(document, { childList: true, subtree: true });
  });
}
```

The viewport of the open page must be 1280x800 for `mock look`.

### 4. Boxes, text and scroll checks

Save as `mockcapture/zz_probe04c_test.go`:

```go
package mockcapture

import (
	"os"
	"strings"
	"testing"
)

// Writes the compare script for the first state of PROBE_MOCK, wrapped with
// checks around the built-page measurement, to PROBE_OUT.
func TestProbe04Script(t *testing.T) {
	mock, out := os.Getenv("PROBE_MOCK"), os.Getenv("PROBE_OUT")
	if mock == "" {
		t.Skip("set PROBE_MOCK and PROBE_OUT")
	}
	src, err := os.ReadFile(mock)
	if err != nil {
		t.Fatal(err)
	}
	states, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	job, _, err := newLookJob(mock, states[0], namedParts(states[0].Parts))
	if err != nil {
		t.Fatal(err)
	}
	job.Measure = true
	script, err := job.script()
	if err != nil {
		t.Fatal(err)
	}
	const line = `const built = await page.evaluate(extract, { names, section: null, measure: job.measure });`
	if !strings.Contains(script, line) {
		t.Fatal("built measurement line not found")
	}
	script = strings.Replace(script, line, `await page.evaluate(__setup, __throw);
    await page.waitForTimeout(300);
    const before = await page.evaluate(__snap);
    const real = await page.evaluate(__boxes, names);
    await page.evaluate(() => {
      window.__scrollEvents = 0;
      window.addEventListener('scroll', () => window.__scrollEvents++, true);
    });
    let built, thrown = null;
    try {
      built = await page.evaluate(extract, { names, section: null, measure: job.measure });
    } catch (error) {
      thrown = error.message.split('\n')[0];
    }
    const after = await page.evaluate(__snap);
    await page.waitForTimeout(300);
    const later = await page.evaluate(__snap);
    Object.assign(__out, __report(names, before, real, built, after, later, thrown));
    __out.scrollEvents = await page.evaluate(() => window.__scrollEvents);
    if (thrown) return {};`, 1)
	wrapper := `async page => {
  const __throw = ` + map[bool]string{true: "true", false: "false"}[os.Getenv("PROBE_THROW") != ""] + `;
  const __out = {};
  // Scrolls the page and every scroll box to a non-zero offset, and adds a box
  // whose times wrap, so a changed height can move its scroll position.
  const __setup = throwing => {
    const spacer = document.createElement('div');
    spacer.style.cssText = 'height:1500px;width:1px';
    const sentinel = document.createElement('div');
    sentinel.id = '__sentinel';
    sentinel.textContent = 'at 14:05';
    const box = document.createElement('div');
    box.id = '__box';
    box.style.cssText = 'width:60px;height:60px;overflow:auto;font:14px/20px monospace';
    for (const text of ['2d 23h 59m', 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h']) {
      const row = document.createElement('div');
      row.textContent = text;
      box.append(row);
    }
    document.body.append(sentinel, box, spacer);
    for (const element of document.querySelectorAll('*')) {
      if (element === document.documentElement || element === document.body) continue;
      const style = getComputedStyle(element);
      if (!/auto|scroll/.test(style.overflowY + style.overflowX)) continue;
      element.scrollTop = Math.ceil((element.scrollHeight - element.clientHeight) / 2);
      element.scrollLeft = Math.ceil((element.scrollWidth - element.clientWidth) / 2);
    }
    box.scrollTop = 60;
    window.scrollTo(0, 170);
    if (throwing) {
      const original = window.getComputedStyle;
      window.getComputedStyle = (...args) => {
        if (sentinel.textContent !== 'at 14:05') {
          window.getComputedStyle = original;
          throw new Error('probe: thrown while the text was swapped');
        }
        return original(...args);
      };
    }
  };
  const __snap = () => {
    const text = [];
    const walker = document.createTreeWalker(document.documentElement, NodeFilter.SHOW_TEXT);
    for (let node; (node = walker.nextNode());) text.push(node.data);
    const scroll = [['window', window.scrollX, window.scrollY]];
    Array.from(document.querySelectorAll('*')).forEach((element, index) => {
      if (element.scrollLeft || element.scrollTop) {
        scroll.push([element.id || element.getAttribute('data-mock-part') || element.localName + index,
          element.scrollLeft, element.scrollTop]);
      }
    });
    return { text, scroll };
  };
  const __boxes = names => Object.fromEntries(names.map(name => {
    const element = document.querySelector('[data-mock-part="' + name + '"]');
    if (!element) return [name, null];
    const box = element.getBoundingClientRect();
    return [name, { x: box.left + window.scrollX, y: box.top + window.scrollY, width: box.width, height: box.height }];
  }));
  const __report = (names, before, real, built, after, later, thrown) => {
    const wrong = [], resized = [];
    let present = 0;
    names.forEach((name, index) => {
      const part = built?.[index];
      if (part?.status !== 'present') return;
      present++;
      const want = real[name];
      if (['x', 'y', 'width', 'height'].some(key => Math.abs(part.rect[key] - want[key]) > 0.01)) wrong.push(name);
      if (part.values.box !== want.width + 'px ' + want.height + 'px') {
        resized.push(name + ' real ' + want.width + 'x' + want.height + ' measured ' + part.values.box);
      }
    });
    const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
    return {
      thrown, parts: names.length, present, boxesNotFittingRealText: wrong,
      resizedBySwap: resized.length, resizedSample: resized.slice(0, 4),
      textNodes: before.text.length, timeTexts: before.text.filter(t => /\d\s?[smhd]\b|\d\d:\d\d/.test(t)).length,
      textSameAfter: same(before.text, after.text), textSameLater: same(before.text, later.text),
      scrollBefore: before.scroll, scrollSameAfter: same(before.scroll, after.scroll),
      scrollSameLater: same(before.scroll, later.scroll),
    };
  };
  await page.setViewportSize({ width: 1280, height: 600 });
  await (` + script + `)(page);
  return __out;
}
`
	if err := os.WriteFile(out, []byte(wrapper), 0o600); err != nil {
		t.Fatal(err)
	}
}
```

Write the script, open the built page, then run it. Add `PROBE_THROW=1` for the throwing run, and
reload the page between runs.

```sh
PROBE_MOCK=$S/urlsave/judge-mock.html PROBE_OUT=$S/urlsave/probe-judge.js gx brief go-test ./mockcapture -run Probe04Script -count=1
playwright-cli --raw -s=<session> run-code --filename=$S/urlsave/probe-judge.js
```

### 5. Anchoring probe

Run with `playwright-cli --raw -s=<session> run-code --filename=`:

```js
async page => {
  const content = time => `<style>.box{width:60px;height:60px;overflow:auto;font:14px/20px monospace}</style>` +
    `<div class="box"><div id="t">${time}</div>${'<p style="margin:0">line</p>'.repeat(8)}</div>`;
  const out = {};
  for (const [name, top] of [['middle', 60], ['bottom', 999]]) {
    await page.setContent(content('2d 23h 59m'));
    await page.evaluate(top => { document.querySelector('.box').scrollTop = top; }, top);
    await page.waitForTimeout(100);
    out[name] = await page.evaluate(async () => {
      const box = document.querySelector('.box');
      const node = document.querySelector('#t').firstChild;
      const last = () => box.lastElementChild.getBoundingClientRect().top;
      const before = { top: box.scrollTop, lastY: last() };
      node.data = '0m';
      const during = { lastY: last(), top: box.scrollTop };
      node.data = '2d 23h 59m';
      const restored = { lastY: last(), top: box.scrollTop };
      await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)));
      return { before, during, restored, frames: { top: box.scrollTop, lastY: last() } };
    });
  }
  return out;
}
```

Result for `scrollTop` before, during and after: middle 60, 40, 60; bottom 140, 120, 140.
