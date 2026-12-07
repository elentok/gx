## Problem Statement

A `gx-evolve` run (the Retro of one finished epic) costs about twice what it did before Nov 26. The median run with 3 or more subagents went from $2.35 (68 runs, Nov 7 to 25) to $4.71 (16 runs, Nov 26 to Dec 1) to $5.89 (18 runs, Dec 2 to 6). The weekly usage limit is tight, so the person pays for this in lost room for other work.

The extra spend is in the subagents, not the main session. The deep-readers (Sonnet) went from 4.9 to 11.6 tool calls each and from $0.19 to $0.34. The consultant (Opus) went from 11.6 to 38.4 calls and from $0.55 to $1.40. About 80% of the extra subagent spend is in turns that read outside the digests: skill and doc text, Go source, ticket files, the implementer's raw JSONL, the run log and git history. Before Nov 26 the deep-readers read the digests only.

What changed is the input, not the instructions. The skill text, the models and the code of `gx evolve inputs` did not change near Nov 26. The digests the subagents read are about 2.4x larger (median 57K to 136K characters), because the digested sessions are longer. Why larger digests make the readers search outside them is not known from the transcripts. A controlled replay would be needed to know, and the weekly limit does not allow one before shipping.

The brief given to the deep-readers has no "digest only" rule and no call cap. The consultant has no pinned brief and no limit on searching or verifying code. Each digest is written whole, with a 50-line cap on a tool result as the only size limit.

## Solution

Three changes, then a one-off proof after the merge.

1. Tighter instructions in the `gx-evolve` skill: a digest-only rule and a call cap for the deep-readers, and a pinned brief with a call cap for the consultant. The consultant dedupes from a pre-built follow-ups listing and never checks code.
2. Smaller digests: a set of cuts that lose no text the readers can use (lossless cuts), plus a 30-line cap on a tool result. Together they save about 26% of digest bytes and lose about 1.9% of the text that follow-ups quote (4 of 154 follow-ups lose one quoted span).
3. Fewer, better follow-ups: the consultant rates each finding. Real bugs and gaps are always filed, at most 1 useful idea is filed per run, and nits are not filed. This does not make a run cheaper. It cuts the work of fixing what a run files (today a mean of 5.4 follow-ups per run, about $0.48 each to fix).

After the merge, a one-off script over the real `gx-evolve` transcripts says whether the cost came down. The bar is a median run at or under $3.50, with new `bug` follow-ups per dollar not below the pre-Nov 26 level.

This is not a full return to $2.4. The best digest cut is worth about 12% of a run. The rest of the saving has to come from the readers no longer searching outside the digests. The $3.50 bar is an estimate, not a measurement, and the script reports the real median either way.

The proof covers the Claude path only. The skill text is shared with the Codex path, but only Claude transcripts are measured.

## User Stories

1. As the person paying for usage, I want the median `gx-evolve` run to cost at or under $3.50, so that a Retro does not eat the weekly limit.
2. As the person, I want the Retro to file as many new `bug` follow-ups per dollar as before Nov 26, so that cheaper does not mean emptier.
3. As the person, I want a one-off script that prices the `gx-evolve` runs after the merge from the Claude transcripts, so that I see the real median and not an estimate.
4. As the person, I want the script to deduplicate assistant messages by message id and request id and to price them with the repo's own pricing table, so that the numbers match how earlier weeks were measured.
5. As the person, I want the script to report the run count next to the median, so that I can tell a small sample from a real result.
6. As the person, I want the script to report the median even when the bar is missed, so that I learn how far off it is.
7. As the person, I want the script to compare new follow-ups per run and per dollar, split into `bug` and `idea`, before and after, so that a drop in findings shows up as a number.
8. As the person, I want the spec to say plainly that the script does not judge the quality of the follow-ups, so that I do not read a cost result as a quality result.
9. As the person, I want the proof to say it covers the Claude path only, so that I do not assume Codex Retros were measured.
10. As the person, I want the real runs after the merge to decide the result, so that no usage is spent on a replay before shipping.
11. As a deep-reader subagent, I want a rule to read only the digests I am handed, so that I do not search Go source, the run log or raw transcripts.
12. As a deep-reader subagent, I want to be allowed `gx tickets show` and a verb's `--help` as the only outside reads, so that I can look up a ticket id or a flag without breaking the rule.
13. As a deep-reader subagent, I want to say `Not read:` for anything I would have had to read outside the digests, so that a gap is stated and not hidden.
14. As a deep-reader subagent, I want a clear cap on tool calls, so that I know when to stop and write the report.
15. As the Retro main session, I want the brief for the deep-readers to carry the same rule and cap every time, so that the cost does not depend on how I word it.
16. As the Retro main session, I want the repeated lookups that readers keep doing moved into `gx evolve inputs` where that is cheap, so that no reader searches for what the table could print.
17. As the consultant subagent, I want a pinned brief in the skill, so that my scope does not change from run to run.
18. As the consultant subagent, I want to dedupe findings against a pre-built listing of existing follow-ups (title and `## Problem` line), so that I do not search the tracker myself.
19. As the consultant subagent, I want the rule that I never verify code, so that I do not read Go source to judge a finding.
20. As the consultant subagent, I want a cap on tool calls, so that triage does not run to dozens of calls.
21. As the consultant subagent, I want to answer `match: none` when the listing cannot settle a match, so that I do not go searching to settle it.
22. As the Retro main session, I want the follow-ups listing built before the consultant starts, so that the consultant needs no tracker reads.
23. As a deep-reader, I want each digest smaller, so that reading it costs less per call.
24. As a deep-reader, I want a tool result cut to 30 lines (the first 15 and the last 15, with an omitted-lines marker), so that long output does not fill the digest.
25. As a deep-reader, I want an error result cut by the same cap, so that one long error does not dominate a digest.
26. As a deep-reader, I want a result longer than 4,000 characters cut with its head and tail kept, so that a one-line result of huge width cannot pass the line cap.
27. As a deep-reader, I want a second `Read` of the same path with an identical body replaced by a short marker, so that I do not read the same file twice in one digest.
28. As a deep-reader, I want an `Edit` or `Write` result body replaced by a short marker, so that I do not read the harness's confirmation text.
29. As a deep-reader, I want an identical repeated result replaced by a short marker pointing to the first, so that a command rerun with the same output does not repeat.
30. As a deep-reader, I want a `Read` of a path whose body changed since the first `Read` kept whole, so that an edit between two reads does not hide a difference.
31. As a deep-reader, I want the tool call itself (its input) kept in every case, so that I still see what the agent ran, which is where most follow-up evidence sits.
32. As a deep-reader, I want an error result kept as an error result, so that the digest still shows where a session failed.
33. As a person who opens a transcript in the history or ticket views, I want the full result text I see today, so that a cut made for the Retro does not change what I read.
34. As the Retro main session, I want the digests of Codex sessions left as they are, so that this change does not reach the path that is not measured.
35. As the maintainer, I want the cuts to cover subagent digests the same way as main digests, so that one rule explains every digest file.
36. As the maintainer, I want secrets still redacted after the cuts, so that a cut never lets a secret through.
37. As the maintainer, I want the Retro findings kept comparable, so that the proof can compare new follow-ups per run before and after.
38. As a later reader of this Milestone, I want the choices that were not decided by the person marked as the implementer's choice, so that I know which numbers are open to change.
39. As the person, I want the consultant to rate each approved finding as a real bug or gap, a useful idea or a nit, by written rules, so that what gets filed does not depend on the mood of one run.
40. As the person, I want every real bug and gap filed, so that no cap hides a fault that keeps costing.
41. As the person, I want at most 1 useful idea filed per run, the one with the highest impact, so that the follow-ups list does not fill with ideas.
42. As the person, I want nits never filed, so that I do not triage them.
43. As the person, I want every finding that was held back listed under "Not filed" in the run's report with its reason, so that I can still see it.

## Implementation Decisions

### Scope and cause

- The cause is not proven. The transcripts show that searching outside the digests drives most of the extra spend, but no source shows what makes the readers start. This spec treats the fix as a bet that two changes bring the median down: tighter instructions and smaller digests. The post-merge script decides whether the bet held.
- The weekly limit is tight, so there is no replay before shipping. The correct fix would be proven by a replay first. A replay costs about $2 to $5 per old/new pair, and a 2x2 test (old or new brief, old or new digests, two runs per cell) needs several pairs. The person chose to ship and measure on real runs, and this spec records that choice.

### Evolve skill: deep-reader brief

- The deep-read brief gets a digest-only rule. A deep-reader reads only the digest files it is handed. It makes no other file read and no search.
- Allowed outside reads: `gx tickets show` (to look up a ticket id it meets) and a verb's `--help`. Anything else it would have needed is not read. The reader answers it on the closing `Not read:` line.
- The brief carries a cap on tool calls. The exact number is the implementer's choice. Start from the pre-Nov 26 level, where a deep-reader made about 5 to 7 calls and the cap was never an issue, and set the cap above that, such as 12. The cap counts reads of digest files too.
- The rule and the cap live in the brief text in the skill, so every run gets them and the main session does not reword them. The main session may still add flag rows and extra tasks, as it does today. It may not widen the reading rule.
- The deep-readers get no command to read a raw transcript chunk. They lose the skill and Go `file:line` references that Retro follow-ups sometimes quote (7% of the quoted spans) and may skip follow-ups that rested on them. The `bug`-follow-ups-per-dollar check in the proof is how that cost shows. Only 21% of the outside calls went to raw transcripts, so the loss is smaller than the saving.

### Evolve skill: consultant brief

- The skill pins a consultant brief. It names its inputs: the joined findings file, the report paths, and a pre-built follow-ups listing (title and `## Problem` line of each ticket the skill step lists today: the target follow-ups epics, their archives, and the open tickets that carry a category).
- The consultant dedupes from that listing only. It never reads Go source, skill text, run logs or raw transcripts to verify a finding. A finding is judged on the evidence the deep-readers quoted.
- When the listing cannot settle a match, the consultant answers `match: none`. The follow-up filing skill does its own dedupe afterwards, so a wrong `none` does not file a duplicate.
- The consultant brief carries a call cap. The exact number is the implementer's choice. Start from the pre-Nov 26 level of about 12 calls, and set the cap near it. The inputs are a small set of files, so the cap leaves room for reading them.
- Who builds the listing is the implementer's choice: the main session builds it from tracker reads before the consultant starts, or `gx evolve inputs` prints it. The listing must exist before the consultant starts, and the consultant never builds it.

### Follow-up rating and cap

- The consultant gives each approved finding one level, and the skill states the rules:
  - **Real bug or gap:** a concrete fault or gap in gx code, a skill or an agent doc, with quoted evidence of a cost (a refusal, a wrong output, a retry, a wait, a wrong number) and a clear fix.
  - **Useful idea:** a plausible rule, doc or tool change. The evidence shows friction but no failure, or the fix is a judgement call, or it matters mostly at scale.
  - **Nit:** a flaky test seen once with no cause, a duplicate of a tracked item, or a fault that costs less than one agent turn.
- The level is separate from the `category` (`bug` or `idea`), which stays as it is today.
- The existing approval bar stays. The level only decides what is filed among the approved findings.
- The rules cover every finding that goes through triage, the check rows, launch rows, verify-part findings and map flags included.
- Real bugs and gaps are all filed. Nits are not filed.
- At most 1 useful idea is filed per run. The consultant orders the useful ideas by impact, and the first one is filed.
- A finding that becomes a "seen again" entry on an existing follow-up files nothing new and does not count toward the cap. This also holds for nits and for ideas over the cap that have a match: the entry is still added. When the follow-up filing skill turns the first idea into a "seen again" entry or drops it, the next idea in the order is handed to it.
- A finding held back by these rules is listed under **Not filed** in the run's report, with the reason "nit" or "over the idea cap".
- The cap is fixed in the skill text. There is no new setting.

### Moving repeated lookups into `gx evolve inputs`

- The implementer may move a lookup that readers keep doing into `gx evolve inputs`, such as a column or a short block in the table. Which lookups is the implementer's choice, picked from what readers still ask for, as seen in the first runs after the merge or in the pre-merge transcripts. It is not required, and nothing in the proof depends on it.
- Any such addition follows the table's current form (the text table and the JSON output stay in step).

### Digest cuts (Claude path)

- Digests are the markdown the Claude transcript exporter renders, written whole per session and per subagent by `gx evolve inputs`. The cuts apply to these digests and to the subagent digests alike.
- The cuts apply only when `gx evolve inputs` writes a digest. The transcript views the person opens (the history view and the ticket row's transcript view) keep rendering full result text as they do today. The cuts are a mode of the renderer chosen by the digest writer, not a change of the renderer's default.
- Codex digests are not changed. The proof covers the Claude path only.
- The cuts, all applied:
  - A tool result (success or error) is cut to 30 lines, the first 15 and the last 15, with the current omitted-lines marker between them. Today the cap is 50 lines for a success and 100 for an error. Errors lose their larger allowance. The researcher measured this as one constant change: 18.8% of bytes saved, 1.0% of quoted spans lost.
  - A tool result longer than 4,000 characters is cut with its head and tail kept and an omitted-characters marker. This catches a few very wide lines the line cap misses. It is lossless in the researcher's measure (5.1% of bytes saved, no span lost). Whether head and tail halves are equal is the implementer's choice.
  - A `Read` result for a path already read earlier in the same digest, with an identical body, is replaced by a one-line marker that names the path and says the body is the same as the earlier read. 1.9% of bytes saved. A later `Read` of the same path whose body differs is kept whole, because that difference is the evidence.
  - An `Edit` or `Write` result body is replaced by a one-line marker. The tool call's input stays. 2.1% of bytes saved.
  - Any other tool result that is identical to an earlier result in the same digest is replaced by a marker that points to the first. 0.2% of bytes saved.
- The expected total is about 26% of digest bytes saved, with about 1.9% of quoted spans lost. This measure comes from the researcher's work on digests from Dec 3 to 6. No cut digest has been through a Retro, so the loss figure is a lower bound: 43% of the quoted spans match no digest at all (paraphrases, derived numbers, skill and Go references).
- Not shipped: a 10-line cap (43.8% saved but 6.3% of spans lost, and 6 follow-ups lose all digest evidence), skipping subagent digests (5.3% lost), dropping `Read` bodies (1.9% lost), and dropping thinking (0.1%, not worth a rule).
- The order of cuts and the exact wording of a marker are the implementer's choice. A marker is plain text. No code that reads a digest matches or parses it.
- A cut never changes redaction. Secrets are still replaced by `[redacted]` after rendering, as now, so a cut text cannot let a secret through.
- A cut helps cost directly, because the Sonnet deep-readers pull digest text through `Read` and pay about $0.145 to $0.156 per 100K characters pulled. Digest reads are about 22% of a mean run (about $1.14 of $5.11). The researcher estimates that the full bundle saves about $0.62 per run, 12% of a run. This alone does not bring the median to $2.4.

### Proof script

- A one-off script, not part of the product binary. Where it lives is the implementer's choice, and it is not wired into the build or CI. It runs after the change is merged, over the real transcripts on disk.
- Input: the Claude transcripts of `gx-evolve` runs (the main session and its subagents), after the merge date, with 3 or more subagents.
- It deduplicates assistant messages by message id and request id, and prices them with the repo's pricing table. It does not use `token-ledger.json`, which is not reliable for week-over-week comparison.
- It prints: the run count, the median cost per run, the median per run split into main session, deep-readers and consultant, the median tool calls per deep-reader and per consultant, the number of outside-digest reads (calls that touch Go source, run-log or raw JSONL), and new follow-ups per run and per dollar, split into `bug` and `idea` by the follow-up's `category`.
- The same script run over Nov 7 to 25 gives the pre-Nov 26 baseline with the same definitions. The script computes the baseline with its own definition of "new follow-up" and prints both windows. The definition must be the same on both sides.
- The bar: the median cost at or under $3.50, and new `bug` follow-ups per dollar not below the baseline. Ideas are left out of the bar because the cap lowers their number on purpose. The `category` is not the consultant's level: 36 of the last 50 `bug` follow-ups were rated real. The $3.50 is the estimate of the agent that shaped this Milestone, not a measure. The script reports the real median whether or not the bar is met.
- A sample with fewer than 10 runs is reported as too small to judge. Ten is the implementer's choice.
- The script judges cost and the count of follow-ups. It does not judge their quality. A drop in `bug` follow-ups per dollar is the signal that the digest-only rule lost findings. A person reads the follow-ups to decide whether the loss matters.
- The output is saved to the ticket that runs the script, so the result survives the session.

### Sample texts

No stored mock has a sample element. This block does not apply.

## Testing Decisions

- A good test checks what a caller sees: the digest files that `gx evolve inputs` writes, and the text of the skill the helpers receive. It does not check the exporter's internal helpers or the order of the cuts.
- Seam 1: the `gx evolve inputs` command, driven through its existing fixture (a fixture epic with a transcript on disk). The test writes a transcript with the cases from the cuts list, runs the verb, reads the written digest files, and asserts on them. Reason: this is the highest existing seam. It covers the exporter's digest mode, the writer and the redaction in one run, and the repo already tests the verb this way.
- Cases for seam 1: a result of 31 or more lines is cut to 15 and 15 with a marker; a result of exactly 30 lines is not cut; an error result of 60 lines is cut; a single 5,000-character line is cut with head and tail; a second `Read` of the same path with the same body is a marker, and with a changed body is kept; an `Edit` result body is a marker and its input stays; two identical `Bash` results become one body and one marker; a secret in a cut-away part and in a kept part is not in the file; a subagent digest gets the same cuts.
- Seam 2: the transcript exporter's default render, through its existing tests. Reason: story 33 must hold. The existing tests stay unchanged, and a new test asserts that the default render still keeps 50 lines for a success and 100 for an error. This is the one existing seam that sees the default, so it is a second seam only for that reason.
- No test for the skill text brief wording. The skill is prose read by an agent. The verification step reads it, and the post-merge script measures its effect.
- No test for the proof script. It is a one-off that is judged by its output on real data.
- Prior art: the existing tests of `gx evolve inputs` (a fixture epic, then a run of the verb and an assertion on its table or files), and the exporter's own tests for the line cap, head and tail, and the larger error cap.

## Verification

Stories 1 to 10 (the proof, after the merge):

- Flow-catalog flows: none. There is no web change.
- CLI checks: run the proof script over the `gx-evolve` runs after the merge. Expected: it prints the run count, the median cost, the split by main, deep-readers and consultant, the median calls per helper, the outside-digest reads, and new `bug` and `idea` follow-ups per run and per dollar, for the after window and for the Nov 7 to 25 baseline window. Verify the median is at or under $3.50 and that `bug` follow-ups per dollar is not below the baseline. When a bar is missed, verify the script still prints the real numbers and says which bar failed. With fewer than 10 runs it says the sample is too small. The check needs finished `gx-evolve` runs after the merge, so it runs once enough exist, and not in the same window as the build.
- New flows or scenarios to write: the proof script itself, run on real data. No fixture scenario.

Stories 11 to 22 (the instructions):

- Flow-catalog flows: none.
- CLI checks: read the skill's deep-read brief and its consultant brief. Verify the brief has the digest-only rule, the allowed outside reads (`gx tickets show` and a verb's `--help`), the `Not read:` line, a call cap, and no raw-chunk command. Verify the consultant brief names the joined file, the report paths and the pre-built listing, forbids code checks, says `match: none` when the listing cannot settle a match, and has a call cap. Verify the listing is built before the consultant starts. In one real run after the merge, count the reads that go outside the digests with the proof script, and verify the deep-readers made none apart from the allowed ones.
- New flows or scenarios to write: none.

Stories 23 to 36 (the digests):

- Flow-catalog flows: none.
- CLI checks: on a temporary gx server with a fixture epic whose transcript holds a 100-line `Bash` result, a 100-line error result, a 5,000-character line, a repeated `Read`, an `Edit` result and a repeated identical result, run `gx evolve inputs <epic>` and open the digest files it lists. Verify the long results are 15 lines, the omitted-lines marker and 15 lines. Verify the wide line is cut with head and tail. Verify the repeated `Read` and the `Edit` result and the repeated result are markers while the first `Read` is whole. Verify every tool call input is intact. Verify the secret value from the config is `[redacted]`. Verify a digest for a Codex session is unchanged. Open the same transcript in the history view and verify it still shows 50 lines of a success and 100 of an error.
- New flows or scenarios to write: a fixture transcript with the cases above, used by the seam 1 test and by this check.

Stories 37 and 38:

- Flow-catalog flows: none.
- CLI checks: read the spec and verify that each value the person did not decide (call caps, the 10-run minimum, marker wording, the listing builder, the lookups moved into the inputs verb, the script's location) is marked as the implementer's choice.
- New flows or scenarios to write: none.

Stories 39 to 43 (the rating and the cap):

- Flow-catalog flows: none.
- CLI checks: read the skill's triage and filing steps. Verify they state the three levels with their rules, file every real bug and gap, file no nit, file at most 1 useful idea per run in the consultant's impact order, keep "seen again" entries outside the cap, and list each held finding under **Not filed** with "nit" or "over the idea cap". In one real run after the merge, read the run's report and its consultant file: verify each approved finding has a level, every real bug and gap with no match became a follow-up, at most 1 new follow-up came from a useful idea, none came from a nit, and the held ones are under **Not filed**.
- New flows or scenarios to write: none.

## Out of Scope

- The Codex path: its digests, and measuring its Retros.
- A replay of an old and a new `gx evolve` (a 2x2 test) before shipping.
- A command that gives the deep-readers raw transcript chunks.
- Judging follow-up quality. The proof counts follow-ups and costs, and a person reads them.
- The other Agent groups that grew since Nov 26 (`gx-code-review`, `gx-merge`, interactive sessions), the Stats page and the weekly alert. They are other Milestones of the Initiative.
- Skipping subagent digests, a 10-line cap, dropping `Read` bodies, dropping thinking.
- Changing the deep-read cap (`evolve.deep-read-cap`, still 8) or the models of the helpers. Haiku deep-readers were tested and found too few of the real bugs, so they stay on Sonnet. A Sonnet consultant was not tested.
- Finding the trigger for the outside searching beyond what the transcripts showed.

## Further Notes

- Median run with 3 or more subagents: $2.35 over 68 runs, then $4.71 over 16 runs, then $5.89 over 18 runs. In the band of epics of the same size (about 8 flagged tickets) it was $2.30 over 24 runs and then $4.92 over 6 runs, which is a small group.
- The first run after the step was on Nov 26 at 14:09. Claude Code moved from 2.1.331 to 2.1.332 on Nov 25, and the first run on 2.1.332 cost $2.54, so the version does not explain the step.
- At equal digest size the readers still make about twice the tool calls (after the step: 5 to 9 calls on digests of 60K to 150K characters, 6 to 13 above 150K). So larger digests alone are not the whole cause.
- The research is on the branches `research/evolve-deepread-cost-cause` and `research/evolve-digest-safe-cuts`. Their probe commands re-run the measures.
- The Person's wish: cut the cost, and lose little. The median need not return to $2.4.
- The rating levels and the follow-up numbers come from the branch `research/evolve-value-and-cheaper-design`: the last 100 evolve follow-ups rated 40 real bugs or gaps, 50 useful ideas and 10 nits, by one rater.
- The Haiku test is on the branch `research/evolve-haiku-deepread-probe`: on the same digests, Haiku deep-readers found 5 of 12 real bugs that a script or one judgement can find (8 with partial matches), Sonnet 11. The bar was 80%.
