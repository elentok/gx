# Rubric calibration benchmark (optimize-triage/04)

Run on 2026-11-30. The question was whether the short sizing rubric, used with no multiplier, gives token estimates that one ratio per harness can calibrate.

## Decision

The person decided on 2026-11-30:

- Verify uses the compact sizing rubric on Claude and Codex.
- Workers give a plain estimate. gx multiplies it by the median ratio of real work to estimate, one ratio per harness. The ratios start at 1.49 (Claude) and 2.05 (Codex), then come from finished tickets. gx saves the plain estimate on each ticket.
- The grouping limit stays 45K, checked against corrected estimates.
- One short sizing file serves Verify and gx-to-tickets. The ticket-splitting rules stay in gx-to-tickets.
- Tickets written from a spec keep today's multiplier. Ticket writing does not multiply a corrected Triage estimate again.
- Codex stays at low effort, with rougher estimates accepted. The 13 remaining medium rows are not run.

## Result

The pass bar: multiply each estimate by one ratio per harness (the median of work / estimate). At least 70% of the results must be within 0.67x to 1.5x of the real work.

| Harness | Rows | Ratio | Within, calibrated | Leave-one-out | Within, raw | p25 / p75 | Correlation | Verdict |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Claude | 22 valid | 1.49 | 17/22 (77%) | 17/22 (77%) | 10/22 (45%) | 1.09 / 1.95 | 0.67 | Pass, narrowly |
| Claude | all 24 | 1.55 | 16/24 (67%) | 16/24 (67%) | 10/24 (42%) | 1.11 / 2.04 | 0.52 | Fail |
| Codex | 22 valid | 2.05 | 10/22 (45%) | 8/22 (36%) | 6/22 (27%) | 1.52 / 3.73 | 0.55 | Fail |
| Codex | all 24 | 2.50 | 9/24 (38%) | 6/24 (25%) | 6/24 (25%) | 1.56 / 3.99 | 0.50 | Fail |
| Codex medium | 9 of 22, stopped | 1.90 | 5/9 (56%) | 3/9 (33%) | 4/9 (44%) | 1.12 / 2.52 | 0.69 | No verdict |

- **Codex fails** on both row sets, by a wide margin.
- **Claude depends on two rows.** The bases of follow-ups 677 and 850 already held the fix. The run plan says to use another follow-up in that case, so the 22 valid rows are the main result. I found this after the runs, and Claude's answers on those two rows were 7.7x and 18.9x off. Treat the pass as weak.
- The margin is one row. 16 of 22 is the minimum pass.
- With each size band weighted by its share of the 124 candidates, Claude has 73% within on 22 rows and 68% on all 24. Codex has 45% and 41%.
- 4 of 22 Claude estimates and 5 of 22 Codex estimates are over 2x off after calibration.

### Codex at medium effort (partial)

A second approved run repeated the Codex arm with `model_reasoning_effort="medium"` on the 22 valid rows. The prompt, snapshots and sandbox were the same. I stopped it after 9 rows, because the projected use was over the 4.5% stop line. **There is no pass or fail result for medium effort.**

| Same 9 rows | Ratio | Within, calibrated | Leave-one-out | Within, raw | p25 / p75 | Correlation | Over 2x off |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Codex medium | 1.90 | 5/9 | 3/9 | 4/9 | 1.12 / 2.52 | 0.69 | 3/9 |
| Codex low | 1.97 | 4/9 | 4/9 | 3/9 | 1.39 / 3.78 | 0.56 | 2/9 |
| Claude | 1.18 | 6/9 | 4/9 | 5/9 | 0.79 / 1.51 | 0.77 | 1/9 |

- The 9 rows are not a fair sample. 6 are under 20K, 2 are 20K to 30K and 1 is 40K or more. None is 30K to 40K.
- 9 rows cannot tell low and medium apart. One row moves a share by 11 points.
- To pass on 22 rows, at least 11 of the 13 missing rows would need to be within the bar, if the ratio stayed at 1.90.

### Compared with the saved November 26 estimates

The old rubric was not run. These are the saved estimates for the same rows.

| Rows | Ratio | Within, calibrated | Leave-one-out | Within, raw | Correlation |
| --- | --- | --- | --- | --- | --- |
| 22 valid | 1.90 | 15/22 (68%) | 12/22 (55%) | 5/22 (23%) | 0.73 |
| all 24 | 1.90 | 17/24 (71%) | 13/24 (54%) | 6/24 (25%) | 0.73 |

The compact Claude estimates do not clearly beat them. They are closer before calibration and have a lower correlation with the work. The two runs saw different code.

### Size bands (22 valid rows)

Bands use the November 26 estimate. Each cell shows the median of work / estimate, its range, and the rows within the bar after the overall ratio.

| Band | Rows | Claude | Codex |
| --- | --- | --- | --- |
| under 20K | 6 | 0.91 (0.56 to 1.97), 3/6 | 1.78 (0.84 to 7.87), 3/6 |
| 20K to 30K | 6 | 1.35 (1.09 to 2.02), 6/6 | 1.63 (1.17 to 3.85), 1/6 |
| 30K to 40K | 5 | 2.09 (1.20 to 3.00), 4/5 | 3.24 (1.92 to 5.84), 2/5 |
| 40K and up | 5 | 1.60 (1.07 to 3.15), 4/5 | 2.13 (1.50 to 5.01), 4/5 |

Claude's ratio is not flat. In the smallest band the estimate is often higher than the work.

### Time and tokens per worker (22 valid rows, medians)

| Harness | Time | New input | Cached input | Output |
| --- | --- | --- | --- | --- |
| Claude | 28 s | 32K | 111K | 3.7K |
| Codex | 33 s | 31K | 88K | 1.0K |

On the 9 rows that ran at both efforts, the medians were these.

| Codex effort | Time | New input | Cached input | Output |
| --- | --- | --- | --- | --- |
| low | 29 s | 32K | 66K | 0.8K |
| medium | 40 s | 50K | 114K | 1.4K |

## Method

- **Rows.** 124 follow-ups of the November 26 Triage (`20261126T075537-6e5fd7`) have a saved estimate and a finished ticket. I took 6 per size band, evenly spaced after sorting by estimate. The choice did not use the real work.
- **Real work.** Peak context minus start-up prefix of the finished ticket. One of the 124 follow-ups was split over two tickets, and its work is the sum.
- **Code.** `git archive` of the ticket's `resolved_base`, with no `.git`. All 24 rows have the same base, `79f581dbe`, where the ready epic started.
- **Base check.** The script rejected a base that held a commit of the finished ticket. None did. This missed fixes made by other commits (rows 677 and 850).
- **Ticket text.** The follow-up as filed, without `Resolution`, `Decisions`, and entries dated November 26 or later.
- **History.** `git log` up to the base for the files the ticket cites, plus the cited commits that are older than the base.
- **Prompt.** The compact prompt of the paired benchmark. Two changes: every row needs an estimate, and "apply no multiplier or calibration" replaces the 1.4 rule. The exact text is `PROMPT` in `bench.py`.
- **Claude.** `claude-sonnet-5-5`, medium effort, headless `claude -p` with a JSON schema. Tools were Read, Grep and Glob. No user settings, MCP, skills or auto memory. Reads outside the row folder are denied, and a probe confirmed it.
- **Codex.** `gpt-6.2-sol`, low effort, `codex exec` with an output schema. A permission profile allowed reads of the row folder and system files only, with no network. A probe confirmed that the ticket store, `~/notes`, other checkouts and the network are blocked. User config, rules, apps, plugins, web search, subagents and skills were off.
- **Estimate parsing.** Codex often added a breakdown. The first number, the total, counts.
- **Checks on results.** No Claude tool call was denied or named a path outside its folder. No Codex command named the ticket store, the notes or another checkout.

## Rows

Ratio is work / estimate, before calibration. Rows marked (x) had the fix in their base. A dash in the medium columns means no medium run.

| Follow-up | Nov 26 estimate | Claude estimate | Codex estimate | Real work | Nov 26 ratio | Claude ratio | Codex ratio | Codex medium estimate | Codex medium ratio |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 779 | 5K | 8K | 2K | 15.7K | 3.15 | 1.97 | 7.87 | 3K | 5.25 |
| 681 | 10K | 12K | 6K | 9.5K | 0.95 | 0.79 | 1.58 | 5K | 1.90 |
| 846 | 10K | 25K | 10K | 13.9K | 1.39 | 0.56 | 1.39 | 18K | 0.77 |
| 692 | 15K | 25K | 13K | 25.6K | 1.71 | 1.03 | 1.97 | 12K | 2.14 |
| 749 | 15K | 35K | 28K | 23.6K | 1.57 | 0.67 | 0.84 | 28K | 0.84 |
| 830 | 15K | 30K | 12K | 45.4K | 3.03 | 1.51 | 3.78 | 18K | 2.52 |
| 734 | 20K | 35K | 44K | 51.6K | 2.58 | 1.47 | 1.17 | 46K | 1.12 |
| 821 | 20K | 30K | 26K | 33.7K | 1.68 | 1.12 | 1.29 | - | - |
| 667 | 25K | 30K | 26K | 32.6K | 1.30 | 1.09 | 1.25 | - | - |
| 736 | 25K | 35K | 12K | 42.6K | 1.71 | 1.22 | 3.55 | - | - |
| 805 | 25K | 35K | 16K | 61.7K | 2.47 | 1.76 | 3.85 | 22K | 2.80 |
| 835 | 25K | 45K | 46K | 90.8K | 3.63 | 2.02 | 1.97 | - | - |
| 677 (x) | 30K | 5K | 2K | 38.7K | 1.29 | 7.74 | 19.35 | - | - |
| 707 | 30K | 40K | 25K | 48K | 1.60 | 1.20 | 1.92 | - | - |
| 803 | 30K | 35K | 18K | 105.1K | 3.50 | 3.00 | 5.84 | - | - |
| 668 | 35K | 40K | 16K | 70.4K | 2.01 | 1.76 | 4.40 | - | - |
| 773 | 35K | 45K | 30K | 97.3K | 2.78 | 2.16 | 3.24 | - | - |
| 840 | 35K | 50K | 34K | 104.5K | 2.99 | 2.09 | 3.07 | - | - |
| 685 | 40K | 35K | 22K | 110.2K | 2.76 | 3.15 | 5.01 | - | - |
| 731 | 40K | 45K | 30K | 86K | 2.15 | 1.91 | 2.87 | - | - |
| 760 | 40K | 45K | 48K | 71.8K | 1.80 | 1.60 | 1.50 | - | - |
| 850 (x) | 40K | 5K | 12K | 94.3K | 2.36 | 18.86 | 7.86 | - | - |
| 806 | 45K | 45K | 25K | 53.2K | 1.18 | 1.18 | 2.13 | 38K | 1.40 |
| 752 | 70K | 90K | 58K | 96.7K | 1.38 | 1.07 | 1.67 | - | - |

## Spend

- **Claude.** $4.25 at list price, for 24 workers ($4.24) and one probe ($0.01). The plan expected about $8.
- **Codex.** The weekly limit went from 30% to 35% used, with 24 workers and two probes. No other Codex session ran during the workers. The plan expected 5% to 6%. `gx usage summary` still showed an older 26%.
- **Check after 3 workers per harness.** The projections were about $3.2 and at most about 8%, both under the stop limits.
- **Codex medium.** The weekly limit went from 35% to 37% used for 9 workers, with no other Codex session. The plan expected about 3% for 22. The reading is in whole percents, so the direct projection of about 4.9% is rough (about 2.5% to 7%). Medium used about 1.9 times the tokens of low on the same rows. From the low run's use, that projects to about 7% to 9%. No Claude workers ran.

## Faults and limits

Faults:

- Rows 677 and 850 had the fix in their base. For 677, `c7b5cf64d` had already brought the package under its line limit. For 850, `b6eed3abd` and later work had already covered the Triage page link in the e2e flows. I did not replace them, because that needed more than the 48 approved workers.
- I checked base code by hand only where a worker answered `fixed`. The other rows rely on the commit check. In row 736 Codex also answered `fixed`, but the base lacks the ticket's change, so the row stays.
- All 48 workers of the first run returned structured output on the first try. There were no retries.
- The first Codex probe blocked its own working folder. The profile was fixed before the workers ran.
- One Codex command in row 850 tried to list a `git` binary and the sandbox refused it. The command still exited normally.

- The medium run stopped at 9 of 22 rows for its usage limit. All 9 returned structured output on the first try, and no sandbox refusal or outside path appeared.

Limits:

- One Triage, one ready epic and one base commit. The base lacks the earlier tickets of the same epic, which the real implementer had.
- One run per row. The spread between runs is unknown.
- 22 rows is small. One row moves a share by about 5 points.
- The calibrated share fits and tests the ratio on the same rows. The leave-one-out column does not.
- All real work ran on Claude. The Codex ratio converts a Codex estimate into Claude work.
- Real work leaves out later tickets that fixed review findings.
- Row 677 keeps undated ticket text that may be newer than the filing.
- Workers read the repository's own agent guides from the snapshot. A probe showed that Claude did not load the user guide. For Codex, the short user `AGENTS.md` may have loaded.
- The Codex session files remain in `~/.codex/sessions`.

## Saved data findings

This section comes from `gx tickets show optimize-triage/04 --section Findings`. It was written before this run.

From saved data only, no new runs. "Work" is peak context minus start-up prefix, as `gx tickets calibration` counts it.

- 124 follow-ups of the November 26 Triage have a verdict estimate and a finished ticket. Work / estimate: p25 1.48, median 1.92, p75 2.42. Correlation 0.76. Published windows equal the verdict estimate (122 of 125).
- The ratio is flat across sizes: under 20K 1.95, 20-30K 1.82, 30-40K 1.94, 40K and up 1.94 (work median 84K).
- Held out (ratio from every other row, applied to the rest): 74-77% of estimates fall within 0.67x-1.5x of the work and 2-5% are over 2x off. Uncorrected: 24-26% within.
- Older Triages ran lower ratios (November 16: 1.09, November 21: 1.19, 15K median work or so), so one fixed number drifts.
- The default multiplier in gx-to-tickets was 0.83 until November 28 (commit 1e5222504), then 1.4. Which sizing text the November 26 workers used is not checked.
- November 29 Triage (current rubric, 1.4 rules) has a 30K median verdict estimate against 25K on November 26. Different rows, none finished.
- No finished ticket has a compact-rubric estimate. All joined tickets ran on Claude, so there is no Codex data.
- `triage.GroupLimitTokens` is 45K on the raw estimate. At a 1.9 ratio that is about 85K work, above the 60K split limit. Only 4 finished follow-up tickets came from groups.
- Paired benchmark and startup benchmark: compact raised Claude estimates (40/25/25K to 45/35/45K). Codex gave 8-14K for rows 1058 and 1059 with both rubrics.

## Files

Scripts and per-row numbers are in `docs/research/optimize-triage-04/`.

- `est.py` and `join.py` join saved estimates to finished tickets.
- `bench.py` builds the frozen inputs and runs the workers. `codex_medium` is the medium effort run.
- `analyze.py` prints the usage and the statistics, and writes `rows.csv`.

Raw replies stay local in `/private/tmp/gx-rubric-calib`.
