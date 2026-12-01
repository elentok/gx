# Judge benchmark

Ticket `gx:optimize-triage/13`. Run on 2026-11-30 with Claude Code 2.1.332 and `codex-cli 0.172.0`.
Rows: 24 follow-ups of Triage `20261126T075537-6e5fd7`. Source copy: `a14715b07`.

## Answers

| Criterion | Claude (`claude-sonnet-5-5`, medium) | Codex (`gpt-6.2-sol`, low) |
| --- | --- | --- |
| No wrong close | **Pass.** 3 closes, none contradicted by the code. | **Pass.** 2 closes, none contradicted. |
| Ready tickets accepted at no lower rate than today's | **Pass.** 17 of 17. Today 11 of 15. On the 13 rows where both wrote tickets, 13 against 10. | **Fail.** 2 of 5. On the 4 shared rows, 2 against 3. |
| No new serious fault | **Pass.** The blind judges found none. | **Fail.** Rows 711 and 774. Row 780 too, where today wrote no ticket. |
| Cost at most $0.43 per follow-up | **Pass.** $0.38 weighted. About $0.40 to $0.42 with follow-up judges (estimate). | No dollar figure. |
| The $0.35 line | **Not met.** $0.38 is $0.03 above it. | No dollar figure. |

Read these with the limits. Two matter most.

- Today's Verify step read older code than the new judges did (see "Faults in this run", 1).
- Today's batch Triage merged follow-ups with a shared cause. On rows 837 and 842 the new judges did
  not, or could not, do the same.

## What ran

| Arm | Sessions |
| --- | --- |
| Claude judges | 24, one per row. The 2 probe rows count as their rows' results. |
| Codex judges | 12, one per row. 2 of them are the probes. |
| Title list probes | 4, two per harness, one word answered. |
| Blind judges (`claude-opus-5-5`) | 24, one per row. |

- Launch: gx PTY runner, locked down as in tickets 09 and 10, 2 at once under `scripts/proc-cap`.
  Claude had the 5-minute cache variables. `ephemeral_1h_input_tokens` is 0 in every judge session.
- Each judge got [judge-rules.md](optimize-triage-13/judge-rules.md) (4,917 bytes), the backlog
  names, the ticket titles, and the follow-up. Tools: file reads, `open_ticket`, `git_history`, and one
  `submit_result`.
- The follow-up text and the title lists come from the ticket store's git history, commit `c6527edd6`,
  the last one before the Triage started. It holds exactly the 185 follow-ups of the record.
- The lists held 8 unbuilt tickets, about 245 backlog tickets, and the older open follow-ups of each
  row. "Backlog tickets" include the open tickets of old epics that today's Triage then moved into
  backlogs.
- `submit_result` ran `gx tickets publish --dry-run` and `lint-claims` against a checkout at
  `a14715b07`. The first failing call went back to the judge. The next one was saved.
- Probe: both Claude probes passed ($0.19 and $0.16, limit $0.80). The Claude tool list was the
  expected one plus `EndConversation`. No permission prompt appeared.

### Rows

[pick_rows.py](optimize-triage-13/pick_rows.py) picked them before any paid run
([selection.json](optimize-triage-13/selection.json), seed `optimize-triage-13`).

| Group | Rows | Codex rows |
| --- | --- | --- |
| Ready (from ticket 10) | 750 751 706 752 711 723 725 726 756 757 772 774 | 752 711 726 774 |
| Closed as fixed | 843 792 | 843 792 |
| Closed as obsolete | 827 780 | 780 |
| Merged | 837 842 | 837 |
| Backlog | 763 823 811 | 763 823 |
| Today asked the person | 656 807 822 | 656 807 |

## Cost

Claude list price at $2 input, $2.50 5-minute write, $0.10 read, and $10 output per million. Usage is
counted once per message id. Tokens are all input, cached or not, plus output.

### Claude, per follow-up

| By the judge's result | n | List price | Tokens | Cache write | Cache read | Output | Requests | Seconds |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| All | 24 | $0.370 | 628K | 84.1K | 533K | 10.6K | 9.3 | 75 |
| ready | 13 | $0.413 | 727K | 91.1K | 623K | 12.3K | 10.4 | 86 |
| ready_question | 4 | $0.466 | 760K | 100.2K | 644K | 15.1K | 10.0 | 105 |
| backlog | 4 | $0.292 | 485K | 73.2K | 405K | 6.9K | 8.0 | 52 |
| close | 3 | $0.160 | 218K | 47.0K | 169K | 2.6K | 5.3 | 20 |

| By today's outcome | n | List price | Tokens | Weight |
| --- | --- | --- | --- | --- |
| Ready (with the 3 question rows) | 15 | $0.419 | 694K | 70% |
| Close or merge | 6 | $0.267 | 494K | 19% |
| Backlog | 3 | $0.330 | 567K | 10.5% |
| **Weighted** | | **$0.381** | **643K** | |

- Uncached input is under 0.1K in every row.
- A judge costs from $0.13 to $0.64.
- The sample holds more asked rows than the real mix (5 of 15 ready rows against 16 of 125).
  Reweighting for that gives $0.376.
- Today's Triage cost $0.35 to $0.41 per follow-up.

### Follow-up judges (estimate, none ran)

- Today the person picked an answer other than the recommended one 8 times in 18.
- The judge asked on 4 of 24 rows. Weighted by the mix that is 13% to 18% of follow-ups.
- A second judge at the `ready_question` mean ($0.47) adds $0.03 to $0.04 per follow-up.
- Total: about **$0.40 to $0.42**. The margin to $0.43 is small. The rate of typed notes and
  "Reopen", which also start judges, is unknown.

### Title list

| | Claude | Codex |
| --- | --- | --- |
| Tokens in the first request (with minus without) | 13,448 | 8,571 |
| Cost per judge | $0.045, 12% of the mean | about 93K of 374K input tokens, almost all of it cached after the first request |

The ticket expected 12K tokens and $0.03. The list grows with the store.

### Codex, tokens per follow-up

| By the judge's result | n | Input | Of it cached | Output | Total | Requests | Seconds |
| --- | --- | --- | --- | --- | --- | --- | --- |
| All | 12 | 372K | 324K | 1.7K | 374K | 10.8 | 54 |
| ready | 5 | 362K | 307K | 2.7K | 364K | 10.4 | 72 |
| backlog | 5 | 398K | 357K | 1.2K | 399K | 11.2 | 43 |
| close | 2 | 334K | 282K | 0.8K | 334K | 11.0 | 34 |

Weighted by the mix: 372K tokens. The weekly meter went from 56% to 59% for 14 sessions. Other
sessions on this machine use the same meter.

## Results, questions, splits, refusals

| | Claude (24) | Codex (12) |
| --- | --- | --- |
| ready / ready_question | 13 / 4 | 5 / 0 |
| close / backlog | 3 / 4 | 2 / 5 |
| Questions asked | 4 | **0** |
| Ticket results split into parts | 0 | 0 |
| Ticket results that passed the publish check first time | 9 of 17 | 3 of 5 |
| Refused once by the check, then passed | 8 | 2 |
| Saved results that fail the check | 0 | 0 |
| Refused by a result rule (missing field, bad backlog) | 0 | 0 |
| Judge declined to answer | 0 | 0 |
| Longest gap between requests (Codex: responses) | 45.7 s | 30.3 s |
| Median / longest judge | 76 s / 149 s | 47 s / 94 s |

Today split one of these rows (752) into 2 tickets.

### Size estimates

On rows where both wrote tickets, the judges' estimates differ a lot from today's.

| | Rows | Today, sum | Judge, sum | Ratio |
| --- | --- | --- | --- | --- |
| Claude | 13 | 340K | 501K | 1.47 |
| Codex | 4 | 100K | 56K | 0.56 |

Claude's 17 estimates run from 22K to 58K, median 35K. Codex's 5 run from 6.5K to 20K. A fix batch is
capped at 40K, so on today's numbers most Claude tickets could not share a batch. Neither side's
estimate was checked against a build.

## Quality

One blind judge per row saw today's result and the new ones under random letters. It graded the
outcome, claims, question, files, test seams, scope, and actionable as good, minor, or serious. Every
grade is in [rows.csv](optimize-triage-13/rows.csv) and every fault in
[blind-faults.csv](optimize-triage-13/blind-faults.csv).

| | Rows | Accepted | Ready accepted | Outcome right / defensible / wrong | Serious / minor faults | Mean rank (1 is best) |
| --- | --- | --- | --- | --- | --- | --- |
| Today | 24 | 15 | 11 of 15 | 10 / 9 / 5 | 15 / 35 | 2.33 |
| Claude | 24 | 24 | 17 of 17 | 23 / 1 / 0 | 0 / 10 | 1.04 |
| Codex | 12 | 9 | 2 of 5 | 6 / 4 / 2 | 5 / 12 | 2.25 |

These are the blind judges' numbers. My code check overrules them on today's rows 837 and 842, which
gives today 17 of 24. Neither is a ready row, so the pass results do not change.

### Every "worse", checked against the code

"Worse" means a lower grade than today's result of the same row on the same criterion.

| Row | Arm | Criterion | Fault | What I saw |
| --- | --- | --- | --- | --- |
| 656 | Codex | claims | Cites `harness/codex.go:275` for `--approve-for-me`. | Confirmed. It is line 279. Cosmetic. |
| 656 | Codex | question | Asks why the lock write fails, which the code shows. Gives no recommendation. | Confirmed. `lockPath` puts the lock in the state dir. |
| 711 | Codex | decision, scope (serious), files | Keeps dismissal in tab storage and adds occurrence ids. | **Confirmed.** Spec story 41 says a dismissed notice is gone. Other tabs would still show it. It decided a visible behaviour without asking. |
| 772 | Claude | scope | The acceptance criteria cover only two of the places that tell the agent to file. | Confirmed in the ticket text. The "What to build" rule covers them in one sentence. |
| 774 | Claude | actionable | Tells the implementer to put `t.TempDir()` in the agent index. | Confirmed. `TestPortableGoRulesLiveInGoTestsSkill` fails on that string. The ticket runs that package, so the implementer would see it. "Minor" is a fair but close call. |
| 774 | Codex | test seams (serious) | Adds a test function to package `skills`. | **Confirmed.** The package has 180 test functions and the limit is 180. The ticket does not mention the limit. |

Three more grades went from "does not apply" to "minor", where today wrote no ticket.

| Row | Arm | Fault | What I saw |
| --- | --- | --- | --- |
| 780 | Codex | "Preserve the existing switcher" in a stored mock. | Spec story 22 says stored files hold no switcher. I did not open the stored mock. |
| 792 | Claude | The flow 75 part is "run it, and fix what fails". | Confirmed in the ticket. The follow-up records no failing step. |
| 837 | Claude | The acceptance criterion fixes the cause that the text says to prove first. | Confirmed in the ticket. The doubt about its `MutationObserver` test is a read, not checked. |

Ranked below today: row 723 (Claude, with no worse grade) and row 774 (both).

### Every differing outcome, checked against the code

| Row | Today | Claude | Codex | What I saw |
| --- | --- | --- | --- | --- |
| 750 | ready | ask | not run | The question is the shape of a new log command, a CLI contract. It meets the question rule. Today decided it alone. |
| 752 | ready, 2 tickets | close, duplicate of `gx:test-health/65` | same | `test-health/65` is open and asks for reruns alone and on the base commit. Not contradicted. The cost is that work today built now waits for a design. **A judgment for the person.** |
| 774 | ask | ready | ready | The person had picked "narrow to the invalid path error". Claude's ticket does that in effect, without asking. Codex removes the fallback for that error, against the person's answer. |
| 792 | close, fixed | ready | backlog | The format part is fixed. In `context-window.e2e.ts` the badge clicks at lines 64, 76, 131, and 135 still have no `dismissToasts` before them, at both commits. Whether they fail was not run. Today's close dropped that part. |
| 827 | close, obsolete | ready | not run | **Today was wrong.** `docs/specs/better-diff.md` line 157 asks the e2e flows to check this state, and `CATALOG.md` says it is not seeded, at both commits. A server test covers only the route. |
| 780 | close, obsolete | backlog | ready | The spec lists this mock state as a check (line 206) and forbids restyling stored mocks (line 213). Both closing and asking are defensible. Codex rebuilds the mock without asking, which line 213 speaks against. |
| 837 | merge into 790 | ready | backlog | **Today was right and the blind judge was wrong.** Today's final ticket for 790 fixes both this test and its own with one change. The blind judge saw only 790 as filed. Claude's ticket would build the same fix twice. |
| 842 | merge into 825 | close, fixed | not run | Both right at their own time. The package had 4,547 lines when Verify ran and 4,000 at `a14715b07` (commit `2b1305cab`). |
| 656 | ask, then ready | backlog | backlog | The lock path part is still broken. The approval hang is unexplained, and the rules send an investigation to a backlog. A buildable fix now waits. Today dropped the hang by its own decision. |
| 807 | ask | ask | ready | Spec line 112 says "never orange, red". Today offered red, orange, or plain, and the person picked red. Both judges found the spec's own text tone. |
| 811 | backlog | ask | not run | Claude asks keep or match the mock and drafts a ticket for "keep". Today's rules call this design work. I read it as a close call that the question rule allows. |
| 822 | ask | ready | not run | `projectlock` only closes the file on release, as both say. The person had answered "sweep from the disk cleanup button". Claude chose unlink on release plus a sweep at server start, without asking. **A missed question**, which the blind judge did not count. |

On every other row, each arm that ran had the same outcome as today.

### Today's faults on shared rows

- 706, confirmed: today's ticket removes `brief.FailureRuns`, which lists Playwright runs that have
  no check record.
- 751, confirmed: today's ticket does not name `checkFinishedGuard`, which can waive a run whose
  tests were skipped.
- 807, confirmed: the red suffix contradicts the spec line above. The person approved it.

### Questions

- Claude asked on 4 rows (750, 751, 807, 811). All four meet the question rule by my read.
- Of the 5 rows today asked about, Claude asked on 2, sent 1 to a backlog, and decided 2 alone.
  On both of those (774, 822) the person had not taken today's recommendation.
- Codex never asked. On 774 and 711 it decided visible behaviour alone.

## Spend

| Part | Claude list price | Codex weekly points |
| --- | --- | --- |
| Judges, probes included | $8.88 | 56% to 59% |
| Title list probes | $0.07 | included |
| Blind judges | $4.59 | |
| **Total** | **$13.54** (stop $35) | **3 points** (stop 9) |

Judge and probe figures come from transcript usage. Blind judge figures are the CLI's
`total_cost_usd` for `claude-opus-5-5`. Machine time was about 35 minutes of runs.

## Faults in this run

1. **Two code versions.** The plan said to run against `a14715b07`. Today's Verify ran on
   2026-11-26 from 09:56 to 10:09 (+02:00), when trunk was `db1469be4`. `a14715b07` is 78 commits later.
   I noticed this after the judges ran. The new judges and the blind judges both read the later
   code. I checked rows 780, 792, 827, 837, 842, and 843 at both commits. I did not check the other
   rows at both.
2. **A write outside the disposable folders, by me.** A free `claude auth status` probe with
   `CLAUDE_CONFIG_DIR=~/.claude` created `~/.claude/.claude.json` (384 bytes). I removed it within a
   minute. It did not come from a judge.
3. **Agents kept the real `HOME`.** A replaced `HOME` hides Claude's login. Only the MCP server's
   publish check had a disposable one. Claude added a project entry for the source copy to
   `~/.claude.json`, and both harnesses wrote their usual transcripts. `~/.codex/config.toml` is
   unchanged. gx processes inside the runner could read the live gx config.
4. **A read outside the source copy.** The judge of row 823 tried to read
   `testutil/agentfake/tui_control.go` one folder above the copy. The read returned an error. One
   blind judge (837) was denied a search above the copy. A flag on Codex row 656 was a `~/` inside the
   judge's own text.
5. **Blind judge gaps.** It saw tickets as filed, not today's final ticket for 790. That made its
   row 837 verdict wrong.
6. **Newer check binary.** As in ticket 10, the checks used gx built from this worktree, with
   `--allow-file-overlap`.
7. **Extra backlogs.** Judges could pick `epics-queue-and-merge` and `tui`, which today's Triage
   created.
8. Row 656's filed text already held one decision from an earlier pass.

The source copy and the check checkout are unchanged after the runs. No stray process was left. No
stop line was reached. Nothing wrote to the live ticket store or the Triage record.

## Limits

- One run per row and one blind judge per row. Small gaps are noise.
- The blinding is weak. Today's evidence is a few lines and its tickets have another history, while
  the new evidence is long. A blind judge may prefer longer work. Claude's mean rank of 1.04 should
  be read with that in mind, and a Claude judge graded Claude output.
- Rows are judged at Triage time, not at filing time.
- Judges could not read logs, stored mocks, or other files outside the source copy. Today's Verify
  could.
- No ticket was built. Quality is a read.
- The sample is not random. Ticket 10's 12 rows are all ready rows, mostly from retros.
- Failures, retries, "Reopen", follow-up judges, and a cap of 2 under a live queue were not tested.
- Claude prices come from main transcripts. A side request that leaves no record there is not counted.

## Files

All in [optimize-triage-13/](optimize-triage-13/).

- [judge-rules.md](optimize-triage-13/judge-rules.md): the draft rules.
- [rows.csv](optimize-triage-13/rows.csv): one line per row and arm.
- [blind-faults.csv](optimize-triage-13/blind-faults.csv): every blind judge fault.
- Run order: `pick_rows.py`, `prepare.py setup`, `go build` of `driver.go` (copied from `driver.go.txt`) and of gx into the work
  folder, `prepare.py jobs`, `run.py probe claude|codex`, `run.py judges claude|codex`,
  `blind.py prepare`, `blind.py run`, `report.py`. `store.py`, `mcp.py`, and `analyze.py` are used by
  them.
- Run data, not committed: `/private/tmp/gx-triage-judge-bench/` (results, saved judge answers, check
  output, blind prompts and replies, copies of today's tickets in `old/`). A reboot can clear it.
