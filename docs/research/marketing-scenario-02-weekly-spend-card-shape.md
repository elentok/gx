# Marketing scenario 02: weekly spend card shape

Ticket `gx:marketing-scenario/02`. Read on branch `marketing-scenario-design` (HEAD 17714adce), 2026-12-17,
at 1440 x 900 in a real browser against fixtures (see `Probe commands`).

## Answer in short

- Use the Spend page's **gateway card** (`Claude · weekly gateway period`). It is the only card with
  "$20.00 of $50.00", bars coloured by Agent group (Design, Judge, Other) and a limit line.
- The `spend-limit --shape gateway-groups` seed already makes that card, but its bars are cents, mostly
  hatched, and the limit line is hidden. It needs a marketing-owned shape (more transcripts, own
  coverage, hourly limit samples). Details below.
- The `spend-page` / `stats-page` "Claude · weekly window" card shows **estimated dollars of spend and a
  percent** ("Limit at 14%"). It never shows "$X of $Y". Not usable.
- Throughput data can seed into a scenario with the `acme-*` projects. Put it in **archived epics**, so the
  sidebar stays clean. Archived tickets need a small seed fix (see `Throughput`).

## Sources read

- `testutil/gxfixture/spendlimitseed/gateway.go:73-86, 126-136, 155-158, 274-292` (shape table, `gatewayText`, `weeklyShape`, `gateway-groups`).
- `testutil/gxfixture/spendlimitseed/spendlimitseed.go:69-94` (`Seed`: ledger, records, control file).
- `testutil/gxfixture/catalog/spendlimit.go:19-41` (scenario: `SpendLimit: true`, `PendingMigrations: spend-store-import`, `ClaudePoll: true` when the shape has records).
- `testutil/gxfixture/limitseed/spendpage.go:173-190, 236-253` and `limitseed/claude.go:146-260` (`spendPageSamples`, `SpendPageClaudeSeed`, `ClaudeDaysAt`, `claudeSeed`).
- `webui/src/stats/SpendPage.tsx:27-33, 59-76, 85-100, 430-505` (`titleOf`, `GatewayHead`, `limitLine`, `WindowCard`).
- `webui/src/stats/SpendCards.tsx:73-153` (`SpendLimitCard`, on Cost and effort).
- `webui/src/stats/spendCoverage.ts:33-62`, `webui/src/stats/spendLimit.ts`, `webui/src/stats/SpendChart.tsx:57-197`.
- `server/limits/spendwindows.go:70-77, 235-271` (`limitOutage = 2h`, `fillLine`).
- `tokenledger/claude.go:241-251` (`dayCoverage`).
- `server/stats/statsbuild.go:123-304` (what each Throughput series counts), `server/stats/stats_test.go:55-76, 187-200` (archived epics count).
- `testutil/gxfixture/spec/statspage/statspage.go:21-136`, `testutil/gxfixture/spec/spec.go:42-58, 83-89, 129-130`, `testutil/gxfixture/seed.go:314-343`, `server/servertest/store.go:125-250`.
- `webui/src/usage/SpendStrips.tsx`, `server/limits/spendlimit/store.go:133-153`, `config/budget.go:10`.

## Candidate 1: `spend-limit --shape gateway-groups`

Seed: gateway text `Spend limit: $20.00 / $50.00 spent this week (40%) · resets <now+3d, hour>`; two stored
samples (5 at now-3d, 18 at now-1h); Claude records `limitseed.SpendPageClaudeSeed(now)`
(`gateway.go:279-285`). The weekly reset is an offset (`hourAt(now, 3*day)`), so the card is already
time-relative. `weeklyShape` always uses limit 50 and `c.at(used, t)` samples.

Seen on screen (Spend page, `#/stats/spend`):

- Section nav: Spend, Throughput, Cost and effort, Grilling, Friction, Launch, Design, Web performance, Mental health.
- Page: "Spend", "Estimated dollars · all projects · times on your local clock"; controls "From", "To", "Current", "Agent group All", "Step All", "Split by Agent group".
- Group label "CLAUDE", card title "Claude · weekly gateway period", top right "Hourly bars · Sun 13, 5 PM to Sun 20, 5 PM".
- Headline: "$20.00" then "of $50.00 at 17:32" (the "at HH:MM" is the seed time, today's wall clock; an older sample would read "on Dec 12").
- Lines: "gx counted at least $0.26 · at least 1%", "Limit at 40% · resets in 2d 23h · at least $0.01 per limit point".
- Chart: left axis $0.00 to $0.20, right axis 0% to 100%, day ticks Mon 14 .. Sun 20, "No spend data" band on Wed 16, "40%" marker at "Now".
- Legend: "Design $0.05", "Judge $0.04", "Other $0.18", "Limit used (right axis)".
- Note: "Includes 2 partial days and 24 hours with no data. Spend may be incomplete on Sun, Dec 13, Mon, Dec 14."
- Buttons: Previous, Next (disabled), Current. Then "CODEX" and "No limit readings yet for Codex."
- Amber strip on every page: "$30.00 left of the $50.00 Claude spend limit" / "Ask for a higher limit now. Resets Dec 20."
- Cost and effort section: cards "Claude spend" ("$15.00 partial" after my probe), "Claude spend limit" ("$20.00 of $50.00 this week", red dotted limit line, "limit $50.00", "resets Dec 20"), "Claude weekly burn", "Codex weekly burn", "Claude 5-hour burn", "Codex 5-hour burn", "Claude weekly quota", "Codex weekly quota", "Claude 5-hour quota".

Why it looks poor for marketing:

1. **Bars are cents.** The bar dollars come from imported Claude transcripts (tokens x price), not from the
   gateway text. The seed's turns are ~900 in / 6,000 cache write / 30,000 cache read / 800 out tokens, so
   the week totals $0.26 against "$20.00 of $50.00" ("at least 1%").
2. **Bars sit on a few days.** `ClaudeSeed` puts usage on weekday-dependent days (`ClaudeDaysAt`), the
   rest is empty. Hourly bars are thin (168 slots over 7 days).
3. **Hatching and notes.** `claudeSeed` leaves its usage days out of `Observed` on purpose (to make them
   "partial"), and one day has no coverage ("unavailable", "No spend data"). That prints the hatch bands,
   "at least" prefixes and the "Includes 2 partial days ..." note.
4. **The limit line is not drawn.** `limitOutage = 2h` (`server/limits/spendwindows.go:77`): two readings
   more than 2 hours apart break the line and add a "No limit reading" hatch. The shape has 2 samples 3 days apart.
5. **The amber strip.** `budget.claude-spend-warn-below` defaults to 50 (`config/budget.go:10`); $30 left is
   below it, so the strip shows on all 8 screens. I ran `gx server settings-set --set budget.claude-spend-warn-below=0`
   in the fixture: the strip disappeared. In a scenario, use `spec.Scenario.Config: []string{"budget.claude-spend-warn-below=0"}` (`spec.go:129-130`).

I wrote two extra transcript files into the running fixture's Claude home (see `Probe commands`; Design
and "hello there" openings, 7 and 4 turns of 100k to 250k cache write, 0.7M to 2M cache read, 25k to
80k output tokens, Dec 14 to 17). The collector imported them within a second: legend became
"Design $11.43", "Judge $0.04", "Other $7.40", "gx counted at least $18.87 · at least 94%", chart axis
to $4.00 with visible purple and grey bars on Mon 14 to Thu 17. So the card scales with the transcripts,
and a marketing shape can reach "gx counted ~$19 · ~95%" of the "$20.00". It still showed the hatch, the
"No limit reading" band and "Includes 3 partial days" until coverage and samples are seeded (points 3 and 4);
I did not seed those live, so those two fixes are from code reading, not from the screen.

## Candidate 2: `gateway-weekly`

`gateway.go:73-86, 156-158`: same text and samples as candidate 1 but `records == nil`, so no transcripts:
no bars, "gx counted $0.00". Not run on screen; read from code (`HasRecords` is false, `catalog/spendlimit.go:37`).

## Candidate 3: `spend-page` "Claude weekly window"

`limitseed/spendpage.go:173-190, 240-253`: Claude weekly samples 30% then 44% and the transcripts of
candidate 1 (not gateway). The card is `WindowCard` without `w.gateway` (`SpendPage.tsx:479-491`): headline
"estimated spend in this window" in dollars, then "Limit at N%". Seen on screen in `stats-page`
(same card code): title "Claude · weekly window", right "Hourly bars · Mon 14, 12 PM to Mon 21, 12 PM",
"at least $0.22 estimated spend in this window", "Limit at 14% · resets in 90h 25m · at least $0.02 per limit point".
It also shows "Claude · 5-hour window" ("at least $0.00 estimated spend in this window", "Limit at 4% · resets in 1h 38m",
"Includes 3 hours with no data. No spend data for this window.", with a hatched band that spills left over the sidebar).
So the Claude window card shows a **percent**, with an estimated dollar total; it cannot show "$20 of $50".

## Recommended seed shape

Make a marketing-owned gateway shape (a `spendlimitseed` shape or a function the marketing scenario calls),
built from `now`, so it fits "every time is an offset":

1. Gateway text and samples: `gatewayText("$", 20, 50, "this week", hourAt(now, 3*day))`, with one sample
   per hour (at most 2h apart, `limitOutage`) from the start of the period to now, rising from 0 to 20.
   This draws the limit line and removes the "No limit reading" band.
2. Claude transcripts of your own: turns on each day of the current period, hourly spread, with large
   cache write/read and output tokens (scale from the probe above), openings `/gx-design` (Design),
   `skills.JudgeSignature + ...` (Judge) and a plain opening (Other). `SpendPageClaudeSeed` shows the
   opening-to-group mapping (`spendpage.go:244-251`). Keep tickets out of the seed so groups come from the
   opening only.
3. Coverage: pass `Observed` intervals for every day of the period (`ClaudeUsage.Observed`) and no `Gaps`,
   so there is no hatch, no "at least", no partial or "No spend data" note (`dayCoverage`).
4. `Config: budget.claude-spend-warn-below=0` to drop the amber strip.
5. The scenario needs `PendingMigrations: spend-store-import` and `ClaudePoll: true`, as
   `catalog/spendlimit.go:37-39` does for shapes with records.

Open points: the card text is "$20.00 of $50.00 at HH:MM" (cents and the time are part of the UI; "$20 of
$50" is not exact), and today's day may still read partial if `Observed` does not cover the whole of today:
check on screen after the shape is built.

## Throughput on `stats-page`

All 7 cards have data (seen on screen, "All projects · last week and this week", 2 weeks):
"Tickets merged" (19, 1.6/day), "Epics merged" (2, 0.2/day), "Designs completed" (1, 0.1/day),
"Lines of code" (+1.5K -1.2K, legend Added, Removed), "Follow-ups" (4 created · 4 finished, legend Created,
Finished), "Forked tickets" (6, 0.5/day, legend Code review, Verify, Other), "Waiting for design"
(2, "maps open now"). The sidebar of that fixture lists the epics (billing-redesign, checkout, history x2,
nav-map, payments, reports-map, search, themes), so live epics would crowd a marketing sidebar.

How each card gets data (`server/stats/statsbuild.go`, seed in `spec/statspage/statspage.go`):

| Card | Counts | Seed in `statspage.go` |
| --- | --- | --- |
| Tickets merged | done tickets by `done_at`, not in maps or plan epics | `b.done` / `typed` tickets (`DoneAt`) and `b.history` (a done ticket every 3rd day) |
| Epics merged | non-map epics by `merged_at` | `EpicMeta` `b.merged(ago, added, removed)` |
| Lines of code | `lines_added`, `lines_removed` of merged epics | same `merged` frontmatter |
| Designs completed | maps with `design_step` branch or done, by `completed_at` | `b.designMap` + `design_step: done` + `completed_at` |
| Waiting for design | maps open on each day (`created_at` to `completed_at`) | `designMap(createdAgo)`; live Designs count too |
| Follow-ups | tickets of an epic named `follow-ups`: `created_at` (created), done or cancelled (finished) | `b.followUp` in epic `follow-ups` |
| Forked tickets | tickets with `parent` by `created_at`, split by the parent's type | `b.fork` with `CreatedAt` and `Parent` |

All dates come from `builder.at(ago)`, built from the `now` passed to `Scenario(now)`: already offsets.
Only the project names are hard-coded (`project = limitseed.Project`, `docs = "docs-site"`), so `acme-*`
projects only need new constants or a parameter.

**Archived epics keep the sidebar clean.** Probe: I wrote an epic under `<store>/demo/.archive/probe-arch/`
(`merged_at` and `completed_at` yesterday, `lines_added: 300`, `lines_removed: 100`, one done ticket with
`done_at`). The Throughput cards became "Tickets merged 1", "Epics merged 1", "Lines of code +300 -100",
and the sidebar still listed only `ready-epic`. This matches `server/stats/stats_test.go:187-200`
("live and archived epic").

**Gap in the seed:** `spec.Scenario.Archived` (`spec.go:48-58`) writes its tickets with only `id`, `status`
and `type` (`seed.go:336`): no `done_at`, `created_at`, `parent` or `category`. So archived epics give
Epics merged, Lines of code, Designs completed and Waiting for design today (all from epic `Meta`), but not
Tickets merged, Forked tickets or Follow-ups. The clean fix: make `seedArchived` write each ticket through
`servertest.WriteTicketFile(store, project, ".archive/"+name, id, slug, opts)` (it keeps an existing
`project.json`, `store.go:157`, so the "no project.json in .archive" reason in the `seed.go:328` comment does
not hold once the project exists), instead of the hand-built front matter. Then the statspage builder's
tickets move over unchanged. I did not run this change; it is from code reading. Follow-up epics live in an
epic named `follow-ups`; I did not check that a `.archive/follow-ups` epic counts (`originalEpic(tk, e.Name)`),
so keep that one live (statspage already does, and the sidebar did not list it).

## Probe commands

```sh
SCR=/private/tmp/claude-501/s/652089983984/scratchpad   # any scratch dir
cd <gx checkout>                                         # repo root
gx brief web-build
# fixture 1: the gateway card (run as a background call, stdout to a file)
go run ./testutil/gxfixture --env --shape gateway-groups spend-limit > $SCR/fx-spend.env
# fixture 2: Throughput and window cards
go run ./testutil/gxfixture --env stats-page > $SCR/fx-stats.env
```

Browser (own session names, the worktree-named session may be shared; the cookie and port are in the
`--env` file, `GXF_WEB_URL` and `GXF_WEB_COOKIE`):

```sh
playwright-cli -s=r02spend open about:blank
playwright-cli -s=r02spend run-code "async page => { await page.context().addCookies([{ name: '<cookie name>', value: '<cookie value>', url: '<GXF_WEB_URL>', secure: true }]) }" >/dev/null
playwright-cli -s=r02spend resize 1440 900
playwright-cli -s=r02spend goto "<GXF_WEB_URL>#/stats/spend"
playwright-cli -s=r02spend run-code "async page => { await page.getByText(/gx counted/).first().waitFor() }"
playwright-cli --raw -s=r02spend eval "() => document.body.innerText.replace(/\n+/g,' | ')"
playwright-cli -s=r02spend screenshot --filename=$SCR/spend.png
```

Same for `#/stats/throughput`, `#/stats/cost` and the stats-page fixture.

Archived epic probe (files written with the file-write tool into the fixture's store,
`$XDG_DATA_HOME/gx/tickets/demo/.archive/probe-arch/`):

```
ticket.md:
---
status: open
completed_at: 2026-12-16T10:00:00Z
merged_at: 2026-12-16T10:00:00Z
lines_added: 300
lines_removed: 100
---
# probe-arch

issues/01-work.md:
---
id: "01"
status: done
type: implement
done_at: 2026-12-16T10:00:00Z
created_at: 2026-12-15T10:00:00Z
---
# work
```

Extra transcript probe (in `$HOME/.claude/projects/-work-fixture/`, format as the existing
`seed-today-design.jsonl`): `probe-design.jsonl` (first line `{"cwd":"/work/fixture","message":{"content":"/gx-design","role":"user"},"type":"user"}`,
then 7 assistant lines with `message.id`, `message.model: claude-sonnet-4-5`, `message.usage` of
cache_creation 90k to 250k, cache_read 0.7M to 2M, input 3000, output 25k to 80k, a `requestId` and a
`timestamp` on Dec 14 to 17) and `probe-other.jsonl` (opening `hello there`, cwd `/work/elsewhere`, 4 turns).

Warning strip off, in a fixture shell (`source $SCR/fx-spend.env` first so the call reaches the fixture):

```sh
"$GXF_GX" server settings-set --set budget.claude-spend-warn-below=0
```

Stop each fixture and close each browser:

```sh
go run ./testutil/gxfixture stop <GXF_PID>
playwright-cli -s=r02spend close
```

Note: `go run ./testutil/gxfixture open <scenario>` failed for me ("Browser 'marketing-scenario-design' is
not open"), because it drives the shared worktree-named session, which is not open; I opened my own session by hand as above.
