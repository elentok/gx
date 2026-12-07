# Why "interactive" sessions got longer: cause from the transcripts

Map ticket `gx:usage-cost-watch-review-merge-cost/03` (Interactive growth cause). All figures come from Claude Code transcripts under `~/.claude/projects/`, main sessions and subagents. Assistant messages are counted once per (message id, request id) and priced with the table in `ralphloop/metrics/pricing.go`, read at `f2730725c`. No session was replayed. Dates are 2026, UTC. A "turn" is one assistant response. Side A is Nov 14 to 21, side M is Nov 22 to 27 and side B is Nov 28 to Dec 7.

## Summary

- The $2.25 and $3.18 figures did not count interactive sessions. They counted every session whose first command is `/clear`. In the three quoted weeks, 313 of those 336 sessions are `/clear` then `/gx-design`, which is what the Design page's Continue action types.
- Interactive sessions in the ticket's sense did not grow. Mean cost was $0.95 on side A and $0.97 on side B. Mean turns fell from 38 to 33.
- What did grow is the Design step: $1.92 to $2.77 per `/clear` Design session. The parts are prototype (mock) tickets that drive a browser, more research tickets, bigger Designs, and ticket writers that read more.
- Every Sonnet 5.5 agent started to send more tool calls per turn on Nov 26, between about 09:00 and 14:00 UTC. The Claude Code version, request parameters, system prompt and tool list were the same on both sides. Tool result text per session rose 1.6 to 3 times in most flows. This is the best candidate for the unknown trigger of the `gx-evolve` cause. The server-side origin is inferred.
- A2 does not apply to interactive sessions, because they show no growth. For Design steps it holds in part.

## Which sessions the quoted figures counted

The source chat of the Initiative (conversation `1a6dc245`) built the figures with this rule. A session's group is the first slash command in its first non-meta user message. The group `clear` was then renamed "interactive". Weeks start at the weekly limit reset, Saturday 12:00 UTC. Subagent turns count in the parent session. `probe.py CACHE figures` reproduces all four rows exactly.

| Week from | `/clear`-first sessions | Mean cost | Mean turns | Of them `/gx-design` |
|---|---|---|---|---|
| Nov 14 | 136 | $2.27 | 71 | 123 |
| Nov 21 | 167 | $2.22 | 59 | 157 |
| Nov 28 | 134 | $3.00 | 63 | 127 |
| Dec 5, to Dec 6 19:13 | 33 | $3.18 | 96 | 33 |

- "$2.25 and 65 turns" is the mean of the first two weekly means.
- "$3.18 and 96 turns" is the last row only, which covers 31 hours. The week of Nov 28 had $3.00 and 63 turns, so its turns had not grown.
- Four sessions hold 54 percent of the cost of the last row. Five create-tickets sessions (mean $11.37) hold 54 percent too, against 40 percent for create-tickets before.
- The other `/clear` sessions are Triage runs (9, the flow is now deleted), `/gx-bump` and a few typed prompts.
- The Initiative's separate `gx-design` row ($1.9 to $2.2) holds only the Design sessions that gx launched fresh. So one flow is split over two rows.

`server/sessions/chat/actionable.go` (`ContinueAction`) returns `/clear` followed by the flow's skill command. A rule that reads the first command of a session therefore files every continued Design step under `clear`.

## How I told the sessions apart

A session is interactive here when all of these hold. Its `entrypoint` is `cli`. Its first prompt after built-in commands (`/clear`, `/model` and the like) is not a gx flow command and not a Judge prompt. Its working folder is under the home folder and is not a queue worktree (`-item-NN`). This drops headless runs, Judges and probe runs in temporary folders. `/gx-investigate` is counted apart, because gx also launches it. `/gx-bump`, `/gx-grilling` and skills run by hand later in a session stay in.

## Interactive sessions

| | A | M | B |
|---|---|---|---|
| Sessions | 60 | 58 | 49 |
| Cost per session, mean and median | $0.95, $0.39 | $0.91, $0.42 | $0.97, $0.55 |
| Turns, mean and median | 38, 18 | 31, 18 | 33, 20 |
| Typed prompts, mean | 5.4 | 4.1 | 3.8 |
| Main: turns, tool calls, `rg`/`grep`, cost | 32.5, 29.2, 17.1, $0.79 | 24.3, 24.5, 11.6, $0.70 | 24.4, 27.1, 11.8, $0.75 |
| Subagents: turns, tool calls, `rg`/`grep`, cost | 5.8, 7.1, 2.6, $0.16 | 6.8, 11.2, 6.2, $0.21 | 9.0, 11.6, 5.8, $0.22 |

There is no step day. The median by day moves between $0.10 and $1.19 on both sides, with 2 to 14 sessions a day. `/gx-investigate` sessions cost $0.59 on side A and $0.58 on side B.

### What they were for

The kind comes from what the session did, not from its text. The first match wins.

| Kind | A | M | B |
|---|---|---|---|
| Ran a gx skill | 13, $1.42, 61 turns | 17, $1.41, 48 | 25, $1.37, 49 |
| Changed code or git | 37, $0.92, 37 | 23, $0.84, 29 | 11, $0.72, 23 |
| Debugged from logs | 1, $0.62, 15 | 7, $1.01, 33 | 4, $0.82, 25 |
| Planned, wrote docs or tickets | 1, $2.09, 65 | none | none |
| Question or chat | 8, $0.23, 7 | 11, $0.21, 8 | 9, $0.23, 6 |

Each cell is the count, the mean cost and the mean turns. The mix moved toward skill runs. No kind got longer.

### Startup context

- First request, median, gx checkouts: 41.7K tokens on side A, 41.2K on M, 30.0K on B. It fell on Nov 30. It cannot explain growth, and I did not trace what shrank it.
- The skill list attachment went from 24.2K to 26.6K characters. The agent list (4.8K to 4.9K) did not change.
- `.ai/index.md` was 42.6K bytes at `14e940e60`, 45.2K at `48180e16a` and 19.2K at `f2730725c`. `CLAUDE.md` is 17 bytes. Claude Code does not attach the index at start.
- The instruction attachment (CLAUDE.md files and memory) was 4.1K characters in Design sessions on both sides.

### Searches outside the task

An interactive session has no fixed inputs, so "outside what the task needs" has no clear edge here. I counted reads of `run-log`, `raw.log` and Claude transcripts. They appear in 4 of 60 sessions on side A, 12 of 58 on M and 20 of 49 on B. The rise goes with the move toward skill runs and cost questions, and cost per session stayed flat.

### Claude Code version and model

Side A ran 2.1.319 to 2.1.330 and side B 2.1.332 to 2.1.334. The main model was `claude-sonnet-5-5` for nearly all turns on both sides.

## Design steps, which the figures counted

| | `/clear` Design, A | `/clear` Design, B | Fresh Design, A | Fresh Design, B |
|---|---|---|---|---|
| Sessions | 149 | 179 | 42 | 54 |
| Cost, mean and median | $1.92, $0.86 | $2.79, $1.48 | $1.74, $0.99 | $2.02, $1.55 |
| Turns, mean | 56 | 65 | 41 | 51 |
| Main: turns, tool calls, `rg`/`grep`, cost | 21.5, 22.1, 6.6, $0.69 | 24.5, 36.7, 8.2, $0.96 | 21.3, 23.4, 6.1, $1.19 | 25.4, 37.6, 8.8, $1.34 |
| Subagents: turns, tool calls, `rg`/`grep`, cost | 34.6, 41.2, 22.8, $1.23 | 40.3, 87.0, 35.1, $1.83 | 19.7, 24.1, 11.4, $0.55 | 25.8, 36.6, 13.5, $0.68 |

The median of the `/clear` sessions steps up on Nov 28 ($1.91, against $0.43 to $1.55 a day before) and falls back to $0.85 to $2.05 in December.

Main sessions stayed on Sonnet 5.5 for `/clear` steps and on the Opus and Sonnet mix for fresh ones. A run reports one step per `gx agent step` call. Steps per session fell from 1.54 to 1.39, so longer chains are not the cause.

### Cost per unit of Design work

For each Design whose tickets were planned in the window, I summed every Design session and divided by the number of base tickets in its `-impl` epic in the ticket store.

| | A | M | Nov 28 to Dec 1 | Dec 2 to 7 |
|---|---|---|---|---|
| Designs | 15 | 17 | 5 | 9 |
| Planned tickets, median | 35 | 26 | 46 | 33 |
| Whole Design cost, median | $15.9 | $19.1 | $39.9 | $25.0 |
| Cost per planned ticket | $0.53 | $0.73 | $0.81 | $0.91 |
| of which resolve-tickets sessions | $0.18 | $0.20 | $0.35 | $0.36 |
| of which create-tickets sessions | $0.22 | $0.30 | $0.25 | $0.34 |
| Map tickets per Design | 8.1 | 8.0 | 11.4 | 9.6 |

Designs got bigger on Nov 28 to Dec 1, and the cost per planned ticket rose too.

### Resolve-tickets: prototype and research tickets

Mean cost of a session by the type of the map ticket it worked on.

| Type | A | M | Nov 28 to Dec 1 | Dec 2 to 7 |
|---|---|---|---|---|
| grilling | $1.23 (46) | $1.13 (50) | $0.96 (30) | $0.95 (28) |
| research | $3.16 (9) | $1.52 (9) | $3.38 (12) | $2.99 (13) |
| prototype | $0.87 (13) | $1.31 (19) | $2.54 (27) | $1.58 (11) |
| Browser or fixture calls per prototype session | 2.4 | 7.0 | 15.3 | 15.9 |

Mean cost of a resolve-tickets session went from $1.22 on side A to $1.84 on side B. Prototype sessions add $0.53 of that, because there are more of them and each costs more. Research adds $0.31, from more sessions at about the same cost. Grilling and other sessions cost less.

`skills/gx-prototype/MOCK.md` arrived with `9a7eeb296` (Nov 24). It says to try the in-app route first, run the real app, and compare computed styles with the real page. `1cce3196e` (Nov 27) added `gxfixture open`, and `69cc2f865` (Nov 28) required a render check for stored mocks. The browser calls rose with these.

### Create-tickets: writers read more

The subagents of create-tickets sessions, nearly all ticket writers, cost $0.17 per planned ticket on side A, $0.24 on M, $0.21 on Nov 28 to Dec 1 and $0.28 from Dec 2. Their tool calls per planned ticket were 5.9, 10.2, 10.4 and 18.4.

Commits in the window that add writer work: `c215223ac` (Nov 22, check the premises), `03c09dcc6` (Nov 28, run reused test setups), `1c55f0c81` (Dec 2, claim lists), `33700e61f` (Dec 2, writers in waves). I did not isolate the share of each one.

Design main sessions are rarely compacted. Turns over 130K tokens held 9 percent of main cost on side A, 18 percent on M, 25 percent on Nov 28 to Dec 1 and 21 percent from Dec 2.

## A step in every Sonnet agent on Nov 26

Share of Sonnet 5.5 turns with more than one tool call, all agents of all flows.

| When | Calls per turn | Turns with more than one call |
|---|---|---|
| Nov 14 to 25, by day | 1.15 to 1.44 | 16 to 24% |
| Nov 26 07:00 to 08:59 | 1.30 | 17 to 20% |
| Nov 26 09:00 to 11:59 | 1.57 to 1.72 | 31 to 44% |
| Nov 26 14:00 on | about 2.1 | about 50% |
| Nov 26 to Dec 7, by day | 1.55 to 2.23 | 33 to 51% |

- Claude Code 2.1.332 ran 1.37 calls per turn on Nov 25 (46 sessions) and 1.99 on Nov 26. The version is not the trigger.
- In `gx-implement` sessions of Nov 25 12:00 to Nov 26 23:59, the request parameters (model, betas, effort `medium`, thinking) are identical. The system prompt and tool list are identical from Nov 25 18:00, after removing paths, hashes and numbers. The first request stays at 46K tokens.
- Opus 5.5 did not change: 1.09 calls per turn before, 1.14 after.
- Inference: the change is on the model side, under the same model id. The transcripts cannot prove it.
- The exact hour rests on a count over mixed flows. No `gx-implement` turn ran on Nov 26 before 09:00 to compare within one flow.

Per session, Nov 19 to Nov 26 09:00 against Nov 26 09:00 to Dec 2:

| Flow | Calls per turn | Tool result text | Turns | Cost |
|---|---|---|---|---|
| gx-implement | 1.51, 2.21 | 56K, 92K | 30, 22 | $0.63, $0.66 |
| gx-verify-epic | 1.16, 2.02 | 55K, 112K | 29, 23 | $0.53, $0.67 |
| gx-design | 1.18, 1.71 | 233K, 437K | 47, 53 | $1.80, $2.55 |
| gx-investigate | 1.09, 1.41 | 48K, 143K | 17, 25 | $0.40, $0.98 |
| interactive | 0.95, 1.33 | 70K, 177K | 33, 28 | $0.86, $1.00 |
| gx-evolve | 1.44, 1.51 | 257K, 840K | 34, 91 | $1.27, $3.52 |

Result text is in characters. Where the work is fixed (implement, verify), the agents batch calls, use fewer turns and read about twice as much, and cost rises a little. Where the work is open (Design, investigate, evolve), they read more and run longer. Epic size and skill changes also differ between these windows, so the cost column is not a measure of this step alone.

## Comparison with the gx-evolve cause

- Interactive sessions: they show more calls and more text per session since Nov 26, but no growth in turns, and little growth in cost.
- Design steps: they show the same Nov 26 step. They also have causes of their own (mock work, writers, bigger Designs).
- The `gx-evolve` research found no skill, model id or version change on Nov 26, and did not find the trigger. The step above starts hours before the first expensive evolve run (Nov 26 14:09) and fits it. This link is inferred.

## Verdict on A2 and candidate fixes

- Interactive sessions: A2 does not apply. There is no growth to fix.
- Design steps: A2 holds in part. gx's mock rules and writer rules are gx's to change. Bigger Designs, more research tickets and the model's batching are not faults in a gx prompt, although gx can limit what the batching reads.

Candidate fixes, none picked:

1. Put the flow rule in one place in gx that skips built-in commands such as `/clear` and `/new` and reads the first skill command. Restate the Initiative's `interactive` and `gx-design` baselines with it.
2. Give mock work one gx command that saves the in-app variant and compares computed styles, so the agent does not drive the browser call by call.
3. Narrow `MOCK.md`: compare only the parts the mock changes, or run the compare in a lean subagent.
4. Have `gx tickets draft` give each writer the spec sections and code facts it checks today by search.
5. Keep the Design main context smaller: end a chain earlier, or compact at a limit.
6. Name the inputs and bound the reads in the skills of open-ended roles, as the `gx-evolve` fix did for its readers.
7. Show tool result text per session in the cost monitoring, so a model-side change shows up with no gx commit.
8. Try a lower effort for the roles that read the most. Not measured.

## Limits

- The interactive set rests on a rule, not on a field that says who typed. A prompt that a script typed into a terminal looks the same as a person's.
- Kinds come from tool calls. A skill run that also changed code counts as a skill run.
- Planned tickets are the files with a plain number in the `-impl` epic, so verify and review tickets count too. Recent Designs have small samples.
- Browser calls are a pattern match on `playwright-cli` and `gxfixture`.
- The writer and mock commits are matched by date. No run without them was made.
- Installed skill text can lag a commit by hours or a day.
- Claude Code seems to delete transcripts after about 30 days. Two builds on Dec 7 found 7,418 and then 7,367 sessions since Nov 7. A later rerun will lose the oldest days.
- Sessions of Dec 7 were still growing while I measured, this research run's own Design session among them. Side B figures move by a few cents between runs.

## Probe commands

The scripts read local files only. They call no model and no `gx` command. Save the two code blocks below as `lib.py` and `probe.py` in `$SCRATCH`.

```sh
SCRATCH=/path/to/your/scratchpad
cd "$SCRATCH"
python3 -I probe.py all.pickle build        # every main session since Nov 7 with its subagents
python3 -I probe.py all.pickle figures      # reproduces the quoted figures
python3 -I probe.py all.pickle table        # per set and side, then by day
python3 -I probe.py all.pickle interactive  # kinds, log reads, startup context, versions, models
python3 -I probe.py all.pickle design       # per ticket, by map ticket type, writers, large contexts
python3 -I probe.py all.pickle step         # the Nov 26 step and the request params
git log --since=2026-11-20 --format='%h %ad %s' --date=format:'%m-%d %H:%M' -- skills/gx-design skills/gx-prototype skills/gx-to-tickets
git ls-tree -l 14e940e60 .ai/index.md
git ls-tree -l 48180e16a .ai/index.md
```

The source chat's scripts are in its transcript: search its Bash calls for `command-name`.

### lib.py

```python
"""Pricing (copy of ralphloop/metrics/pricing.go), transcript loading and session sets."""
import json, os, re, glob, collections, datetime as D

ROOT = os.environ.get("PROJ", os.path.expanduser("~/.claude/projects"))
STORE = os.path.expanduser("~/.local/share/gx/tickets/gx")
PRICES = {
    ("fable", "5-2"): (8, 10, 16, .20, 40), ("fable", "5-1"): (10, 12.5, 20, .25, 50), ("fable", "5"): (10, 12.5, 20, 1, 50),
    ("mythos", "5-2"): (8, 10, 16, .20, 40), ("mythos", "5-1"): (10, 12.5, 20, .25, 50), ("mythos", "5"): (10, 12.5, 20, 1, 50),
    ("opus", "5-5"): (4, 5, 8, .20, 20), ("opus", "5"): (5, 6.25, 10, .5, 25), ("opus", "4-8"): (5, 6.25, 10, .5, 25),
    ("opus", "4-7"): (5, 6.25, 10, .5, 25), ("opus", "4-6"): (5, 6.25, 10, .5, 25), ("opus", "4-5"): (5, 6.25, 10, .5, 25),
    ("opus", "4-1"): (15, 18.75, 30, 1.5, 75), ("opus", "4"): (15, 18.75, 30, 1.5, 75),
    ("sonnet", "5-5"): (2, 2.5, 4, .10, 10), ("sonnet", "5"): (2, 2.5, 4, .20, 10), ("sonnet", "4-6"): (3, 3.75, 6, .3, 15),
    ("sonnet", "4-5"): (3, 3.75, 6, .3, 15), ("sonnet", "4"): (3, 3.75, 6, .3, 15),
    ("haiku", "5-5"): (.10, .125, .20, .01, .5), ("haiku", "4-5"): (1, 1.25, 2, .10, 5),
}
HAIKU_LONG = (.5, .625, 1, .05, 2.5)
BUILTIN = ("clear", "model", "effort", "fast", "usage", "config", "mcp", "login", "context", "copy", "exit", "rename", "color", "status",
           "cost", "plugin", "agents", "memory", "resume", "permissions", "hooks", "skills", "theme", "terminal-setup", "stats", "voice")
FLOWS = ("gx-implement", "gx-verify-epic", "gx-design", "gx-evolve", "gx-code-review", "gx-merge", "gx-resolving-merge-conflicts",
         "gx-triage-follow-ups", "gx-one-off", "gx-initiative", "gx-start-design", "gx-investigate", "newsletter", "probe", "coloring-page")
SIDES = (("A", "2026-11-14", "2026-11-22"), ("M", "2026-11-22", "2026-11-28"), ("B", "2026-11-28", "2026-12-08"))
GROUPS = SIDES[:2] + (("B1", "2026-11-28", "2026-12-02"), ("B2", "2026-12-02", "2026-12-08"))


def turn_cost(model, u):
    m = re.search(r"(fable|mythos|opus|sonnet|haiku)((?:-\d+)*)", (model or "").lower())
    tier, ver = ("sonnet", "") if not m else (m.group(1), "-".join(p for p in m.group(2).split("-") if p and len(p) < 8))
    if (tier, ver) not in PRICES:
        ver = next(v for t, v in PRICES if t == tier)
    p = PRICES[(tier, ver)]
    inp, cr = u.get("input_tokens") or 0, u.get("cache_read_input_tokens") or 0
    cc, out = u.get("cache_creation_input_tokens") or 0, u.get("output_tokens") or 0
    c1 = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens") or 0
    if tier == "haiku" and ver == "5-5" and inp + cr + cc > 100000:
        p = HAIKU_LONG
    return (inp * p[0] + (cc - c1) * p[1] + c1 * p[2] + cr * p[3] + out * p[4]) / 1e6


def text_of(c):
    if isinstance(c, str):
        return c
    if isinstance(c, list):
        return "\n".join(x.get("text", "") for x in c if isinstance(x, dict) and x.get("type") == "text")
    return ""


def when(ts):
    return D.datetime.fromisoformat(ts.replace("Z", "+00:00"))


def load(path, seen):
    turns = collections.OrderedDict()
    tools, results, prompts, attach = [], {}, [], []
    versions = collections.Counter()
    first = cwd = entry = None
    compact = 0
    with open(path, errors="replace") as f:
        for line in f:
            try:
                d = json.loads(line)
            except Exception:
                continue
            typ = d.get("type")
            if d.get("version"):
                versions[d["version"]] += 1
            first = first or d.get("timestamp")
            cwd = cwd or d.get("cwd")
            entry = entry or d.get("entrypoint")
            compact += bool(d.get("isCompactSummary"))
            if typ == "attachment" and not turns:
                a = d.get("attachment") or {}
                body = d.get("rendered") or a
                attach.append((a.get("type"), len(body if isinstance(body, str) else json.dumps(body))))
            m = d.get("message") or {}
            c = m.get("content")
            if typ == "user":
                is_result = False
                for x in c if isinstance(c, list) else []:
                    if isinstance(x, dict) and x.get("type") == "tool_result":
                        is_result = True
                        results[x.get("tool_use_id")] = x.get("content") if isinstance(x.get("content"), str) else text_of(x.get("content"))
                t = text_of(c)
                if t and not is_result:
                    prompts.append({"t": t[:4000], "meta": bool(d.get("isMeta")), "compact": bool(d.get("isCompactSummary")),
                                    "origin": (d.get("origin") or {}).get("kind")})
            if typ != "assistant":
                continue
            key = (m.get("id"), d.get("requestId"))
            if key in seen and key not in turns:
                continue
            seen.add(key)
            e = turns.setdefault(key, {"usage": None, "model": None, "ts": d.get("timestamp"), "ntools": 0})
            u = m.get("usage")
            if u and not str(m.get("model", "")).startswith("<"):
                if not e["usage"] or (u.get("output_tokens") or 0) >= (e["usage"].get("output_tokens") or 0):
                    e["usage"], e["model"] = u, m.get("model")
            for x in c if isinstance(c, list) else []:
                if x.get("type") == "tool_use":
                    tools.append({"id": x.get("id"), "name": x["name"], "input": x.get("input") or {}})
                    e["ntools"] += 1
    tl = []
    for e in turns.values():
        u = e["usage"]
        if u:
            tl.append({"cost": turn_cost(e["model"], u), "ts": e["ts"], "model": e["model"], "ntools": e["ntools"],
                       "ctx": (u.get("input_tokens") or 0) + (u.get("cache_read_input_tokens") or 0) + (u.get("cache_creation_input_tokens") or 0)})
    for t in tools:
        t["rchars"] = len(results.get(t["id"]) or "")
    return {"path": path, "first": first, "turns": tl, "cost": sum(t["cost"] for t in tl), "tools": tools, "prompts": prompts,
            "attach": attach, "versions": versions, "cwd": cwd or "", "entry": entry, "compact": compact}


def build():
    since = D.datetime(2026, 11, 7, tzinfo=D.timezone.utc).timestamp()
    heads = [load(p, set()) for p in glob.glob(ROOT + "/*/*.jsonl") if os.path.getmtime(p) >= since]
    seen, runs = set(), []
    for h in sorted((x for x in heads if x["first"]), key=lambda x: x["first"]):
        main = load(h["path"], seen)
        subs = []
        for sp in sorted(glob.glob(h["path"][:-6] + "/subagents/**/*.jsonl", recursive=True)):
            s = load(sp, seen)
            meta = sp[:-6] + ".meta.json"
            s["meta"] = json.load(open(meta)) if os.path.exists(meta) else {}
            subs.append(s)
        if main["turns"] or any(s["turns"] for s in subs):
            runs.append({"start": main["first"], "path": h["path"], "main": main, "subs": subs})
    return runs


def command_of(t):
    m = re.search(r"<command-name>/?([\w:.-]+)</command-name>", t)
    return m.group(1) if m else None


def is_noise(p):
    t = p["t"].lstrip()
    return (p["meta"] or p["compact"] or p["origin"] in ("task-notification", "auto-continuation")
            or t.startswith(("<local-command", "<bash-", "[Request interrupted", "<system-reminder>", "<task-notification", "Caveat:")))


def real_prompts(r):
    return [p for p in r["main"]["prompts"] if not is_noise(p) and command_of(p["t"]) not in BUILTIN]


def first_cmd_raw(r):
    return next((command_of(p["t"]) for p in r["main"]["prompts"] if not p["meta"]), None)


def flow(r):
    if r["main"]["entry"] == "sdk-cli":
        return "headless"
    real = real_prompts(r)
    if not real:
        return "no-prompt"
    c = command_of(real[0]["t"])
    if c in FLOWS:
        return c
    if not c and re.search(r"^\s*You are a gx [Jj]udge|^\s*You (judge|review) |# Judge rules|<pasted_content[^>]*>\s*Read the frozen", real[0]["t"][:400]):
        return "judge"
    return "candidate"


def which(r):
    f, cwd = flow(r), r["main"]["cwd"]
    if f == "candidate":
        return "interactive" if cwd.startswith(os.path.expanduser("~")) and not re.search(r"-item-\d+", cwd) else None
    if f == "gx-design":
        return "design-cont" if first_cmd_raw(r) == "clear" else "design-first"
    return "investigate" if f == "gx-investigate" else None


def agents(r):
    return [r["main"]] + r["subs"]


def tool_text(t):
    i = t["input"]
    return i.get("command") or i.get("file_path") or " ".join(str(i.get(k, "")) for k in ("pattern", "path", "glob")).strip()


def is_search(t):
    if t["name"] in ("Grep", "Glob"):
        return True
    return t["name"] == "Bash" and re.search(r"(^|[|;&(]\s*|\bxargs\s+)(rg|grep|egrep|fd|find|git grep)\b", t["input"].get("command", ""), re.M) is not None


def steps(r):
    return [m for t in r["main"]["tools"] for m in re.findall(r"gx agent step\s+([a-z-]+)", t["input"].get("command", "") or "")]
```

### probe.py

```python
"""probe.py CACHE build|figures|table|interactive|design|step"""
import sys, os, re, glob, json, pickle, hashlib, collections as C, statistics as S, datetime as D
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib
from lib import agents, which, flow, steps

cache, section = sys.argv[1], sys.argv[2]
if section == "build":
    runs = lib.build()
    pickle.dump(runs, open(cache, "wb"))
    print(len(runs), "sessions", sum(len(r["subs"]) for r in runs), "subagents")
    sys.exit()
runs = pickle.load(open(cache, "rb"))
mean = lambda L: S.mean(L) if L else 0
cost = lambda r: sum(a["cost"] for a in agents(r))
nturns = lambda r: sum(len(a["turns"]) for a in agents(r))
inside = lambda r, lo, hi: lo <= r["start"][:10] < hi


def figures():
    U = D.timezone.utc
    W = [D.datetime(2026, 11, d, 12, tzinfo=U) for d in (14, 21, 28)] + [D.datetime(2026, 12, 5, 12, tzinfo=U), D.datetime(2026, 12, 6, 19, 13, tzinfo=U)]
    for lo, hi in zip(W, W[1:]):
        L, after, by = [], C.Counter(), C.defaultdict(list)
        for r in runs:
            if lib.first_cmd_raw(r) != "clear":
                continue
            T = [t for a in agents(r) for t in a["turns"] if lo <= lib.when(t["ts"]) < hi]
            if not T:
                continue
            v = (sum(t["cost"] for t in T), len(T))
            L.append(v)
            real = lib.real_prompts(r)
            after[(lib.command_of(real[0]["t"]) or "typed") if real else "none"] += 1
            by[(steps(r) or ["other"])[0]].append(v)
        total = sum(v[0] for v in L)
        print(lo.date(), "n=%d mean $%.2f turns %.0f" % (len(L), total / len(L), mean([v[1] for v in L])), dict(after.most_common(5)))
        print("    top 4 share %.0f%%" % (100 * sum(sorted((v[0] for v in L), reverse=True)[:4]) / total),
              {k: "%d @ $%.2f = %.0f%%" % (len(v), mean([x[0] for x in v]), 100 * sum(x[0] for x in v) / total) for k, v in by.items()})


def table():
    for w in ("interactive", "design-cont", "design-first", "investigate"):
        for sd, lo, hi in lib.SIDES:
            L = [r for r in runs if which(r) == w and inside(r, lo, hi)]
            c = [cost(r) for r in L]
            print(w, sd, "n=%d $ mean %.2f med %.2f | turns mean %.0f med %.0f | prompts %.1f" % (
                len(L), mean(c), S.median(c), mean([nturns(r) for r in L]), S.median([nturns(r) for r in L]), mean([len(lib.real_prompts(r)) for r in L])))
            for who, pick in (("main", lambda r: [r["main"]]), ("sub", lambda r: r["subs"])):
                A = [a for r in L for a in pick(r)]
                print("    %-4s turns %.1f calls %.1f rg/grep %.1f $%.2f" % (who, sum(len(a["turns"]) for a in A) / len(L),
                      sum(len(a["tools"]) for a in A) / len(L), sum(lib.is_search(t) for a in A for t in a["tools"]) / len(L), sum(a["cost"] for a in A) / len(L)))
        days = C.defaultdict(list)
        for r in runs:
            if which(r) == w and r["start"] >= "2026-11-14":
                days[r["start"][5:10]].append(cost(r))
        print("   by day median(n):", " ".join("%s:%.2f(%d)" % (d, S.median(v), len(v)) for d, v in sorted(days.items())))


def kind(r):
    cmd = lib.command_of(lib.real_prompts(r)[0]["t"])
    skills = [t["input"].get("skill", "") for t in r["main"]["tools"] if t["name"] == "Skill"]
    if (cmd or "").startswith("gx-") or any(s.startswith("gx-") and s not in ("gx-unslop", "gx-verify", "gx-gopls") for s in skills):
        return "skill run"
    cmds = "\n".join(t["input"].get("command", "") or "" for a in agents(r) for t in a["tools"])
    temp = r"/private/tmp|/tmp/|/var/folders|scratchpad|/memory"
    edits = [e for e in (t["input"].get("file_path", "") for a in agents(r) for t in a["tools"] if t["name"] in ("Edit", "Write")) if not re.search(temp, e)]
    if any(not e.endswith(".md") for e in edits) or re.search(r"\bgit\b[^|;&\n]*\s(commit|push|merge|rebase)\b", cmds):
        return "change"
    if re.search(r"run-log|raw\.log|\.claude/projects|\.local/state/gx", cmds):
        return "debug from logs"
    if edits or re.search(r"gx tickets (add|section|set|publish)|gx tickets follow-up add", cmds):
        return "plan/docs/tickets"
    return "question/chat"


def interactive():
    for sd, lo, hi in lib.SIDES:
        L = [r for r in runs if which(r) == "interactive" and inside(r, lo, hi)]
        by = C.defaultdict(list)
        for r in L:
            by[kind(r)].append(r)
        print(sd, {k: "%d $%.2f %.0f turns" % (len(v), mean([cost(r) for r in v]), mean([nturns(r) for r in v])) for k, v in by.items()})
        logs = sum(any(re.search(r"run-log|raw\.log|\.claude/projects(?!.*(memory|tool-results))", lib.tool_text(t)) for a in agents(r) for t in a["tools"]) for r in L)
        gx = [r for r in L if "/dev/gx" in r["main"]["cwd"] and r["main"]["turns"]]
        att = C.defaultdict(list)
        for r in gx:
            sums = C.Counter()
            for k, n in r["main"]["attach"]:
                sums[k] += n
            for k, n in sums.items():
                att[k].append(n)
        models = C.Counter(t["model"] for r in L for t in r["main"]["turns"])
        vers = C.Counter(max(r["main"]["versions"], key=r["main"]["versions"].get) for r in L)
        print("    sessions with log reads %d/%d | first ctx %.1fK |" % (logs, len(L), S.median(r["main"]["turns"][0]["ctx"] for r in gx) / 1000),
              {k: round(S.median(v) / 1000, 1) for k, v in att.items() if k in ("skill_listing", "instructions", "agent_listing_delta")})
        print("    models", dict(models), "versions", dict(sorted(vers.items())))


def store_types():
    types, planned = {}, C.defaultdict(set)
    for p in glob.glob(lib.STORE + "/*/issues/*.md") + glob.glob(lib.STORE + "/.archive/*/issues/*.md"):
        epic, name = p.split("/")[-3], os.path.basename(p)
        m = re.search(r"^type:\s*(\S+)", open(p, errors="replace").read(600), re.M)
        n = re.match(r"(\d+[a-z0-9]*)-", name)
        if m and n:
            types[(epic, n.group(1))] = m.group(1)
        if epic.endswith("-impl") and n and n.group(1).isdigit():
            planned[epic[:-5]].add(n.group(1))
    return types, planned


def epic_of(r):
    for p in lib.real_prompts(r)[:1]:
        m = re.search(r"<command-args>\s*(?:([\w-]+):)?([\w.-]+)", p["t"])
        if m and m.group(1) in ("gx", None):
            return m.group(2)


def design():
    types, planned = store_types()
    ds = [r for r in runs if (which(r) or "").startswith("design")]
    total, by_step, planned_on, first = C.Counter(), C.defaultdict(C.Counter), {}, {}
    for r in sorted(ds, key=lambda r: r["start"]):
        e = epic_of(r)
        if not e:
            continue
        step = (steps(r) or ["other"])[0]
        total[e] += cost(r)
        by_step[e][step] += cost(r)
        first.setdefault(e, r["start"])
        if step == "create-tickets" and cost(r) >= 1:
            planned_on.setdefault(e, r["start"])
    for g, lo, hi in lib.GROUPS:
        L = [r for r in ds if inside(r, lo, hi)]
        E = [e for e, d in planned_on.items() if lo <= d[:10] < hi and planned.get(e) and first[e] >= "2026-11-08"]
        n = sum(len(planned[e]) for e in E)
        per = C.Counter()
        for e in E:
            per.update(by_step[e])
        maps = C.Counter(v for (ep, _), v in types.items() if ep in E)
        print(g, "designs %d tickets median %d | design $ median %.1f | $/ticket %.2f" % (len(E), S.median(len(planned[e]) for e in E), S.median(total[e] for e in E), sum(total[e] for e in E) / n),
              {k: round(v / n, 2) for k, v in per.most_common(4)}, "| map tickets/design %.1f" % (sum(maps.values()) / len(E)))
        print("    steps/session %.2f" % mean([len(steps(r)) for r in L]),
              "| main cost over 130K %.0f%%" % (100 * sum(t["cost"] for r in L for t in r["main"]["turns"] if t["ctx"] > 130000) / sum(r["main"]["cost"] for r in L)))
        # resolve-tickets sessions by map ticket type
        kinds = C.defaultdict(list)
        for r in L:
            if steps(r)[:1] != ["resolve-tickets"]:
                continue
            k = "unknown"
            for t in r["main"]["tools"]:
                c = t["input"].get("command", "") or ""
                m = re.search(r"gx (?:tickets (?:claim|show|section(?: --append)?|close|set)|agent link)\s+(?:gx:)?([\w.-]+)/(\d+[a-z0-9]*)", c)
                if m and types.get(m.groups()) and not m.group(1).endswith("-impl") and re.search("claim|section|close", c):
                    k = types[m.groups()]
                    break
            browser = sum(bool(re.search(r"playwright-cli|gxfixture", lib.tool_text(t))) for a in agents(r) for t in a["tools"])
            kinds[k].append((cost(r), browser))
        print("    resolve by type:", {k: "$%.2f n=%d browser %.1f" % (mean([x[0] for x in v]), len(v), mean([x[1] for x in v])) for k, v in kinds.items()})
        # subagents of create-tickets sessions, per planned ticket
        sel = [r for r in L if steps(r)[:1] == ["create-tickets"] and epic_of(r) in E]
        subs = [a for r in sel for a in r["subs"]]
        print("    create-tickets per planned ticket: subagents $%.3f calls %.1f | main $%.3f" % (
            sum(a["cost"] for a in subs) / n, sum(len(a["tools"]) for a in subs) / n, sum(r["main"]["cost"] for r in sel) / n))


def step():
    day, hour, opus = C.defaultdict(list), C.defaultdict(list), C.defaultdict(list)
    for r in runs:
        for a in agents(r):
            for t in a["turns"]:
                ts, n = t["ts"], t["ntools"]
                if ts < "2026-11-14":
                    continue
                if t["model"].startswith("claude-sonnet-5-5"):
                    day[ts[5:10]].append(n)
                    if ts.startswith("2026-11-26"):
                        hour[ts[11:13]].append(n)
                if t["model"].startswith("claude-opus-5-5"):
                    opus[ts >= "2026-11-26T09"].append(n)
    for name, d in (("day", day), ("Nov26 hour", hour), ("opus after?", opus)):
        for k, v in sorted(d.items()):
            print(name, k, "turns %d calls/turn %.2f multi %.0f%%" % (len(v), mean(v), 100 * sum(x > 1 for x in v) / len(v)))
    ver = C.defaultdict(lambda: [0, 0, 0])
    for r in runs:
        m = r["main"]
        if inside(r, "2026-11-24", "2026-11-28") and m["turns"] and m["turns"][0]["model"].startswith("claude-sonnet"):
            x = ver[(r["start"][5:10], max(m["versions"], key=m["versions"].get))]
            x[0] += len(m["tools"]); x[1] += len(m["turns"]); x[2] += 1
    for k, (t, n, s) in sorted(ver.items()):
        print("version", k, "sessions %d calls/turn %.2f" % (s, t / n))
    for f in ("gx-implement", "gx-verify-epic", "gx-design", "gx-investigate", "interactive", "gx-evolve"):
        for name, lo, hi in (("before", "2026-11-19", "2026-11-26T09"), ("after", "2026-11-26T09", "2026-12-02")):
            L = [r for r in runs if (which(r) == "interactive" if f == "interactive" else flow(r) == f) and lo <= r["start"] < hi]
            T = [a for r in L for a in agents(r)]
            print(f, name, "n=%d calls/turn %.2f result %.0fK turns %.0f $%.2f" % (len(L), sum(len(a["tools"]) for a in T) / sum(len(a["turns"]) for a in T),
                  sum(t["rchars"] for a in T for t in a["tools"]) / len(L) / 1000, mean([nturns(r) for r in L]), mean([cost(r) for r in L])))
    # request params and system prompt + tool list ("shape") of gx-implement sessions around the step
    P, H = C.defaultdict(C.Counter), C.defaultdict(C.Counter)
    for r in runs:
        if flow(r) != "gx-implement" or not "2026-11-25T12" <= r["start"] < "2026-11-27":
            continue
        block, got = r["start"][5:10] + " %02d" % (int(r["start"][11:13]) // 6 * 6), set()
        for line in open(r["path"], errors="replace"):
            if '"type":"api-request' not in line:
                continue
            d = json.loads(line)
            if d["type"] == "api-request" and "p" not in got and d.get("querySource") == "repl_main_thread":
                got.add("p")
                s = re.sub(r"[0-9a-f]{8}-[0-9a-f-]{20,}|[0-9a-f]{32,}", "ID", json.dumps(d.get("params"), sort_keys=True))
                P[block][hashlib.md5(s.encode()).hexdigest()[:5]] += 1
            if d["type"] == "api-request-shape" and "s" not in got:
                got.add("s")
                s = re.sub(r"/Users/[^\s\"\\]+|[0-9a-f]{6,}|\d+", "", json.dumps(d.get("shape"), sort_keys=True))
                H[block][hashlib.md5(s.encode()).hexdigest()[:5]] += 1
    for b in sorted(P):
        print("request", b, "params", dict(P[b]), "shape", dict(H[b]))


{"figures": figures, "table": table, "interactive": interactive, "design": design, "step": step}[section]()
```
