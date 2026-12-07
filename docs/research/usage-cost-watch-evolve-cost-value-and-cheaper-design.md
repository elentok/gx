# gx-evolve: value of the follow-ups, harm, code-only detection, cheaper designs and models

Map ticket: `gx:usage-cost-watch-evolve-cost/05` (Evolve value and cheaper design). Code read at `4e84da278`. Earlier findings reused, not redone: branch `research/evolve-deepread-cost-cause` (`docs/research/usage-cost-watch-evolve-cost-deepread-cause.md`) and branch `research/evolve-digest-safe-cuts` (`docs/research/usage-cost-watch-evolve-cost-digest-safe-cuts.md`). Costs come from Claude Code transcripts under `~/.claude/projects/`, deduplicated by (message id, request id) and priced with `ralphloop/metrics/pricing.go` (rows copied into `runs.py`, see `Probe commands`). Follow-up data comes from the ticket store. No evolve run was replayed and no model was called. All dates are UTC, 2026.

## Summary

- The sample is the last 100 follow-ups with an evolve source: filed Dec 2 16:04 to Dec 6 20:42, from 17 evolve runs. I rated them myself (one rater, ticket text only).
- Value (Q1): 40 real bugs or gaps (R), 50 useful ideas (U), 10 nits (N). 71 are promoted and the ticket is done, 7 promoted and open, 4 closed duplicate, 18 still draft. None was closed obsolete or not-worth-it yet (the sample is at most 5 days old). Of the 323 older evolve follow-ups, 79% were promoted, 11% fixed by other work, 6% obsolete, 3% duplicate.
- Harm (Q2): small. 10 nits and 4 duplicates in 100. Acting on the 78 promoted ones cost $37.82 of implement spend ($0.48 each). The evolve runs that found them cost about $0.84 per follow-up (17 matched runs, $77.56 for 92 follow-ups). Finding costs more than fixing. The person's own review time is not measurable.
- Detection (Q3), by my rating: 16 found by a script alone (R5 U3 N8), 47 by a script plus one model judgement (R27 U19 N1), 37 only by an agent reading a transcript (R8 U28 N1). A script plus a judge reaches 32 of the 40 R but only 22 of the 50 U.
- Cost today (Dec 2 to 6, 20 runs with 3 or more subagents): mean $5.21 per run (median $5.69): main $0.97, 6.8 Sonnet deep-readers $2.40, Opus consultant $1.84.
- Cheaper designs (Q4), per run: Sonnet consultant $4.29; no consultant $3.37; 3 deep-readers $3.87; script plus Sonnet judge, no deep-readers, $1.25; script only about $0. Loss is measured only where the group table can say it (see Q4).
- Models (Q5), same token mix repriced: Haiku deep-readers plus Sonnet consultant $2.19 ($2.34 to $2.79 if Haiku needs 1.5 to 3 times the tokens); Haiku plus Opus consultant $3.11 ($3.26 to $3.71). What each loses cannot be measured without a replay. A probe of about $1 is proposed.
- Recommended order is at the end.

## Method and sample

| Item | Value |
|---|---|
| Store | `gx tickets root` parent: `gx/follow-ups`, `gx/follow-ups-archived`, other projects' epics of the same names. 1,412 follow-ups in all |
| How an evolve follow-up is told from others | `## Source` text matches `gx-evolve`, `evolve retro` or `retro of` (the gx-evolve skill says Source names the epic, tickets, sessions and `gx-evolve`). 423 match. A handful of false hits exist (a follow-up that only cites an evolve ticket; I saw 2 in the 100) |
| Sample | the last 100 of the 423 by `created_at`: Dec 2 16:04 to Dec 6 20:42 (4.2 days). 92 name a `gx:one-offs/N` run, 17 distinct runs; all 17 found as transcripts |
| Archive ids | the archive renumbers a ticket. The follow-up's own number is `original_address` (so live `1330` and archived `1330` are two different follow-ups). I key on `original_address` |
| Outcome | the `## Resolution` reason of an archived ticket (`promoted`, `fixed`, `duplicate`, `obsolete`, `not-worth-it`), or `draft` if still in `follow-ups`. For `promoted`, the tickets in the note (`promoted to gx:ready-follow-ups/N`) and any ticket whose `original_address` holds the number give status and `actual_cost` |
| Rating | by me, from the ticket's Problem, Evidence and outcome; I did not re-verify claims in code. Criteria below |
| Evidence check | a script finds the cited sessions (8-hex prefixes) under `~/.claude/projects` and tests whether quoted spans of the Evidence section appear verbatim in tool results, in assistant text or tool calls, or nowhere. Sessions found for 85 of 100; 76 had both a session and a quoted span |

Rating criteria for value:

| Rating | Rule |
|---|---|
| R: real bug or gap | names a concrete fault or gap in gx code, a skill or an agent doc, with quoted evidence of a cost (a refusal, a wrong output, a retry, a wait, a wrong number) and a clear fix |
| U: useful idea | a plausible rule, doc or tool change; the evidence shows friction but no failure, or the fix is a judgement call, or it matters mostly at scale |
| N: nit | a flake seen once with no cause, a duplicate of a tracked item, or a fault that costs less than one agent turn |

Rating criteria for detection (Q3):

| Group | Rule |
|---|---|
| S: script alone | the follow-up is a row, a count or a static check that code can compute from check records, run-log, ticket frontmatter or files (flake rows, slow flags, summary numbers against measured numbers, CI step against `gx check` step) |
| J: script plus one model judgement | one event in a transcript or log shows the fault (an error text, a refusal, a timeout, a repeated command, a failed read). A script can list such events as candidates. One model call per candidate decides if it is a gx or skill fault and writes the fix |
| A: agent reads a transcript | no single event is the fault. It needs the order and meaning of many turns, or a comparison of behaviour with skill text or a spec |

## Q1: value of the follow-ups

Rating by outcome (100 follow-ups):

| Rating | Promoted, ticket done | Promoted, ticket open | Closed duplicate | Still draft | Total |
|---|---|---|---|---|---|
| R real bug or gap | 31 | 0 | 2 | 7 | 40 |
| U useful idea | 37 | 6 | 0 | 7 | 50 |
| N nit | 3 | 1 | 2 | 4 | 10 |
| All | 71 | 7 | 4 | 18 | 100 |

By category and by source kind:

| Cut | R | U | N | n |
|---|---|---|---|---|
| category `bug` | 36 | 6 | 8 | 50 |
| category `idea` | 4 | 44 | 2 | 50 |
| source: epic retro | 31 | 34 | 4 | 69 |
| source: map retro (design sessions) | 7 | 16 | 1 | 24 |
| source: flake or check row (by Source text; one more N flake, 1467, falls under epic retro by this rule) | 2 | 0 | 5 | 7 |

Outcome of the 323 older evolve follow-ups (Oct 19 to Dec 2), for the longer view:

| Outcome | Count | Share |
|---|---|---|
| promoted | 254 | 79% |
| fixed (by other work) | 37 | 11% |
| obsolete (a won't-fix) | 18 | 6% |
| duplicate | 11 | 3% |
| still open | 3 | 1% |
| not-worth-it | 0 | 0% |

For comparison, the 989 follow-ups with other sources: 56% promoted, 30% fixed, 6% duplicate, 4% obsolete, 0.3% not-worth-it.

Reading:

- The outcome is weak evidence of value. The triage promotes almost everything it decides (78 of the 82 decided in the sample, 95%). Only 10 of my 100 ratings are N, and 3 of those were still promoted and done.
- "Later fixed" cannot be read for the last 100: the oldest is 5 days old. 71 of 78 promoted tickets are done; 7 were filed on Dec 6 and wait in `ready-follow-ups-3`.
- The R group is mostly `bug` (36 of 40), the U group mostly `idea` (44 of 50). The `category` field is a good predictor of my rating.
- Map retros give fewer R (7 of 24, 29%) than epic retros (31 of 69, 45%). Flake rows give the lowest value: 5 of 7 are N.
- A follow-up that recurs is a signal: 10 of the 100 already have 16 "seen again" entries from later runs.

Limits of the rating: one rater, who is also a Claude model; ticket text only; I did not rerun or code-check any claim. The R/U line is a judgement. Self-rating likely favours well-written tickets.

## Q2: harm

| Measure | Value | Source |
|---|---|---|
| Time from filing to promotion (78 promoted) | median 1.4 h, p90 4.6 h, max 52 h | `created_at` to `cancelled_at` |
| Closed as duplicate | 4 (closed 0.0, 0.2, 1.0 and 8.9 h after filing) | Resolution |
| Drafts still waiting at Dec 7 12:00 | 18, median age 28 h, oldest 96 h | `status: draft` |
| Total follow-up text | 115,381 characters; median 1,069 per follow-up | body length |
| "Seen again" entries on these 100 | 16 on 10 follow-ups | body |
| Promoted tickets from the 78 | 67 distinct tickets; 28 carry more than one follow-up | `original_address`, notes |
| Implement spend of those 67 tickets | $37.82 and 565 agent minutes; $0.48 per promoted follow-up | `actual_cost`, `elapsed_time` |
| Same spend split by my rating (cost shared across a ticket's follow-ups) | R $12.98 (31), U $19.81 (43), N $0.97 (4) | same |
| Evolve cost to find them | 17 matched runs, $77.56, 92 follow-ups: $0.84 each, $2.15 per R | transcripts |
| All 20 evolve runs with 3 or more subagents, Dec 2 to 6 | $104.18 | transcripts |
| Promoted tickets with a later implement ticket blocked on them | 58 of 67 | `blocked_by` |
| Person's reading and triage time | not measurable | no data |

Which kinds do harm:

| Kind | Count in the 100 | What it costs |
|---|---|---|
| Flake follow-ups with no cause, seen once | 5 N (2 closed duplicate, 3 draft) plus 1 N still open in a promoted ticket | one ticket each, no fix path, noise in the follow-ups list |
| Duplicate of a tracked item | 4 (2 flakes, 2 gx faults: a changed-file `gx check` gap, a 30-minute wait) | the evolve dedupe missed an open or archived ticket; closed within 9 h |
| Other nits | 4 N | small; promoted and done at $0.97 of total spend (shared) |
| Drafts waiting | 18 | queue noise, age up to 4 days; 7 of them R (not yet acted on) |
| Chain of promoted tickets | 58 of 67 have a successor | the epics `ready-follow-ups*` run as a chain. A slot in the chain delays later tickets. I could not measure the delay |

Reading:

- The follow-ups themselves cause little measurable harm: 12 of 100 are a nit or a duplicate (10 N, plus 2 R that were closed as duplicates), and acting on a nit costs about $1 in total in this sample.
- The cost that matters is discovery: $0.84 per follow-up against $0.48 to implement it. An evolve run costs about as much as fixing everything it finds.
- Harm that is not measured: person review time, merge load of 67 small tickets in 4 days, and the delay they put on other epics.

## Q3: code-only detection

By detection group (my rating, 100 follow-ups):

| Group | n | R | U | N | Example (follow-up number) |
|---|---|---|---|---|---|
| S script alone | 16 | 5 | 3 | 8 | 1368 `slow` flag counts a rate-limit pause (`paused-rate-limit=5` in the run-log); 1298 summary says ~34K tokens, gx measured 57,809; 1444 CI checks generated web types, `gx check` does not; 1467, 1501, 1502, 1515, 1516 flake rows |
| J script plus one judgement | 47 | 27 | 19 | 1 | 1442 `rg` without a path "did not complete within its 120s timeout"; 1461 guard refusal "A pipe into tail, head or cut hides the exit code and the log path" three times; 1514 `no failure named "TestSchemaSnapshot"` |
| A agent reads a transcript | 37 | 8 | 28 | 1 | 1247 a pre-spec round counted against the 2-round cap; 1253 an interrupted command whose effect shows only in timestamps; 1327 a question printed twice around a research report |

Does the quoted evidence sit in tool results (what a script can see)? Spans are backtick or double-quote spans of 12 or more characters in the Evidence section, matched in the cited sessions' main and subagent transcripts:

| Group | Follow-ups with sessions and spans | Spans | In a tool result | In assistant text or a tool call | Nowhere | Follow-ups with at least one span in a tool result |
|---|---|---|---|---|---|---|
| S | 6 | 17 | 3 | 4 | 10 | 3 |
| J | 37 | 141 | 57 (40%) | 16 | 68 | 26 (70%) |
| A | 33 | 83 | 24 (29%) | 27 | 32 | 17 (52%) |

Reading:

- The check agrees with the rating in direction: J follow-ups quote tool output most (70% have a span in a tool result), A follow-ups least (52%). It does not prove the groups. 40 to 50% of spans match nowhere (paraphrase, derived numbers, references to files that were never printed), so the table gives lower bounds.
- S follow-ups often cite data that is not in the transcripts at all: check run ids and run-log events. A script reads those from `~/.local/share/gx/check` and the run-log, not from transcripts. That is why only 3 of 6 S follow-ups have a span in a tool result.
- Value by group: S is the lowest (5 R of 16; 8 of the 10 nits are S, mostly flake rows). J holds most R (27 of 40). A is mostly ideas (28 U of 37) with 8 R.
- S+J together hold 32 of 40 R (80%), 22 of 50 U (44%) and 9 of 10 N. A script cannot find the 8 R of group A: they need the order of events across turns or a comparison with skill text.

## Q4: cheaper designs

Baseline for every row is the same sample of runs: Dec 2 to 6, 20 evolve runs with 3 or more subagents, mean per run: main $0.97, Sonnet deep-readers $2.40 (6.8 agents, $0.35 each), Opus consultant $1.84, total $5.21 (median $5.69). Token mix per run (K): main read 2,311, write 112, output 29; deep-readers read 3,636, write 625, output 48; consultant read 3,623, write 115, output 27. The deep-readers' cost is mostly cache writes: the digests entering their context ($1.56 of $2.40).

Yield by run size (17 matched runs, from `runyield.py`):

| Run size | Runs | Mean cost | Follow-ups per run | R per run | U per run | N per run | $ per follow-up | $ per R |
|---|---|---|---|---|---|---|---|---|
| 2 to 3 subagents | 3 | $2.13 | 3.0 | 1.7 | 1.3 | 0.0 | $0.71 | $1.28 |
| 7 subagents | 4 | $3.92 | 5.0 | 1.0 | 3.8 | 0.2 | $0.78 | $3.92 |
| 9 subagents | 10 | $5.55 | 6.3 | 2.7 | 2.7 | 0.9 | $0.88 | $2.05 |

Run size is confounded with epic size and flags, so this is not a causal curve. Three Dec 2 to 6 runs have no follow-up in the sample.

Designs, with cost per run and what is lost. "Lost" uses the Q1 and Q3 groups where the design maps onto them; the rest is marked unmeasured.

| # | Design | Cost per run | What is lost |
|---|---|---|---|
| D0 | Today | $5.21 | nothing |
| D1 | Spec as decided (digest-only rule, call caps, lossless cuts plus 30-line cap) | not measured; spec bar median at most $3.50; pre-Nov 26 median $2.35; the digest cut alone is worth about $0.62 | spans: 1.9% of quoted spans (earlier note); the effect of the digest-only rule on findings is unknown (earlier note C13) |
| D2 | Consultant on Sonnet | $5.21 - $0.92 = $4.29 | unmeasured: dedupe and triage quality of the consultant. Evidence it matters is thin: with Opus, 4 of 100 duplicates and 10 N still got through |
| D3 | No consultant (main files from the deep-readers' reports) | $5.21 - $1.84 = $3.37 | unmeasured: the consultant's filter. No data on how many findings it drops |
| D4 | Cap deep-readers at 3 (chosen by flag rank) | 0.97 + 3 x 0.35 + 1.84 = $3.87 ($3.4 if the consultant shrinks in step, not measured) | the other flagged tickets' findings. From the size table: runs with 2 to 3 subagents give 3.0 follow-ups (1.7 R) against 6.3 (2.7 R) at 9 subagents, so about half the follow-ups and 60% of the R, at 40% of the cost. Worst case 2/3 lost |
| D5 | Script finds candidate events, one Sonnet call per candidate packet, main files, no deep-readers, no consultant | main $0.97 + judge $0.28 = about $1.25 (see packet note) | group A: 8 R (20%), 28 U (56%), 1 N. Keeps S+J: R32, U22, N9. The scanner is not built; its precision and recall are unknown |
| D6 | Script only, no model (template follow-ups from flake, slow and check rows) | about $0 model cost | keeps S only: R5 (12%), U3, N8. Loses 35 of 40 R |
| D7 | Run evolve on every 2nd (3rd) epic | $2.60 ($1.74) per epic on average | half (two thirds) of the follow-ups from the skipped epics. Partial recapture: 10 of 100 follow-ups were seen again by a later run within 4 days |
| D8 | Haiku or Sonnet in place of Sonnet and Opus | see Q5 | see Q5 |

Packet note for D5: assumed 20 candidate packets per run, each 4K tokens in and 0.6K out, no cache. Per packet: Haiku 5-5 $0.0007, Sonnet 5-5 $0.014, Opus 5-5 $0.028. For 10 to 40 packets: Haiku $0.007 to $0.03, Sonnet $0.14 to $0.56, Opus $0.28 to $1.10 per run. The packet count and size are assumptions, not measurements; the cost of a noisy scanner (many false candidates) is not in the number.

What the numbers say:

- The cheapest designs that keep most of the R are D5 and D4. D5 keeps 80% of R and 44% of U for about $1.25; D4 keeps about 60% of R for $3.87.
- D6 is the cheapest but it keeps mostly nits.
- D3 and D2 save money by changing the filter, whose value is unmeasured. One cheap measure would settle it: count the consultant's "Not filed" lines in past runs.

## Q5: models

Same token mix as the baseline (Dec 2 to 6, 20 runs), repriced per turn with the `pricing.go` rows (Haiku 5-5: $0.10 input, $0.125 cache write 5m, $0.01 read, $0.50 output per MTok, and the $0.50 / $0.625 / $0.05 / $2.50 long tier above 100K prompt tokens; Sonnet 5-5: 2 / 2.5 / 0.10 / 10; Opus 5-5: 4 / 5 / 0.20 / 20). `claude-haiku-5-5` appears 1,675 times in transcripts of the last 20 days, so the model exists on this machine.

| Combination (main / deep-readers / consultant) | Cost per run, same tokens | Same, Haiku needs 1.5x / 2x / 3x the tokens |
|---|---|---|
| Sonnet / Sonnet / Opus (today) | $5.21 | n/a |
| Sonnet / Sonnet / Sonnet | $4.29 | n/a |
| Sonnet / Haiku / Sonnet (Haiku plus Sonnet) | $2.19 | $2.34 / $2.49 / $2.79 |
| Sonnet / Haiku / Opus (Haiku plus Opus) | $3.11 | $3.26 / $3.41 / $3.71 |
| Haiku / Haiku / Sonnet | $1.37 | not computed |
| Haiku / Haiku / Opus | $2.29 | not computed |
| Haiku / Haiku / Haiku | $0.61 | not computed |
| If "Haiku" means Haiku 4-5 ($1 / $5): Sonnet / Haiku 4-5 / Sonnet | $3.27 | not computed |
| Same with Opus consultant | $4.19 | not computed |

Deep-readers alone: Sonnet $2.40, Haiku 5-5 $0.30, Haiku 4-5 $1.38. Consultant alone: Opus $1.84, Sonnet $0.92, Haiku 5-5 $0.16.

What each loses (judged from the ratings; no model was run):

| Option | What a smaller model must do | Judgement from the groups | Confidence |
|---|---|---|---|
| Haiku deep-readers | read about 100K characters of digest and report the faults with a quote | The 74 follow-ups in groups S and J (R32 U22 N9 plus the S rows) are visible as an error text, a refusal, a timeout or a count in the digest. Finding them is a reading task. The 37 in group A (R8 U28) need order and cross-reading. These are the ones at risk. I expect the largest loss there, but I cannot show it | low |
| Sonnet consultant instead of Opus | dedupe against the follow-ups list, decide what to file, write the bodies | 4 of 100 duplicates passed even with Opus; the 8 R of group A are checked by this step. No measurement of what Opus changes | low |
| Haiku plus Sonnet | both | $2.19; risk is the deep-read step, as above | low |
| Haiku plus Opus | Opus keeps the filter | $3.11. It saves $2.10 against today, $0.92 less than Haiku plus Sonnet | low |

Sample of quoted evidence for the judgement (from the tickets, trimmed):

| Group | Follow-up | What the agent had to notice | Smaller-model risk |
|---|---|---|---|
| J | 1442 | `rg ... --type go -g '!*_test.go'` "did not complete within its 120s timeout" (the whole ticket ran 426s); the retry added `. </dev/null` | low: one error string and its retry |
| J | 1461 | `gx brief web-build 2>&1 \| tail -5` refused in three subagents: "A pipe into tail, head or cut hides the exit code and the log path" | low: repeated refusal text |
| J | 1514 | `gx brief failures <log> TestSchemaSnapshot` answers `no failure named "TestSchemaSnapshot"`; only the package-qualified name works | low |
| A | 1253 | the interrupted `gx tickets add` was reported as refused, but 45e was created at 15:41:57, before 45f at 15:42:12 | medium: needs the timestamps of two events and the claim "refused" |
| A | 1327 | the question went out at 12:54:07, the research reported at 12:57:33, the agent printed the same question again with no user message between | medium: needs the order of events and the skill's missing wait step |
| A | 1247 | a grilling round before the spec writer was recorded as `spec-round-open-questions`; gx-design counts `spec-round-` tickets, so its 2-round cap fired one round early | high: needs a skill rule read against ticket names |
| A | 1379 | the first two spec writers made 42 and 67 tool calls and saved nothing ("I wrote nothing to the worktree and nothing to the tracker") | high: a pattern over three sessions |

Proposed follow-up probe (not run, since it costs usage limit): rebuild the digests of 3 recent epics (13 runs of Dec 3 to 6 had digests on disk on Dec 6; check they still exist, or rebuild with `gx evolve inputs <epic>`), run the deep-read brief with Haiku 5-5 on each flagged ticket, and compare its reports with the Sonnet reports already in the transcripts and with the follow-ups filed. About 20 readers at $0.044 each is about $0.9; the control reports are free. Count: how many of the filed R and U follow-ups the Haiku reports contain (quoted evidence matched). If Haiku finds at least 80% of the J and S R follow-ups, Haiku plus Sonnet is safe for them.

## What is not known

- Whether a smaller model finds the valuable follow-ups. Only a replay settles it (the probe above, about $1).
- How the consultant changes the result. No transcript pair shows the same run with and without it, or with Sonnet.
- The person's time: review, triage and the delay from 58 chained tickets. Nothing in the store records it.
- "Later fixed or won't-fix" for the last 100: they are 0 to 5 days old. The older 323 show 11% fixed by other work and 6% obsolete, but those include a few follow-ups my source rule marks as evolve by mistake.
- Whether a rating of mine matches the person's. One rater, ticket text only, claims not re-checked in code.
- Precision of a candidate scanner (D5). I tested only that the evidence strings sit in tool results for 70% of J follow-ups; I did not build or run a scanner.
- How often the 8 R of group A would be caught later by other means (code review, verify), since their cost shows only in the sessions where they happened.
- Whether Haiku needs more turns than Sonnet on the same digest. The cost table gives 1.5x to 3x as a range, not a measurement.
- Which of the 17 runs' follow-ups came from which deep-reader. Attributing yield to a reader or a flag rank would settle D4; the data on disk would allow it but I did not do it.
- One observation, not filed as a follow-up: archived follow-ups get a new `id`, so `gx:follow-ups/1330` and `gx:follow-ups-archived/1330` name different tickets, although the tracker doc says follow-up numbers are never reused. By design the Resolution keeps `original_address`; it only matters to a reader that matches by id. I did not run `gx-follow-up`.

## Recommended ranking

By expected saving and by what is lost, cheapest risk first:

| Rank | Design | Cost per run | Why |
|---|---|---|---|
| 1 | D1: ship the decided spec (digest-only rule, caps, cuts) | target $2.4 to $3.5 | It removes the measured cause (outside reads, 82% of the extra subagent spend) with no design change; the findings risk is the one the spec already accepts |
| 2 | Haiku deep-readers plus Sonnet consultant, after the $1 probe | $2.19 (up to $2.79) | Largest saving with no new code. The 74 S and J follow-ups are visible as text in the digest. Run the probe first; keep Sonnet deep-readers if Haiku misses more than 20% of the J and S R |
| 3 | D5: script candidates plus one judge call | about $1.25 | Cheapest design that keeps 80% of R and 44% of U. Needs new code and a recall test on past transcripts first (free to run) |
| 4 | D2: consultant on Sonnet | $4.29 | Simple. Do it only together with 1 or 2, because alone it saves too little |
| 5 | D4: cap at 3 deep-readers | $3.87 | Keeps about 60% of R; the choice by flag rank is untested |
| 6 | D7: run on every 2nd epic | $2.60 average | Halves the cost and the findings. Recurrence recaptures part, about 10% |
| Not advised | D6 script only, D3 no consultant, Haiku plus Opus | $0 / $3.37 / $3.11 | D6 keeps 5 of 40 R and mostly nits. D3 removes a filter nobody measured. Haiku plus Opus saves $0.92 less than Haiku plus Sonnet for an unmeasured gain |

Next measurements that cost little: the Haiku probe (about $1); a scanner recall test over the transcripts (no model); the consultant's "Not filed" counts (reading old reports).

## Rated list of the 100

Rating and group are mine. Number is the follow-up's own number (`gx:follow-ups/N`). Order is by filing time.

| # | Follow-up | Value | Detect | Outcome | Title |
|---|---|---|---|---|---|
| 1 | 1247 | R | A | promoted, done | gx-design: a pre-spec open-questions round takes the spec-ro.. |
| 2 | 1248 | U | A | promoted, done | Add a procedure for amending a closed map decision |
| 3 | 1249 | U | A | promoted, done | gx-grilling: a card about running a program should show the.. |
| 4 | 1250 | U | A | promoted, done | A research ticket on getting data from a tool should ask for.. |
| 5 | 1251 | U | A | promoted, done | A research probe denied by the permission classifier should.. |
| 6 | 1252 | R | J | promoted, done | lint-claims reports false misses for branch-added verbs and.. |
| 7 | 1253 | R | A | promoted, done | Context cap stop leaves interrupted commands in an unknown s.. |
| 8 | 1254 | U | J | promoted, done | gx tickets show prints every blocker's deviations and summar.. |
| 9 | 1255 | R | A | duplicate | Changed-file gx check does not test packages that import the.. |
| 10 | 1256 | U | A | promoted, done | Fork rules have no floor for a tiny remainder |
| 11 | 1257 | U | S | promoted, done | .ai/fixture-knobs.md has very long rows and no line length g.. |
| 12 | 1283 | R | A | promoted, done | After a fork-guard stop, an Edit reported as not written may.. |
| 13 | 1284 | U | A | promoted, done | gx-implement's fork step leads with the multi-call way, so a.. |
| 14 | 1285 | R | J | promoted, done | A skills/ Markdown edit does not run the skilltext guards, s.. |
| 15 | 1287 | U | A | promoted, done | gx-grilling has no rule for a question card that asks to spe.. |
| 16 | 1289 | U | J | promoted, done | Design sessions have no guard-bash hook, so agents edit file.. |
| 17 | 1291 | R | J | promoted, done | gx-design subagent prompts build a wrong mocks path with a d.. |
| 18 | 1292 | N | J | promoted, done | gx-design's check for a missing -impl branch shows as a fail.. |
| 19 | 1297 | R | J | promoted, done | gx check files its record under the folder name when the con.. |
| 20 | 1298 | R | S | promoted, done | Iteration summary "Tokens used" is taken at commit and reads.. |
| 21 | 1299 | U | J | promoted, done | Ticket writing names test seams in files or packages with al.. |
| 22 | 1302 | R | J | promoted, done | gx-design and gx-research need the refused report-file write.. |
| 23 | 1327 | R | A | promoted, done | gx-wayfinder asks the closing question before background res.. |
| 24 | 1328 | R | J | promoted, done | Charting a map tries to write an empty "Decisions so far" an.. |
| 25 | 1330 | U | A | draft | gx-verify-epic: say what to do with a bug seen outside the s.. |
| 26 | 1337 | U | A | promoted, done | gx accepts a ticket body that records a mock path which does.. |
| 27 | 1363 | R | J | promoted, done | gx brief playwright shows one error context for different fa.. |
| 28 | 1364 | U | J | draft | Merge flake triage has no stop at the verdict, and sort-fail.. |
| 29 | 1365 | U | A | promoted, done | gx-playwright-tests lacks stop-at-first-failure advice and t.. |
| 30 | 1366 | U | A | promoted, done | The context-cap stop prompt ignores temporary red-run breaks.. |
| 31 | 1367 | R | J | promoted, done | gx brief failures finds no parsed failures in a gx check tes.. |
| 32 | 1368 | R | S | promoted, done | gx evolve inputs flags a ticket slow for time spent in a rat.. |
| 33 | 1369 | R | S | promoted, done | Flaky: webflows.TestJudgeRun_EachDirectiveSavesItsResult fai.. |
| 34 | 1378 | U | A | promoted, done | Reading part of a research file on a research/ branch takes.. |
| 35 | 1379 | U | A | promoted, done | A spec writer that returns questions loses its reading work |
| 36 | 1380 | U | A | draft | A map does not list every entry point or outside failure sta.. |
| 37 | 1381 | U | A | promoted, done | A mock can show text that the third-party program never prints |
| 38 | 1382 | U | A | promoted, done | Probe setup scripts are deleted, so a later probe mines old.. |
| 39 | 1383 | U | A | promoted, done | A research probe can kill the person's own processes with pk.. |
| 40 | 1384 | U | A | promoted, done | Verify parts record story verdicts only at the cap stop |
| 41 | 1385 | U | A | promoted, done | The cap fork has no path for a half-done fix that cannot go.. |
| 42 | 1386 | R | J | promoted, done | A live fixture server defers the context cap while the agent.. |
| 43 | 1387 | R | S | promoted, done | gx evolve inputs flags a ticket slow for time spent waiting.. |
| 44 | 1388 | U | J | promoted, done | gx brief failure output hides subtest errors and cuts lines.. |
| 45 | 1389 | U | J | promoted, done | gx-merge reruns the whole suite after a small test-only fix |
| 46 | 1391 | U | A | promoted, done | gx tickets follow-up search does not show where a promoted f.. |
| 47 | 1392 | R | J | promoted, done | gx-code-review coverage rule has two meanings for <M> and co.. |
| 48 | 1393 | N | A | promoted, done | A code reviewer reran tests the main session had already run |
| 49 | 1394 | R | J | promoted, done | Flaky: webflows.TestClaudeLogin_AgentFailFailsOnlyTheAgentsT.. |
| 50 | 1395 | N | S | duplicate | Flaky Go test: server/sched/launchtest.TestColdStoreWave_Six.. |
| 51 | 1406 | U | S | promoted, done | The agent guard should deny rg -h, which prints help instead.. |
| 52 | 1407 | R | A | promoted, done | .ai/index.md says gx tickets root prints the store path, but.. |
| 53 | 1408 | U | A | promoted, done | gx-research should file a follow-up for a gx tool fault or d.. |
| 54 | 1410 | R | J | promoted, done | The 90K fork note and gx agent context-window read the conte.. |
| 55 | 1411 | U | J | promoted, done | gx tickets show does not print expected_context_window |
| 56 | 1412 | R | J | draft | The finish gate does not say which test-name form it accepts.. |
| 57 | 1414 | U | J | promoted, done | A package that fails with no test name gives no hint and no.. |
| 58 | 1416 | U | J | promoted, done | Failed Playwright runs lose their evidence and server logs |
| 59 | 1417 | U | J | draft | lint-claims reports false misses for runtime state files and.. |
| 60 | 1418 | R | A | promoted, done | gx-code-review's reading rules for reviewers are wrong or mi.. |
| 61 | 1428 | U | S | promoted, done | Spec round tickets have no session link, so evolve cannot re.. |
| 62 | 1430 | R | J | promoted, done | The spec context gate leaves no room for a round and a redra.. |
| 63 | 1431 | U | A | draft | No command sets one claim's status or lists new and changed.. |
| 64 | 1432 | R | J | promoted, done | A Verification group heading cannot name a single story |
| 65 | 1433 | U | A | draft | The context cap prompt reopens the "about 10K left" escape |
| 66 | 1434 | N | S | promoted, done | The context cap guard fires after the iteration already fini.. |
| 67 | 1436 | R | J | draft | A ticket can cite a file an earlier epic deleted, and valida.. |
| 68 | 1437 | R | J | promoted, done | The finish gate rejects the address its own known-flake hint.. |
| 69 | 1438 | R | J | promoted, done | Follow-up search does not read test-health, so tracked flakes.. |
| 70 | 1439 | U | J | promoted, done | gx brief vitest and go-test print DOM dumps, huge struct dum.. |
| 71 | 1440 | R | J | promoted, done | gx brief self-rebuild fails on a missing go-build cache entry |
| 72 | 1441 | N | S | draft | A partial gx check followed by a full one reruns lint and gu.. |
| 73 | 1442 | R | J | promoted, done | rg without a path reads stdin and hangs a reviewer for 120s |
| 74 | 1443 | R | A | promoted, done | The code-review orchestrator reads reviewer reports and garb.. |
| 75 | 1444 | R | S | promoted, done | gx check does not catch stale generated web types, so they r.. |
| 76 | 1445 | U | A | promoted, done | gx-tdd does not say what counts as a red run |
| 77 | 1446 | U | A | promoted, done | Document the WriteEpicFiles repo-drop trap in .ai/server-tes.. |
| 78 | 1461 | U | J | promoted, done | Mock-check subagent docs lack the rule never to pipe gx brief |
| 79 | 1463 | U | A | promoted, done | Mock part and state names are never checked against the mock.. |
| 80 | 1464 | U | A | promoted, done | Red-first: no passes for tickets that have approved test seams |
| 81 | 1465 | R | J | promoted, done | gx-code-review tells agents to copy file:line call chains an.. |
| 82 | 1466 | U | A | promoted, done | servertest does not say that web sign-in is lost after Harne.. |
| 83 | 1467 | N | S | promoted, open | TestTUIClaude_UnknownSkillKnobDrawsTheErrorAndWritesNoUserRe.. |
| 84 | 1481 | U | J | promoted, open | E2e guard and lint rules show up only at the final gx check |
| 85 | 1482 | U | J | promoted, open | Fixture docs have no "add a scenario" recipe and no fixture.. |
| 86 | 1483 | U | J | promoted, open | gx brief playwright and failures cut the Received diff and p.. |
| 87 | 1484 | R | J | duplicate | Verify agent waited 30 minutes on a load threshold it made up |
| 88 | 1485 | U | J | promoted, open | Slower-check rows in gx evolve inputs ignore the load the ru.. |
| 89 | 1496 | R | J | draft | Size-guard failure text tells the agent to trim tests on a s.. |
| 90 | 1497 | U | J | promoted, open | gx check skips tests on a known red guard and the skip line.. |
| 91 | 1498 | R | J | draft | Tickets were written to edit archived epics, which are read-.. |
| 92 | 1499 | U | J | promoted, open | gx brief --repeat hides elapsed times and gx brief sort-fail.. |
| 93 | 1500 | U | J | draft | The repeat-run rule asks for 20 runs whatever one run costs |
| 94 | 1501 | N | S | duplicate | Flake: testutil/gxfixture.TestDeadRunEmptyReopens (server so.. |
| 95 | 1502 | N | S | draft | Flake: DesignPage.test.tsx "the header shows Milestone N of.. |
| 96 | 1512 | R | J | draft | FIXTURE.md wait loop hangs 400s when the fixture process exits |
| 97 | 1513 | R | J | draft | gx brief playwright --repeat refusal does not name --repeat-.. |
| 98 | 1514 | R | J | draft | gx brief failures needs the package-qualified test name, but.. |
| 99 | 1515 | N | S | draft | Flake: TestTakeOver_AStoreWriteClearsWhatTheJudgeLeft/closed.. |
| 100 | 1516 | N | S | draft | Flake: TestAutoAdvance_RunEndSendsContinueAfterTheCountdown/.. |

## Probe commands

All scripts read only local files. They call no model and no gx command that writes. The numbers in this file come from these scripts. Write each script to `$SCRATCH` with a file write (not a heredoc), then run the commands in order. `python3 -I` ignores the script directory, so `agg.py` and `runyield.py` add their own directory to `sys.path` where they import.

```sh
SCRATCH=/path/to/your/scratchpad     # replace with your own scratch dir
mkdir -p "$SCRATCH"
# write the scripts below into $SCRATCH, then:
cd "$SCRATCH"
python3 -I fu_list.py fu.json                           # all follow-ups, evolve-marked ones flagged
python3 -I fu_stats.py fu.json                          # evolve counts by status, date range of the last 100
python3 -I fu_outcome.py fu.json 100 out100.json        # promoted tickets, cost and status for the last 100
python3 -I fu_dump.py out100.json 0 34                  # Problem and Evidence text, for rating (then 34 68, 68 100)
python3 -I span_check.py out100.json spans.json         # are quoted spans in tool results of the cited sessions
python3 -I runs.py 2026-11-26 runs.json                 # cost and token mix of every evolve run since Nov 26
python3 -I agg.py out100.json spans.json runs.json fu.json   # tables for Q1 to Q3 and per-run split (writes rows.json)
python3 -I runyield.py rows.json runs.json              # yield by run size
python3 -I models.py runs.json 2026-12-02               # token mix and repriced cost per role
python3 -I older.py fu.json                             # outcomes of the older evolve follow-ups
fd -e jsonl --changed-within 20d -0 "$HOME/.claude/projects" | xargs -0 rg -o --no-filename --no-messages '"model":"claude-haiku[-0-9a-z]*"' | sort | uniq -c   # Haiku model names in use
```

The only gx command used is `gx tickets root` and the reads of `gx tickets show` and `gx tickets show <epic>` for the ticket text. Scripts read the ticket store files directly (`TICKETS` defaults to `~/.local/share/gx/tickets`).

### fu_list.py

```python
#!/usr/bin/env python3
"""List every follow-up in the ticket store (follow-ups and follow-ups-archived, all projects),
mark the ones whose Source says gx-evolve, print JSON. Usage: fu_list.py OUT.json"""
import os, re, sys, json, glob

ROOT = os.environ.get("TICKETS", os.path.expanduser("~/.local/share/gx/tickets"))


def parse(path):
    txt = open(path, errors="replace").read()
    m = re.match(r"^---\n(.*?)\n---\n(.*)$", txt, re.S)
    if not m:
        return None
    fm, body = m.groups()
    meta = {}
    for line in fm.split("\n"):
        mm = re.match(r"^([a-z_]+):\s*(.*)$", line)
        if mm:
            meta[mm.group(1)] = mm.group(2).strip().strip('"')
    secs = {}
    cur = None
    for line in body.split("\n"):
        h = re.match(r"^## (.+)$", line)
        if h:
            cur = h.group(1).strip()
            secs[cur] = []
        elif cur:
            secs[cur].append(line)
    secs = {k: "\n".join(v).strip() for k, v in secs.items()}
    title = (re.search(r"^# (.+)$", body, re.M) or [None, ""])[1] if re.search(r"^# (.+)$", body, re.M) else ""
    return meta, secs, title, body


out = []
for p in glob.glob(ROOT + "/*/follow-ups*/issues/*.md"):
    proj = p[len(ROOT) + 1:].split("/")[0]
    epic = p.split("/")[-3]
    r = parse(p)
    if not r:
        continue
    meta, secs, title, body = r
    src = secs.get("Source", "")
    res = secs.get("Resolution", "")
    reason = (re.search(r"reason:\s*(\S+)", res) or [None, ""])[1] if res else ""
    note = (re.search(r"note:\s*(.*)", res) or [None, ""])[1] if res else ""
    evolve = bool(re.search(r"gx-evolve|evolve retro|retro of", src, re.I))
    out.append(dict(path=p, project=proj, epic=epic, id=meta.get("id"), status=meta.get("status"),
                    category=meta.get("category"), created=meta.get("created_at"),
                    cancelled=meta.get("cancelled_at"), original=meta.get("original_address"),
                    title=title, source=src[:400], evolve=evolve, reason=reason, note=note,
                    seen_again=len(re.findall(r"Seen again", body)), body_len=len(body)))
out.sort(key=lambda d: d["created"] or "")
json.dump(out, open(sys.argv[1], "w"))
ev = [d for d in out if d["evolve"]]
print("all", len(out), "evolve", len(ev))
```

### fu_stats.py

```python
import json, collections, sys
d = json.load(open(sys.argv[1]))
ev = [x for x in d if x["evolve"]]
print("projects", collections.Counter(x["project"] for x in d))
print("evolve by status/reason", collections.Counter((x["epic"], x["status"], x["reason"]) for x in ev))
print("all by status/reason", collections.Counter((x["epic"], x["status"], x["reason"]) for x in d).most_common(30))
print("no created", sum(1 for x in d if not x["created"]))
last = ev[-100:]
print("last100 range", last[0]["created"], last[-1]["created"])
print("last100 status", collections.Counter((x["epic"], x["status"], x["reason"]) for x in last))
print("last100 cat", collections.Counter(x["category"] for x in last))
print("seen again last100", sum(x["seen_again"] > 0 for x in last))
```

### fu_outcome.py

```python
#!/usr/bin/env python3
"""For the last N evolve follow-ups (fu.json), find the tickets they were promoted into (original_address or
'### From gx:follow-ups/N' headings) in live and archived epics, and print status, cost and time.
Usage: fu_outcome.py fu.json N OUT.json"""
import os, re, sys, json, glob

ROOT = os.environ.get("TICKETS", os.path.expanduser("~/.local/share/gx/tickets"))
fu = json.load(open(sys.argv[1]))
N = int(sys.argv[2])
ev = [x for x in fu if x["evolve"]][-N:]

tickets = {}  # address-number -> list of ticket dicts
byaddr = {}
allmeta = []
pats = glob.glob(ROOT + "/gx/*/issues/*.md") + glob.glob(ROOT + "/gx/.archive/*/issues/*.md")
for p in pats:
    if "/follow-ups" in p:
        continue
    txt = open(p, errors="replace").read(60000)
    m = re.match(r"^---\n(.*?)\n---\n(.*)$", txt, re.S)
    if not m:
        continue
    fm, body = m.groups()
    meta = {}
    for k in ("status", "type", "actual_cost", "elapsed_time", "done_at", "created_at", "actual_context_window"):
        mm = re.search(r"^%s:\s*(\S+)" % k, fm, re.M)
        if mm:
            meta[k] = mm.group(1).strip('"')
    meta["blocked_by"] = len(re.findall(r"^    - ", (re.search(r"^blocked_by:\n((?:    - .*\n)+)", fm, re.M) or [None, ""])[1], re.M)) if "blocked_by:" in fm else 0
    bb = re.search(r"^blocked_by:\n((?:    - .*\n)+)", fm + "\n", re.M)
    meta["blocked_by_ids"] = re.findall(r'"?([0-9]+[a-z0-9]*)"?', bb.group(1)) if bb else []
    meta["epic"] = p.split("/")[-3]
    meta["id"] = os.path.basename(p).split("-")[0]
    meta["archived"] = "/.archive/" in p
    addrs = set(re.findall(r"gx:follow-ups/(\d+)", fm))
    addrs |= set(re.findall(r"^### From gx:follow-ups/(\d+)", body, re.M))
    # a ticket that lists many follow-ups: count them for cost sharing
    meta["n_from"] = len(addrs)
    for a in addrs:
        tickets.setdefault(a, []).append(meta)
    byaddr[(meta["epic"], meta["id"])] = meta
    allmeta.append(meta)

out = []
for x in ev:
    orig = x.get("original") or ""
    mo = re.search(r"follow-ups/(\d+)", orig)
    num = mo.group(1) if mo else x["id"].lstrip("0")
    x["id"] = num
    ts = list(tickets.get(num, []))
    for e, i in re.findall(r"gx:([\w-]+)/(\d+[a-z0-9]*)", x["note"] or ""):
        m2 = byaddr.get((e, i))
        if m2 is not None and m2 not in ts:
            ts.append(m2)
    for t in ts:
        t["dependants"] = sum(1 for o2 in allmeta if o2["epic"] == t["epic"] and t["id"] in o2["blocked_by_ids"])
        t["impl_dependants"] = sum(1 for o2 in allmeta if o2["epic"] == t["epic"] and t["id"] in o2["blocked_by_ids"]
                                   and o2.get("type") == "implement")
    out.append(dict(id=x["id"], created=x["created"], category=x["category"], status=x["status"], reason=x["reason"],
                    cancelled=x["cancelled"], title=x["title"], note=x["note"], seen_again=x["seen_again"],
                    tickets=ts, path=x["path"]))
json.dump(out, open(sys.argv[3], "w"))
import collections
c = collections.Counter()
for o in out:
    if o["reason"] == "promoted":
        sts = tuple(sorted(set((t["status"]) for t in o["tickets"]))) or ("no-ticket-found",)
        c[sts] += 1
print("promoted outcome", c)
```

### fu_dump.py

```python
import json, re, sys
d = json.load(open(sys.argv[1]))
a, b = int(sys.argv[2]), int(sys.argv[3])
for o in d[a:b]:
    txt = open(o["path"], errors="replace").read()
    secs = {}
    cur = None
    for line in txt.split("\n"):
        h = re.match(r"^## (.+)$", line)
        if h:
            cur = h.group(1).strip(); secs[cur] = []
        elif cur:
            secs[cur].append(line)
    secs = {k: " ".join(v).strip() for k, v in secs.items()}
    tk = ",".join("%s/%s:%s:%s:$%.2f" % (t["epic"], t["id"], t.get("type", "?"), t["status"], float(t.get("actual_cost", 0) or 0)) for t in o["tickets"])
    print("## %s %s %s %s | %s" % (o["id"], o["category"], o["reason"] or o["status"], tk, o["title"][:110]))
    print("P:", secs.get("Problem", "")[:330])
    print("E:", secs.get("Evidence", "")[:200])
    if o["reason"] in ("duplicate", "obsolete", "fixed"):
        print("N:", o["note"][:200])
```

### ratings.py

The hand ratings, in created order. Each cell is `value detect`. The table above lists the same ratings with titles.

```python
# Hand ratings of the last 100 evolve follow-ups, in created order (index 0 = oldest of the 100).
# value: R real bug or gap, U useful idea, N nit.
# detect: S script alone, J script + one model judgement, A agent reads a transcript.
R100 = """
R A|U A|U A|U A|U A|R J|R A|U J|R A|U A
U S|R A|U A|R J|U A|U J|R J|N J|R J|R S
U J|R J|R A|R J|U A|U A|R J|U J|U A|U A
R J|R S|R S|U A|U A|U A|U A|U A|U A|U A
U A|R J|R S|U J|U J|U A|R J|N A|R J|N S
U S|R A|U A|R J|U J|R J|U J|U J|U J|R A
U S|R J|U A|R J|U A|N S|R J|R J|R J|U J
R J|N S|R J|R A|R S|U A|U A|U J|U A|U A
R J|U A|N S|U J|U J|U J|R J|U J|R J|U J
R J|U J|U J|N S|N S|R J|R J|R J|N S|N S
"""
DUP = {8, 86, 49, 93}  # closed duplicate
_cells = [c for line in R100.strip().split("\n") for c in line.split("|")]
RATINGS = [tuple(c.split()) for c in _cells]
assert len(RATINGS) == 100, len(RATINGS)
```

### span_check.py

```python
#!/usr/bin/env python3
"""For each of the 100 follow-ups: find the cited sessions (8-hex prefixes) under ~/.claude/projects, and test
whether the quoted spans of the Evidence section appear verbatim in tool results (what a script can see),
in assistant text or tool calls, or nowhere. Usage: span_check.py out100.json OUT.json"""
import os, re, sys, json, glob

PROJ = os.environ.get("PROJ", os.path.expanduser("~/.claude/projects"))
d = json.load(open(sys.argv[1]))


def norm(s):
    return re.sub(r"\s+", " ", s)


def texts(path):
    tr, other = [], []
    for line in open(path, errors="replace"):
        try:
            o = json.loads(line)
        except Exception:
            continue
        m = o.get("message") or {}
        c = m.get("content")
        if isinstance(c, str):
            other.append(c)
            continue
        if not isinstance(c, list):
            continue
        for b in c:
            if not isinstance(b, dict):
                continue
            t = b.get("type")
            if t == "tool_result":
                cc = b.get("content")
                if isinstance(cc, list):
                    cc = " ".join(x.get("text", "") for x in cc if isinstance(x, dict))
                tr.append(cc or "")
            elif t == "text":
                other.append(b.get("text", ""))
            elif t == "tool_use":
                other.append(json.dumps(b.get("input", {})))
    return norm(" ".join(tr)), norm(" ".join(other))


idx = {}
for p in glob.glob(PROJ + "/*/*.jsonl"):
    idx.setdefault(os.path.basename(p)[:8], []).append(p)

res = []
for o in d:
    txt = open(o["path"], errors="replace").read()
    secs = {}
    cur = None
    for line in txt.split("\n"):
        h = re.match(r"^## (.+)$", line)
        if h:
            cur = h.group(1).strip(); secs[cur] = []
        elif cur:
            secs[cur].append(line)
    ev = "\n".join(secs.get("Evidence", []))
    src = "\n".join(secs.get("Source", []))
    ids = sorted(set(re.findall(r"\b[0-9a-f]{8}\b", src + "\n" + ev)))
    files = []
    for i in ids:
        for p in idx.get(i, []):
            files.append(p)
            files += glob.glob(p[:-6] + "/subagents/*.jsonl")
    spans = []
    for m in re.finditer(r"`([^`\n]{12,200})`|\"([^\"\n]{12,200})\"", ev):
        s = norm(m.group(1) or m.group(2))
        if re.fullmatch(r"[\w./-]+", s) and "/" in s and " " not in s and ":" not in s:
            continue  # a bare path is not a quote of output
        spans.append(s)
    spans = list(dict.fromkeys(spans))
    in_tr = in_other = 0
    if files and spans:
        T, O = "", ""
        for f in files:
            a, b = texts(f)
            T += " " + a
            O += " " + b
        for s in spans:
            if s in T:
                in_tr += 1
            elif s in O:
                in_other += 1
    res.append(dict(id=o["id"], sessions_cited=len(ids), files=len(files), spans=len(spans),
                    in_toolresult=in_tr, in_other=in_other, missing=len(spans) - in_tr - in_other if files else None))
json.dump(res, open(sys.argv[2], "w"))
print("followups with a session file:", sum(1 for r in res if r["files"]), "of", len(res))
print("with spans and files:", sum(1 for r in res if r["files"] and r["spans"]))
```

### runs.py

```python
#!/usr/bin/env python3
"""Every /gx-evolve main session under ~/.claude/projects since a date: cost and token mix per role
(main, Sonnet deep-readers, Opus consultant), deduplicated by (message id, request id), priced with the
ralphloop/metrics/pricing.go table (copied below). Usage: runs.py SINCE(YYYY-MM-DD) OUT.json"""
import json, os, re, sys, glob, collections

PRICES = {
    ("opus", "5-5"): (4, 5, 8, 0.20, 20), ("opus", "5"): (5, 6.25, 10, 0.5, 25),
    ("sonnet", "5-5"): (2, 2.5, 4, 0.10, 10), ("sonnet", "5"): (2, 2.5, 4, 0.20, 10),
    ("haiku", "5-5"): (0.10, 0.125, 0.20, 0.01, 0.5), ("haiku", "4-5"): (1, 1.25, 2, 0.10, 5),
    ("fable", "5-1"): (10, 12.5, 20, 0.25, 50),
}
HAIKU_LONG = (0.5, 0.625, 1, 0.05, 2.5)
ALT = {"haiku55": ("haiku", "5-5"), "haiku45": ("haiku", "4-5"), "sonnet55": ("sonnet", "5-5"), "opus55": ("opus", "5-5")}
PAT = re.compile(r"(fable|mythos|opus|sonnet|haiku)((?:-\d+)*)")


def row(model):
    m = PAT.search((model or "").lower())
    tier = m.group(1) if m else "sonnet"
    ver = "-".join(p for p in (m.group(2).split("-") if m else []) if p and len(p) < 8)
    if (tier, ver) in PRICES:
        return tier, ver
    for (t, v) in PRICES:
        if t == tier:
            return t, v
    return "sonnet", "5-5"


def cost_of(tier, ver, inp, w5, w1, cr, out, occupancy):
    p = PRICES[(tier, ver)]
    if tier == "haiku" and ver == "5-5" and occupancy > 100000:
        p = HAIKU_LONG
    return (inp * p[0] + w5 * p[1] + w1 * p[2] + cr * p[3] + out * p[4]) / 1e6


def agent(path):
    seen = {}
    ncalls = 0
    for line in open(path, errors="replace"):
        try:
            d = json.loads(line)
        except Exception:
            continue
        if d.get("type") != "assistant":
            continue
        m = d.get("message", {})
        u = m.get("usage")
        if u and m.get("id"):
            seen[(m["id"], d.get("requestId"))] = (m.get("model"), u)
        c = m.get("content")
        if isinstance(c, list):
            ncalls += sum(1 for b in c if isinstance(b, dict) and b.get("type") == "tool_use")
    tok = dict(inp=0, w5=0, w1=0, cr=0, out=0, turns=0)
    cost = 0.0
    alt = {k: 0.0 for k in ALT}
    model = None
    for mo, u in seen.values():
        tier, ver = row(mo)
        model = mo or model
        inp = u.get("input_tokens", 0) or 0
        cr = u.get("cache_read_input_tokens", 0) or 0
        cc = u.get("cache_creation_input_tokens", 0) or 0
        w1 = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0) or 0
        out = u.get("output_tokens", 0) or 0
        cost += cost_of(tier, ver, inp, cc - w1, w1, cr, out, inp + cr + cc)
        for name, (t2, v2) in ALT.items():
            alt[name] += cost_of(t2, v2, inp, cc - w1, w1, cr, out, inp + cr + cc)
        tok["inp"] += inp; tok["w5"] += cc - w1; tok["w1"] += w1; tok["cr"] += cr; tok["out"] += out; tok["turns"] += 1
    return dict(path=path, model=model, cost=cost, alt=alt, tok=tok, calls=ncalls)


since = sys.argv[1]
root = os.path.expanduser("~/.claude/projects")
runs = []
for p in glob.glob(root + "/*/*.jsonl"):
    first_ts, first_user = None, None
    n = 0
    for line in open(p, errors="replace"):
        n += 1
        if n > 40:
            break
        try:
            d = json.loads(line)
        except Exception:
            continue
        if first_ts is None and d.get("timestamp"):
            first_ts = d["timestamp"]
        if first_user is None and d.get("type") == "user":
            c = (d.get("message") or {}).get("content")
            if isinstance(c, list):
                c = " ".join(x.get("text", "") for x in c if isinstance(x, dict))
            first_user = (c or "")[:400]
    if not first_ts or first_ts[:10] < since:
        continue
    if first_user and ("gx-evolve" in first_user or "Retro of epic" in first_user):
        runs.append((first_ts, p))
runs.sort()
out = []
for ts, p in runs:
    main = agent(p)
    subs = [agent(s) for s in sorted(glob.glob(p[:-6] + "/subagents/*.jsonl"))]
    out.append(dict(start=ts, dir=os.path.basename(os.path.dirname(p)), main=main, subs=subs))
json.dump(out, open(sys.argv[2], "w"))
print(len(out), "runs")
```

### agg.py

```python
#!/usr/bin/env python3
"""Tables for questions 1 to 3 and the per-run cost split. Usage: agg.py out100.json spans.json runs.json fu.json"""
import json, re, sys, statistics as st, collections, datetime
sys.path.insert(0, __import__("os").path.dirname(__import__("os").path.abspath(__file__)))
from ratings import RATINGS, DUP

fu = json.load(open(sys.argv[1]))
spans = json.load(open(sys.argv[2]))
runs = json.load(open(sys.argv[3]))
assert len(fu) == 100
_all = {x["path"]: x for x in json.load(open(sys.argv[4]))}
for o in fu:
    o["source"] = _all[o["path"]]["source"]
    o["body_len"] = _all[o["path"]]["body_len"]
    o["seen_again"] = _all[o["path"]]["seen_again"]


def ts(s):
    return datetime.datetime.fromisoformat(s.replace("Z", "+00:00"))


rows = []
for i, (o, (v, dct)) in enumerate(zip(fu, RATINGS)):
    out = "promoted" if o["reason"] == "promoted" else (o["reason"] or "draft")
    tk = o["tickets"]
    done = tk and all(t["status"] == "done" for t in tk)
    outc = {"promoted": "promoted, ticket done" if done else "promoted, ticket open"}.get(out, out)
    rows.append(dict(i=i, o=o, v=v, d=dct, outc=outc, dup=i in DUP, sp=spans[i]))

print("== Q1: rating x outcome")
tab = collections.Counter((r["v"], r["outc"]) for r in rows)
outs = ["promoted, ticket done", "promoted, ticket open", "duplicate", "draft"]
for v in "RUN":
    print(v, [tab[(v, x)] for x in outs], sum(tab[(v, x)] for x in outs))
print("total", [sum(tab[(v, x)] for v in "RUN") for x in outs])
print("category x rating", collections.Counter((r["o"]["category"], r["v"]) for r in rows))

print("== kind of source")
def kind(r):
    s = r["o"]["source"]
    t = r["o"]["title"]
    if re.search(r"flake row|check rows", s) or t.startswith("Flak"):
        return "flake row"
    if re.search(r"retro of map|retro \(gx:one-offs/\d+\) of map|Design session", s, re.I):
        return "map retro"
    return "epic retro"
kc = collections.defaultdict(collections.Counter)
for r in rows:
    k = kind(r)
    r["kind"] = k
    kc[k][r["v"]] += 1
    kc[k]["n"] += 1
print({k: dict(v) for k, v in kc.items()})

print("== Q2 harm")
prom = [r for r in rows if r["o"]["reason"] == "promoted"]
lat = []
for r in prom:
    if r["o"]["cancelled"]:
        lat.append((ts(r["o"]["cancelled"]) - ts(r["o"]["created"])).total_seconds() / 3600)
print("promoted n", len(prom), "hours filed->promoted: median %.1f p90 %.1f max %.1f" % (st.median(lat), sorted(lat)[int(len(lat) * .9)], max(lat)))
dl = []
now = datetime.datetime(2026, 12, 7, 12, 0, tzinfo=datetime.timezone.utc)
for r in rows:
    if r["o"]["reason"] == "duplicate" and r["o"]["cancelled"]:
        dl.append((ts(r["o"]["cancelled"]) - ts(r["o"]["created"])).total_seconds() / 3600)
print("duplicate closed after hours", ["%.1f" % x for x in dl])
age = [(now - ts(r["o"]["created"])).total_seconds() / 3600 for r in rows if r["outc"] == "draft"]
print("draft waiting n", len(age), "age hours median %.1f max %.1f" % (st.median(age), max(age)))
# cost of acting: tickets promoted from these follow-ups, cost shared by number of follow-ups each ticket carries
seen = {}
for r in prom:
    for t in r["o"]["tickets"]:
        seen[(t["epic"], t["id"])] = t
tot = sum(float(t.get("actual_cost", 0) or 0) for t in seen.values())
el = sum(float(t.get("elapsed_time", 0) or 0) for t in seen.values())
print("distinct promoted tickets", len(seen), "cost $%.2f elapsed min %.0f" % (tot, el / 60))
byv = collections.defaultdict(float)
byn = collections.Counter()
for r in prom:
    for t in r["o"]["tickets"]:
        share = float(t.get("actual_cost", 0) or 0) / max(1, t["n_from"])
        byv[r["v"]] += share
    byn[r["v"]] += 1
print("shared cost by rating", {k: round(v, 2) for k, v in byv.items()}, dict(byn))
print("promoted tickets that blocked others (dependants>0):", sum(1 for t in seen.values() if t.get("dependants", 0) > 0),
      "with blocked_by:", sum(1 for t in seen.values() if t.get("blocked_by_ids")))
print("promoted tickets with implement dependants:", sum(1 for t in seen.values() if t.get("impl_dependants", 0) > 0))
print("tickets carrying >1 follow-up:", sum(1 for t in seen.values() if t["n_from"] > 1))
print("body chars total", sum(r["o"]["body_len"] for r in rows), "median", st.median(r["o"]["body_len"] for r in rows))
print("seen-again entries on the 100:", sum(r["o"]["seen_again"] for r in rows), "follow-ups with >=1:", sum(1 for r in rows if r["o"]["seen_again"]))

print("== Q3 detection groups")
dd = collections.defaultdict(collections.Counter)
for r in rows:
    dd[r["d"]][r["v"]] += 1
    dd[r["d"]]["n"] += 1
print({k: dict(v) for k, v in dd.items()})
for g in "SJA":
    sel = [r for r in rows if r["d"] == g and r["sp"]["files"] and r["sp"]["spans"]]
    sp = sum(r["sp"]["spans"] for r in sel)
    tr = sum(r["sp"]["in_toolresult"] for r in sel)
    ot = sum(r["sp"]["in_other"] for r in sel)
    print(g, "followups with files+spans", len(sel), "spans", sp, "in tool result", tr, "in assistant/tool call", ot, "nowhere", sp - tr - ot)
    # per follow-up: any span in a tool result
    print("   followups with >=1 span in tool result:", sum(1 for r in sel if r["sp"]["in_toolresult"] > 0))
print("sessions found:", sum(1 for r in rows if r["sp"]["files"]), "of 100")

print("== runs")
def role(a):
    return "opus" if "opus" in (a["model"] or "") else "sonnet"
big = [r for r in runs if len(r["subs"]) >= 3]
def cat(rr):
    m = rr["main"]["cost"]
    s = sum(a["cost"] for a in rr["subs"] if role(a) == "sonnet")
    o = sum(a["cost"] for a in rr["subs"] if role(a) == "opus")
    return m, s, o
for label, sel in (("since Nov 26", big), ("Dec 2-6", [r for r in big if r["start"] >= "2026-12-02"])):
    c = [cat(r) for r in sel]
    tot = [sum(x) for x in c]
    print(label, "n", len(sel), "median total %.2f mean %.2f | main mean %.2f sonnet mean %.2f opus mean %.2f" % (
        st.median(tot), st.mean(tot), st.mean(x[0] for x in c), st.mean(x[1] for x in c), st.mean(x[2] for x in c)),
        "| medians main %.2f sonnet %.2f opus %.2f" % (st.median(x[0] for x in c), st.median(x[1] for x in c), st.median(x[2] for x in c)))
    ns = [sum(1 for a in r["subs"] if role(a) == "sonnet") for r in sel]
    no = [sum(1 for a in r["subs"] if role(a) == "opus") for r in sel]
    print("   sonnet agents/run mean %.1f opus agents/run mean %.2f" % (st.mean(ns), st.mean(no)))
# join follow-ups to runs by one-offs number
perrun = collections.defaultdict(list)
for r in rows:
    m = re.search(r"gx:one-offs/(\d+)", r["o"]["source"])
    r["oo"] = m.group(1) if m else None
    if m:
        perrun[m.group(1)].append(r)
print("follow-ups with a one-offs number:", sum(1 for r in rows if r["oo"]), "runs:", len(perrun))
runmap = {}
for rr in runs:
    m = re.search(r"item-(\d+)$", rr["dir"])
    if m:
        runmap.setdefault(m.group(1), []).append(rr)
print("matched runs:", sum(1 for k in perrun if k in runmap))
res = []
for k, lst in perrun.items():
    if k in runmap:
        rr = max(runmap[k], key=lambda x: x["main"]["cost"] + sum(a["cost"] for a in x["subs"]))
        c = sum(cat(rr))
        res.append((k, c, len(lst), collections.Counter(x["v"] for x in lst), rr["start"][:10], len(rr["subs"])))
for x in sorted(res, key=lambda x: x[4]):
    print(x)
tc = sum(x[1] for x in res); tf = sum(x[2] for x in res)
print("matched runs cost $%.2f follow-ups %d -> $%.2f per filed follow-up; per R %.2f" % (tc, tf, tc / tf, tc / max(1, sum(x[3]["R"] for x in res))))
json.dump(dict(rows=[dict(i=r["i"], id=r["o"]["id"], v=r["v"], d=r["d"], outc=r["outc"], kind=r["kind"], oo=r["oo"], title=r["o"]["title"]) for r in rows]), open("rows.json", "w"))
```

### runyield.py

```python
#!/usr/bin/env python3
"""Cost and follow-up yield per evolve run, by run size. Usage: runyield.py rows.json runs.json"""
import json, re, sys, collections, statistics as st

rows = json.load(open(sys.argv[1]))["rows"]
runs = json.load(open(sys.argv[2]))
by = collections.defaultdict(list)
for r in rows:
    if r["oo"]:
        by[r["oo"]].append(r)
rm = {}
for rr in runs:
    m = re.search(r"item-(\d+)$", rr["dir"])
    if m:
        rm.setdefault(m.group(1), []).append(rr)
allruns = [r for r in runs if r["start"] >= "2026-12-02" and len(r["subs"]) >= 3]
tot_all = sum(r["main"]["cost"] + sum(a["cost"] for a in r["subs"]) for r in allruns)
print("Dec 2-6 runs with 3+ subagents:", len(allruns), "total $%.2f" % tot_all)
buckets = collections.defaultdict(lambda: dict(runs=0, cost=0.0, fu=0, R=0, U=0, N=0, sub=0))
for k, lst in by.items():
    if k not in rm:
        continue
    rr = max(rm[k], key=lambda x: x["main"]["cost"] + sum(a["cost"] for a in x["subs"]))
    c = rr["main"]["cost"] + sum(a["cost"] for a in rr["subs"])
    n = len(rr["subs"])
    b = "2-3 subagents" if n <= 3 else ("7 subagents" if n <= 7 else "9 subagents")
    d = buckets[b]
    d["runs"] += 1; d["cost"] += c; d["fu"] += len(lst); d["sub"] += n
    for x in lst:
        d[x["v"]] += 1
for b, d in sorted(buckets.items()):
    print(b, "runs", d["runs"], "mean cost $%.2f" % (d["cost"] / d["runs"]), "follow-ups/run %.1f" % (d["fu"] / d["runs"]),
          "R/run %.1f U/run %.1f N/run %.1f" % (d["R"] / d["runs"], d["U"] / d["runs"], d["N"] / d["runs"]),
          "$ per follow-up %.2f $ per R %.2f" % (d["cost"] / d["fu"], d["cost"] / max(1, d["R"])))
print("runs in Dec 2-6 with no follow-up in the 100:", len(allruns) - sum(d["runs"] for d in buckets.values()))
```

### models.py

```python
#!/usr/bin/env python3
"""Token mix and repriced cost per role. Usage: models.py runs.json SINCE"""
import json, sys, statistics as st

runs = json.load(open(sys.argv[1]))
since = sys.argv[2]
sel = [r for r in runs if r["start"][:10] >= since and len(r["subs"]) >= 3]


def role(a):
    return "opus" if "opus" in (a["model"] or "") else "sonnet"


print("runs", len(sel), "since", since)
tot = {"main": {}, "sonnet": {}, "opus": {}}
alt = {"main": {}, "sonnet": {}, "opus": {}}
cost = {"main": 0, "sonnet": 0, "opus": 0}
calls = {"main": 0, "sonnet": 0, "opus": 0}
for r in sel:
    ags = [("main", r["main"])] + [(role(a), a) for a in r["subs"]]
    for k, a in ags:
        cost[k] += a["cost"]
        calls[k] += a["calls"]
        for t, v in a["tok"].items():
            tot[k][t] = tot[k].get(t, 0) + v
        for t, v in a["alt"].items():
            alt[k][t] = alt[k].get(t, 0) + v
n = len(sel)
print("per run $: ", {k: round(v / n, 2) for k, v in cost.items()}, "total", round(sum(cost.values()) / n, 2))
for k in tot:
    t = tot[k]
    print(k, "per run tokens (K): input %.0f write5m %.0f write1h %.0f read %.0f output %.0f turns %.0f calls %.0f" % (
        t["inp"] / n / 1e3, t["w5"] / n / 1e3, t["w1"] / n / 1e3, t["cr"] / n / 1e3, t["out"] / n / 1e3, t["turns"] / n, calls[k] / n))
print("per run, same tokens repriced:")
for k in alt:
    print(" ", k, {m: round(v / n, 2) for m, v in alt[k].items()})
# per-run total for design combinations
def comb(main, deep, cons):
    return round((alt["main"][main] + alt["sonnet"][deep] + alt["opus"][cons]) / n, 2)
print("combos (main, deep-reader model, consultant model), same tokens:")
for m in ("sonnet55", "haiku55"):
    for dp in ("sonnet55", "haiku55", "haiku45"):
        for c in ("opus55", "sonnet55", "haiku55"):
            print(m, dp, c, comb(m, dp, c))
# sensitivity: haiku uses x times the tokens (more turns, so more cache reads and output)
for f in (1.0, 1.5, 2.0, 3.0):
    deep = alt["sonnet"]["haiku55"] * f
    print("haiku55 deep-readers x%.1f tokens: deep $%.2f/run; total with sonnet main + opus consultant %.2f; with sonnet consultant %.2f" % (
        f, deep / n, (alt["main"]["sonnet55"] + deep + alt["opus"]["opus55"]) / n, (alt["main"]["sonnet55"] + deep + alt["opus"]["sonnet55"]) / n))
```

### older.py

```python
import json, collections, sys
d = json.load(open(sys.argv[1]))
ev = [x for x in d if x["evolve"]]
older = ev[:-100]
print("evolve-marked follow-ups total", len(ev), "older than the last 100:", len(older), older[0]["created"][:10], "to", older[-1]["created"][:10])
c = collections.Counter(x["reason"] or x["status"] for x in older)
print("older outcomes", dict(c))
c2 = collections.Counter(x["reason"] or x["status"] for x in d if not x["evolve"])
print("non-evolve outcomes (all %d)" % sum(c2.values()), dict(c2))
by_month = collections.defaultdict(collections.Counter)
for x in ev:
    by_month[x["created"][:7] + ("-a" if x["created"][8:10] <= "15" else "-b")][x["reason"] or x["status"]] += 1
for k in sorted(by_month):
    print(k, dict(by_month[k]))
```

Hand calculation for D5 and the Haiku probe (no script): packet cost = tokens x price per MTok; D5 total = main $0.97 + 20 packets x $0.014 = $1.25; probe = about 20 readers x $0.044 (Haiku 5-5 deep-reader cost per run $0.30 divided by 6.8 agents).
