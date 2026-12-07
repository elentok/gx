# Sizes and rebases of past impl epics

Research for `gx:multi-impl-slices/01`. Data taken on 2026-12-07 from the gx project's ticket store (`gx tickets root`, live and `.archive`) and from `main` (9195 commits).

## Answer in short

- 157 `*-impl` epics have a `merged_at`. 147 are measurable (10 dropped, see Scope). 137 of those merged after merge tickets existed (2026-10-17); the rebase numbers use these 137.
- Median impl epic: 36 tickets (24 implement), 23 trunk commits, 92 files, +4.3k/-0.3k lines, 3.3 h from first claim to merge. p90: 86 tickets, 50 commits, 216 files, 13.6 h. Max: 347 tickets (`split-server-pkg-impl`).
- 62% of epics needed at least one rebase merge ticket (85 of 137); 5% needed two or more (7 of 137). Most had exactly one.
- Rebase count grows only weakly with size. It grows most with wall time (Spearman rho 0.29), less with tickets (0.19), commits (0.18), files (0.13). The step is from "small" to "not small": epics under 16 tickets rebased 19% of the time, epics over 15 tickets 57-74%. After that the rate is flat.
- Conflict fix tickets grow strongly with size: the top quarter by ticket count averaged 2.09 per epic, the bottom quarter 0.09.
- Review load is flat: every epic has one code-review ticket, and a median of 3 fix tickets opened by it (p90 5, max 7).

## Scope and exactness

Merged impl epic: a directory under `<project>/` or `<project>/.archive/` whose name matches `-impl` or `-impl-<YYYYMMDD>-<HHMM>`, and whose `ticket.md` has `merged_at`. Found 157.

Dropped (10):

- 8 `evolve-*-impl-<date>` stubs: archived copies with no implement ticket.
- `run-budget-limits-impl` and `ticket-land-recovery-impl`: `merged_at` is before the first claim (restarted or migrated), so wall time is meaningless.

Era filter for rebase numbers: 10 more epics merged before 2026-10-17 06:00, the first `merged_at` of an epic with a merge ticket. Before that the merge-ticket mechanism did not exist, so zero merge tickets there is not "no rebase". Ticket and size distributions below use all 147; rebase tables use the 137.

| Number | Source | Exact or estimate |
| --- | --- | --- |
| ticket count by type | `type:` in `issues/*.md` frontmatter | exact |
| summed `expected_context_window` of implement tickets | frontmatter | exact (an estimate by design: it is what the writer expected, not actual work) |
| trunk commits | commits on `main` with a `Ralph-Loop-Ticket: <project>:<epic>/<id>` trailer, grouped by epic | exact for commits still on `main`; 1 epic has 0 (trailer missing or squashed) |
| lines added and removed | `lines_added`, `lines_removed` in the epic's `ticket.md`, stamped at merge | exact where stamped; `slow-tests-impl` is stamped `0/0` (stamp missing, so a lower bound) |
| files changed | `git diff --name-only range_base range_tip`, both from `ticket.md` | exact; null for 3 epics in the era set (range commits gone) |
| wall time, first claim to `merged_at` | smallest `claimed_at` over non-merge tickets, minus `merged_at` | estimate: `claimed_at` holds the latest claim of each ticket, and the time includes human pauses (`friction.total_paused_secs`) |
| wall time, `queued_at` to `merged_at` | epic `ticket.md` | exact, but `queued_at` is missing for 17 epics |
| rebase merge tickets | tickets with `type: merge` ("Rebase <epic> onto <branch> so it can fast-forward") | exact count of merge tickets; a lower bound on rebases (see below) |
| merge-conflict fix tickets | `type: conflict-resolution` tickets (1 `trunk-conflict`) | exact; matches the `conflict-hit` run-log events (93 over the 147 epics) |
| review fix tickets | tickets whose `parent` is the epic's `code-review` ticket, excluding merge tickets | exact |

Why merge tickets are the rebase count: `server/merge/epicmerge_root.go:222-224` forks a merge ticket (`forkMergeTicket`, `server/merge/mergefork.go:109`) each time `mergeRoot` reports a non-fast-forward (`needs rebase`). The cap is 3 per run (`maxMergeTickets`, `mergefork.go:19`); 2 epics hit it. A rebase an agent repeats inside one merge ticket is not counted. Example: `bg-progress-impl/27` finished once and needed a second rebase because `main` moved again. Rebases during implement (what the `rebase-mid-implement` epic covers) are not counted either. So the counts below are a floor.

## Distributions

Median, p75, p90 and max. Linear interpolation for percentiles. 147 measurable epics unless noted.

| Measure | median | p75 | p90 | max |
| --- | --- | --- | --- | --- |
| tickets, all types | 36 | 54 | 85 | 347 |
| implement tickets | 24 | 37 | 59 | 324 |
| verify tickets | 9 | 15 | 22 | 64 |
| code-review tickets | 1 | 1 | 1 | 1 |
| mid-flight forks (has `parent`) | 8 | 15.5 | 29 | 158 |
| review fix tickets | 3 | 4 | 5 | 14 |
| conflict-resolution tickets | 0 | 1 | 2 | 13 |
| sum of implement `expected_context_window` | 920k | 1.52M | 2.30M | 10.8M |
| trunk commits | 23 | 34 | 51 | 240 |
| files changed (n=139) | 92 | 136 | 215 | 2198 |
| lines added | 4331 | 7503 | 10450 | 109884 |
| lines removed | 303 | 954 | 2063 | 104827 |
| lines added + removed | 4931 | 8286 | 12513 | 214711 |
| wall hours, first claim to merged | 3.1 | 5.9 | 12.3 | 68.7 |
| wall hours, queued to merged (n=120) | 3.5 | 7.4 | 14.7 | 68.7 |
| cost USD (n=124) | 36 | 70 | 215 | 1074 |

Totals: 6761 tickets, 4750 implement, 1579 verify, 4048 trunk commits, 94 merge tickets, 93 conflict-resolution tickets.

Rebase merge tickets per epic, 137 epics merged since 2026-10-17: 0 for 52, 1 for 78, 2 for 5, 3 for 2. Median 1, p75 1, p90 1, max 3.

## The 10 largest epics

Ranked by ticket count (all types). Lines are added/removed. `merges` is rebase merge tickets, `conf` is conflict-resolution tickets.

| # | Epic | Tickets | Implement | Expected ctx | Commits | Files | Lines | Wall h | merges | conf | review fixes |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | split-server-pkg-impl | 347 | 324 | 10.4M | 240 | 2198 | +109884/-104827 | 34.9 | 0 | 13 | 1 |
| 2 | optimize-triage-impl | 255 | 189 | 10.8M | 96 | 666 | +41399/-18316 | 20.0 | 1 | 0 | 4 |
| 3 | logout-impl | 226 | 186 | 9.8M | 81 | 403 | +25486/-1309 | 68.7 | 1 | 11 | 5 |
| 4 | slow-tests-impl | 146 | 113 | 3.1M | 60 | 244 | +0/-0 (not stamped) | 39.8 | 0 | 3 | 1 |
| 5 | optimize-ticket-writing-impl | 127 | 98 | 5.4M | 66 | 303 | +17193/-1802 | 19.3 | 1 | 0 | 4 |
| 6 | question-detection-impl | 109 | 53 | 2.2M | 45 | 304 | +13470/-2005 | 17.4 | 1 | 0 | 6 |
| 7 | agent-lifecycle-impl | 104 | 79 | 0.8M | 35 | n/a | +1141/-30 | 22.2 | 1 | 3 | 2 |
| 8 | better-tests-impl | 101 | 84 | 2.7M | 56 | n/a | +13844/-4157 | 24.6 | 1 | 4 | 2 |
| 9 | better-nav-impl | 96 | 62 | 2.5M | 53 | 214 | +9771/-2819 | 17.6 | 0 | 1 | 2 |
| 10 | codex-support-impl | 92 | 69 | 2.9M | 64 | 408 | +22286/-1307 | 5.3 | 0 | 1 | 2 |

Other rankings (same data):

- By lines added + removed: split-server-pkg-impl, optimize-triage-impl, logout-impl, codex-support-impl, agent-runner-phase1-impl (+13704/-6813), optimize-ticket-writing-impl, remove-herdr-runner-impl (+3576/-15332), agents-tab-impl (+16967/-1246), better-tests-impl, pause-terminology-impl (+9742/-8201).
- By summed expected context: optimize-triage-impl 10.8M, split-server-pkg-impl 10.4M, logout-impl 9.8M, optimize-ticket-writing-impl 5.4M, slow-tests-impl 3.1M, one-offs-page-impl 3.1M, codex-support-impl 2.9M, webui-security-impl 2.7M, agent-runner-phase2-impl 2.7M, agents-tab-impl 2.7M.
- By wall time: logout-impl 68.7 h, slow-tests-impl 39.8 h, split-server-pkg-impl 34.9 h, test-suite-stability-impl 25.4 h, better-tests-impl 24.6 h, agent-lifecycle-impl 22.2 h, optimize-triage-impl 20.0 h, optimize-ticket-writing-impl 19.3 h, better-nav-impl 17.6 h, question-detection-impl 17.4 h.

The 10 largest by ticket count had 6 rebase merge tickets in total (none had more than 1) but 36 conflict tickets, 24 of them in two epics (`split-server-pkg-impl` 13, `logout-impl` 11). `split-server-pkg-impl` is a mechanical package move (+110k/-105k lines), so it is an outlier for lines, files and conflicts.

## How rebase count grows with size

Spearman rank correlation of merge tickets per epic with each size measure (137 era epics): wall hours 0.29, tickets 0.19, implement tickets 0.18, summed expected context 0.18, trunk commits 0.18, lines 0.18, files 0.13. All weak. Wall time wins because a rebase is needed when `main` moved while the epic ran.

Share of epics with at least one rebase merge ticket, by size band:

| Band | n | mean merge tickets | share with >=1 | share with >=2 |
| --- | --- | --- | --- | --- |
| tickets 0-8 | 6 | 0.17 | 17% | 0% |
| tickets 9-15 | 10 | 0.20 | 20% | 0% |
| tickets 16-25 | 23 | 0.87 | 74% | 13% |
| tickets 26-40 | 37 | 0.62 | 57% | 3% |
| tickets 41+ | 61 | 0.79 | 72% | 5% |
| wall 0-2 h | 42 | 0.45 | 43% | n/a |
| wall 2-5 h | 54 | 0.78 | 69% | n/a |
| wall 5-12 h | 26 | 0.73 | 69% | n/a |
| wall 12-24 h | 10 | 1.10 | 90% | n/a |
| wall 24 h+ | 5 | 0.60 | 60% | n/a |

Quartiles by tickets (2-22, 22-36, 36-53, 55-347): mean merge tickets 0.59, 0.65, 0.68, 0.83; mean conflict tickets 0.09, 0.32, 0.53, 2.09.
Quartiles by files (2-45, 46-92, 92-136, 136+): mean merge tickets 0.55, 0.68, 0.70, 0.79; mean conflict tickets 0.06, 0.32, 0.73, 1.79.
Quartiles by wall time (up to 1.65 h, to 3.24 h, to 5.91 h, up to 68.7 h): mean merge tickets 0.41, 0.62, 0.91, 0.80; mean conflict tickets 0.12, 0.32, 0.85, 1.74.

What this means for the Gate (Assumption A2):

- Baseline for "one big impl epic": about 62% need a rebase, mean 0.69 merge tickets per epic. For epics over 15 tickets it is 57-74% and does not rise further with size. Epics of 16 or fewer tickets rebase 19% of the time.
- The count saturates: more than 3 rebase merge tickets never happened, and only 7 of 137 needed 2 or more. A Slice that starts from trunk will still rebase if it runs longer than the gap between trunk moves. Wall time is the better predictor than ticket count. The 12-24 h band rebased 90% of the time.
- Conflict fix tickets are the measure that scales with size (0.09 per epic in the smallest quartile, 2.09 in the largest), so they are the better A2 signal for "fewer conflict fixes". Most epics have none (median 0, p90 2), so compare means or the share of epics with at least one.
- Split threshold hint: the knee in rebase probability is near 16 tickets and about 2 h wall time. The knee in conflict tickets is near the top quartile (55+ tickets, 136+ files). This is a pattern in 137 epics, not a tested threshold.

## Gaps and caveats

- Merge tickets undercount rebases (see Scope and exactness). A Gate that wants exact rebase counts needs the merge tickets' iteration summaries or the `merge-deferred` run-log events (72 in the 147 epics), which this run did not mine.
- Wall time includes pauses waiting on a person (`friction.total_paused_secs`; for example `bg-progress-impl` had 27,128 s). No pause-adjusted wall time was computed.
- `expected_context_window` is the writer's estimate, not measured work. The ticket frontmatter also has `actual_context_window` per ticket; not summed here.
- The 7 manual merge tickets (`manual: true`) are counted as merge tickets. They are rebases a person asked for.
- 156 of 157 epics are archived, so epics in flight (`multi-impl-slice-list-impl`, `follow-up-priority-impl`) are mostly out of the data.
- No gx tool misbehaved and no two sources disagreed in a way that needed a follow-up. `lines_added/removed` of `0/0` on `slow-tests-impl` is a missing stamp, noted above; no follow-up filed.

## Probe commands

Run from any directory. The ticket store is read only. The scripts are plain Python 3 with no extra packages (the frontmatter is parsed by hand: PyYAML is not installed here).

```sh
SCRATCH=/path/to/scratch            # any empty directory for the two scripts and the JSON
STORE="$(gx tickets root)"          # the gx project's directory in the ticket store
REPO=/path/to/gx/worktree           # any worktree of the gx repo, with main up to date
mkdir -p "$SCRATCH"
# save the two scripts below as $SCRATCH/impl_epic_sizes.py and $SCRATCH/analyze.py
python3 -I "$SCRATCH/impl_epic_sizes.py" "$STORE" "$REPO" "$SCRATCH/epics.json"
# all measurable epics:
python3 -I "$SCRATCH/analyze.py" "$SCRATCH/epics.json"
# the era with merge tickets (rebase tables):
python3 -I "$SCRATCH/analyze.py" "$SCRATCH/epics.json" "2026-10-17 06:00:00"
```

Single-fact queries:

```sh
# trunk commits of one epic (exact)
git -C "$REPO" log main --grep='^Ralph-Loop-Ticket: gx:<epic>/' --format=%h | wc -l
# merge tickets of one epic
rg -l '^type: merge$' "$STORE/.archive/<epic>/issues" "$STORE/<epic>/issues"
# conflict-hit events of one epic
rg -c '"type":"conflict-hit"' "$STORE/.archive/<epic>/run-log.jsonl"
```

`impl_epic_sizes.py`:

```python
#!/usr/bin/env python3
"""Collect size and rebase data for every merged <design>-impl epic.

usage: python3 -I impl_epic_sizes.py <store-project-dir> <git-repo> <out.json>
"""
import json
import re
import subprocess
import sys
from collections import Counter
from datetime import datetime
from pathlib import Path

store = Path(sys.argv[1])
repo = sys.argv[2]
out = sys.argv[3]

IMPL = re.compile(r"-impl(-\d{8}-\d{4})?$")


def ts(s):
    if not s:
        return None
    s = s.strip().strip('"')
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


def front(path):
    """Top-level scalar keys of the frontmatter only."""
    text = path.read_text(errors="replace")
    if not text.startswith("---"):
        return {}, text
    end = text.find("\n---", 3)
    fm = text[3:end]
    d = {}
    for line in fm.splitlines():
        m = re.match(r"^([a-z_]+):\s*(.*)$", line)
        if m:
            d[m.group(1)] = m.group(2).strip().strip('"')
    return d, text[end + 4:]


def git(*args):
    return subprocess.run(["git", "-C", repo, *args], capture_output=True, text=True).stdout


# trunk commits per epic from the Ralph-Loop-Ticket trailer on main
trunk = Counter()
for line in git("log", "main", "--format=%(trailers:key=Ralph-Loop-Ticket,valueonly,separator=%x2C)").splitlines():
    for v in line.split(","):
        v = v.strip()
        m = re.match(r"^[^:]+:(.+)/([0-9]+[a-z]?)$", v)
        if m:
            trunk[m.group(1)] += 1

dirs = [(d, False) for d in store.iterdir() if d.is_dir() and not d.name.startswith(".")]
dirs += [(d, True) for d in (store / ".archive").iterdir() if d.is_dir()]

rows = []
for d, archived in sorted(dirs):
    if not IMPL.search(d.name):
        continue
    ep = d / "ticket.md"
    if not ep.exists():
        continue
    efm, _ = front(ep)
    if not efm.get("merged_at"):
        continue
    r = {"epic": d.name, "archived": archived}
    for k in ("lines_added", "lines_removed", "actual_cost", "total_tokens", "range_base", "range_tip"):
        r[k] = efm.get(k)
    r["queued_at"] = efm.get("queued_at")
    r["merged_at"] = efm.get("merged_at")
    r["paused_secs"] = None
    m = re.search(r"total_paused_secs:\s*(\d+)", ep.read_text())
    if m:
        r["paused_secs"] = int(m.group(1))
    types = Counter()
    ctx = 0
    impl_n = 0
    claims = []
    fix_review = 0
    fork = 0
    conflict = 0
    merge_manual = 0
    codereview_n = 0
    for f in sorted((d / "issues").glob("*.md")):
        fm, body = front(f)
        t = fm.get("type", "?")
        types[t] += 1
        if t == "implement":
            impl_n += 1
            ctx += int(fm.get("expected_context_window", 0) or 0)
        if t == "conflict-resolution" or "conflict" in f.name:
            conflict += 1
        if t == "merge" and fm.get("manual") == "true":
            merge_manual += 1
        if t == "code-review":
            codereview_n += 1
        if fm.get("claimed_at") and t != "merge":
            claims.append(ts(fm["claimed_at"]))
        if fm.get("parent"):
            fork += 1
    # tickets whose parent is a code-review ticket
    cr_ids = set()
    for f in (d / "issues").glob("*.md"):
        fm, _ = front(f)
        if fm.get("type") == "code-review":
            cr_ids.add(fm.get("id"))
    for f in (d / "issues").glob("*.md"):
        fm, _ = front(f)
        if fm.get("parent") in cr_ids and fm.get("type") != "merge":
            fix_review += 1
    r["types"] = dict(types)
    r["tickets"] = sum(types.values())
    r["implement"] = impl_n
    r["expected_ctx_sum"] = ctx
    r["merge_tickets"] = types.get("merge", 0)
    r["merge_manual"] = merge_manual
    r["conflict_tickets"] = conflict
    r["code_review_tickets"] = codereview_n
    r["review_fix_tickets"] = fix_review
    r["forked_tickets"] = fork
    r["first_claim"] = min(claims).isoformat() if claims else None
    mt = ts(efm["merged_at"])
    r["wall_h"] = round((mt - min(claims)).total_seconds() / 3600, 2) if claims else None
    r["queued_wall_h"] = round((mt - ts(efm["queued_at"])).total_seconds() / 3600, 2) if efm.get("queued_at") else None
    r["trunk_commits"] = trunk.get(d.name, 0)
    # files changed over the merged range
    r["files"] = None
    if r["range_base"] and r["range_tip"]:
        names = git("diff", "--name-only", r["range_base"], r["range_tip"]).split()
        r["files"] = len(names) if names else None
    # run-log event tallies
    ev = Counter()
    rl = d / "run-log.jsonl"
    if rl.exists():
        for line in rl.read_text(errors="replace").splitlines():
            try:
                ev[json.loads(line).get("type", "?")] += 1
            except Exception:
                pass
    r["events"] = dict(ev)
    rows.append(r)

Path(out).write_text(json.dumps(rows, indent=1))
print(len(rows), "epics")
```

`analyze.py`:

```python
#!/usr/bin/env python3
"""usage: python3 -I analyze.py epics.json [era-start 'YYYY-MM-DD HH:MM:SS']"""
import json
import statistics
import sys
from collections import Counter

rows = json.load(open(sys.argv[1]))
# optional 2nd arg: era start (ISO date). Epics merged before it are dropped
# because merge tickets did not exist yet.
# Always drop evolve stubs (no implement ticket) and epics whose merged_at
# precedes their first claim (restarted or migrated: wall time is meaningless).
ALL = len(rows)
rows = [r for r in rows if r["implement"] > 0 and (r["wall_h"] or 0) > 0]
print("kept", len(rows), "of", ALL, "(dropped no-implement stubs and non-positive wall)")
if len(sys.argv) > 2:
    n0 = len(rows)
    rows = [r for r in rows if r["merged_at"][:19].replace("T", " ") >= sys.argv[2]]
    print("era filter", sys.argv[2], "kept", len(rows), "of", n0)


def q(vals, p):
    vals = sorted(vals)
    if not vals:
        return None
    k = (len(vals) - 1) * p
    f = int(k)
    c = min(f + 1, len(vals) - 1)
    return vals[f] + (vals[c] - vals[f]) * (k - f)


def dist(name, vals):
    vals = [v for v in vals if v is not None]
    print(f"{name:28} n={len(vals):3} min={min(vals):g} median={q(vals,.5):g} p75={q(vals,.75):g} p90={q(vals,.9):g} max={max(vals):g} mean={statistics.mean(vals):.1f} sum={sum(vals):g}")


def num(r, k):
    v = r.get(k)
    return None if v in (None, "") else float(v)


for r in rows:
    r["loc"] = (num(r, "lines_added") or 0) + (num(r, "lines_removed") or 0) if r.get("lines_added") else None
    r["types_other"] = {k: v for k, v in r["types"].items()}

print("epics", len(rows), "archived", sum(r["archived"] for r in rows))
print("types total", Counter(sum((Counter(r["types"]) for r in rows), Counter())))
dist("tickets", [r["tickets"] for r in rows])
dist("implement tickets", [r["implement"] for r in rows])
for t in ("verify", "code-review", "merge", "conflict-resolution", "research"):
    dist(f"type {t}", [r["types"].get(t, 0) for r in rows])
dist("fork tickets (has parent)", [r["forked_tickets"] for r in rows])
dist("review-fix tickets", [r["review_fix_tickets"] for r in rows])
dist("conflict tickets", [r["conflict_tickets"] for r in rows])
dist("expected ctx sum", [r["expected_ctx_sum"] for r in rows if r["implement"]])
dist("trunk commits", [r["trunk_commits"] for r in rows])
dist("files", [r["files"] for r in rows])
dist("lines added", [num(r, "lines_added") for r in rows])
dist("lines removed", [num(r, "lines_removed") for r in rows])
dist("lines total", [r["loc"] for r in rows])
dist("wall h (claim->merged)", [r["wall_h"] for r in rows])
dist("wall h (queued->merged)", [r["queued_wall_h"] for r in rows])
dist("cost", [num(r, "actual_cost") for r in rows])
dist("merge tickets", [r["merge_tickets"] for r in rows])
dist("merge manual", [r["merge_manual"] for r in rows])
print("merge ticket counts", sorted(Counter(r["merge_tickets"] for r in rows).items()))
print("null counts:", {k: sum(1 for r in rows if r.get(k) in (None, "")) for k in ("lines_added", "files", "wall_h", "trunk_commits", "actual_cost", "queued_wall_h")})
print("trunk_commits==0:", sum(1 for r in rows if r["trunk_commits"] == 0))
evc = Counter()
for r in rows:
    for k, v in r["events"].items():
        evc[k] += v
print("events", dict(evc))

# top 10 by tickets and by loc
for key in ("tickets", "loc", "implement", "expected_ctx_sum", "wall_h"):
    top = sorted(rows, key=lambda r: -(r[key] or 0))[:10]
    print("TOP10 by", key)
    for r in top:
        print(f"  {r['epic']:46} T={r['tickets']:3} I={r['implement']:3} ctx={r['expected_ctx_sum']:7} commits={r['trunk_commits']:3} files={r['files']} loc=+{r['lines_added']}/-{r['lines_removed']} wall={r['wall_h']}h merges={r['merge_tickets']} conf={r['conflict_tickets']} revfix={r['review_fix_tickets']}")


def ranks(v):
    s = sorted(range(len(v)), key=lambda i: v[i])
    rk = [0] * len(v)
    i = 0
    while i < len(s):
        j = i
        while j + 1 < len(s) and v[s[j + 1]] == v[s[i]]:
            j += 1
        for k in range(i, j + 1):
            rk[s[k]] = (i + j) / 2
        i = j + 1
    return rk


def spearman(x, y):
    n = len(x)
    rx, ry = ranks(x), ranks(y)
    mx, my = sum(rx) / n, sum(ry) / n
    cov = sum((a - mx) * (b - my) for a, b in zip(rx, ry))
    vx = sum((a - mx) ** 2 for a in rx)
    vy = sum((b - my) ** 2 for b in ry)
    return cov / (vx * vy) ** 0.5


print("SPEARMAN merge_tickets vs size")
for key in ("tickets", "implement", "expected_ctx_sum", "trunk_commits", "files", "loc", "wall_h"):
    pts = [(r[key], r["merge_tickets"]) for r in rows if r[key] is not None]
    print(f"  {key:18} rho={spearman([p[0] for p in pts], [p[1] for p in pts]):.2f} n={len(pts)}")

print("BUCKETS (merge tickets by size quartile)")
for key in ("tickets", "files", "wall_h"):
    pts = sorted([r for r in rows if r[key] is not None], key=lambda r: r[key])
    n = len(pts)
    for i in range(4):
        b = pts[i * n // 4:(i + 1) * n // 4]
        ms = [r["merge_tickets"] for r in b]
        print(f"  {key:8} Q{i+1} {key}={b[0][key]:g}..{b[-1][key]:g} n={len(b)} mean_merges={statistics.mean(ms):.2f} median={statistics.median(ms):g} share_with>=1={sum(1 for m in ms if m>=1)/len(ms):.0%} share>=2={sum(1 for m in ms if m>=2)/len(ms):.0%} mean_conflict={statistics.mean(r['conflict_tickets'] for r in b):.2f}")
print("FIXED BUCKETS tickets")
for lo, hi in ((0, 8), (9, 15), (16, 25), (26, 40), (41, 999)):
    b = [r for r in rows if lo <= r["tickets"] <= hi]
    if b:
        ms = [r["merge_tickets"] for r in b]
        print(f"  tickets {lo}-{hi}: n={len(b)} mean_merges={statistics.mean(ms):.2f} median={statistics.median(ms):g} max={max(ms)} share>=1={sum(1 for m in ms if m>=1)/len(b):.0%} share>=2={sum(1 for m in ms if m>=2)/len(b):.0%}")
print("FIXED BUCKETS wall_h")
for lo, hi in ((0, 2), (2, 5), (5, 12), (12, 24), (24, 1e9)):
    b = [r for r in rows if r["wall_h"] is not None and lo <= r["wall_h"] < hi]
    if b:
        ms = [r["merge_tickets"] for r in b]
        print(f"  wall {lo}-{hi}h: n={len(b)} mean_merges={statistics.mean(ms):.2f} median={statistics.median(ms):g} max={max(ms)} share>=1={sum(1 for m in ms if m>=1)/len(b):.0%}")
```
