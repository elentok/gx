# Marketing scenario 04: can the weekly spend card render from stored samples alone?

Ticket `gx:marketing-scenario/04`. Read and probed on branch `marketing-scenario-design` (HEAD 17714adce),
2026-12-17, at 1440 x 900 in a real browser against throwaway fixtures (see `Probe commands`).

## Answer in short

- **Stored samples alone are not enough.** The gateway card also needs the **stored limit block**
  (`claude-spend-limit.json`). Without it the API returns no window and the page says
  "No limit readings yet for Claude." The ticket's list (samples, ledger, transcripts) misses that file.
- **The stored limit block needs no fake.** `spendlimit.OpenStore(stateDir).Apply(limit, receivedAt)` is exported
  and is what a live reading calls. Samples + that block + Claude transcripts, with the normal agentfake
  claude, draw the whole card: "Claude · weekly gateway period", "$20.00 of $50.00", the Design / Judge / Other
  hourly bars and the limit line.
- **A live read cannot hide or overwrite it.** The normal fakeclaude answers `claude -p /usage` with no
  `usage_report`, so the reading is `failed` ("claude: no usage_report") and a failed reading stores nothing.
  `GX_LIMITS_READ_INTERVAL=-1s` turns off the timer anyway.
- **Smallest correct change: option (a), done as a shared stored-data seed, not a marketing special case.**
  Split today's `spendlimitseed.Seed` into a stored-data part (history, records, the stored limit via
  `Store.Apply`) and the fake part (control file). Add a general `spec.Scenario` field that runs the stored part.
  Details under Question 3.

## Sources read

- `testutil/gxfixture/startup.go:58-63` (the claude swap), `:392-396` (`seedBeforeStart` calls `spendlimitseed.Seed`), `:419-421` (`ClaudePoll`).
- `testutil/gxfixture/main.go:175-177` (re-dispatch by shape when `sc.SpendLimit`).
- `testutil/gxfixture/spendlimitseed/spendlimitseed.go:58-65, 69-94` (`BuildFakes`, `Seed`).
- `testutil/gxfixture/spendlimitseed/history.go:43-55`, `gateway.go:38-57, 126-136, 274-292` (history, records, `weeklyShape`, `gateway-groups`).
- `testutil/gxfixture/catalog/spendlimit.go:19-41` (the scenario's `Steps: usage refresh`, `PendingMigrations`, `ClaudePoll`).
- `server/limits/spendlimit/store.go:15-103, 135-155` (`claude-spend-limit.json`, `Apply`, `Block`).
- `server/limits/spendlimit/history.go:99-108` (`SeedHistory`: samples only).
- `server/limits/statsspend.go:26` (`Gateway{Limit: store.Block, Samples: hist.Samples}`).
- `server/limits/spendgateway.go:90-94, 108-123, 169-181` (`usable`, `gatewayCard`, `rawSamples`).
- `server/limits/readingrun.go:70-121`, `readingparse.go:38-43` (`runClaudeReading`, `parseClaudeUsage`).
- `server/limits/limitsrefresh.go:118-175` (`read`, `settle`, `storeClaude`), `limitsrefreshtimer.go:46-58, 101-103`.
- `testutil/agentfake/cmd/fakeclaude/main.go:17-29`, `testutil/agentfake/conflict.go:111-116`, `probe.go:103-126`.
- `testutil/gxfixture/env.go:63-66` (`GX_LIMITS_READ_INTERVAL=-1s`), `spec/spec.go:294-297, 312-320`.

## Question 1: samples, ledger and transcripts only, normal claude

Probe scenario `probe-spend-stored` (throwaway, no `SpendLimit`, so no fake swap and no re-dispatch): epic
`ready-epic`, `PendingMigrations: spend-store-import`, `ClaudePoll: true`, `Config: budget.claude-spend-warn-below=0`, and a
`StoreSeed` that calls a probe function. The probe writes the `gateway-groups` samples (`SeedHistory`) and the
`gateway-groups` Claude transcripts (`seedRecords`), as `Seed` does. Three runs:

| Run | What is written | Result |
| --- | --- | --- |
| A | samples + transcripts only | No card. API `/v1/stats/spend`: `"entries":[],"steps":[],"windows":[],"lines":["No limit readings yet for Claude.","No limit readings yet for Codex."]`. Page text: "CLAUDE No limit readings yet for Claude." |
| B | A + stored limit block via `OpenStore(stateDir).Apply(Parse(text), now)` | Card draws. Page text: "Claude · weekly gateway period", "$20.00 of $50.00 at 18:05", "gx counted at least $0.26 · at least 1%", "Limit at 40% · resets in 2d 23h", legend "Design $0.05", "Judge $0.04", "Other $0.18", "Limit used (right axis)". API window: `limit_id: "claude-gateway"`, `gateway: true`, `gateway_used: 20`, `gateway_limit: 50`, `gateway_period: "weekly"`, `bar_minutes: 60`, `groups: ["Design","Judge","Other"]`. |
| C | B with one hourly sample from period start to now (0 to 20) | Same card, **and the limit line is drawn**: API `outages: []`, `gap_mark: false`, one segment with an hourly point from Dec 13 18:00 to now; "No limit reading" band gone. The only hatch left is the transcripts' own partial and "No spend data" days. |

Why A shows nothing (code):

- `readSpend` builds the window from `Gateway{Limit: s.store.Block(...), Samples: s.hist.Samples()}`
  (`server/limits/statsspend.go:26`). `gatewayCard` returns no card when `g.Limit == nil`
  (`spendgateway.go:109-111`), and the doc comment says "A nil Limit means no gateway card".
- `Block` is nil until `Store.Apply` runs (`spendlimit/store.go:143-145`). Only a reading calls `Apply`
  (`limitsrefresh.go:181`). `SeedHistory` writes only `spend-history.json` (`history.go:99-108`).
- In the existing `spend-limit` scenario the store is filled by `Steps: usage refresh` (`catalog/spendlimit.go:32`) through
  the usage-reading fake, which is the dependency the spec writer hit.

Screenshots: run B shows the card with the gaps and a "No limit reading" band; run C shows the same card with the
limit line (screenshots are in the session scratchpad and are not committed; the API numbers above are the evidence).
Bars are cents and mostly hatched here because this is the existing `gateway-groups` transcript data. Ticket 02
already covers the marketing transcript and coverage shape; this ticket does not change it.

Not tested in isolation: that `PendingMigrations: spend-store-import` and `ClaudePoll: true` are both needed for the
transcript import (the probe always set both, as `catalog/spendlimit.go:37-39` does).

## Question 2: what the normal claude replies to a usage read

- The server runs `claude -p /usage --output-format stream-json --verbose --safe-mode --no-session-persistence --strict-mcp-config --tools ""`
  with no stdin (`server/limits/readingrun.go:70-73`).
- In the fixture `claude` is fakeclaude. `claudefake.RunClaude` does not handle it, `IsHeadlessClaude` is false (no
  `--input-format`), so it runs `tuiclaude.TUIClaude()` (`fakeclaude/main.go:17-29`). I ran the same command by hand with
  stdin closed: it prints `fakeclaude probe: no initialize request` and exits 1, with no stdout.
- Empty stdout has no `usage_report` and no `result` line, so `parseClaudeUsage` returns "claude: no usage_report"
  (`readingparse.go:38-43`) and the reading is `failed` (`readingrun.go:46-51, 104-109`).
- `settle` stores only on `UsageRefreshStateOK`; a failure logs `limits reading failed` and **keeps what is stored**
  (`limitsrefresh.go:153-175`, its doc comment: "a failure keeps it").
- Live evidence: `gx usage refresh` on runs A and B printed `claude: failed` and `codex: skipped` (exit 1), the run A server log
  has `"limits reading failed","provider":"claude","err":"claude: no usage_report"`, run A's `spend-history.json` still had its
  2 samples, and the Spend page text and API were unchanged after the refresh (run B before and after: identical card).
- `GX_LIMITS_READ_INTERVAL`: `env.go:66` sets `-1s` for every scenario, and `limitsrefreshtimer.go:58` turns the timer off
  for a negative value (default is 30 minutes, `:48`). Only `limitstimed` scenarios set it again. So a 1h hold has no
  timer read; and even a timer or "Refresh" read only fails and changes nothing.
- One edge: a **skipped** reading (no `claude` on PATH) calls `store(readingResult{})`, which clears the stored limit
  (`limitsrefresh.go:165-169`). Fixtures always install fakeclaude on PATH (`startup.go:71`), so this does not happen.

Conclusion: with the normal fake, a read can neither overwrite nor hide the stored limit and samples.

## Question 3: smallest correct change

Stored data is enough once the stored limit block is written too, so option (b) (teach the usage-reading fake to play
agents) is not needed. It would also keep the gateway text reaching the server only through a fake.

Recommended: **(a), as a shared knob.** Do not add a marketing-only function.

1. **`testutil/gxfixture/spendlimitseed`**: split `Seed` (`spendlimitseed.go:69-94`) in two.
   - New `SeedStored(stateDir, root string, d Stored, now time.Time) error` that does what the probe does: `spendlimit.SeedHistory(stateDir, d.Samples)`,
     the Claude and Codex records (today's `seedRecords`, `gateway.go:42-57`), and
     `spendlimit.OpenStore(stateDir).Apply(limit, now.Unix())` for the limit parsed from `d.Text` with `spendlimit.Parse`.
   - `Stored` is `{Text string; Samples []spendlimit.Sample; Records limitseed.Seed}`. A `gatewayShape` already has exactly these three parts
     (`gateway.go:30-34`), so a shape converts to `Stored` with no new data.
   - `Seed` keeps the ledger (`budget.SeedLedger`) and the control file, and calls `SeedStored` for the rest. The `spend-limit`
     scenario then shares one code path with the new knob.
   - The existing shapes also gain the stored limit at seed time, with the same value the first `usage refresh` writes. Check
     `limitsflows/spendlimit_test.go` still passes; the `Steps: usage refresh` can stay.
2. **`testutil/gxfixture/spec/spec.go`**: a general field next to `SpendLimit` (`:294-297`), for example
   `GatewaySpend func(now time.Time) spendlimitseed.Stored`: "stored gateway limit, history and records; no fake claude, no
   re-dispatch". `spec` already imports `limitseed` and `perfdata`; `spendlimitseed` imports neither `spec` nor anything that does
   (checked with `rg`), so there is no import cycle.
3. **`testutil/gxfixture/startup.go`** `seedBeforeStart` (`:392-396`): add `if sc.GatewaySpend != nil { SeedStored(f.stateD, f.root, sc.GatewaySpend(now), now) }`
   next to the `SpendLimit` branch. `installBinaries` (`:58-63`) and `main.go:175-177` stay untouched because the field is not `SpendLimit`.
4. **Scenario side**: the marketing scenario sets `GatewaySpend`, `PendingMigrations: spend-store-import`, `ClaudePoll: true` and
   `Config: budget.claude-spend-warn-below=0` (ticket 02's list), and passes its own hourly samples (one per hour, at most 2h apart,
   `limitOutage`) and transcripts. `gateway-groups` can later be rewritten as `GatewaySpend` too, which would let it drop the fake.
5. **Docs by hand**: `skills/gx-ui-check/FIXTURE.md` and `webui/e2e/CATALOG.md` (no guard test).

Why not a `StoreSeed` closure in the marketing scenario: it works (that is the probe), but it needs the fixture root from
`filepath.Dir(filepath.Dir(stateDir))`, and it would copy the history and record code that `Seed` already has.

Open points: the headline still reads "of $50.00 at HH:MM" with the seed time (as in ticket 02); `Apply` records `receivedAt = now`,
so a 1h hold keeps that time. The ledger value (`GxSpendToday`, 4.82) is not needed for the card.

## Recommendation for the held spec question

How the `marketing` scenario seeds the weekly spend card: use the seed-only knob (a), because the probe shows stored data is
enough. State it as: "stored gateway data" (samples, transcripts, **and the stored limit block**), built as a shared
`spec.Scenario` field backed by a `spendlimitseed.SeedStored` split out of `Seed`, with no claude swap and no re-dispatch.
Marketing uses it with its own hourly samples and transcripts; it is not a marketing-only special case.

## Probe commands

Throwaway probe code lives only in a scratch worktree and is not committed. Setup:

```sh
SCR=<scratch dir>                       # any scratch dir
cd <gx checkout>
git worktree add $SCR/wt04 -b research/marketing-scenario-04
cd $SCR/wt04
gx brief web-build
```

Add two files in the worktree (written with the file-write tool).

`testutil/gxfixture/spendlimitseed/probe04.go`:

```go
package spendlimitseed

import (
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
)

// ProbeSeedStored writes only stored data (history samples, Claude records) and, when apply is
// true, the stored limit through the real Store.Apply. No fake claude, no control file.
func ProbeSeedStored(stateDir, root, shape string, apply, hourly bool) error {
	now := time.Now()
	g := gateways[shape]
	samples := g.samples(now)
	if hourly {
		c := weekly(hourAt(now, 3*day))
		start := c.reset.Add(-7 * day)
		samples = nil
		total := now.Sub(start).Hours()
		for h := 0; start.Add(time.Duration(h)*time.Hour).Before(now); h++ {
			at := start.Add(time.Duration(h) * time.Hour)
			samples = append(samples, c.at(20*float64(h)/total, at))
		}
		samples = append(samples, c.at(20, now))
	}
	if err := spendlimit.SeedHistory(stateDir, samples); err != nil {
		return err
	}
	if err := seedRecords(stateDir, root, shape, now); err != nil {
		return err
	}
	if apply {
		l, err := spendlimit.Parse(g.text(now), now)
		if err != nil {
			return err
		}
		if _, err := spendlimit.OpenStore(stateDir).Apply(l, now.Unix()); err != nil {
			return err
		}
	}
	return nil
}
```

`testutil/gxfixture/catalog/probe04.go`:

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
	Scenarios["probe-spend-stored"] = spec.Scenario{
		Epics: []epic{{Project: project, Name: "ready-epic", Tickets: []ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
		}}},
		PendingMigrations: []string{"spend-store-import"},
		ClaudePoll:        true,
		Config:            []string{"budget.claude-spend-warn-below=0"},
		StoreSeed: func(_, stateDir string) error {
			root := filepath.Dir(filepath.Dir(stateDir))
			return spendlimitseed.ProbeSeedStored(stateDir, root, "gateway-groups",
				os.Getenv("PROBE_APPLY") == "1", os.Getenv("PROBE_HOURLY") == "1")
		},
	}
}
```

Start each fixture as a background call, stdout to a file (run A has no apply, B applies, C applies with hourly samples):

```sh
PROBE_APPLY=0 go run ./testutil/gxfixture --env probe-spend-stored > $SCR/fxA.env
PROBE_APPLY=1 go run ./testutil/gxfixture --env probe-spend-stored > $SCR/fxB.env
PROBE_APPLY=1 PROBE_HOURLY=1 go run ./testutil/gxfixture --env probe-spend-stored > $SCR/fxC.env
```

Browser, API and screenshot, one script per fixture (`$SCR/look.sh <env file> <session> <out prefix>`; run it from the gx
checkout so the browser config accepts the fixture certificate, and in one shell call, because the browser session ends with the call):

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

Question 2 probes (fixture env sourced first, so the call reaches the fixture):

```sh
"$GXF_GX" usage refresh                       # prints "claude: failed", "codex: skipped"
rg -n 'limits reading failed' "$GXF_STATE_DIR/server.log"
HOME=$SCR/fh $SCR/bin/fakeclaude -p /usage --output-format stream-json --verbose --safe-mode --no-session-persistence --strict-mcp-config --tools "" </dev/null
                                              # built with: go build -o $SCR/bin/fakeclaude ./testutil/agentfake/cmd/fakeclaude
```

Cleanup:

```sh
go run ./testutil/gxfixture stop <GXF_PID>
cd <gx checkout> && git worktree remove --force $SCR/wt04
```
