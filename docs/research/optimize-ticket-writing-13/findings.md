# Token profile at current prices

Answers `gx:optimize-ticket-writing/13`. Claude only. Savings and variant costs are estimates, not
measurements. Token counts, times and read counts are unchanged from the ticket 01 profile.

## Files and method

- `reprice.py` prices the saved ticket 01 data again, `analyze.py` builds the tables, `compare.py`
  puts old and new side by side, and `check.py` holds the checks.
- Run `reprice.py data.json data-repriced.json`, then `analyze.py data-repriced.json` and
  `compare.py data.json data-repriced.json`.
- Full new tables are in `report.txt`, old against new in `compare.txt`.
- The input data was in `/private/tmp/gx-otw-profile/` and is lost on reboot.

## Prices and checks

Source: https://platform.claude.com/docs/en/about-claude/pricing, fetched 2026-12-01. Dollars per
million tokens as input / output / cache read / 5-minute write / 1-hour write.

- Opus 5.5: 4 / 20 / 0.20 / 5 / 8
- Sonnet 5.5: 2 / 10 / 0.10 / 2.50 / 4
- Haiku 5.5: 0.10 / 0.50 / 0.01 / 0.125 / 0.20 up to a 100K prompt, then 0.50 / 2.50 / 0.05 / 0.625 / 1

Checks: the same 39 runs; the old data reproduces the old report exactly; 20,170 message ids, none
in two files; all usage is standard tier, standard speed, global. Codex prices were not checked,
because no number depends on them.

## Totals per step

| Step | Model | Total $ (old to new) | Share % | Median per run $ |
| --- | --- | --- | --- | --- |
| Writers | Sonnet | 536 to 246 | 41.4 to 48.3 | 11.44 to 5.46 |
| Create-tickets main | Sonnet | 119 to 58 | 9.1 to 11.4 | 3.10 to 1.48 |
| First review | Opus (one Sonnet agent, $1.76) | 283 to 57 | 21.9 to 11.2 | 6.07 to 1.19 |
| Spec subagent | Sonnet | 92 to 52 | 7.1 to 10.1 | 2.11 to 1.16 |
| Review and grilling main | Sonnet | 76 to 41 | 5.9 to 8.0 | 1.49 to 0.83 |
| Re-review | Opus | 138 to 29 | 10.7 to 5.6 | 3.96 to 0.85 |
| Spec main | Sonnet | 40 to 21 | 3.1 to 4.1 | 0.45 to 0.22 |
| Amend | Sonnet | 11 to 6 | 0.9 to 1.3 | 0.66 to 0.40 |
| All | | 1,296 to 510 | 100 | 29.57 to 12.09 |

- By model: Sonnet $878 to $426 (84%), Opus $418 to $84 (16%).
- Both reviews: 32.5% to 16.8%. The three main-session phases: 18.1% to 23.5%.
- By token kind: cache read 37%, 5-minute write 26%, output 26%, 1-hour write 12% (main sessions
  only).

## Median cost

| Measure | Old $ | New $ |
| --- | --- | --- |
| Per run | 29.57 | 12.09 |
| Create-tickets with writers, per run | 14.95 | 7.08 |
| Writers, per ticket | 0.68 | 0.32 |
| Create-tickets, per ticket | 0.81 | 0.38 |
| Spec to tickets, per ticket (p10 to p90 now 0.47 to 0.97) | 1.79 | 0.67 |
| Writers, per extra ticket | 0.80 | 0.35 |

## Waste ranked

Strict order of the $510. Shares overlap.

| New rank (old) | Block | Old $ and % | New $ and % |
| --- | --- | --- | --- |
| 1 (3) | Reads carried by writers, estimate (74 to 66% of writer cost) | 398, 30.7 | 163, 32.0 |
| 2 (1) | Writer calls above 150K | 367, 28.3 | 161, 31.5 |
| 3 (2) | Both reviews, not shown to be waste | 421, 32.5 | 86, 16.8 |
| 4 (5) | Writer output | 99, 7.6 | 66, 12.9 |
| 5 (7) | Spec subagent | 92, 7.1 | 52, 10.1 |
| 6 (4) | Startup context read again | 65, 5.0 | 22, 4.3 |
| 7 (6) | Skill reads | 33, 2.6 | 14, 2.7 |
| 8 (8) | Rule-breaking commands | under 1% | under 1% |

- Repeated reads, inside item 1: $140 to $57, about 11% both times. The part across writers is $48
  to $19 (3.8%).
- Ceiling of the saving from restarting a writer, as a share of the pipeline: at 100K, $198 (15.3%)
  to $64 (12.5%); at 150K, $157 (12.2%) to $52 (10.2%).
- Writer cost by token kind: cache read 62 to 45%, write 19 to 28%, output 18 to 27%.
- The create-tickets main session ($58, 11.4%) is in neither waste list.

## Earlier conclusions that change

- **Ticket 01:** writers 41% to 48%; the part of writer cost above 150K 68% to 65%; Opus review 33%
  to 17%; repeats stay 32%, because it is a count.
- **Ticket 02:** "about $70 per variant" becomes about $27 for 41 tickets at the median per ticket
  (the same method at old prices gives $73). Runs like the frozen specs suggest about $40:
  `back-fwd-nav` $25.27 to $9.80, `deliver-primitive` $62.35 to $24.13, plus $6.47 (median of three
  small runs) for `better-code-review`, which is not in the sample. Three Claude variants are about
  $80 to $120, without grading, repeats or Codex. A replay may cost less (not measured).
- **Ticket 03:** the lean launch saving goes from $46 of $1,296 (3.5%) to $15 of $510 (3.0%).
  "Writers stay subagents" holds. The 30% per ticket target is now about $0.20 (was $0.54) and needs
  a 62% writer saving from writers alone (was 72%). The estimated ceiling of small writers is 10 to
  13% of the pipeline (was 12 to 15%), so that variant alone is unlikely to pass, as before.
- **Ticket 06:** no price figure; the rules stay. Its cost case is the smaller restart ceiling.
- **Ticket 07:** the first review goes from about $5.76 per run to $1.19.
- **Ticket 08:** holds. The worker-model saving is $0.43 median ($0.46 mean) over 31 re-reviews,
  3.6% of $12.09.
- **Ticket 12:** a lean start is worth 3.0% of the pipeline, at most 4.4% ($23) if the first cache
  write is saved too.

## Open questions

1. Does the claim checker of "spec does the slicing" still pay for itself? The first review is only
   $1.19. A checker may cost $0.43 (a re-review on Sonnet) to $0.71 (a spec agent), and it runs
   again after fixes. Halving the first review saves about $0.60 (5%). Its case must now rest on
   fewer writer reads or on quality.
2. Which prices do the benchmark runs use? `ralphloop/metrics/report_metrics.go` and
   `scripts/authoring-cost.py` still have the old table. The Go table also prices 1-hour writes as
   5-minute writes.
