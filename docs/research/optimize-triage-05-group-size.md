# Group size benchmark (optimize-triage/05)

Run on 2026-11-30 (Claude Code 2.1.332, codex-cli 0.172.0), source revision `74a1f376e`, the approved
run plan of the ticket. 24 open follow-ups in 6 groups of 4. Each harness verified every row three
times: alone (24 workers), in groups of 2 (12) and in groups of 4 (6). Workers ran through gx's PTY
runner with the lean launch of the Startup cost benchmark. Claude was `claude-sonnet-5-5` at medium
effort, Codex `gpt-6.2-sol` at low effort. Compact rubric, plain estimates.

## Result

**Groups of 4 win on both harnesses**, under the plan's winner rule. One condition applies to Claude:
the win depends on reading its free-form destination text (see "Reply format fault").

- No arm closed a row. All 144 verdicts are `relevant`.
- No grouped worker routed a close or a merge. Some Claude questions recommend a merge of the push
  flakes. The single workers recommend the same merge.
- No row is missing. Every worker replied.
- Claude: groups of 4 cost 52% less than single rows and 35% less than groups of 2, at list price.
- Codex: groups of 4 used 28% to 37% less than groups of 2 on tokens and time, and 43% to 65% less
  than single rows. Both gaps are above the 20% tie line.

The win is on cost. Grouped replies differ in routes and estimates, and Claude's grouped replies are
shorter and ask fewer questions. The audit found no wrong close or merge, but it found two weaker
grouped routes on Codex.

## Cost per saved verdict

| Claude | Saved | Uncached input | Cache writes | Cache reads | Output | List price | Summed worker s | Wall s | Launches |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| single | 24/24 | 16 | 60.9K | 277.4K | 7.0K | $0.341 | 52.3 | 9.7 | 1.00 |
| groups of 2 | 24/24 | 9 | 44.9K | 232.3K | 5.1K | $0.254 | 36.9 | 7.4 | 0.50 |
| groups of 4 | 24/24 | 5 | 28.6K | 153.6K | 3.4K | $0.164 | 24.4 | 5.1 | 0.25 |

| Codex | Saved | Uncached input | Cache writes | Cache reads | Output | Summed worker s | Wall s | Launches |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| single | 24/24 | 35.3K | 0 | 116.5K | 1.02K | 34.2 | 5.9 | 1.00 |
| groups of 2 | 24/24 | 18.9K | 0 | 83.6K | 0.81K | 23.4 | 4.0 | 0.50 |
| groups of 4 | 24/24 | 12.4K | 0 | 53.1K | 0.58K | 15.7 | 3.1 | 0.25 |

- Uncached input is in tokens. Claude's is tiny because it writes new input to the cache.
- Wall seconds are computed, not measured. The run mixed arms in each wave. The number is the time
  each arm's own workers would need at 6 at a time, in job order, from their measured durations,
  divided by saved rows.
- Seconds start at the prompt. PTY startup added about 0.3 s (Claude) and 1.1 s (Codex) per worker.
- Longest worker: Claude 89, 91 and 123 s. Codex 47, 57 and 75 s.

Totals per arm:

| Arm | Claude price | Claude summed s / wall s | Codex uncached / cached / output | Codex summed s / wall s |
| --- | --- | --- | --- | --- |
| single | $8.19 | 1256 / 232 | 847K / 2796K / 24.5K | 821 / 142 |
| groups of 2 | $6.10 | 885 / 179 | 454K / 2007K / 19.3K | 563 / 96 |
| groups of 4 | $3.94 | 586 / 123 | 298K / 1274K / 13.8K | 377 / 75 |

Per group, the saving is not even. Claude groups of 2 cost 0.57 to 0.91 of the single price. Claude
groups of 4 cost 0.39 to 0.61.

## Verdicts, routes and estimates against single rows

| | Verdict same | Destination same | Estimate, median ratio | Rows over 1.5x apart | Estimate sum | Questions (`ask`) | Median evidence words |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Claude single | | | | | 817K | 66 (31) | 44.5 |
| Claude groups of 2 | 24/24 | 21/24 | 1.00 | 3/24 | 738K | 53 (28) | 35.5 |
| Claude groups of 4 | 24/24 | 20/24 | 0.83 | 4/24 | 685K | 45 (24) | 27.5 |
| Codex single | | | | | 526K | 7 (7) | 90 |
| Codex groups of 2 | 24/24 | 20/24 | 1.17 | 4/24 | 598K | 8 (8) | 102 |
| Codex groups of 4 | 24/24 | 21/24 | 1.29 | 7/24 | 579K | 7 (7) | 94 |

- Cited files vary a lot between arms. The mean overlap with the single arm's file list is 0.47 to
  0.64 (shared files over all files).
- There is no second single-row run. This benchmark cannot say how much of a difference is grouping
  and how much is normal variation between workers.
- Grouped workers can size a row as a follower of another row. Claude's single estimates for 925,
  939 and 940 are 25K, 35K and 30K. Its groups of 4 say 8K, 6K and 6K, "blocked by 922". gx would
  need to keep that dependency, or the small estimates are wrong. The dependency appears only in the
  free destination text and in questions. The reply has no field for it.

## Audit

Every changed route was checked against the code at `74a1f376e`. There were no changed close or merge
calls to check. "Defensible" means the cited code facts hold and either route is reasonable.

| Row | Harness | Single | Grouped | Finding |
| --- | --- | --- | --- | --- |
| 983 | Claude | implement | 2 and 4: grilling | Defensible. `check/defaults.go` sends every selected TS file to `vitest related`, and `ops.ts` exports runtime constants. How to detect a types-only change is an open choice. |
| 983 | Codex | research | 2 and 4: grilling | Defensible. Same facts. |
| 914 | Claude | implement | 4: grilling | Defensible. The hold loop in `waitforfinish.go` runs no guard ticks, while `lifecycle.go` ticks them only on a wait timeout. Which guards should run is an open choice. |
| 939, 940 | Claude | research | 2 and 4: implement | Defensible, cause unproven. `pushServer` sets no `SessionsDir`, so `server.New` uses the real data dir. `deliver` calls `Badge()` before it sends, and that reads every session there. `scripts/proc-cap` redirects only `XDG_STATE_HOME`. Nobody measured that this causes the timeout. The single worker for 922 found the same code and chose implement. |
| 877 | Codex | grilling | 2: implement | Defensible. The cited skill sections have no single order. All replies keep open `ask` questions. |
| 924 | Codex | grilling | 2: implement | Defensible. The recipe gap and the conflict between the two skills are in the code. |
| 924 | Codex | grilling | 4: implement | **Weaker.** It shrinks the work to docs (18K against 34K) because `premises.md` already has a claim-check rule. That rule landed on 2026-11-22 (`c215223ac`), before the ticket's evidence, and the ticket reports the problem again on 11-28 and 11-29. |
| 922 | Codex | research | 2: implement | **Weaker.** It proposes a narrower wiring assertion and leaves the cause of the timeout alone. The flake could stay. |
| 1081 | Codex | implement | 4: grilling | Defensible but costs a person's round. The two `4d` headings and the conflicting rules are in the code, and the ticket names the fix. |

### Row 939

All six workers (both harnesses, all three sizes) say `relevant`. That is correct. The test at
`server/push_wire_test.go` is unchanged since the failure.

The `fixed` verdict of the Codex gx workers in the Startup cost benchmark was wrong. It cited
`b7d58f23a`, which pins the Rest clock to noon. That commit landed on 2026-11-24, four days before
the failure on 2026-11-28, so the failing run already had it. One of the two replies also said the run
fell inside bedtime. Run `20261128T122653` is 17:26 in the tests' UTC+5 zone, outside 22:00 to 06:00.

## Reply format fault

The brief asked for the keys `row, verdict, evidence, destination, estimate, files, questions`, but it
did not list the allowed destination values. The rubric says "the ready epic as `implement`, or a
backlog as `grilling` or `research`". Codex answered with one word in all 72 rows. Claude often wrote
text such as `ready epic: implement`, `backlog: research` or a small object.

| Claude arm | Exact destination value | Readable as one value |
| --- | --- | --- |
| single | 11/24 | 24/24 |
| groups of 2 | 6/24 | 24/24 |
| groups of 4 | 12/24 | 24/24 |

- The tables above count a row as saved when its destination names exactly one of the three words.
  I chose this after the run.
- Under a strict reading, gx would refuse the other rows, every Claude arm has missing rows, and the
  rule picks no Claude winner. No row was retried.
- The product needs an enforced reply schema, or must state the allowed values in the brief.

## Spend

| | Plan | Stop line | Actual |
| --- | --- | --- | --- |
| Claude, list price | $11 to $17 | $22 | $18.26 (42 workers $18.23, one probe $0.03) |
| Codex, weekly limit | 10 to 12 points | 15 points | 9 points (37% to 46%) |

Claude was $1.26 over the plan's range and under the stop line. No other Codex session recorded a
limit reading during the run. The Codex limit cannot be split by arm, since the reading is a whole
percent and the waves mixed arms. The list price uses $2 uncached input, $4 one-hour cache write,
$0.10 cache read and $10 output per million tokens. All Claude cache writes were one-hour writes.

## Deviations from the plan

- **Codex isolation.** The Startup cost benchmark's lean launch let Codex read the whole disk. This
  run replaced its workspace sandbox and auto approval with the read restriction of the Rubric
  calibration benchmark: only the snapshot and the system minimum, no network, no approvals, no web
  search. All 42 Codex workers recorded that profile.
- **Word limit.** Every arm, single rows too, got "Under 300 words per row" and ended with a JSON
  array. The brief differs between arms only in its list of rows and their count.
- **Saved rows.** See "Reply format fault".
- **Wall time** is computed, as described above.
- **Probes.** One launch probe per harness ran before the waves. The Codex probe confirmed that a
  listing outside the snapshot is refused.

## Limits

- One run per row and arm. 24 rows, from one grouping pass, five of six groups from Claude's.
- All 24 rows were `relevant`, so the run does not test whether grouping changes a close call.
- **Rows were not hidden from each other.** One snapshot held all 24 input files. Workers that opened
  another benchmark row's file by name: Claude 11/24 single, 5/12 pairs, 2/6 fours. Codex 8/24, 5/12,
  2/6. Wildcard reads are not counted. The single arm is therefore not fully independent.
- Claude workers had no read sandbox. One single worker (row 902) listed files with a `Glob` under
  `~/.local/share/gx/brief/`, to find a log the ticket names. It returned three file paths. No
  Claude tool call touched the ticket store or notes. No Codex call named a path outside the
  snapshot.
- The history input is empty for 11 of 24 rows, because it only covers files and commits the ticket
  cites. Commits cited in 922 and 999 are not ancestors of `74a1f376e` and were left out. The
  snapshot has no `.git`.
- No ticket file was edited after 2026-11-30 08:19.
- Cache state: in every Claude arm the first response read a median 8.4K cached prefix. Waves mixed arms,
  so later workers may have had a warmer cache. Codex has no cache writes in its counts.
- Claude's list price is not the subscription allowance.
- No routing step ran. "Route" here means the destination each worker proposed.
- A failed worker in a group of 4 loses four rows. None failed here, so the run says nothing about
  how often that happens.

## Files

- `optimize-triage-05/prepare.py` builds the frozen inputs and the briefs.
- `optimize-triage-05/driver.go.txt` runs one wave. Copy it to `driver.go` (it is stored as text
  so that gx's guards skip it), build it with
  `go build -o /private/tmp/gx-triage-group-bench/driver docs/research/optimize-triage-05/driver.go`,
  and build `gx` into the same folder.
- `optimize-triage-05/waves.py` runs the waves with the spend gate.
- `optimize-triage-05/analyze.py` produces the numbers and `rows.csv`.
- `optimize-triage-05/rows.csv` has one line per harness, arm and row. The `job_*` columns repeat for
  each row of a worker, so count them once per `job` and harness.

Raw replies stay in `/private/tmp/gx-triage-group-bench/` and the harnesses' own session files.
