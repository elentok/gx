# Live time texts on the web screens, and how the mock check compares them

Ticket: `gx:mock-review-asks-kept-differences-again/01`. Read at commit `a289612a9`.
Paths are repo-relative. "Read" means source only. "Run" means a probe in `Probe commands`.
"Inferred" means it was not run.

## Short answers

- There is no single formatter. At least nine functions, plus several inline templates, print time lengths.
- The server sends live lengths mostly as numbers or timestamps. Few finished server texts hold a length. Most are fixed settings. The running ones found are the Claude login warning (in days) and a CPU spike message with no web reader found.
- A changed time can change `text`, `box`, `box-x`/`box-y` of neighbours, the words of an added or missing element, and how siblings pair.
- A kept answer is matched on exact strings. Only a top-level `box-x`, `box-y` or `scroll[n]` gets 1px of slack.

## When a check can give two values

- The comparison is a saved mock (static HTML, its text is frozen) against the built page (`mockcapture/look.js`, the `mock.route` block and the `built` evaluate). Read.
- Each state is checked on its own new fixture (`tickets/mockrun/run.go:254`). The fixture seeds its data with the current time (`testutil/gxfixture/seed.go:27-32`). Read.
- I found no clock control in `mockcapture` (searched for clock, fixed time and init script). The page uses the browser's real `Date.now()`. Inferred from that search.
- So three kinds of value exist:
  - **Seeded relative to now** (`now.Add(-d)`, for example `testutil/gxfixture/spec/schedules.go:128-175`): the age is `d` plus the time until the capture, so it can move by seconds between runs. A clock time or date made from the same seed moves with the time of day.
  - **Seeded with a fixed stamp** (for example `testutil/gxfixture/catalog/scenarios.go:217`, `2026-01-01T10:00:00Z`): a date stays the same, and an age grows with the real calendar.
  - **Sent by the server as a number** (`elapsed`, `duration`): stable for a finished item.
- A page with a 1s ticker still settles. The settle rule needs only 300ms without a repaint (`mockcapture/settle.js`, `settled`). Inferred; no ticking page was run.

## Formatters of time lengths in webui/src

All read, none run.

| Formatter (file:line) | Forms it can print | Used by (file:line) |
| --- | --- | --- |
| `formatDuration`, `epic/rows.ts:43-50` | `36s`, `2m`, `2h`, `1h 5m` | `epic/rows.ts:120,125,152,203,242`; `followups/followups.ts:105,120` (adds ` ago`); `ticket/header.ts:36`; `ticket/runs.ts:38`; `oneoffs/oneoffs.ts:39,43`; `epiccosts/EpicCostsPage.tsx:64,85,86`; `epic/stats.ts:89` |
| `formatDuration`, `stats/costCards.ts:43-48` (a second, different one) | `36s` (the raw number), `2m` (rounded, not floored), `1h 0m` | `stats/StatsPage.tsx:344` (`median 2m to resume`); `stats/DesignStats.tsx:20`; `stats/SpendPage.tsx:107` (` · resets in …`) |
| `gatewayCountdown`, `stats/SpendPage.tsx:86-90` | `12d 4h`, `1d 0h`, else the form above | `stats/SpendPage.tsx:107` |
| lead time, `epic/stats.ts:17-18` | `3d`, else `rows.ts` forms | `epic/stats.ts` |
| `formatAge`, `epics/cardTime.ts:20-28` | `<1m`, `2m`, `3h`, `3h 5m`, `2d`, `2d 3h`, `1w`, `1w 2d`, `12w` | `epics/cardTime.ts:39-48`; `files/FileViewerPage.tsx:61`; `usage/format.ts:44,55`; `settings/logins.ts:23,76` |
| `timeLabel`, `epics/cardTime.ts:31-52` | `<age>`, `waiting <age>`, `created <age> ago`, `<age> ago` (so `<1m ago`) | `epics/EpicCard.tsx:373` |
| `readTime`, `usage/format.ts:47-59` | `reading…`, `just now`, `<age> ago`, `failed · <age> ago`, `failed` | `usage/LimitsBlock.tsx:126` |
| `resetsIn`, `usage/format.ts:43-44` | `resets in <age>` | usage rows |
| `blockedTimeText` and `lastSeenText`, `settings/logins.ts:22-25,72-78` | `Now`, `<age> ago`, `Now · <ip>` | `settings/SettingsPage.tsx:241,291` |
| `lastUsedText`, `settings/SettingsPage.tsx:340-345` | `1 day ago`, `12 days ago`, else the form above | `settings/SettingsPage.tsx:373` |
| `formatElapsed`, `design/taskRows.ts:51-59` | `41s`, `5m 12s`, `1h 05m` | `design/taskRows.ts:64,70`; `:126` (`no output for …`); `:134` (`last … ago`); `design/WriterStatus.tsx:51` (also `failed · …`); `agents/SubagentPage.tsx:167-168`; `page/design/WorkingCard.tsx:187,231,478` |
| `historyTime`, `history/historyTime.ts:23-32` | `just now`, `2 min ago`, `1 h ago`, `yesterday`, `Mon 14:02`, `Nov 12` | `history/HistoryPopup.tsx:97` |
| `minutesSince`, `design/WriterStatus.tsx:57-58,221` | `Last activity 0 min ago` | same file |
| `runningFor`, `ticket/TaskCard.tsx:4-8,21` | `Running for 0m`, `1h 0m` | same file |
| `formatBuildTime`, `restart/formatBuildTime.ts:2-5` | `0:07`, `61:05` | `restart/DevBuildCard.tsx:20` (`Building... m:ss`), `:39-47` (`Build done in …`, fixed once ended) |
| `formatCountdown`, `RestScreen.tsx:127-131` | `04:37` | Rest screen |
| Home countdown, `epics/EpicCard.tsx:95-106,380` | `Next run starts in 9s` | same file |
| Design countdowns, `design/AutoAdvanceBar.tsx:105,111` | `Continuing in 9s`, `Queuing <epic> in 9s` | same file |
| Health footer, `health/HealthPopover.tsx:129-132,166-170` | `Updated 3s ago`; `Offline. Values from 40s ago.` / `2m ago.` | same file |
| Disk age, `health/HealthRows.tsx:266,291-293` | `read 45s ago` (only when old enough) | same file |
| `rateLimitText`, `auth/refusals.ts:26-29` | `Too many tries. Try again in 1 minute.` / `5 minutes.` | login pages |
| Claude login warning, `claude/ExpiryStrip.tsx:48` | `Claude login may end in 1 day` / `3 days` | strip |

Web performance values print `120 ms`, `1.2 s` (`stats/formatPerf.ts:10-14`, `stats/StatsPage.tsx:349`). They are measured data, not ages.

## Server texts with a time length

Live numbers that the web formats itself (read): ticket and row `elapsed` (`server/epics/epicdetail.go:253`, `server/sched/progress.go:153`), `wall_clock` and lead time computed up to now (`server/epics/epicdetail.go:369,391`, `server/epics/epiccosts.go:139,215`), run `duration` (`server/epics/ticketdetail/detailruns.go:71`), Dev build duration (`server/devbuild/devbuild.go:373-376`).

Finished text (read; "reaches web" is inferred where marked):

| Server line | Text | Changes between checks? |
| --- | --- | --- |
| `server/budget/grace.go:50-61` | `gx: agents stop in 60s` (banner title) | No, it is the configured grace. Reaches web as a banner: inferred. |
| `server/sessions/chat/failure.go:17,220` | `No progress for 15 min` | No, a constant. |
| `server/sessions/prompt/firstprompt.go:89` | `agent still starting after <timeout>` | No, the configured timeout. |
| `server/disk/diskclean.go:195` | `The clean waits for the Check lock for over 30m0s; …` | No, a setting. Reaches web: inferred. |
| `server/devbuild/target.go:103` | `go list took longer than <timeout>` | No, a setting. |
| `server/limits/readingrun.go:93,180` | `… stopped after <timeout>` | No. Reaches web: inferred. |
| `server/claudelogin/notify.go:170-176` | `Claude login may end in 3 days` | By calendar day. |
| `server/health/cpuspike.go:103` | `cooling down: last ticket filed 4m12s ago` | Yes, but I found no web reader of `CPUSpikeResult`: inferred not on a screen. |
| `ralphloop/notify/chat_message.go:232-283` | `… in 3h 20m`, `(8m)` | Chat notification text. No web screen found: inferred. |
| `config/defaultvalues.go:35-44` | setting defaults `5m`, `1h` | No. These are setting values. |

`server/webauth/webauth_store.go:78` builds `wait N seconds`, but the login page shows its own `rateLimitText` from `wait_seconds` (`webui/src/auth/refusals.ts:33`).

## Other values that change between two checks

"Two values" means two checks on the same fixture scenario. All inferred from the source and the seeding rules above; none was run on a fixture.

| Value | File:line | Two values? |
| --- | --- | --- |
| Follow-up Judge pace `next start 14:05` (or a full weekday date) | `webui/src/followups/followups.ts:133-145` | Yes, if the pace state is seeded from now. |
| Verdict text with a raw UTC stamp: `…, next start 2026-…Z`, `…, resets 2026-…Z`, `rate-limited: resets …` | `server/sched/explainer.go:167`, `server/sched/verdicts.go:65`, `server/limits/usagesample.go:240`, `server/limits/spendlimit/hold.go:55`; shown by `webui/src/page/verdict/verdict.tsx:33-44` | Yes, if relative to now. |
| Schedules `Today 21:00`, `Tomorrow 08:30`, `Mon 08:30` | `webui/src/schedules/format.ts:24-33` | Yes: clock for relative seeds; the day word also flips around midnight. |
| `Last green 2026-12-26` | `webui/src/schedules/LastGreen.tsx:7-20` | Yes, with the calendar day. |
| Chat message clock, day label `Today`/`Yesterday`, full tooltip with seconds | `webui/src/design/chatTime.ts:19-40` | Yes. |
| History `Mon 14:02`, `Nov 12` | `webui/src/history/historyTime.ts:30-31` | Yes. |
| One-offs `Yesterday`, `12 Dec`, `14:05` | `webui/src/oneoffs/oneoffs.ts:27-55` | Yes. |
| Run start `Dec 12, 02:05 PM` | `webui/src/ticket/runs.ts:11-17` | Yes. |
| `last output 14:05:09` | `webui/src/ticket/TaskCard.tsx:24` | Yes, to the second. |
| PR flow clock | `webui/src/epic/PrFlow.tsx:174` | Yes. |
| Spend `at 14:05` / `on Dec 12` | `webui/src/stats/SpendPage.tsx:48-55` | Yes. |
| Spend bar ranges, hour and day axis labels, `resets <label>` | `webui/src/stats/SpendTooltip.tsx:28-31`, `stats/SpendAxes.tsx:9-20`, `stats/SpendCards.tsx:142-145` | Yes. |
| Usage `exactTime`, `Runs out ~Mon 14:00`, `resets Jan 1, 2027`, `since Fri, Oct 30` | `webui/src/usage/format.ts:62-168` | Yes. |
| `Archived Dec 12, 2026`, archive list date | `webui/src/epic/EpicPage.tsx:463`, `archive/ArchivePage.tsx:106`, `formatDate.ts:2-3` | Only for relative seeds, by day. |
| Login `Signed in` and `On since` dates | `webui/src/settings/SettingsPage.tsx:325-337` | By day. |
| Rest warning clock | `webui/src/RestWarningToast.tsx:11-16` | Yes. |
| Time-driven geometry with no text: the spend chart's "now" line and future area | `webui/src/stats/SpendChart.tsx:122,152-154,264-265` | Yes. |
| Stats day charts (which day is last) | `webui/src/stats/WebPerformanceTrend.tsx:40-43`, `ui/day-chart/dayLabel.ts` | By day. |

## How the check compares these texts

### What is read (`mockcapture/look.js`)

- `text` is the element's own text nodes, joined and space-collapsed (`ownText`, used for both the part and each child; values `text:` in the part's `values` and `values.text` for a child).
- `words` is all shown text under a child, inner elements included (`shownWords`).
- `box` is width and height; `box-x` and `box-y` are offsets (the `values` objects in `descendants` and in the final `names.map`).
- A child with `data-mock-part` is compared alone, not inside its parent.

### What compares them (`mockcapture/look.go`)

| Effect of a changed length | Lines | Detail |
| --- | --- | --- |
| `text` differs | `look.go:663, 670-672, 374-379, 407-413` | Exact after collapsing spaces. |
| Box width or height | `look.go:646, 711-715` | More than 1px is a `diff`. |
| Neighbour position | `look.go:647-648` | More than 1px is a `diff`. |
| Sample content | `look.go:88-101, 428-430` | Inside `data-mock-sample`, `text` is dropped and `box` compares height only. Positions are still compared. |
| Added or missing element | `look.go:396-403, 423-432` | The row's value is `words`, so a wrapper's value carries the time. |
| Pairing | `look.go:465-528` | Anchors need equal own `text` (`look.go:471`). A new time equal to a sibling's old time re-pairs the list. |
| Look test | `look.go:439-457` | Only checks that both have text or both lack it; the words do not matter. |
| Kept answer / approval | `look.go:727-736` | Exact strings for both values. Used at `server/mockreview/groups.go:230,371` and `mockapprovals/mockapprovals.go:208-247`. |
| 1px slack in a kept answer | `look.go:720-722, 732` | `isPosition` tests the whole property, so `div[1] box-x` or `span[2] box-x` gets no slack. `mockapprovals/values_test.go:91` expects this. |

`data-mock-sample` in `webui/src` marks no time text today: only `epic/EpicPage.tsx:371`, `shell/ConfirmHost.tsx:261` and `ui/menu/Menu.tsx:123`.

### Run: comparison logic (no browser)

- `filed 36s ago` against `filed 45s ago` in one slot: one row, `p[1] text`, `diff`.
- Mock `2m ago`, `5m ago` against built `5m ago`, `9m ago`: not two text rows. It gives `p[1] element` missing and `p[2] element` added.
- An added wrapper is reported with the value `weather 36s`.
- `SameDifference` is false for: built text `36s` against `45s`; built `box` 80px against 80.5px; nested `p[2] box-x` 80px against 80.5px; missing element `36s` against `45s`.

### Run: real Chromium, 14px text

| Change | Rows outside tolerance |
| --- | --- |
| monospace `36s ago` to `45s ago` | `text` only |
| monospace `9s ago` to `10s ago` | `text`; `box` 50.4 to 58.8px; neighbour `box-x` 54.4 to 62.8px |
| sans-serif `11m ago` to `48m ago` (same length) | `text`; `box` 53.45 to 54.48px; neighbour `box-x` 57.45 to 58.48px |
| sans-serif `59s ago` to `1m ago` | `text`; `box` 49.8 to 46.7px; neighbour `box-x` 53.8 to 50.7px |
| part's own text `gx · filed 9s ago` to `10s ago` | `text`; `box` 98.1 to 105.9px |
| 100px wide part, `9s ago` to `1h 5m ago` | `text`; `box` height 20 to 40px (wraps) |

So the same number of characters can still move a box by more than 1px in a proportional font. `font-variant-numeric: tabular-nums` was not tested.

## Texts that look like a time length and are not

| Kind | Examples | Source |
| --- | --- | --- |
| Limit window names | `5h limit`, `Claude 5-hour quota`, `5-hour burn`, `the 5-hour mark`, `weekly` | `webui/src/usage/LimitsBlock.tsx:222`, `stats/QuotaCards.tsx:81-82`, `stats/LimitBurnCards.tsx:150-151`, `followups/followups.ts:128`, `server/limits/usagesample.go:425-431` |
| Fixed periods and ranges | `30d`, `2 weeks`, `7-day average`, `15-minute bars`, `1-minute average 40%`, `Forecast needs 3 days of data` | `stats/stats.ts:24`, `stats/SpendCards.tsx:49`, `stats/spendBars.ts:22`, `health/HealthPopover.tsx:76`, `usage/format.ts:89` |
| Setting values and hints | `5m`, `1h`, `e.g. 30s, 5m, 2h`, `Break · 5 minutes after 55 minutes of work` | `config/defaultvalues.go:35-44`, `webui/src/settings/controls.tsx:40`, `RestScreen.tsx:169` |
| Configured limits in messages | `No progress for 15 min`, `agents stop in 60s` | `server/sessions/chat/failure.go:17`, `server/budget/grace.go:57-61` |
| Model context suffix | `(1M)` | `webui/src/modelName.ts:59` |
| Token counts and sizes | `1.2M`, `12k`, `120K context`, `5.0 MB`, `20G free` | `design/taskRows.ts:90-95`, `ticket/header.ts:39`, `health/formatBytes.ts:14-22`, `health/HealthRows.tsx` (`G free`) |
| Performance measurements | `120 ms`, `1.2 s` | `stats/formatPerf.ts:13` |
| Names the person wrote | a ticket title, epic slug or file name that holds `5m` or `24h` | free text; inferred |
| Agent and log text | chat messages, `last: …` output lines | `design/taskRows.ts:104-106`; inferred |

Note also that `m` means minutes in every time formatter, and `M` means million in token counts.

## Probe commands

Run from a checkout of commit `a289612a9`. The browser test needs `playwright-cli` and Chromium, and took about 51s.

Save this as `mockcapture/zz_livetime_probe_test.go` (do not commit it):

```go
package mockcapture

import (
	"fmt"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/mockreview"
)

func TestProbeLiveTime_Unit(t *testing.T) {
	node := func(tag, text string) lookNode {
		return lookNode{Tag: tag, Words: text, Values: map[string]string{"opacity": "1", "box": "100px 20px", "box-x": "0px", "box-y": "0px", "text": text}}
	}
	show := func(name string, mock, built []lookNode) {
		r := lookReport{counts: map[string]int{}}
		r.compareNodes("s", "p", "", mock, built)
		t.Logf("%s:\n%s", name, r.rows.String())
	}
	show("same slot, new time", []lookNode{node("p", "filed 36s ago")}, []lookNode{node("p", "filed 45s ago")})
	show("time equals a neighbour's", []lookNode{node("p", "2m ago"), node("p", "5m ago")}, []lookNode{node("p", "5m ago"), node("p", "9m ago")})
	wrap := func(words string, kid lookNode) lookNode {
		n := node("div", "")
		n.Words, n.Values = words, map[string]string{"opacity": "1", "box": "100px 20px", "box-x": "0px", "box-y": "0px"}
		n.Kids = []lookNode{kid}
		return n
	}
	show("added wrapper words", nil, []lookNode{wrap("weather 36s", node("span", "36s"))})
	diff := func(prop, m, b string) mockreview.Difference {
		return mockreview.Difference{Part: "p", Property: prop, MockValue: m, BuiltValue: b}
	}
	for _, c := range [][2]mockreview.Difference{
		{diff("p[1] text", "filed 1m ago", "filed 36s ago"), diff("p[1] text", "filed 1m ago", "filed 45s ago")},
		{diff("p[1] box", "90px 20px", "80px 20px"), diff("p[1] box", "90px 20px", "80.5px 20px")},
		{diff("p[2] box-x", "90px", "80px"), diff("p[2] box-x", "90px", "80.5px")},
		{diff("p[1] element", "36s", "absent"), diff("p[1] element", "45s", "absent")},
	} {
		t.Logf("SameDifference %s %q/%q = %v", c[0].Property, c[0].BuiltValue+" "+c[0].MockValue, c[1].BuiltValue+" "+c[1].MockValue, SameDifference(c[0], c[1]))
	}
}

func TestShipGate_ProbeLiveTime(t *testing.T) {
	b := openShipGateBrowser(t)
	row := func(font, numeric, time string) string {
		return fmt.Sprintf(`<style>[data-mock-part="row"]{font:%s;font-variant-numeric:%s;display:flex;gap:4px;width:300px}</style>`+
			`<div data-mock-part="row"><span>%s</span><span>Open</span></div>`, font, numeric, time)
	}
	part := func(width, text string) string {
		return fmt.Sprintf(`<style>[data-mock-part="meta"]{display:inline-block;width:%s;height:auto;font:14px/20px sans-serif}</style>`+
			`<div data-mock-part="meta">%s</div>`, width, text)
	}
	for _, c := range []struct{ name, mock, built string }{
		{"mono same length", row("14px/20px monospace", "normal", "36s ago"), row("14px/20px monospace", "normal", "45s ago")},
		{"mono one char longer", row("14px/20px monospace", "normal", "9s ago"), row("14px/20px monospace", "normal", "10s ago")},
		{"sans same length", row("14px/20px sans-serif", "normal", "11m ago"), row("14px/20px sans-serif", "normal", "48m ago")},
		{"sans unit changes", row("14px/20px sans-serif", "normal", "59s ago"), row("14px/20px sans-serif", "normal", "1m ago")},
		{"part own text", part("auto", "gx · filed 9s ago"), part("auto", "gx · filed 10s ago")},
		{"part wraps", part("100px", "gx · filed 9s ago"), part("100px", "gx · filed 1h 5m ago")},
	} {
		differences, err := visibleCase{mock: c.mock, built: c.built}.rows(t, b)
		var out []string
		for _, r := range differences {
			if r.finding.Verdict != "ok" {
				out = append(out, fmt.Sprintf("%s %s | %s -> %s", r.finding.Part, r.finding.Property, r.expected, r.actual))
			}
		}
		t.Logf("%s (err %v):\n%s", c.name, err, strings.Join(out, "\n"))
	}
}
```

Run each on its own. The browser test only runs when `-run` contains `ShipGate`:

```sh
gx brief go-test ./mockcapture -run 'ProbeLiveTime' -v -count=1
gx brief go-test ./mockcapture -run 'ShipGate_ProbeLiveTime' -v -count=1
```
