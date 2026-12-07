# Why `gx-merge` runs got longer since late November

Researched Dec 7, 2026. Code and skills read at commit `f2730725c`. All figures come from the Claude transcripts under `~/.claude/projects`, deduplicated by message id and request id and priced with the table in `ralphloop/metrics/pricing.go`. No run was replayed. `token-ledger.json` was not used.

## Summary

- The extra cost sits in merges with conflicts. Merges with no conflicted file cost the same on both sides, $0.46 a run before Nov 28 and $0.41 after.
- Conflicts per merge went from 0.8 to 4.8 on average. Branches and the trunk's movement grew too.
- Two runs hold $19.2 of the $35.7 spent after Nov 28. They had 19 and 17 conflicted files.
- gx makes large merges more expensive. The server's wait loop never compacts a merge session, so the context grew to 527K and 362K tokens in those two runs.
- This is not the `gx-evolve` cause. Merge sessions read no run-log, `raw.log` or transcript, and the share of calls outside the branch's files did not grow.

## The figures in the ticket

| Window | Runs | Mean $ | Median $ | Mean turns |
| --- | --- | --- | --- | --- |
| Nov 14 to 21 | 17 | 0.42 | 0.32 | 24 |
| Nov 14 to 27 | 29 | 0.51 | 0.32 | 29 |
| Nov 28 to Dec 7 | 16 | 2.23 | 1.22 | 68 |
| Nov 28 to Dec 4 | 11 | 2.08 | 0.69 | 60 |
| Dec 5 to Dec 7 | 5 | 2.55 | 1.76 | 87 |

The ticket's $0.50 and 30 turns match Nov 14 to 27. Its $2.55 and 87 turns match the five runs of Dec 5 and 6, not all runs from Nov 28. Without the two largest runs, the mean after Nov 28 is $1.18.

## The day the step starts

| Day | Runs | Median $ | Mean $ | Median turns |
| --- | --- | --- | --- | --- |
| Nov 14 | 3 | 0.32 | 0.33 | 26 |
| Nov 15 | 7 | 0.37 | 0.36 | 26 |
| Nov 16 | 3 | 0.25 | 0.24 | 21 |
| Nov 17 | 1 | 1.61 | 1.61 | 55 |
| Nov 18 | 1 | 0.29 | 0.29 | 20 |
| Nov 19 | 2 | 0.53 | 0.53 | 28 |
| Nov 23 | 1 | 0.23 | 0.23 | 18 |
| Nov 24 | 5 | 0.22 | 0.68 | 14 |
| Nov 25 | 4 | 0.45 | 0.55 | 33 |
| Nov 26 | 2 | 0.84 | 0.84 | 37 |
| Nov 28 | 3 | 2.15 | 4.69 | 66 |
| Nov 29 | 2 | 0.54 | 0.54 | 28 |
| Dec 1 | 1 | 2.12 | 2.12 | 70 |
| Dec 2 | 3 | 2.12 | 1.68 | 79 |
| Dec 3 | 2 | 0.31 | 0.31 | 19 |
| Dec 5 | 4 | 2.03 | 3.03 | 79 |
| Dec 6 | 1 | 0.66 | 0.66 | 43 |

The first day of the higher level is Nov 28. It is not a clean step. Cheap merges continue after it (Nov 29, Dec 3), and single expensive merges happened before it (Nov 17 $1.61, Nov 24 $2.06). The first very large run started on Nov 28 at 20:25 (`693da24d`, $11.27).

## Per run on each side

| Per run | Nov 14 to 21 | Nov 28 on |
| --- | --- | --- |
| Main session: $ | 0.42 | 1.82 |
| Main session: turns | 24.8 | 55.2 |
| Main session: tool calls | 29.6 | 110.9 |
| Main session: `rg` or `grep` calls | 7.3 | 15.7 |
| Subagents: count | 0 | 0.81 |
| Subagents: $ | 0 | 0.41 |
| Subagents: turns | 0 | 13.5 |
| Subagents: tool calls | 0 | 28.3 |
| Subagents: `rg` or `grep` calls | 0 | 10.4 |
| `gx check` result sets read | 1.4 | 3.2 |

All subagents after Nov 28 are test triage helpers, plus one size guard fixer ($1.20 in `9f73c212`). The skill already asked for a triage subagent before Nov 28 (`git show e6ac64258:skills/gx-merge/SKILL.md`), and sessions rarely launched one then. I found no cause for that change.

## What the turns go to

Tool calls per run, main session and subagents together.

| Kind of call | Nov 14 to 21 | Nov 28 on |
| --- | --- | --- |
| Edit or write a file | 6.7 | 34.3 |
| Rebase, add, status, commit, `gx brief conflicts` | 5.9 | 27.0 |
| Targeted test or build | 2.4 | 16.0 |
| Read files the branch or the conflicts touch | 2.2 | 10.9 |
| `git log`, `show`, `diff` | 2.0 | 10.7 |
| Read or search other source, repo-wide search | 2.0 | 10.1 |
| Tickets and follow-ups | 3.6 | 8.8 |
| Wait for a check and read its log | 1.7 | 7.6 |
| Skills and docs | 0.4 | 4.0 |
| `gx check` | 0.9 | 3.3 |

Where the money went in four large runs after Nov 28 (main session, running total at the milestone):

| Run | Conflicted files | Milestones |
| --- | --- | --- |
| `693da24d`, $10.60 | 19 | The rebase took turns 3 to 138 and reached $5.41, context 41K to 397K. Checks and two questions followed, ending at 527K. |
| `9f73c212`, $5.50 | 17 | First rebase done by turn 17 ($0.30). After a question, a second rebase took turns 58 to 135, $1.53 to $4.90, context 171K to 344K. |
| `b4ef0240`, $2.81 | 14 | The rebase reached $1.97 at turn 66, context 196K. |
| `5c8421c3`, $1.50 | 2 | The rebase reached $0.48 at turn 23. Four check rounds took the rest. |

The skill says to resolve conflicts "inline", in the same context, not in a subagent (`skills/gx-merge/SKILL.md`, Step 3). A rebase replays each branch commit, so one merge can stop on conflicts many times. Stops with a conflict went from 1.0 to 5.9 a run.

## Context size and compaction

- Cost per turn went from $0.017 to $0.032. The median peak context of the main session went from 58K to 118K.
- After Nov 28, 8 of 16 runs passed 130K. Turns above 130K cost $19.0 of $35.7. Cache reads of the part above 130K alone cost $5.3.
- No merge transcript in either window has a compaction boundary.
- The code explains this. The server launches a ticket and waits with `ralphloop.WaitIterationFinished` (`server/sched/run.go`). Its `guardTick` runs the model guard, the long ticket guard and the context cap only (`ralphloop/lifecycle.go`, around lines 377 to 388). `NewContextCap` returns nil for a ticket that is neither verify nor implement (`ralphloop/supervise/contextcap.go`).
- The smart zone compaction at 130K (`recovery.checkAndRecover`) runs only inside `supervise.WaitForFinish`, which the ralph loop's conflict and finish steps call. So a server-run merge session has no context ceiling.

Questions add to this. After Nov 28 the work after a run's first `gx tickets ask` cost $0.65 a run, against $0.14 before. That figure includes real work done after the answer. Two cache rewrites after a pause of over one hour cost $2.2 together.

## Conflicts and cost at the same conflict count

| | Before Nov 28 | Nov 28 on |
| --- | --- | --- |
| Conflicted files per merge, mean / median | 0.8 / 0 | 4.8 / 1 |
| Merges with no conflict | 18 of 29 | 6 of 16 |
| Merges with 5 or more conflicted files | 0 | 4 |

| Band | Side | Runs | Mean $ | Median $ | Median turns | Median branch commits |
| --- | --- | --- | --- | --- | --- | --- |
| 0 conflicts | before | 18 | 0.46 | 0.23 | 17 | 26 |
| 0 conflicts | after | 6 | 0.41 | 0.44 | 27 | 26 |
| 1 to 4 | before | 11 | 0.59 | 0.50 | 35 | 37 |
| 1 to 4 | after | 6 | 1.58 | 2.12 | 68 | 107 |
| 5 or more | after | 4 | 5.93 | 5.35 | 154 | 94 |

- At 0 conflicts there is no step, even when a check failed ($0.59 before, $0.56 after).
- At 1 to 4 conflicts the later runs cost more. Their branches are about three times longer and they had more failed check rounds (2.2 against 1.8 in the runs with a failure). With under 50 branch commits the two sides are close ($0.67 and $0.86, 8 and 3 runs).
- 5 or more conflicts has no earlier run to compare with.
- A linear fit of cost on conflicted files, failed test rounds and failed guard rounds, made on Nov 14 to 27, predicts $11.7 for the later runs. They cost $35.7. Conflicts were small in the fit's data, so it says little about large merges.

Why conflicts grew:

| Median per merge | Before Nov 28 | Nov 28 on |
| --- | --- | --- |
| Branch commits | 27 | 50 |
| Branch code lines changed | 7,300 | 12,000 |
| Trunk commits since the branch's first commit | 8 | 20 |

The three merges where the trunk had moved 150 commits or more averaged 17.3 conflicted files and $6.97. Files that conflicted more than once after Nov 28 include `.ai/fixture-knobs.md`, `playwrightguard/budget_test.go`, `webui/e2e/CATALOG.md`, `testutil/gxfixture/limits.go`, `migrations/steps.go` and `webui/src/generated/server.ts`.

## Reads outside the merge's files

| Per run | Before Nov 28 | Nov 28 on |
| --- | --- | --- |
| Read or search calls on other source, or repo-wide | 3.4 | 11.4 |
| Text those calls returned | 6K chars | 41K chars |
| `run-log.jsonl`, `raw.log` or transcript reads | 0 | 0 |

As a share of all tool calls these were about 9% before and 8% after. The one hit for "run-log" is a Go source file with that name. The searches looked for the code of failing tests and their helpers, symbols moved by a size guard fix, guard limits, and lines in `gx brief` test logs.

## Instructions, Claude Code version and model

Commits to `skills/gx-merge` near the step:

| Commit | When | Change |
| --- | --- | --- |
| `b26aeed4b` | Nov 27 10:51 | Summary written with `gx tickets summary add`. |
| `7170dff49` | Nov 27 11:14 | Tests are skipped while guards fail. |
| `d84df7471` | Nov 28 14:01 | The agent fixes the branch's own guard and test failures without asking, whatever the size. |
| `0bb8a2e78` | Nov 28 19:45 | It may run a regenerate command that a failing test names. |
| `cf07109f4`, `9c7646bee`, `55958588f`, `510cc4070` | Dec 1 to 6 | Target guard failures, one flake rule, and narrower reruns after a fix. |

The loaded skill text grew from 10.1K to 15.0K characters. `d84df7471` moves fix work into the merge session. The zero-conflict runs show no cost step after it, so it is not the main cause. It may add cost inside large merges, which this data cannot separate. `d66f54c17` (Nov 28 19:46) added hunk sizes to `gx brief conflicts`. The merge prompt is still `gx-merge --ticket` (`ralphloop/agent/agent.go`).

The model is `claude-sonnet-5-5` for every main session and subagent on both sides. Claude Code was 2.1.319 to 2.1.332 before Nov 28 and 2.1.332 to 2.1.334 after. 2.1.332 first ran on Nov 26.

## Comparison with the gx-evolve cause

The `gx-evolve` helpers searched outside their digests with no skill, model or version change. Merge does not show this. Its sessions read no run history, and their outside reads grew in step with all other calls. Its growth follows the size of the input and the context that each turn resends.

## Verdict on A2 and candidate fixes

A2 holds in part. The trigger of the step is more and bigger conflicts on longer branches, which a merge skill cannot prevent. gx does control how much each conflict costs: the merge session has no context ceiling, and the skill keeps all resolution in that one context. No data here shows that a skill text or prompt change caused the step.

Candidate fixes, none picked:

- Give merge sessions a context ceiling in the server's wait loop: compact, or hand off to a fresh session.
- Resolve conflicts in subagents, one per stop or per batch, so their reads do not stay in the main context.
- Resolve each conflict once: merge the trunk into the branch, or squash before the rebase, or turn on `git rerere`. Not measured here.
- Bring the trunk into long epic branches earlier, or keep epics smaller.
- Reduce conflicts in shared list files (catalogs, budgets, generated types) with generation or a merge driver.
- Cut large git and file output during resolution.
- After a question, relaunch with the handoff instead of resuming a large context.

## Limits

- 16 runs after Nov 28, and two of them hold 54% of the spend.
- Conflicted files come from `CONFLICT` lines in the main session's tool output. Output that a pipe cut off is not counted.
- Branch size counts all commits of the epic before the run start, so a relaunched merge counts them again.
- The call categories are pattern matches on the command text. A compound command lands in one category.
- The `gx-resolving-merge-conflicts` sessions that ralph loop starts for a ticket's cherry-pick are not merge tickets and are not counted.

## Probe commands

All scripts read local files and `git` only. The find, dedupe and price code is not copied here. `load.py` runs it from the "Probe commands" section of the code review findings. Write each script below into `$SCRATCH` with a file write.

```sh
SCRATCH=/path/to/your/scratchpad
REPO=/path/to/a/gx/worktree
git -C "$REPO" show research/code-review-cost-cause:docs/research/usage-cost-watch-review-merge-cost-code-review-cause.md > "$SCRATCH/cr.md"
cd "$SCRATCH"
python3 -I load.py cr.md find_sessions.py sessions.tsv
python3 -I load.py cr.md kinds.py sessions.tsv
python3 -I load.py cr.md build.py sessions.tsv gx-merge m.pickle
python3 -I load.py cr.md overview.py m.pickle
python3 -I load.py cr.md figures.py m.pickle 2026-11-14..2026-11-22 2026-11-14..2026-11-28 2026-11-28..2026-12-08 2026-11-28..2026-12-05 2026-12-05..2026-12-08
python3 -I load.py cr.md mfull.py m.pickle "$REPO"      # writes mdata.pickle
python3 -I load.py cr.md magg.py
python3 -I load.py cr.md mparts.py
python3 -I load.py cr.md mconf.py m.pickle "$REPO"
python3 -I load.py cr.md mctx.py m.pickle
python3 -I load.py cr.md miles.py m.pickle 693da24d 9f73c212 b4ef0240 5c8421c3
python3 -I load.py cr.md mout.py search-other-source,read-other-source,search-repo-wide after 5
python3 -I load.py cr.md mout.py search-other-source,read-other-source,search-repo-wide before 4
python3 -I load.py cr.md mout.py run-log,raw.log,transcript after 1
git -C "$REPO" log --since=2026-11-08 --format='%h %ad %s' --date=format:'%m-%d %H:%M' -- skills/gx-merge skills/gx-resolving-merge-conflicts
git -C "$REPO" log -p -U0 --since=2026-11-27 --until=2026-11-29 -- skills/gx-merge/SKILL.md
rg -n 'checkAndRecover|guardTick|NewContextCap|WaitIterationFinished|supervise\.WaitForFinish' "$REPO/ralphloop" "$REPO/server"
```

The check on compaction boundaries is in `mparts.py` (`compact`).

### load.py

```python
"""load.py SAVED_FINDINGS.md SCRIPT [ARGS...]: run a script held in a findings file's code blocks,
or a local script that imports its lib and roles."""
import sys, re, types

doc = open(sys.argv[1]).read()
blocks = {}
for sec in re.split(r"^### ", doc, flags=re.M)[1:]:
    title, body = sec.split("\n", 1)
    names = re.findall(r"[\w]+\.py", title)
    code = re.findall(r"^```python\n(.*?)^```", body, re.M | re.S)
    blocks.update(zip(names, code))
for mod in ("lib", "roles"):
    m = types.ModuleType(mod)
    m.__file__ = __file__
    sys.modules[mod] = m
    exec(compile(blocks[mod + ".py"], mod + ".py", "exec"), m.__dict__)
name = sys.argv[2]
sys.argv = [name] + sys.argv[3:]
code = blocks[name] if name in blocks else open(name).read()
exec(compile(code, name, "exec"), {"__name__": "__main__", "__file__": __file__})
```

### mfull.py

```python
"""mfull.py m.pickle REPO: conflicts, check failures and call categories per run."""
import sys, re, pickle, collections, subprocess, calendar, time, statistics as S
import lib, roles

runs = [r for r in pickle.load(open(sys.argv[1], "rb")) if r["start"] >= "2026-11-14"]
git = lambda *a: subprocess.run(["git", "-C", sys.argv[2], *a], capture_output=True, text=True).stdout
log = [l.split(" ", 2) for l in git("log", "--all", "--format=%H %at %s").splitlines()]
DOC = re.compile(r"\.(md|snap|sum|lock)$|(^|/)(testdata|fixtures?|docs)/|lock\.(yaml|json)$")
CONF = re.compile(r"CONFLICT \([^)]*\): (?:Merge conflict in (\S+)|(\S+) deleted in)")
SUMM = re.compile(r"(/\S+/check/[\d.T]+)/summary\.txt(.*?)(?=\n[^\n]*log:|\n\n|\Z)", re.S)
FAIL = re.compile(r"^(?:\d+\t)?fail\s+(\w+)", re.M)
data = []
for r in runs:
    agents = [r["main"]] + r["subs"]
    d = dict(start=r["start"], id=r["path"].split("/")[-1][:8], per="before" if r["start"] < "2026-11-28" else "after")
    d["cost"] = sum(a["cost"] for a in agents)
    d["turns"] = sum(a["turns"] for a in agents)
    d["main"] = [r["main"]["cost"], r["main"]["turns"], len(r["main"]["tools"]), sum(map(lib.is_search, r["main"]["tools"]))]
    d["sub"] = [sum(a["cost"] for a in r["subs"]), sum(a["turns"] for a in r["subs"]), sum(len(a["tools"]) for a in r["subs"]),
                sum(lib.is_search(t) for a in r["subs"] for t in a["tools"])]
    d["nsub"] = len(r["subs"])
    conf, fails = set(), {}
    for t in r["main"]["tools"]:
        if re.search(r"git\b.*(rebase|merge)|brief conflicts", lib.tool_text(t)):
            conf |= {a or b for a, b in CONF.findall(t["result"])}
        for path, body in SUMM.findall(t["result"]):
            fails[path] = set(FAIL.findall(body))
    d["conf"] = len(conf)
    d["checkruns"] = len(fails)
    d["failkinds"] = collections.Counter(k for v in fails.values() for k in v)
    d["asked"] = any(re.search(r"gx tickets ask\b", lib.tool_text(t)) for t in r["main"]["tools"])
    first = r["main"]["users"][0] if r["main"]["users"] else ""
    m = re.search(r"--ticket\s+gx:([\w.-]+)/", first)
    d["epic"] = m.group(1) if m else ""
    skill = next((u for u in r["main"]["users"] if "Base directory for this skill" in u), "")
    d["skill"] = len(re.sub(r"ARGUMENTS:.*", "", skill, flags=re.S))
    start = calendar.timegm(time.strptime(r["start"][:19], "%Y-%m-%dT%H:%M:%S"))
    uniq = {s: h for h, at, s in log if m and s.startswith(d["epic"] + "/") and int(at) <= start}
    files, code = set(), 0
    if uniq:
        for l in git("show", "--numstat", "--no-renames", "--format=", *uniq.values()).splitlines():
            if l:
                a, x, p = l.split("\t")
                files.add(p)
                if a != "-" and not DOC.search(p):
                    code += int(a) + int(x)
    d["commits"], d["code"] = len(uniq), code
    touched = files | conf
    cats, chars = collections.Counter(), collections.Counter()
    for who, a in [("main", r["main"])] + [("sub", s) for s in r["subs"]]:
        for t in a["tools"]:
            x, n = lib.tool_text(t), t["name"]
            if n in ("Yield", "TaskStop", "Monitor", "TaskOutput") or re.search(r"tasks/\w+\.output|/gx/check/", x):
                c = "check wait+log"
            elif re.search(r"git\b[^\n]*\b(rebase|add|status|merge-base|checkout-index|merge-file|commit)\b|brief conflicts", x) and n == "Bash":
                c = "git rebase/commit ops"
            elif re.search(r"(^|[;&|]\s*)gx check\b", x, re.M):
                c = "gx check"
            elif re.search(r"gx brief|\bgo test\b|\bvitest\b|playwright test|\bgo (build|vet)\b|gofmt|\btsc\b", x) and n == "Bash":
                c = "targeted test/build"
            elif re.search(r"gx tickets", x):
                c = "tickets/follow-ups"
            elif n in ("Edit", "Write"):
                c = "edit/write"
            else:
                c = roles.category(t, touched if files else None, set())
            cats[(who, c)] += 1
            chars[(who, c)] += t["rchars"] / 1000
    d["cats"], d["chars"] = cats, chars
    d["calls"] = [(who, t) for who, a in [("main", r["main"])] + [("sub", s) for s in r["subs"]] for t in a["tools"]]
    d["touched"] = touched
    data.append(d)
pickle.dump(data, open("mdata.pickle", "wb"))
for d in data:
    print(d["start"][5:16], d["id"], "$%5.2f conf %2d chk %d fail %s ask %d code %5d com %3d skill %5d" % (
        d["cost"], d["conf"], d["checkruns"], ",".join("%s:%d" % kv for kv in sorted(d["failkinds"].items())) or "-", d["asked"], d["code"], d["commits"], d["skill"]))
```

### magg.py

```python
"""magg.py: aggregate mdata.pickle."""
import pickle, collections, statistics as S

data = pickle.load(open("mdata.pickle", "rb"))
W = (("Nov14-21", "2026-11-14", "2026-11-22"), ("Nov14-27", "2026-11-14", "2026-11-28"), ("Nov28-Dec7", "2026-11-28", "2026-12-08"))
mean = lambda L: sum(L) / len(L) if L else 0
for name, lo, hi in W:
    L = [d for d in data if lo <= d["start"][:10] < hi]
    n = len(L)
    print("\n##", name, "n", n, "cost mean %.2f median %.2f" % (mean([d["cost"] for d in L]), S.median(d["cost"] for d in L)))
    for who in ("main", "sub"):
        print(who, "per run: $%.2f turns %.1f tools %.1f search %.1f" % tuple(mean([d[who][i] for d in L]) for i in range(4)))
    print("subs/run %.2f conf mean %.1f median %d, zero %d, 5+ %d" % (mean([d["nsub"] for d in L]), mean([d["conf"] for d in L]), S.median(d["conf"] for d in L), sum(not d["conf"] for d in L), sum(d["conf"] >= 5 for d in L)))
    print("commits median %d code median %d | check runs %.1f, asked %d" % (S.median(d["commits"] for d in L), S.median(d["code"] for d in L), mean([d["checkruns"] for d in L]), sum(d["asked"] for d in L)))
    for who in ("main", "sub"):
        c, ch = collections.Counter(), collections.Counter()
        for d in L:
            c.update({k[1]: v for k, v in d["cats"].items() if k[0] == who})
            ch.update({k[1]: v for k, v in d["chars"].items() if k[0] == who})
        print(who, "calls/run (Kchars/run):", "; ".join("%s %.1f (%.0f)" % (k, v / n, ch[k] / n) for k, v in c.most_common()))
print("\n## matched")
for lbl, f in (("conf 0", lambda d: d["conf"] == 0), ("conf 1-4", lambda d: 1 <= d["conf"] <= 4), ("conf 5+", lambda d: d["conf"] >= 5),
               ("conf 0, green", lambda d: d["conf"] == 0 and not d["failkinds"]), ("conf 0, failed", lambda d: d["conf"] == 0 and d["failkinds"]),
               ("conf 1-4, green", lambda d: 1 <= d["conf"] <= 4 and not d["failkinds"]), ("conf 1-4, failed", lambda d: 1 <= d["conf"] <= 4 and d["failkinds"])):
    for per in ("before", "after"):
        L = [d for d in data if d["per"] == per and f(d)]
        if L:
            print("%-18s %-6s n=%2d cost mean %.2f median %.2f turns %d | commits %d failed rounds %.1f subs %.1f" % (
                lbl, per, len(L), mean([d["cost"] for d in L]), S.median(d["cost"] for d in L), S.median(d["turns"] for d in L),
                S.median(d["commits"] for d in L), mean([max(d["failkinds"].values(), default=0) for d in L]), mean([d["nsub"] for d in L])))


def solve(X, y):
    k = len(X[0])
    M = [[sum(r[i] * r[j] for r in X) for j in range(k)] + [sum(r[i] * v for r, v in zip(X, y))] for i in range(k)]
    for i in range(k):
        for j in range(i + 1, k):
            g = M[j][i] / M[i][i]
            M[j] = [a - g * b for a, b in zip(M[j], M[i])]
    w = [0] * k
    for i in reversed(range(k)):
        w[i] = (M[i][k] - sum(M[i][j] * w[j] for j in range(i + 1, k))) / M[i][i]
    return w


x = lambda d: [1, d["conf"], d["failkinds"]["test"], d["failkinds"]["guards"]]
B = [d for d in data if d["per"] == "before"]
w = solve([x(d) for d in B], [d["cost"] for d in B])
print("\nfit on before: %.2f + %.2f conf + %.2f test + %.2f guards" % tuple(w))
for per in ("before", "after"):
    L = [d for d in data if d["per"] == per]
    print(" ", per, "actual %.1f predicted %.1f" % (sum(d["cost"] for d in L), sum(sum(a * b for a, b in zip(w, x(d))) for d in L)))
rest = [d["cost"] for d in data if d["per"] == "after" and d["cost"] <= 5]
print("after, runs of $5 or less: mean %.2f (n=%d)" % (mean(rest), len(rest)))
```

### mparts.py

```python
"""mparts.py: price parts, peak context, compactions, cost after the first question."""
import pickle, re, collections, statistics as S
import lib

data = {d["id"]: d for d in pickle.load(open("mdata.pickle", "rb"))}
rows = []
for r in pickle.load(open("m.pickle", "rb")):
    d = data.get(r["path"].split("/")[-1][:8])
    if not d:
        continue
    m = r["main"]
    byid = {t["id"]: t for t in m["tools"]}
    asked, after = False, [0.0, 0]
    for turn in m["turn_list"]:
        if asked and turn["cost"]:
            after[0] += turn["cost"]
            after[1] += 1
        if any(re.search(r"gx tickets ask\b", lib.tool_text(byid[i])) for i in turn["tools"] if i in byid):
            asked = True
    compact = sum(1 for i, x in lib.rows(r["path"]) if x.get("isCompactSummary") or x.get("subtype") == "compact_boundary")
    d.update(after=after, peak=max((t["ctx"] for t in m["turn_list"]), default=0), compact=compact)
    rows.append(d)
mean = lambda L: sum(L) / len(L) if L else 0
for per in ("before", "after"):
    L = [d for d in rows if d["per"] == per]
    print(per, "$/turn %.3f" % (sum(d["cost"] for d in L) / sum(d["turns"] for d in L)),
          "| peak median %dk" % (S.median(d["peak"] for d in L) / 1000), "compactions", sum(d["compact"] for d in L),
          "| after first question $%.2f/run turns %.1f" % (mean([d["after"][0] for d in L]), mean([d["after"][1] for d in L])))
for lo, hi in ((0, 50), (50, 10 ** 9)):
    for per in ("before", "after"):
        L = [d for d in rows if d["per"] == per and d["conf"] and lo <= d["commits"] < hi]
        if L:
            print("conflict runs, commits", lo, hi, per, "n=%d mean %.2f median %.2f" % (len(L), mean([d["cost"] for d in L]), S.median(d["cost"] for d in L)))
```

### mconf.py

```python
"""mconf.py m.pickle REPO: conflicted files, conflict stops, trunk movement."""
import sys, re, pickle, collections, subprocess, calendar, time, statistics as S
import lib

data = {d["id"]: d for d in pickle.load(open("mdata.pickle", "rb"))}
git = lambda *a: subprocess.run(["git", "-C", sys.argv[2], *a], capture_output=True, text=True).stdout
main = [(int(c), s) for c, s in (l.split(" ", 1) for l in git("log", "main", "--format=%ct %s").splitlines())]
every = [(int(a), s) for a, s in (l.split(" ", 1) for l in git("log", "--all", "--format=%at %s").splitlines())]
CONF = re.compile(r"CONFLICT \([^)]*\): (?:Merge conflict in (\S+)|(\S+) deleted in)")
files, rows = collections.Counter(), collections.defaultdict(list)
for r in pickle.load(open(sys.argv[1], "rb")):
    d = data.get(r["path"].split("/")[-1][:8])
    if not d:
        continue
    stops, conf = 0, set()
    for t in r["main"]["tools"]:
        if re.search(r"git\b.*(rebase|merge)", lib.tool_text(t)):
            f = {a or b for a, b in CONF.findall(t["result"])}
            stops += bool(f)
            conf |= f
    if d["per"] == "after":
        files.update(conf)
    start = calendar.timegm(time.strptime(r["start"][:19], "%Y-%m-%dT%H:%M:%S"))
    own = [a for a, s in every if d["epic"] and s.startswith(d["epic"] + "/") and a <= start]
    if own:
        first = min(own)
        moved = sum(1 for c, s in main if first < c <= start and not s.startswith(d["epic"]))
        rows[d["per"]].append((d["conf"], stops, moved, d["commits"], d["cost"]))
print(files.most_common(8))
for per in ("before", "after"):
    L = rows[per]
    print(per, "n=%d trunk commits median %d, branch commits median %d, mean stops %.1f" % (
        len(L), S.median(x[2] for x in L), S.median(x[3] for x in L), sum(x[1] for x in L) / len(L)))
for lo, hi in ((0, 60), (60, 150), (150, 10 ** 9)):
    for per in ("before", "after"):
        L = [x for x in rows[per] if lo <= x[2] < hi]
        if L:
            print(" moved", lo, hi, per, "n=%d conflicted %.1f cost %.2f" % (len(L), sum(x[0] for x in L) / len(L), sum(x[4] for x in L) / len(L)))
```

### mctx.py

```python
"""mctx.py m.pickle: cost of turns above 130K, and large cache rewrites after a pause."""
import sys, pickle, datetime as D
import lib

for per, lo, hi in (("before", "2026-11-14", "2026-11-28"), ("after", "2026-11-28", "2026-12-08")):
    total = over = excess = gapcost = 0.0
    nover = nrun = gaps = 0
    for r in pickle.load(open(sys.argv[1], "rb")):
        if not lo <= r["start"][:10] < hi:
            continue
        nrun += 1
        total += r["main"]["cost"] + sum(s["cost"] for s in r["subs"])
        hit = False
        for t in r["main"]["turn_list"]:
            if t["ctx"] > 130000:
                over += t["cost"]
                excess += (t["ctx"] - 130000) * 0.10 / 1e6
                hit = True
        nover += hit
        seen, last = set(), None
        for i, d in lib.rows(r["path"]):
            m = d.get("message") or {}
            if d.get("type") != "assistant" or not m.get("usage"):
                continue
            key = (m.get("id"), d.get("requestId"))
            now = D.datetime.fromisoformat(d["timestamp"].replace("Z", "+00:00"))
            if key not in seen:
                seen.add(key)
                p = lib.cost_parts(m.get("model"), m["usage"])
                if last and (now - last).total_seconds() > 3600 and p["write"] > 0.2:
                    gaps += 1
                    gapcost += p["write"]
            last = now
    print(per, "runs", nrun, "over 130K:", nover, "| $%.1f of $%.1f; reads above 130K $%.1f" % (over, total, excess),
          "| rewrites after 1h: %d $%.1f" % (gaps, gapcost))
```

### miles.py and mout.py

```python
"""miles.py m.pickle SESSIONPREFIX...: milestones of a run with running cost and context size."""
import sys, pickle, re
import lib

PAT = re.compile(r"git (-C \S+ )?rebase (?!--continue)|gx check --since|gx tickets (ask|set \S+ --iteration-status|summary add)")
for r in pickle.load(open(sys.argv[1], "rb")):
    pre = r["path"].split("/")[-1][:8]
    if pre not in sys.argv[2:]:
        continue
    byid = {t["id"]: t for t in r["main"]["tools"]}
    run, n = 0.0, 0
    print("==", pre)
    for turn in r["main"]["turn_list"]:
        run += turn["cost"]
        n += bool(turn["cost"])
        for i in turn["tools"]:
            t = byid.get(i)
            if not t:
                continue
            x = lib.tool_text(t).replace("\n", " ")
            done = "Successfully rebased" in t["result"]
            hit = PAT.search(x)
            if hit or done:
                print("  turn %3d $%5.2f ctx %3dk %s%s" % (n, run, turn["ctx"] / 1000, hit.group(0) if hit else x[:50], "  [rebase done]" if done else ""))
    print("  end turn", n, "$%.2f" % run)
```

```python
"""mout.py CATEGORIES PERIOD EVERY: count and sample calls of a category."""
import sys, re, pickle, collections
import lib, roles

data = pickle.load(open("mdata.pickle", "rb"))
cats, per, every = sys.argv[1].split(","), sys.argv[2], int(sys.argv[3])
found, chars = [], 0
for d in data:
    if d["per"] != per or not d["epic"]:
        continue
    for who, t in d["calls"]:
        x = lib.tool_text(t)
        c = roles.category(t, d["touched"] or None, set())
        if c in ("run-log", "raw.log", "transcript") and not re.search(r"run-log|raw\.log|\.jsonl", x):
            continue
        if c in cats and not re.search(r"gx brief|gx check|gx tickets|go test|tasks/\w+\.output|/gx/check/|git [^\n]*(rebase|add)\b", x):
            found.append((d["id"], who, c, t["rchars"], re.sub(r"/Users/[\w.-]+/dev/gx/[\w.-]+/", "", x.replace("\n", " "))[:130]))
            chars += t["rchars"]
n = sum(d["per"] == per for d in data)
print(len(found), "calls", "%.1f per run" % (len(found) / n), "%.0f Kchars per run" % (chars / 1000 / n))
for f in found[::every]:
    print(*f)
```
