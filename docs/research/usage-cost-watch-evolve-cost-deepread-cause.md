# gx-evolve cost doubling since Nov 26: cause from the transcripts

Map ticket: `gx:usage-cost-watch-evolve-cost/01` (Evolve deepread cost cause). Everything below is measured from Claude Code transcripts under `~/.claude/projects/` (main sessions and `<session>/subagents/*.jsonl`). No evolve run was replayed. Dates are 2026, UTC from the transcript `timestamp` field.

## Summary

- The doubling is real and starts with the first evolve run on Nov 26 14:09. Median evolve run (runs with 3 or more subagents): Nov 7 to Nov 25 $2.35 over 68 runs, Nov 26 to Dec 1 $4.71 over 16 runs, Dec 2 to Dec 6 $5.89 over 18 runs.
- Same-size band (25 to 50 tickets, 3 to 12 flagged; 24 runs before with median 36 tickets and 8 flagged, 6 runs after with median 31 tickets and 8 flagged): median $2.30 before, $4.92 after. Subagent spend alone went from $1.66 to $3.81.
- The extra spend is in the subagents. Main session went from a $0.70 median to $0.97. Sonnet deep-readers went from 4.9 to 11.6 tool calls each and from $0.19 to $0.34 each. The Opus consultant went from 11.6 to 38.4 tool calls and from $0.55 to $1.40.
- Before Nov 26 deep-readers read digests and nothing else (0.01 repo searches per agent). After, each one runs 1.55 repo `rg`/`sed`/`cat` calls, 0.57 transcript `jq` calls, 0.16 run-log calls and reads skill and Go files to check claims. The consultant runs 15.6 repo searches per agent, up from 2.7.
- Nothing in the instructions or tooling changed on Nov 26: the skill text (9,993 characters, identical from Nov 12 to Dec 1), the subagent system context, the Claude Code version (2.1.332 had a cheap run on Nov 25 21:16), the models (Sonnet 5.5 for main and deep-reads, Opus 5.5 for the consultant on every run) and the digest format are all unchanged. The last `skills/gx-evolve` commit before Nov 30 is `37a22982e` on Nov 12; `cmd/evolve` has commits on Nov 22, Nov 28 and Nov 29 only, none on Nov 25 or Nov 26.
- What did change: the digests the subagents read are 2.4 times bigger (median 57K characters read per deep-reader before, 136K after). At equal digest size the subagents still make about twice the tool calls (60K to 150K characters: 5 before, 9 after; over 150K: 6 before, 13 after).
- A1 verdict: half holds. Searching outside the digests carries about 80 percent of the extra subagent spend. No transcript shows that an instruction or input change brings the run back to $2.4, or that it keeps the Retro findings. The trigger of the searching is not visible in any transcript (see "What a replay would need").

## Runs compared

All rows are `/gx-evolve` main sessions in `~/.claude/projects/-Users-david-dev-gx-one-offs-item-54/`, priced with the `ralphloop/metrics/pricing.go` table (copied into `analyze.py` below) after keeping the last line per (message id, request id).

| Run (main transcript) | Start | CC version | Tickets / flagged | Main | Sonnet subs | Consultant | Total |
|---|---|---|---|---|---|---|---|
| `51266d49-bb31-4cfb-ae6d-63ea92e6f8e7` | Nov 17 12:07 | 2.1.325 | 28 / 6 | $0.60 | $1.22 (5 agents, 30 calls) | $0.41 (6 calls) | $2.22 |
| `505941ba-2a35-4282-9908-9d741278107f` | Nov 25 16:08 | 2.1.331 | 44 / 8 | $0.80 | $1.60 (8, 36 calls) | $0.65 (13 calls) | $3.05 |
| `8b0ca117-9f2b-4903-a031-dc8c54e62a9e` | Nov 25 21:16 | 2.1.332 | 36 / 8 | $0.67 | $1.39 (7, 43 calls) | $0.48 (9 calls) | $2.54 |
| `1a79f34d-623b-49a7-b8c7-9c2755e71f92` | Nov 26 14:09 | 2.1.332 | 29 / 11 | $1.13 | $2.90 (8, 86 calls) | $2.59 (80 calls) | $6.62 |
| `0074a416-d140-4f1f-b42f-ce67604ab1df` (item-61) | Nov 29 21:00 | 2.1.332 | 29 / 3 | $0.82 | $1.62 (6, 48 calls) | $1.57 (52 calls) | $4.00 |
| `a56b25ac-1ac3-4cd4-abc0-c8252159f621` (item-64) | Nov 30 20:18 | 2.1.332 | 32 / 8 | $1.46 | $2.60 (8, 97 calls) | $1.58 (52 calls) | $5.64 |

The two item-61 and item-64 rows are in `-Users-david-dev-gx-one-offs-item-61/` and `-Users-david-dev-gx-one-offs-item-64/`. Ticket and flagged counts come from the `gx evolve inputs` table in each main transcript (`epics.py`).

### Instructions each subagent got

- Main sessions load the same `/gx-evolve` skill text before and after: the skill message in each main session is 9,993 characters from Nov 12 to Dec 1 (`skilltext.py`; 9,999 to 10,095 characters on some days is the longer epic argument). It grows to 12,150 characters on Dec 2 06:43 (the Nov 30 to Dec 2 skill commits, listed below).
- The brief each subagent receives is written by the main session, not by the skill; it varies run to run. Example before (`8b0ca117...` sub `agent-a2999fcc70ed16db5.jsonl` line 1): "Tickets 31a and 31b (fix tickets of code-review 31; no flags). Read digests 31a-*.md and 31b-*.md in .../gx-evolve-digests-1573057805. Report what in the tooling or process cost time ... Under 500 words." Example after (`1a79f34d...` sub `agent-aa53d58f7c1cbaa5c.jsonl` line 1): "Retro of gx epic back-fwd-nav-impl. Ticket gx:back-fwd-nav-impl/09 (implement). Flag row: budget 42000, WORK 109151, 550s, $6.91; flags context-overrun, slow. Digest (large, read all in chunks): .../09-6bf962da-....md ... Say where the tokens and wall time went ... Do not edit anything."
- After Nov 26 the main pastes a flag row with `WORK` and budget numbers into most deep-read briefs; before it often wrote "no flags" or a bare ticket list. Controlled by what the brief mentions (`flagsplit.py` counts "overrun", "slow", "no flags"), the effect stays: briefs that mention an overrun cost a median $0.21 and 6.1 calls before, $0.35 and 12.5 calls after. Briefs with no flag mentioned (`noflag`) went from $0.16 and 4.0 calls to $0.18 and 6.0 calls.
- The consultant brief has the same length and shape on both sides (1.1K to 2.9K characters; `opus.py`). After Nov 26 most briefs add "followups.txt ... large; search it with rg" and one adds task 3 "Verify in code the factual claims that drive a decision" (`1a79f34d...` sub `agent-a5746607f7c169c7d.jsonl` line 1). Later briefs do not repeat that sentence but the calls stay high.
- What every subagent starts with is unchanged: the "instructions" and "session_context" attachments and the one-line SubagentHandback reminder are identical by size and hash before and after Nov 26 (`instr.py`, `reminder.py`). The Agent calls carry the same keys, `subagent_type` and `model` (`agentkeys.py`: 319 of 406 Sonnet briefs before and 221 of 235 after name `general-purpose`; none sets an effort).
- `gx evolve inputs` handed the same output shape: the table with `WORK` (added Nov 12, commit `37a22982e`), the launch rows (Nov 22, `88eee713b`). No commit to `cmd/evolve` between Nov 23 and Nov 28.

### What each subagent read

Tool calls per agent (`cats.py`, all 112 runs with subagents, split at Nov 26):

| Calls per agent | Sonnet before (409 agents) | Sonnet after (235) | Opus before (67) | Opus after (44) |
|---|---|---|---|---|
| Digest reads (Read or Bash on the digest dir) | 3.72 | 5.01 | 0.04 | 0.00 |
| Repo search or read (`rg`, `sed`, `cat`, `fd` in the checkout, skills, `.ai`) | 0.01 | 1.55 | 2.70 | 15.55 |
| `gx tickets show/log/...` | 0.10 | 0.97 | 5.94 | 11.82 |
| `jq` or python on a Claude transcript `.jsonl` | 0.00 | 0.57 | 0.00 | 0.14 |
| `run-log` | 0.00 | 0.16 | 0.06 | 0.14 |
| `raw.log` | 0.00 | 0.01 | 0.00 | 0.00 |
| `git log/show/diff` | 0.00 | 0.27 | 0.09 | 2.55 |
| Reads of the main's `joined.md`, `followups.txt`, reports | 0.01 | 0.20+0.48 | 0.99+0.66 | 0.75+4.86 |

Counts of calls outside digests, scratchpad and the `gx tickets` CLI, all deep-readers after Nov 26 (`outside_samples.py`, 718 calls): 415 aim at skills, `.ai/`, `CLAUDE.md`, docs; 338 at Go source; 278 at ticket files; 149 at Claude transcripts; 96 at git history; 39 at `run-log`; 3 at `raw.log`. What they look for, with the transcript and line:

- Quoting skill lines as evidence: `agent-a37ade825919e2436.jsonl` (item-61, `0074a416...`) line 26 `cat .ai/index.md; jq '{scripts,devDependencies}' webui/package.json; rg -n -i 'prettier|oxfmt|biome|format' .ai AGENTS.md`, line 30 `cat CLAUDE.md AGENTS.md`, line 36 `Read skills/gx-implement/SKILL.md`. Its report (line 44) cites `SKILL.md:123`, `SKILL.md:64` and `SKILL.md:392`. The digest never showed these.
- Checking where the tokens went in the implementer's own session: `agent-aa53d58f7c1cbaa5c.jsonl` (`1a79f34d...`) lines 44 to 56 write `u.py` and run it on `~/.claude/projects/-Users-david-dev-gx-back-fwd-nav-impl-item-09/6bf962da-....jsonl`; line 64 runs `jq -s` on the same JSONL; lines 68 and 71 `rg` `ralphloop/metrics` and `transcript/transcript.go` for how tokens are summed.
- Verifying the Go code behind a flag or a claim: `agent-ab7b88ad...` and others in item-72 (Dec 2) `rg -n 'func ResolveWriteRef' -A45 ... -g '*.go'`; `agent-a647562b...` (Nov 29) `sed -n 40,118p cmd/ticketsflow/tickets_draft_check.go`.
- Run log and agent log: `agent-af559402...` (Nov 28) `jq ... select(.ticket=="61a" ...)` on the epic run log; `agent-a704918c...` (Dec 2) `sed -E ... $L | rg -a -n -i 'weekly limit|usage limit|...'` on `/Users/david/.local/state/gx/agents/gx/optimize-triage-impl-iter-10/raw.log`.
- The consultant (`1a79f34d...` sub `agent-a5746607f7c169c7d.jsonl`, 80 calls, $2.59): lines 27 to 44 `rg` the token-summing code in `ralphloop/metrics/report_metrics.go` and `transcript/transcript.go`; lines 48 to 126 read `cmd/tickets/tickets_finish_guard.go`, `check/run.go`, `skills/gx-implement/SKILL.md`, `/Users/david/.local/share/gx/check/gx.jsonl`, and run `git cat-file`/`git log` on commits; lines 142 to 300 check ticket files, estimates code and dedupe queries. The consultant before (`505941ba...` sub `agent-a7eef129cc45920b7.jsonl`, 13 calls, $0.65) runs only `gx tickets` queries, line 18 to 85.
- The main brief that called for it: the consultant's task 3 "Verify in code the factual claims that drive a decision, above all J1, J3, J4, J11, J17, J23, J26" (same transcript, line 1).

Where the cost sits (`turnshare.py`, deduped turn costs; a turn counts as "outside" when it issues a call that is not a digest read, a scratch or report read, a `gx tickets` call or a write):

| Agents | Total | Turns that issue outside calls | Cost from the first outside call on |
|---|---|---|---|
| Sonnet before (409) | $76.00 | $0.56 (1%) | $1.20 (2%) |
| Sonnet after (235) | $80.43 | $30.14 (37%) | $44.75 (56%) |
| Opus before (67) | $36.54 | $13.05 (36%) | $23.09 (63%) |
| Opus after (44) | $61.61 | $34.77 (56%) | $54.02 (88%) |

Subagent spend per run: $1.65 before, $3.23 after (a difference of $1.58). The outside-call turns grew by $0.69 (Sonnet) plus $0.60 (Opus) per run, 82 percent of the difference. The rest is the larger digests.

### Claude Code version and model

- Main sessions and subagents record `version` on every line. Evolve main versions by first run: 2.1.319 (Nov 7 to Nov 15), 2.1.325 (Nov 16 to Nov 18), 2.1.328 (Nov 19 to Nov 21), 2.1.330 (Nov 21 to Nov 24), 2.1.331 (Nov 25 08:08 to 16:08), 2.1.332 (Nov 25 21:16 to Dec 1), 2.1.334 (Dec 2 06:43 on). Subagents carry the same version as their main.
- The only version change near Nov 26 is 2.1.331 to 2.1.332 between Nov 25 16:08 and 21:16. The first 2.1.332 evolve run (`8b0ca117...`, Nov 25 21:16) is cheap ($2.54, seven Sonnet agents with 43 calls and 12 searches, all in digests). The jump comes with the next run, Nov 26 14:09, on the same version. 2.1.334 (Dec 2) changed nothing in cost: median $5.89 after it against $4.71 before. So the version is not the trigger, with one run on 2.1.332 as the only counter-example; the 2.1.332 data cannot split "version" from "date".
- Models: the main and every deep-reader use `claude-sonnet-5-5` on all 168 runs (643 Sonnet subagent transcripts); the consultant uses `claude-opus-5-5` (111 transcripts); one subagent used `claude-fable-5-1`. No change near Nov 26 (`daily.py` and the model counts in `driver.py` output).
- Line-type mix of the transcripts is stable across versions: `api-request-blob` and `attachment` lines exist since 2.1.319 (`linetypes.py`); assistant lines repeat each response about 2 times in every version (1.76 on 2.1.319 to 2.17 on 2.1.332; `dups.py`), so the duplicate-line behavior is not new on Nov 26.

## Digests

- Sub-agent digest files are always present, as the ticket says. Their format did not change: the digest read by a Nov 25 subagent (`8b0ca117...` sub `agent-a2999fcc70ed16db5.jsonl` line 26, 55,586 characters) and by a Nov 29 subagent (`0074a416...` sub `agent-a37ade825919e2436.jsonl` line 19, 27,759 characters) have the same `## Assistant`, `**Bash**` json block, `## User`, `**Result:**` layout (`digtext.py`).
- The digest files themselves are gone for runs before Dec 3 (the temp dirs under `/var/folders/.../T/gx-evolve-digests-*` are empty, `digsize.py`), so old and new files cannot be compared on disk. The bytes the subagents read are in their transcripts: median digest characters read per deep-reader 57,017 before and 135,593 after (mean 71,406 and 181,368). Deep-readers whose digests were over 150K characters were 7 percent of reads before and 47 percent after (30 of 406, 107 of 228; `digread.py`).
- The digest code: no change to `cmd/evolve/evolve_inputs.go` or the digest producers between Nov 22 and Nov 28. Later digest commits: `d4c8fde35` Nov 28 14:01 (image blocks become placeholders), `54a0f934e` Dec 3 13:43 (config secrets), `6984fae89` Dec 3 13:47 (keep the full text of a person's reply). None can explain a step on Nov 26. Nothing in the transcripts shows the digests losing information: they still hold every tool call and its (trimmed) result. What the subagents go and fetch (the skill and doc text behind a rule, the Go code behind a flag, the implementer's own token use) was never in the digests, before or after Nov 26; the change is that they now fetch it.
- The sessions the digests come from are longer: the same-size band has the same median flagged count (8 before, 8 after), yet the digests the subagents read are 2.4 times bigger. Why the implementation sessions grew is the subject of the other milestones of the Initiative, not of this ticket.

## git log near Nov 26 and Dec 2

- `skills/gx-evolve`: no commit between Nov 12 17:21 (`37a22982e`, the `WORK` column) and Nov 30 22:02 (`0f5b63907`). Then: `0f5b63907` Nov 30 22:02 (Design session rows), `a33576a83` Nov 30 23:05 (map flags), `e4a6dbfde` Nov 30 23:20 (report files), `1550edb4f` Nov 30 23:22 (model and wait text), `429c8e379` Dec 1 00:01 (tracker doc split), `ee7066a61` Dec 1 00:21 (review fix tickets read only when flagged), `a0fd52fa7` Dec 1 00:47, `5f476ab0e` Dec 2 08:03 (work by largest session), `2aace714c`, `1eb626dfe`, `1ca13e3e3` Dec 3, `8225a3645` Dec 6.
- `cmd/evolve`: `88eee713b` Nov 22, `81efca6da` Nov 28 15:09, `59db18696` Nov 29, then Nov 30 and later. Nothing on Nov 25 or Nov 26.
- All commits Nov 25 12:00 to Nov 26 15:00 are product code for `better-diff-impl`, `draft-flow-fixes-impl` and `subagents-impl`; none touches skills, `.ai/`, `CLAUDE.md`, evolve or the transcript reader.
- The installed skill in the evolve sessions is the one from `~/.claude/skills`; its length is 9,993 characters through Dec 1 and 12,150 on Dec 2 06:43, which is the Dec 2 template change the ticket names. It does not explain Nov 26.

## Cause and A1

Cause, as far as the transcripts go:

1. Starting with the run of Nov 26 14:09, the deep-read Sonnet subagents and the Opus consultant read and search things that are not in the digests: skill and doc text, Go source, ticket files, the implementer's own raw transcript, the epic's run log, git history. Before Nov 26 they never did (0 outside calls in the 400 Sonnet agents from Nov 7 to Nov 25 apart from a handful). This explains about 80 percent of the extra subagent spend by turn cost (`turnshare.py`).
2. The digests are 2.4 times larger, because the implementation sessions are longer. That raises the cost of every deep-read, and bigger digests take more calls (digest reads per Sonnet agent rose from 3.7 to 5.0; the median agent with an over-150K digest makes 13 calls, against 6 before).
3. No instruction, input, template, tool or model change coincides with the step. The brief text that the main session writes shifted toward a pasted flag row with `WORK` and budget numbers, but briefs that name the same flag cost about twice as much after Nov 26 as before (`flagsplit.py`).

A1 ("The cost doubling comes from the deep-read subagents searching outside the digests; a change to their instructions or inputs brings the median back near $2.4 without losing Retro findings"):

- First half holds, with a correction: the consultant carries more of the extra subagent spend than the deep-readers (about 55 percent against 45 percent: $0.86 against $0.71 per run), and the main session adds $0.27.
- Second half is not shown by transcripts. They contain no run with the changed instruction, so they cannot say that the median returns to $2.4 or that findings survive. Findings per run rose after Nov 26 (new follow-ups 4.15 to 5.89, seen-again 7.24 to 8.64 per run; `yield.py`), so findings per dollar fell from 1.77 to 1.41 new follow-ups per dollar. Whether the outside searches produce findings that the digest alone would miss is not answerable from transcripts: the subagent reports cite skill lines and code lines, but no transcript shows the same retro without them.
- Two other causes remain open: the digest size and the main's brief. They cannot be separated from the outside searching with the data on disk.

## Candidate fixes the cause points to (none chosen)

- Tell the deep-readers in the skill brief to read only the digest, with a short list of what they may read outside (the ticket via `gx tickets show`, `--help` of a gx verb), and to answer `Not read:` for anything they could not check from the digest.
- Move the lookups the subagents repeat into `gx evolve inputs` or a `gx brief` helper, so the answer is in the input: for example the skill text lines behind a rule the digest shows broken, the token breakdown of the ticket's largest session (the subagents rebuild this with `jq` and `u.py`), the run-log events of the ticket.
- Cap the subagents: a tool-call cap in the brief (the Nov 7 to Nov 25 runs stayed at 5 calls), and a max digest size per subagent with a split by session (the over-150K digests make up 47 percent of reads after Nov 26).
- Trim the digest: a smaller digest (drop tool results over a size, drop repeated `gx check` output, collapse repeated edits), since the digest is 2.4 times larger and every subagent turn rereads it.
- Give the consultant its own limits: ask it to dedupe from the follow-ups listing only, never verify code (the Nov 26 brief task 3), and pass it a pre-built `followups.txt` so it does not search the ticket store itself (11.8 `gx tickets` calls and 15.6 repo calls per consultant after, 5.9 and 2.7 before).
- Pin what the main writes: the skill gives a fixed brief for the deep-read and the consultant (today the main session writes its own, and it adds "Say where the tokens and wall time went" or "Verify in code" on its own).
- Lower the tier or effort of the consultant or deep-readers, or read fewer tickets (the cap is still 8; the median Sonnet agents per run rose from 6 to 8).
- Fix the cause that makes sessions longer; that is the subject of the other milestones of the Initiative, and it would cut the digest size at the source.

## What a replay would need

The transcripts show what changed but not why the subagents started searching on Nov 26. To settle it with a replay (about $2 to $5 for each pair of runs; the weekly limit is 48 percent used on Dec 6):

- Rebuild the digests of one pre-Nov 26 epic and one post-Nov 26 epic of equal size with `gx evolve inputs <epic>` (the old epics are archived: `gx evolve inputs better-diff-impl` fails with `unknown-epic`, so the tickets must be restored first, or a live epic of each size used).
- Run each of these four: old digests with the old-style brief (flag names only, "Read digests X" brief as in `8b0ca117...` sub line 1) and with the new-style brief (flag row, "Digest (large...)"), then the same on the new digests. This separates digest size from brief text.
- Run each cell twice, to measure run to run spread: runs of the same epic on Nov 9 to Nov 15 (`gx-one-offs-item-53/54` evolve runs) range from $1.5 to $3.9.
- Count in each cell: calls outside the digest, subagent cost, number of approved findings and filed follow-ups.
- Also run one cell with Claude Code 2.1.331 and 2.1.332 if both binaries are still available, to rule out the version with more than one data point.

## Probe commands

All scripts read only local files. They call no model and no gx command that writes. Write each script to `$SCRATCH` with a file write, then run the commands in order.

```sh
SCRATCH=/private/tmp/claude-501/s/831549927900/scratchpad   # replace with your own scratch dir
mkdir -p "$SCRATCH"
# write the scripts below into $SCRATCH, then:
cd "$SCRATCH"
python3 -I find_evolve.py > evolve_list.tsv            # every /gx-evolve main session under ~/.claude/projects
python3 -I driver.py evolve_list.tsv runs.json         # cost, versions, models, tool counts per run and subagent
python3 -I daily.py runs.json                          # median total cost per day and per period
python3 -I roles.py runs.json                          # Sonnet deep-readers vs Opus consultant, before/after Nov 26
python3 -I cats.py runs.json opus                      # call categories per agent
python3 -I cats.py runs.json sonnet
python3 -I digread.py runs.json                        # digest characters read vs subagent cost and calls
python3 -I turnshare.py runs.json                      # cost of turns that issue outside-digest calls
python3 -I epics.py runs.json                          # epic size, flagged count and same-size band medians
python3 -I flagsplit.py runs.json                      # subagent cost by what the brief mentions
python3 -I outside_samples.py runs.json sonnet 14      # samples of the outside calls
python3 -I opus.py runs.json                           # consultant briefs and call counts
python3 -I yield.py runs.json                          # follow-ups filed per run
python3 -I instr.py runs.json                          # subagent instruction attachment sizes per day
python3 -I reminder.py runs.json                       # second user message of each subagent, hashed
python3 -I skilltext.py runs.json                      # skill message length and hash in each main session
python3 -I agentkeys.py runs.json                      # Agent tool call keys and values
python3 -I dups.py runs.json                           # assistant lines per unique message id, by version
python3 -I linetypes.py runs.json                      # line-type mix by version
python3 -I digsize.py runs.json                        # which digest dirs still exist
python3 -I dump.py "$HOME/.claude/projects/-Users-david-dev-gx-one-offs-item-54/1a79f34d-623b-49a7-b8c7-9c2755e71f92.jsonl" --sub 4   # prompt and tool calls of one subagent
python3 -I digtext.py "$HOME/.claude/projects/-Users-david-dev-gx-one-offs-item-54/8b0ca117-9f2b-4903-a031-dc8c54e62a9e/subagents/agent-a2999fcc70ed16db5.jsonl" 1500
git log --since=2026-11-20 --format='%h %ad %s' --date=format:'%m-%d %H:%M' -- skills/gx-evolve
git log --since=2026-11-20 --format='%h %ad %s' --date=format:'%m-%d %H:%M' -- cmd/evolve
git log --since='2026-11-25 12:00' --until='2026-11-26 15:00' --format='%h %ad %s' --date=format:'%m-%d %H:%M' --no-merges
gx evolve inputs better-diff-impl   # fails with: unknown-epic: no epic "better-diff-impl" in project "gx"
```

The `gx evolve inputs better-diff-impl` call is the only gx call; it failed at once with `unknown-epic` and wrote nothing. The `dump.py` second argument picks a subagent by sorted file name.

### find_evolve.py

```python
import json, os, sys, glob
root = os.environ.get("PROJ", os.path.expanduser("~/.claude/projects"))
out = []
for p in glob.glob(root + "/*/*.jsonl"):
    try:
        with open(p) as f:
            first_ts = None
            ver = None
            first_user = None
            n = 0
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
                if ver is None and d.get("version"):
                    ver = d["version"]
                if first_user is None and d.get("type") == "user":
                    m = d.get("message", {})
                    c = m.get("content")
                    if isinstance(c, list):
                        c = " ".join(x.get("text", "") for x in c if isinstance(x, dict))
                    first_user = (c or "")[:400]
            if first_user and ("gx-evolve" in first_user or "Retro of epic" in first_user):
                out.append((first_ts, p, ver, first_user[:150].replace("\n", " ")))
    except Exception as e:
        pass
out.sort()
for o in out:
    print("\t".join(str(x) for x in o))
```

### analyze.py

```python
#!/usr/bin/env python3
"""Per-evolve-run analysis: cost (deduped by message id + request id), versions, models, tool calls."""
import json, os, re, sys, glob, collections

# Copy of ralphloop/metrics/pricing.go (input, write5m, write1h, read, output per MTok)
PRICES = {
    ("fable", "5-2"): (8, 10, 16, 0.20, 40), ("fable", "5-1"): (10, 12.5, 20, 0.25, 50), ("fable", "5"): (10, 12.5, 20, 1, 50),
    ("mythos", "5-2"): (8, 10, 16, 0.20, 40), ("mythos", "5-1"): (10, 12.5, 20, 0.25, 50), ("mythos", "5"): (10, 12.5, 20, 1, 50),
    ("opus", "5-5"): (4, 5, 8, 0.20, 20), ("opus", "5"): (5, 6.25, 10, 0.5, 25), ("opus", "4-8"): (5, 6.25, 10, 0.5, 25),
    ("opus", "4-7"): (5, 6.25, 10, 0.5, 25), ("opus", "4-6"): (5, 6.25, 10, 0.5, 25), ("opus", "4-5"): (5, 6.25, 10, 0.5, 25),
    ("opus", "4-1"): (15, 18.75, 30, 1.5, 75), ("opus", "4"): (15, 18.75, 30, 1.5, 75),
    ("sonnet", "5-5"): (2, 2.5, 4, 0.10, 10), ("sonnet", "5"): (2, 2.5, 4, 0.20, 10), ("sonnet", "4-6"): (3, 3.75, 6, 0.3, 15),
    ("sonnet", "4-5"): (3, 3.75, 6, 0.3, 15), ("sonnet", "4"): (3, 3.75, 6, 0.3, 15),
    ("haiku", "5-5"): (0.10, 0.125, 0.20, 0.01, 0.5), ("haiku", "4-5"): (1, 1.25, 2, 0.10, 5),
}
HAIKU_LONG = (0.5, 0.625, 1, 0.05, 2.5)
ORDER = {}
for (t, v) in PRICES:
    ORDER.setdefault(t, []).append(v)
PAT = re.compile(r"(fable|mythos|opus|sonnet|haiku)((?:-\d+)*)")


def price(model):
    m = PAT.search((model or "").lower())
    if not m:
        tier, ver = "sonnet", ""
    else:
        tier = m.group(1)
        ver = "-".join(p for p in m.group(2).split("-") if p and len(p) < 8)
    if (tier, ver) in PRICES:
        return tier, ver, PRICES[(tier, ver)]
    v = ORDER[tier][0]
    return tier, v, PRICES[(tier, v)]


def turn_cost(model, u):
    tier, ver, p = price(model)
    inp = u.get("input_tokens", 0) or 0
    cr = u.get("cache_read_input_tokens", 0) or 0
    cc = u.get("cache_creation_input_tokens", 0) or 0
    c1 = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0) or 0
    out = u.get("output_tokens", 0) or 0
    if tier == "haiku" and ver == "5-5" and inp + cr + cc > 100000:
        p = HAIKU_LONG
    w5 = cc - c1
    return (inp * p[0] + w5 * p[1] + c1 * p[2] + cr * p[3] + out * p[4]) / 1e6


def load(path):
    rows = []
    with open(path) as f:
        for i, line in enumerate(f, 1):
            try:
                d = json.loads(line)
            except Exception:
                continue
            rows.append((i, d))
    return rows


def classify_target(s):
    s = s or ""
    if "gx-evolve-digests" in s:
        return "digest"
    if "run-log" in s:
        return "run-log"
    if "raw.log" in s:
        return "raw.log"
    if re.search(r"\.go\b", s):
        return "go-source"
    if "evolve" in s and "scratchpad" in s:
        return "report"
    return "other"


def analyze(path):
    rows = load(path)
    seen = {}
    versions = collections.Counter()
    models = collections.Counter()
    tools = []
    first_ts = last_ts = None
    for i, d in rows:
        if d.get("version"):
            versions[d["version"]] += 1
        ts = d.get("timestamp")
        if ts:
            first_ts = first_ts or ts
            last_ts = ts
        if d.get("type") != "assistant":
            continue
        m = d.get("message", {})
        if m.get("model") and m.get("model") != "<synthetic>":
            models[m["model"]] += 1
        key = (m.get("id"), d.get("requestId"))
        u = m.get("usage")
        if u and key[0]:
            seen[key] = (m.get("model"), u)
        for c in m.get("content", []) if isinstance(m.get("content"), list) else []:
            if c.get("type") == "tool_use":
                tools.append((i, c.get("name"), c.get("input", {})))
    cost = sum(turn_cost(mo, u) for mo, u in seen.values())
    return dict(path=path, cost=cost, turns=len(seen), versions=dict(versions), models=dict(models),
                first=first_ts, last=last_ts, tools=tools)


def tool_summary(tools):
    n = len(tools)
    names = collections.Counter(t[1] for t in tools)
    search = []
    outside = collections.Counter()
    outside_list = []
    for i, name, inp in tools:
        text = ""
        if name == "Bash":
            text = inp.get("command", "")
        elif name == "Read":
            text = inp.get("file_path", "")
        elif name in ("Grep", "Glob"):
            text = (inp.get("pattern", "") or "") + " " + (inp.get("path", "") or "")
        is_search = (name == "Grep") or (name == "Bash" and re.search(r"\b(rg|grep|egrep|fd|find)\b", text) is not None)
        if is_search:
            search.append((i, text[:200]))
        # outside digests: any target classified as not digest/report
        if name == "Read":
            cat = classify_target(text)
        elif name == "Grep":
            cat = classify_target((inp.get("path") or ""))
            if cat == "other":
                cat = "go-source" if "**.go" in str(inp) or inp.get("glob", "").endswith(".go") or inp.get("type") == "go" else "other"
        elif name == "Bash":
            if "gx-evolve-digests" in text and not re.search(r"run-log|raw\.log", text):
                cat = "digest"
            elif re.search(r"run-log", text):
                cat = "run-log"
            elif re.search(r"raw\.log", text):
                cat = "raw.log"
            elif re.search(r"\.go\b|server/|cmd/|ralphloop/", text):
                cat = "go-source"
            else:
                cat = "other"
        else:
            cat = "other"
        if cat in ("run-log", "raw.log", "go-source"):
            outside[cat] += 1
            outside_list.append((i, name, cat, text[:220]))
    return dict(n=n, names=dict(names), nsearch=len(search), search=search, outside=dict(outside), outside_list=outside_list)


def main(main_path):
    base = os.path.dirname(main_path)
    sid = os.path.basename(main_path)[:-6]
    main = analyze(main_path)
    subs = []
    for sp in sorted(glob.glob(os.path.join(base, sid, "subagents", "*.jsonl"))):
        subs.append(analyze(sp))
    return main, subs
```

### driver.py

```python
#!/usr/bin/env python3
"""Table of every evolve run: date, versions, sizes, cost, subagent tool calls. Usage: driver.py LIST.tsv OUT.json"""
import sys, json, re, os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import analyze as A

rows = [l.rstrip("\n").split("\t") for l in open(sys.argv[1])]
out = []
for ts, path, ver, _ in rows:
    main, subs = A.main(path)
    # epic size from the inputs table
    size = None
    dig = None
    with open(path) as f:
        for line in f:
            if "ID   TYPE" in line or "ID  TYPE" in line:
                try:
                    d = json.loads(line)
                except Exception:
                    continue
                c = d.get("message", {}).get("content")
                txt = json.dumps(c)
                txt = json.loads(txt) if False else txt
                body = ""
                if isinstance(c, list):
                    for x in c:
                        if isinstance(x, dict) and x.get("type") == "tool_result":
                            cc = x.get("content")
                            body += cc if isinstance(cc, str) else " ".join(y.get("text", "") for y in cc if isinstance(y, dict))
                size = len([l for l in body.split("\n") if re.match(r"^\d+[a-z]?\s+(implement|verify|code-review|fix|design|research|spec|question|evolve|\S+)\s", l)])
                m = re.search(r"gx-evolve-digests-\d+", body)
                dig = m.group(0) if m else None
                break
    sub_info = []
    for s in subs:
        ts_ = A.tool_summary(s["tools"])
        sub_info.append(dict(path=s["path"], cost=s["cost"], turns=s["turns"], models=s["models"], versions=s["versions"],
                             n=ts_["n"], names=ts_["names"], nsearch=ts_["nsearch"], outside=ts_["outside"]))
    mt = A.tool_summary(main["tools"])
    out.append(dict(start=ts, path=path, ver=ver, size=size, digdir=dig, main_cost=main["cost"], main_turns=main["turns"],
                    main_models=main["models"], main_versions=main["versions"], main_tools=mt["n"], main_search=mt["nsearch"],
                    main_outside=mt["outside"], subs=sub_info))
json.dump(out, open(sys.argv[2], "w"))
print(len(out))
```

### daily.py

```python
import json, sys, statistics as S, collections
runs = json.load(open(sys.argv[1]))
by = collections.defaultdict(list)
for r in runs:
    if len(r["subs"]) < 3:
        continue
    by[r["start"][:10]].append((r["main_cost"] + sum(s["cost"] for s in r["subs"]), r["ver"]))
print("day  n  median_total$  version(s)")
for d in sorted(by):
    L = by[d]
    print(d, len(L), "%.2f" % S.median(x[0] for x in L), sorted(set(x[1] for x in L)))
def blk(lo, hi):
    L = [x[0] for d, v in by.items() if lo <= d <= hi for x in v]
    return len(L), S.median(L), S.mean(L)
for name, lo, hi in (("Nov 7-25", "2026-11-07", "2026-11-25"), ("Nov 26-Dec 1", "2026-11-26", "2026-12-01"), ("Dec 2-6", "2026-12-02", "2026-12-06")):
    n, m, a = blk(lo, hi)
    print(name, "runs with >=3 subs", n, "median $%.2f mean $%.2f" % (m, a))
```

### roles.py

```python
import json, sys, statistics as S
runs = json.load(open(sys.argv[1]))
cut = "2026-11-26"
def role(s):
    return "opus" if any("opus" in m for m in s["models"]) else "sonnet"
agg = {}
for r in runs:
    if not r["subs"]:
        continue
    per = "after" if r["start"] >= cut else "before"
    d = dict(main=r["main_cost"], sonnet_cost=0, opus_cost=0, sonnet_n=0, opus_n=0, sonnet_tools=0, opus_tools=0, sonnet_search=0, opus_search=0, sonnet_out=0, opus_out=0)
    for s in r["subs"]:
        k = role(s)
        d[k + "_cost"] += s["cost"]; d[k + "_n"] += 1; d[k + "_tools"] += s["n"]; d[k + "_search"] += s["nsearch"]; d[k + "_out"] += sum(s["outside"].values())
    d["total"] = d["main"] + d["sonnet_cost"] + d["opus_cost"]
    agg.setdefault(per, []).append(d)
for per, L in agg.items():
    print(per, "runs", len(L))
    for k in ["main", "sonnet_cost", "opus_cost", "total", "sonnet_n", "opus_n"]:
        print("  median %s %.2f  mean %.2f" % (k, S.median(x[k] for x in L), S.mean(x[k] for x in L)))
    sn = sum(x["sonnet_n"] for x in L); on = sum(x["opus_n"] for x in L)
    print("  sonnet per-agent: cost %.3f tools %.1f search %.1f outside %.2f" % (sum(x["sonnet_cost"] for x in L) / sn, sum(x["sonnet_tools"] for x in L) / sn, sum(x["sonnet_search"] for x in L) / sn, sum(x["sonnet_out"] for x in L) / sn))
    print("  opus per-agent:   cost %.3f tools %.1f search %.1f outside %.2f" % (sum(x["opus_cost"] for x in L) / max(on, 1), sum(x["opus_tools"] for x in L) / max(on, 1), sum(x["opus_search"] for x in L) / max(on, 1), sum(x["opus_out"] for x in L) / max(on, 1)))
```

### cats.py

```python
import json, sys, re, collections, os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import analyze as A
runs = json.load(open(sys.argv[1]))
role = sys.argv[2]  # opus|sonnet


def cat(name, inp):
    if name == "Read":
        p = inp.get("file_path", "")
        if "gx-evolve-digests" in p: return "read-digest"
        if re.search(r"scratchpad|tool-results", p): return "read-scratch(joined/followups/reports)"
        if p.endswith(".jsonl"): return "read-transcript-jsonl"
        if "/tickets/gx/" in p: return "read-ticket-file"
        return "read-repo-file"
    if name in ("Write", "Edit"): return "write"
    if name in ("SubagentHandback", "Yield", "Skill", "ToolSearch"): return "meta"
    if name in ("Grep", "Glob"): return "grep-tool"
    t = inp.get("command", "")
    if "gx tickets" in t:
        return "bash-gx-tickets"
    if re.search(r"run-log", t): return "bash-run-log"
    if re.search(r"raw\.log", t): return "bash-raw.log"
    if re.search(r"\.jsonl", t): return "bash-transcript-jsonl"
    if "gx-evolve-digests" in t: return "bash-digest"
    if re.search(r"scratchpad|followups\.txt|joined\.md|findings\.md", t): return "bash-scratch(followups/joined)"
    if re.search(r"git (log|show|diff|blame|cat-file)", t): return "bash-git"
    if re.search(r"\b(rg|grep|sed|cat|head|fd|wc|awk|ls)\b", t): return "bash-repo-search/read"
    return "bash-other"


tot = {"before": collections.Counter(), "after": collections.Counter()}
n = {"before": 0, "after": 0}
for r in runs:
    per = "after" if r["start"] >= "2026-11-26" else "before"
    for s in r["subs"]:
        isop = any("opus" in m for m in s["models"])
        if (role == "opus") != isop:
            continue
        n[per] += 1
        for i, d in A.load(s["path"]):
            if d.get("type") != "assistant":
                continue
            m = d.get("message", {})
            for c in m.get("content", []) if isinstance(m.get("content"), list) else []:
                if c.get("type") == "tool_use":
                    tot[per][cat(c["name"], c.get("input", {}))] += 1
keys = sorted(set(tot["before"]) | set(tot["after"]))
print(role, "agents before=%d after=%d" % (n["before"], n["after"]))
print("%-40s %8s %8s" % ("category (calls per agent)", "before", "after"))
for k in keys:
    print("%-40s %8.2f %8.2f" % (k, tot["before"][k] / n["before"], tot["after"][k] / n["after"]))
```

### digread.py

```python
import json, sys, statistics as S, collections
runs = json.load(open(sys.argv[1]))
res = {"before": [], "after": []}
for r in runs:
    per = "after" if r["start"] >= "2026-11-26" else "before"
    for s in r["subs"]:
        if any("opus" in m for m in s["models"]):
            continue
        uses = {}
        chars = 0
        calls = 0
        with open(s["path"]) as f:
            for line in f:
                d = json.loads(line)
                m = d.get("message", {})
                c = m.get("content")
                if not isinstance(c, list):
                    continue
                for x in c:
                    if not isinstance(x, dict):
                        continue
                    if x.get("type") == "tool_use":
                        inp = x.get("input", {})
                        t = inp.get("command") or inp.get("file_path") or ""
                        if "gx-evolve-digests" in t and x["name"] in ("Read", "Bash"):
                            uses[x["id"]] = 1
                    if x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                        cc = x.get("content")
                        t = cc if isinstance(cc, str) else " ".join(y.get("text", "") for y in cc if isinstance(y, dict))
                        chars += len(t)
                        calls += 1
        res[per].append((chars, calls, s["cost"], s["n"]))
for per, L in res.items():
    L2 = [x for x in L if x[1] > 0]
    print(per, "subs", len(L), "with digest reads", len(L2),
          "median digest chars read %d" % S.median(x[0] for x in L2),
          "mean %d" % S.mean(x[0] for x in L2),
          "median cost %.2f" % S.median(x[2] for x in L2), "median tools %d" % S.median(x[3] for x in L2))
# cost vs digest size buckets
for per, L in res.items():
    print(per)
    b = collections.defaultdict(list)
    for x in L:
        if x[1] == 0: continue
        k = "<20K" if x[0] < 20000 else "20-60K" if x[0] < 60000 else "60-150K" if x[0] < 150000 else ">150K"
        b[k].append(x)
    for k in ("<20K", "20-60K", "60-150K", ">150K"):
        if b[k]:
            print("  %-8s n=%3d  median cost %.2f  median tools %d  mean tools %.1f" % (k, len(b[k]), S.median(y[2] for y in b[k]), S.median(y[3] for y in b[k]), S.mean(y[3] for y in b[k])))
```

### turnshare.py

```python
import json, sys, re, os, collections, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import analyze as A
runs = json.load(open(sys.argv[1]))


def outside(name, inp):
    """True when the call reads/searches something that is not a digest, a report/scratch file, or the tracker CLI."""
    if name in ("SubagentHandback", "Yield", "Skill", "ToolSearch", "Write", "Edit"):
        return False
    t = inp.get("command") or inp.get("file_path") or inp.get("pattern") or ""
    if "gx-evolve-digests" in t and not re.search(r"\.jsonl|run-log|raw\.log|\.go\b|skills/", t):
        return False
    if re.search(r"scratchpad|tool-results", t) and not re.search(r"\.go\b|skills/|\.jsonl", t):
        return False
    if t.startswith("gx tickets") or re.match(r"^(cd [^;]+; )?gx tickets", t):
        return False
    return True


res = collections.defaultdict(list)
for r in runs:
    per = "after" if r["start"] >= "2026-11-26" else "before"
    for s in r["subs"]:
        role = "opus" if any("opus" in m for m in s["models"]) else "sonnet"
        turns = collections.OrderedDict()
        for i, d in A.load(s["path"]):
            if d.get("type") != "assistant":
                continue
            m = d.get("message", {})
            key = (m.get("id"), d.get("requestId"))
            e = turns.setdefault(key, dict(cost=0, out=False, usage=None, model=None))
            if m.get("usage"):
                e["usage"] = m["usage"]; e["model"] = m.get("model")
            for c in m.get("content", []) if isinstance(m.get("content"), list) else []:
                if c.get("type") == "tool_use" and outside(c["name"], c.get("input", {})):
                    e["out"] = True
        tot = 0; out = 0; seen_out = False; after_first = 0
        for key, e in turns.items():
            if not e["usage"]:
                continue
            c = A.turn_cost(e["model"], e["usage"])
            tot += c
            if e["out"]:
                out += c
                seen_out = True
            if seen_out:
                after_first += c
        res[(per, role)].append((tot, out, after_first))
for k in sorted(res):
    L = res[k]
    tot = sum(x[0] for x in L); out = sum(x[1] for x in L); af = sum(x[2] for x in L)
    print(k, "agents", len(L), "total $%.2f" % tot, "turns-issuing-outside-calls $%.2f (%.0f%%)" % (out, 100 * out / tot), "cost from first outside call on $%.2f (%.0f%%)" % (af, 100 * af / tot))
```

### epics.py

```python
import json, re, sys, os, statistics as S
runs = json.load(open(sys.argv[1]))
out = []
for r in sorted(runs, key=lambda r: r["start"]):
    if not r["subs"]:
        continue
    body = None
    with open(r["path"]) as f:
        for line in f:
            if "TYPE" not in line or "FLAGS" not in line:
                continue
            d = json.loads(line)
            c = d.get("message", {}).get("content")
            if not isinstance(c, list):
                continue
            for x in c:
                if isinstance(x, dict) and x.get("type") == "tool_result":
                    cc = x.get("content")
                    t = cc if isinstance(cc, str) else " ".join(y.get("text", "") for y in cc if isinstance(y, dict))
                    m = re.search(r"Full output saved to: (\S+)", t)
                    if m and os.path.exists(m.group(1)):
                        t = open(m.group(1)).read()
                    if "FLAGS" in t and "TYPE" in t:
                        body = t
                        break
            if body:
                break
    if not body:
        print(r["start"][:16], "no table"); continue
    lines = body.split("\n")
    hi = next((i for i, l in enumerate(lines) if re.search(r"\bTYPE\b", l) and "FLAGS" in l), None)
    if hi is None:
        print(r["start"][:16], "table header not found"); continue
    hdr = lines[hi]
    cols = {n: hdr.index(n) for n in re.findall(r"[A-Z]+", hdr)}
    names = list(cols)
    rows = []
    for l in lines[hi + 1:]:
        if not l.strip() or l.startswith("#") or l.startswith("```"):
            break
        rec = {}
        for j, n in enumerate(names):
            a = cols[n]; b = cols[names[j + 1]] if j + 1 < len(names) else len(l)
            rec[n] = l[a:b].strip()
        rows.append(rec)
    flagged = [x for x in rows if x.get("FLAGS", "-") not in ("-", "")]
    def num(x):
        try: return float(x)
        except: return 0
    cost = sum(num(x.get("COST")) for x in rows)
    act = sum(num(x.get("ACT")) for x in rows)
    exp = sum(num(x.get("EXP")) for x in rows)
    overrun = [x for x in rows if "context-overrun" in x.get("FLAGS", "")]
    slow = [x for x in rows if re.search(r"\bslow\b", x.get("FLAGS", ""))]
    sc = sum(s["cost"] for s in r["subs"])
    out.append((r["start"], len(rows), len(flagged), cost, act / max(exp, 1), r["main_cost"] + sc, sc))
    print(r["start"][:16], r["ver"], "tickets=%d flagged=%d overrun=%d slow=%d epic_cost=$%.0f ACT/EXP=%.2f  evolve$=%.2f subs=%d" % (len(rows), len(flagged), len(overrun), len(slow), cost, act / max(exp, 1), r["main_cost"] + sc, len(r["subs"])))

print("--- same-size band: 25-50 tickets, 3-12 flagged")
for name, cond in (("before", lambda o: o[0] < "2026-11-26"), ("after", lambda o: o[0] >= "2026-11-26")):
    L = [o for o in out if cond(o) and 25 <= o[1] <= 50 and 3 <= o[2] <= 12 and o[6] > 0]
    if L:
        print(name, "n=%d" % len(L), "median evolve$ %.2f" % S.median(o[5] for o in L), "median subs$ %.2f" % S.median(o[6] for o in L),
              "median epic$/ticket %.2f" % S.median(o[3] / o[1] for o in L), "median tickets %d flagged %d" % (S.median(o[1] for o in L), S.median(o[2] for o in L)))
```

The `epic$/ticket` value comes from the table's `COST` column, which reads $0 for several rows; do not use it. The band's tickets, flagged counts and evolve cost are the numbers this note quotes.

### flagsplit.py

```python
import json, sys, statistics as S, collections
runs = json.load(open(sys.argv[1]))
rows = []
for r in runs:
    per = "after" if r["start"] >= "2026-11-26" else "before"
    for s in r["subs"]:
        if any("opus" in m for m in s["models"]):
            continue
        with open(s["path"]) as f:
            for line in f:
                x = json.loads(line)
                if x.get("type") == "user" and "message" in x:
                    c = x["message"]["content"]
                    t = c if isinstance(c, str) else " ".join(y.get("text", "") for y in c if isinstance(y, dict))
                    break
        low = t.lower()
        k = []
        if "overrun" in low: k.append("overrun")
        if "slow" in low or "elapsed" in low: k.append("slow")
        if "no flags" in low or "flags=none" in low or "flags none" in low: k.append("noflag")
        if "do not edit" in low or "don't edit" in low: k.append("noedit")
        if "code-review" in low or "code review" in low: k.append("codereview")
        if "conflict" in low: k.append("conflict")
        if "tokens and wall time" in low or "where the tokens" in low or "wall time" in low: k.append("tokens-breakdown-asked")
        rows.append((per, k, s["cost"], s["n"], s["nsearch"], sum(s["outside"].values())))
for per in ("before", "after"):
    print(per)
    for tag in ("overrun", "slow", "noflag", "codereview", "conflict", "tokens-breakdown-asked", "noedit"):
        L = [x for x in rows if x[0] == per and tag in x[1]]
        if len(L) >= 3:
            print("   %-24s n=%3d median cost %.2f mean tools %.1f mean search %.1f mean outside %.1f" % (tag, len(L), S.median(x[2] for x in L), S.mean(x[3] for x in L), S.mean(x[4] for x in L), S.mean(x[5] for x in L)))
    L = [x for x in rows if x[0] == per and not x[1]]
    if L:
        print("   %-24s n=%3d median cost %.2f mean tools %.1f mean search %.1f mean outside %.1f" % ("(no tags)", len(L), S.median(x[2] for x in L), S.mean(x[3] for x in L), S.mean(x[4] for x in L), S.mean(x[5] for x in L)))
```

### outside_samples.py

```python
import json, sys, re, os, collections
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import analyze as A
runs = json.load(open(sys.argv[1]))
role = sys.argv[2]
every = int(sys.argv[3])
rows = []
tgt = collections.Counter()
for r in runs:
    if r["start"] < "2026-11-26":
        continue
    for s in r["subs"]:
        isop = any("opus" in m for m in s["models"])
        if (role == "opus") != isop:
            continue
        for i, d in A.load(s["path"]):
            if d.get("type") != "assistant":
                continue
            for c in d.get("message", {}).get("content", []) if isinstance(d["message"].get("content"), list) else []:
                if c.get("type") != "tool_use":
                    continue
                inp = c.get("input", {})
                t = inp.get("command") or inp.get("file_path") or ""
                if c["name"] in ("Bash", "Read") and "gx-evolve-digests" not in t and "scratchpad" not in t and "tool-results" not in t and not t.startswith("gx tickets"):
                    rows.append((r["start"][:10], os.path.basename(s["path"])[6:14], i, c["name"], t.replace("\n", " ")[:230]))
                    # rough target buckets
                    if re.search(r"\.go\b|/server/|/cmd/|ralphloop|\bcheck/", t): tgt["go-source"] += 1
                    if re.search(r"skills/|SKILL\.md|\.ai/|CLAUDE\.md|AGENTS\.md|docs/", t): tgt["skills-docs-agent-instructions"] += 1
                    if re.search(r"\.jsonl|\.claude/projects", t): tgt["claude-transcript-jsonl"] += 1
                    if re.search(r"run-log", t): tgt["run-log"] += 1
                    if re.search(r"raw\.log", t): tgt["raw.log"] += 1
                    if re.search(r"git (log|show|diff)", t): tgt["git-history"] += 1
                    if re.search(r"/tickets/gx/|gx tickets", t): tgt["tickets-files"] += 1
print(role, "non-digest Bash/Read calls after Nov 26:", len(rows), dict(tgt))
for x in rows[::every]:
    print(x)
```

### opus.py

```python
import json, sys, re, collections
runs = json.load(open(sys.argv[1]))
phr = ["Verify in code", "verify in code", "followups.txt", "search it with", "rg", "gx tickets follow-up search", "read-only", "Read-only", "never open ticket files", "joined.md", "findings.md", "file:line", "Do not edit"]
rows = []
for r in sorted(runs, key=lambda r: r["start"]):
    for s in r["subs"]:
        if not any("opus" in m for m in s["models"]):
            continue
        with open(s["path"]) as f:
            for line in f:
                x = json.loads(line)
                if x.get("type") == "user" and "message" in x:
                    c = x["message"]["content"]
                    t = c if isinstance(c, str) else " ".join(y.get("text", "") for y in c if isinstance(y, dict))
                    break
        rows.append((r["start"][:16], s["cost"], s["n"], s["nsearch"], sum(s["outside"].values()), len(t), [p for p in phr if p in t], t))
for row in rows:
    print(row[0], "$%.2f" % row[1], "tools=%d search=%d outside=%d promptlen=%d" % row[2:6], row[6])
```

### yield.py

```python
import json, sys, re, statistics as S
runs = json.load(open(sys.argv[1]))
res = {"before": [], "after": []}
for r in runs:
    if not r["subs"]:
        continue
    per = "after" if r["start"] >= "2026-11-26" else "before"
    best = None
    with open(r["path"]) as f:
        for line in f:
            for m in re.finditer(r"(\d+) new[^\n\\]{0,12}?(\d+) seen again[^\n\\]{0,12}?(\d+) not filed", line):
                best = tuple(int(x) for x in m.groups())
    if best:
        res[per].append((best, r["main_cost"] + sum(s["cost"] for s in r["subs"])))
for per, L in res.items():
    if not L: continue
    print(per, "runs with headline", len(L),
          "mean new %.2f seen-again %.2f not-filed %.2f" % tuple(S.mean(x[0][i] for x in L) for i in range(3)),
          "mean cost %.2f" % S.mean(x[1] for x in L))
```

### instr.py

```python
import json, sys, hashlib, collections
runs = json.load(open(sys.argv[1]))
agg = collections.OrderedDict()
for r in sorted(runs, key=lambda r: r["start"]):
    for s in r["subs"]:
        info = {}
        with open(s["path"]) as f:
            for i, line in enumerate(f, 1):
                if i > 25:
                    break
                d = json.loads(line)
                if d.get("type") == "attachment":
                    a = d.get("attachment", {})
                    t = d.get("rendered") or json.dumps(a)
                    if not isinstance(t, str):
                        t = json.dumps(t)
                    info[a.get("type")] = (len(t), hashlib.md5(t.encode()).hexdigest()[:6])
                if d.get("type") == "api-request-blob":
                    c = d.get("message", {}).get("content")
                    t = json.dumps(c)
                    info["blob%d" % i] = (len(t), hashlib.md5(t.encode()).hexdigest()[:6])
        day = r["start"][:10]
        agg.setdefault(day, []).append(info)
for day, L in agg.items():
    def dist(k):
        c = collections.Counter(x.get(k, (0, ""))[0] for x in L)
        return dict(c.most_common(3))
    print(day, "n=%d" % len(L), "instructions", dist("instructions"), "skill_listing", dist("skill_listing"), "session_context", dist("session_context"), "blob15", dist("blob15"))
```

### reminder.py

```python
import json, sys, hashlib, collections
runs = json.load(open(sys.argv[1]))
agg = collections.OrderedDict()
txts = {}
for r in sorted(runs, key=lambda r: r["start"]):
    for s in r["subs"]:
        with open(s["path"]) as f:
            users = 0
            for line in f:
                d = json.loads(line)
                if d.get("type") == "user" and "message" in d:
                    users += 1
                    if users == 2:
                        c = d["message"]["content"]
                        t = c if isinstance(c, str) else json.dumps(c)
                        h = hashlib.md5(t.encode()).hexdigest()[:6]
                        txts[h] = t
                        agg.setdefault(r["start"][:10], collections.Counter())[h] += 1
                        break
for day, c in agg.items():
    print(day, dict(c))
for h, t in txts.items():
    print(h, len(t), t[:700].replace("\n", " "))
```

### skilltext.py

```python
import json, sys, hashlib, glob
# For each evolve main session print the length+hash of the user message that holds the skill text
runs = json.load(open(sys.argv[1]))
for r in sorted(runs, key=lambda r: r["start"]):
    if not r["subs"]:
        continue
    skill = None
    with open(r["path"]) as f:
        for i, line in enumerate(f, 1):
            d = json.loads(line)
            if d.get("type") != "user":
                continue
            c = d.get("message", {}).get("content")
            t = c if isinstance(c, str) else " ".join(x.get("text", "") for x in c if isinstance(x, dict))
            if "# gx Evolve" in t or "gx Evolve" in t and "Deep-read" in t:
                skill = (i, len(t), hashlib.md5(t.encode()).hexdigest()[:8], t)
                break
    if skill:
        t = skill[3]
        keys = ["wall time", "loud or hand-built", "SubagentHandback", "Verify parts", "Check rows", "context-overrun", "work tokens", "deep-read-cap", "gx agent model worker", "general-purpose"]
        print(r["start"][:16], r["ver"], "L%d len=%d md5=%s" % skill[:3], [k for k in keys if k in t])
    else:
        print(r["start"][:16], "no skill text found")
```

### agentkeys.py

```python
import json, sys, collections
runs = json.load(open(sys.argv[1]))
agg = {"before": collections.Counter(), "after": collections.Counter()}
vals = {"before": collections.Counter(), "after": collections.Counter()}
n = {"before": 0, "after": 0}
for r in runs:
    per = "after" if r["start"] >= "2026-11-26" else "before"
    with open(r["path"]) as f:
        for line in f:
            d = json.loads(line)
            c = d.get("message", {}).get("content")
            if d.get("type") != "assistant" or not isinstance(c, list):
                continue
            for x in c:
                if x.get("type") == "tool_use" and x["name"] in ("Agent", "Task"):
                    n[per] += 1
                    inp = x["input"]
                    agg[per][tuple(sorted(k for k in inp if k != "prompt"))] += 1
                    vals[per][(inp.get("subagent_type"), inp.get("model"), inp.get("effort") or inp.get("reasoning_effort"), inp.get("run_in_background"))] += 1
for per in agg:
    print(per, n[per])
    for k, v in agg[per].most_common(6):
        print("   keys", k, v)
    for k, v in vals[per].most_common(8):
        print("   (type,model,effort,bg)", k, v)
```

### dups.py

```python
import json, sys, glob, collections
runs = json.load(open(sys.argv[1]))
agg = collections.defaultdict(lambda: [0, 0, 0])  # lines, unique, files
for r in runs:
    paths = [r["path"]] + [s["path"] for s in r["subs"]]
    for p in paths:
        lines = 0; ids = set(); ver = None
        with open(p) as f:
            for line in f:
                try:
                    d = json.loads(line)
                except Exception:
                    continue
                if d.get("version") and not ver:
                    ver = d["version"]
                if d.get("type") == "assistant" and d.get("message", {}).get("id"):
                    lines += 1
                    ids.add((d["message"]["id"], d.get("requestId")))
        a = agg[ver]
        a[0] += lines; a[1] += len(ids); a[2] += 1
for v in sorted(agg, key=lambda x: str(x)):
    l, u, n = agg[v]
    print(v, "files", n, "assistant lines", l, "unique", u, "ratio %.2f" % (l / max(u, 1)))
```

### linetypes.py

```python
import json, sys, collections, glob, os
# line-type histogram per Claude Code version over evolve main + sub transcripts, and bytes by type
runs = json.load(open(sys.argv[1]))
byver = collections.defaultdict(lambda: collections.Counter())
bytes_ = collections.defaultdict(lambda: collections.Counter())
files = collections.Counter()
for r in runs:
    for p in [r["path"]] + [s["path"] for s in r["subs"]]:
        ver = None
        with open(p) as f:
            for line in f:
                try:
                    d = json.loads(line)
                except Exception:
                    continue
                ver = ver or d.get("version")
                t = d.get("type")
                byver[ver][t] += 1
                bytes_[ver][t] += len(line)
        files[ver] += 1
for v in sorted(byver, key=str):
    if not files[v]:
        continue
    print(v, "files", files[v])
    for t, n in byver[v].most_common(12):
        print("    %-24s lines/file %6.1f  KB/file %7.1f" % (t, n / files[v], bytes_[v][t] / files[v] / 1024))
```

### digsize.py

```python
import json, os, sys, glob, re
T = "/var/folders/sx/y536dmv55h3bv70g0zytysr00000gn/T"   # the macOS temp dir of the gx evolve runs; replace with your own
runs = json.load(open(sys.argv[1]))
for r in sorted(runs, key=lambda r: r["start"]):
    if not r["subs"]:
        continue
    d = None
    with open(r["path"]) as f:
        for line in f:
            m = re.search(r"gx-evolve-digests-\d+", line)
            if m:
                d = m.group(0)
                break
    if not d:
        print(r["start"][:16], "no dir"); continue
    p = os.path.join(T, d)
    if not os.path.isdir(p):
        print(r["start"][:16], d, "gone"); continue
    fs = [os.path.join(p, x) for x in os.listdir(p)]
    sizes = sorted(os.path.getsize(x) for x in fs if os.path.isfile(x))
    sc = sum(s["cost"] for s in r["subs"])
    print(r["start"][:16], r["ver"], d, "files=%d total=%dK median=%dK max=%dK" % (len(sizes), sum(sizes) // 1024, sizes[len(sizes)//2] // 1024 if sizes else 0, sizes[-1] // 1024 if sizes else 0), "total$=%.2f" % (sc + r["main_cost"]), r["path"].split("/")[-2][-12:])
```

### dump.py

```python
#!/usr/bin/env python3
"""Dump one run: dump.py MAIN.jsonl [--sub N] ; prints prompts and compact tool calls with line numbers."""
import sys, os, glob, json
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import analyze as A

main = sys.argv[1]
which = None
if "--sub" in sys.argv:
    which = int(sys.argv[sys.argv.index("--sub") + 1])
maxc = 260
base = os.path.dirname(main)
sid = os.path.basename(main)[:-6]
subs = sorted(glob.glob(os.path.join(base, sid, "subagents", "*.jsonl")))


def show(path, label):
    rows = A.load(path)
    print("=====", label, path)
    first = True
    vers = set(); mods = set()
    for i, d in rows:
        if d.get("version"): vers.add(d["version"])
        m = d.get("message", {})
        if d.get("type") == "assistant" and m.get("model"): mods.add(m["model"])
        if d.get("type") == "user" and first:
            c = m.get("content")
            if isinstance(c, list):
                c = " ".join(x.get("text", "") for x in c if isinstance(x, dict))
            print("PROMPT[line %d]:" % i, c)
            first = False
        if d.get("type") == "assistant":
            for c in m.get("content", []) if isinstance(m.get("content"), list) else []:
                if c.get("type") == "tool_use":
                    inp = c.get("input", {})
                    s = inp.get("command") or inp.get("file_path") or json.dumps(inp)
                    print("  L%d %s: %s" % (i, c["name"], s.replace("\n", " ")[:maxc]))
    print("versions", vers, "models", mods)


if which is None:
    show(main, "MAIN")
else:
    show(subs[which], "SUB %d" % which)
```

### digtext.py

```python
import json, sys, re, collections
# print the first N chars of the first digest read in a sub transcript
p = sys.argv[1]; n = int(sys.argv[2])
uses = {}
with open(p) as f:
    for i, line in enumerate(f, 1):
        d = json.loads(line)
        c = d.get("message", {}).get("content")
        if not isinstance(c, list):
            continue
        for x in c:
            if not isinstance(x, dict):
                continue
            if x.get("type") == "tool_use" and "gx-evolve-digests" in json.dumps(x.get("input", {})) and x["name"] == "Read":
                uses[x["id"]] = i
            if x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                cc = x.get("content")
                t = cc if isinstance(cc, str) else " ".join(y.get("text", "") for y in cc if isinstance(y, dict))
                print("line", i, "len", len(t))
                print(t[:n])
                sys.exit()
```

## Denied probes

None. No command was denied.
