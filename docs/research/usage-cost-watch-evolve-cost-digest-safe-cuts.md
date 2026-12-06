# gx-evolve digests: which parts the helpers use and what each cut would save

Map ticket: `gx:usage-cost-watch-evolve-cost/03` (Digest safe cuts). Code read at `c744142c2`. Earlier findings: branch `research/evolve-deepread-cost-cause`, file `docs/research/usage-cost-watch-evolve-cost-deepread-cause.md`. Everything below is measured from Claude Code transcripts under `~/.claude/projects/` (deduplicated by message id and request id, priced with the `sonnet`/`opus` `5-5` rows of `ralphloop/metrics/pricing.go` lines 35 and 43) and from the digest files still on disk. No evolve run was replayed. `token-ledger.json` was not used. This note lists candidate cuts with size and risk. It picks none.

## Summary

- A digest is the Markdown that `claudehistory.ExportMarkdown` renders (`claudehistory/export.go:22`), written whole per session and per subagent by `digestSession` (`cmd/evolve/evolve_digests.go:88-121`). The only size limits are in the renderer: a successful tool result keeps 50 lines (head 25, tail 25), an error result 100 (`export.go:14-17`, `export.go:262-273`).
- Median digest still on disk: 75,166 bytes (1,167 files, all from runs of Dec 3, 5 and 6; older digest dirs are deleted). By median share of a file: Bash results 38.8%, Read results 19.4%, Edit/Write inputs 12.9%, Bash inputs 8.8%, Bash error results 2.1%, Edit/Write results 1.9%, assistant text 1.5%, Read inputs 1.6%, headings and separators 2.5%. Thinking is 0.1% of all bytes and user text 0.7% (the first prompt is a 33-byte slash command at the median).
- 39.0% of all digest bytes sit in results already cut by the 50-line cap (14,070 of 55,122 results). 12.2% sit in result lines over 200 characters.
- Reports cite tool output and tool calls, not prose. Of 170 filed follow-ups (78 new, 92 seen-again) with a quoted span of 12+ characters, 154 (91%) have at least one span found in a digest. The part holding most of a follow-up's spans: Bash result 51 follow-ups, error result 34, Bash input 22, Edit/Write input 21, Read result 14, assistant text 5, other tool input 4, thinking 2, user text 1.
- Cutting results to 30 lines saves 18.8% of bytes and loses 1.0% of follow-up spans (4 of 154 follow-ups lose one span, none lose all). Cutting to 10 lines saves 43.8%, loses 6.3% of spans, and 6 of 154 follow-ups lose every digest-sourced span.
- Not writing subagent digests saves 29.0% of bytes on disk but only about 19.8% of the digest characters the deep-readers pull. It removes 5.3% of follow-up spans, and 4 of 154 follow-ups lose all digest evidence.
- No follow-up span lost in this sample: dropping repeated identical results (0.2% of bytes), a Read result of a path read earlier in the same digest (1.9%), Edit/Write result bodies (2.1%), 4000-character result cap (5.1%; 0.0% of follow-up spans lost, 0.2% of report spans).
- Cost: the Sonnet deep-readers carry all the direct effect. Tokens that enter their context through digest reads cost an estimated $38.59 of $79.33 of their spend, which is $1.14 of $5.11 per run (22%). The Opus consultant makes 0 digest reads (34 consultants) and the main session 50 digest-touching calls in 34 runs ($1.02 of $36.71).
- Every cut helps cost the same way: fewer tokens in the deep-readers' tool results. About $0.145 per 100K characters pulled, measured by attribution; a regression of agent cost on digest characters gives $0.156 per 100K (r=0.84), so fewer-calls effects add little on top.
- Best case: a bundle that saves 54.4% of bytes (B3) is worth about $0.62 per run, 12% of a $5.11 run. A digest cut alone cannot bring the median run back to $2.4.
- Limits: the on-disk sample is 13 runs from Dec 3-6; quoted spans are matched as exact text, so a paraphrase counts as "not in a digest" (43% of follow-up spans, 47% of deep-reader report spans, 58% of consultant spans). See "Limits".

## What a digest contains

Source of the format: `claudehistory/export.go`. A digest is one transcript turned into `## User` and `## Assistant` turns joined by `---`. Per turn: assistant `text` blocks verbatim, `thinking` blocks inside `<details>`, every `tool_use` as `**Name**` plus its full JSON input (`renderToolUse`, `export.go:226-241`), every `tool_result` as `**Result:**` plus a fenced body cut to 50 lines (100 for errors) by `headAndTail` (`export.go:243-273`), images as a one-line placeholder, user text with the harness wrappers removed (`exportUserText`, `export.go:173-199`), meta lines skipped (`export.go:52`). Subagents of a session get their own file (`cmd/evolve/evolve_digests.go:113-119`), written with the secrets redacted and no further cut (`evolve_digests.go:105-108`). The same `ExportMarkdown` also feeds `ui/history` (`ui/history/conversations_actions.go:25` and `:93`), so a change to its caps changes that export too.

Measured on every digest still on disk (`measure.py`, `Probe commands`): 1,167 files from 13 evolve runs of Dec 3 to Dec 6, 878 session digests and 289 subagent digests, 99,161,234 bytes. The parts add up to the file size exactly (0 size mismatches). Earlier digest dirs are empty or deleted, so Nov 26 to Dec 2 digests could not be measured; the earlier note says the same (branch `research/evolve-deepread-cost-cause`, section "Digests").

Median digest: all 75,166 bytes; session digests 73,992; subagent digests 83,928 (p90 130,700; session p90 114,574; subagent p90 248,508).

| Part | Median share of a file | Median bytes | Share of all bytes |
|---|---|---|---|
| Tool results of Bash | 38.8% | 27,338 | 41.0% |
| Tool results of Read | 19.4% | 13,638 | 20.8% |
| Tool inputs of Edit/Write | 12.9% | 8,838 | 14.4% |
| Tool inputs of Bash | 8.8% | 6,291 | 9.2% |
| Error results of Bash | 2.1% | 1,505 | 3.6% |
| Headings and separators | 2.5% | 1,800 | 2.5% |
| Tool results of Edit/Write | 1.9% | 1,258 | 2.2% |
| Tool inputs of Read | 1.6% | 1,046 | 1.7% |
| Assistant text | 1.5% | 1,080 | 1.6% |
| Tool inputs and results of other tools (Agent, Grep, ToolSearch and so on) | 0.1% | 48 | 2.3% |
| User text (first prompt 33 bytes median, later replies) | 0.0% | 33 | 0.7% |
| Thinking | 0.0% | 0 | 0.1% |

In subagent digests the Bash result share is larger (median share 47.2%, 40,780 bytes) and the Edit/Write input share smaller (6.3%). Subagent digests are 34,165,323 bytes, 34.5% of all bytes.

Where the Bash result bytes come from (`explore.py`, share of all digest bytes): `rg` 16.7%, `gx tickets` 5.1%, `cat` 3.9%, `sed` 3.1%, `gx brief` 2.4%, `ls` 1.1%, `playwright-cli` 1.1%, `python3` 0.7%, `git show` 0.7%, `go run` 0.7%, `gx check` 0.4%. The 50-line cap already applies: result line count median 7, p90 51. Results with an omitted-lines marker hold 39.0% of all digest bytes. Results over 4,000 characters hold 16.6%. Result lines over 200 characters hold 12.2% (`capbytes` snippet in `Probe commands`).

Repeats are small: exact duplicate results (same body, over 200 characters, same digest) are 0.3% of digest bytes; a Read result of a file path already read in the same digest is 1.9%.

## What the reports cite

Method. Sample: every evolve run after Nov 26 whose digest dir is still on disk and that has 3 or more subagents: 13 runs, all Dec 3 to Dec 6 (`find_evolve.py`; runs of Nov 26 to Dec 2 have no digest files). 1,071 digest files. Three span sets, each span a backtick span or a quoted string of 12 or more characters, matched as text (whitespace folded, JSON-escaped form also tried) in the run's digests by part (`cite.py`):

- F: the follow-ups the main session filed: 78 new (`gx tickets follow-up add` bodies) and 113 seen-again entries, taken from the main transcript's `Write` calls (722 spans; 170 of the 191 follow-ups have a span).
- R: the written reports of the Sonnet deep-readers (2,747 spans).
- C: the written reports of the Opus consultant (889 spans). The consultant reads 0 digests (see below), so it cites digest text second-hand from the deep-reader reports.

What the deep-readers were told to report, from the brief the main wrote (example: `~/.claude/projects/-Users-david-dev-gx-one-offs-item-453/611e0f2b-2ee8-431c-822a-fbd9b2b869ec/subagents/agent-a14cb2be3e5213b8e.jsonl` line 1): "Report what in the tooling or process cost time, tokens or correctness ... each with a quoted line or ticket id as evidence ... Also list loud or hand-built shell commands: one that printed far more output than the agent used, or a long pipeline built by hand again and again ... Quote the command and say what the agent was looking for. Ignore project-code quality." So the brief itself asks for quoted tool output and quoted tool calls.

Share of quoted spans found in a digest: F 412 of 722 (57%), R 1,467 of 2,747 (53%), C 376 of 889 (42%). Spans not found, set F: 50 file or `file:line` references (skill, doc or Go lines, which are not in the digest), 29 abbreviated with `...`, 231 other (paraphrase, derived numbers, ticket text, run-log values). Source: `notfound` snippet.

Where the found spans live. "Found in" counts a span in each part that contains it; "only" counts spans found in that part alone (main digests and subagent digests together, the table sums parts from `cite_out`):

| Part | F: found in (of 412) | F: only there | R: found in (of 1,467) | R: only there |
|---|---|---|---|---|
| Bash result | 258 (63%) | 31 | 765 (52%) | 140 |
| Bash input (the command) | 216 (52%) | 33 | 742 (51%) | 268 |
| Read result | 164 (40%) | 7 | 341 (23%) | 18 |
| Edit/Write input | 163 (40%) | 6 | 445 (30%) | 25 |
| Error result | 141 (34%) | 23 | 325 (22%) | 58 |
| Assistant text | 76 (18%) | 13 | 219 (15%) | 53 |
| Edit/Write result | 24 (6%) | 0 | 97 (7%) | 0 |
| User text | 10 (2%) | 3 | 43 (3%) | 17 |
| Thinking | 6 (1%) | 2 | 20 (1%) | 4 |
| Same spans found in a subagent digest | 137 Bash results, 88 Read results, 79 Bash inputs | 8, 1, 2 | 369, 244, 258 | 21, 3, 60 |

Per follow-up (set F, 154 follow-ups with at least one span found in a digest; 4 of 78 new and 12 of 92 seen-again have none): the part with most of the follow-up's spans is the Bash result for 51, the error result for 34, the Bash input for 22, the Edit/Write input for 21, the Read result for 14, assistant text for 5, other tool inputs for 4, thinking for 2, user text for 1. Any span in the part: Bash result 119 follow-ups (77%), Bash input 103 (67%), Edit/Write input 90 (58%), Read result 89 (58%), error result 84 (55%), other tool input 63 (41%), assistant text 43 (28%), user text 33 (21%), thinking 5 (3%).

Example follow-ups (sample command in `Probe commands`): the follow-up of run `611e0f2b` about the repeat rule quotes `--repeat-each 20` (found in assistant text, an error result, a subagent Bash result and a Bash input), `TestBgProgress_Shapes` (assistant text and Bash input) and `PASS go-test: 20 tests in 1 packages in 8m34.36s` (a Bash result). The one of run `3fa1bd43` quotes `check: machine is loaded: load average 21.82 is above 1.5 per core (busiest: mds_stores)` (a Bash result) and `skills/gx-verify-epic/SKILL.md:155-156` and `check/preflight.go:74` (in no digest).

What this means for a cut: most cited text is tool output and the commands that produced it, quoted verbatim, plus skill and Go line references that the digest never held. Prose (assistant text, user text, thinking) is a small source. Spans found only in Bash inputs are 268 of the R spans (18% of those found), because the brief asks for hand-built commands.

## Candidate cuts

Each row simulates the cut on the digests as written (already capped at 50/100 lines) and re-searches every quoted span (`cuts.py`, `cite.py`). Bytes: sum over the 1,071 digests of the 13 sampled runs (86,855,986 bytes). Spans lost: share of the spans that were found in an uncut digest and no longer appear (F 412, R 1,467, C 376). Follow-ups: of the 154 with digest-sourced spans, how many lose at least one span, and how many lose every digest-sourced span. "$ per run" is the direct estimate from the next section: bytes saved times $1.14 per run (the measured digest-attributable cost); for C16 the bytes the deep-readers actually pull (19.8%) are used.

| Cut | Bytes saved | $ per run (est.) | Spans lost F / R / C | Follow-ups losing >=1 / all | Risk |
|---|---|---|---|---|---|
| C1 drop thinking blocks | 60,112 (0.1%) | 0.00 | 0.5% / 0.3% / 0.5% | 2 / 2 | Saves nothing; 2 follow-ups quote text that only appears in thinking. |
| C2 result cap 30 lines (head 15, tail 15; today 50, errors 100 also cut to 30) | 18.8% | 0.21 | 1.0% / 1.7% / 1.9% | 4 / 0 | Same head-and-tail design, one constant (`toolResultLineLimit`, `export.go:15`). Errors lose their 100-line allowance. |
| C3 result cap 20 lines | 30.2% | 0.34 | 1.9% / 3.0% / 4.3% | 8 / 0 | Long test and `rg` outputs lose their middle; the omitted-lines marker stays. |
| C4 result cap 10 lines | 43.8% | 0.50 | 6.3% / 5.3% / 8.8% | 24 / 6 | Highest loss in the table; 6 follow-ups lose all digest evidence. |
| C5 cut result lines to 200 characters | 4.8% | 0.05 | 1.0% / 0.7% / 1.6% | 4 / 1 | Long single-line outputs (JSON, minified code) lose their tail. |
| C6 cut result lines to 120 characters | 8.4% | 0.10 | 3.9% / 2.0% / 3.7% | 13 / 2 | Long log lines cut mid-sentence. |
| C7 result cap 4,000 characters (head 2,000, tail 2,000) | 5.1% | 0.06 | 0.0% / 0.2% / 0.5% | 0 / 0 | Lowest loss per byte saved among the result cuts; saves little. |
| C8 drop Read result bodies | 19.5% | 0.22 | 1.9% / 1.5% / 2.1% | 8 / 2 | The reader may fetch the file itself from the repo (the outside-digest read the cause note found); the file may have changed since the implementer read it. |
| C9 drop a Read result when the path was read earlier in the same digest | 1.9% | 0.02 | 0 / 0 / 0 | 0 / 0 | The simulation drops the second read even when the file was edited in between, so it could hide the changed content; that case is not separated. |
| C10 drop identical repeated results (same body, over 200 characters) | 0.2% | 0.00 | 0 / 0 / 0 | 0 / 0 | Negligible gain. |
| C11 drop Edit/Write result bodies (non-error only) | 2.1% | 0.02 | 0 / 0 / 0 | 0 / 0 | Edit results echo the edited lines; failed edits are errors and stay. |
| C12 cut Edit/Write input strings to 300 characters | 8.5% | 0.10 | 1.2% / 1.2% / 0.5% | 5 / 0 | The diff is the code; the brief says to ignore project-code quality, but 5 follow-ups quote an edit. |
| C13 cut Bash command strings to 600 characters | 1.1% | 0.01 | 0.2% / 0.7% / 0.0% | 1 / 0 | Heredoc and long hand-built pipelines are what the brief asks the reader to quote. |
| C14 cap `rg`/`grep`/`fd`/`find`/`cat`/`sed`/`ls`/`head`/`tail` results at 20 lines | 11.5% | 0.13 | 0.2% / 1.0% / 0.8% | 1 / 0 | Targets the biggest command class (`rg` is 16.7% of bytes); the same cap for Bash results of other commands stays at 50. |
| C15 successful Bash result over 40 lines keeps only its last 20 lines | 14.8% | 0.17 | 0.7% / 2.7% / 3.2% | 3 / 0 | Output that matters at the start (the command's first error, a header) is cut. |
| C16 do not write subagent digests | 29.0% on disk; 19.8% of what the deep-readers pull | 0.22 | 5.3% / 7.7% / 2.9% | 16 / 4 | Code-review and Agent-heavy tickets lose their subagent evidence. 60 of 226 deep-readers (27%) pulled a subagent digest. |
| B1 bundle C2 + C5 + C9 + C10 + C11 | 25.9% | 0.29 | 1.9% / 2.3% / 2.9% | 8 / 1 | Sum of the above. |
| B2 bundle C3 + C6 + C9 + C10 + C11 + C12 + C13 | 47.7% | 0.54 | 7.3% / 9.5% / 8.8% | 25 / 2 | |
| B3 bundle B2 + C8 | 54.4% | 0.62 | 9.5% / 11.0% / 10.6% | 31 / 4 | |

How to read the loss columns. A span counts as lost only when its exact text vanishes from every digest of the run; a follow-up that loses a span may still be fileable on its other spans. "All" means the follow-up has no digest-sourced quote left. The measure cannot see lost evidence that the report paraphrased (43% to 58% of spans are not matched in any digest), so the loss shares are lower bounds.

Where a cut would live: C1 to C15 are choices inside `ExportMarkdown` or a post-step in `digestSession` before `write` (`evolve_digests.go:105-108`); the renderer is shared with the history export, so an evolve-only cut belongs in `digestSession`. C16 is the `for _, sub := range s.Subagents` loop (`evolve_digests.go:113-119`).

## Does a cut help cost directly

Where the digest bytes go (`cost.py`, 34 post-Nov 26 evolve runs with 3 or more subagents, 232 Sonnet agents, 34 Opus agents, deduplicated turns, `pricing.go` rows for `sonnet`/`opus` `5-5`):

| Agent | Total spend | Digest-touching calls | Cost of tokens that entered through digest reads (model) |
|---|---|---|---|
| Main session (34) | $36.71 | 50 calls, 314,738 characters | $1.02 (2.8%) |
| Sonnet deep-readers (232) | $79.33 | 1,235 calls, 26,697,142 characters | $38.59 (48.6%) |
| Opus consultant (34) | $57.81 | 0 calls | $0 |

The attribution: for each digest-reading turn, the context growth of the next turn minus this turn's output tokens, shared by character count among the turn's results, priced at the cache-write rate once plus the cache-read rate for every later turn. Measured 2.09 characters per token. Per run, the mean of the digest-attributable Sonnet cost is $1.14 of a $5.11 mean run total (median run $5.16), so 22%. A median deep-reader pulls 102,414 digest characters (about 50,300 tokens), and that costs about $0.148 of its $0.320 (49%).

- Direct: yes, for the deep-readers. A smaller tool result means fewer tokens written to the cache once and fewer cache reads on every later turn of that agent. Measured cost per 100K digest characters pulled: $0.145 by attribution; $0.156 by regression of agent cost on characters pulled (r=0.84, 226 agents). The regression also covers extra calls that bigger digests bring (calls rise 3.9 per 100K characters, r=0.55), and it is only 8% above the direct figure, so no clear second effect shows up.
- Not through the consultant or the main session. The consultant reads the reports, `joined.md` and tickets, 0 digests in all 34 runs; the main reads the table and the reports. A digest cut leaves the $57.81 and the main's $36.71 untouched, except through reports that get shorter or longer (the brief caps them at 500 words).
- "Only because they read less": every cut works only through the bytes the deep-readers pull; none changes anything else. Building a digest is local Go code with no model cost. A cut helps the bill to the extent the helpers pull the removed bytes. 90% of digest characters reach them through the `Read` tool (whole digest in chunks), 6.6% through `rg`/`grep`, 3.1% through `head`/`tail`/`sed -n` slices (`readfrac.py`, 55 deep-readers whose briefs name their digests on disk). Those 55 pulled a median 1.49 times the size of the main digest they were given (re-reads and the line numbers `Read` adds), 84% pulled at least its size. So the removed bytes are mostly pulled, and a cut saves in proportion.
- Cost per run of a cut: bytes saved times $1.14, which is the column "$ per run" above. The best bundle (B3, 54.4% of bytes) saves about $0.62 of a $5.11 run (12%). The cause note found the run median at $4.71 and $5.89 after Nov 26 against $2.35 before, and about 82% of the extra subagent spend in turns that read outside the digests (branch `research/evolve-deepread-cost-cause`, section "Runs compared", "What each subagent read"); a digest cut does not touch that part.
- A risk the transcripts cannot price: a cut that removes text a reader wants may make it fetch the same text from raw transcripts, Go source or `run-log.jsonl`, the behavior the earlier note found to carry most of the extra spend. No transcript holds a run with a cut digest, so this needs a replay or a controlled run.

## Limits

- Sample: 13 runs (Dec 3 to Dec 6) for digests and the filed follow-ups; the Nov 26 to Dec 2 digests are deleted. Cost and pull statistics use all 34 post-Nov 26 runs with 3 or more subagents, 55 deep-readers for the pulled-versus-given ratio.
- Span match is exact text. 43% (F), 47% (R) and 58% (C) of spans match no digest (paraphrase, derived numbers, outside references), so the evidence-removed shares are lower bounds.
- The follow-ups are the end result of the main session and the consultant; evidence that never reached a report is not measured, and a follow-up may survive a lost quote.
- The cut simulation edits text only; it does not change how a reader behaves.
- The cost attribution is a model on context growth, not a counterfactual run. The digest cuts are applied to digests already capped at 50 and 100 lines.
- The parser of digest parts is a heuristic on the rendered Markdown (`dparse.py`); on the 1,167 files the parts sum exactly to the file sizes. Pairing of results to calls assumes results arrive in call order.

## Probe commands

All scripts read only local files. They call no model and no gx command that writes. Write each script to `$SCRATCH` with a file write, then run the commands in order. `python3 -I` ignores the script directory, so the scripts add their own directory to `sys.path`.

```sh
SCRATCH=/path/to/scratchpad          # replace with your own scratch dir
DIGESTS="$(python3 -I -c 'import tempfile; print(tempfile.gettempdir())')"   # macOS temp dir that holds gx-evolve-digests-*
mkdir -p "$SCRATCH"
# write the scripts below into $SCRATCH, then:
cd "$SCRATCH"
python3 -I find_evolve.py 2026-11-26 > evolve_list.tsv        # every /gx-evolve main session since Nov 26, with its digest dir and whether it is still on disk
python3 -I measure.py parts.json "$DIGESTS"/gx-evolve-digests-*   # digest parts and shares
python3 -I explore.py "$DIGESTS"/gx-evolve-digests-*             # Bash results by command class, duplicates, repeated reads
python3 -I capbytes.py "$DIGESTS"                                 # bytes in capped results, long results, long lines
python3 -I cite.py evolve_list.tsv cite.json > cite_out.txt       # cited spans by part, cut simulation, bytes per cut (about one minute)
python3 -I notfound.py cite.json                                   # what the spans not found in a digest look like
python3 -I sample.py cite.json                                     # a few follow-ups with the part of each of their spans
python3 -I cost.py evolve_list.tsv                                 # cost of digest reads per agent kind, regression on characters
python3 -I readfrac.py evolve_list.tsv                             # how much of the assigned digest a deep-reader pulls, and how
python3 -I subshare.py evolve_list.tsv                             # share of pulled digest characters from subagent digests
python3 -I peek.py "$HOME/.claude/projects/-Users-david-dev-gx-one-offs-item-453/611e0f2b-2ee8-431c-822a-fbd9b2b869ec.jsonl" 14 2500   # briefs, calls and reports of one run's subagents
rg -n 'toolResultLineLimit|errorResultLineLimit|func headAndTail' claudehistory/export.go
rg -n '5-5' ralphloop/metrics/pricing.go
```

### find_evolve.py

````python
import json, os, sys, glob, re
# list every /gx-evolve main session after a date, with its digest dir and subagent count
root = os.path.expanduser("~/.claude/projects")
since = sys.argv[1] if len(sys.argv) > 1 else "2026-11-26"
out = []
for p in glob.glob(root + "/*/*.jsonl"):
    first_ts = None
    first_user = None
    n = 0
    with open(p) as f:
        for line in f:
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
                c = d.get("message", {}).get("content")
                if isinstance(c, list):
                    c = " ".join(x.get("text", "") for x in c if isinstance(x, dict))
                first_user = (c or "")[:400]
    if not first_user or "gx-evolve" not in first_user or not first_ts or first_ts < since:
        continue
    sid = os.path.basename(p)[:-6]
    subs = glob.glob(os.path.join(os.path.dirname(p), sid, "subagents", "*.jsonl"))
    dig = None
    with open(p) as f:
        txt = f.read()
    m = re.search(r"(/var/folders/[^\s\"'\\]*/T/gx-evolve-digests-\d+)", txt)
    if m:
        dig = m.group(1)
    ok = bool(dig) and os.path.isdir(dig) and len(os.listdir(dig)) > 0
    out.append((first_ts, p, len(subs), dig or "-", "ondisk" if ok else "gone"))
out.sort()
for o in out:
    print("\t".join(str(x) for x in o))
````

### dparse.py

````python
"""Parse a gx evolve digest (output of claudehistory.ExportMarkdown) into typed blocks.

parse(text) -> list of dict(kind, tool, text, turn, role) covering the whole file.
Kinds: sep (turn separator), heading, user_text, asst_text, thinking, tool_use, result, result_err, marker (omitted-lines line is inside result).
Bytes are UTF-8 bytes. The sum of block bytes (plus separators) equals the file size.
"""
import re, json

SEP = "\n\n---\n\n"
TURN_START = re.compile(r"\n\n---\n\n(?=## (?:User|Assistant)(?: \(subagent\))?\n\n)")
HEAD = re.compile(r"^## (User|Assistant)( \(subagent\))?\n\n")
TOOL_USE_START = re.compile(r"(?:(?<=\n\n)|^)\*\*([^\n*]+)\*\*\n```json\n")
THINK_START = "<details>\n<summary>Thinking</summary>\n\n"
RES_START = re.compile(r"(?:(?<=\n\n)|^)\*\*Result( \(error\))?:\*\*\n```\n")


def b(s):
    return len(s.encode("utf-8"))


def parse(text):
    blocks = []
    turns = TURN_START.split(text)
    for ti, turn in enumerate(turns):
        if ti > 0:
            blocks.append(dict(kind="sep", tool=None, text=SEP, turn=ti, role=None))
        m = HEAD.match(turn)
        role = "user"
        if m:
            role = m.group(1).lower()
            blocks.append(dict(kind="heading", tool=None, text=m.group(0), turn=ti, role=role))
            body = turn[m.end():]
        else:
            body = turn
        pos = 0
        n = len(body)
        # tool-result turns: split into result blocks, ends at "\n```" followed by "\n\n**Result" or end
        while pos < n:
            rest = body[pos:]
            mt = RES_START.match(rest)
            if mt and role == "user":
                err = bool(mt.group(1))
                # end: the last "\n```" such that what follows is "\n\n**Result" start or end of body
                idx = None
                search_from = mt.end()
                for e in re.finditer(r"\n```(?=\n\n\*\*Result(?: \(error\))?:\*\*\n```\n|$)", rest):
                    if e.start() >= search_from - 1:
                        idx = e.end()
                        break
                if idx is None:
                    idx = len(rest)
                blk = rest[:idx]
                blocks.append(dict(kind="result_err" if err else "result", tool=None, text=blk, turn=ti, role=role))
                pos += idx
                if body[pos:pos + 2] == "\n\n":
                    blocks.append(dict(kind="glue", tool=None, text="\n\n", turn=ti, role=role))
                    pos += 2
                continue
            if role == "assistant":
                if rest.startswith(THINK_START):
                    e = rest.find("\n</details>")
                    end = e + len("\n</details>") if e >= 0 else len(rest)
                    blocks.append(dict(kind="thinking", tool=None, text=rest[:end], turn=ti, role=role))
                    pos += end
                    if body[pos:pos + 2] == "\n\n":
                        blocks.append(dict(kind="glue", tool=None, text="\n\n", turn=ti, role=role))
                        pos += 2
                    continue
                mu = TOOL_USE_START.match(rest)
                if mu:
                    e = re.search(r"\n```(?=\n\n|$)", rest[mu.end():])
                    end = mu.end() + e.end() if e else len(rest)
                    blocks.append(dict(kind="tool_use", tool=mu.group(1), text=rest[:end], turn=ti, role=role))
                    pos += end
                    if body[pos:pos + 2] == "\n\n":
                        blocks.append(dict(kind="glue", tool=None, text="\n\n", turn=ti, role=role))
                        pos += 2
                    continue
                # text up to next think/tool_use start
                nxt = len(rest)
                for pat in (re.compile(r"\n\n<details>\n<summary>Thinking</summary>\n\n"), re.compile(r"\n\n\*\*[^\n*]+\*\*\n```json\n")):
                    mm = pat.search(rest)
                    if mm and mm.start() < nxt:
                        nxt = mm.start()
                blocks.append(dict(kind="asst_text", tool=None, text=rest[:nxt], turn=ti, role=role))
                pos += nxt
                if body[pos:pos + 2] == "\n\n":
                    blocks.append(dict(kind="glue", tool=None, text="\n\n", turn=ti, role=role))
                    pos += 2
                continue
            # user text (or anything else in a user turn)
            nxt = len(rest)
            mm = re.search(r"\n\n\*\*Result(?: \(error\))?:\*\*\n```\n", rest)
            if mm:
                nxt = mm.start()
            blocks.append(dict(kind="user_text", tool=None, text=rest[:nxt], turn=ti, role=role))
            pos += nxt
            if body[pos:pos + 2] == "\n\n":
                blocks.append(dict(kind="glue", tool=None, text="\n\n", turn=ti, role=role))
                pos += 2
    # attach tool names to results: results come back in the order of the calls: pair them through a FIFO queue
    queue = []
    for blk in blocks:
        if blk["kind"] == "tool_use":
            queue.append(blk)
        elif blk["kind"] in ("result", "result_err") and queue:
            u = queue.pop(0)
            blk["tool"] = u["tool"]
            blk["use"] = u["text"]
    return blocks


def tool_input(use_text):
    m = re.match(r"\*\*[^\n*]+\*\*\n```json\n(.*)\n```$", use_text, re.S)
    if not m:
        return {}
    try:
        return json.loads(m.group(1))
    except Exception:
        return {}


def result_body(res_text):
    m = re.match(r"\*\*Result(?: \(error\))?:\*\*\n```\n(.*)\n```$", res_text, re.S)
    return m.group(1) if m else res_text
````

### measure.py

````python
"""Part shares of every on-disk evolve digest. Usage: measure.py OUT.json DIR [DIR...]"""
import sys, os, glob, json, re, statistics as S, collections, hashlib
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import dparse as P


def group_tool(name):
    if not name:
        return "unknown"
    if name in ("Bash",):
        return "Bash"
    if name in ("Read",):
        return "Read"
    if name in ("Edit", "Write", "MultiEdit", "NotebookEdit"):
        return "Edit/Write"
    if name in ("Grep", "Glob"):
        return "Grep/Glob"
    if name in ("Agent", "Task"):
        return "Agent"
    return "other"


def classify(blocks, first_user_turn=0):
    c = collections.Counter()
    for blk in blocks:
        n = P.b(blk["text"])
        k = blk["kind"]
        if k in ("sep", "heading", "glue"):
            c["structure (separators, headings)"] += n
        elif k == "user_text":
            c["user text: first prompt" if blk["turn"] == 0 else "user text: later (replies, notifications)"] += n
        elif k == "asst_text":
            c["assistant text"] += n
        elif k == "thinking":
            c["thinking"] += n
        elif k == "tool_use":
            c["tool call input: " + group_tool(blk["tool"])] += n
        elif k == "result":
            c["tool result: " + group_tool(blk["tool"])] += n
        elif k == "result_err":
            c["tool result (error): " + group_tool(blk["tool"])] += n
    return c


files = []
for d in sys.argv[2:]:
    files += sorted(glob.glob(d + "/*.md"))
rows = []
for f in files:
    text = open(f, encoding="utf-8", errors="replace").read()
    blocks = P.parse(text)
    tot = sum(P.b(x["text"]) for x in blocks)
    size = P.b(text)
    c = classify(blocks)
    base = os.path.basename(f)
    rows.append(dict(file=f, name=base, kind="subagent" if "-sub-agent-" in base else "session", size=size, parsed=tot, parts=dict(c),
                     nblocks=len(blocks), nturns=len([x for x in blocks if x["kind"] == "heading"])))
json.dump(rows, open(sys.argv[1], "w"))
bad = [r for r in rows if r["size"] != r["parsed"]]
print("files", len(rows), "size-mismatch", len(bad))
for kind in ("session", "subagent", "all"):
    L = [r for r in rows if kind == "all" or r["kind"] == kind]
    if not L:
        continue
    print("== %s: %d files, median %d bytes, mean %d, p90 %d, total %d" % (kind, len(L), S.median(r["size"] for r in L), S.mean(r["size"] for r in L),
          sorted(r["size"] for r in L)[int(len(L) * 0.9)], sum(r["size"] for r in L)))
    keys = sorted({k for r in L for k in r["parts"]})
    tot = sum(r["size"] for r in L)
    out = []
    for k in keys:
        shares = [r["parts"].get(k, 0) / r["size"] for r in L if r["size"]]
        agg = sum(r["parts"].get(k, 0) for r in L)
        med_bytes = S.median(r["parts"].get(k, 0) for r in L)
        out.append((agg / tot, k, S.median(shares), med_bytes, agg))
    for a, k, ms, mb, agg in sorted(out, reverse=True):
        print("  %-52s agg-share %5.1f%%  median-file-share %5.1f%%  median-bytes %8d" % (k, 100 * a, 100 * ms, mb))
````

The `group_tool` line `return "other"` above replaces an unreachable expression the first run carried; both return `"other"` for every other tool name.

### explore.py

````python
"""Deeper split of Bash results and repeats in the on-disk digests. Usage: explore.py DIR [DIR...]"""
import sys, os, glob, re, hashlib, collections, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import dparse as P


def cmd_class(cmd):
    c = cmd.strip()
    c = re.sub(r"^(cd [^;&|]+(&&|;)\s*)+", "", c)
    first = re.split(r"\s*(?:\|\||&&|;|\|)\s*", c)[0] if c else ""
    toks = first.split()
    if not toks:
        return "empty"
    t = toks[0]
    if t in ("gx",):
        return "gx " + (toks[1] if len(toks) > 1 else "")
    if t in ("git",):
        return "git " + (toks[1] if len(toks) > 1 else "")
    if t in ("pnpm", "go", "make", "cargo", "npm"):
        return t + " " + (toks[1] if len(toks) > 1 else "")
    if t in ("rg", "grep", "fd", "find", "sed", "cat", "ls", "head", "tail", "wc", "jq", "python3", "python", "mkdir", "echo"):
        return t
    return "other:" + t[:20]


files = []
for d in sys.argv[1:]:
    files += sorted(glob.glob(d + "/*.md"))
byclass = collections.Counter()
cntclass = collections.Counter()
dup_bytes = 0
dup_n = 0
tot_res = 0
res_lines = []
omit_markers = 0
omit_bytes_saved_lines = 0
big_res = collections.Counter()
total = 0
read_paths = collections.Counter()
read_again = 0
read_total = 0
for f in files:
    text = open(f, encoding="utf-8", errors="replace").read()
    total += P.b(text)
    blocks = P.parse(text)
    seen = set()
    seen_read = set()
    for blk in blocks:
        if blk["kind"] in ("result", "result_err"):
            n = P.b(blk["text"])
            tot_res += n
            body = P.result_body(blk["text"])
            h = hashlib.md5(body.encode()).hexdigest()
            if len(body) > 200:
                if h in seen:
                    dup_bytes += n
                    dup_n += 1
                seen.add(h)
            ln = body.count("\n") + 1
            res_lines.append(ln)
            if re.search(r"\.\.\. \(\d+ lines omitted\)", body):
                omit_markers += 1
            if blk.get("tool") == "Bash":
                cmd = P.tool_input(blk.get("use", "")).get("command", "")
                k = cmd_class(cmd)
                byclass[k] += n
                cntclass[k] += 1
            if blk.get("tool") == "Read":
                inp = P.tool_input(blk.get("use", ""))
                fp = inp.get("file_path", "")
                read_total += n
                if fp in seen_read:
                    read_again += n
                seen_read.add(fp)
print("total digest bytes", total, "results bytes", tot_res, "%.1f%%" % (100 * tot_res / total))
print("exact duplicate results (>200 chars body, same digest): n=%d bytes=%d (%.1f%% of results, %.1f%% of digest bytes)" % (dup_n, dup_bytes, 100 * dup_bytes / tot_res, 100 * dup_bytes / total))
print("results hitting the 50-line cap marker:", omit_markers, "of", len(res_lines))
print("result line count: median %d p90 %d max %d" % (S.median(res_lines), sorted(res_lines)[int(0.9 * len(res_lines))], max(res_lines)))
print("Read results of a file path already read in the same digest: bytes=%d (%.1f%% of Read result bytes, %.1f%% of digest)" % (read_again, 100 * read_again / max(read_total, 1), 100 * read_again / total))
print("--- Bash result bytes by command class (top 25)")
for k, v in byclass.most_common(25):
    print("  %-28s n=%5d bytes=%10d  %.1f%% of digest bytes" % (k, cntclass[k], v, 100 * v / total))
````

### capbytes.py

````python
import glob, re, sys, os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import dparse as P
root = sys.argv[1]
tot = 0; res = 0; cap = 0; capn = 0; n = 0; big = 0; bign = 0; long_lines = 0; ll_bytes = 0
for f in glob.glob(root + "/gx-evolve-digests-*/*.md"):
    t = open(f, encoding="utf-8", errors="replace").read()
    tot += P.b(t)
    for b in P.parse(t):
        if b["kind"] in ("result", "result_err"):
            n += 1; sz = P.b(b["text"]); res += sz
            body = P.result_body(b["text"])
            if re.search(r"\n\.\.\. \(\d+ lines omitted\)\n", body): cap += sz; capn += 1
            if len(body) > 4000: big += sz; bign += 1
            for l in body.split("\n"):
                if len(l) > 200: long_lines += 1; ll_bytes += len(l.encode())
print("digest bytes", tot, "result bytes", res, "results", n)
print("results with an omitted-lines marker:", capn, "bytes", cap, "= %.1f%% of digest" % (100 * cap / tot))
print("results over 4000 chars:", bign, "bytes", big, "= %.1f%% of digest" % (100 * big / tot))
print("result lines over 200 chars: %d lines, %d bytes = %.1f%% of digest" % (long_lines, ll_bytes, 100 * ll_bytes / tot))
````

### cuts.py

````python
"""Candidate cuts as block transforms. Each cut: f(blocks_of_one_digest, is_sub) -> list of strings (one per block, same order).

A cut never touches headings or separators, so a cut digest keeps its turn layout.
"""
import re, json, hashlib
import dparse as P


def head_tail(text, limit):
    lines = text.split("\n")
    if len(lines) <= limit:
        return text
    keep = limit // 2
    omitted = len(lines) - 2 * keep
    return "\n".join(lines[:keep] + ["... (%d lines omitted)" % omitted] + lines[len(lines) - keep:])


def res_wrap(blk, body):
    pre = "**Result (error):**" if blk["kind"] == "result_err" else "**Result:**"
    return "%s\n```\n%s\n```" % (pre, body)


def existing_marker(body):
    return re.search(r"\n\.\.\. \(\d+ lines omitted\)\n", body) is not None


def cap_lines(n):
    """Result cap of n lines (head n/2 + tail n/2) on results already capped at 50 (100 for errors)."""
    def f(blocks, is_sub):
        out = []
        for blk in blocks:
            t = blk["text"]
            if blk["kind"] in ("result", "result_err"):
                body = P.result_body(t)
                new = head_tail(body, n)
                if new != body:
                    t = res_wrap(blk, new)
            out.append(t)
        return out
    return f


def cap_line_chars(m):
    def f(blocks, is_sub):
        out = []
        for blk in blocks:
            t = blk["text"]
            if blk["kind"] in ("result", "result_err"):
                body = P.result_body(t)
                lines = body.split("\n")
                nl = [l if len(l) <= m else l[:m] + " ...(%d chars cut)" % (len(l) - m) for l in lines]
                if nl != lines:
                    t = res_wrap(blk, "\n".join(nl))
            out.append(t)
        return out
    return f


def cap_result_chars(c):
    def f(blocks, is_sub):
        out = []
        for blk in blocks:
            t = blk["text"]
            if blk["kind"] in ("result", "result_err"):
                body = P.result_body(t)
                if len(body) > c:
                    h = body[: c // 2]
                    tl = body[-(c // 2):]
                    t = res_wrap(blk, h + "\n... (%d chars omitted)\n" % (len(body) - c) + tl)
            out.append(t)
        return out
    return f


def drop_thinking(blocks, is_sub):
    return ["" if blk["kind"] == "thinking" else blk["text"] for blk in blocks]


def drop_read_results(blocks, is_sub):
    out = []
    for blk in blocks:
        t = blk["text"]
        if blk["kind"] == "result" and blk.get("tool") == "Read":
            t = res_wrap(blk, "(file content omitted)")
        out.append(t)
    return out


def drop_repeat_reads(blocks, is_sub):
    seen = set()
    out = []
    for blk in blocks:
        t = blk["text"]
        if blk["kind"] == "result" and blk.get("tool") == "Read":
            fp = P.tool_input(blk.get("use", "")).get("file_path", "")
            if fp in seen:
                t = res_wrap(blk, "(same file read earlier in this digest)")
            seen.add(fp)
        out.append(t)
    return out


def drop_dup_results(blocks, is_sub):
    seen = set()
    out = []
    for blk in blocks:
        t = blk["text"]
        if blk["kind"] in ("result", "result_err"):
            body = P.result_body(t)
            if len(body) > 200:
                h = hashlib.md5(body.encode()).hexdigest()
                if h in seen:
                    t = res_wrap(blk, "(same output as an earlier result)")
                seen.add(h)
        out.append(t)
    return out


def drop_editwrite_results(blocks, is_sub):
    out = []
    for blk in blocks:
        t = blk["text"]
        if blk["kind"] == "result" and blk.get("tool") in ("Edit", "Write", "MultiEdit"):
            t = res_wrap(blk, "ok")
        out.append(t)
    return out


def shrink_tool_input(names, limit):
    def f(blocks, is_sub):
        out = []
        for blk in blocks:
            t = blk["text"]
            if blk["kind"] == "tool_use" and blk["tool"] in names:
                inp = P.tool_input(t)
                changed = False
                for k, v in list(inp.items()):
                    if isinstance(v, str) and len(v) > limit and k in ("old_string", "new_string", "content", "command", "new_source"):
                        inp[k] = v[:limit] + "...(%d chars cut)" % (len(v) - limit)
                        changed = True
                if changed:
                    t = "**%s**\n```json\n%s\n```" % (blk["tool"], json.dumps(inp, indent=2, ensure_ascii=False))
            out.append(t)
        return out
    return f


def cap_cmd_result(prefixes, n):
    """Cap results of Bash calls whose command starts with one of prefixes (after a cd) to n lines."""
    def f(blocks, is_sub):
        out = []
        for blk in blocks:
            t = blk["text"]
            if blk["kind"] in ("result", "result_err") and blk.get("tool") == "Bash":
                cmd = P.tool_input(blk.get("use", "")).get("command", "")
                cmd = re.sub(r"^(cd [^;&|]+(&&|;)\s*)+", "", cmd.strip())
                if any(cmd.startswith(p) for p in prefixes):
                    body = P.result_body(t)
                    new = head_tail(body, n)
                    if new != body:
                        t = res_wrap(blk, new)
            out.append(t)
        return out
    return f


def drop_sub_digests(blocks, is_sub):
    return ["" for blk in blocks] if is_sub else [blk["text"] for blk in blocks]


def success_bash_summary(n):
    """Keep only the last n lines of a non-error Bash result over 2n lines (the end is where a summary sits)."""
    def f(blocks, is_sub):
        out = []
        for blk in blocks:
            t = blk["text"]
            if blk["kind"] == "result" and blk.get("tool") == "Bash":
                body = P.result_body(t)
                lines = body.split("\n")
                if len(lines) > 2 * n:
                    t = res_wrap(blk, "... (%d earlier lines omitted)\n" % (len(lines) - n) + "\n".join(lines[-n:]))
            out.append(t)
        return out
    return f


def combo(*fns):
    def f(blocks, is_sub):
        cur = blocks
        out = [b["text"] for b in blocks]
        for fn in fns:
            out = fn(cur, is_sub)
            cur = [dict(b, text=t) for b, t in zip(cur, out)]
        return out
    return f


CUTS = [
    ("C1 drop thinking blocks", drop_thinking),
    ("C2 result cap 30 lines (head 15 + tail 15; today 50)", cap_lines(30)),
    ("C3 result cap 20 lines (head 10 + tail 10)", cap_lines(20)),
    ("C4 result cap 10 lines (head 5 + tail 5)", cap_lines(10)),
    ("C5 cut result lines to 200 chars", cap_line_chars(200)),
    ("C6 cut result lines to 120 chars", cap_line_chars(120)),
    ("C7 result cap 4000 chars (head 2000 + tail 2000)", cap_result_chars(4000)),
    ("C8 drop Read result bodies", drop_read_results),
    ("C9 drop a Read result when the same path was read earlier", drop_repeat_reads),
    ("C10 drop repeated identical results (same body, >200 chars)", drop_dup_results),
    ("C11 drop Edit/Write result bodies", drop_editwrite_results),
    ("C12 cut Edit/Write input strings to 300 chars", shrink_tool_input({"Edit", "Write", "MultiEdit"}, 300)),
    ("C13 cut Bash command strings to 600 chars", shrink_tool_input({"Bash"}, 600)),
    ("C14 cap rg/grep/fd/find/cat/sed/ls results at 20 lines", cap_cmd_result(("rg", "grep", "fd", "find", "cat", "sed", "ls", "head", "tail"), 20)),
    ("C15 keep only last 20 lines of a successful Bash result over 40 lines", success_bash_summary(20)),
    ("C16 do not write subagent digests", drop_sub_digests),
    ("B1 bundle: C2 + C5 + C9 + C10 + C11", combo(cap_lines(30), cap_line_chars(200), drop_repeat_reads, drop_dup_results, drop_editwrite_results)),
    ("B2 bundle: C3 + C6 + C9 + C10 + C11 + C12 + C13", combo(cap_lines(20), cap_line_chars(120), drop_repeat_reads, drop_dup_results, drop_editwrite_results, shrink_tool_input({"Edit", "Write", "MultiEdit"}, 300), shrink_tool_input({"Bash"}, 600))),
    ("B3 bundle: B2 + C8 (no Read bodies)", combo(cap_lines(20), cap_line_chars(120), drop_repeat_reads, drop_dup_results, drop_editwrite_results, shrink_tool_input({"Edit", "Write", "MultiEdit"}, 300), shrink_tool_input({"Bash"}, 600), drop_read_results)),
]
````

### cite.py

````python
"""Cited evidence by digest part, and the effect of each candidate cut.

Usage: cite.py EVOLVE_LIST.tsv OUT.json
Sample: every post-Nov 26 evolve main session whose digest dir is still on disk and that has 3 or more subagents.
Spans: backtick spans and quoted strings (12+ chars) from (F) filed follow-ups (new + seen again), (R) Sonnet deep-reader reports,
(C) Opus consultant reports. Each span is searched in the run's digests, by part.
"""
import sys, os, re, json, glob, collections, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import dparse as P
import cuts as K

MIN = 12


def norm(s):
    return re.sub(r"\s+", " ", s).strip()


def spans_of(text):
    out = []
    for m in re.finditer(r"`([^`\n]{%d,300})`" % MIN, text):
        out.append(m.group(1))
    for m in re.finditer(r"\"([^\"\n]{%d,300})\"" % MIN, text):
        out.append(m.group(1))
    for m in re.finditer(r"\u201c([^\u201d\n]{%d,300})\u201d" % MIN, text):
        out.append(m.group(1))
    res = []
    seen = set()
    for s in out:
        s = norm(s).rstrip(".,;:")
        s = s.rstrip("\u2026").rstrip(".")
        if len(s) < MIN or s in seen:
            continue
        # skip paths of the evolve scratch dir, digest dir names and ids that name only the run
        if "gx-evolve-digests" in s or s.startswith("/private/tmp") or s.startswith("/var/folders"):
            continue
        seen.add(s)
        res.append(s)
    return res


def label(blk):
    k = blk["kind"]
    if k in ("result", "result_err"):
        return ("%s:%s" % ("result(err)" if k == "result_err" else "result", blk.get("tool") or "?"))
    if k == "tool_use":
        return "tool call:%s" % blk["tool"]
    return {"asst_text": "assistant text", "user_text": "user text", "thinking": "thinking"}.get(k)


def load_run(path, digdir):
    rows = [json.loads(l) for l in open(path)]
    fus = []
    for d in rows:
        if d.get("type") != "assistant":
            continue
        c = d["message"].get("content")
        for x in c if isinstance(c, list) else []:
            if x.get("type") == "tool_use" and x["name"] == "Write":
                t = x["input"].get("content", "")
                fn = x["input"].get("file_path", "")
                if re.match(r"---\s*\ncategory:", t) or re.search(r"[Ss]een again", t[:300]):
                    fus.append(t)
    sid = os.path.basename(path)[:-6]
    reports = []
    consult = []
    for sp in sorted(glob.glob(os.path.join(os.path.dirname(path), sid, "subagents", "*.jsonl"))):
        srows = [json.loads(l) for l in open(sp)]
        model = ""
        texts = []
        for d in srows:
            if d.get("type") != "assistant":
                continue
            m = d["message"]
            model = m.get("model") or model
            c = m.get("content")
            for x in c if isinstance(c, list) else []:
                if x.get("type") == "tool_use" and x["name"] == "Write" and x["input"].get("file_path", "").endswith(".md"):
                    texts.append(x["input"].get("content", ""))
                if x.get("type") == "tool_use" and x["name"] == "SubagentHandback":
                    t = x["input"].get("message", "")
                    if len(t) > 400:
                        texts.append(t)
        if "opus" in model:
            consult += texts
        else:
            reports += texts
    digests = []
    for f in sorted(glob.glob(digdir + "/*.md")):
        text = open(f, encoding="utf-8", errors="replace").read()
        digests.append((f, "-sub-agent-" in os.path.basename(f), P.parse(text)))
    return fus, reports, consult, digests


def build_labels(digests):
    by = collections.defaultdict(list)
    for f, is_sub, blocks in digests:
        for blk in blocks:
            lb = label(blk)
            if lb is None:
                continue
            if is_sub:
                lb = "SUB " + lb
            by[lb].append(blk["text"] if blk["kind"] not in ("result", "result_err") else P.result_body(blk["text"]))
    return {k: norm("\n".join(v)) for k, v in by.items()}


def found_in(span, hay):
    s = norm(span)
    esc = norm(json.dumps(span, ensure_ascii=False)[1:-1])
    if s in hay or esc in hay:
        return "full"
    if len(s) > 60 and (s[:40] in hay):
        return "prefix"
    return None


def coarse(lb):
    sub = lb.startswith("SUB ")
    b = lb[4:] if sub else lb
    b = re.sub(r":(Edit|Write|MultiEdit)$", ":Edit/Write", b)
    if b.startswith("result(err)"):
        c = "tool result, error"
    elif b.startswith("result:Bash"):
        c = "tool result, Bash"
    elif b.startswith("result:Read"):
        c = "tool result, Read"
    elif b.startswith("result:Edit/Write"):
        c = "tool result, Edit/Write"
    elif b.startswith("result:"):
        c = "tool result, other tools"
    elif b.startswith("tool call:Bash"):
        c = "tool call input, Bash"
    elif b.startswith("tool call:Edit/Write"):
        c = "tool call input, Edit/Write"
    elif b.startswith("tool call:"):
        c = "tool call input, other"
    else:
        c = b
    return c


def main():
    rows = [l.split("\t") for l in open(sys.argv[1]).read().splitlines()]
    sample = [r for r in rows if r[4] == "ondisk" and int(r[2]) >= 3]
    result = dict(runs=[], sets={"F": [], "R": [], "C": []})
    cut_names = [n for n, _ in K.CUTS]
    for ts, path, nsub, digdir, st in sample:
        fus, reports, consult, digests = load_run(path, digdir)
        labels = build_labels(digests)
        # cut text per cut: whole digest set joined
        cuttext = {}
        cutbytes = {}
        for name, fn in K.CUTS:
            parts = []
            tot = 0
            for f, is_sub, blocks in digests:
                new = fn(blocks, is_sub)
                parts.append("\n".join(new))
                tot += sum(P.b(x) for x in new)
            cuttext[name] = norm("\n".join(parts))
            cutbytes[name] = tot
        base_bytes = sum(P.b(blk["text"]) for f, is_sub, blocks in digests for blk in blocks)
        run = dict(ts=ts, path=path, digdir=digdir, ndigests=len(digests), base_bytes=base_bytes, cutbytes=cutbytes, nF=len(fus), nR=len(reports), nC=len(consult))
        for setname, texts in (("F", fus), ("R", reports), ("C", consult)):
            seen = set()
            for di, t in enumerate(texts):
                if setname == "F":
                    seen = set()
                for sp in spans_of(t):
                    if sp in seen:
                        continue
                    seen.add(sp)
                    where = {}
                    for lb, hay in labels.items():
                        r = found_in(sp, hay)
                        if r:
                            where[lb] = r
                    surv = {}
                    if where:
                        for name in cut_names:
                            surv[name] = bool(found_in(sp, cuttext[name]))
                    result["sets"][setname].append(dict(run=os.path.basename(path)[:8], doc=di, kind=("new" if texts[di].lstrip().startswith("---") else "seen") if setname == "F" else setname, span=sp, where=where, survives=surv))
        result["runs"].append(run)
        print(ts[:16], os.path.basename(path)[:8], "digests", len(digests), "F", len(fus), "R", len(reports), "C", len(consult), flush=True)
    json.dump(result, open(sys.argv[2], "w"))

    # tables
    print()
    for setname in ("F", "R", "C"):
        L = result["sets"][setname]
        found = [x for x in L if x["where"]]
        print("== set %s: %d spans, found in a digest %d (%.0f%%), not found %d" % (setname, len(L), len(found), 100 * len(found) / max(len(L), 1), len(L) - len(found)))
        cnt = collections.Counter()
        uniq = collections.Counter()
        for x in found:
            cs = {coarse(lb) + (" (subagent digest)" if lb.startswith("SUB ") else "") for lb in x["where"]}
            for c in cs:
                cnt[c] += 1
            if len(cs) == 1:
                uniq[list(cs)[0]] += 1
        for c, n in cnt.most_common():
            print("   %-52s found in: %4d (%.0f%% of found)   found only there: %4d" % (c, n, 100 * n / len(found), uniq[c]))
        print("   cuts: spans found in uncut digests that no longer appear after the cut")
        for name in cut_names:
            lost = sum(1 for x in found if not x["survives"].get(name, True))
            print("   %-70s lost %3d of %3d = %5.1f%%" % (name, lost, len(found), 100 * lost / max(len(found), 1)))
        print()
    print("== per follow-up (set F): follow-ups with at least one quoted span; how many have digest-sourced evidence")
    docs = collections.defaultdict(list)
    for x in result["sets"]["F"]:
        docs[(x["run"], x["doc"])].append(x)
    for kind in ("new", "seen", "all"):
        D = {k: v for k, v in docs.items() if kind == "all" or v[0]["kind"] == kind}
        withdig = {k: v for k, v in D.items() if any(s["where"] for s in v)}
        print("  %s: %d follow-ups with quoted spans, %d (%.0f%%) have at least one span found in a digest, %d have none" % (kind, len(D), len(withdig), 100 * len(withdig) / max(len(D), 1), len(D) - len(withdig)))
        # primary part: the part that holds most of the follow-up's found spans
        prim = collections.Counter()
        anyp = collections.Counter()
        for k, v in withdig.items():
            c = collections.Counter()
            for s in v:
                if s["where"]:
                    for cc in {coarse(lb).replace(" (subagent digest)", "") for lb in s["where"]}:
                        c[cc] += 1
            top = c.most_common(1)[0][0]
            prim[top] += 1
            for cc in c:
                anyp[cc] += 1
        for cc, n in prim.most_common():
            print("     most spans in %-34s %3d follow-ups; any span in it: %3d" % (cc, n, anyp[cc]))
        for name in cut_names:
            lost_any = 0
            lost_all = 0
            for k, v in withdig.items():
                fs = [s for s in v if s["where"]]
                gone = [s for s in fs if not s["survives"].get(name, True)]
                if gone:
                    lost_any += 1
                if len(gone) == len(fs):
                    lost_all += 1
            print("     %-70s follow-ups losing >=1 span: %3d (%.0f%%), losing all digest spans: %3d (%.0f%%)" % (name, lost_any, 100 * lost_any / max(len(withdig), 1), lost_all, 100 * lost_all / max(len(withdig), 1)))
    print()
    print("== bytes per cut over the sampled runs' digests")
    tb = sum(r["base_bytes"] for r in result["runs"])
    print("   base total bytes %d over %d digests" % (tb, sum(r["ndigests"] for r in result["runs"])))
    for name in cut_names:
        cb = sum(r["cutbytes"][name] for r in result["runs"])
        print("   %-70s saves %9d bytes = %5.1f%%" % (name, tb - cb, 100 * (tb - cb) / tb))


main()
````

### notfound.py

````python
import json, re, collections, sys
r = json.load(open(sys.argv[1]))
for sn in "FRC":
    L = [x for x in r["sets"][sn] if not x["where"]]
    c = collections.Counter()
    for x in L:
        s = x["span"]
        if re.search(r"\.(go|md|ts|tsx|yml|json|sh)(:\d+(-\d+)?)?$", s) or re.search(r"[\w/.-]+\.(go|md|ts|tsx):\d+", s):
            c["file or file:line ref (code, skill, doc)"] += 1
        elif "..." in s or "\u2026" in s:
            c["abbreviated with ..."] += 1
        else:
            c["other (paraphrase, derived number, ticket text)"] += 1
    print(sn, len(L), dict(c))
````

### sample.py

````python
import json, collections, random, sys
r = json.load(open(sys.argv[1]))
docs = collections.defaultdict(list)
for x in r["sets"]["F"]:
    docs[(x["run"], x["doc"])].append(x)
random.seed(3)
ks = [k for k, v in docs.items() if v[0]["kind"] == "new"]
for k in random.sample(ks, 7):
    print("##", k)
    for s in docs[k][:5]:
        print("   ", s["span"][:90].replace(chr(10), " "), "->", sorted(set(w.replace("SUB ", "sub:") for w in s["where"]))[:4] or "NOT IN DIGEST")
````

### cost.py

````python
"""What the digest bytes cost the helpers that read them.

Usage: cost.py EVOLVE_LIST.tsv
Per agent (main, Sonnet deep-readers, Opus consultant) of every post-Nov 26 evolve run with 3+ subagents:
 - cost, deduplicated by (message id, request id), priced like ralphloop/metrics/pricing.go (Sonnet 5.5 and Opus 5.5 rows)
 - tokens that entered the context through tool results of digest reads (context growth of the next turn minus the output of this turn)
 - digest-attributable cost = tokens x (cache write price + cache read price x number of later turns)
"""
import sys, os, re, json, glob, statistics as S, collections

# ralphloop/metrics/pricing.go rows: (input, write5m, write1h, read, output) USD per MTok
PRICE = {"sonnet": (2, 2.5, 4, 0.10, 10), "opus": (4, 5, 8, 0.20, 20)}


def tier(model):
    m = (model or "").lower()
    if "opus" in m:
        return "opus"
    if "sonnet" in m:
        return "sonnet"
    return "sonnet"


def turn_cost(model, u):
    p = PRICE[tier(model)]
    inp = u.get("input_tokens", 0) or 0
    cr = u.get("cache_read_input_tokens", 0) or 0
    cc = u.get("cache_creation_input_tokens", 0) or 0
    c1 = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0) or 0
    out = u.get("output_tokens", 0) or 0
    return (inp * p[0] + (cc - c1) * p[1] + c1 * p[2] + cr * p[3] + out * p[4]) / 1e6


def text_of(c):
    if isinstance(c, str):
        return c
    return " ".join(y.get("text", "") for y in c if isinstance(y, dict))


def analyze(path):
    turns = collections.OrderedDict()  # key -> dict(usage, model, tools[])
    results = {}  # tool_use_id -> chars
    uses = {}
    for line in open(path):
        try:
            d = json.loads(line)
        except Exception:
            continue
        m = d.get("message", {})
        if d.get("type") == "assistant":
            key = (m.get("id"), d.get("requestId"))
            if not key[0]:
                continue
            e = turns.setdefault(key, dict(usage=None, model=None, tools=[]))
            if m.get("usage"):
                e["usage"] = m["usage"]
                e["model"] = m.get("model")
            for x in m.get("content", []) if isinstance(m.get("content"), list) else []:
                if x.get("type") == "tool_use" and x["id"] not in [t[0] for t in e["tools"]]:
                    inp = x.get("input", {})
                    s = inp.get("command") or inp.get("file_path") or inp.get("pattern") or ""
                    e["tools"].append((x["id"], x["name"], s))
        elif d.get("type") == "user":
            c = m.get("content")
            for x in c if isinstance(c, list) else []:
                if isinstance(x, dict) and x.get("type") == "tool_result":
                    cc = x.get("content")
                    results[x["tool_use_id"]] = len(text_of(cc)) if cc is not None else 0
    keys = [k for k, e in turns.items() if e["usage"]]
    cost = 0.0
    digest_tokens = 0
    digest_cost = 0.0
    digest_chars = 0
    digest_calls = 0
    n = len(keys)
    ctx = []
    for k in keys:
        u = turns[k]["usage"]
        ctx.append((u.get("input_tokens", 0) or 0) + (u.get("cache_read_input_tokens", 0) or 0) + (u.get("cache_creation_input_tokens", 0) or 0))
        cost += turn_cost(turns[k]["model"], u)
    for i, k in enumerate(keys):
        e = turns[k]
        dig = [t for t in e["tools"] if "gx-evolve-digests" in t[2]]
        if not dig:
            continue
        chars_all = sum(results.get(t[0], 0) for t in e["tools"]) or 1
        chars_dig = sum(results.get(t[0], 0) for t in dig)
        digest_chars += chars_dig
        digest_calls += len(dig)
        if i + 1 < n:
            out = e["usage"].get("output_tokens", 0) or 0
            new = max(ctx[i + 1] - ctx[i] - out, 0)
            tk = new * chars_dig / chars_all
            p = PRICE[tier(e["model"])]
            u2 = turns[keys[i + 1]]["usage"]
            cc = u2.get("cache_creation_input_tokens", 0) or 0
            c1 = (u2.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0) or 0
            w = (((cc - c1) * p[1] + c1 * p[2]) / cc) if cc else p[1]
            later = max(n - (i + 2), 0)
            digest_tokens += tk
            digest_cost += tk * (w + p[3] * later) / 1e6
    ncalls = sum(len(e["tools"]) for e in turns.values())
    return dict(cost=cost, turns=n, calls=ncalls, digest_chars=digest_chars, digest_calls=digest_calls, digest_tokens=digest_tokens, digest_cost=digest_cost,
                model=next((turns[k]["model"] for k in keys), ""))


def main():
    rows = [l.split("\t") for l in open(sys.argv[1]).read().splitlines()]
    agents = {"main": [], "sonnet": [], "opus": []}
    for ts, path, nsub, dig, st in rows:
        if int(nsub) < 3:
            continue
        a = analyze(path)
        a["run"] = os.path.basename(path)[:8]
        a["ondisk"] = st == "ondisk"
        agents["main"].append(a)
        sid = os.path.basename(path)[:-6]
        for sp in sorted(glob.glob(os.path.join(os.path.dirname(path), sid, "subagents", "*.jsonl"))):
            b = analyze(sp)
            b["run"] = a["run"]
            b["ondisk"] = a["ondisk"]
            agents["opus" if tier(b["model"]) == "opus" and "opus" in b["model"].lower() else "sonnet"].append(b)
    print("runs with 3+ subagents after Nov 26:", len(agents["main"]))
    run_total = collections.defaultdict(float)
    for k in agents:
        for a in agents[k]:
            run_total[a["run"]] += a["cost"]
    print("median run total $%.2f" % S.median(run_total.values()))
    for k in ("main", "sonnet", "opus"):
        L = agents[k]
        tot = sum(a["cost"] for a in L)
        dc = sum(a["digest_cost"] for a in L)
        print("== %s: %d agents, total $%.2f, median $%.3f, calls median %d, digest calls total %d, digest chars total %d, digest-attributable $%.2f (%.1f%% of its cost)" % (
            k, len(L), tot, S.median(a["cost"] for a in L), S.median(a["calls"] for a in L), sum(a["digest_calls"] for a in L), sum(a["digest_chars"] for a in L), dc, 100 * dc / tot))
    print("sum over runs: main $%.2f sonnet $%.2f opus $%.2f; digest-attributable (sonnet) $%.2f = %.1f%% of all evolve spend" % (
        sum(a["cost"] for a in agents["main"]), sum(a["cost"] for a in agents["sonnet"]), sum(a["cost"] for a in agents["opus"]),
        sum(a["digest_cost"] for a in agents["sonnet"]),
        100 * sum(a["digest_cost"] for a in agents["sonnet"]) / sum(sum(a["cost"] for a in agents[k]) for k in agents)))
    L = [a for a in agents["sonnet"] if a["digest_calls"] > 0]
    print("Sonnet deep-readers with digest reads:", len(L))
    print("  median digest chars read %d, tokens %d, median digest-attributable $%.3f of $%.3f (%.0f%%)" % (
        S.median(a["digest_chars"] for a in L), S.median(a["digest_tokens"] for a in L), S.median(a["digest_cost"] for a in L), S.median(a["cost"] for a in L),
        100 * S.median(a["digest_cost"] / a["cost"] for a in L)))
    print("  chars per token measured: %.2f" % (sum(a["digest_chars"] for a in L) / max(sum(a["digest_tokens"] for a in L), 1)))
    # OLS cost ~ a + b*chars and calls ~ a + b*chars
    xs = [a["digest_chars"] / 1e5 for a in L]
    for name, ys in (("cost $", [a["cost"] for a in L]), ("calls", [a["calls"] for a in L]), ("turns", [a["turns"] for a in L])):
        mx, my = S.mean(xs), S.mean(ys)
        b = sum((x - mx) * (y - my) for x, y in zip(xs, ys)) / sum((x - mx) ** 2 for x in xs)
        a0 = my - b * mx
        r = sum((x - mx) * (y - my) for x, y in zip(xs, ys)) / (sum((x - mx) ** 2 for x in xs) * sum((y - my) ** 2 for y in ys)) ** 0.5
        print("  %s = %.3f + %.3f per 100K digest chars read (r=%.2f)" % (name, a0, b, r))
    print("  buckets by digest chars read:")
    for lo, hi in ((0, 30000), (30000, 80000), (80000, 150000), (150000, 300000), (300000, 10 ** 9)):
        B = [a for a in L if lo <= a["digest_chars"] < hi]
        if B:
            print("   %7d-%9d n=%3d median cost $%.3f calls %d digest-attributable $%.3f (%.0f%%)" % (lo, hi, len(B), S.median(a["cost"] for a in B), S.median(a["calls"] for a in B),
                  S.median(a["digest_cost"] for a in B), 100 * S.median(a["digest_cost"] / a["cost"] for a in B)))
    print("  Sonnet agents with 0 digest reads (maybe read via other commands):", len(agents["sonnet"]) - len(L))


main()
````

### readfrac.py

````python
"""How much of its assigned digests a Sonnet deep-reader pulls into context, and how (whole read, slice, search).

Usage: readfrac.py EVOLVE_LIST.tsv   (only runs whose digest dir is still on disk)
"""
import sys, os, re, json, glob, statistics as S, collections


def text_of(c):
    if isinstance(c, str):
        return c
    return " ".join(y.get("text", "") for y in c if isinstance(y, dict))


def kind(name, s):
    if name == "Read":
        return "Read tool"
    if name != "Bash":
        return "other tool"
    c = s
    if re.search(r"\b(rg|grep)\b", c):
        return "Bash rg/grep"
    if re.search(r"\b(head|tail)\b", c):
        return "Bash head/tail slice"
    if re.search(r"\bsed -n\b", c):
        return "Bash sed -n slice"
    if re.search(r"\bcat\b", c):
        return "Bash cat"
    if re.search(r"\bwc\b|\bls\b", c):
        return "Bash wc/ls"
    return "Bash other"


rows = [l.split("\t") for l in open(sys.argv[1]).read().splitlines()]
ratios = []
bykind = collections.Counter()
nread = 0
for ts, path, nsub, digdir, st in rows:
    if st != "ondisk" or int(nsub) < 3:
        continue
    files = {os.path.basename(f): os.path.getsize(f) for f in glob.glob(digdir + "/*.md")}
    sid = os.path.basename(path)[:-6]
    for sp in sorted(glob.glob(os.path.join(os.path.dirname(path), sid, "subagents", "*.jsonl"))):
        rws = [json.loads(l) for l in open(sp)]
        brief = ""
        for d in rws:
            if d.get("type") == "user":
                brief = text_of(d["message"]["content"])
                break
        model = next((d["message"].get("model") for d in rws if d.get("type") == "assistant" and d["message"].get("model")), "")
        if "opus" in (model or ""):
            continue
        names = set(re.findall(r"[0-9]+[a-z]?-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.md", brief))
        assigned = sum(files.get(n, 0) for n in names)
        subs = 0
        if re.search(r"sub-?agent", brief):
            for n in names:
                pre = n[:-3]
                for f, sz in files.items():
                    if f.startswith(pre + "-sub-agent-"):
                        subs += sz
        uses = {}
        chars = 0
        for d in rws:
            m = d.get("message", {})
            c = m.get("content")
            if not isinstance(c, list):
                continue
            for x in c:
                if not isinstance(x, dict):
                    continue
                if x.get("type") == "tool_use":
                    inp = x.get("input", {})
                    s = inp.get("command") or inp.get("file_path") or ""
                    if "gx-evolve-digests" in s:
                        uses[x["id"]] = kind(x["name"], s)
                if x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                    n_ = len(text_of(x.get("content")))
                    bykind[uses[x["tool_use_id"]]] += n_
                    chars += n_
        if assigned and chars:
            ratios.append((chars / assigned, chars, assigned, subs))
            nread += 1
print("deep-readers with a digest assignment found:", nread)
print("chars pulled into context / bytes of the named main digests: median %.2f mean %.2f p10 %.2f p90 %.2f" % (
    S.median(r[0] for r in ratios), S.mean(r[0] for r in ratios), sorted(r[0] for r in ratios)[int(0.1 * len(ratios))], sorted(r[0] for r in ratios)[int(0.9 * len(ratios))]))
print("share of deep-readers that pull less than the named digest size: %.0f%%" % (100 * sum(1 for r in ratios if r[0] < 1) / len(ratios)))
print("median assigned main-digest bytes %d; median chars pulled %d; agents with named sub digests: %d" % (S.median(r[2] for r in ratios), S.median(r[1] for r in ratios), sum(1 for r in ratios if r[3] > 0)))
tot = sum(bykind.values())
for k, v in bykind.most_common():
    print("   %-24s %10d chars = %.1f%% of digest chars pulled" % (k, v, 100 * v / tot))
````

### subshare.py

````python
import json, glob, os, sys
rows = [l.split("\t") for l in open(sys.argv[1]).read().splitlines()]
def tx(c):
    return c if isinstance(c, str) else " ".join(y.get("text", "") for y in c if isinstance(y, dict))
sub = 0; allc = 0; ag = 0; agsub = 0
for ts, p, n, dg, st in rows:
    if int(n) < 3: continue
    sid = os.path.basename(p)[:-6]
    for sp in glob.glob(os.path.join(os.path.dirname(p), sid, "subagents", "*.jsonl")):
        uses = {}
        issub = False
        model = ""
        for l in open(sp):
            d = json.loads(l); m = d.get("message", {}); c = m.get("content")
            if d.get("type") == "assistant" and m.get("model"): model = m["model"]
            if not isinstance(c, list): continue
            for x in c:
                if not isinstance(x, dict): continue
                if x.get("type") == "tool_use":
                    i = x.get("input", {}); s = i.get("command") or i.get("file_path") or ""
                    if "gx-evolve-digests" in s: uses[x["id"]] = "sub-agent" in s
                if x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                    k = len(tx(x.get("content")))
                    allc += k
                    if uses[x["tool_use_id"]]: sub += k; issub = True
        if "opus" not in model and uses:
            ag += 1; agsub += issub
print("digest chars pulled", allc, "from calls naming a sub-agent digest", sub, "%.1f%%" % (100 * sub / allc), "agents", ag, "agents with such a call", agsub)
````

### peek.py

````python
"""Print the brief, tool calls (short) and final report of each subagent of a run. Usage: peek.py MAIN.jsonl [N_CALLS] [REPORT_CHARS]"""
import json, sys, os, glob
main = sys.argv[1]
sid = os.path.basename(main)[:-6]
for sp in sorted(glob.glob(os.path.join(os.path.dirname(main), sid, "subagents", "*.jsonl"))):
    rows = [json.loads(l) for l in open(sp)]
    model = next((r["message"].get("model") for r in rows if r.get("type") == "assistant" and r["message"].get("model")), "?")
    print("=====", os.path.basename(sp), model, len(rows))
    first = next(r for r in rows if r.get("type") == "user")
    c = first["message"]["content"]
    t = c if isinstance(c, str) else " ".join(x.get("text", "") for x in c if isinstance(x, dict))
    print("BRIEF:", t[:1500])
    calls = []
    last_text = None
    for r in rows:
        if r.get("type") != "assistant":
            continue
        for x in r["message"].get("content", []) if isinstance(r["message"].get("content"), list) else []:
            if x.get("type") == "tool_use":
                inp = x["input"]
                calls.append(x["name"] + ":" + str(inp.get("command") or inp.get("file_path") or inp.get("message") or "")[:110].replace("\n", " "))
                if x["name"] == "SubagentHandback":
                    last_text = inp.get("message")
            elif x.get("type") == "text":
                last_text = x["text"]
    print("CALLS:", len(calls))
    for c_ in calls[:int(sys.argv[2]) if len(sys.argv) > 2 else 12]:
        print("   ", c_)
    print("REPORT:", (last_text or "")[:int(sys.argv[3]) if len(sys.argv) > 3 else 1800])
````

The first measurement run of `measure.py` carried a result-to-call pairing that used only the previous assistant turn; the `dparse.py` above uses the FIFO queue the figures in this note come from. `find_evolve.py` takes the digest dir from the first `gx-evolve-digests-<n>` path in the main transcript and marks it `ondisk` when it still holds files; on the run of this note that gave 13 runs with 3 or more subagents.
