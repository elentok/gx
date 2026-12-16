## Problem Statement

A `gx-evolve` run (the Retro of one finished epic) costs about twice what it did before Nov 26. The median run with 3 or more subagents went from $2.35 (68 runs, Nov 7 to 25) to $4.71 (16 runs, Nov 26 to Dec 1) to $5.89 (18 runs, Dec 2 to 6). The weekly usage limit is tight, so the person pays for this in lost room for other work.

The extra spend is in the subagents, not the main session. The deep-readers (Sonnet) went from 4.9 to 11.6 tool calls each and from $0.19 to $0.34. The consultant (Opus) went from 11.6 to 38.4 calls and from $0.55 to $1.40. About 80% of the extra subagent spend is in turns that read outside the digests: skill and doc text, Go source, ticket files, the implementer's raw JSONL, the run log and git history. Before Nov 26 the deep-readers read the digests only.

What changed is the input, not the instructions. The skill text, the models and the code of `gx evolve inputs` did not change near Nov 26. The digest text the subagents read is about 2.4x larger (median 57K to 136K characters per deep-reader). Only part of this is explained: an implement session holds about 30% more digest text than before, mostly more file reads, and a code-review session starts more subagents. Why larger digests make the readers search outside them is not known from the transcripts. A controlled replay would be needed to know, and the weekly limit does not allow one before shipping.

The brief given to the deep-readers has no "digest only" rule and no call cap. The consultant has no pinned brief and no limit on searching or verifying code. Each Claude digest is written whole, with a line cap on a tool result as the only size limit (50 lines, 100 for an error).

Two related faults. A Codex digest holds message text only, so a reader limited to digests cannot see what a Codex session ran. The skill also says that a `huh-cluster` row's digest holds the skill text, and a Claude digest does not.

## Solution

Three changes.

1. Tighter instructions in the `gx-evolve` skill: a digest-only rule and a call cap for the deep-readers, and a pinned brief with a call cap for the consultant. The follow-up search ranks its hits by relevance, and the consultant judges the 10 best candidates of each finding. The consultant never checks code.
2. Smaller digests: a set of cuts that lose no text the readers can use (lossless cuts), plus a 30-line cap on a tool result. Together they save about 26% of digest bytes and lose about 1.9% of the text that follow-ups quote (4 of 154 follow-ups lose one quoted span).
3. Fewer, better follow-ups: the consultant rates each finding. Real bugs and gaps are always filed, at most 1 useful idea is filed per run, and nits are not filed. This does not make a run cheaper. It cuts the work of fixing what a run files (today a mean of 5.4 follow-ups per run, about $0.48 each to fix).

This Design does not measure the result. A later Milestone of the Initiative (`cost-per-run-warning`) shows each Agent group's average cost per session on the Stats page. The person compares the `gx-evolve` average there with the Nov 14 to 21 level.

A full return to $2.4 is not expected. The best digest cut is worth about 12% of a run. The rest of the saving has to come from the readers no longer searching outside the digests, and that is not tested.

Codex digests change too: they gain the commands a session ran and their results, with cuts. This makes them bigger. It is the price of the digest-only rule on Codex sessions. The skill text is shared by both paths.

## User Stories

Stories 1 to 10 and 37 were about a one-off proof script. They were removed in review. The numbers of the other stories are kept.

11. As a deep-reader subagent, I want a rule to read only the digests I am handed, so that I do not search Go source, the run log or raw transcripts.
12. As a deep-reader subagent, I want to be allowed `gx tickets show` and a verb's `--help` as the only outside reads, so that I can look up a ticket id or a flag without breaking the rule.
13. As a deep-reader subagent, I want to say `Not read:` for anything I would have had to read outside the digests, so that a gap is stated and not hidden.
14. As a deep-reader subagent, I want a clear cap on tool calls, so that I know when to stop and write the report.
15. As the Retro main session, I want the brief for the deep-readers to carry the same rule and cap every time, so that the cost does not depend on how I word it.
16. (Removed in review.)
17. As the consultant subagent, I want a pinned brief in the skill, so that my scope does not change from run to run.
18. As the consultant subagent, I want the possible duplicates of each finding handed to me, so that I do not read all follow-ups or search the tracker.
19. As the consultant subagent, I want the rule that I never verify code, so that I do not read Go source to judge a finding.
20. As the consultant subagent, I want a cap on tool calls, so that triage does not run to dozens of calls.
21. As the consultant subagent, I want to answer `match: none` when the candidates cannot settle a match, so that I do not go searching to settle it.
22. As the Retro main session, I want one command that writes the candidates of every finding to a file before the consultant starts, so that neither I nor the consultant reads the tracker.
47. As the person, I want `gx tickets follow-up search` to rank its hits by relevance, archive included, so that an old duplicate is found without a model reading all follow-ups.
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
34. As a deep-reader, I want a Codex digest to hold the commands the session ran and their results, so that I can see what it did while I read digests only.
35. As the maintainer, I want the cuts to cover subagent digests the same way as main digests, so that one rule explains every digest file.
36. As the maintainer, I want secrets still redacted after the cuts, so that a cut never lets a secret through.
38. As a later reader of this Milestone, I want the choices that were not decided by the person marked as the implementer's choice, so that I know which numbers are open to change.
39. As the person, I want the consultant to rate each approved finding as a real bug or gap, a useful idea or a nit, by written rules, so that what gets filed does not depend on the mood of one run.
40. As the person, I want every real bug and gap filed, so that no cap hides a fault that keeps costing.
41. As the person, I want at most 1 useful idea filed per run, the one with the highest impact, so that the follow-ups list does not fill with ideas.
42. As the person, I want nits never filed, so that I do not triage them.
43. As the person, I want every finding that was held back listed under "Not filed" in the run's report with its reason, so that I can still see it.
44. As a deep-reader, I want Codex results cut and secrets removed as in Claude digests, so that the new text does not fill the digest or leak a secret.
45. As a deep-reader, I want a skill that a Codex session loaded shown as one line with the skill's name, so that I know which skill ran without reading its text.
46. As a deep-reader of a `huh-cluster` row, I want the skill to say that my digest names the skills used and does not hold their text, so that I report the question and the skill names and do not look for text that is not there.

## Implementation Decisions

### Scope and cause

- The cause is not proven. The transcripts show that searching outside the digests drives most of the extra spend, but no source shows what makes the readers start. This spec treats the fix as a bet that two changes bring the median down: tighter instructions and smaller digests.
- The weekly limit is tight, so there is no replay before shipping. The correct fix would be proven by a replay first. A replay costs about $2 to $5 per old/new pair, and a 2x2 test (old or new brief, old or new digests, two runs per cell) needs several pairs.
- There is no proof script either. The person chose to ship and to read the result on the Stats page once the `cost-per-run-warning` Milestone has built it. Until then the bet is unproven. The Stats page shows cost, not whether a cheaper run finds fewer bugs.

### Evolve skill: deep-reader brief

- The deep-read brief gets a digest-only rule. A deep-reader reads only the digest files it is handed. It makes no other file read and no search.
- Allowed outside reads: `gx tickets show` (to look up a ticket id it meets) and a verb's `--help`. Anything else it would have needed is not read. The reader answers it on the closing `Not read:` line.
- The brief carries a cap on tool calls: the reads needed for every digest part the reader is handed, plus a fixed allowance for other calls. The allowance is the implementer's choice, about 6. So the cap never blocks a handed digest. At the cap, the reader writes its report and lists the rest on `Not read:`.
- The rule and the cap live in the brief text in the skill, so every run gets them and the main session does not reword them. The main session may still add flag rows and extra tasks, as it does today. It may not widen the reading rule.
- The deep-readers get no command to read a raw transcript chunk. They lose the skill and Go `file:line` references that Retro follow-ups sometimes quote (7% of the quoted spans) and may skip follow-ups that rested on them. Nothing in this Design measures that loss. Only 21% of the outside calls went to raw transcripts, so the loss is smaller than the saving.

### Evolve skill: `huh-cluster` rows

- The sentence "that row's digest holds the skill text that wrote it" is replaced. The new text says that the digest names the skills the session used and does not hold their full text, and that the reader reports the Huh? question with those skill names.
- A Claude digest already names them: it keeps every tool call input (a skill call, a read of a `SKILL.md` file) and slash commands that have arguments. The Claude exporter needs no change for this.
- The follow-up carries the question, the skill names and the session id (the Source already holds session ids). The agent that fixes it reads the current skill. The session log holds the exact text for as long as the log is kept.
- No gx version is stored. Skills are installed as their own copies, so a gx version does not say which skill text ran.

### Evolve skill: consultant brief

- The skill pins a consultant brief. It names its inputs: the joined findings file and the candidates file of the duplicate search (below). The consultant is not handed the deep-readers' report files, because the joined file already holds the quoted evidence.
- The consultant dedupes from the candidates only. It never reads Go source, skill text, run logs or raw transcripts to verify a finding. A finding is judged on the evidence the deep-readers quoted.
- When the candidates cannot settle a match, the consultant answers `match: none`. The `gx-evolve` skill passes a match to the follow-up filing skill only when it is a ticket address. The filing skill skips its search when it is handed `match: none`, so `gx-evolve` hands it no match instead. The filing skill then does its own dedupe, and a wrong `none` does not file a duplicate.
- The consultant brief carries a call cap: the reads needed for its input files, plus a fixed allowance for other calls (the implementer's choice, about 6). At the cap, it writes its result and lists what it did not read.

### Duplicate search

- `gx tickets follow-up search` ranks its hits by relevance. The score is BM25 (k1 1.2, b 0.75) over the title and the whole ticket body, so a rare shared word counts more than a common one. Today it matches any word in the title or `## Problem`, and prints archived hits newest first.
- The default output keeps its groups (open, `test-health`, archived), its limit of 10 per group and `--all`. Each group is ranked by the score. In the `test-health` group, a hit on the test's name still comes first.
- A candidates form serves a caller that judges from the output alone. It reads one query per finding from a file and writes, for each query, the 10 best hits across all groups. Each hit has the address, the status, the title, the close reason of an archived hit and the first line of `## Problem`. Flag names and the query file format are the implementer's choice.
- The `gx-evolve` skill, after the findings are joined and before the consultant starts, writes one query per finding with the finding's full text, and runs the candidates form once for each target project (`gx` and the epic's project). Each run writes its result to its own file in the run's folder. The main session does not read it.
- Matching is by whole word, so "disk" no longer finds "disks". A `test-health` test name still matches inside a longer word. A word that repeats in a query counts each time, as in the test.
- The search covers the tickets it covers today: the project's follow-ups, their archive and `test-health`. A follow-up that was moved to another epic is still found, through its archived original that names where it went.
- No model searches. The choice rests on a test with 30 real repeat findings: this score put the right ticket in the top 10 for 24, today's default output shows it for 9, and a Haiku helper found it for 20. The test findings were written by agents that had seen the ticket, which helps word search. The test also removed "seen again" notes from the tickets and searched a somewhat larger set, so 24 is a guide and not a promise for the shipped command.
- The follow-up filing skill uses the same command, so its dedupe gets the ranking too. Its text about the order of hits changes to match.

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

### Digest cuts (Claude path)

- Digests are the markdown the Claude transcript exporter renders, written whole per session and per subagent by `gx evolve inputs`. The cuts apply to these digests and to the subagent digests alike.
- The cuts apply only when `gx evolve inputs` writes a digest. The transcript views the person opens (the history view and the ticket row's transcript view) keep rendering full result text as they do today. The cuts are a mode of the renderer chosen by the digest writer, not a change of the renderer's default.
- A session read from gx's native agent log is rendered by the same Claude exporter, so its digest gets the same cuts. Digest mode is an option on the session lookup that only the digest writer sets, because the ticket transcript view shares that lookup.
- Codex digests are rendered by their own exporter. See "Codex digests" below.
- A repeated result is judged on its full text, before any cap. Two results that differ only in a part a cap would drop are not the same.
- The cuts, all applied:
  - A tool result (success or error) is cut to 30 lines, the first 15 and the last 15, with the current omitted-lines marker between them. Today the cap is 50 lines for a success and 100 for an error. Errors lose their larger allowance. The researcher measured this as one constant change: 18.8% of bytes saved, 1.0% of quoted spans lost.
  - A tool result longer than 4,000 characters is cut with its head and tail kept and an omitted-characters marker. This catches a few very wide lines the line cap misses. It is lossless in the researcher's measure (5.1% of bytes saved, no span lost). Whether head and tail halves are equal is the implementer's choice.
  - A `Read` result for a path already read earlier in the same digest, with an identical body, is replaced by a one-line marker that names the path and says the body is the same as the earlier read. 1.9% of bytes saved. A later `Read` of the same path whose body differs is kept whole, because that difference is the evidence.
  - A successful `Edit` or `Write` result body is replaced by a one-line marker. The tool call's input stays. A failed one keeps its error text. 2.1% of bytes saved.
  - Any other tool result that is identical to an earlier result in the same digest is replaced by a marker that points to the first. A repeat is shown again when the earlier result has no line of its own to quote. 0.2% of bytes saved.
- The expected total is about 26% of digest bytes saved, with about 1.9% of quoted spans lost. This measure comes from the researcher's work on digests from Dec 3 to 6. No cut digest has been through a Retro, so the loss figure is a lower bound: 43% of the quoted spans match no digest at all (paraphrases, derived numbers, skill and Go references).
- Not shipped: a 10-line cap (43.8% saved but 6.3% of spans lost, and 6 follow-ups lose all digest evidence), skipping subagent digests (5.3% lost), dropping `Read` bodies (1.9% lost), and dropping thinking (0.1%, not worth a rule).
- The order of cuts and the exact wording of a marker are the implementer's choice. A marker is plain text. No code that reads a digest matches or parses it.
- Digest mode takes the redactor and replaces secrets in a result's text before any cut. A cut after rendering could split a secret, and the replacer would then miss the half that is left. The writer still redacts the whole rendered digest, as now.
- A cut helps cost directly, because the Sonnet deep-readers pull digest text through `Read` and pay about $0.145 to $0.156 per 100K characters pulled. Digest reads are about 22% of a mean run (about $1.14 of $5.11). The researcher estimates that the full bundle saves about $0.62 per run, 12% of a run. This alone does not bring the median to $2.4.

### Codex digests

- Today the Codex exporter renders user and assistant message text only. In digest mode it also renders each tool call with its input and its result. A Codex rollout records them as `custom_tool_call` (mostly `exec`) and `function_call` items, each with a matching `_output` item.
- Digest mode is the same option on the session lookup as for Claude. The transcript views keep showing message text only.
- An `exec` result can hold a JSON object whose `output` field has the command's output with escaped newlines. In the rollouts on disk, that object sits in a text item of an output array. The digest renders the field as real lines, with the exit code, so that the line cap works on it. Any other text result is rendered as it is. A non-text output item, such as an image, is shown as one `(<type> omitted)` line.
- A chunk id and a wall time change on every run, so an `exec` result with them would never match an earlier one. The digest leaves them out, and a repeat is judged on the output, the exit code and the script status.
- Results get the 30-line cap, the 4,000-character cap and the marker for an identical repeated result. Secrets are replaced before any cut. Tool call inputs are kept whole.
- Codex has no `Read`, `Edit` or `Write` tool, so the markers for those do not apply.
- A user message that is a loaded skill (it starts with `<skill>` and holds a `<name>`) is rendered as one line with that name. This applies in digest mode only.
- The size of a Codex digest with commands in it is not measured. The cost figures in this spec come from Claude digests.

### Sample texts

No stored mock has a sample element. This block does not apply.

## Testing Decisions

- A good test checks what a caller sees: the digest files that `gx evolve inputs` writes, and the text of the skill the helpers receive. It does not check the exporter's internal helpers or the order of the cuts.
- Seam 1: the `gx evolve inputs` command, driven through its existing fixture (a fixture epic with a transcript on disk). The test writes a transcript with the cases from the cuts list, runs the verb, reads the written digest files, and asserts on them. Reason: this is the highest existing seam. It covers the exporter's digest mode, the writer and the redaction in one run, and the repo already tests the verb this way.
- Cases for seam 1: a result of 31 or more lines is cut to 15 and 15 with a marker; a result of exactly 30 lines is not cut; an error result of 60 lines is cut; a single 5,000-character line is cut with head and tail; a second `Read` of the same path with the same body is a marker, and with a changed body is kept; an `Edit` result body is a marker and its input stays; two identical `Bash` results become one body and one marker; a secret in a cut-away part, in a kept part and across the 4,000-character cut leaves no trace in the file; a second `Read` that differs only in the middle of a long body is kept; a subagent digest gets the same cuts; a session read from the native agent log gets the same cuts; a Codex session's digest holds each command and its result, cuts a 100-line `exec` output wrapped in JSON, marks a repeated result, leaves no trace of a secret and shows a loaded skill as one line with its name.
- Seam 2: the transcript exporter's default render, through its existing tests. Reason: story 33 must hold. The existing tests stay unchanged, and a new test asserts that the default render still keeps 50 lines for a success and 100 for an error. This is the one existing seam that sees the default, so it is a second seam only for that reason. The same holds for Codex: a test asserts that the default Codex render still holds message text only.
- Seam 3: the `gx tickets follow-up search` command, through its existing tests. Cases: an old archived ticket with rare shared words ranks above newer ones with common words; a word found only outside title and `## Problem` matches; a `test-health` test-name hit stays first; the candidates form takes several queries from a file and prints at most 10 hits each with their `## Problem` line.
- No test for the skill text brief wording. The skill is prose read by an agent. The verification step reads it.
- Prior art: the existing tests of `gx evolve inputs` (a fixture epic, then a run of the verb and an assertion on its table or files), and the exporter's own tests for the line cap, head and tail, and the larger error cap.

## Verification

The instructions (stories 11 to 22, 47)

- Flow-catalog flows: none.
- CLI checks: read the skill's deep-read brief and its consultant brief. Verify the brief has the digest-only rule, the allowed outside reads (`gx tickets show` and a verb's `--help`), the `Not read:` line, a call cap, and no raw-chunk command. Verify both caps cover every handed file plus a fixed allowance, and say what to do at the cap. Verify the skill writes one query per joined finding and runs the candidates form of the follow-up search for each target project before the consultant. Verify the consultant brief names the joined file and the candidates file and no report paths, forbids code checks, and says `match: none` when the candidates cannot settle a match. Verify the filing step hands the filing skill a match only when it is a ticket address. On a fixture project with an old archived follow-up and more than 10 newer archived ones that share only common words, run the search with the old one's rare words and verify it prints first among the archived hits. Run the candidates form with a file of two queries and verify at most 10 hits each, with their `## Problem` line.
- New flows or scenarios to write: none.

The digests (stories 23 to 36)

- Flow-catalog flows: none.
- CLI checks: on a temporary gx server with a fixture epic whose transcript holds a 100-line `Bash` result, a 100-line error result, a 5,000-character line, a repeated `Read`, a second `Read` that differs only in the middle, an `Edit` result, a repeated identical result, a configured secret in a kept part, in a cut part and across the character cut, plus one native-log session and one Codex session, run `gx evolve inputs <epic>` and open the digest files it lists. Verify the long results are 15 lines, the omitted-lines marker and 15 lines. Verify the wide line is cut with head and tail. Verify the repeated `Read` and the `Edit` result and the repeated result are markers while the first `Read` is whole. Verify every tool call input is intact. Verify the secret value from the config is `[redacted]`. Verify the Codex digest holds each command and its result. Open the same transcript in the history view and verify it still shows 50 lines of a success and 100 of an error.
- New flows or scenarios to write: a fixture transcript with the cases above, used by the seam 1 test and by this check.

Codex digests (stories 44, 45)

- Flow-catalog flows: none.
- CLI checks: on a temporary gx server with a fixture epic that has a Codex session whose rollout holds a loaded `<skill>` message, an `exec` call with a 100-line output wrapped in JSON, the same call and output again, and a configured secret in a cut part of an output, run `gx evolve inputs <epic>` and open the Codex digest. Verify the long output is 15 lines, the omitted-lines marker and 15 lines. Verify the repeat is a marker. Verify the secret is absent. Verify the skill is one line with its name and none of its text.
- New flows or scenarios to write: a fixture Codex rollout with the cases above, used by the seam 1 test and by this check.

The huh-cluster text (story 46)

- Flow-catalog flows: none.
- CLI checks: read the skill's `huh-cluster` text. Verify it says the digest names the skills used and does not hold their full text, and tells the reader to report the question with those names.
- New flows or scenarios to write: none.

Open values (story 38)

- Flow-catalog flows: none.
- CLI checks: read the spec and verify that each value the person did not decide (call allowances, marker wording, the order of the cuts) is marked as the implementer's choice.
- New flows or scenarios to write: none.

The rating and the cap (stories 39 to 43)

- Flow-catalog flows: none.
- CLI checks: read the skill's triage and filing steps. Verify they state the three levels with their rules, file every real bug and gap, file no nit, file at most 1 useful idea per run in the consultant's impact order, keep "seen again" entries outside the cap, and list each held finding under **Not filed** with "nit" or "over the idea cap".
- New flows or scenarios to write: none.

## Self-decided design questions

- Does an error result keep its larger line allowance? No. One 30-line cap is simpler, and the research measured the two as one change.
- Does a digest read from the native agent log get the cuts? Yes. The same exporter renders it, so one rule explains every Claude digest.
- Which tickets does the candidates search cover? Those the search covers today. Archived originals already point to moved follow-ups.
- Is each group of the default search output ranked? Yes. One ranking rule is simpler than two.
- How are the call caps set? Every handed file plus about 6 other calls, so a cap never blocks the input.
- Does the consultant get the deep-readers' report files? No. The joined file already quotes their evidence.
- Is a secret redacted before or after a cut? Before, so a cut cannot split one.
- Is a repeated result compared before or after a cut? Before, so a difference in a dropped part is not lost.
- Does the 30-line cap run before or after the 4,000-character cut? The implementer's choice. Both caps hold either way.
- Is the JSON wrapper of a Codex `exec` result removed? Yes. Otherwise the output is one long line and the line cap does nothing.
- Which cuts apply to Codex? The two caps and the repeated-result marker. Codex has no `Read`, `Edit` or `Write` tool.
- Does the Codex history view change? No. Only digest mode adds commands and drops skill text.

## Out of Scope

- Measuring the result. There is no proof script. The `cost-per-run-warning` Milestone shows the average cost per session on the Stats page.
- Moving repeated lookups into `gx evolve inputs`. Revisit it once the cost is visible.
- A model that searches follow-ups for duplicates. Haiku was tested and found 20 of 30.
- Why implement sessions hold more digest text than before. Deferred to the `review-merge-cost` Milestone.
- Measuring Codex Retros or the size of the new Codex digests.
- Digests for Codex subagents. `gx evolve inputs` writes none today.
- A replay of an old and a new `gx evolve` (a 2x2 test) before shipping.
- A command that gives the deep-readers raw transcript chunks.
- Judging follow-up quality. A person reads the follow-ups.
- The other Agent groups that grew since Nov 26 (`gx-code-review`, `gx-merge`, interactive sessions), the Stats page and the weekly alert. They are other Milestones of the Initiative.
- Skipping subagent digests, a 10-line cap, dropping `Read` bodies, dropping thinking.
- Changing the deep-read cap (`evolve.deep-read-cap`, still 8) or the models of the helpers. Haiku deep-readers were tested and found too few of the real bugs, so they stay on Sonnet. A Sonnet consultant was not tested.
- Finding the trigger for the outside searching beyond what the transcripts showed.

## Further Notes

- The `huh-cluster` sentence fix was filed as `gx:follow-ups/1517` before it joined this Design. The ticket that makes the fix takes `from: gx:follow-ups/1517`, so publishing closes the follow-up as promoted.
- Median run with 3 or more subagents: $2.35 over 68 runs, then $4.71 over 16 runs, then $5.89 over 18 runs. In the band of epics of the same size (about 8 flagged tickets) it was $2.30 over 24 runs and then $4.92 over 6 runs, which is a small group.
- The first run after the step was on Nov 26 at 14:09. Claude Code moved from 2.1.331 to 2.1.332 on Nov 25, and the first run on 2.1.332 cost $2.54, so the version does not explain the step.
- At equal digest size the readers still make about twice the tool calls (after the step: 5 to 9 calls on digests of 60K to 150K characters, 6 to 13 above 150K). So larger digests alone are not the whole cause.
- The research is on the branches `research/evolve-deepread-cost-cause` and `research/evolve-digest-safe-cuts`. Their probe commands re-run the measures.
- Implement session length, measured in review from the transcripts on disk (Nov 7 to 25 against Dec 2 to 6, 2,152 and 775 sessions): median turns stayed at 22, mean tool calls went from 33 to 45, and mean digest-like text (replies, tool inputs, capped results) from about 50K to 66K characters, with `Read` results going from 5K to 14K. It is an approximation of a digest, not the digest files. Code-review sessions went from 4.3 to 7.6 subagents each.
- The Person's wish: cut the cost, and lose little. The median need not return to $2.4.
- The rating levels and the follow-up numbers come from the branch `research/evolve-value-and-cheaper-design`: the last 100 evolve follow-ups rated 40 real bugs or gaps, 50 useful ideas and 10 nits, by one rater.
- The Haiku test is on the branch `research/evolve-haiku-deepread-probe`: on the same digests, Haiku deep-readers found 5 of 12 real bugs that a script or one judgement can find (8 with partial matches), Sonnet 11. The bar was 80%.
