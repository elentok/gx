# Batch build benchmark

Ticket `gx:optimize-triage/12`. Run on 2026-11-30. Scripts and data are in `optimize-triage-12/`.

## Answer

One implementer for a batch of related small tickets is cheaper than one implementer per ticket, and
the judges found the code no worse. Batches of 2 and of 4 both pass the rule set before the run (at
least 15% cheaper per accepted follow-up, no new serious fault).

| Batch size | Cost per follow-up | Against singles | Accepted | Serious faults | Minor faults | Peak context |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | $0.333 | | 12 of 12 | 0 | 2 | 40K to 81K |
| 2 | $0.252 | 24% cheaper | 12 of 12 | 0 | 3 | 67K to 97K |
| 4 | $0.220 | 34% cheaper | 12 of 12 | 0 | 3 | 89K, 107K, 134K |

Cost is list price (input $2, 5-minute write $2.50, 1-hour write $4, read $0.10, output $10 per
million tokens). Every cache write in these runs was a 1-hour write.

## Decision

The person chose on 2026-11-30: a batch holds up to 4 tickets whose estimates add up to 40K at most.
Codex uses the same limit, without a measurement. The estimates are the ones written on today's
implement tickets.

## Setup

- 12 finished small tickets of `follow-ups-2026-11-27` (5K to 15K estimate), all from
  `main@79f581dbee34`, in three groups of 4: web hooks and mock tokens (18, 83, 121, 76), `gx brief`
  and `gx check` (12, 13, 14, 23), and Go and web duplication (40, 42, 43, 94). The third group is
  only loosely related. No ticket was swapped.
- 21 runs: 12 singles, 6 pairs, 3 batches of 4. Plus one probe (ticket 19).
- gx PTY runner, the server's implement launch arguments, installed `/gx-implement`,
  `claude-sonnet-5-5` at medium effort, 2 runs at once under `scripts/proc-cap`.
- Each run had its own repo (only the base commit's history), ticket store and gx state dir. This is
  stricter than the planned worktrees.
- Judges: one blind `claude-opus-5-5` judge per follow-up compared the three commits for it.

## Results

Ratios against singles, summed over the 12 follow-ups.

| Measure | Pairs | Batches of 4 |
| --- | --- | --- |
| List price | 0.76 | 0.66 |
| List price with cache reads at $0.20 | 0.78 | 0.71 |
| List price with a 13K larger first context (see Limits) | 0.72 | 0.60 |
| Cache writes | 0.67 | 0.50 |
| Cache reads | 0.86 | 0.93 |
| Output | 0.94 | 0.89 |
| Requests | 0.70 | 0.58 |
| Run time | 0.91 | 0.81 |

List price per group, against singles:

| Group | Pairs | Batch of 4 |
| --- | --- | --- |
| web | 0.91 | 0.69 |
| brief and check | 0.72 | 0.60 |
| duplication | 0.68 | 0.69 |

- All 21 runs finished. Every `gx check` run recorded in them passed. No run forked or started a
  subagent. Each batch made one commit per follow-up.
- The audit of tool calls found no edit or command that points at the live repo, ticket store or
  state dir.
- Ranked first by the judge: singles 4 times, pairs 5, batches of 4 three times. Several rows had
  byte-identical or near-identical production code in all three, so the ranking often rests on tests.

### Minor faults

- 83, sizes 1 and 4: the same debounce fault in `useFetched`.
- 76, sizes 2 and 4: a `:where(...)` test that cannot detect a wrong comma split.
- 13, size 4: two of the new test cases also pass on the old code.
- 14, size 1: the test writes a file and never stages it. Size 2: a loose substring check.
- 43, size 2: an optional key argument splits the key-choice rule.

The batch-only faults (13, 14, 43, 76) were checked by reading the diffs, not by running them. None
changes product behaviour.

## Context size is the limit

| Batch | Summed estimate | Peak context |
| --- | --- | --- |
| pairs | 18K to 27K | 67K to 97K |
| web, 4 | 36K | 89K |
| duplication, 4 | 47K | 134K |
| brief and check, 4 | 50K | 107K |

- Every batch with a summed estimate of 36K or less stayed at or under 97K.
- The duplication batch passed the 130K smart zone. 15 of its 34 requests were above 110K. A gx
  server interrupts there and makes the agent fork, which these runs did not have. Its cost is
  therefore lower than in production.
- `gx-implement` says to fork at 90K. Three runs went over it and none forked. Two of them
  (the duplication pair and batch) never ran `gx agent context-window`.

## Spend

- Claude: $11.51 list price ($9.84 for the probe and 21 runs, $1.67 for 12 judges). Stop line $35.
- Codex: none.
- Time: about 35 minutes of machine time.

## Limits

- One run per follow-up and size, so small gaps are noise.
- Small tickets only. Nothing here covers batching large ones.
- A first request here held 33K tokens. The saved production runs started at about 46K. The cause was
  not checked. A fresh repo path has no project memory, which is one difference. The 13K row in
  Results adds the gap back.
- The 12 singles cost $3.99 here and $3.41 in their saved runs. The skills and gx are newer.
- Judges could not run code or tests.
- Codex was not run.

## Files

- `prepare.py`, `driver.go.txt` (copy to `driver.go` to build), `run.sh`: build the run dirs and run them.
- `analyze.py` with `sim_price.py`: usage, audit and `runs.csv`.
- `judge.py`: judges. Their verdicts are in `judges.json`.
- `sim.py`, `sens.py`: the free model made before the run.
- The run dirs, with every commit, are in `~/gx-bbench` until someone deletes it.
