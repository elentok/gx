# What filled the context of the mock work sessions

Research for `gx:mock-flow-proof-problems/01`. Epic studied: `gx:rebase-mid-implement-impl-2`. Code read at `271e575f4` (main on 2026-12-25). Times are UTC+2 on 2026-12-24.

## Answer in short

- **The mock check output is mostly the web build log.** One run prints about 26,000 bytes of pnpm and Vite output (284 lines, about 12,500 tokens) and under 1,200 bytes of verdicts. This is still true on main. It is planned in `gx:ready-follow-ups-6/109` (open).
- **The chain 04 to 04b2 spent its context before the check**, on code reading, skill files and two product bugs. 04b2 ran the check once, at 126,587 tokens, but the result shows the Rebase panel as a missing part. 04b3 was the first session that set the click lists and compared the panel text.
- **One gx bug made 04b2 run the check past its limit.** The Person's `reach` answer was ignored, because the used answer number of 04b1 was copied into 04b2 (`tickets/forkprogress/forkprogress.go:Check` and `answers`). Still on main. Planned in `gx:ready-follow-ups-6/124` (open).
- **Ticket 28 read the notes of every ticket** (63,000 to 73,000 bytes, about 29,000 to 34,000 tokens) in two of its four sessions, and ran the full mock check in all four.
- **Problem 8 of the map (split verify part) is already planned**: `gx:ready-follow-ups-6/51` (open).

## How it was measured

- Source: the Claude transcripts of the sessions, under `~/.claude/projects/-Users-david-dev-gx-rebase-mid-implement-impl-2-item-<NN>/`. There are no Codex sessions for these tickets (the run log has `claude` sessions only).
- **ctx** = input + cache creation + cache read tokens of one request. **peak** = the largest ctx of the session. **start** = ctx of the first request.
- **Tokens of one item** = ctx of the next request − ctx of this request − output tokens of this request, shared by byte size between the items that entered in that gap. This is measured, but the share inside one gap is an estimate.
- A command that reads several things is one item and gets one category. The category comes from the command text (rules in `Probe commands`), so mixed commands are approximate.
- `start` holds the system prompt, tools, project instructions and the launch skill. The launch skill is not in the category columns.
- Screenshots have no byte size. One image cost 1,000 to 1,300 tokens.

## Context per session

Launch skill size at the start: `gx-implement` 42,583 bytes, `gx-verify-epic` 13,419 bytes, `gx-mock-review` 1,888 bytes.

| Ticket (session) | start | peak | ticket and epic text | skill files | mock check output | review JSON | mock HTML | screenshots | spec and repo docs | code, git, search | tests, browser | own output |
| --- | --: | --: | --: | --: | --: | --: | --: | --: | --: | --: | --: | --: |
| 04 (8e33d983) | 33.1K | 125.5K | 6.3K | 0 | 0 | 0 | 4.1K | 0 | 0 | 64.5K | 0 | 12.8K |
| 04b (d33c9bec) | 32.9K | 107.5K | 16.4K | 13.7K | 0 | 0 | 0 | 0 | 0.8K | 31.8K | 0 | 10.0K |
| 04b1 (94f27692) | 33.1K | 126.2K | 7.4K | 6.6K | 0 | 0 | 0 | 0 | 0.8K | 44.4K | 1.2K | 27.4K |
| 04b2 (80d2e4ed) | 32.9K | 144.2K | 4.7K | 6.9K | 12.9K | 0 | 0 | 0 | 7.7K | 42.8K | 3.9K | 25.8K |
| 07a1 (33c14fc1) | 33.1K | 119.9K | 4.4K | 12.7K | 5.0K | 0 | 0 | 7.3K | 0 | 36.4K | 1.3K | 15.3K |
| 19 (2025e47b) | 22.9K | 118.2K | 19.2K | 11.2K | 5.1K | 0 | 4.2K | 2.5K | 0 | 19.8K | 14.6K | 14.4K |
| 28 (98be9a07) | 18.3K | 118.7K | 46.4K | 0 | 13.0K | 16.2K | 0 | 8.8K | 0 | 3.1K | 0 | 10.7K |
| 28 (0575b99b) | 18.5K | 146.7K | 58.2K | 3.0K | 13.8K | 11.0K | 8.6K | 0 | 0 | 13.0K | 0 | 10.1K |
| 28 (92ff4fd3) | 18.4K | 71.3K | 18.5K | 0 | 13.0K | 6.9K | 0 | 2.2K | 0 | 0.7K | 0 | 8.7K |
| 28 (711a3931) | 18.5K | 73.1K | 11.7K | 0 | 13.1K | 15.5K | 0 | 0 | 0 | 2.0K | 0 | 8.8K |
| 32 (0cb0c643) | 22.7K | 115.1K | 3.8K | 25.6K | 0 | 0 | 0 | 0 | 25.9K | 15.9K | 1.2K | 14.7K |

Not in the table: "other gx commands", other `gx tickets mock` commands and reminders (0.3K to 9K per session; the largest is the follow-up search in 28 (0575b99b), 8.2K).

The biggest single items:

| Session | Item | bytes | tokens |
| --- | --- | --: | --: |
| 28 (0575b99b) | Collected notes of all tickets (`notes.txt`) | 73,165 | 33.9K |
| 28 (98be9a07) | The same | 66,008 | 28.8K |
| 32 | `docs/specs/rebase-mid-implement.md`, lines 15 to 292 | 56,913 | 20.5K |
| 04b | The parent ticket 04, read back from a saved tool output | 32,288 | 14.1K |
| 28 (0575b99b) | Mock check output, read from a file | 28,001 | 13.7K |
| 28, 04b2 | Mock check output (each other run) | 26,800 to 27,200 | 12.8K to 13.1K |
| 04b | `cat` of the rebase fixture files | 27,707 | 12.1K |
| 19 | `gx-ui-check` `FIXTURE.md` and `MOCK-CHECK.md` | 29,206 | 11.2K |
| 19 | `playwright-cli snapshot` | 23,584 | 10.1K |
| 32 | `gx-verify-epic/collect-and-lone.md` | 23,978 | 9.4K |
| 04b1 | `server/merge/rebaseaction.go` | 18,774 | 9.2K |
| 07a1 | `MOCK-CHECK.md` | 17,260 | 6.4K |

Notes per session:

- **19** (verify part): `gx tickets mock check` failed with `## Verified has no unit "Mock states: b-card-failed"`. The session then read the check's source (`run.go` alone 5.4K), drove a fixture by hand and took a full page snapshot. `verify-cap-stopped` at 114,076.
- **32** (verify of a wording fix) ran no mock check. It read the whole spec, although `collect-and-lone.md` says a lone ticket reads only User Stories and Verification. `verify-cap-stopped` at 110,495.
- **28** is a `mock-review` ticket. It gets no context cap: `ralphloop/supervise/contextcap.go:NewContextCap` returns nil for a type that is not verify or implement. It reached 146,665. Its skill (`skills/gx-mock-review/SKILL.md`, "Read", step 3) asks for the `## Iteration summaries` and `## Spec deviations` of the epic's tickets, and sets no size limit.
- **28** also has two relaunches at 00:07 and 00:17 on 12-25 with no agent session (mock repair failed; fixed by `cd3b8f409`).
- **07a1** ran the check twice. The second run redirected the output to a file and searched it (221 bytes in context).

## Why the 04 chain did not settle its two screens

The screens are `b-page-rebasing` and `b-page-conflict`. Limits then: fork note and fork trigger 90K, fork guard 110,000.

**04** (15:27 to 15:28, under 2 minutes)

1. Start 33.1K, of which the skill is 42,583 bytes.
2. Code survey: server panel data, web page, fixtures (64.5K).
3. Fork guard at 113,641.
4. Forked into 04a (web UI) and 04b (fixture, e2e step, mock check). No code, no check.

**04b** (15:33 to 15:35)

1. Read its ticket, the parent ticket (14.1K), two Playwright skills and `MOCK-CHECK.md` (13.7K of skill files).
2. Read fixture and rebase server code. Found that no hook can hold a rebase, so no screen can be opened while it runs.
3. Checked its budget at about 99K. `gx tickets add` needed a `## Recovery plan`, then accepted 04b1. No code, no check. Peak 107.5K.

**04b1** (15:35 to 15:42)

1. Read the fake agent, the fixture catalog and `rebaseaction.go`, which 04b had already read.
2. Built the hold in the fixture. At about 105K it ran the e2e step: it stayed on "Running", so no rebase had started.
3. Fork guard at 110,839. It still read about 5K more (mostly test logs), ran `gx check` and committed.
4. `gx tickets add` was refused (second link with no state checked). Asked the Person at 15:41, got `reach` at 15:41.
5. Added 04b2. Peak 126.2K. No check.

**04b2** (15:42 to 15:56)

1. Applied the saved diff. The confirm dialog needed a button click, not the `y` key.
2. The e2e step found two product bugs: the panel stayed on step 1 (no `queue-changed` publish), and the second epic failed with `label taken: conflict-rebase`. It fixed both.
3. Fork guard at 110,330.
4. `gx tickets add` for a check-only child was refused. Asked at 15:51, got `reach` at 15:54.
5. `gx tickets add` was refused **again** with the same text at 15:54:45.
6. Ran `gx tickets mock check` at 126,587 tokens. The output cost 12.9K (ctx 140,074 after).
7. Verdicts: `status` pass, `actions` fail, `panel` fail with the single difference `panel part`. Added 04b3 (`--open-differences`). Peak 144.2K.

Cause of step 5 (read from the code and the ticket files):

- 04b1 used question number 1 of its own log. The child 04b2 got `answer: 1` in its `## Fork progress`.
- 04b2's question was also number 1, of 04b2's log. `forkprogress.go:answers` skips a question with `Seq <= Parent.Answer`, so the answer did not count.

**04b3** (not one of the listed sessions, read for this chain) found the stored mock with `data-mock-build-clicks="[]"`, set click lists with `gx tickets mock clicks`, and ran the check again. `panel` then failed only on text lines (9 and 4 differences for the whole states).

My reading: in 04b2 the check opened each page without the clicks that start the rebase, so it compared a screen without the panel. A `fail` still counts as a checked state, so the chain reset. I did not open the 04b2 pictures, and I cannot explain why `status` passed.

## Causes: removed, planned, open

| Cause | Where it stands on main |
| --- | --- |
| `gx-implement` skill 42,583 bytes in every implement session | **Cut** by `0e2862bd3`: 22,558 bytes now. Ticket 29, after the change, started at 26.2K instead of 33.1K. A mock ticket now also reads `mock-check.md` (4,146 bytes). |
| Stop at 110K, fork note at 90K | **Raised** by `67f54e4c5`: note at 105K, fork guard at 120K. The verify cap stays at 110K. 04b2 ran its check at 126.6K, above the new guard too. |
| Chain children estimated at 70K to 80K | `e922eb060` **refuses** a child over the 60,000 split limit (`cmd/tickets/tickets_add.go:checkChildSize`). It removes no source of context. |
| `271e575f4` | Removes **none** of these causes (it changes mock repair boxes, mocks and specs). |
| Web build log in the check output | Planned: `gx:ready-follow-ups-6/109` (from `gx:follow-ups/2568`, `gx:follow-ups-archived/2581`). |
| `reach` answer ignored on the next link | Planned: `gx:ready-follow-ups-6/124` (from `gx:follow-ups/2571`, `2582`). |
| Check fails on a split verify part | Planned: `gx:ready-follow-ups-6/51` (from `gx:follow-ups/2524`, `gx:follow-ups-archived/2579`). |
| A change to a web test file makes results stale (another check run) | Planned: `gx:ready-follow-ups-6/108`. Not measured in these sessions. |
| Review JSON read through hand-written scripts | Open: `gx:follow-ups/2575` (draft). |
| `## Mock results` rows are long (full path and two hashes per row) | Open: `gx:follow-ups/2596` (draft). In 28: 10,819 bytes, 35 rows. |
| Mock review reads all ticket notes, and has no context cap | Open. No follow-up found. |
| `MOCK-CHECK.md` (16,522 bytes) and `FIXTURE.md` (12,714 bytes) | Still the same size on main. No follow-up found. |
| Code reading and fixture plumbing for a held state | Ticket planning, not a gx output. No follow-up found. |

`gx:follow-ups/2514` (flow "2. Epic PWA"), which the map's first prompt calls open, is now cancelled as fixed (`gx:follow-ups-archived/2576`).

## What mock check prints today

Code at `271e575f4`:

- `tickets/mockrun/real.go:Real` runs `pnpm install --frozen-lockfile` and `pnpm run build`, and both write to the log writer.
- `cmd/tickets/tickets_mock_check.go:newTicketsMockCheckCmd` passes `c.ErrOrStderr()` as that writer, so an agent's Bash call gets all of it.
- `tickets/mockrun/run.go:record` prints **one line per state**: `pass`, `N difference(s)`, or `unchecked: <reason>`. The differences themselves are not printed. They go to `## Mock results` and `mock-review.json`.

So the length does not grow with the number of differences. A state with 22 differences prints `14-mock-push-again-v2.html b-page-resumed 1000: 22 difference(s)`.

Measured:

| Run | total | build log | the rest |
| --- | --: | --: | --: |
| 04b2, 2 states | 26,833 B, 303 lines | 25,969 B | 864 B (includes a `mock clicks --help`) |
| 28, 14 states | 26,918 to 28,001 B, 300 to 302 lines | 25,964 to 26,992 B | 954 to 1,196 B |
| `better-mocks2-impl-3/08a` and `/09` (12-25) | 26,237 and 26,116 B | 25,946 and 25,943 B | 291 and 173 B |

- About **12,800 to 13,700 tokens** for one successful run that reaches context in full.
- A run that exits non-zero is cut by Claude Code to about 10,200 bytes (about 5,000 tokens) in 07a1 and 19.
- To see the differences, an agent reads the rows next: `--section "Mock results"` cost 962 tokens for 6 rows (04b2) and 2,051 tokens in 07a1.

I did not run a check on a live ticket.

## Not found and limits

- The 04b2 screenshots were not opened, so "the rebase had not started" is my reading.
- The sessions of 04b3, 05 to 06 and 07a2 to 07a4 were not measured (04b3 only for its clicks).
- The category split inside mixed commands is approximate. Per-item byte sizes are exact.
- Whether 04b1 or 04b2 would finish under today's limits cannot be read from the logs.
- No gx fault was found that is not already filed, so no follow-up was filed by this research.

## Probe commands

Run from any directory. All commands are read-only.

```sh
PROBE=<scratch folder that holds the scripts below>
OUT=<empty scratch folder>
P=$HOME/.claude/projects/-Users-david-dev-gx-rebase-mid-implement-impl-2
STORE=$HOME/.local/share/gx/tickets/gx/rebase-mid-implement-impl-2

jq -c 'select(.ticket|IN("04","04b","04b1","04b2","07a1","19","28","32")) | [.time[5:19],.ticket,.type,(.agent_session//""),(.path//""),((.reason//"")|.[0:200])]' $STORE/run-log.jsonl

# table and biggest items (modes: list, sum, top)
fd -e jsonl . $P-item-04 $P-item-04b $P-item-04b1 $P-item-04b2 $P-item-07a1 $P-item-19 $P-item-28 $P-item-32 -X python3 $PROBE/trace.py top

fd -e jsonl . $P-item-04 $P-item-07a1 $P-item-28 $P-item-29 -X python3 $PROBE/baseline.py
fd -e jsonl . $P-item-04b2 $P-item-07a1 $P-item-19 $P-item-28 -X python3 $PROBE/mockcheck.py $OUT
python3 $PROBE/outputs.py 'gx tickets (add|ask)' 1200 $P-item-04b2/*.jsonl
python3 $PROBE/outputs.py 'tickets mock (clicks|check)' 2500 $P-item-04b3/*.jsonl
fd -e md . $STORE/issues -X python3 $PROBE/sections.py
```

`trace.py`:

```python
#!/usr/bin/env python3
"""Per-item context cost of a Claude Code transcript.

Usage: trace.py list|sum|top SESSION.jsonl...

One request = one assistant message id. ctx = input + cache_creation + cache_read
tokens of that request. The tokens added between request n and n+1 are
ctx(n+1) - ctx(n) - output(n). They are shared between the items that entered in
that gap (tool results, meta user texts, attachments) in proportion to bytes
(an image counts as 4000 bytes, a stand-in).
"""
import json
import re
import sys
from collections import defaultdict


def size(content):
    if isinstance(content, str):
        return len(content.encode()), 0
    total, images = 0, 0
    for block in content or []:
        if block.get("type") == "image":
            images += 1
        else:
            total += len((block.get("text") or "").encode())
    return total, images


def target(name, inp):
    for key in ("command", "file_path", "skill", "pattern", "query", "description"):
        if key in inp:
            text = str(inp[key])
            if key == "file_path" and ("offset" in inp or "limit" in inp):
                text += f" [{inp.get('offset', 1)}+{inp.get('limit', '')}]"
            return " ".join(text.split())
    return name


def category(name, tgt, is_skill_text=False):
    low = tgt.lower()
    if is_skill_text or name == "Skill":
        return "skill files"
    skill_path = r"skills/|skill\.md|gx-tracker-forking|shell-rules|local-tracker"
    if (name == "Read" and re.search(skill_path, low)) or re.search(r"(\bcat |-a\d+ )[^;|&]*(skills/|gx-tracker-forking)", low):
        return "skill files"
    if re.search(r"^cd [^ ;]*-item-\w+; rg|^sed -n \S+ (server|webui|testutil)/", low):
        return "code search and reads"
    if re.search(r"cat ticket\.md; ls mock-pictures", low):
        return "ticket text"
    if re.search(r"sum\.py|groups\.(py|jq)|diff\.jq", low):
        return "review JSON"
    if re.search(r"tickets mock check (?!--help)\S|/tasks/\w+\.output|scratchpad/check\.log", low):
        return "mock check output"
    if re.search(r"notes\.txt|/launch/\d+-note|\.claude/projects/|^cd [^ ;]*tickets/gx/[^ ;]*/issues", low):
        return "ticket text"
    if "mock-review.json" in low:
        return "review JSON"
    if re.search(r"docs/specs|docs/adr|glossary|\.ai/|claude\.md|agents\.md", low):
        return "spec and repo docs"
    if re.search(r"(?<!\*)\.html|mockups|/mocks?/", low):
        return "mock HTML reads"
    if re.search(r"\.(png|jpe?g|webp)\b", low):
        return "screenshots"
    if re.search(r"gx tickets (show|list|frontier|epics)|/tickets/gx/[^ ]*\.md", low):
        return "ticket text"
    if "tickets mock" in low:
        return "other gx mock commands"
    if "playwright-cli" in low:
        return "browser driving"
    if re.search(r"\bgx check\b|\bgx brief\b|\bpnpm |\bgo test\b|\bgo vet\b|\bplaywright test\b", low):
        return "test and check output"
    if re.search(r"gx tickets|gx ", low):
        return "other gx commands"
    return "code search and reads"


def parse(path):
    requests, gaps, uses = [], [[]], {}
    seen = {}
    for line in open(path):
        d = json.loads(line)
        kind = d.get("type")
        if d.get("isSidechain"):
            continue
        msg = d.get("message") or {}
        if kind == "assistant":
            usage = msg.get("usage") or {}
            mid = msg.get("id")
            if mid not in seen and usage.get("input_tokens") is not None:
                ctx = usage["input_tokens"] + usage.get("cache_creation_input_tokens", 0) + usage.get("cache_read_input_tokens", 0)
                if ctx:
                    seen[mid] = len(requests)
                    requests.append({"ctx": ctx, "out": 0, "time": d.get("timestamp", "")})
                    gaps.append([])
            if mid in seen:
                r = requests[seen[mid]]
                r["out"] = max(r["out"], usage.get("output_tokens", 0))
            for block in msg.get("content") or []:
                if block.get("type") == "tool_use":
                    uses[block["id"]] = (block["name"], target(block["name"], block.get("input") or {}))
        elif kind == "user":
            content = msg.get("content")
            if isinstance(content, list) and any(b.get("type") == "tool_result" for b in content):
                for block in content:
                    if block.get("type") == "tool_result":
                        name, tgt = uses.get(block["tool_use_id"], ("?", "?"))
                        n, images = size(block.get("content"))
                        cat = "screenshots" if images else category(name, tgt)
                        gaps[-1].append({"name": name, "target": tgt, "bytes": n, "images": images, "cat": cat})
                    elif block.get("type") == "text":
                        n = len(block["text"].encode())
                        gaps[-1].append({"name": "user-text", "target": block["text"][:80], "bytes": n, "images": 0, "cat": "prompts and reminders"})
            else:
                n, images = size(content)
                text = content if isinstance(content, str) else " ".join(b.get("text", "") for b in content or [])
                skill = text.startswith("Base directory for this skill")
                name = "skill-text" if skill else "user-text"
                cat = "skill files" if skill else "prompts and reminders"
                gaps[-1].append({"name": name, "target": " ".join(text.split())[:110], "bytes": n, "images": images, "cat": cat})
        elif kind == "attachment":
            att = d.get("attachment") or {}
            if att.get("type") == "prompt_snapshot":
                continue
            n = len(json.dumps(att).encode())
            cat = "spec and repo docs" if att.get("type") == "nested_memory" else "prompts and reminders"
            gaps[-1].append({"name": "attachment", "target": f"{att.get('type')} {att.get('path', '')}", "bytes": n, "images": 0, "cat": cat})
    return requests, gaps


def rows(requests, gaps):
    for i in range(len(requests) - 1):
        added = requests[i + 1]["ctx"] - requests[i]["ctx"] - requests[i]["out"]
        items = gaps[i + 1]
        weight = [it["bytes"] + 4000 * it["images"] for it in items]
        total = sum(weight)
        for it, w in zip(items, weight):
            yield i, dict(it, tokens=round(added * w / total) if total else 0)


def main():
    mode = sys.argv[1]
    for path in sys.argv[2:]:
        requests, gaps = parse(path)
        peak = max(r["ctx"] for r in requests)
        print(f"== {path.split('/')[-2].split('item-')[-1]} {path.split('/')[-1][:8]}: requests={len(requests)} first_ctx={requests[0]['ctx']} last_ctx={requests[-1]['ctx']} peak_ctx={peak} output_sum={sum(r['out'] for r in requests)} {requests[0]['time'][11:19]}..{requests[-1]['time'][11:19]}Z")
        if mode == "list":
            last = -1
            for i, it in rows(requests, gaps):
                if i != last:
                    print(f"  r{i} ctx={requests[i]['ctx']} out={requests[i]['out']} {requests[i]['time'][11:19]}")
                    last = i
                print(f"     {it['tokens']:>6}t {it['bytes']:>6}B{' img' if it['images'] else ''} {it['name']}: {it['target'][:170]}")
        else:
            tok, byt, cnt = defaultdict(int), defaultdict(int), defaultdict(int)
            allrows = [it for _, it in rows(requests, gaps)]
            for it in allrows:
                tok[it["cat"]] += it["tokens"]
                byt[it["cat"]] += it["bytes"]
                cnt[it["cat"]] += 1
            for cat in sorted(tok, key=tok.get, reverse=True):
                print(f"  {cat:<26} {tok[cat]:>7} t {byt[cat]:>8} B {cnt[cat]:>3} items")
            print(f"  {'own output (all requests)':<26} {sum(r['out'] for r in requests[:-1]):>7} t")
            if mode == "top":
                for it in sorted(allrows, key=lambda x: x["tokens"], reverse=True)[:10]:
                    print(f"    top {it['tokens']:>6}t {it['bytes']:>6}B [{it['cat']}] {it['name']}: {it['target'][:120]}")


if __name__ == "__main__":
    main()
```

`baseline.py`:

```python
#!/usr/bin/env python3
"""Bytes of what entered each session before its first request.

Usage: baseline.py SESSION.jsonl...
"""
import runpy
import sys
from pathlib import Path

trace = runpy.run_path(str(Path(__file__).with_name("trace.py")))
for path in sys.argv[1:]:
    requests, gaps = trace["parse"](path)
    print(path.split("item-")[-1][:12], "first_ctx", requests[0]["ctx"])
    for item in gaps[0]:
        print(f"   {item['bytes']:>6}B {item['name']}: {item['target'][:100]}")
```

`outputs.py`:

```python
#!/usr/bin/env python3
"""Show tool results whose command matches a pattern, with sizes.

Usage: outputs.py PATTERN MAXCHARS SESSION.jsonl...   (MAXCHARS 0 = sizes only)
"""
import json
import re
import sys

pattern, limit = re.compile(sys.argv[1]), int(sys.argv[2])
for path in sys.argv[3:]:
    uses = {}
    for line in open(path):
        d = json.loads(line)
        content = (d.get("message") or {}).get("content")
        if not isinstance(content, list):
            continue
        for block in content:
            if block.get("type") == "tool_use":
                inp = block.get("input") or {}
                uses[block["id"]] = str(inp.get("command") or inp.get("file_path") or "")
            elif block.get("type") == "tool_result":
                cmd = uses.get(block["tool_use_id"], "")
                if not pattern.search(cmd):
                    continue
                c = block.get("content")
                text = c if isinstance(c, str) else "".join(b.get("text", "") for b in c)
                print(f"== {path.split('item-')[-1][:12]} {d.get('timestamp', '')[11:19]} bytes={len(text.encode())} lines={text.count(chr(10)) + 1} cmd={' '.join(cmd.split())[:100]}")
                if limit:
                    print(text[:limit])
```

`mockcheck.py`:

```python
#!/usr/bin/env python3
"""Split every `gx tickets mock check` output in the transcripts into parts.

Usage: mockcheck.py OUTDIR SESSION.jsonl...

Writes each raw output to OUTDIR and prints bytes and lines of: the pnpm/vite
build log (first line up to vite's last "built in" line plus its warnings), and
everything else.
"""
import json
import pathlib
import re
import sys

out = pathlib.Path(sys.argv[1])
out.mkdir(parents=True, exist_ok=True)
for path in sys.argv[2:]:
    uses = {}
    n = 0
    for line in open(path):
        d = json.loads(line)
        content = (d.get("message") or {}).get("content")
        if not isinstance(content, list):
            continue
        for block in content:
            if block.get("type") == "tool_use":
                inp = block.get("input") or {}
                uses[block["id"]] = str(inp.get("command") or inp.get("file_path") or "")
            elif block.get("type") == "tool_result":
                c = block.get("content")
                text = c if isinstance(c, str) else "".join(b.get("text", "") for b in c)
                if "vite v" not in text or "building client environment" not in text:
                    continue
                name = f"{path.split('item-')[-1].split('/')[0]}-{path.split('/')[-1][:8]}-{n}.txt"
                n += 1
                (out / name).write_text(text)
                lines = text.split("\n")
                start = next(i for i, s in enumerate(lines) if "Lockfile" in s or "vite v" in s)
                ends = [i for i, s in enumerate(lines) if re.search(r"built in \d|chunkSizeWarningLimit", s)]
                end = ends[-1] + 1 if ends else start
                build = "\n".join(lines[start:end])
                print(f"{name}: total {len(text.encode())}B {len(lines)} lines; build log {len(build.encode())}B {end - start} lines; rest {len(text.encode()) - len(build.encode())}B {len(lines) - (end - start)} lines; cmd={' '.join(uses.get(block['tool_use_id'], '').split())[:90]}")
```

`sections.py`:

```python
#!/usr/bin/env python3
"""Bytes of the "## Mock results" section of ticket files, and its longest fail row.

Usage: sections.py TICKET.md...
"""
import re
import sys

for path in sys.argv[1:]:
    text = open(path).read()
    m = re.search(r"^## Mock results\n(.*?)(?=^## |\Z)", text, re.S | re.M)
    if not m:
        continue
    rows = [r for r in m.group(1).splitlines() if r.startswith("- ")]
    fails = [r for r in rows if " | fail | " in r]
    longest = max(fails, key=len, default="")
    print(f"{path.split('/')[-1][:40]:<40} section={len(m.group(1).encode())}B rows={len(rows)} fail_rows={len(fails)} longest_fail_row={len(longest)}B items_in_it={longest.split(' | ')[-1].count(';') + 1 if longest else 0} file={len(text.encode())}B")
```
