# Write worker benchmark

Ticket `gx:optimize-triage/10`. Run on 2026-11-30 with Claude Code 2.1.332 and `codex-cli 0.172.0`.
Source: trunk `a14715b07`. Rows: 12 ready rows of Triage `20261126T075537-6e5fd7`.

## Answers

| Question | Answer |
| --- | --- |
| Quality, Claude Write workers | No worse than today's by one blind judge per row. Accepted rows: group 2 12/12, groups 1 and 4 11/12, today's 9/12. |
| Quality, Codex Write workers | Group 1 is close (10/11 rows). Group 4 is worse (7/12). |
| Fewer tokens than today? | Only Claude group 4 (23% fewer per row). Group 2 is about equal, group 1 uses 10% more. |
| Cheaper than today at list price? | **No.** Claude costs $0.33 to $0.57 per row, today's writers $0.185. |
| Ticket count | New writers split more: 21 to 24 tickets for rows that today became 13. |
| Winner, Claude | **Group size 2** by the plan's rule. It rests on one judge fault and a 13% cost gap. |
| Winner, Codex | **None.** Both sizes have a new serious fault. Group 1 has one, group 4 has four or five. |

Read these with the faults below. The most important one: during the run, gx checked the new
tickets against the wrong checkout.

## What ran

| Arm | Claude (`claude-sonnet-5-5`, medium) | Codex (`gpt-6.2-sol`, low) |
| --- | --- | --- |
| Part 1: lock-down workers and probes | 12 sessions | 7 sessions |
| Verify, compact reply | 3 workers, groups of 4 | 3 workers |
| Verify, with functions and tests | 3 workers | 3 workers |
| Write, group size 1 | 12 workers | 12 workers, 11 saved |
| Write, group size 2 | 6 workers | not planned |
| Write, group size 4 | 3 workers | 3 workers |
| Blind judges (`claude-opus-5-5`) | 12, one per row | |

- Launches are the locked-down ones of Part 1. Claude used the 5-minute cache variables. The driver
  waited for the gx MCP server and removed `mcp__easel__chart`.
- Each worker got its rows' inputs inside its prompt, in one clean source copy with no ticket files.
- The follow-up text came from the archive, without `Decisions` and `Resolution`. Write workers also
  got the `Decisions` (the saved answers) and the facts of their own harness's second Verify reply.
- Writer rules: [writer-rules.md](optimize-triage-10/writer-rules.md), 5,232 bytes. Today's
  `gx-to-tickets/SKILL.md` is 37,238 bytes (14%). The whole skill folder's Markdown is 45,733 bytes.
- `submit_tickets` ran `gx tickets publish --dry-run --allow-file-overlap` and `lint-claims` in a
  disposable store. The first failing call went back to the same worker. The next one was saved.
- Old side: the bodies today's writers wrote, taken from their scratchpad before any run facts
  existed. Usage is the sum of their 6 transcripts over the 127 tickets they wrote.

## Tokens and cost per written ticket

| Writer | Rows | Tickets | Tokens per ticket | Tokens per row | List price per ticket | List price per row |
| --- | --- | --- | --- | --- | --- | --- |
| Today (Claude, average of 127) | 12 | 13 | 847K | 918K | $0.171 | $0.185 |
| Claude, group 1 | 12 | 23 | 525K | 1,007K | $0.295 | $0.565 |
| Claude, group 2 | 12 | 22 | 514K | 943K | $0.256 | $0.470 |
| Claude, group 4 | 12 | 21 | 404K | 707K | $0.191 | $0.335 |
| Codex, group 1 | 11 of 12 | 21 | 241K | 422K | n/a | n/a |
| Codex, group 4 | 12 | 24 | 111K | 222K | n/a | n/a |

Tokens are all input, cached or not, plus output. Codex group 1 per row divides by all 12 workers,
including the one that saved nothing.

Per ticket, by kind:

| Writer | Cache read | Cache write | Uncached input | Output |
| --- | --- | --- | --- | --- |
| Today | 823K | 21.2K | under 0.1K | 3.6K |
| Claude, group 1 | 459K | 55.8K | under 0.1K | 10.9K |
| Claude, group 2 | 458K | 46.4K | under 0.1K | 9.4K |
| Claude, group 4 | 364K | 32.3K | under 0.1K | 7.4K |
| Codex, group 1 | 206K | 0 | 31.6K | 3.6K |
| Codex, group 4 | 98K | 0 | 11.2K | 1.9K |

- Per row, new Claude workers write 2.5 to 4.7 times as much cache and 3.3 to 5.4 times as much
  output as today's writers. Today's writers shared one context over about 22 tickets. Cache writes
  and output cost far more than cache reads.
- The per ticket figures flatter the new side, because it wrote more tickets for the same rows. Per
  row is the fair comparison.
- Today's figure leaves out the main session's draft and publish work, which gx would do in code.
- Totals: Claude group 1 $6.78, group 2 $5.64, group 4 $4.01.

### Tickets per row

| Writer | 750 | 751 | 706 | 752 | 711 | 723 | 725 | 726 | 756 | 757 | 772 | 774 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Today | 1 | 1 | 1 | 2 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
| Claude 1 | 4 | 3 | 1 | 4 | 1 | 1 | 1 | 1 | 4 | 1 | 1 | 1 |
| Claude 2 | 3 | 2 | 1 | 4 | 2 | 1 | 1 | 1 | 4 | 1 | 1 | 1 |
| Claude 4 | 3 | 3 | 1 | 3 | 2 | 1 | 1 | 1 | 3 | 1 | 1 | 1 |
| Codex 1 | 2 | 3 | 1 | 3 | 2 | 1 | 3 | 2 | none | 2 | 1 | 1 |
| Codex 4 | 2 | 2 | 1 | 3 | 2 | 1 | 3 | 2 | 4 | 1 | 1 | 2 |

Row 752, the too-big row, was split by every writer (2 today, 3 or 4 new). The new writers also split
rows that today fit one ticket. Each extra ticket is one more implementation run. That cost was not
measured, and it can easily exceed the writing cost. The draft rules (split on three test files, or on
building a capability and its user) are the likely cause. This is not proven.

## Verify cost added by the facts

Per row, 12 rows each side, one run each.

| | Compact | With functions and tests | Change |
| --- | --- | --- | --- |
| Claude list price | $0.116 | $0.138 | +$0.022 (+19%) |
| Claude tokens | 192K | 219K | +14% |
| Claude output | 3.1K | 3.7K | +17% |
| Codex tokens | 111K | 115K | +3% |
| Codex output | 705 | 710 | +1% |

- The compact reply is verdict, evidence, destination, estimate, files and questions. The facts reply
  adds `functions` and `tests`.
- The facts replies held 62 functions and 37 tests on Claude, 67 and 50 on Codex.
- With 3 workers per cell, the differences are within what run-to-run noise could explain.
- All 48 verdicts were `relevant`. Verdict quality was not judged.

## Publish check refusals

During the run the check used the wrong checkout (see faults). `rescore.py` ran every saved attempt
again at `a14715b07`. That costs no tokens, but it cannot undo what the workers did after a refusal.

| Writer | Workers | Refused once in the run | First try passes at `a14715b07` | Saved result passes, run | Saved result passes, `a14715b07` |
| --- | --- | --- | --- | --- | --- |
| Claude 1 | 12 | 10 | 4 | 10 | 9 |
| Claude 2 | 6 | 5 | 1 | 4 | 4 |
| Claude 4 | 3 | 3 | 0 | 1 | 1 |
| Codex 1 | 12 (11 saved) | 11 | 2 | 9 | 9 |
| Codex 4 | 3 | 3 | 0 | 2 | 2 |

- The same check passes today's tickets on only **5 of 12 rows**.
- Most misses are lint false alarms or unmarked new files: `file.go:Type.Method` read as a path,
  bare or relative file names, generated file names, and new files without the `new` mark.
- A worker with 4 rows has about 4 times the chances to hit one miss, so worker pass rates do not
  compare across group sizes.
- No Verify submission was refused.
- So the check result is not part of "accepted" below. The lint needs work before gx can return its
  output to a Write worker.

## Quality

One blind judge per row saw every version of that row under random letters, with the follow-up, the
answers and the code. It graded files, claims, test seams, scope and actionable as good, minor or
serious. "Accepted" means no serious fault and no serious grade.

| Writer | Rows | Accepted rows | Accepted tickets | Serious faults | Minor faults | Mean rank (1 is best) |
| --- | --- | --- | --- | --- | --- | --- |
| Today | 12 | 9 | 9 | 4 | 26 | 4.75 |
| Claude 1 | 12 | 11 | 22 | 1 | 8 | 1.83 |
| Claude 2 | 12 | 12 | 22 | 0 | 10 | 2.00 |
| Claude 4 | 12 | 11 | 18 | 1 | 15 | 3.33 |
| Codex 1 | 11 | 10 | 20 | 2 (one fault, two criteria) | 13 | 3.82 |
| Codex 4 | 12 | 7 | 12 | 5 | 26 | 5.08 |

### Check of every "worse" against the code

A new version was "worse" on a criterion when its grade was below today's ticket of the same row.
There were 32 such cases. [worse.csv](optimize-triage-10/worse.csv) lists each one.

| Result | Cases |
| --- | --- |
| Confirmed in the code | 16 |
| Code facts as stated, but the severity or design point is a read | 8 |
| Judge lowered the grade and listed no fault under that criterion | 7 |
| Caused by the wrong check checkout | 1 (and part of one confirmed case) |

New serious faults that today's ticket does not have, all checked:

| Row | Writer | Fault |
| --- | --- | --- |
| 757 | Claude 1 | Adds lines to `gx-to-tickets/SKILL.md`, which has 559 lines under a test limit of "under 560", and names no cap. |
| 772 | Codex 1 | Adds a Go test function to a package that is at its 180 function limit. |
| 750 | Codex 4 | Asks for a diagnostic selection rule and does not state it (a read). |
| 751 | Codex 4 | Drops the implement and merge prompt lines the follow-up asks for. |
| 752 | Codex 4 | Always compares with trunk, with no way to name the target branch. |
| 757 | Codex 4 | Same line cap as row 757 above. |
| 756 | Codex 4 | Same line cap. Doubtful as "new": today's ticket also adds there and names no cap, and the judge did not flag it. |

- Claude 4 on row 750 has a serious fault (it does not name a test that must change). Today's ticket
  has the same fault, so it is not new.
- Today's other serious faults: row 751 claims that every guard failure shows in one run, but the
  output is still cut (confirmed). Row 752 changes a skill rule the answers may not cover (a read).
- The judge marked today's row 751 acceptable although it graded two criteria serious. This report
  counts it as not accepted. With the judge's own flag, today scores 10/12.

## Winner

Rule: the cheapest group size per accepted ticket with no new serious quality failure. Under 20%
apart is a tie, and the smaller group wins. Cost is the arm's whole Write cost over its accepted
tickets.

| Writer | New serious fault | List price per accepted ticket | Per accepted row | Tokens per accepted ticket |
| --- | --- | --- | --- | --- |
| Claude 1 | yes (757) | $0.308 | $0.616 | 549K |
| Claude 2 | no | $0.256 | $0.470 | 514K |
| Claude 4 | no (750 is shared) | $0.223 | $0.365 | 471K |
| Codex 1 | yes (772) | n/a | n/a | 253K |
| Codex 4 | yes (several) | n/a | n/a | 222K |

- **Claude: size 2.** Sizes 2 and 4 qualify. Size 4 is 13% cheaper per accepted ticket, which is a
  tie, so the smaller group wins.
- This is fragile. Per accepted **row**, size 4 is 22% cheaper and would win. If a serious fault
  counts even when today's ticket has it, size 2 wins on that ground alone. Size 1 loses on one fault
  that depends on whether one writer noticed one line cap.
- **Codex: no winner.** Neither size passes the quality condition. Size 1 is the closer one. In
  tokens the two sizes are 12% apart per accepted ticket (15% with cached input weighted at 0.1 and
  output at an assumed 8).
- Codex has no dollar figure. Its tickets are compared with Claude-written old tickets.

## Longest gap between requests

Claude gaps are between API requests. Codex transcripts have no request times, so its gaps are
between responses. All are under the 5-minute cache lifetime. `ephemeral_1h_input_tokens` is 0 in
every Claude worker, probe and judge session.

| Write worker | Gap (s) | Write worker | Gap (s) |
| --- | --- | --- | --- |
| c-w1-750 | 90.0 | x-w1-750 | 74.9 |
| c-w1-751 | 55.3 | x-w1-751 | 46.3 |
| c-w1-706 | 32.3 | x-w1-706 | 46.5 |
| c-w1-752 | 61.7 | x-w1-752 | 73.8 |
| c-w1-711 | 31.7 | x-w1-711 | 67.8 |
| c-w1-723 | 19.6 | x-w1-723 | 40.1 |
| c-w1-725 | 23.9 | x-w1-725 | 65.7 |
| c-w1-726 | 22.7 | x-w1-726 | 57.5 |
| c-w1-756 | 81.6 | x-w1-756 | 88.3 |
| c-w1-757 | 48.8 | x-w1-757 | 50.3 |
| c-w1-772 | 23.0 | x-w1-772 | 28.8 |
| c-w1-774 | 24.3 | x-w1-774 | 47.7 |
| c-w2-750-751 | 108.8 | c-w4-750-751-706-752 | 127.1 |
| c-w2-706-752 | 89.0 | c-w4-711-723-725-726 | 62.4 |
| c-w2-711-723 | 43.9 | c-w4-756-757-772-774 | 129.6 |
| c-w2-725-726 | 34.0 | x-w4-750-751-706-752 | 124.8 |
| c-w2-756-757 | 80.7 | x-w4-711-723-725-726 | 132.5 |
| c-w2-772-774 | 42.6 | x-w4-756-757-772-774 | 129.6 |

The Part 1 Write workers had 13.9 s (Claude) and 17.6 s (Codex).

## Spend

| Part | Claude, list price | Codex weekly points |
| --- | --- | --- |
| Part 1 | $0.85 | 46% to 46% |
| Verify | $3.04 | 46% to 48% |
| Write | $16.43 | 48% to 56% |
| Judges | $6.45 | |
| **Total** | **$26.77** (stop $35) | **10 points** (stop 11) |

- Claude worker figures are computed from transcript usage at $2 input, $2.50 5-minute write, $0.10
  read and $10 output per million. Judge figures are the CLI's `total_cost_usd`.
- Codex points come from a meter that other sessions on this machine also use. The driver stopped at
  10 points to keep headroom.

## Faults in this run

1. **Wrong check checkout.** The driver gave the MCP server the design worktree (commit `3c9f4a55f`,
   414 commits ahead, where some of these follow-ups are already built) as the checkout for publish checks. The
   workers' own files and git history were correct. Effects: wrong refusals, extra retry work in the
   token counts, and notes inside tickets such as "gx's claim check did not find this function". A
   text search finds such notes in 3, 5, 5, 0 and 7 tickets of Claude 1, 2, 4 and Codex 1, 4. The
   judges saw them. `driver.go` is fixed. The workers were not run again, for budget.
2. **Codex stop line.** The meter reached 10 points during the last Codex group 1 wave. Five workers
   were stopped. Four had saved, so only their final reply is missing from usage. `x-w1-756` had one
   refused call and saved nothing. Its cost is in the Codex group 1 totals.
3. **Newer check binary.** The checks used the current gx, because the gx at `a14715b07` flags every
   `gx brief go-test` line. `--allow-file-overlap` was set, since gx would chain overlaps in code.
4. gx reads its config under `HOME`, not `XDG_CONFIG_HOME`. The disposable `XDG_CONFIG_HOME` of the
   driver had no effect, so gx hooks inside agents could read the live config. The check used a
   disposable `HOME`. Nothing wrote to the live store.

## Deviations from the plan

- Judges: one `claude -p` session per row graded all versions at once, at default effort, with a
  $2 budget cap.
- Old tickets: from the old writers' draft files. Bullets that name other tickets were removed from
  old and new tickets before judging.
- Inputs went into the prompt, not into files.
- Claude group size 2 ran last, in small waves, after one pilot judge showed the judge cost. The
  judge reserve in `part2.py` went from $13 to $11.

## Limits

- One run per cell and one judge per row. The judge was not repeated, and it was not consistent in at
  least two places (rows 751 and 756).
- Blinding is weak. Today's tickets are one per row and shorter, and removing cross-ticket bullets may
  have cost them context. A judge may prefer longer, split work.
- No new ticket was implemented. Quality is a read.
- 12 rows from one project and one Triage.
- Not tested: grouping and chaining across rows in code, a retry in a new worker, resume after a
  server restart, Codex group size 2, a second version of the writer rules, and Claude workers with a
  correct check.

## Files

- [rows.csv](optimize-triage-10/rows.csv): one line per writer and row. `job_*` columns are whole
  worker totals, repeated on each of its rows.
- [worse.csv](optimize-triage-10/worse.csv): the checked judge cases.
- Scripts, also in `prototypes/triage-write-bench/`: `prepare.py`, `part2.py` (setup, waves, stop
  lines), `driver.go.txt` (copy to `driver.go` to build), `mcp.py`, `judge.py`, `analyze.py`, `report.py`, `rescore.py`.
- Before `part2.py setup`, `prepare.py` creates the work folder. The check also needs
  `bin/gx` (built from the design worktree) and `checkrepo` (a `git clone --shared` checked out at
  `a14715b07`) inside it. Both were made by hand.
- Run data, not committed: `/private/tmp/gx-triage-write-bench/` (results, saved tickets, check
  output, judge prompts and replies). A reboot can clear it. The old tickets came from
  `/private/tmp/claude-501/-Users-david-dev-gx-main/c90d2a93-7046-423a-9067-bf5068e25563/scratchpad/`.
