# Codex 15-minute collection (gx:spend-stats-hourly-spend/02)

Question: how does gx collect Codex spend in 15-minute buckets, live and for past days (Assumption A1 for Codex)?

Everything below was measured on the Person's real Codex home (`~/.codex`, read through a copy) on 2026-12-12, with the gx state dir (`~/.local/state/gx`, `~/.local/share/gx`) read only. Code references are to trunk (`spend-stats-hourly-spend-design`, `db1a193c0`) unless a branch is named. Dollars are estimates at the API list prices in `ralphloop/metrics/codex_pricing.go` (the Person is on a Codex Plus plan; nothing is billed per request).

## Short answers

- **Pricing a turn: yes.** Every one of the 32,999 `token_count` lines with info carries cumulative input, cached input, output and (on 21,271 of them) cache write tokens, plus `last_token_usage.input_tokens` for the long-prompt price. The model is not on the line: it comes from the last `turn_context` line before it (0 of 32,999 lines lack one). gx already prices a request this way (`codexsession.requestCounter`, `metrics.CodexRequestCost`). The 32,999 lines give 30,500 priced requests worth $1,024.77 over 114 spend days.
- **Double counting: yes, but small and in known versions.** Replayed history in forked and subagent rollouts is counted twice by a plain per-file diff: 726 rows, $25.65, 2.4% of all spend, all in Codex 0.115.0, 0.145.0 and 0.146.0 (March and August 2026). Subagent rollouts otherwise add real spend that must be counted. Repeat `token_count` lines (1,785 of 32,999) double count only if you sum `last_token_usage`; a diff of cumulative totals ignores them.
- **Agent group: only live sessions can be grouped reliably.** gx records name the group of just 8.6% of the past Codex dollars ($88.40 of $1,024.77). The rest is Codex used outside gx or from a hand-started terminal, so it is `Other`. Persist each session's group when gx first sees it, and use the gx records only for the short window where they exist.
- **How far back: 2026-03-06 (9 months, 958 rollouts).** 421 are `.jsonl.zst` (old rollouts are compressed); the 418 under `sessions/` hold $836.26 of the $1,024.77. The old rebuild reads only plain `.jsonl` under `sessions/`, so it sees 18% of the dollars.
- **Store: a per-response store (shape of `claude-usage.json`) is the recommendation**, with the stable id `<thread id>#<cumulative total_tokens>`. See "Store choice".

Also found, not asked: Codex has no 5-hour window on this plan (see "Side findings").

## 1. Can a token count line price a turn?

Source: Codex rollouts, `event_msg` lines of `payload.type == "token_count"`.

Shape of one line (Codex 0.174.0):

```
{"timestamp":"2026-12-12T11:46:47.130Z","ordinal":28,"type":"event_msg","payload":{"type":"token_count",
 "info":{"total_token_usage":{"input_tokens":56477,"cached_input_tokens":24960,"cache_write_input_tokens":0,
 "output_tokens":157,"reasoning_output_tokens":0,"total_tokens":56634},
 "last_token_usage":{"input_tokens":31482,"cached_input_tokens":24960,"cache_write_input_tokens":0,"output_tokens":86,...},
 "model_context_window":475000},"rate_limits":{...}}}
```

Measured over all 958 rollouts (`an1`, `an2`, `an10`):

- 32,999 `token_count` lines with `info`. 21,271 have `cache_write_input_tokens`, 11,728 do not (older Codex). The missing field is treated as 0, as `requestSince` does.
- Input includes cached and written tokens, as `CodexRequestCost` assumes (in the sample line, `total_tokens` is input plus output). gx prices `output_tokens` as it is.
- The model is the last `turn_context` model. Models seen: gpt-6.2-sol (10,744 lines), gpt-5.4 (9,126), gpt-5.6-sol (5,584), gpt-5.3-codex (3,734), gpt-6.1-sol (1,205), gpt-5.6-terra (941), codex-auto-review (643), gpt-5.5 (502), gpt-5.4-mini (275), gpt-6.2-astra (127), gpt-5.6-luna (65), gpt-6-luna (30), gpt-6-astra (13), gpt-6.1-terra (10).
- `codex-auto-review` (the guardian reviewer, 125 rollouts with `thread_source: guardian_review`) has no price row. `codexPriceFor` falls back to the newest `sol` row (gpt-6.2-sol). That costs $12.95 over 27.7M tokens (1.3% of all spend). It is a guess; note it on the page or add a row.
- A line's `timestamp` is when the request finished. It is the time to bucket by. Largest 15-minute bucket: 466 requests. 958 buckets hold spend.
- Newer Codex (0.166.0, 2026-10-30, and later) also writes `token_usage_record` lines with a `response_id`, per-response `usage` and the thread total: 14,720 of them in 634 rollouts. Their `model` is set only from 0.174.0 (8,185 records); all 6,535 earlier records have it null (`an13`). The sum of `usage` per rollout equals the final cumulative total within 0.2% in 619 of 634 rollouts; in the other 15 the cumulative total misses the last request or two (`an11`). Records are a bonus, not a base: they do not exist for 9 months of history, so the diff of cumulative totals must stay the one method for all versions.
- Cross-check against the old ledger: on 2026-11-22 and 2026-12-09 the old ledger's Codex tokens equal this probe's tokens exactly (203,407 and 290,996). On the days they differ (see Section 3) the ledger is lower, because it meters only sessions gx launched.

Pricing rule (what to implement): for each token count line, `request = diff of cumulative totals` from the previous line of the same rollout, clipped at 0, skipped when nothing grew; model = last `turn_context` model; prompt = `last_token_usage.input_tokens`; dollars = `metrics.CodexRequestCost`. This is `codexsession.requestCounter`. It needs one fix for replayed rows (Section 2).

## 2. Can the same turn be counted twice?

### Repeat lines inside one rollout

1,785 of 32,999 lines have the same cumulative total as the line before them (`an3`); 1,731 of those carry a non-zero `last_token_usage`. Summing `last_token_usage` would count those requests twice. The diff of cumulative totals gives 0 for them. Totals never drop inside a file (`an14`).

### Resumed rollouts

A resumed session continues in the same file with the same thread id. No thread id appears twice on disk (`an1`: 0 duplicate ids). 62 files hold two `session_meta` lines with two different ids (the fork case below). Nothing double counts for a plain resume.

### Subagent and forked rollouts

- 331 rollouts are children (`parent_thread_id`), 105 of them also carry `forked_from_id`. All 331 parents are on disk.
- A child's own spend is separate from its parent's: a child's first cumulative total equals its first `last_token_usage` (219 of 220 non-forked children start at their own zero), and the parent's total does not include it (`an3`). Children are 200 `subagent` rollouts ($83.40), 125 `guardian_review` rollouts ($12.95) and 6 others ($1.24). Count them, and give them their root's group.
- Some forks replay the parent's history into the child with fresh timestamps, so a per-file diff counts the parent's spend again. A replayed row is stamped within 1 second of the child's first line and equals a parent's row (same totals and same last usage). Measured with that rule (`an9`):

| Codex | replayed rows | own rows |
|---|---|---|
| 0.115.0 (March, 4 forked files, no start ordinal) | 149 | 20 |
| 0.145.0 (July/August) | 10 | 12 |
| 0.146.0 (August, 37 files) | 567 | 579 |
| all other versions | 0 | 3,445 |

- Total 726 replayed rows, 43.6M tokens, $25.65 (naive $1,050.42 against $1,024.77 deduplicated, `an10`). March: $32.26 against $25.48; August: $212.22 against $193.38. From 0.147.0 on no `token_count` row is replayed. The 0.166.0 and later `token_usage_record` response ids are unique across all files (14,720 records, 14,720 ids, `an2`).
- The ordinal gate in `codexsession/childgate.go` (skip lines before `subagent_history_start_ordinal`) does not fit 0.145.0 and 0.146.0: 591 of their own, later-stamped rows have an ordinal below the start ordinal and would be dropped. In 0.147.0 and later the gate is correct (1,409 own rows at or after the start, 0 replayed). So do not use the ordinal for the replay test.

How to count once (recommended rule, works for every version on disk):

1. Read each rollout's `session_meta` (`ChildMeta`: `ParentThreadID`, `forked_from_id`).
2. For a child, build the parent's row keys `(total input, cached, output, last input, last output)`.
3. Skip a child row that matches a parent key and is stamped less than 1 second after the child's first line. Keep updating the baseline with the skipped row, so the first own row diffs against the last replayed total.
4. Give each emitted request the stable id `<thread id>#<cumulative total_tokens>`. Within a rollout, emitted cumulative totals strictly increase (totals never drop, and a row is emitted only when something grew), so the id is unique, and it survives the move from `.jsonl` to `.jsonl.zst` (same content). Older rollouts (11,728 lines, versions up to 0.133.0 and 0.144.5) have no `ordinal`, so the ordinal cannot be the id.

For live sessions on 0.174.0 no row is replayed, so the live path needs no parent lookup. Keep the check anyway, because a future Codex could replay again.

## 3. Giving each Codex session its coarse Agent group

What gx knows today, and how long it keeps it (`map1`, `map3`, `map4`, `map6`):

- Live token poll (`server/limits/tokenpoll.go`): Queue, Judge and One-off are decided from the ticket (`tokenSessionOf`); an interactive session gets Triage, Design (Session ticket on a map) or `Other` (`interactiveTokenSession`). The group is cached in memory (`tokenPoller.groups`) and is lost when the server restarts. Chat is today's `Other` plus the not-yet-merged rename.
- Interactive session metas (`~/.local/share/gx/sessions/*/meta.json`): 188 sessions, of which 18 are Codex (created 2026-11-14 to 2026-12-11). A meta has `conversation_id` (the rollout thread id), `ticket`, `flow`, `design_ticket`. Of the 18: 15 have no ticket (Chat), 3 are Design.
- Agent dirs (`~/.local/state/gx/agents/<project>/<label>/`): 6,823 dirs. Only the 67 Codex ones (all December) exist, and 61 have `codex-session.json` with the thread id (written by the SessionStart hook). Their epics: `usage-cost-watch-verify-cost-impl` 40 (Queue), `one-offs` 18 (One-off), `usage-cost-watch-changed-file-check-cost-impl` 3 (Queue). Older agent dirs are pruned.
- Judge records (`~/.local/state/gx/judges/*.json`): 541 files, 37 mention the Codex harness, none stores a session id. A past Codex Judge rollout cannot be told from other rollouts of its checkout.

Joining the 958 rollouts (each child with its root) to those records, priced with the rule above (`map2`):

| Group source | rollouts | dollars |
|---|---|---|
| no gx record (Other) | 773 | $936.37 (91.4%) |
| interactive session with no ticket (Chat) | 53 | $44.72 |
| agent dir, `usage-cost-watch-verify-cost-impl` (Queue) | 87 | $31.21 |
| agent dir, `one-offs` (One-off) | 28 | $6.12 |
| interactive session on a map (Design) | 10 | $4.21 |
| agent dir, `usage-cost-watch-changed-file-check-cost-impl` (Queue) | 7 | $2.14 |

The 773 unrecorded rollouts are the Person's own `codex` terminal sessions: `originator codex-tui` in worktrees of gx ($463 + $143 + $52 + $14), in other projects ($48 dfl, $40 + $33 .dotfiles, $34 blf, and more) and `codex exec` benchmark runs under `/private/tmp` (86 rollouts, $4.84). They draw on the same Codex weekly limit, so A3 needs them, and the group for all of them is `Other`.

Recommended rule:

1. Live: take the group exactly as the poll does today, and **persist it with the session** in the new store at first sight (not only in memory), together with the project. A restart then keeps the group.
2. Past: for a rollout whose root thread id is in an interactive meta or in an agent dir with `codex-session.json`, use that record (the same rules as live). Everything else is `Other`. Do not guess from the cwd: a worktree of gx is a hand-started session as often as a queue one (230 hand-started rollouts in gx worktrees against 87 + 28 queue and one-off ones).
3. A child (subagent or guardian) takes the group of its root. 331 children, $97.59.
4. Past Judge and Triage Codex sessions fall back to `Other` (no record names them).
5. Show the limit honestly: past groups for Codex are `Other`-heavy before 2026-11 (no gx record exists), and the Person should expect a mostly `Other` Codex bar for past days.

Check against the old ledger (`ledger`): its Codex rows start on 2026-11-13 (first live day 2026-11-05) and carry dollars only from 2026-12-03; earlier days hold tokens and `$0`. Live days undercount, because only gx-launched sessions are metered and a session's first poll adds nothing: 2026-12-10 ledger 343M tokens and $55.01 against 496M tokens and $96.26 in the rollouts; 2026-12-08 $21.03 against $27.30. Over 2026-11-13 to 2026-12-12 the ledger sums to $92.21 and the rollouts to $301.25.

## 4. How far back do rollouts go?

- Earliest rollout: `2026-03-06T18:40:03Z` (Codex 0.111.0); latest: 2026-12-12. 958 files, 114 days with spend. Months with spend: March 9 days $22.57, April 28 days $222.21, May 23 days $179.70, June 5 days $21.31, July 9 days $20.15, August 10 days $193.38, September none, October 4 days $62.30, November 18 days $155.48, December 8 days $147.66 (`age`).
- Layout: `sessions/YYYY/MM/DD/rollout-<local time>-<thread id>.jsonl`. Old files are `.jsonl.zst`: 418 under `sessions/` (first lines 2026-03-06 to 2026-11-16) and 5 under `archived_sessions/` (2026-07-19 and 2026-11-25). Plain `.jsonl`: 535 files. The directory date is the start date; a long session keeps appending to its start-day file.
- Size on disk: `sessions/` 765 MB (244 MB of it compressed `.zst`), `archived_sessions/` 776 KB. Reading all 958 files, decompressing the `.zst` ones, took 5.6 s wall in a Python probe (all rows decoded).
- No retention setting in `~/.codex/config.toml` (no `retention`, `prune`, `archive` or `history` key), and Codex has not deleted anything since March. gx does not control it; treat the oldest day as "as far back as Codex keeps it", and show days before the first rollout as unavailable.
- Dollars by storage (`age`): `.jsonl.zst` under `sessions/` $836.26 (418 files), `archived_sessions/` $1.47, plain `.jsonl` $187.04 (535 files).
- **`codexsession.SessionDaysIn` (the old rebuild, `migrations/ledgerstep.go:86`) only reads `sessions/**/rollout-*.jsonl`**. It skips every `.jsonl.zst` and all of `archived_sessions/`, so it sees $187.04 of $1,024.77 (18%). A past-day fill for the Spend page has to read `.zst` files (`codexsession.OpenRollout` already decodes them; `designstats/codex.go:listRollouts` already walks both directories and both suffixes) and has to dedupe a thread id that exists in both places.
- The last-7-days fill is cheap: Dec 5 to Dec 12 holds 8,295 of the 30,500 requests, and 14 rollouts started on Dec 12 alone. The full nine months is a one-time backfill of about 6 s of reading.

## 5. Store choice: per-response store or 15-minute rows

Facts for the choice (`size`, `an10`):

| | Per-response store (mirrors `claude-usage.json`) | 15-minute rows in another store |
|---|---|---|
| Records for the 9 months on disk | 30,500 (8,295 in the last 7 days) | 958 rows (project x group), 1,112 with the model |
| Indented JSON size | 9.26 MB | 0.15 MB |
| Re-price (the table changes; the code says the prices hold "at least through 2026-12-31") | yes, from stored tokens, model and prompt | no; stored dollars are final |
| Re-group (a better attribution later; Interactive to Chat rename) | yes, rewrite the group of a thread's records | no |
| Hourly bars for the weekly window | sum at read time | sum rows at read time |
| Drill into a spike (Milestone 5, "sessions behind it") | yes, records name the thread | no; needs a second store |
| Idempotent re-ingest | yes, `Response.ID` replaces its record | needs a `seen` cursor per rollout; the old ledger's `seen` map is 7,662 entries and most of its 1.08 MB |
| Repair after a changed dedupe rule or a price fix | rebuild by re-reading rollouts | rebuild from rollouts anyway |
| Parse cost per read | 9 MB (or 4.5 MB compact), fully loaded on each read in the Claude store's current shape | tiny |
| Same shape as Claude, one reader for both | yes | no |

Recommendation: **a per-response store for Codex**, in its own file (`codex-usage.json`) so a Codex rebuild never touches the Claude store, with the same `Response` shape plus an `at` time, the model, the four token types and the prompt size. A record is one priced request, id `<thread id>#<cumulative total_tokens>`, group and project fixed at first sight. 15-minute and hourly bars are a read-time sum. Reasons:

- Codex prices and Agent groups both change; Claude's design already chose records so they can be corrected (usage-by-group spec). The Person's only ground truth is a rollout re-read, and a records store makes that re-read idempotent.
- Spike drill-down and the by-step splits of later Milestones need the session behind a number.
- The cost of records is size and read time. 30,500 records is 9 MB indented, and the old Claude store design rewrites and reloads the whole file. Ticket 01 (Claude response time store) and the store-choice measurement (A2) set the file shape; Codex should follow whatever they pick (for example one file per month, or compact JSON, or SQLite). If they pick a store that cannot hold the Codex records at that size, fall back to 15-minute rows plus a rollout cursor, and accept that a price change or a regrouping then needs a full re-read of rollouts, which is possible because the rollouts stay on disk (6 s).

Collection design that fits either store:

- **Backfill:** walk `sessions/` and `archived_sessions/`, plain and `.zst`, newest first, build the thread graph from `session_meta`, apply the rules of Sections 1 and 2, commit in one batch. `.zst` files never change, so record a checkpoint per file (path, size) and skip it next time.
- **Live:** extend the 30-second poll (`PollTokensAt`) so it also lists rollouts modified since the last poll, not only the sessions gx launched, and reads each from a stored byte offset (rollouts are append-only; the poll's size+mtime signature already skips idle ones). Sessions gx did not launch get group `Other`. Today the poll reads only the sessions gx knows, so the old ledger shows $55.01 where the rollouts hold $96.26 on 2026-12-10, and the weekly limit counts all of it.
- **Coverage:** every day from 2026-03-06 can be `observed` once the backfill ran, because the rollouts hold every request. A Codex gap exists only for a day before the first rollout, or when a rollout file is missing; a stopped gx server causes no gap (the poll catches up from the offsets).

## Side findings

- **No Codex 5-hour window on this plan.** Rollouts of November and December carry only `rate_limits.primary` with `window_minutes: 10080` (weekly), never 300 (312 plain December rollouts and 218 plain November rollouts contain a 10080 window; none contains a 300 window). `limit-history.json` has `claude-5h`, `claude-weekly` and `codex-weekly` samples and no `codex-5h` (`lh`). The Destination of the map asks for a 5-hour window for Codex; on this plan it can only be the weekly window. A decision for the map.
- `codexsession.ReadTimeline`'s ordinal gate drops the own lines of Codex 0.145.0 and 0.146.0 children (Section 2). It affects Design stats of August 2026 only.
- `SessionDaysIn` skips `.zst` and `archived_sessions/` (Section 4).
- The user-visible Agent group `Other` for Codex will hold most dollars. Name this on the page ("outside gx") or the Codex bars will look broken.

## Probe commands

All probes read a reflink copy of the Codex home and the gx state dir. No file in `~/.codex` or the state dir is changed. Python runs with `-I`. `zstd` is `/opt/homebrew/bin/zstd`.

Setup:

```
WORK=/private/tmp/claude-501/s/436633762586/scratchpad/c15   # any empty temp dir
mkdir -p $WORK/data $WORK/scripts $WORK/out
cp -a --reflink=auto ~/.codex/sessions $WORK/data/sessions
cp -a ~/.codex/archived_sessions $WORK/data/archived_sessions
# write the scripts below into $WORK/scripts/ with a file write, then:
python3 -I $WORK/scripts/extract.py $WORK/data $WORK/out
python3 -I $WORK/scripts/map1.py $WORK/out/gxmap.json
python3 -I $WORK/scripts/an1.py $WORK/out
python3 -I $WORK/scripts/an2.py $WORK/out
python3 -I $WORK/scripts/an3.py $WORK/out
python3 -I $WORK/scripts/an9.py $WORK/out
python3 -I $WORK/scripts/an10.py $WORK/out $WORK/scripts
python3 -I $WORK/scripts/an11.py $WORK/out
python3 -I $WORK/scripts/an13.py $WORK/out
python3 -I $WORK/scripts/an14.py $WORK/data
python3 -I $WORK/scripts/map2.py $WORK/out
python3 -I $WORK/scripts/map3.py
python3 -I $WORK/scripts/map4.py
python3 -I $WORK/scripts/map5.py $WORK/out
python3 -I $WORK/scripts/map6.py
python3 -I $WORK/scripts/age.py $WORK/out
python3 -I $WORK/scripts/ledger.py $WORK/out
python3 -I $WORK/scripts/lh.py
python3 -I $WORK/scripts/size.py $WORK/out
python3 -I $WORK/scripts/ord.py $WORK/out
# window check (Section Side findings)
rg -l --no-messages '"window_minutes":300' $WORK/data/sessions/2026/12 | wc -l
rg -l --no-messages '"window_minutes":10080' $WORK/data/sessions/2026/12 | wc -l
```

`map2.py`, `map5.py`, `age.py`, `ledger.py`, `size.py` and `ord.py` import `lib.py` through a `sys.path.insert` with the scratchpad path `/private/tmp/claude-501/s/436633762586/scratchpad/c15/scripts`. Replace that string with `$WORK/scripts` when you use another dir.

`extract.py` (per-file summaries and per-request rows):

```python
"""Extract per-file summaries and per-request records from Codex rollouts.

usage: python3 -I extract.py DATA_DIR OUT_DIR
Reads DATA_DIR/sessions and DATA_DIR/archived_sessions (.jsonl and .jsonl.zst).
Writes OUT_DIR/files.jsonl and OUT_DIR/requests.jsonl.
"""
import json
import os
import subprocess
import sys

data, out = sys.argv[1], sys.argv[2]
os.makedirs(out, exist_ok=True)


def lines_of(path):
    if path.endswith(".zst"):
        raw = subprocess.run(["zstd", "-dc", path], capture_output=True).stdout
        return raw.decode("utf-8", "replace").splitlines()
    with open(path, encoding="utf-8", errors="replace") as f:
        return f.read().splitlines()


files = []
for top in ("sessions", "archived_sessions"):
    for root, _, names in os.walk(os.path.join(data, top)):
        for n in names:
            if n.startswith("rollout-") and (n.endswith(".jsonl") or n.endswith(".jsonl.zst")):
                files.append((top, os.path.join(root, n)))
files.sort(key=lambda t: os.path.basename(t[1]))

fo = open(os.path.join(out, "files.jsonl"), "w")
ro = open(os.path.join(out, "requests.jsonl"), "w")
for top, path in files:
    meta = {}
    model = ""
    n_tc = n_rec = 0
    last_total = None
    sum_last = 0
    first_ts = last_ts = None
    start_ord = 0
    reqs = []
    recs = []
    for raw in lines_of(path):
        try:
            d = json.loads(raw)
        except Exception:
            continue
        t = d.get("type")
        p = d.get("payload") or {}
        ts = d.get("timestamp")
        if ts:
            first_ts = first_ts or ts
            last_ts = ts
        if t == "session_meta" and not meta:
            src = p.get("source")
            meta = {
                "id": p.get("id"),
                "cwd": p.get("cwd"),
                "cli": p.get("cli_version"),
                "source": src if isinstance(src, str) else "subagent",
                "originator": p.get("originator"),
                "thread_source": p.get("thread_source"),
                "parent": p.get("parent_thread_id")
                or ((src or {}).get("subagent", {}).get("thread_spawn", {}).get("parent_thread_id") if isinstance(src, dict) else None),
                "agent_path": p.get("agent_path"),
                "start_ord": p.get("subagent_history_start_ordinal", 0),
                "forked_from": p.get("forked_from_id"),
            }
        elif t == "turn_context":
            model = p.get("model") or model
        elif t == "event_msg" and p.get("type") == "token_count":
            info = p.get("info")
            if not info:
                continue
            n_tc += 1
            tot = info.get("total_token_usage") or {}
            lst = info.get("last_token_usage") or {}
            reqs.append({
                "ts": ts, "ord": d.get("ordinal"), "model": model,
                "tot": tot, "last": lst,
            })
        elif t == "token_usage_record":
            n_rec += 1
            recs.append({"ts": ts, "ord": d.get("ordinal"), "model": p.get("model"),
                         "resp": p.get("response_id"), "turn": p.get("turn_id"),
                         "usage": p.get("usage"), "thread": p.get("thread_token_usage")})
    fo.write(json.dumps({"top": top, "path": os.path.relpath(path, data), **meta,
                         "n_token_count": n_tc, "n_record": n_rec,
                         "first": first_ts, "last": last_ts}) + "\n")
    for r in reqs:
        ro.write(json.dumps({"file": os.path.basename(path), "id": meta.get("id"), "kind": "tc", **r}) + "\n")
    for r in recs:
        ro.write(json.dumps({"file": os.path.basename(path), "id": meta.get("id"), "kind": "rec", **r}) + "\n")
fo.close()
ro.close()
print(len(files), "files")
```

`price.py` (Python copy of `ralphloop/metrics/codex_pricing.go`):

```python
"""Python copy of ralphloop/metrics/codex_pricing.go (USD per million tokens)."""

PRICES = [
    ("gpt-6.2-astra", (8, 0.40, 40), (16, 0.80, 60)),
    ("gpt-6.2-sol", (2, 0.10, 10), (4, 0.20, 15)),
    ("gpt-6.1-sol", (2, 0.10, 10), (4, 0.20, 15)),
    ("gpt-6.1-terra", (1, 0.05, 5), (2, 0.10, 7.50)),
    ("gpt-6-astra", (10, 1, 50), (20, 2, 75)),
    ("gpt-6-sol", (2, 0.20, 10), (4, 0.40, 15)),
    ("gpt-6-luna", (0.10, 0.01, 0.50), (0.20, 0.02, 0.75)),
    ("gpt-5.6-sol", (5, 0.50, 30), (10, 1, 45)),
    ("gpt-5.6-terra", (2, 0.20, 12), (4, 0.40, 18)),
    ("gpt-5.6-luna", (0.20, 0.02, 1.20), (0.40, 0.04, 1.80)),
    ("gpt-5.5", (5, 0.50, 30), (10, 1, 45)),
    ("gpt-5.4", (2.50, 0.25, 15), (5, 0.50, 22.50)),
    ("gpt-5.4-mini", (0.75, 0.075, 4.50), (0.75, 0.075, 4.50)),
    ("gpt-5.3-codex", (1.75, 0.175, 14), (1.75, 0.175, 14)),
]
LONG_OVER = 272_000
WRITE_FACTOR = 1.25


def price_for(model):
    for p in PRICES:
        if p[0] == model:
            return p
    family = "sol"
    for part in (model or "").split("-"):
        if part in ("astra", "terra", "luna"):
            family = part
    for p in PRICES:
        if p[0].endswith("-" + family):
            return p


def cost(model, prompt, inp, cached, written, out):
    p = price_for(model)
    rate = p[2] if prompt > LONG_OVER else p[1]
    uncached = max(inp - cached - written, 0)
    return (uncached * rate[0] + cached * rate[1] + written * rate[0] * WRITE_FACTOR + out * rate[2]) / 1e6
```

`lib.py` (loading, local day, the request rule with replay skip):

```python
"""Shared loading and pricing for the Codex 15-minute probes."""
import json
import os
import sys
from collections import defaultdict
from datetime import datetime
from zoneinfo import ZoneInfo

sys.path.insert(0, os.path.dirname(__file__))
from price import cost  # noqa: E402

TZ = ZoneInfo("Asia/Jerusalem")


def load(out):
    files, byid = {}, {}
    for l in open(out + "/files.jsonl"):
        f = json.loads(l)
        f["fn"] = f["path"].rsplit("/", 1)[-1]
        files[f["fn"]] = f
        byid[f["id"]] = f
    tc = defaultdict(list)
    for l in open(out + "/requests.jsonl"):
        r = json.loads(l)
        if r["kind"] == "tc":
            tc[r["file"]].append(r)
    return files, byid, tc


def t(s):
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


def key(r):
    x, l = r["tot"], r["last"]
    return (x.get("input_tokens"), x.get("cached_input_tokens"), x.get("output_tokens"), l.get("input_tokens"), l.get("output_tokens"))


def requests(files, byid, tc, fn):
    """Own requests of one rollout: diff of cumulative totals, replayed rows skipped."""
    f = files[fn]
    anc = f.get("forked_from") or f.get("parent")
    pk = {key(r) for r in tc[byid[anc]["fn"]]} if anc in byid else set()
    t0 = t(f["first"])
    prev = dict(input_tokens=0, cached_input_tokens=0, cache_write_input_tokens=0, output_tokens=0)
    rows = []
    for r in tc[fn]:
        tot = r["tot"]
        if "input_tokens" not in tot:
            continue
        replay = key(r) in pk and (t(r["ts"]) - t0).total_seconds() < 1.0
        d = {k: max(tot.get(k, 0) - prev.get(k, 0), 0) for k in prev}
        prev = {k: tot.get(k, 0) for k in prev}
        if replay or not any(d.values()):
            continue
        prompt = (r["last"] or {}).get("input_tokens", 0)
        usd = cost(r["model"], prompt, d["input_tokens"], d["cached_input_tokens"], d["cache_write_input_tokens"], d["output_tokens"])
        rows.append(dict(ts=r["ts"], model=r["model"], usd=usd, tokens=d["input_tokens"] + d["output_tokens"]))
    return rows
```

`an1.py` (versions, files, ids, months):

```python
import json
import sys
from collections import Counter, defaultdict

out = sys.argv[1]
files = [json.loads(l) for l in open(out + "/files.jsonl")]
print("files", len(files))
print("top", Counter(f["top"] for f in files))
print("ext", Counter(f["path"].rsplit(".", 1)[-1] for f in files))
print("source", Counter(f.get("source") for f in files))
print("originator", Counter(f.get("originator") for f in files))
print("thread_source", Counter(f.get("thread_source") for f in files))
print("with parent", sum(1 for f in files if f.get("parent")))
print("with forked_from", sum(1 for f in files if f.get("forked_from")))
print("start_ord>0", sum(1 for f in files if f.get("start_ord")))
print("no id", sum(1 for f in files if not f.get("id")))
print("no token_count", sum(1 for f in files if f["n_token_count"] == 0))
bycli = defaultdict(lambda: [0, 0, 0, None, None])
for f in files:
    c = f.get("cli") or "?"
    b = bycli[c]
    b[0] += 1
    b[1] += f["n_token_count"]
    b[2] += f["n_record"]
    b[3] = min(filter(None, [b[3], f["first"]])) if f["first"] else b[3]
    b[4] = max(filter(None, [b[4], f["last"]])) if f["last"] else b[4]
print("cli: files, token_count lines, token_usage_record lines, first, last")
for c, b in sorted(bycli.items()):
    print(c, b)
ids = Counter(f.get("id") for f in files)
print("duplicate ids", [(i, n) for i, n in ids.items() if n > 1][:10])
firsts = sorted(f["first"] for f in files if f["first"])
print("earliest", firsts[0], "latest", firsts[-1])
bymonth = Counter(f["first"][:7] for f in files if f["first"])
print(sorted(bymonth.items()))
```

`an2.py` (fields, model coverage, records against token counts, response id uniqueness):

```python
import json
import sys
from collections import Counter, defaultdict

out = sys.argv[1]
files = {}
for l in open(out + "/files.jsonl"):
    f = json.loads(l)
    files[f["path"].rsplit("/", 1)[-1]] = f
reqs = [json.loads(l) for l in open(out + "/requests.jsonl")]
tc = [r for r in reqs if r["kind"] == "tc"]
rec = [r for r in reqs if r["kind"] == "rec"]
print("token_count", len(tc), "records", len(rec))

# 1. fields on token_count totals
keys = Counter()
for r in tc:
    keys[tuple(sorted(r["tot"].keys()))] += 1
print("total_token_usage key sets:")
for k, n in keys.most_common():
    print(n, k)
print("tc with empty model", sum(1 for r in tc if not r["model"]), "of", len(tc))
print("tc models", Counter(r["model"] for r in tc).most_common(20))

# 2. last_token_usage vs diff of total
bad = 0
n = 0
prev = {}
for r in tc:
    f = r["file"]
    t = r["tot"]
    l = r["last"]
    p = prev.get(f)
    if p is not None and l and "input_tokens" in l and "input_tokens" in t:
        n += 1
        d = t["input_tokens"] - p["input_tokens"]
        if d != l["input_tokens"]:
            bad += 1
    prev[f] = t
print("diff(total.input)!=last.input", bad, "of", n)

# 3. record vs token_count equality for files with records
bytc = defaultdict(list)
for r in tc:
    bytc[r["file"]].append(r)
byrec = defaultdict(list)
for r in rec:
    byrec[r["file"]].append(r)
mism = 0
cmp_n = 0
for f, rs in byrec.items():
    tcs = bytc[f]
    totals = {json.dumps(x["tot"], sort_keys=True) for x in tcs}
    for x in rs:
        cmp_n += 1
        if json.dumps(x["thread"], sort_keys=True) not in totals:
            mism += 1
print("record.thread_token_usage not found among token_count totals", mism, "of", cmp_n)
print("records per file == tc per file:", sum(1 for f in byrec if len(byrec[f]) == len(bytc[f])), "of", len(byrec))
print("files with records but no tc", sum(1 for f in byrec if not bytc[f]))
print("files with tc>rec among record files", Counter(len(bytc[f]) - len(byrec[f]) for f in byrec).most_common(8))

# 4. response_id uniqueness
resp = Counter(x["resp"] for x in rec)
dup = {k: v for k, v in resp.items() if v > 1}
print("records", len(rec), "unique response_id", len(resp), "duplicated ids", len(dup), "extra rows", sum(v - 1 for v in dup.values()))
```

`an3.py` (repeat lines, replay in forks, shared totals across files):

```python
import json
import sys
from collections import Counter, defaultdict

out = sys.argv[1]
files = {}
for l in open(out + "/files.jsonl"):
    f = json.loads(l)
    files[f["path"].rsplit("/", 1)[-1]] = f
reqs = [json.loads(l) for l in open(out + "/requests.jsonl")]
tc = [r for r in reqs if r["kind"] == "tc"]

cat = Counter()
prev = {}
ex = []
for r in tc:
    f = r["file"]
    t, l = r["tot"], r["last"]
    p = prev.get(f)
    prev[f] = t
    if p is None or not l:
        continue
    d = t["input_tokens"] - p["input_tokens"]
    if d == l["input_tokens"]:
        continue
    if d == 0:
        cat["total unchanged (repeat line), last nonzero"] += 1
    elif d < 0:
        cat["total dropped"] += 1
    elif l["input_tokens"] == 0:
        cat["last zero but total grew"] += 1
    else:
        cat["other"] += 1
        if len(ex) < 3:
            ex.append((f, r["ts"], p["input_tokens"], t["input_tokens"], l["input_tokens"]))
print("diff mismatch categories", cat, ex)

rep = 0
prev = {}
for r in tc:
    k = json.dumps(r["tot"], sort_keys=True)
    if prev.get(r["file"]) == k:
        rep += 1
    prev[r["file"]] = k
print("token_count lines whose total equals previous line in the same file", rep, "of", len(tc))

first = {}
for r in tc:
    first.setdefault(r["file"], r)
c = Counter()
for fn, r in first.items():
    f = files[fn]
    if f.get("parent"):
        c["child first total.input == last.input" if r["tot"]["input_tokens"] == r["last"].get("input_tokens") else "child first total > last (inherits)"] += 1
print(c)
ids = {f["id"] for f in files.values()}
print("forked_from parent present on disk", sum(1 for f in files.values() if f.get("forked_from") in ids), "of", sum(1 for f in files.values() if f.get("forked_from")))
print("parent present on disk", sum(1 for f in files.values() if f.get("parent") in ids), "of", sum(1 for f in files.values() if f.get("parent")))
```

`an9.py` (replay signature by Codex version):

```python
"""Replay signature: rows of a child stamped within 1 s of the child's first line, and rows before start_ord."""
import json
import sys
from collections import Counter, defaultdict
from datetime import datetime

out = sys.argv[1]
files = {}
byid = {}
for l in open(out + "/files.jsonl"):
    f = json.loads(l)
    fn = f["path"].rsplit("/", 1)[-1]
    f["fn"] = fn
    files[fn] = f
    byid[f["id"]] = f
tc = defaultdict(list)
for l in open(out + "/requests.jsonl"):
    r = json.loads(l)
    if r["kind"] == "tc":
        tc[r["file"]].append(r)


def t(s):
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


def key(r):
    x, l = r["tot"], r["last"]
    return (x.get("input_tokens"), x.get("cached_input_tokens"), x.get("output_tokens"), l.get("input_tokens"), l.get("output_tokens"))


c = Counter()
for fn, f in files.items():
    anc = f.get("forked_from") or f.get("parent")
    if anc not in byid:
        continue
    pk = {key(r) for r in tc[byid[anc]["fn"]]}
    t0 = t(f["first"])
    so = f.get("start_ord") or 0
    for r in tc[fn]:
        early = (t(r["ts"]) - t0).total_seconds() < 1.0
        match = key(r) in pk
        before = bool(so) and r["ord"] < so
        c[(f.get("cli") if f.get("cli") in ("0.115.0", "0.145.0", "0.146.0") else "other", "match" if match else "own", "stamp<1s" if early else "later", "ord<start" if before else ("ord>=start" if so else "nostart"))] += 1
for k, v in sorted(c.items()):
    print(v, k)
```

`an10.py` (naive against deduplicated cost, by month, 15-minute buckets):

```python
"""Price every Codex request three ways and compare.

A  naive: diff of totals per file, replay rows kept (what SessionDaysIn/ReadStatsIn do per file).
B  dedup: replay rows (stamped within 1 s of the child's first line and equal to an ancestor's row) skipped; baseline kept.
C  records: token_usage_record per response (>= cli 0.166).
"""
import json
import sys
from collections import Counter, defaultdict
from datetime import datetime
from zoneinfo import ZoneInfo

sys.path.insert(0, sys.argv[2])
from price import cost  # noqa: E402

out = sys.argv[1]
TZ = ZoneInfo("Asia/Jerusalem")
files = {}
byid = {}
for l in open(out + "/files.jsonl"):
    f = json.loads(l)
    fn = f["path"].rsplit("/", 1)[-1]
    f["fn"] = fn
    files[fn] = f
    byid[f["id"]] = f
tc = defaultdict(list)
rec = defaultdict(list)
for l in open(out + "/requests.jsonl"):
    r = json.loads(l)
    (tc if r["kind"] == "tc" else rec)[r["file"]].append(r)


def t(s):
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


def key(r):
    x, l = r["tot"], r["last"]
    return (x.get("input_tokens"), x.get("cached_input_tokens"), x.get("output_tokens"), l.get("input_tokens"), l.get("output_tokens"))


def requests(fn, skip_replay):
    f = files[fn]
    anc = f.get("forked_from") or f.get("parent")
    pk = set()
    if skip_replay and anc in byid:
        pk = {key(r) for r in tc[byid[anc]["fn"]]}
    t0 = t(f["first"])
    prev = dict(input_tokens=0, cached_input_tokens=0, cache_write_input_tokens=0, output_tokens=0)
    out_rows = []
    for r in tc[fn]:
        tot = r["tot"]
        if "input_tokens" not in tot:
            continue
        replay = skip_replay and key(r) in pk and (t(r["ts"]) - t0).total_seconds() < 1.0
        d = {k: max(tot.get(k, 0) - prev.get(k, 0), 0) for k in prev}
        prev = {k: tot.get(k, 0) for k in prev}
        if replay or not any(d.values()):
            continue
        prompt = (r["last"] or {}).get("input_tokens", 0)
        out_rows.append(dict(ts=r["ts"], model=r["model"], prompt=prompt, inp=d["input_tokens"], cached=d["cached_input_tokens"],
                             written=d["cache_write_input_tokens"], out=d["output_tokens"]))
    return out_rows


def dollars(rows):
    return sum(cost(r["model"], r["prompt"], r["inp"], r["cached"], r["written"], r["out"]) for r in rows)


A = B = 0.0
tokA = tokB = 0
byday = defaultdict(float)
bymonth = defaultdict(lambda: [0.0, 0.0])
nreq = 0
for fn in files:
    ra = requests(fn, False)
    rb = requests(fn, True)
    ca, cb = dollars(ra), dollars(rb)
    A += ca
    B += cb
    tokA += sum(r["inp"] + r["out"] for r in ra)
    tokB += sum(r["inp"] + r["out"] for r in rb)
    nreq += len(rb)
    for r in rb:
        byday[t(r["ts"]).astimezone(TZ).strftime("%Y-%m-%d")] += cost(r["model"], r["prompt"], r["inp"], r["cached"], r["written"], r["out"])
    m = files[fn]["first"][:7]
    bymonth[m][0] += ca
    bymonth[m][1] += cb
print("A naive $%.2f tokens %d | B dedup $%.2f tokens %d | requests(B) %d" % (A, tokA, B, tokB, nreq))
print("replay removed: $%.2f (%.1f%%), tokens %d" % (A - B, 100 * (A - B) / A, tokA - tokB))
for m, (a, b) in sorted(bymonth.items()):
    print(m, "naive %.2f dedup %.2f" % (a, b))

buckets = Counter()
for fn in files:
    for r in requests(fn, True):
        d = t(r["ts"]).astimezone(TZ)
        buckets[d.strftime("%Y-%m-%d %H:") + "%02d" % (d.minute // 15 * 15)] += 1
print("days with spend", len(byday), "15-min buckets with spend", len(buckets), "max requests in one bucket", max(buckets.values()))
last7 = sorted(byday)[-7:]
print("last 7 days", [(d, round(byday[d], 2)) for d in last7])
```

`an11.py` (records against final totals):

```python
import json
import sys
from collections import defaultdict

out = sys.argv[1]
tc = defaultdict(list)
rec = defaultdict(list)
for l in open(out + "/requests.jsonl"):
    r = json.loads(l)
    (tc if r["kind"] == "tc" else rec)[r["file"]].append(r)
rows = []
for fn, rs in rec.items():
    last_tot = tc[fn][-1]["tot"]
    last_rec_thread = rs[-1]["thread"]
    s = {k: sum((r["usage"] or {}).get(k, 0) for r in rs) for k in ("input_tokens", "cached_input_tokens", "output_tokens")}
    rows.append((fn, last_tot["input_tokens"], s["input_tokens"], last_rec_thread["input_tokens"], last_tot["output_tokens"], s["output_tokens"], len(tc[fn]), len(rs)))
bad = [r for r in rows if r[1] != r[2] or r[4] != r[5]]
print("files with records", len(rows), "where sum(record.usage) != final total", len(bad))
bad.sort(key=lambda r: -abs(r[1] - r[2]))
for r in bad[:8]:
    print(r[0][-48:], "final_total.in", r[1], "sum_rec.in", r[2], "last_rec_thread.in", r[3], "| out", r[4], r[5], "| tc", r[6], "rec", r[7])
tot_final = sum(r[1] for r in rows)
tot_rec = sum(r[2] for r in rows)
print("sum final totals", tot_final, "sum records", tot_rec)
```

`an13.py` (record model by version):

```python
import json
import sys
from collections import Counter

out = sys.argv[1]
files = {}
for l in open(out + "/files.jsonl"):
    f = json.loads(l)
    files[f["path"].rsplit("/", 1)[-1]] = f
c = Counter()
for l in open(out + "/requests.jsonl"):
    r = json.loads(l)
    if r["kind"] == "rec":
        c[(files[r["file"]].get("cli"), "model set" if r["model"] else "model None")] += 1
for k, v in sorted(c.items()):
    print(v, k)
```

`an14.py` (resumed rollouts, total drops):

```python
"""Resumed rollouts: several session_meta lines in one file, or a total that drops inside one file."""
import json
import os
import subprocess
import sys
from collections import Counter

data = sys.argv[1]
multi = Counter()
drops = Counter()
ex = []
for top in ("sessions", "archived_sessions"):
    for root, _, names in os.walk(os.path.join(data, top)):
        for n in names:
            if not n.startswith("rollout-"):
                continue
            p = os.path.join(root, n)
            if p.endswith(".zst"):
                text = subprocess.run(["zstd", "-dc", p], capture_output=True).stdout.decode("utf-8", "replace")
            else:
                text = open(p, encoding="utf-8", errors="replace").read()
            metas = 0
            ids = set()
            prev = 0
            for line in text.splitlines():
                try:
                    d = json.loads(line)
                except Exception:
                    continue
                pl = d.get("payload") or {}
                if d.get("type") == "session_meta":
                    metas += 1
                    ids.add(pl.get("id"))
                elif d.get("type") == "event_msg" and pl.get("type") == "token_count" and pl.get("info"):
                    tot = pl["info"]["total_token_usage"].get("total_tokens", 0)
                    if tot < prev:
                        drops["total dropped within a file"] += 1
                        if len(ex) < 3:
                            ex.append((n[-40:], prev, tot))
                    prev = tot
            multi[(metas, len(ids))] += 1
print("(session_meta lines, distinct ids) -> files", dict(multi))
print(dict(drops), ex)
```

`map1.py` (gx-side records; read only):

```python
"""Which gx-side records can name the Agent group of a Codex rollout?

Reads (read-only): ~/.local/share/gx/sessions/*/meta.json (interactive sessions),
~/.local/state/gx/agents/*/*/codex-session.json + meta.json (iteration sessions).
"""
import collections
import glob
import json
import os
import sys

home = os.path.expanduser("~")
c = collections.Counter()
keys = collections.Counter()
inter = []
for p in glob.glob(home + "/.local/share/gx/sessions/*/meta.json"):
    m = json.load(open(p))
    c[m.get("harness")] += 1
    keys.update(m.keys())
    inter.append(m)
print("interactive session metas by harness", dict(c))
print("keys", dict(keys))
ex = [m for m in inter if m.get("harness") == "codex"][:2]
for m in ex:
    print({k: str(v)[:70] for k, v in m.items()})

agent = []
for p in glob.glob(home + "/.local/state/gx/agents/*/*/codex-session.json"):
    cs = json.load(open(p))
    mp = os.path.join(os.path.dirname(p), "meta.json")
    meta = json.load(open(mp)) if os.path.exists(mp) else {}
    agent.append((cs.get("session_id"), meta.get("epic"), meta.get("label"), cs.get("cwd")))
print("agent dirs with codex-session.json", len(agent))
print(collections.Counter(a[1] for a in agent).most_common(10))
json.dump({"interactive": inter, "agent": agent}, open(sys.argv[1], "w"))
```

`map2.py` (group classes and unmatched breakdown):

```python
import json
import re
import sys
from collections import Counter, defaultdict

sys.path.insert(0, "/private/tmp/claude-501/s/436633762586/scratchpad/c15/scripts")
from lib import load, requests  # noqa: E402

out = sys.argv[1]
files, byid, tc = load(out)
gx = json.load(open(out + "/gxmap.json"))
agent = {a[0]: a for a in gx["agent"]}
inter = {m["conversation_id"]: m for m in gx["interactive"] if m.get("harness") == "codex"}
print("interactive codex flows", Counter((m.get("flow"), bool(m.get("ticket")), bool(m.get("design_ticket"))) for m in inter.values()))


def root(f):
    seen = set()
    while True:
        nxt = f.get("forked_from") or f.get("parent")
        if not nxt or nxt not in byid or nxt in seen:
            return f
        seen.add(nxt)
        f = byid[nxt]


def cwd_class(cwd):
    cwd = cwd or ""
    if re.search(r"/one-offs-item-\d+$", cwd):
        return "gx one-offs worktree"
    if re.search(r"-impl(-item-\w+)?$|-item-\w+$", cwd):
        return "gx impl/item worktree"
    if cwd.endswith("-design"):
        return "gx design worktree"
    if cwd.endswith("/.bare"):
        return "gx .bare"
    if "/dev/gx/" in cwd:
        return "other gx worktree"
    if "/.local/share/gx" in cwd or "/.local/state/gx" in cwd:
        return "gx data dir"
    return "outside gx (" + cwd.rsplit("/", 1)[-1][:20] + ")" if cwd else "no cwd"


tot = defaultdict(lambda: [0, 0.0])
unm = defaultdict(lambda: [0, 0.0])
byorig = defaultdict(lambda: [0, 0.0])
for fn, f in files.items():
    usd = sum(r["usd"] for r in requests(files, byid, tc, fn))
    rt = root(f)
    rid = rt["id"]
    if rid in agent:
        cls = "agent-dir:" + str(agent[rid][1])
    elif rid in inter:
        m = inter[rid]
        cls = "interactive:" + str(m.get("flow") or ("design" if m.get("ticket") else "no-ticket"))
    else:
        cls = "no gx record"
        cc = cwd_class(rt.get("cwd"))
        k = (cc, rt.get("originator"), rt.get("thread_source"))
        unm[k][0] += 1
        unm[k][1] += usd
    tot[cls][0] += 1
    tot[cls][1] += usd
    byorig[(f.get("originator"), f.get("thread_source"), "child" if f.get("parent") else "root")][0] += 1
    byorig[(f.get("originator"), f.get("thread_source"), "child" if f.get("parent") else "root")][1] += usd
print("class -> files, $ (children counted with their root)")
for k, v in sorted(tot.items(), key=lambda x: -x[1][1]):
    print(" ", k, v[0], round(v[1], 2))
print("no-gx-record roots' descendants by (cwd class, originator, thread_source) -> files, $")
for k, v in sorted(unm.items(), key=lambda x: -x[1][1])[:20]:
    print(" ", k, v[0], round(v[1], 2))
print("by originator/thread_source/child")
for k, v in sorted(byorig.items(), key=lambda x: -x[1][1]):
    print(" ", k, v[0], round(v[1], 2))
```

`map3.py` (agent dirs by harness and month):

```python
import collections
import glob
import json
import os
import datetime

home = os.path.expanduser("~")
c = collections.Counter()
first = {}
has = collections.Counter()
for p in glob.glob(home + "/.local/state/gx/agents/*/*/meta.json"):
    m = json.load(open(p))
    h = m.get("harness")
    mt = datetime.datetime.fromtimestamp(os.path.getmtime(p)).strftime("%Y-%m")
    c[(h, mt)] += 1
    if h == "codex":
        has[os.path.exists(os.path.join(os.path.dirname(p), "codex-session.json"))] += 1
print("agent dirs by (harness, month of meta mtime)")
for k, v in sorted(c.items(), key=lambda x: (str(x[0][0]), x[0][1])):
    print(" ", k, v)
print("codex agent dirs with codex-session.json:", dict(has))
ts = []
for p in glob.glob(home + "/.local/share/gx/sessions/*/meta.json"):
    m = json.load(open(p))
    if m.get("harness") == "codex":
        ts.append(m["created_at"][:10])
print("codex interactive created_at", sorted(ts))
js = glob.glob(home + "/.local/state/gx/judges/*")
print("judge dirs", len(js), js[:2])
```

`map4.py` (judge record keys):

```python
import glob
import json
import os
import collections

home = os.path.expanduser("~")
keys = collections.Counter()
ex = None
n_codex = 0
for p in glob.glob(home + "/.local/state/gx/judges/*.json"):
    d = json.load(open(p))
    keys.update(d.keys() if isinstance(d, dict) else [])
    if ex is None:
        ex = {k: str(v)[:60] for k, v in d.items()}
    if "codex" in json.dumps(d).lower():
        n_codex += 1
print(keys)
print(ex)
print("judge files mentioning codex", n_codex)
labels = collections.Counter()
for p in glob.glob(home + "/.local/state/gx/agents/gx/*/meta.json"):
    m = json.load(open(p))
    if m.get("harness") == "codex":
        labels[(m.get("epic"), m.get("label", "")[:30])] += 1
print(list(labels.items())[:8])
```

`map5.py` (`codex exec` rollouts):

```python
import re
import sys
from collections import Counter

sys.path.insert(0, "/private/tmp/claude-501/s/436633762586/scratchpad/c15/scripts")
from lib import load  # noqa: E402

files, byid, tc = load(sys.argv[1])
c = Counter()
months = Counter()
for f in files.values():
    if f.get("originator") == "codex_exec":
        c[re.sub(r"\d+", "N", f.get("cwd") or "")] += 1
        months[f["first"][:7]] += 1
print("codex_exec cwd shapes", c.most_common(8))
print("codex_exec by month", sorted(months.items()))
```

`map6.py` (judge records by harness):

```python
import glob
import json
import os
from collections import Counter

c = Counter()
for p in glob.glob(os.path.expanduser("~/.local/state/gx/judges/*.json")):
    d = json.load(open(p))
    c[d.get("harness") if "harness" in d else "(no harness key)"] += 1
print("judge records by harness", dict(c))
```

`age.py` (storage, months, last days):

```python
import sys
from collections import Counter, defaultdict

sys.path.insert(0, "/private/tmp/claude-501/s/436633762586/scratchpad/c15/scripts")
from lib import load, requests, t, TZ  # noqa: E402

files, byid, tc = load(sys.argv[1])
usd = Counter()
n = Counter()
zst_days = []
plain_days = []
for fn, f in files.items():
    ext = "archived_sessions" if f["top"] == "archived_sessions" else ("zst" if fn.endswith(".zst") else "jsonl")
    d = sum(r["usd"] for r in requests(files, byid, tc, fn))
    usd[ext] += d
    n[ext] += 1
    (zst_days if ext == "zst" else plain_days).append(f["first"][:10])
print("by storage: files", dict(n), "$", {k: round(v, 2) for k, v in usd.items()})
print("zst first-line days: earliest", min(zst_days), "latest", max(zst_days))
print("plain first-line days: earliest", min(plain_days), "latest", max(plain_days))
print("total $", round(sum(usd.values()), 2))
bymonth = defaultdict(lambda: [set(), 0.0])
for fn in files:
    for r in requests(files, byid, tc, fn):
        d = t(r["ts"]).astimezone(TZ)
        bymonth[d.strftime("%Y-%m")][0].add(d.strftime("%Y-%m-%d"))
        bymonth[d.strftime("%Y-%m")][1] += r["usd"]
for m, (days, u) in sorted(bymonth.items()):
    print(m, "days with spend", len(days), "$", round(u, 2))
daily = Counter()
for fn in files:
    for r in requests(files, byid, tc, fn):
        daily[t(r["ts"]).astimezone(TZ).strftime("%Y-%m-%d")] += r["usd"]
last = sorted(daily)[-14:]
print("last 14 spend-days", [(d[5:], round(daily[d], 2)) for d in last])
```

`ledger.py` (old token ledger against the rollouts):

```python
import json
import os
import sys
from collections import Counter, defaultdict

sys.path.insert(0, "/private/tmp/claude-501/s/436633762586/scratchpad/c15/scripts")
from lib import load, requests, t, TZ  # noqa: E402

d = json.load(open(os.path.expanduser("~/.local/state/gx/token-ledger.json")))
rows = [r for r in d["rows"] if r["harness"] == "codex"]
print("ledger codex rows", len(rows), "first live", d.get("firstLiveDay"), "first rebuilt", d.get("firstRebuiltDay"))
led = defaultdict(lambda: [0, 0.0])
grp = Counter()
for r in rows:
    led[r["day"]][0] += r["tokens"]
    led[r["day"]][1] += r["dollars"]
    grp[r["group"]] += r["dollars"]
print("ledger codex groups $", {k: round(v, 2) for k, v in grp.items()})
files, byid, tc = load(sys.argv[1])
mine = defaultdict(lambda: [0, 0.0])
for fn in files:
    for r in requests(files, byid, tc, fn):
        k = t(r["ts"]).astimezone(TZ).strftime("%Y-%m-%d")
        mine[k][0] += r["tokens"]
        mine[k][1] += r["usd"]
days = sorted(set(led) | {k for k in mine if k >= min(led)})
print("day | ledger tokens $ | rollouts tokens $")
tl = tm = 0.0
for k in days:
    a, b = led.get(k, [0, 0.0]), mine.get(k, [0, 0.0])
    tl += a[1]
    tm += b[1]
    print(k, a[0], round(a[1], 2), "|", b[0], round(b[1], 2))
print("sum ledger $", round(tl, 2), "sum rollouts $", round(tm, 2))
```

`lh.py` (limit history windows):

```python
import json
import os
from collections import Counter

d = json.load(open(os.path.expanduser("~/.local/state/gx/limit-history.json")))
print(type(d), list(d.keys())[:10] if isinstance(d, dict) else len(d))
samples = d.get("samples", d) if isinstance(d, dict) else d
if isinstance(samples, dict):
    for k, v in samples.items():
        if isinstance(v, list) and v:
            print(k, len(v), "first", json.dumps(v[0])[:160], "last", json.dumps(v[-1])[:160])
elif isinstance(samples, list):
    c = Counter(s.get("provider") or s.get("key") for s in samples)
    print(c)
    print(json.dumps(samples[-1])[:300])
```

`size.py` (store sizes):

```python
import json
import re
import sys
from collections import Counter, defaultdict

sys.path.insert(0, "/private/tmp/claude-501/s/436633762586/scratchpad/c15/scripts")
from lib import load, requests, t, TZ  # noqa: E402

files, byid, tc = load(sys.argv[1])
per_response = {}
buckets = {}
last7 = 0
n = 0
cutoff = "2026-12-05"
for fn, f in files.items():
    rid = f["id"]
    for i, r in enumerate(requests(files, byid, tc, fn)):
        local = t(r["ts"]).astimezone(TZ)
        n += 1
        key = "%s:%d" % (rid, i)
        per_response[key] = {"id": key, "at": r["ts"], "day": local.strftime("%Y-%m-%d"), "project": "gx", "group": "Other",
                             "model": r["model"], "tokens": r["tokens"], "dollars": round(r["usd"], 6)}
        bk = (local.strftime("%Y-%m-%dT%H:") + "%02d" % (local.minute // 15 * 15), "gx", "Other")
        b = buckets.setdefault(bk, {"bucket": bk[0], "project": bk[1], "group": bk[2], "tokens": 0, "dollars": 0.0})
        b["tokens"] += r["tokens"]
        b["dollars"] += r["usd"]
        if per_response[key]["day"] >= cutoff:
            last7 += 1
print("requests", n, "in last 7 days (since", cutoff + ")", last7)
s1 = len(json.dumps({"responses": per_response}, indent=2))
s2 = len(json.dumps({"rows": list(buckets.values())}, indent=2))
print("per-response store, indented JSON bytes", s1, "= %.2f MB" % (s1 / 1e6))
print("15-minute rows store (project x group), indented JSON bytes", s2, "rows", len(buckets), "= %.2f MB" % (s2 / 1e6))
bm = Counter()
for fn in files:
    for r in requests(files, byid, tc, fn):
        local = t(r["ts"]).astimezone(TZ)
        bm[(local.strftime("%Y-%m-%dT%H:") + "%02d" % (local.minute // 15 * 15), r["model"])] += 1
print("15-minute x model rows", len(bm))
```

`ord.py` (ordinals and cache write field by version):

```python
import sys
from collections import Counter

sys.path.insert(0, "/private/tmp/claude-501/s/436633762586/scratchpad/c15/scripts")
from lib import load  # noqa: E402

files, byid, tc = load(sys.argv[1])
c = Counter()
cw = Counter()
for fn, rows in tc.items():
    cli = files[fn].get("cli")
    for r in rows:
        c[(cli, r["ord"] is None)] += 1
        cw[(cli, "cache_write" in r["tot"] and True)] += 1
first_no_ord = sorted({k[0] for k, v in c.items() if k[1]})
print("cli versions with token_count lines lacking ordinal:", first_no_ord)
print("ordinal present on", sum(v for k, v in c.items() if not k[1]), "of", sum(c.values()))
d = Counter()
for fn, rows in tc.items():
    o = Counter(r["ord"] for r in rows if r["ord"] is not None)
    d[sum(1 for v in o.values() if v > 1)] += 1
print("files with repeated ordinals among token_count lines:", {k: v for k, v in d.items()})
```

Note on `ord.py`: its `cache_write` line tests the key `"cache_write"`, which no payload has, so that output line is not used. The count of lines with `cache_write_input_tokens` (21,271) comes from `an2.py`'s key-set table. The 0.174.0 `token_count` line shape in Section 1 was read with `head -1` and `rg '"token_count"' <rollout> | head -2` on one December rollout.
