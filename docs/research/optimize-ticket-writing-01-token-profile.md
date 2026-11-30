# Ticket writing token profile

Ticket: `gx:optimize-ticket-writing/01`. Source: saved Claude transcript metadata only (usage
fields, tool names, command verbs, file paths, timestamps, result sizes). No transcript text is
quoted. No new run was started.

Scripts: `docs/research/optimize-ticket-writing-01/extract.py` (reads the transcripts, writes
numbers to a local JSON file) and `analyze.py` (prints the tables). The full printed output is in
`docs/research/optimize-ticket-writing-01/report.txt`. Raw data stays in `/private/tmp/gx-otw-profile/`.

## Sample and method

- 40 design directories under `~/.claude/projects` have `writer N` subagents (45 session files).
  One of them is the Triage Write step in `gx/main`, which is out of scope and left out. That
  leaves **39 Design runs** (Nov 2026), **124 writers**, 60 spec subagents, 41 review and 31
  re-review subagents, 17 amend subagents.
- Models: writers, spec and amend run on Sonnet 5.5. Review and re-review run on Opus 5.5. The
  main sessions are mostly Sonnet, 39 responses on Opus.
- Usage is counted once per message id (the maximum of each usage field over that id's lines).
  Cost uses the repo price table (`ralphloop/metrics/report_metrics.go`: Sonnet 3/15/0.3/3.75,
  Opus 15/75/1.5/18.75 per million tokens). No run used the 1-hour cache tier for writers, spec or
  review, so there is no 1-hour premium in the numbers. If the real Opus 5.5 list price is lower
  than the repo table, the review share below shrinks by the same factor.
- The main session is split into phases by timestamp. `spec` starts at the first spec dispatch,
  `review+grilling` at the first review dispatch, `create-tickets` at `gx agent step
  create-tickets` or the first read of `gx-to-tickets/SKILL.md`, and the run ends at
  `--design-step branch`. Everything before the spec dispatch (map grilling, charting) is
  `pre-spec` and not in scope. "In scope" below means spec through create-tickets: **$1,296 over
  39 runs, median $29.57 per run**.
- Person waits are the gap between an assistant turn and the next real person message. They are
  subtracted for "active" times.
- File sizes: a read result is turned into tokens with 2.23 characters per token. That ratio is the
  median of (context growth after a single tool call) over (result characters) across 12,646
  calls. It is an estimate, and reads that share one Bash command with other commands count the
  whole result for each file, so read-token totals are an upper bound. Where a total is capped, it
  says so.
- Codex: **no Codex run of these steps exists.** `~/.codex/sessions` has 14 files that mention
  `gx agent step`, `design-step` or `gx-to-spec`. All of them are the triage benchmarks
  (`gx-triage-*-bench`, `gx-rubric-calib`) or sessions about the skills. None calls `gx agent step
  create-tickets|spec` or `gx tickets draft`. This profile is Claude only.

## Per step (median per agent unless noted)

| Step / agent | n | wall s | API resp | tool calls | uncached in | cache write M | cache read M | out K | cost $ | total $ |
|---|---|---|---|---|---|---|---|---|---|---|
| Spec subagent | 60 | 218 | 16 | 23 | 34 | 0.12 | 1.26 | 24 | 1.24 | 92 |
| Review subagent (Opus) | 41 | 212 | 27 | 29 | 54 | 0.09 | 1.95 | 19 | 5.76 | 283 |
| Re-review subagent (Opus) | 31 | 129 | 16 | 17 | 32 | 0.08 | 1.00 | 13 | 3.96 | 138 |
| Amend subagent | 17 | 72 | 7 | 12 | 14 | 0.06 | 0.33 | 12 | 0.52 | 11 |
| Writer | 124 | 399 | 46 | 69 | 92 | 0.20 | 6.70 | 50 | 3.56 | 536 |

Main session per run (median per run, phase split as above):

| Main phase | runs | resp | cache write M | cache read M | out K | cost $ | total $ | span s | person wait s | active s |
|---|---|---|---|---|---|---|---|---|---|---|
| spec (incl. spec-round grilling) | 38 | 10 | 0.01 | 0.79 | 5 | 0.45 | 40 | 685 | 445 | 141 |
| review + findings grilling | 38 | 23 | 0.13 | 1.89 | 15 | 1.49 | 76 | 3401 | 3107 | 315 |
| create-tickets (main) | 39 | 39 | 0.15 | 5.03 | 30 | 3.10 | 119 | 921 | 268 | 478 |

Share of the in-scope cost: writers 41.4%, review 21.9%, re-review 10.7%, main create-tickets
9.1%, spec subagent 7.1%, main review+grilling 5.9%, main spec 3.1%, amend 0.9%. Median per run:
writers $11.44, review $6.07, re-review $3.96, spec $2.11, main create-tickets $3.10.

Wall-clock per run, summed over a run's subagents (median over runs): spec 449 s (p90 is 15,020 s
because one spec subagent waited on a person), review 212 s, re-review 129 s, amend 98 s. Writers run
in parallel: the phase from the first writer start to the last writer end is **615 s median, 1,120
s p90** (slowest writer median 562 s). A single writer takes 399 s median, 871 s p90, 6,096 s max.
Findings grilling is almost all person time (3,107 of 3,401 s).

Tool calls by kind (Bash commands, one count per command in a chain):

| Agent | rg | sed -n | cat/head/tail | cd | ls/fd | gx | test | git |
|---|---|---|---|---|---|---|---|---|
| Writer (mean per writer) | 71.5 | 41.4 | 16.1 | 34.9 | 13.9 | 4.6 | 1.2 | 1.6 |
| Spec subagent (sum, 60) | 1,622 | 730 | 512 | 500 | 593 | 169 | 21 | 123 |
| Review + re-review (sum, 72) | 2,041 | 635 | 227 | 486 | 402 | 270 | 8 | 68 |
| Main create-tickets (sum, 39 runs) | 1,196 | 307 | 322 | 942 | 642 | 1,371 | 7 | 568 |

Writers also make 11.1 Edit and 3.4 Write calls and 9.8 Read calls each. 63% of a writer's
commands are rg, sed -n or cat (exploration). The writer's gx commands are mostly `gx brief
go-test` (440 over all writers, checks of test names) and `gx brief -C webui ...` (251), plus 34
`gx tickets lint-claims`. Main create-tickets ran `gx tickets draft` 166 times (every run used it).
The draft output is small: median 8.9K characters. The plan text the main session writes to
scratch is median 50.7K characters.

## Context size and late calls (writers)

- First call: **33.9K tokens** median (p10 32.6K, p90 35.3K). That is the startup context before any
  work.
- Growth: 3.5K tokens per call median. Last call: **215K median, 387K p90**.
- Where the cost sits, by the size of the call's context:

| Context at the call | calls | share of calls | cost $ | share of writer cost |
|---|---|---|---|---|
| under 60K | 344 | 5% | 22 | 4% |
| 60K to 100K | 1,054 | 16% | 55 | 10% |
| 100K to 150K | 1,475 | 23% | 92 | 17% |
| over 150K | 3,565 | 55% | 367 | 68% |

- The last half of each writer's calls cost 60% of its money. The last third costs 43%.
- Writer cost by token kind: cache reads $333 (62%), cache writes $104 (19%), output $99 (18%),
  uncached input under $1.
- The startup context alone, re-read on every later call, costs $65 (12% of writer cost).
- Writers wait little. Time per response is 4.4 s median and 10.8 s mean. 88% of a writer's wall
  time is model time and 12% tool time. Only 3 of 6,438 writer response gaps exceed 5 minutes, so
  the 5-minute cache never expires inside a writer.
- Illustrative restart model (a writer that drops to a 34K start plus a 5K handoff whenever its
  context passes a limit; it ignores the knowledge lost): the model reproduces the real cost
  ($537 against $536). Restarting above 100K gives 63% of that cost, above 150K 71%, above 200K
  78%. Real handoffs cost more than 5K and lose reads, so treat these as the ceiling of the saving.

## What writers read

Writer reads by kind of file (8,528 reads; Read tool plus `sed -n`, `cat`, `head`, `tail`):

| Bucket | reads | est result tokens K | est carry cost $ | share of writer cost |
|---|---|---|---|---|
| code | 4,339 | 12,974 | 213 | 40% |
| test files | 1,731 | 4,548 | 73 | 14% |
| spec | 166 | 1,849 | 37 | 7% |
| e2e files | 577 | 1,822 | 26 | 5% |
| plan and draft files in scratch | 1,072 | 1,875 | 26 | 5% |
| docs (`.ai`, GLOSSARY, other docs) | 291 | 1,277 | 24 | 5% |
| skill files other than gx-to-tickets | 208 | 653 | 10 | 2% |
| gx-to-tickets files | 144 | 1,126 | 22 | 4% |

"Carry cost" is the cache write when the result enters the context plus a cache read on every
later call of that writer. Read results are an estimated 108% of the writers' measured context
growth, so the true carry cost is lower. Scaled to the measured growth, reads carry about $398,
**74% of writer cost**. Reading is what a writer does.

Duplicates (skills excluded, per run):

- 8,176 repo-file reads. 2,623 (32%) re-read a file the same run had already read: 1,738 by the
  same writer and 885 by a different writer. Estimated carry cost of those repeats: $140, 26% of
  writer cost (about 11% of the in-scope pipeline). By read count about a third of that is
  cross-writer, so roughly $48 (9% of writer cost) is one writer re-reading what another read.
- The same writer rarely repeats an identical read: only 132 of 8,044 distinct (writer, file,
  line range) reads repeat the same range. The 1,738 same-writer repeats are `sed -n` slices of
  one file with different ranges. A writer reads 48 distinct files and touches each 1.2 times
  (p90 1.5).
- Files read 5 or more times in one run: 94. 9 or more times: 4. The "read 9 times" case from the
  brief is rare here.
- Top repeated files (reads in runs where the file was read more than once, runs):

| File | reads | runs | est tokens K |
|---|---|---|---|
| `.ai/index.md` | 118 | 29 | 678 |
| `webui/e2e/CATALOG.md` | 70 | 21 | 295 |
| `plan.yaml` (the shared plan) | 48 | 17 | 164 |
| `manifest.yaml` (the shared plan) | 42 | 17 | 98 |
| `GLOSSARY.md` | 37 | 11 | 115 |
| `cmd/server_parity_test.go` | 29 | 11 | 82 |
| `testutil/gxfixture/catalog/scenarios.go` | 25 | 7 | 66 |
| `server/server.go` | 24 | 7 | 46 |
| `webui/e2e/fixture.ts` | 22 | 7 | 47 |
| `e2e/CATALOG.md` | 18 | 7 | 115 |

  The top four are shared setup and plan files. Every writer reads `.ai/index.md` (the project
  CLAUDE.md points to it) at about 5.7K tokens per read.
- Overlap with earlier agents of the same run (writer repo-file reads, skills and plan files left
  out; 7,104 reads, an estimated 22.5M tokens):

| Earlier reader | writer reads also read earlier | share of reads | share of est tokens |
|---|---|---|---|
| spec subagent | 1,017 | 14% | 18% |
| review subagent | 572 | 8% | 15% |
| re-review subagent | 367 | 5% | 10% |
| amend subagent | 99 | 1% | 4% |
| spec or any review or amend | 1,451 | 20% | 30% |
| main session (any phase) | 1,103 | 16% | 24% |

- What the plan or the draft facts already named: 2,891 of 7,104 writer reads of repo files (41%,
  48% by est tokens) read a path that appears in the `gx tickets draft` output or in the plan text
  the main session wrote. A path match means the writer was told about the file, not that it
  already held the content. So at most about 41% of the reads had a pointer, and a plan that held
  the facts (not just the paths) could remove part of them. The rest (59%) are files nobody
  listed.

## Skill file reads

- Writers read `gx-to-tickets/SKILL.md` 121 times (in 30 of 39 runs), 9.1K estimated tokens per
  read, plus `premises.md` 22 times. Carry cost $21.8, **4.1% of writer cost**.
- Main sessions read `gx-to-tickets` files 5 times per run median (SKILL.md 107 times in all, 20.8K
  estimated tokens per run over all files), carry cost $11.5, **9.7% of the main create-tickets
  cost**. Main also reads `verify-planning.md` (46), `quiz-format.md` (17) and `premises.md` (10).
- Together $33 (2.6% of the in-scope cost). The skill text is a modest direct cost. Its indirect
  cost (rules that send writers to read, lint and check) is not measured here.
- The skill is 37.2 KB (`SKILL.md`) plus 8.1 KB of linked files. `gx-to-spec/SKILL.md` is 4.6 KB.

## Commands that break repo rules

| Agent | Break | Count | Runs |
|---|---|---|---|
| main | `cd` then a runner (`go test`, `pnpm exec`, `vitest`, `tsc`, `gx check`) | 180 | 17 |
| writer | `cd` then a runner | 55 | 13 |
| main | bare `pnpm exec` | 26 | 6 |
| writer | bare `pnpm exec` | 18 | 3 |
| main | `npx` | 1 | 1 |
| writer | `npx` | 0 | 0 |
| writer | raw `go test` without proc-cap, not `-list` | 7 | 3 |
| writer | `go test -list` without proc-cap (lists names, runs nothing) | 79 | 13 |
| writer | `grep` instead of `rg` | 61 | 22 |
| writer | `find` instead of `fd` | 2 | 2 |
| other subagents | `cd` plus runner / bare `pnpm exec` | 39 / 14 | 10 / 3 |

No writer ran `npx` in these 39 runs (the `npx playwright test --list` case in the brief is from
another machine). The writers' common break is `cd` plus a runner (55 times) and bare `pnpm exec`
(18 times). Each costs a denied call and a retry, a few thousand tokens at most. Not a cost
driver.

## Cost per published ticket

A published ticket here is a ticket in `<epic>-impl` without a `parent`, not a
`verify-*` or `code-review` ticket (36 runs have a count; the median run has 18).

| Measure | median | p10 | p90 |
|---|---|---|---|
| Writers per ticket | $0.68 | $0.31 | $1.17 |
| Create-tickets (main + writers) per ticket | $0.81 | $0.46 | $1.46 |
| Spec through create-tickets per ticket | $1.79 | $1.17 | $2.49 |

Scaling with ticket count (writers are 3 in 35 of 39 runs, so the writer count has almost no
spread to read a trend from):

| Tickets | runs | writers $/ticket | create-tickets $/ticket | writer phase s | writer $ per writer |
|---|---|---|---|---|---|
| 0 to 19 | 21 | 0.56 | 0.78 | 463 | 2.86 |
| 20 to 27 | 10 | 0.73 | 0.89 | 718 | 5.25 |
| 28 to 35 | 3 | 0.74 | 0.83 | 751 | 8.02 |
| 36 or more | 2 | 0.70 | 0.81 | 3,671 | 7.14 |

- Writer cost rises $0.80 per ticket (r = 0.78). Per ticket it is flat above 20 tickets. Per
  writer it triples (2.86 to 8.02 dollars) because each writer carries more tickets in one
  growing context.
- The writer phase grows 49 s per ticket (r = 0.48).
- Writer count: 3 writers in 32 priced runs ($0.68 per ticket, 595 s), 4 writers in 3 runs ($0.60,
  748 s), 7 writers in 1 run ($0.73, 1,246 s). Too few runs to say more.

## Waste ranked by share of the in-scope cost ($1,296)

Categories overlap (a late call is also a read carry), so the shares do not add up.

1. **Writer calls above 150K context: $367, 28%.** The last half of every writer is where the money
   goes. A restart model puts the ceiling of the saving at about $157 (12% of the pipeline) for a
   150K limit.
2. **Opus review and re-review: $421, 32.5%.** The largest non-writer cost. Each does about 28
   rg and 9 sed -n commands on the code. They read in files that overlap little with the writers
   (review 8%, re-review 5% of writer reads). This is not shown to be waste, only the second
   biggest block.
3. **Read results carried by writers: about $398, 31% of the pipeline, 74% of writer cost.** Inside
   that:
   - repeated reads $140 (11%), of which cross-writer about $48 (4%);
   - reads a plan or draft named by path: 41% of repo-file reads;
   - reads of files the spec or a review already read: 20% of reads (30% of tokens).
4. **Startup context carried by every writer call: $65, 5%.** 34K tokens, versus 10K for a lean
   gx PTY worker in the triage benchmark. A lean start would save about 24K of the 34K, about $46
   (3.5% of the pipeline).
5. **Writer output: $99, 7.6%.** 18% of writer cost. Writers write 3.4 files and make 11 edits
   on scratch bodies each, then lint.
6. **Skill reads: $33, 2.6%** (writers $22, main $12).
7. **Spec subagent: $92, 7.1%.** Small next to the writers. It ran 1,622 rg commands and 730 sed -n
   slices over 60 dispatches.
8. **Rule-breaking commands: not measurable in tokens**, under 1% by any estimate.

Time: a writer's wall time is 88% model time. Fewer calls, not faster tools, is what shortens the
phase. Median time per response is 4.4 s, and a writer makes 46.

## What this means for the candidate ideas

Evidence only, no decisions. "Writers' reading" means repo-file reads, 7,104 in the sample.

- **Spec built for ticket writing (slices, files, seams, code facts in the spec).** The spec
  subagent is cheap ($2.11 plus $0.45 main per run, 10% of the pipeline) and already read 14% of
  the files the writers later read (18% of tokens). Spec plus reviews cover 20% of reads (30% of
  tokens), the main session 16% (24%). So there is a pool of about a fifth to a third of writer
  reading that someone already did. It only helps if the facts are written down: 41% of writer
  reads already had a path in the plan or draft output, which says the pointers exist but the
  content is not held. The gain depends on facts replacing reads, not on paths. Supported, with a
  ceiling of roughly 30% of writer read tokens.
- **One shared exploration (a code-facts file per slice).** Cross-writer repeats are 885 reads,
  about 9% of writer cost. Repeated setup files (`.ai/index.md` 118 reads, `CATALOG.md` 88,
  `GLOSSARY.md` 37) are a clear first target. The "file read 9 times" case is rare (4 files in 39
  runs). A shared file also adds a read to every writer, so it pays only if it replaces more than
  it costs. Supported for setup files and shared code, weaker as a whole design: the same-writer
  re-slicing (1,738 reads) is larger than the cross-writer part and a shared file does not stop it.
- **Writers grouped by code area.** It attacks the same 885 cross-writer reads (about 9% of writer
  cost) and also cuts the same-writer re-reads only if a writer touches fewer distinct files
  (48 per writer today). Most runs already use 3 writers. Weak on its own, cheap to combine with a
  shared exploration.
- **gx-launched lean workers with 5-minute cache.** The startup context is 34K tokens and costs
  $65 (5% of the pipeline), lean workers save about two thirds of it (about 3.5% of the
  pipeline). The 5-minute cache is no obstacle for writers: 3 of 6,438 gaps exceed 5 minutes and
  no writer used the 1-hour tier. A single writer working in sequence is worse on the numbers:
  late calls above 150K are already 68% of writer cost with 3 writers, and per-writer cost triples
  from 20 to 28 tickets. A sequential writer carries all tickets in one context. This arm needs
  fewer reads or a context reset to hold up. Lean start: small but sure. Single writer: not
  supported.
- **A small writer brief (planner rules and short writer rules, more checks in `gx tickets draft`
  and `publish`).** The skill file is 4.1% of writer cost and 9.7% of main create-tickets cost
  ($33 together, 2.6% of the pipeline). A shorter brief saves part of that, and the read of
  `SKILL.md` happens in 30 of 39 runs. The larger effect would come from rules that change
  behavior: lint-claims and test-name checks produce 440 `gx brief go-test` and 34 lint-claims
  calls, 63% of writer commands are exploration, and 11 edits per writer rework bodies. Direct
  saving is small. Indirect saving cannot be read from this data.
- **Progress reporting and rule-breaking fixes.** Progress does not change cost. Writers do not
  break the `npx` rule in this sample. The `cd` plus runner (55) and bare `pnpm exec` (18) breaks
  would need the facts to carry the exact commands. Their token cost is negligible.
- **Idea this data adds: keep writer context under about 150K.** Splitting the writers' work so no
  context passes 150K (more writers on fewer tickets each, or a reset after N tickets) attacks the
  largest block (68% of writer cost). The restart model gives 29% of writer cost as a ceiling.
  Per ticket the cost is flat above 20 tickets, so more small writers should cost about the same
  per ticket and finish sooner. No run in the sample used more than 4 writers except one with 7,
  so this is not measured directly.

## Not measured

- Codex runs of these steps: none exist on this machine.
- Quality of the tickets, and whether a cheaper variant would be no worse. That is the grading
  work in the map.
- Reads that wrote nothing into the final ticket (which reads mattered). The profile counts all
  reads as carried cost.
- File sizes are estimates from result size, not token counts per file.
- The person's time in the grilling steps beyond the wait gap, and the cost of the pre-spec map
  steps ($570 over 39 runs, outside the three steps).
- Which writer wrote how many tickets. Cost per ticket uses the run's ticket count divided over
  all writers.
- Live-tracker ticket counts only cover runs whose `<epic>-impl` store still exists (36 of 39).
