# Shared flows across verify stories

Research for map ticket gx:usage-cost-watch-verify-cost/12. Window: Nov 10 to Dec 7, 2026, Asia/Jerusalem days. Code was read at commit 47ffce33f346d8ba063139849e1269878cb90080. Tickets and transcripts are local files, read on Dec 8, 2026.

## Summary

- Stories of one epic often share checks. 61% of stories (1,759 of 2,902) share their Verification entry with another story. In 120 of the 268 shared entries (45%) the stories sit in two or more parts.
- Repeated work is cheap. Runs and reads that a second part of the same epic made again cost $14.94 of $369.92 (4.0%). Repeats inside one session cost $4.15 (1.1%).
- Planners already set `group`: 53 of 66 planning sessions whose plan text I could see.
- Grouping saves almost nothing. Since Dec 1 (196 planned parts), grouping by Verification entry removes 1 part and counting a named flow once removes 4. That is $0.30 to $2.10 in a week.
- The reason is the room in a part. The base is 25K and the limit is 45K, so 20K is left for checks, which is two web flows. 115 of the 268 shared entries need more than that on their own.
- The upper bound is 52 fewer parts (26%, $16 to $28 since Dec 1). It assumes that all stories of an entry run the same checks, which I could not show.
- The estimate does not predict real work. Work (context minus startup prefix) is about 38K plus 0.17 of the story items plus 0.13 of the mock states, with an r squared of 0.008.

## Method

- Parts. "Planned part" means a round-1 part with no verify parent, claimed in the window. There are 669 of them in 64 epics, $369.92, the same set and cost as the earlier breakdown research.
- Sharing. Each part body holds, per story, its Verification entry or a pointer to a shared block. "Shared entry" means two or more stories of one epic with the same entry text. Items (flows, Playwright files, Go packages, `gx` verbs) are found by regex in the entry. An item in a shared block counts for every story of the block, so item counts are an upper bound.
- Runs. Tool calls of the 669 part transcripts, main transcript only. A repeat is the same Playwright file and grep, the same Go package and `-run`, the same page path, the same fixture scenario, the same file and offset, or the same other command. The cost of a call is its input and result text (2.31 characters per token), priced at Sonnet 5.5, including later cache reads. It leaves out the context re-read of the turn that made the call. If each of the 1,995 cross-part repeats had its own turn at about $0.006, add up to $12.
- Plans. Plan files are not kept. I recovered 52 from Write, Edit and heredoc calls (13 in the window). Other planners build the file with a script. A plan matched an epic when 90% of the story estimates were equal: 25 of 64 epics.
- Replay. I ran a copy of `PackVerifyPlan` over the per-story estimates in the published bodies. The body does not say which story a mock state belongs to, so the replay puts a part's mock states on its first story. Since Dec 1 it gives 199 parts against 196 published.
- Estimates changed in the window. Commit 1e5222504 (Nov 28) raised the web flow from 6K to 10K and the part base from 15K to 25K. Commit 3bed4e086 (Nov 30) set the 45K part limit. So replay numbers are given for parts claimed since Dec 1. Over all four weeks the replay uses old story estimates with the new base and limit, and is only a rough check: 1,127 parts as is, 1,126 grouped, 1,090 with flows counted once, 878 at the upper bound.

## How often stories share checks

| Shared thing | Cases in one epic | Used by 2+ stories | Of those, in 2+ parts |
| ------------ | ----------------- | ------------------ | --------------------- |
| Verification entry | 1,411 entries | 268 | 120 |
| Web flow (number or name) | 100 | 100 | 82 |
| Playwright file | 66 | 52 | 34 |
| Go package named in the entry | 26 | 18 | 7 |
| `gx` verb named in the entry | 206 | 162 | 113 |
| Mock screen (mock file) | 15 | 14 | 14 |
| Mock file and state (several widths) | 82 | 25 | 25 |

- 995 of the 1,759 stories in shared entries are in an entry that is split over parts. 31 of 62 epics with parsed stories have such a split.
- A split entry usually spans 2 parts (58 entries) or 3 (32). One spans 11.
- The fixture scenario is one per epic in all 62 epics, so every part of an epic starts the same one.

What the transcripts ran in two or more parts of one epic:

| Run | Distinct (epic, run) | In 2+ parts | Extra runs | Cost of extra runs |
| --- | -------------------- | ----------- | ---------- | ------------------ |
| Source file read | 2,179 | 124 | 318 | $6.76 |
| Web build (each session needs its own) | 59 | 52 | 462 | $3.23 |
| Page open (includes the `about:blank` preflight) | 388 | 113 | 417 | $2.40 |
| Fixture start (each part needs its own) | 202 | 107 | 367 | $1.52 |
| Other identical command | 8,313 | 92 | 187 | $0.51 |
| Playwright run | 343 | 87 | 212 | $0.41 |
| Go test run | 569 | 25 | 32 | $0.11 |

## Repeats inside one session

| Run | Repeats | Sessions | Cost |
| --- | ------- | -------- | ---- |
| Page open | 535 | 161 | $1.71 |
| Other identical command | 142 | 66 | $0.56 |
| Fixture start | 144 | 100 | $0.51 |
| Playwright run | 157 | 106 | $0.46 |
| Web build | 63 | 57 | $0.37 |
| File read | 43 | 34 | $0.30 |
| Go test run | 62 | 42 | $0.24 |

- Total $4.15. This is every repeat, so it is an upper bound for repeats made for a second story.
- I could rarely tell which story a repeat was for. 477 sessions have no `verified add` call, 159 record all stories in one block, and 33 check between records. The sessions with the call show 30 clear second-story repeats, $0.10.
- The $4.15 includes reruns after a failure.

## How planners use group

- 86 sessions ran `gx tickets verify-plan` in the window. I saw the plan text or the building script in 66, and 53 of them set `group`.
- In the 13 recovered plan files of the window, 10 use `group`, and 476 of 552 stories have one.
- In the 25 matched epics there are 147 groups of two or more stories. 74 hold stories of one Verification entry only. 86 are over the part limit at the current estimates. `PackVerifyPlan` then places those stories one by one, so the group only keeps them next to each other.
- `skills/gx-to-tickets/verify-planning.md` names the field and does not say when to set it.

Double counting of shared checks:

- 657 of 2,902 stories (23%) have a 0K estimate, so planners often count a shared check on one story only.
- They do not do it everywhere. In 21 shared entries that name a flow, the plans count 44 web flows where the entries name 37. Nine entries count more than they name, 21 flows in total. A flow can need two runs (two widths or scenarios), so not all of that is double counting.
- In shared entries with CLI bullets, plans count 73 CLI checks against 42 bullets. A bullet often holds several commands, so this proves nothing.

## What grouping would save

Parts claimed since Dec 1. A removed part saves between $0.30 (the costs every part pays) and $0.53 (the flat fit of cost per part).

| Rule | Parts | Removed | Saving |
| ---- | ----- | ------- | ------ |
| Replay as is | 199 | 0 | 0 |
| Group by Verification entry | 198 | 1 | $0.30 to $0.53 |
| Count a named flow once per entry | 195 | 4 | $1.20 to $2.10 |
| Upper bound: an entry costs its biggest story only | 147 | 52 | $16 to $28 |

- Stretched to four weeks (669 parts), 2% is about 13 parts, $4 to $7. The 26% upper bound is about 175 parts, $52 to $93, of $587 verify spend. Both are extrapolations.
- Grouping by entry does cut the split. In the four-week replay, the extra parts that load a shared entry fall from 491 to 406.

## Cap-stop risk

- Since Dec 1, 10.7% of planned parts reached 110K context, where the cap stops a session.
- If the same work goes into fewer parts, a flat model (38K fixed per session) puts the share at 11.2% for 5% to 30% fewer parts. A pessimistic model (45% of work follows the stories, from the non-fixed share of a part's cost) gives 12.2% at 10% to 20% fewer and 13.3% at 26% fewer. Both are models, not runs.
- Big shared entries already stop more often. By stories per distinct entry in a part:

| Stories per entry | Parts | Median work | At or over 110K | Mean cost |
| ----------------- | ----- | ----------- | --------------- | --------- |
| 1 | 367 | 35.6K | 6.5% | $0.53 |
| over 1, under 2 | 20 | 40.0K | 5.0% | $0.53 |
| 2 to under 3.5 | 135 | 40.9K | 15.6% | $0.56 |
| 3.5 or more | 140 | 47.9K | 20.0% | $0.61 |

The groups come from different epics, so this is a hint. It does say that stories under one long block are not free once the first one is checked.

## Suggestions

These are suggestions for the map, not decisions.

Estimate change:

- Let a plan name its web flows, the way it names mock states: `web_flows: ["184", "206"]` in place of a count. `partTokens` then counts each flow once per part, and no planner has to write 0K on the second story. This fixes the double count at its source. Expect about 2% fewer parts, so do it for a correct estimate, not for money.
- Leave CLI checks and Go test runs as counts. Repeated Go runs cost $0.11 across parts.

Grouping rule:

- Add to `verify-planning.md`: set `group` to the one flow or setup that the stories run together, and only when the group fits one part (20K of checks). Do not use one group for a whole area or a whole Verification block that is bigger than that.
- With named flows, gx could group by shared flow name itself, and the planner would need `group` only for a shared setup that is not a flow.

For "Part size and next-round packing":

- The lever is the 25K base against the 45K limit, not shared flows. Median real work is 38.8K and barely moves with the estimate, so part size is better set from measured work.

## Claim list

Code was read at 47ffce33f. Data claims were read on Dec 8, 2026 from local files that are not in git.

| Claim | Proof | Commit |
| ----- | ----- | ------ |
| A part holds several stories and starts one fixture server of its own | `skills/gx-verify-epic/SKILL.md`, step 2 | 47ffce33f |
| `partTokens` sums every story's items and counts only mock states once | `tickets/ticketspec/verifyplan.go:141-160` | 47ffce33f |
| A group stays together unless it alone is over the limit, then its stories are placed one by one | `tickets/ticketspec/verifyplan.go:167-236` | 47ffce33f |
| Base 25K, limit 45K, web flow 10K | `tickets/ticketspec/estimates.go:12,18-23` | 47ffce33f |
| The guide does not say when to set `group` | `skills/gx-to-tickets/verify-planning.md` | 47ffce33f |
| Flow and base estimates were 6K and 15K before Nov 28 | `git show 1e5222504 -- tickets/ticketspec/estimates.go` | 1e5222504 |
| 268 shared entries, 120 split over parts | `static.py` | data, Dec 8 |
| Cross-part repeats $14.94, in-session repeats $4.15 | `sessions.py` | data, Dec 8 |
| 53 of 66 planning sessions set `group` | `group.py` | data, Dec 8 |
| 147 groups of 2+, 86 over the limit | `plans.py`, then `sim.py` | data, Dec 8 |
| Replay since Dec 1: 199, 198, 195, 147 parts | `sim.py` | data, Dec 8 |
| 115 shared entries need over 20K | `extra.py` | data, Dec 8 |
| Cap shares in the two models | `sim.py`, `extra.py` | data, Dec 8 |
| Cost per part $0.53 plus $0.006 per story, fixed costs about $0.30 | `sim.py` and `docs/research/verify-cost-breakdown.md` on `research/usage-cost-watch-verify-cost-01-verify-cost-breakdown` | data, Dec 8 |

## Probe commands

The data is local, so these rerun on this machine only. Write each script to `$SP/<name>` with a file write, then run them in this order. `sim.py` reads the `matched.json` that `plans.py` writes. The scripts import `lib12.py` from their own folder, so run them without `-I`, from a folder that holds only these files.

```bash
SP=/path/to/an/empty/scratch/dir
python3 "$SP/static.py"
python3 "$SP/sessions.py"
python3 "$SP/record_order.py"
python3 "$SP/plans.py"
python3 "$SP/group.py"
python3 "$SP/sim.py"
python3 "$SP/extra.py"
```

### lib12.py

```python
"""Shared helpers: window, ticket and body parsing."""
import glob
import os
import re
from datetime import datetime, date
from zoneinfo import ZoneInfo

TZ = ZoneInfo("Asia/Jerusalem")
HOME = os.path.expanduser("~")
PROJECTS = os.path.join(HOME, ".claude", "projects")
TICKETS = os.path.join(HOME, ".local", "share", "gx", "tickets")
FIRST, LAST = date(2026, 11, 10), date(2026, 12, 7)


def local_date(ts):
    return datetime.fromisoformat(ts.replace("Z", "+00:00")).astimezone(TZ).date()


def in_window(ts):
    return bool(ts) and FIRST <= local_date(ts) <= LAST


def sections(body):
    """Level-2 sections, ignoring headings inside code fences."""
    out, name, fence = {}, "", False
    for line in body.splitlines():
        if line.startswith("```"):
            fence = not fence
        if not fence and line.startswith("## "):
            name = line[3:].strip()
            out.setdefault(name, [])
            continue
        out.setdefault(name, []).append(line)
    return {k: "\n".join(v) for k, v in out.items()}


def fenced(text):
    return re.findall(r"^```[a-z]*\n(.*?)^```", text, re.M | re.S)


def load_tickets():
    res = []
    for path in glob.glob(os.path.join(TICKETS, "*", "**", "issues", "*.md"), recursive=True, include_hidden=True):
        txt = open(path, encoding="utf-8", errors="replace").read()
        end = txt.find("\n---", 3)
        fm, body = txt[3:end], txt[end + 4:]
        if not re.search(r"^type: verify$", fm, re.M):
            continue

        def f(k):
            m = re.search(r"^%s:\s*(.*)$" % k, fm, re.M)
            return m.group(1).strip().strip('"') if m else ""

        rel = os.path.relpath(path, TICKETS).split(os.sep)
        sm = re.search(r"^session_ids:\n((?:\s+-\s+\S+\n?)+)", fm, re.M)
        role = re.search(r"^Role:\s*(\w+)", body, re.M)
        rnd = re.search(r"^Round:\s*(\d+)", body, re.M)
        res.append({
            "path": path, "project": rel[0], "epic": rel[rel.index("issues") - 1],
            "id": f("id"), "parent": f("parent"), "claimed": f("claimed_at"),
            "cost": float(f("actual_cost") or 0), "ctx": int(f("actual_context_window") or 0),
            "prefix": int(f("prefix_tokens") or 0), "expected": int(f("expected_context_window") or 0),
            "sids": re.findall(r"-\s+(\S+)", sm.group(1)) if sm else [],
            "role": role.group(1) if role else "lone", "round": int(rnd.group(1)) if rnd else 1,
            "body": body,
        })
    return res


def planned(tickets):
    """Round-1 parts that are not extra parts after a cap stop (no verify parent)."""
    ids = {(t["epic"], t["id"]) for t in tickets}
    return [t for t in tickets if t["role"] == "part" and t["round"] == 1
            and (t["epic"], t["parent"]) not in ids and in_window(t["claimed"])]


def parse_body(t):
    """Per story: number, estimate (tokens), verification entry key and text.
    The key is the block heading, or the normalized inline text."""
    sec = sections(t["body"])
    blocks = {}
    vb = sec.get("Verification blocks", "")
    for m in re.finditer(r"^### Block (\d+): (.*?)\n(.*?)(?=^### Block \d+:|\Z)", vb, re.M | re.S):
        f = fenced(m.group(3))
        blocks[m.group(1)] = (m.group(2).strip(), f[0] if f else m.group(3))
    stories, mocks = [], []
    for name, text in sec.items():
        m = re.match(r"Story (\d+[a-z]?)\b(.*)", name)
        if m:
            est = re.search(r"estimate\s+([\d.]+)\s*K", name + "\n" + text[:200])
            ref = re.search(r"Verification[^\n]*Block (\d+)", text)
            if ref and ref.group(1) in blocks:
                head, vtext = blocks[ref.group(1)]
            else:
                tail = text[text.find("Verification"):] if "Verification" in text else ""
                f = fenced(tail)
                vtext = f[0] if f else ""
                head = vtext.strip().split("\n")[0] if vtext else ""
            key = " ".join(vtext.split())
            stories.append({"n": m.group(1), "est": int(float(est.group(1)) * 1000) if est else None,
                            "key": key, "head": head, "text": vtext, "block": bool(ref)})
        elif name.startswith("Mock states"):
            for f in fenced(text) or [text]:
                for line in f.splitlines():
                    mm = re.match(r"\s*-\s+`([^`]+\.html)`,\s*`?([\w.-]+)`?,\s*width\s*(\d+)", line)
                    if mm:
                        mocks.append((os.path.basename(mm.group(1)), mm.group(2), mm.group(3)))
    mest = [int(float(x) * 1000) for x in re.findall(r"estimate\s+([\d.]+)\s*K", sec.get("Mock states", ""))]
    scen = re.search(r"^Fixture scenario:\s*(\S+)", t["body"], re.M)
    return {"stories": stories, "mocks": mocks, "mock_est": sum(mest),
            "scenario": scen.group(1) if scen else ""}


def flow_bullets(text):
    """The bullets of an entry that start with Flow(s), with their wrapped lines."""
    out, cur = [], None
    for line in text.splitlines():
        if re.match(r"\s*-\s", line) or not line.strip():
            cur = None
            if re.match(r"\s*-\s+Flow", line):
                out.append(line)
                cur = len(out) - 1
        elif cur is not None:
            out[cur] += " " + line.strip()
    return [s for s in out if not re.match(r"\s*-\s+Flows?[^:]*:\s*none", s)]


def items(text):
    """Things a Verification entry names. Each is (kind, name)."""
    out = set()
    flat = " ".join(text.split())
    for f in re.findall(r"[\w.-]+\.(?:e2e|spec)\.ts", flat):
        out.add(("playwright file", f))
    for seg in flow_bullets(text):
        for n in re.findall(r"\b[Ff]lows?[ :]+(\d{1,3})\b", seg) + re.findall(r"(?<![\w.:])(\d{1,3})\. [A-Z]", seg) \
                + re.findall(r"\.e2e\.ts`?\*{0,2} (\d{1,3})\b", seg):
            out.add(("web flow", n))
        for name in re.findall(r"\*\*([^*`]+)\*\*", seg) + re.findall(r"\"([^\"]{3,60})\"", seg):
            if not re.match(r"\d", name):
                out.add(("web flow", name.strip().lower()))
    for pkg in re.findall(r"(?:go test|go-test)\s+(?:-[\w=]+\s+)*(\./[\w/.-]+)", flat):
        out.add(("go package", pkg.rstrip("./")))
    for pkg in re.findall(r"`(\./[a-z][\w/-]*?)/?(?:\.\.\.)?`", flat):
        out.add(("go package", pkg.rstrip("/.")))
    for verb in re.findall(r"`gx ([a-z][a-z-]*(?: [a-z][a-z-]*)?)", flat):
        out.add(("gx verb", verb))
    return out
```

### static.py

```python
"""How often stories of one epic share a Verification entry or a named item, and whether
those stories sit in different planned round-1 parts."""
from collections import Counter, defaultdict
from lib12 import *

P = planned(load_tickets())
epics = defaultdict(list)
for t in P:
    t.update(parse_body(t))
    epics[t["epic"]].append(t)
print("planned round-1 parts", len(P), "epics", len(epics), "cost", round(sum(t["cost"] for t in P), 2))
with_st = [t for t in P if t["stories"]]
print("parts with parsed stories", len(with_st), "epics", len({t["epic"] for t in with_st}))
print("stories", sum(len(t["stories"]) for t in P),
      "estimate 0K", sum(1 for t in P for s in t["stories"] if s["est"] == 0))

groups = defaultdict(list)
for t in P:
    for s in t["stories"]:
        if s["key"]:
            groups[(t["epic"], s["key"])].append((t["id"], s["n"]))
shared = {k: v for k, v in groups.items() if len(v) > 1}
split = {k: v for k, v in shared.items() if len({p for p, _ in v}) > 1}
print("entries", len(groups), "shared", len(shared), "stories in a shared entry", sum(map(len, shared.values())),
      "of", sum(map(len, groups.values())))
print("split over 2+ parts", len(split), "stories in them", sum(map(len, split.values())))
print("extra part loads", sum(len({p for p, _ in v}) - 1 for v in split.values()), "epics", len({e for e, _ in split}))
print("parts per split entry", sorted(Counter(len({p for p, _ in v}) for v in split.values()).items()))

for kind in ("web flow", "playwright file", "go package", "gx verb"):
    g = defaultdict(set)
    for t in P:
        for s in t["stories"]:
            for k, name in items(s["text"]):
                if k == kind:
                    g[(t["epic"], name)].add((t["id"], s["n"]))
    sh = {k: v for k, v in g.items() if len(v) > 1}
    sp = {k: v for k, v in sh.items() if len({p for p, _ in v}) > 1}
    print(kind, len(g), "2+ stories", len(sh), "2+ parts", len(sp))

g, gs = defaultdict(set), defaultdict(set)
for t in P:
    for f, state, w in t["mocks"]:
        g[(t["epic"], f)].add((t["id"], state, w))
        gs[(t["epic"], f, state)].add((t["id"], w))
for label, d in (("mock file", g), ("mock file+state", gs)):
    sh = {k: v for k, v in d.items() if len(v) > 1}
    sp = {k: v for k, v in sh.items() if len({x[0] for x in v}) > 1}
    print(label, len(d), "2+ lines", len(sh), "2+ parts", len(sp))
print("epics with one scenario", sum(1 for v in epics.values() if len({t["scenario"] for t in v}) == 1))
```

### sessions.py

```python
"""Planned round-1 part transcripts: what each session ran, which runs it repeated, and
which runs another part of the same epic had already made."""
import json
import os
import re
from collections import defaultdict
from lib12 import *

P = planned(load_tickets())
idx = {}
for d in os.scandir(PROJECTS):
    if d.is_dir():
        for f in os.scandir(d.path):
            if f.name.endswith(".jsonl"):
                idx[f.name[:-6]] = f.path

CPT = 2.31  # characters per token, from the earlier breakdown research


def calls_of(path):
    """Main-transcript tool calls in order, each with result size and later turns."""
    turns, calls, byid = [], [], {}
    for raw in open(path, encoding="utf-8", errors="replace"):
        try:
            d = json.loads(raw)
        except ValueError:
            continue
        m = d.get("message") or {}
        c = m.get("content")
        if d.get("type") == "assistant":
            if m.get("id") not in turns:
                turns.append(m.get("id"))
            for b in c or []:
                if isinstance(b, dict) and b.get("type") == "tool_use" and b["id"] not in byid:
                    x = {"name": b["name"], "input": b.get("input") or {}, "turn": len(turns), "res": 0}
                    byid[b["id"]] = x
                    calls.append(x)
        elif d.get("type") == "user" and isinstance(c, list):
            for b in c:
                if isinstance(b, dict) and b.get("type") == "tool_result" and b.get("tool_use_id") in byid:
                    r = b.get("content")
                    if isinstance(r, list):
                        n = sum(len(p.get("text", "")) if p.get("type") == "text" else 3000 for p in r)
                    else:
                        n = len(r or "")
                    byid[b["tool_use_id"]]["res"] = n
    return calls, len(turns)


def cost(x, nturns):
    out = len(json.dumps(x["input"])) / CPT
    res = x["res"] / CPT
    later = max(0, nturns - x["turn"])
    return (out * 10 + res * 4 + (out + res) * later * 0.10) / 1e6


def keys(x):
    """(kind, key) for a call that is a check or a setup step."""
    out = []
    if x["name"] == "Read":
        p = x["input"].get("file_path", "")
        p = re.sub(r"^.*?/dev/gx/[^/]+/", "", p)
        out.append(("file read", "%s:%s" % (p, x["input"].get("offset", ""))))
        return out
    if x["name"] != "Bash":
        return out
    cmd = x["input"].get("command", "")
    if "playwright-cli" not in cmd and re.search(r"\bplaywright\b", cmd):
        files = re.findall(r"([\w-]+\.(?:e2e|spec)\.ts)", cmd)
        g = re.findall(r"(?:-g|--grep)[ =]+(\"[^\"]*\"|'[^']*'|\S+)", cmd)
        if files and re.search(r"brief|playwright test|run ", cmd):
            out.append(("playwright run", "%s %s" % (",".join(sorted(files)), g[0].strip("\"'") if g else "")))
    for m in re.finditer(r"(?:go test|gx brief(?: -C \S+)? go-test)\s+([^|;&>]*)", cmd):
        a = m.group(1)
        pk = sorted(re.findall(r"(?<!\S)\./[\w/.-]*", a))
        r = re.findall(r"-run[ =]+(\S+)", a)
        if pk:
            out.append(("go test run", "%s %s" % (",".join(pk), r[0].strip("\"'") if r else "")))
    if re.search(r"web-build", cmd) and re.search(r"gx brief|make ", cmd):
        out.append(("web build", "web-build"))
    m = re.search(r"gxfixture\s+(?!stop|--help|judge)(?:--mock-dir[ =]\S+\s+|--[\w-]+\s+)*([a-z][\w-]*)", cmd)
    if m and "go run" in cmd:
        out.append(("fixture start", m.group(1)))
    for m in re.finditer(r"\bmock shot\s+([^|;&>]*)", cmd):
        out.append(("mock shot", re.sub(r"\S*/", "", " ".join(m.group(1).split()))))
    for m in re.finditer(r"playwright-cli\s+(?:-s=\S+\s+)?(goto|open)\s+(\S+)", cmd):
        url = re.sub(r"^[\"']?\S*?(?::\d+|\$\{?\w+\}?)(?=/)", "", m.group(2))
        out.append(("page open", url.strip("\"'")))
    if not out and not re.search(r"gx tickets|gx files|sleep ", cmd):
        norm = re.sub(r"/(?:private/)?(?:tmp|var)/\S+", "TMP", cmd)
        out.append(("same other command", " ".join(norm.split())))
    return out


within = defaultdict(lambda: {"n": 0, "cost": 0.0, "sessions": set(), "second_story_n": 0, "second_story_cost": 0.0})
across = defaultdict(lambda: defaultdict(list))
total = defaultdict(lambda: {"n": 0, "cost": 0.0, "sessions": set()})
nsess = 0
for t in P:
    for sid in t["sids"]:
        if sid not in idx:
            continue
        nsess += 1
        calls, nt = calls_of(idx[sid])
        seg = 0  # story segment: a call belongs to the next recorded story
        seen = {}
        for x in calls:
            cmd = x["input"].get("command", "") if x["name"] == "Bash" else ""
            ks = keys(x)
            for kind, key in ks:
                c = cost(x, nt) / len(ks)
                total[kind]["n"] += 1
                total[kind]["cost"] += c
                total[kind]["sessions"].add(sid)
                if (kind, key) in seen:
                    w = within[kind]
                    w["n"] += 1
                    w["cost"] += c
                    w["sessions"].add(sid)
                    if seg > seen[(kind, key)]:
                        w["second_story_n"] += 1
                        w["second_story_cost"] += c
                else:
                    seen[(kind, key)] = seg
                    across[kind][(t["epic"], key)].append((t["id"], c))
            seg += len(re.findall(r"verified add", cmd))

print("planned parts", len(P), "sessions", nsess)
print("ALL RUNS: kind, calls, sessions, $")
for k, v in total.items():
    print("%-20s %6d %4d %7.2f" % (k, v["n"], len(v["sessions"]), v["cost"]))
print("REPEATS in one session: kind, repeats, sessions, $, later story n, $")
for k, v in within.items():
    print("%-20s %6d %4d %7.2f %6d %6.2f" % (k, v["n"], len(v["sessions"]), v["cost"], v["second_story_n"], v["second_story_cost"]))
print("ACROSS parts: kind, (epic,key), in 2+ parts, extra runs, $")
for k, d in across.items():
    sh = {kk: v for kk, v in d.items() if len(v) > 1}
    print("%-20s %6d %5d %5d %7.2f" % (k, len(d), len(sh), sum(len(v) - 1 for v in sh.values()),
                                       sum(sum(c for _, c in v[1:]) for v in sh.values())))
```

### record_order.py

```python
"""How parts record results, and which estimate base each part was planned with."""
import os
import re
from collections import Counter

here = os.path.dirname(__file__)
exec(open(os.path.join(here, "sessions.py")).read().split("within = defaultdict")[0])

seg, base = Counter(), Counter()
for t in P:
    b = parse_body(t)
    if b["stories"]:
        v = sum(s["est"] for s in b["stories"]) + b["mock_est"]
        base[(local_date(t["claimed"]) >= date(2026, 12, 1), (t["expected"] - v) // 1000)] += 1
    for sid in t["sids"]:
        if sid not in idx:
            continue
        calls, _ = calls_of(idx[sid])
        rec, other = [], []
        for x in calls:
            if "verified add" in x["input"].get("command", ""):
                rec.append(x["turn"])
            elif x["name"] == "Bash" and keys(x):
                other.append(x["turn"])
        if not rec:
            seg["no `verified add` call"] += 1
        elif any(min(rec) < o < max(rec) for o in other):
            seg["checks between records"] += 1
        else:
            seg["recorded in one block"] += 1
print(dict(seg))
print("(claimed since Dec 1, base K): parts", dict(base))
```

### plans.py

```python
"""Recover verify plan files from transcripts and count `group`, and flow double counting
inside a shared Verification entry."""
import json
import os
import re
import subprocess
from collections import defaultdict
from lib12 import *

found = subprocess.run(["rg", "-l", "web_flows|cli_checks|go_tests", PROJECTS, "--glob", "*.jsonl"],
                       capture_output=True, text=True).stdout.split()
plans = {}  # (transcript, file path) -> (timestamp, text)
for path in found:
    for raw in open(path, encoding="utf-8", errors="replace"):
        if '"tool_use"' not in raw:
            continue
        try:
            d = json.loads(raw)
        except ValueError:
            continue
        for b in (d.get("message") or {}).get("content") or []:
            if not isinstance(b, dict) or b.get("type") != "tool_use":
                continue
            i = b.get("input") or {}
            fp = i.get("file_path", "")
            if b["name"] == "Bash":
                cmd = i.get("command", "")
                if re.search(r"^stories:", cmd, re.M) and "<<" in cmd and "story:" in cmd:
                    plans[(path, "bash%d" % len(plans))] = (d.get("timestamp"), cmd)
                continue
            if not re.search(r"\.ya?ml$", fp):
                continue
            key = (path, fp)
            if b["name"] == "Write":
                text = i.get("content", "")
                if re.search(r"^stories:", text, re.M) and "story:" in text:
                    plans[key] = (d.get("timestamp"), text)
            elif b["name"] == "Edit" and key in plans:
                ts, text = plans[key]
                old, new = i.get("old_string", ""), i.get("new_string", "")
                text = text.replace(old, new) if i.get("replace_all") else text.replace(old, new, 1)
                plans[key] = (ts, text)


def parse(text):
    stories, cur = [], None
    for m in re.finditer(r"(story|group|web_flows|cli_checks|go_tests|skill_quotes):\s*(\[[^\]]*\]|\"[^\"]*\"|'[^']*'|[^,}\n#]*)", text):
        k, v = m.group(1), m.group(2).strip().strip("\"'")
        if k == "story":
            cur = {"story": v, "group": "", "web_flows": 0, "cli_checks": 0, "go_tests": 0, "skill_quotes": 0}
            stories.append(cur)
        elif cur is not None:
            cur[k] = v if k == "group" else int(v or 0)
    return stories


W = {k: v for k, v in plans.items() if in_window(v[0])}
print("plan files in window", len(W), "(all time %d)" % len(plans))
ng = [parse(t) for _, t in W.values()]
print("stories", sum(map(len, ng)))
print("plans with any group", sum(1 for p in ng if any(s["group"] for s in p)),
      "stories with group", sum(1 for p in ng for s in p if s["group"]))

P = planned(load_tickets())
epics = defaultdict(list)
for t in P:
    t.update(parse_body(t))
    epics[t["epic"]].append(t)
matched = {}
for epic, parts in epics.items():
    ests = {s["n"]: s["est"] for t in parts for s in t["stories"]}
    best = None
    for key, (ts, text) in plans.items():
        p = parse(text)
        # a web flow was 6K until commit 1e5222504 (Nov 28), 10K after
        for flow in (10000, 6000):
            pe = {s["story"]: s["web_flows"] * flow + s["cli_checks"] * 3000 + s["go_tests"] * 4000 + s["skill_quotes"] * 2000 for s in p}
            common = set(ests) & set(pe)
            if not common:
                continue
            score = sum(ests[n] == pe[n] for n in common) / max(len(ests), len(pe))
            if score >= 0.9 and (best is None or score > best[0]):
                best = (score, p)
    if best:
        matched[epic] = best[1]
print("epics", len(epics), "matched to a plan file", len(matched))

n = over = planned_wf = named_wf = excess = 0
for epic, p in matched.items():
    by = {s["story"]: s for s in p}
    entries, text = defaultdict(list), {}
    for t in epics[epic]:
        for s in t["stories"]:
            entries[s["key"]].append(s["n"])
            text[s["key"]] = s["text"]
    for k, nums in entries.items():
        if len(nums) < 2:
            continue
        named = {x for kind, x in items(text[k]) if kind == "web flow" and x.isdigit()}
        names = {x for kind, x in items(text[k]) if kind == "web flow" and not x.isdigit()}
        cnt = max(len(named), len(names))
        wf = sum(by[x]["web_flows"] for x in nums if x in by)
        if not cnt:
            continue
        n += 1
        planned_wf += wf
        named_wf += cnt
        if wf > cnt:
            over += 1
            excess += wf - cnt
print("shared entries that name a flow", n, "web_flows planned", planned_wf, "flows named", named_wf,
      "entries with more planned than named", over, "excess flows", excess)
json.dump(matched, open(os.path.join(os.path.dirname(__file__), "matched.json"), "w"))
```

### group.py

```python
"""Planning sessions that ran `gx tickets verify-plan` in the window: did any tool input
that builds the plan mention `group`?"""
import json
import re
import subprocess
from collections import Counter
from lib12 import *

found = subprocess.run(["rg", "-l", "tickets verify-plan", PROJECTS, "--glob", "*.jsonl"],
                       capture_output=True, text=True).stdout.split()
res = Counter()
for path in found:
    ran = builds = group = False
    for raw in open(path, encoding="utf-8", errors="replace"):
        if '"tool_use"' not in raw:
            continue
        try:
            d = json.loads(raw)
        except ValueError:
            continue
        for b in (d.get("message") or {}).get("content") or []:
            if not isinstance(b, dict) or b.get("type") != "tool_use":
                continue
            i = b.get("input") or {}
            text = "\n".join(str(i.get(k, "")) for k in ("command", "content", "new_string"))
            if b["name"] == "Bash" and re.search(r"gx tickets verify-plan\s+(?!--table|--help)\S", text) and in_window(d.get("timestamp")):
                ran = True
            if re.search(r"web_flows|cli_checks|go_tests", text) and "story" in text:
                builds = True
                if re.search(r"\bgroup\b['\"]?\s*[:=]|\{g(?:roup)?\}", text):
                    group = True
    if ran:
        res["sessions that ran verify-plan"] += 1
        res["plan text or script seen" if builds else "no plan text seen"] += 1
        if builds and group:
            res["sets group"] += 1
print(dict(res))
```

### sim.py

```python
"""Fit real work and cost of a planned part, replay the packing with changed rules, and
estimate the cap-stop rate of fuller parts."""
import json
import os
import re
import statistics as st
from collections import defaultdict
from lib12 import *

LIMIT, BASE = 45000, 25000
P = planned(load_tickets())
epics = defaultdict(list)
for t in P:
    t.update(parse_body(t))
    epics[t["epic"]].append(t)


def ols(X, y):
    n = len(X[0])
    A = [[sum(r[i] * r[j] for r in X) for j in range(n)] + [sum(r[i] * v for r, v in zip(X, y))] for i in range(n)]
    for i in range(n):
        for k in range(n):
            if k != i:
                f = A[k][i] / A[i][i]
                A[k] = [a - f * b for a, b in zip(A[k], A[i])]
    b = [A[i][n] / A[i][i] for i in range(n)]
    res = sum((v - sum(c * x for c, x in zip(b, r))) ** 2 for r, v in zip(X, y))
    tot = sum((v - st.mean(y)) ** 2 for v in y)
    return b, 1 - res / tot


Q = [t for t in P if t["stories"] and t["ctx"] and t["prefix"]]
work = [(t["ctx"] - t["prefix"]) / 1000 for t in Q]
feats = {
    "stories": [[1, len(t["stories"])] for t in Q],
    "distinct entries": [[1, len({s["key"] for s in t["stories"]})] for t in Q],
    "story estimate K + mock estimate K": [[1, sum(s["est"] for s in t["stories"]) / 1000, t["mock_est"] / 1000] for t in Q],
}
print("n", len(Q), "median work K", st.median(work))
for name, X in feats.items():
    b, r2 = ols(X, work)
    print("work K ~", name, [round(x, 2) for x in b], "r2", round(r2, 3))
    b2, r22 = ols(X, [t["cost"] for t in Q])
    print("cost $ ~", name, [round(x, 4) for x in b2], "r2", round(r22, 3))

print("by stories per distinct entry: n, median expected K, median work K, share ctx>=110K, mean $")
for lo, hi in ((0.9, 1.01), (1.01, 2), (2, 3.5), (3.5, 99)):
    g = [t for t in Q if lo <= len(t["stories"]) / len({s["key"] for s in t["stories"]}) < hi]
    print(lo, hi, len(g), st.median([t["expected"] for t in g]) / 1000, st.median([(t["ctx"] - t["prefix"]) / 1000 for t in g]),
          round(sum(t["ctx"] >= 110000 for t in g) / len(g), 3), round(st.mean([t["cost"] for t in g]), 3))


def pack(units):
    """units: list of lists of (story, tokens, mockset). Mirrors PackVerifyPlan."""
    def size(ss):
        return BASE + sum(s[1] for s in ss) + 14000 * len({m for s in ss for m in s[2]})
    parts, cur = [], []

    def place(u):
        nonlocal cur
        if cur and size(cur + u) > LIMIT:
            parts.append(cur)
            cur = []
        cur += u

    for u in units:
        if len(u) > 1 and size(u) > LIMIT:
            for s in u:
                place([s])
        else:
            place(u)
    if cur:
        parts.append(cur)
    return parts


def group_units(rows, keyf):
    units, at = [], {}
    for r in rows:
        k = keyf(r)
        if k in at:
            units[at[k]].append(r)
        else:
            at[k] = len(units)
            units.append([r])
    return units


def sk(n):
    m = re.match(r"(\d+)([a-z]?)", n)
    return int(m.group(1)), m.group(2)


tot = defaultdict(int)
for epic, parts in epics.items():
    rows, entry, flows = [], {}, {}
    for i, t in enumerate(sorted(parts, key=lambda t: t["id"])):
        mocks = {"%s-%d" % (i, j) for j in range(t["mock_est"] // 14000)}
        for j, s in enumerate(t["stories"]):
            rows.append((s["n"], s["est"], mocks if j == 0 else set()))
            entry[s["n"]] = s["key"]
            flows[s["key"]] = len({x for k, x in items(s["text"]) if k == "web flow" and x.isdigit()}
                                  ) or len({x for k, x in items(s["text"]) if k == "web flow"})
    if not rows:
        continue
    rows.sort(key=lambda r: sk(r[0]))
    members = defaultdict(list)
    for r in rows:
        members[entry[r[0]]].append(r)
    capped, once = {}, {}
    for k, ms in members.items():
        total = sum(r[1] for r in ms)
        once[k] = max(r[1] for r in ms)
        # flows counted once: take away 10K for each 10K of items above the flows named
        capped[k] = total - max(0, total // 10000 - flows[k]) * 10000 if flows[k] and len(ms) > 1 else total

    def rescale(target):
        left, out = dict(target), []
        for n, e, m in rows:
            take = min(e, left[entry[n]])
            left[entry[n]] -= take
            out.append((n, take, m))
        return out

    variants = {
        "replay, story order": [[r] for r in rows],
        "group by Verification entry": group_units(rows, lambda r: entry[r[0]]),
        "flows capped at the flows the entry names": [[r] for r in rescale(capped)],
        "upper bound: entry costs its biggest story only": [[r] for r in rescale(once)],
    }
    tot["published parts"] += len(parts)
    for name, units in variants.items():
        tot[name] += len(pack(units))
    if local_date(parts[0]["claimed"]) >= date(2026, 12, 1):
        tot["since Dec 1: published"] += len(parts)
        for name, units in variants.items():
            tot["since Dec 1: " + name] += len(pack(units))
    for name in ("replay, story order", "group by Verification entry"):
        where = defaultdict(set)
        for i, p in enumerate(pack(variants[name])):
            for r in p:
                where[entry[r[0]]].add(i)
        tot["extra parts that load a shared entry, " + name] += sum(len(v) - 1 for v in where.values())
for k, v in tot.items():
    print("%-70s %d" % (k, v))

# Cap risk, flat model: the same variable work in fewer parts raises each part by delta.
R = [t for t in Q if local_date(t["claimed"]) >= date(2026, 12, 1)]
b, _ = ols([[1, sum(s["est"] for s in t["stories"]) / 1000 + t["mock_est"] / 1000] for t in Q], work)
var = st.mean([(t["ctx"] - t["prefix"]) / 1000 - b[0] for t in R])
print("since Dec 1: n", len(R), "overhead K", round(b[0], 1), "mean variable work K", round(var, 1))
for cut in (0, 0.05, 0.1, 0.2, 0.3):
    delta = var * (1 / (1 - cut) - 1)
    print("%2d%% fewer parts: +%.1fK, share at or over 110K %.1f%%" % (
        cut * 100, delta, 100 * sum(t["ctx"] + delta * 1000 >= 110000 for t in R) / len(R)))

M = json.load(open(os.path.join(os.path.dirname(__file__), "matched.json")))
g_all = g_over = same = cli_planned = cli_bul = 0
for epic, plan in M.items():
    entry = {s["n"]: s["key"] for t in epics[epic] for s in t["stories"]}
    groups = defaultdict(list)
    for s in plan:
        if s["group"]:
            groups[s["group"]].append(s)
    for g, ms in groups.items():
        if len(ms) < 2:
            continue
        g_all += 1
        size = BASE + sum(m["web_flows"] * 10000 + m["cli_checks"] * 3000 + m["go_tests"] * 4000 + m["skill_quotes"] * 2000 for m in ms)
        g_over += size > LIMIT
        same += len({entry.get(m["story"]) for m in ms}) == 1
    text = {s["key"]: s["text"] for t in epics[epic] for s in t["stories"]}
    ent = defaultdict(list)
    for s in plan:
        if s["story"] in entry:
            ent[entry[s["story"]]].append(s)
    for k, ms in ent.items():
        bul = len(re.findall(r"^\s*-\s+CLI\b(?![^:\n]*:\s*none)", text[k], re.M))
        if len(ms) > 1 and bul:
            cli_planned += sum(m["cli_checks"] for m in ms)
            cli_bul += bul
print("matched epics", len(M), "groups of 2+", g_all, "over the part limit", g_over, "one Verification entry only", same)
print("shared entries with CLI bullets: cli_checks planned", cli_planned, "CLI bullets", cli_bul)
```

### extra.py

```python
"""Shared entries bigger than a part, and a pessimistic cap-stop model."""
import statistics as st
from collections import defaultdict
from lib12 import *

P = planned(load_tickets())
ent, n = defaultdict(int), defaultdict(int)
for t in P:
    t.update(parse_body(t))
    for s in t["stories"]:
        ent[(t["epic"], s["key"])] += s["est"]
        n[(t["epic"], s["key"])] += 1
sh = [v for k, v in ent.items() if n[k] > 1]
print("shared entries", len(sh), "items over 20K", sum(v > 20000 for v in sh), "median items K", st.median(sh) / 1000)

R = [t for t in P if t["ctx"] and t["prefix"] and local_date(t["claimed"]) >= date(2026, 12, 1)]
mw = st.mean([t["ctx"] - t["prefix"] for t in R])
print("since Dec 1 n", len(R), "mean work K", round(mw / 1000, 1), "cap share", round(100 * sum(t["ctx"] >= 110000 for t in R) / len(R), 1))
for cut in (0.02, 0.05, 0.1, 0.2, 0.26):
    delta = 0.45 * mw * (1 / (1 - cut) - 1)
    print("%2d%% fewer parts: +%.1fK, share at or over 110K %.1f%%" % (
        round(cut * 100), delta / 1000, 100 * sum(t["ctx"] + delta >= 110000 for t in R) / len(R)))
```
