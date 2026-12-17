# Marketing scenario 06: can the weekly spend chart draw with no hatched days?

Ticket `gx:marketing-scenario/06`. Read and probed on branch `marketing-scenario-design` (HEAD be0afe64a),
2026-12-17 (a Thursday, local time IST, UTC+2), at 1440 x 900 in a real browser against throwaway
fixtures (see `Probe commands`). Each claim below is marked **verified** (a probe ran) or **code-read**.

## Answer in short

- **Yes, the chart can draw with no hatched day** (verified). With the ticket 04 setup plus two changes to the Claude
  seed, `GET /v1/stats/spend` returns `coverage[].claude == "observed"` for every day of the window, the page shows
  no "Includes ... partial day" line and no "at least" wording, and the screenshot has no hatch.
  - Change 1: `Observed` covers every **whole local day** from the local midnight of the period's first day to
    the **end of today** (tomorrow's midnight). One interval is enough.
  - Change 2: no `Gaps`, no turn without a request ID, and no old-ledger record without a transcript (so no
    record has no time).
- **The two edge days hatch if `Observed` is exact** (verified). `Observed = [period start, now]` makes the period's
  first day (the start is 18:00 UTC, mid-day) and today both `partial`. The seed must cover whole days at both ends.
- **Which API field:** `GET /v1/stats/spend`, JSON path `coverage[].claude`, value `"observed"`.
- **Held question:** story 30 may promise "no hatched day", if the Go test asserts that every `coverage[].claude`
  entry is `"observed"`, and the entry list is not empty and ends on today.

## Question 1: does the chart draw with no hatched day?

Probe scenario `probe-spend-cover` (throwaway): ticket 04's `probe-spend-stored` plus the full seed (stored limit
via `Store.Apply`, hourly samples from period start to now, Claude transcripts). It has `PendingMigrations:
spend-store-import`, `ClaudePoll: true`, `Config: budget.claude-spend-warn-below=0`, the normal agentfake claude, no
`SpendLimit`. The Claude seed is `limitseed.SpendPageClaudeSeed(now)` (the `gateway-groups` transcripts), changed by
mode. Three runs (verified):

| Run | Claude seed | `coverage[].claude`, Dec 13 to 17 | Page text |
| --- | --- | --- | --- |
| C (baseline = ticket 04 run C) | as is | partial, partial, observed, **unavailable**, observed | "gx counted at least $0.26 · at least 1%"; "Includes 2 partial days and 24 hours with no data. Spend may be incomplete on Sun, Dec 13, Mon, Dec 14." |
| E (exact) | every `NoRequest` cleared, `Gaps` nil, `Observed = [period start, now]` | **partial**, observed, observed, observed, **partial** | "gx counted at least $0.26 · at least 1%"; "Includes 2 partial days. Spend may be incomplete on Sun, Dec 13, Thu, Dec 17." |
| D (full) | as E, but `Observed = [local midnight of Dec 13, local midnight of Dec 18)` | observed x 5 | "gx counted $0.26 · 1%"; no "Includes" line, no "at least" |

Run D API (trimmed; the coverage list is the whole list):

```json
"coverage":[{"day":"2026-12-13","claude":"observed","codex":"unavailable"},
 {"day":"2026-12-14","claude":"observed","codex":"unavailable"},
 {"day":"2026-12-15","claude":"observed","codex":"unavailable"},
 {"day":"2026-12-16","claude":"observed","codex":"unavailable"},
 {"day":"2026-12-17","claude":"observed","codex":"unavailable"}]
"windows":[{"harness":"Claude","start":"2026-12-13T18:00:00+02:00","end":"2026-12-20T18:00:00+02:00",
 "gateway":true,"gateway_used":20,"gap_mark":false,"outages":[],"no_reading":false,
 "gx_total":0.2646,"share":1}]     (at_least absent)
```

Run D page text: "Claude · weekly gateway period", "Hourly bars · Sun 13, 6 PM to Sun 20, 6 PM", "$20.00 of $50.00 at 18:46",
"gx counted $0.26 · 1%", "Limit at 40% · resets in 2d 23h · $0.01 per limit point", legend Design $0.05, Judge $0.04,
Other $0.18. Read again about 5 minutes later (the claude poll had run): still five `observed` days.

Screenshot (1440 x 900, run D): `docs/research/marketing-scenario-06-spend-chart-no-hatched-days/spend-no-hatch-1440x900.png`
(95 KB, checked in). It shows the weekly card with the hourly bars on Wed 16 and Thu 17, the limit line from Mon 14 to
Now, and no hatched band.

Codex is `unavailable` on every day. That does not hatch a Claude card: the chart reads only the window's harness
key (`windowCoverage`, `webui/src/stats/spendCoverage.ts:36`, code-read). It would matter only if a Codex card were drawn.

## Question 2: which days hatch, and why, and the smallest correct change

Run C (ticket 04's seed) hatches because the transcripts' own seed deliberately has bad days. The days depend on the
weekday (`ClaudeDaysAt`, `testutil/gxfixture/limitseed/claude.go:159-175`); on Thursday Dec 17:

- Dec 13 and Dec 14: **partial**. `claudeSeed` lists `Gaps` on Interrupted/Saturday/Sunday/Monday
  (`limitseed/claude.go:291`), and one turn has `NoRequest` (a lost identity), which the import flags partial
  (`migrations/spendimport.go:220-226`). (verified in run C; reason code-read)
- Dec 16: **unavailable** ("24 hours with no data"). `ClaudeDays.Unavailable` is left out of `Observed`
  (`limitseed/claude.go:238-245`) and has no records, so no stored state and no record means unavailable
  (`spendcollect/coverage.go:94-96, 125-127`). (verified; reason code-read)
- Dec 15 and 17 were observed: they hold records, or are in `Observed` (verified).

Other ways a day hatches, which the seed must avoid (code-read):

- An old-ledger record with no transcript has no time: `importClaudeJSON` stores it untimed and sets the day partial
  (`migrations/spendimport.go:127-129, 163-166`), and `Coverage` forces `partial` for `UntimedDays`
  (`spendcollect/coverage.go:110-117, 123-124`). `limitseed.spendPageOldUsage` (`GoneRequestID`) is exactly this; the
  `pageSeed`/`gapsSeed` shapes add it, `SpendPageClaudeSeed` alone does not. The marketing seed writes no `claude-usage.json`
  responses of its own (no `OldUsage`).
- A day the old ledger did not observe, which then holds records, becomes partial (`markUnobservedPartial`,
  `spendimport.go:148-161, 174-192`). Whole-day `Observed` makes every day observed, so none is in `unobserved`.
- A day only part-covered: `dayCoverage` is `observed` only when one clipped interval equals the whole local day
  (`tokenledger/claude.go:241-250`). That is why run E hatches the first day and today (verified).

**Smallest correct change** (this extends ticket 04's `SeedStored`; no new knob):

1. `testutil/gxfixture/spendlimitseed` (the new `SeedStored` and its `Stored` type from ticket 04): the Claude part of
   `Stored.Records` is a `limitseed.ClaudeUsage` built by the marketing transcript function (ticket 02), not
   `limitseed.SpendPageClaudeSeed` / `ClaudeSeed`, whose `Gaps`, `NoRequest` turn and unavailable day are test fixtures
   for the existing shapes. For it set: `Gaps = nil`; every `ClaudeTurn` with a request ID (`NoRequest = false`) and an `At`
   (always true for `ClaudeTurn`; a transcript turn always writes a timestamp, `limitseed/claude.go:100-103`); and
   `Observed` as one interval, local midnight of the period's first day to the local midnight after today.
2. Put that interval in one helper so the scenario cannot get it wrong, for example in
   `testutil/gxfixture/limitseed/claude.go`: `ObservedThrough(now, from time.Time) []tokenledger.Interval` returning
   `{LocalMidnight(from), LocalMidnight(now).AddDate(0,0,1)}`. The marketing scenario passes the weekly period's start
   (`spendlimit.PeriodStart(wire.SpendPeriodWeekly, reset)`, as `weekly(...)` in `spendlimitseed/gateway.go:95` computes it).
3. The seed's hourly samples must reach back to the same start (ticket 04, run C). They do not change coverage.

Use local midnight, not the UTC period start: the period starts at an hour in UTC (18:00 UTC here, 20:00 IST), so a
whole local day is needed at both ends (run E).

## Question 3: which API field does the Go test read?

- **Endpoint:** `GET /v1/stats/spend` (default query: the current window). Go client: `Reads.StatsSpend(ctx, "", "", "", nil, "", "")`
  (`apiclient/reads.go:258-276`), type `statsspend.Spend`.
- **JSON path:** `coverage[].claude` (`statsspend.Spend.Coverage []DayCoverage`, `DayCoverage.Claude` with tag `json:"claude"`,
  `server/wire/statsspend/statsspend.go:24, 145-149`).
- **Value that means observed:** the string `"observed"` (`spendstore.CoverageObserved`, `spendstore/store.go:29`). The
  other values are `"partial"` and `"unavailable"`.
- **Which days are in it:** one entry per local day from the earliest open window's start to today
  (`spend.go:207-213`, `buildSpend`; `spendcollect.Coverage` lists `daysBetween(from, to)` inclusive, `coverage.go:97-134`).
  The list is Claude and Codex together; assert on `.claude` only.
- **Why this is the field the chart reads:** `windowCoverage` hatches exactly the days where `c[key]` is `partial` or
  `unavailable` (`webui/src/stats/spendCoverage.ts:45-52`; `key` is `claude` for a Claude window, line 36).
- The card's "at least" wording comes from `Window.at_least` (`spend.go:228-234`, `fillShare`): true when any span day is not
  observed. A second, equivalent assertion: `windows[0].at_least` is absent or false (verified: absent in D, `true` in C and E).

Suggested Go assertion (code-read, not run): `len(s.Coverage) > 0`, `s.Coverage[len-1].Day == today`, and for every `c`,
`c.Claude == "observed"`; also the gateway window's `AtLeast == false`.

Caveats on the test (code-read):

- `Observed` ends at tomorrow's midnight computed when the fixture seeds. A test that reads the API after local midnight
  sees a new day with no records, which reads `unavailable`. Seed and read in the same run, and the assertion is safe
  except in the seconds around midnight.
- The coverage list starts at the UTC date of the period start (`first.Format(time.DateOnly)` of an unconverted
  `l.Start`, `spend.go:207`). West of UTC that can be one day after the local first day, so assert on the entries that
  exist (not on a fixed count of 5).

## Held question: may story 30 promise "no hatched day"?

**Yes**, with the conditions above. Phrase it as: "every Claude day in the weekly window reads observed", checked by the Go test on
`coverage[].claude`. The seed must (all verified unless noted):

- Observe whole local days from the period's first day through the end of today (the first day and "now" day hatch otherwise).
- Have no `Gaps` and no unavailable day inside the window.
- Use transcripts whose turns all have a request ID and a time, and write no old-ledger records without a transcript (code-read).
- Keep `PendingMigrations: spend-store-import`, `ClaudePoll: true` (the live poll left the days observed after 5 minutes).

The photo of the card (the screenshot) is not a test: a pixel check of "no hatch" is not needed, because the page draws a
hatch only for the days the API marks `partial` or `unavailable` (code-read; checked by eye in the screenshot).

## Claim list

| Claim | Proof | Read at |
| --- | --- | --- |
| A day hatches only when `partial` or `unavailable` | code-read `webui/src/stats/spendCoverage.ts:35-60` | be0afe64a |
| Probe D (whole-day `Observed`, no gaps, all turns timed) gives five `observed` Claude days and no hatch | verified: run D API, page text, screenshot | be0afe64a |
| Probe E (`Observed` = start..now) hatches the first day and today | verified: run E API and page text | be0afe64a |
| Probe C (ticket 04 transcripts) hatches Dec 13, 14 (partial), 16 (unavailable) | verified: run C API and page text | be0afe64a |
| Poll does not change observed days after 5 minutes | verified: run D read again | be0afe64a |
| Observed is one whole-day interval check | code-read `tokenledger/claude.go:241-250` | be0afe64a |
| Unobserved or untimed days become partial in the import | code-read `migrations/spendimport.go:127-166, 174-192, 220-226` | be0afe64a |
| API coverage rule: stored, else observed with records, else unavailable; untimed means partial | code-read `spendcollect/coverage.go:94-127`, `spendstore/store.go:679-688` | be0afe64a |
| Coverage list spans earliest open window start to today | code-read `server/stats/spend.go:140-215` | be0afe64a |
| Field is `coverage[].claude == "observed"` | code-read `statsspend.go:24, 145-149`, `spendstore/store.go:29`, `apiclient/reads.go:258-276` | be0afe64a |
| Codex `unavailable` does not hatch a Claude card | code-read `spendCoverage.ts:36` | be0afe64a |
| Midnight rollover and UTC-date start caveats | code-read only, not probed | be0afe64a |

## Probe commands

Throwaway probe code lives only in a scratch worktree and is not committed; the two files are pasted in full.

```sh
SCR=<scratch dir>                       # any scratch dir
cd <gx checkout>
git worktree add $SCR/wt06 -b research/marketing-scenario-06 marketing-scenario-design
cd $SCR/wt06
gx brief web-build
```

`testutil/gxfixture/spendlimitseed/probe06.go`:

```go
package spendlimitseed

import (
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/tokenledger"
)

// ProbeSeed06 writes hourly samples over the whole weekly period, the stored limit,
// and Claude transcripts whose coverage depends on mode:
//
//	"ticket04": the gateway-groups transcripts as they are (ticket 04 run C).
//	"full":      every turn has a request id, no gaps, Observed = local midnight of the period's first day to tomorrow's midnight.
//	"exact":     as full, but Observed = exactly period start to now (the edge case).
func ProbeSeed06(stateDir, root, mode string) error {
	now := time.Now()
	c := weekly(hourAt(now, 3*day))
	start := c.reset.Add(-7 * day)
	var samples []spendlimit.Sample
	total := now.Sub(start).Hours()
	for h := 0; start.Add(time.Duration(h)*time.Hour).Before(now); h++ {
		at := start.Add(time.Duration(h) * time.Hour)
		samples = append(samples, c.at(20*float64(h)/total, at))
	}
	samples = append(samples, c.at(20, now))
	if err := spendlimit.SeedHistory(stateDir, samples); err != nil {
		return err
	}
	u := limitseed.SpendPageClaudeSeed(now)
	if mode != "ticket04" {
		for _, tr := range u.Transcripts {
			for i := range tr.Turns {
				tr.Turns[i].NoRequest = false
			}
		}
		u.Gaps = nil
		first := limitseed.LocalMidnight(start.In(now.Location()))
		switch mode {
		case "full":
			u.Observed = []tokenledger.Interval{{Start: first, End: limitseed.LocalMidnight(now).AddDate(0, 0, 1)}}
		case "exact":
			u.Observed = []tokenledger.Interval{{Start: start, End: now}}
		}
	}
	home := filepath.Join(root, "home")
	if err := u.Seed(home, stateDir); err != nil {
		return err
	}
	g := gateways["gateway-groups"]
	l, err := spendlimit.Parse(g.text(now), now)
	if err != nil {
		return err
	}
	_, err = spendlimit.OpenStore(stateDir).Apply(l, now.Unix())
	return err
}
```

`testutil/gxfixture/catalog/probe06.go`:

```go
package catalog

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
)

func init() {
	Scenarios["probe-spend-cover"] = spec.Scenario{
		Epics: []epic{{Project: project, Name: "ready-epic", Tickets: []ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
		}}},
		PendingMigrations: []string{"spend-store-import"},
		ClaudePoll:        true,
		Config:            []string{"budget.claude-spend-warn-below=0"},
		StoreSeed: func(_, stateDir string) error {
			root := filepath.Dir(filepath.Dir(stateDir))
			return spendlimitseed.ProbeSeed06(stateDir, root, os.Getenv("PROBE_MODE"))
		},
	}
}
```

Start each fixture as a background call, stdout to a file (C = ticket 04 transcripts, E = exact, D = full days):

```sh
PROBE_MODE=ticket04 go run ./testutil/gxfixture --env probe-spend-cover > $SCR/fxC.env
PROBE_MODE=exact    go run ./testutil/gxfixture --env probe-spend-cover > $SCR/fxE.env
PROBE_MODE=full     go run ./testutil/gxfixture --env probe-spend-cover > $SCR/fxD.env
```

Browser, API and screenshot: `$SCR/look.sh <env file> <session> <out prefix>`, run from the worktree in one shell call
(same script as ticket 04's `Probe commands`):

```sh
source "$1"; S=$2; P=$3
playwright-cli -s=$S open about:blank
playwright-cli -s=$S run-code "async page => { await page.context().addCookies([{ name: '${GXF_WEB_COOKIE%%=*}', value: '${GXF_WEB_COOKIE#*=}', url: '$GXF_WEB_URL', secure: true }]) }" >/dev/null
playwright-cli -s=$S resize 1440 900
playwright-cli -s=$S goto "$GXF_WEB_URL#/stats/spend"
playwright-cli -s=$S run-code "async page => { await page.getByText(/Spend|No limit readings/).first().waitFor(); await page.waitForTimeout(2500) }"
playwright-cli --raw -s=$S eval "() => document.body.innerText.replace(/\n+/g,' | ')" > $P.text
playwright-cli --raw -s=$S eval "async () => { const r = await fetch('/v1/stats/spend'); return await r.text() }" > $P.api.json
playwright-cli -s=$S screenshot --filename=$P.png
playwright-cli -s=$S close
```

The API file holds the response as a JSON string, so read it with `jq 'fromjson | .coverage' $P.api.json`.

Cleanup:

```sh
go run ./testutil/gxfixture stop <GXF_PID>       # once per fixture
cd <gx checkout> && git worktree remove --force $SCR/wt06
```
