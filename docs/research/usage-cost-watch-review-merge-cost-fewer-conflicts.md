# Fewer or cheaper merge conflicts: six ideas measured

Researched Dec 7, 2026. Code and skills read at commit `f2730725c`. Costs come from the Claude `gx-merge` transcripts from Nov 28 onward (16 merges, $35.7, 10 with conflicts), deduplicated and priced as in `research/merge-cost-cause`. Conflicts come from replaying the 10 conflicted rebases with `git merge-tree` in a throwaway clone. No Agent run was replayed.

## Summary

Ranked by estimated saving over these 16 merges (about 10 days), on top of the "Merge cost fixes" decision. No idea is picked.

| Rank | Idea | Estimated saving | Confidence |
| --- | --- | --- | --- |
| 1 | 4. Resolve each conflict once | about $8 of $32 (range $6 to $11), about $5 without two one-off rewraps | conflict counts are exact, prices are a model |
| 2 | 3. Fewer conflicts in shared files | $5 on the past data, but only $1.6 is likely to come back, $0.6 after idea 4 | same |
| 3 | 5. Less git and file output | at most $1.4 | upper bound |
| 4 | 6. Fresh session after a question | at most about $0.3 | model |
| 5 | 2. Bring `main` in earlier | about $0.4 with idea 4, unknown without it | simulation with an assumption |
| 6 | 1. Smaller epics | unknown, probably none | no direct data |

Two facts change the picture:

- `git rerere` is already on for this repo. It recorded 125 resolutions in these merges and reused none.
- On this model the "Merge cost fixes" split saves only $3.4 of $35.7 on these merges, because each of the 94 stops starts a subagent. The model assumes $0.07 of fixed cost per stop. It is not measured.

## Baseline and method

**Today.** The 16 merges cost $35.7. Turns between a conflicted stop and the end of the rebase cost $13.3 of it.

**The "07" baseline.** All savings are on top of the decision in ticket "Merge cost fixes" (a new subagent per rebase stop, check fixes in subagents). I modelled it from the transcripts:

- Output and cache writes stay as they were.
- A conflict turn reads a context of 20K tokens plus what was added since its stop began.
- Other main turns read at most 60K tokens.
- Each stop adds $0.07: about 20K tokens of subagent start (measured first turns are 17K or 30K) and the main session's launch and continue turns.

This gives $32.4 in total, $14.4 of it for conflicts, of which $6.6 is the fixed cost of the stops. The rest of the conflict cost is $0.048 per conflict hunk. So a removed stop is worth $0.07 and a removed hunk $0.048. With $0.04 or $0.10 per stop the figures move by about 30%.

**Replay.** For each branch commit, `git merge-tree` applied it onto the real previous rebased commit, so the Agent's own resolutions carry forward. The replayed stop count matches the transcript in 9 of 10 merges. The tenth (`9f73c212`) rebased twice, and the replay covers 21 of its 24 stops.

| Over the 10 conflicted merges | Stops | File conflicts | Hunks |
| --- | --- | --- | --- |
| Rebase, commit by commit (what happened) | 91 | 131 | 164 |
| One three-way merge of the two tips | 10 | 75 | 105 |

## Idea 4: resolve each conflict once

**How often.** 8 of 16 merges stopped more than once. 94 stops were seen, against 10 with one merge. A file often conflicts again at a later commit: 131 file conflicts for 75 files. Cost at stake is the conflict phase, $13.3 today and $14.4 on the 07 baseline.

**Saving.** 81 fewer stops and 59 fewer hunks, about $8.5 of $32.4. Without the two rewrapped documents (see idea 3), about $5.2: 55 fewer stops and 28 fewer hunks. The saving on today's skill, without the 07 split, is unknown.

The four ways to do it:

| Way | Effect on these merges | What is lost or can go wrong |
| --- | --- | --- |
| Squash, then rebase | one stop per merge | Per-ticket commits and their `Ralph-Loop-Ticket` trailers. `ralphloop/merge/merged.go`, `merge/reflog.go`, `gx tickets review` split, `gx evolve` inputs and `tickets/epicname` read them. |
| Merge `main` into the branch | one stop per merge | History is no longer linear. A fast-forward to a "merge main into epic" commit makes the epic side `main`'s first parent. `git/history/prrange.go` and diffs with `--diff-merges=first-parent` read first parents. |
| `git rerere` | none | Already on (`rerere.enabled` in the Person's git config, not set by gx). 126 preimages, 125 resolutions, 0 reuses. Each commit's conflict differs from the last, so there is nothing to match. |
| Resolve one merge, then rebase with `-X theirs` and add one resolution commit | one agent stop per merge, all commits kept | Commits in between can hold the branch's version of a conflicted hunk, so they may not build, and a ticket's diff on `main` may seem to undo a `main` line that the last commit restores. |

The last way was checked in the clone. Over the 10 merges, `-X theirs` left 3 commits that still stop, all modify/delete. Their version can be taken from the resolved merge without an Agent. Before the resolution commit, the replayed tree differed from the one-merge tree only in conflicted files (0 files outside them).

**What gx would change.** The correct form is a gx command, because the order of git steps must not depend on the Agent:

1. Merge `target` into a detached copy of the branch. A subagent resolves it. This is a throwaway commit M.
2. `git rebase -X theirs <target>`, taking M's version at any stop that is left.
3. Set the tree to M's and commit it as `<epic>: Resolve conflicts with <target>`.

`skills/gx-merge/SKILL.md` Step 3 would call it. The server needs no change: its finish check asks only that no rebase is in progress and that the target is an ancestor of the branch (`ralphloop/feature.go`, `MergeFinishFault`).

**Other risks.** The one subagent gets every file at once (19 files and 33 hunks in the largest case). The context that the per-stop split keeps small grows again, and this model does not price that. The resolver also loses the per-commit view of why each side changed.

## Idea 3: stop conflicts in the shared files

**How often.** At least one of the six named files conflicted in 8 of the 10 conflicted merges. They are 50 of 131 file conflicts, and 37 of the 91 stops held nothing else.

**Two of them were one-off.** Every `CATALOG.md` and `.ai/fixture-knobs.md` conflict happened in a merge that crossed a rewrap of that file:

- `aa839d235` (Nov 28) wrapped `webui/e2e/CATALOG.md`, 1267 lines added and 344 removed. A 120-character guard now exists (`playwrightguard/catalog_test.go`).
- `0532faa5a` (Dec 3) capped the line length of the `.ai` docs, 264 lines added and 60 removed in `fixture-knobs.md`.

| File set | Rebase as today | With idea 4 |
| --- | --- | --- |
| All six named files | 37 stops, 55 hunks, $5.2 | 2 stops, 18 hunks, $1.0 |
| The two rewrapped docs | 26 stops, 41 hunks, $3.8 | 0 stops, 10 hunks, $0.5 |
| Files with a lasting cause | 11 stops, 17 hunks, $1.6 | 2 stops, 10 hunks, $0.6 |

**What gx would change**, by file with a lasting cause:

| File | Why it conflicts | Change |
| --- | --- | --- |
| `playwrightguard/budget_test.go` (3 merges) | Every new flow edits one `maxFlows` constant and appends a comment above it | One small file per budget reason, and the budget is a base number plus the count of files. This changes a guard, so the Person must agree. |
| `testutil/gxfixture/limits.go` (2) | One long error string lists every shape flag | Build the message from the same table that `checkShape` switches on. |
| `migrations/steps.go` (2) and `migrations/backlogkind_test.go` (2, not on the ticket's list) | Both sides append a step, and the test asserts the exact names of the last N steps | Test the order of the pairs that matter, not the tail of the list. `steps.go` itself stays a plain both-added conflict. A `merge=union` attribute would break the Go syntax. |
| `webui/src/generated/server.ts` (1) | A generated union type is one long line | Take either side and run `make web-types` (tygo). Say so in `gx-resolving-merge-conflicts`, or add a merge driver. A driver needs git config in every clone, and the repo has no `.gitattributes`. |

**Other risks.** `maxFlows` also stops two branches from adding up to more flows than the budget. The replacement must keep that. One merge's count of each file is small, so the $1.6 could be half or double in another window.

## Idea 5: print less git and file output

**How often.** All merges. Tool results were 2,592K characters, 1,497K of them during rebases. 913K characters are the part of single results above 4K.

| Results above 4K characters | Calls | Characters |
| --- | --- | --- |
| Read of a whole file | 32 | 326K |
| `rg` | 33 | 238K |
| `git show` with a path | 23 | 219K |
| `gx brief conflicts` | 17 | 174K |
| `cat` | 15 | 167K |
| Read with a limit | 20 | 148K |
| `git diff` with a path | 15 | 104K |

**Cost at stake.** Writing all result text to the cache and reading it again costs about $7.7 today and $3.9 on the 07 baseline (3.5 characters per token). The part above 4K per call costs $2.8 today and $1.4 on the baseline.

**Saving.** At most $1.4 on the baseline, reached only if everything above 4K were never needed. The real figure is lower, because the Agent reads again what it needs. `git rebase` output is small (139K characters in total, 5K above the 4K line), so a quieter git command saves nothing.

**What gx would change.** A tighter default in `gx brief conflicts` (`brief/conflicts`), and lines in `gx-resolving-merge-conflicts` that say to read ranges and not whole files. The risk is a wrong resolution from a hunk read without its surroundings.

## Idea 6: fresh session with a handoff after a question

**How often.** 6 of 16 merges asked, 7 questions (`gx tickets ask` ran 9 times, 2 of them refused). Each answer continued the same session. Only 2 pauses were longer than one hour (8 and 9 hours), and only those rewrote the cache.

**Cost at stake today.** Cache writes on the first turn after an answer were $2.3, $2.25 of it in those two (contexts of 434K and 137K). Reads of context above 40K in all turns after an answer were $3.6.

**Saving on the 07 baseline.** At most about $0.3. The main session holds about 60K when it asks. Rewriting that costs about $0.24, and a new session with a 40K start costs about $0.16 before it reads the handoff and looks at the worktree again.

**What gx would change.** The answer path for merge tickets in the server would start a new session from the `## Handoff` and not resume. The ticket skill's ask format already requires a handoff. Risks are lost knowledge of why a resolution was chosen, and an answer that refers to something only the old session saw. "Merge cost fixes" already ruled out a backup handoff to a fresh session, though not this case in those words.

## Idea 2: bring `main` into a long epic branch earlier

**How often.** The trunk moved under every merge. The median was 20 trunk commits. Branches were young: 13 of 16 lived under one day, the longest 2.8 days. Cost at stake is the same conflict phase as idea 4.

**Simulation.** `main` was merged into the branch after every 3 or 6 trunk fast-forwards, then once at the end. Conflicts at each sync were counted and resolved with the branch side. It assumes that tickets written after a sync build on `main`'s version and do not conflict again.

| Over the 10 conflicted merges | Conflicted stops | File conflicts | Hunks |
| --- | --- | --- | --- |
| One merge at the end | 10 | 75 | 105 |
| Sync every 3 fast-forwards (18 syncs) | 11 | 70 | 95 |
| Sync every 6 (7 syncs) | 11 | 72 | 100 |

**Saving.** About $0.4 over one merge at the end: the overlapping changes are the same, only resolved earlier. Without idea 4 the saving is unknown, and a merge commit made mid-way does not survive today's `git rebase`: it is dropped, and its conflicts come back.

**What gx would change.** gx rebases an epic branch only before its first ticket (`ralphloop/feature.go`, `addFeatureWorktree`). A later sync needs a step between tickets, under the worktree lock, with no ticket cherry-pick in progress, and a conflict path with an Agent. Rebasing there rewrites commits that `ralphloop/verify` records by SHA. It has fallbacks by patch and trailer, but a resolved conflict changes the patch.

**Risk.** More resolution points, each with its own checks. One benefit that this data does not measure: tickets would see `main`'s changes sooner, so a semantic clash could show up while it is still cheap.

## Idea 1: smaller epics

**How often.** 9 of 16 merges had 40 or more branch commits. They hold $31.7 of $35.7.

| Branch commits | Merges | Mean conflicted files | Mean cost | Cost per commit |
| --- | --- | --- | --- | --- |
| Under 40 | 7 | 2.7 | $0.57 | $0.025 |
| 40 to 99 | 4 | 5.2 | $3.61 | $0.051 |
| 100 and more | 5 | 7.4 | $3.45 | $0.023 |

Rank correlation with conflicted files was 0.71 for trunk commits and 0.40 for branch commits. With cost it was 0.67 for branch commits and 0.70 for branch age. A 15-commit branch (`523b24d3`) had 16 conflicted files, because the trunk had moved 152 commits, with a rewrap among them. A 199-commit branch (`8e62ce84`) had 1.

**Saving.** Unknown. Cost per commit does not fall for small branches in a steady way, and 16 merges are too few. The sync simulation of idea 2 is the nearest test of cutting a branch in time, and it removes under 10% of hunks. Each extra epic also adds a merge (a merge with no conflict costs $0.41), plus its own checks and review, which this ticket did not price.

**What gx would change.** A size limit or a split rule in the design and `gx-to-tickets` skills. The risk is more epics that depend on each other and wait in line, and more merges that each move the trunk for the others.

## Limits

- 16 merges and 10 days. Two merges hold 54% of the spend.
- The 07 baseline and all dollar savings are a model. Stop counts, file counts and hunk counts come from git.
- Two one-off rewraps of large documents fall inside the window and raise the figures for ideas 3 and 4.
- Replays use the pre-rebase commits found in the object database. They will disappear when git prunes them.
- No replay shows whether resolving one large merge is as correct as resolving it commit by commit.
- Only Claude merge sessions are counted.

## Probe commands

All scripts read local files and git. `replay.py` and `variant_d.py` write only into the throwaway clone. `find_sessions.py`, `build.py`, `lib.py` and `roles.py` come from the "Probe commands" section of the code review findings, and `mfull.py` from the merge cause findings. Write each script below into `$SCRATCH` with a file write. Some print lines are shortened from the run versions, and the copies were not rerun after that.

```sh
SCRATCH=/path/to/your/scratchpad
REPO=/path/to/a/gx/worktree
git -C "$REPO" show research/code-review-cost-cause:docs/research/usage-cost-watch-review-merge-cost-code-review-cause.md > "$SCRATCH/cr.md"
git -C "$REPO" show research/merge-cost-cause:docs/research/usage-cost-watch-review-merge-cost-merge-cause.md > "$SCRATCH/merge-cause.md"
git clone --shared --bare "$(git -C "$REPO" rev-parse --git-common-dir)" "$SCRATCH/clone.git"
cd "$SCRATCH"
python3 -I load.py cr.md find_sessions.py sessions.tsv
python3 -I load.py cr.md build.py sessions.tsv gx-merge m.pickle
python3 -I load.py cr.md,merge-cause.md mfull.py m.pickle "$REPO"     # writes mdata.pickle
python3 -I load.py cr.md,merge-cause.md mconf.py m.pickle "$REPO"
python3 -I load.py cr.md mx.py m.pickle mx.pickle
python3 -I load.py cr.md replay.py mx.pickle clone.git "$REPO" replay.json
python3 -I variant_d.py replay.json clone.git
python3 -I load.py cr.md an.py replay.json "$REPO"
python3 -I load.py cr.md base.py mx.pickle replay.json                 # writes base.json
python3 -I load.py cr.md big.py mx.pickle
python3 -I load.py cr.md asks.py mx.pickle
python3 -I save.py replay.json base.json
python3 -I show.py replay.json clone.git .ai/fixture-knobs.md webui/e2e/CATALOG.md playwrightguard/budget_test.go testutil/gxfixture/limits.go migrations/steps.go migrations/backlogkind_test.go webui/src/generated/server.ts
git -C "$REPO" config --show-origin --get-regexp '^(rerere|merge\.conflictstyle)'
rg -c 'using previous resolution' ~/.claude/projects -g '*.jsonl' --max-depth 2    # no hit
git -C "$REPO" log --since=2026-11-27 --numstat --format='%h %ad %s' main -- webui/e2e/CATALOG.md .ai/fixture-knobs.md
```

The figure "about $5.2 without the rewrapped docs" is arithmetic on the output of `an.py` and `save.py`: (91 - 26 - 10) stops at $0.07 plus ((164 - 41) - (105 - 10)) hunks at $0.048.

### load.py

```python
"""load.py SAVED_FINDINGS.md[,MORE.md] SCRIPT [ARGS...]: run a script held in a findings file's code
blocks, or a local script that imports its lib and roles."""
import sys, re, types

blocks = {}
for path in sys.argv[1].split(","):
    doc = open(path).read()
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

### mx.py

```python
"""mx.py m.pickle OUT.pickle: per turn usage, rebase phases, stops, rerere lines, questions (main session)."""
import sys, re, pickle, collections
import lib

CONF = re.compile(r"CONFLICT \([^)]*\): (?:Merge conflict in (\S+)|(\S+) deleted in)")
REB = re.compile(r"git\b[^\n]*\b(rebase|merge)\b(?!-base)")
out = []
for r in pickle.load(open(sys.argv[1], "rb")):
    if r["start"] < "2026-11-28":
        continue
    turns, order, results = {}, [], {}
    for i, d in lib.rows(r["path"]):
        m = d.get("message") or {}
        c = m.get("content")
        if d.get("type") == "user" and isinstance(c, list):
            for x in c:
                if isinstance(x, dict) and x.get("type") == "tool_result":
                    results[x.get("tool_use_id")] = lib.text_of(x.get("content"))
        if d.get("type") != "assistant":
            continue
        key = (m.get("id"), d.get("requestId"))
        e = turns.get(key)
        if e is None:
            e = turns[key] = {"u": None, "tools": [], "ts": d["timestamp"], "model": m.get("model")}
            order.append(e)
        if m.get("usage") and m.get("model") != "<synthetic>":
            e["u"], e["model"] = m["usage"], m.get("model")
        for x in c if isinstance(c, list) else []:
            if x.get("type") == "tool_use":
                e["tools"].append({"id": x["id"], "name": x["name"], "input": x.get("input") or {}})
    T = []
    for e in order:
        if not e["u"]:
            continue
        u = e["u"]
        p = lib.cost_parts(e["model"], u)
        T.append({"p": p, "cost": sum(p.values()), "ts": e["ts"], "tools": e["tools"],
                  "w1h": (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens") or 0,
                  "w": u.get("cache_creation_input_tokens") or 0, "rd": u.get("cache_read_input_tokens") or 0,
                  "ctx": (u.get("input_tokens") or 0) + (u.get("cache_read_input_tokens") or 0) + (u.get("cache_creation_input_tokens") or 0)})
    in_reb, stops, rerere, asks = False, [], [], []
    for n, t in enumerate(T):
        t["phase"] = "conflict" if in_reb else "other"
        t["stop"] = len(stops) - 1 if in_reb else None
        for tool in t["tools"]:
            x = lib.tool_text(tool)
            res = results.get(tool["id"], "")
            tool["rchars"], tool["result"] = len(res), res
            if tool["name"] == "Bash" and re.search(r"gx tickets ask\b", x):
                asks.append(n)
            if tool["name"] != "Bash" or not REB.search(x):
                continue
            rerere += re.findall(r"(Resolved '[^']+' using previous resolution\.|Recorded preimage for '[^']+'|Recorded resolution for '[^']+'\.)", res)
            files = {a or b for a, b in CONF.findall(res)}
            if files:
                stops.append({"turn": n, "files": sorted(files)})
                in_reb = True
            elif re.search(r"Successfully rebased|rebase --abort", res + x):
                in_reb = False
    out.append({"id": r["path"].split("/")[-1][:8], "start": r["start"], "path": r["path"], "turns": T, "stops": stops,
                "rerere": rerere, "asks": asks, "subs": r["subs"], "main_cost": r["main"]["cost"],
                "cost": r["main"]["cost"] + sum(s["cost"] for s in r["subs"]), "arg": r["main"]["users"][0][:400]})
pickle.dump(out, open(sys.argv[2], "wb"))
for d in out:
    c = sum(t["cost"] for t in d["turns"] if t["phase"] == "conflict")
    print(d["id"], d["start"][5:16], "$%.2f main %.2f conflictphase %.2f stops %d files/stop %d rerere %d asks %d" % (
        d["cost"], d["main_cost"], c, len(d["stops"]), sum(len(s["files"]) for s in d["stops"]), len(d["rerere"]), len(d["asks"])))
print(collections.Counter(" ".join(x.split()[:2]) for d in out for x in d["rerere"]))
print("sub first-turn ctx", sorted(s["turn_list"][0]["ctx"] for d in out for s in d["subs"] if s["turn_list"]))
```

### replay.py

```python
"""replay.py mx.pickle CLONE REPO OUT.json
Replay each conflicted merge in a throwaway shared clone, with `git merge-tree` only.
 A rebase: each original commit onto the Agent's real previous rebased commit (so its real resolutions).
 B one three-way merge of branch tip and target (same conflicts as squash-then-rebase).
 C merge the target into the branch every N trunk moves, then once at the end."""
import sys, re, json, pickle, subprocess, calendar, time, collections

CLONE, REPO = sys.argv[2], sys.argv[3]
ENV = {"GIT_AUTHOR_NAME": "probe", "GIT_AUTHOR_EMAIL": "probe@invalid", "GIT_COMMITTER_NAME": "probe",
       "GIT_COMMITTER_EMAIL": "probe@invalid", "PATH": "/opt/homebrew/bin:/usr/bin:/bin", "HOME": "/nonexistent"}


def git(*a, stdin=None, repo=CLONE):
    r = subprocess.run(["git", "-C", repo, *a], capture_output=True, text=True, input=stdin, errors="replace",
                       env=ENV if repo == CLONE else None)
    return r.returncode, r.stdout


objs = git("cat-file", "--batch-all-objects", "--batch-check=%(objecttype) %(objectname)")[1].split("\n")
shas = [l.split()[1] for l in objs if l.startswith("commit ")]
raw = git("log", "--no-walk=unsorted", "--stdin", "--format=%H%x09%P%x09%ct%x09%at%x09%s", stdin="\n".join(shas))[1]
C, kids = {}, collections.defaultdict(list)
for l in raw.splitlines():
    h, p, ct, at, s = l.split("\t", 4)
    C[h] = (p.split(), int(ct), int(at), s)
    for q in p.split():
        kids[q].append(h)
onmain = set(git("rev-list", "main", repo=REPO)[1].split())
rebased = {}
for h in onmain:
    if h in C:
        rebased.setdefault((C[h][2], C[h][3]), []).append(h)
reflog = []
for l in git("reflog", "show", "main", "--date=unix", "--format=%H %gd", repo=REPO)[1].splitlines():
    h, gd = l.split()
    reflog.append((int(gd.split("{")[1][:-1]), h))
reflog.sort()
epoch = lambda iso: calendar.timegm(time.strptime(iso[:19], "%Y-%m-%dT%H:%M:%S"))
main_at = lambda t: [h for ts, h in reflog if ts <= t][-1]


def full(short):
    return git("rev-parse", "--verify", "--quiet", short + "^{commit}")[1].strip()


def mt(ours, theirs, base=None, favour=None):
    args = ["merge-tree", "--write-tree", "--name-only"]
    if base:
        args.append("--merge-base=" + base)
    if favour:
        args += ["-X", favour]
    code, out = git(*args, ours, theirs)
    lines = out.split("\n")
    files = []
    for l in lines[1:]:
        if not l:
            break
        files.append(l)
    return lines[0], (sorted(set(files)) if code == 1 else [])


def hunks(tree, files):
    out = {}
    for f in files:
        code, body = git("cat-file", "-p", tree + ":" + f)
        n = len(re.findall(r"^<<<<<<< ", body, re.M)) if code == 0 else 0
        out[f] = max(n, 1)
    return out


def commit(tree, parents, ct):
    ENV["GIT_COMMITTER_DATE"] = ENV["GIT_AUTHOR_DATE"] = "%d +0000" % ct
    args = ["commit-tree", tree, "-m", "probe"]
    for p in parents:
        args += ["-p", p]
    return git(*args)[1].strip()


result = []
for d in pickle.load(open(sys.argv[1], "rb")):
    if not d["stops"]:
        continue
    start = epoch(d["start"])
    epic = re.search(r"--ticket\s+\w+:([\w.-]+)/", d["arg"]).group(1)
    applied = []
    for t in d["turns"]:
        for tool in t["tools"]:
            for s in re.findall(r"[Cc]ould not apply ([0-9a-f]{7,40})", tool.get("result", "")):
                if full(s) and full(s) not in applied:
                    applied.append(full(s))
    rec = {"id": d["id"], "epic": epic, "applied": len(applied), "stops_seen": len(d["stops"])}
    result.append(rec)
    if not applied:
        rec["error"] = "no sha"
        continue
    seen, todo, best = set(), [applied[0]], applied[0]
    while todo:
        h = todo.pop()
        for k in kids[h]:
            if k not in seen and C[k][1] <= start:
                seen.add(k)
                todo.append(k)
                if k not in onmain and (C[k][1], k) > (C[best][1], best):
                    best = k
    tip = best
    first_conflict = epoch(d["turns"][d["stops"][0]["turn"]]["ts"])
    base = git("merge-base", main_at(first_conflict), tip)[1].strip()
    orig = git("rev-list", "--reverse", "--topo-order", "--no-merges", base + ".." + tip)[1].split()
    pick = lambda c: sorted([x for x in rebased.get((C[c][2], C[c][3]), []) if x != c and C[x][1] >= start - 60], key=lambda x: C[x][1])
    pairs = [(c, (pick(c) or [None])[0]) for c in orig]
    onto = C[pairs[0][1]][0][0] if pairs and pairs[0][1] else main_at(first_conflict)
    rec.update(tip=tip[:9], base=base[:9], onto=onto[:9], commits=len(orig), matched=sum(1 for c, x in pairs if x),
               trunk=int(git("rev-list", "--count", base + ".." + onto)[1] or 0))
    prev, stops = onto, []
    for c, x in pairs:
        tree, files = mt(prev, c, base=C[c][0][0])
        if files:
            stops.append({"sha": c[:9], "files": hunks(tree, files), "seen": c in applied})
        prev = x or commit(mt(prev, c, base=C[c][0][0], favour="theirs")[0], [prev], C[c][1])
    rec["rebase"] = stops
    tree, files = mt(onto, tip)
    rec["merge"] = hunks(tree, files)

    # C: sync every N trunk advances during the branch's life
    t0 = C[orig[0]][1]
    moves = [(ts, h) for ts, h in reflog if t0 < ts < first_conflict]
    rec["sync"] = {}
    for every in (3, 6, 12):
        points = moves[every - 1::every]
        head, done, log = base, 0, []
        for ts, target in points + [(first_conflict, onto)]:
            while done < len(orig) and C[orig[done]][1] <= ts:
                c = orig[done]
                tree, _ = mt(head, c, base=C[c][0][0], favour="theirs")
                head = commit(tree, [head], C[c][1])
                done += 1
            if ts == first_conflict:
                while done < len(orig):
                    c = orig[done]
                    head = commit(mt(head, c, base=C[c][0][0], favour="theirs")[0], [head], C[c][1])
                    done += 1
            tree, files = mt(head, target)
            if files:
                log.append(hunks(tree, files))
                tree = mt(head, target, favour="ours")[0]
            head = commit(tree, [head, target], ts)
        rec["sync"][every] = {"points": len(points), "conflicting": log}
json.dump(result, open(sys.argv[4], "w"), indent=1)
for r in result:
    if "error" in r:
        print(r["id"], r["error"])
        continue
    fs = sum(len(s["files"]) for s in r["rebase"])
    hs = sum(sum(s["files"].values()) for s in r["rebase"])
    print(r["id"], r["epic"][:28], "com %d/%d trunk %d | seen stops %d | A stops %d filestops %d hunks %d | B files %d hunks %d" % (
        r["matched"], r["commits"], r["trunk"], r["stops_seen"], len(r["rebase"]), fs, hs, len(r["merge"]), sum(r["merge"].values())), end="")
    for k, v in r["sync"].items():
        print(" | C%s syncs %d stops %d files %d hunks %d" % (k, v["points"], len(v["conflicting"]), sum(map(len, v["conflicting"])), sum(sum(x.values()) for x in v["conflicting"])), end="")
    print()
```

### variant_d.py

```python
"""variant_d.py replay.json CLONE: can one merge resolution keep every commit?
Replay each commit with `-X theirs` (no agent), count the commits that still conflict (modify/delete,
rename), then compare the end tree with the one-merge tree."""
import sys, json, subprocess

CLONE = sys.argv[2]
ENV = {"GIT_AUTHOR_NAME": "probe", "GIT_AUTHOR_EMAIL": "probe@invalid", "GIT_COMMITTER_NAME": "probe",
       "GIT_COMMITTER_EMAIL": "probe@invalid", "PATH": "/opt/homebrew/bin:/usr/bin:/bin", "HOME": "/nonexistent"}


def git(*a):
    r = subprocess.run(["git", "-C", CLONE, *a], capture_output=True, text=True, env=ENV, errors="replace")
    return r.returncode, r.stdout


total = [0, 0, 0]
for r in json.load(open(sys.argv[1])):
    orig = git("rev-list", "--reverse", "--topo-order", "--no-merges", r["base"] + ".." + r["tip"])[1].split()
    head, left = r["onto"], []
    for c in orig:
        code, out = git("merge-tree", "--write-tree", "--name-only", "-X", "theirs", "--merge-base=" + c + "^", head, c)
        lines = out.split("\n")
        if code == 1:
            kinds = sorted({l.split("):")[0] + ")" for l in lines if l.startswith("CONFLICT")})
            left.append((c[:9], lines[1], kinds))
        head = git("commit-tree", lines[0], "-p", head, "-m", "probe")[1].strip()
    one = git("merge-tree", "--write-tree", "--name-only", r["onto"], r["tip"])[1].split("\n")[0]
    differ = git("diff", "--name-only", head, one)[1].split()
    only = [f for f in differ if f not in r["merge"]]
    total = [total[0] + len(left), total[1] + len(differ), total[2] + len(only)]
    print(r["id"], "commits", len(orig), "still stop", len(left), left[:3], "| differing files", len(differ), "outside the conflict set", len(only))
print("total still-stop, differing, outside:", total)
```

### an.py

```python
"""an.py replay.json REPO: totals per approach, per file, shared files, and size against conflicts."""
import sys, json, collections, subprocess, pickle, calendar, time, statistics as S

R = json.load(open(sys.argv[1]))
SHARED = {".ai/fixture-knobs.md", "playwrightguard/budget_test.go", "webui/e2e/CATALOG.md", "testutil/gxfixture/limits.go",
          "migrations/steps.go", "webui/src/generated/server.ts"}
A = [s for r in R for s in r["rebase"]]
print("A stops", len(A), "filestops", sum(len(s["files"]) for s in A), "hunks", sum(sum(s["files"].values()) for s in A))
print("B stops", sum(bool(r["merge"]) for r in R), "files", sum(len(r["merge"]) for r in R), "hunks", sum(sum(r["merge"].values()) for r in R))
for k in ("3", "6", "12"):
    L = [x for r in R for x in r["sync"][k]["conflicting"]]
    print("C", k, "syncs", sum(r["sync"][k]["points"] for r in R), "stops", len(L), "files", sum(map(len, L)), "hunks", sum(sum(x.values()) for x in L))
for name, items in (("A", [(r["id"], s["files"]) for r in R for s in r["rebase"]]), ("B", [(r["id"], r["merge"]) for r in R])):
    fs, hs, ms = collections.Counter(), collections.Counter(), collections.defaultdict(set)
    for rid, files in items:
        for f, n in files.items():
            fs[f] += 1
            hs[f] += n
            ms[f].add(rid)
    print("\n", name, "files: filestops hunks merges")
    for f, n in sorted(fs.items(), key=lambda kv: (-kv[1], kv[0]))[:22]:
        print("  %3d %3d %2d %s" % (n, hs[f], len(ms[f]), f))
    only = [s for _, s in items if set(s) <= SHARED]
    any_ = [s for _, s in items if set(s) & SHARED]
    print("  shared six: filestops %d of %d, hunks %d of %d, stops only-shared %d, stops touching %d of %d" % (
        sum(n for f, n in fs.items() if f in SHARED), sum(fs.values()), sum(n for f, n in hs.items() if f in SHARED), sum(hs.values()), len(only), len(any_), len(items)))

git = lambda *a: subprocess.run(["git", "-C", sys.argv[2], *a], capture_output=True, text=True).stdout
data = pickle.load(open("mdata.pickle", "rb"))
every = [(int(a), s) for a, s in (l.split(" ", 1) for l in git("log", "--all", "--format=%at %s").splitlines())]
main = [(int(c), s) for c, s in (l.split(" ", 1) for l in git("log", "main", "--format=%ct %s").splitlines())]
print("\nmerge: commits code trunk age_days conflicts cost")
rows = []
for d in data:
    if d["per"] != "after":
        continue
    start = calendar.timegm(time.strptime(d["start"][:19], "%Y-%m-%dT%H:%M:%S"))
    first = min(a for a, s in every if s.startswith(d["epic"] + "/") and a <= start)
    moved = sum(1 for c, s in main if first < c <= start and not s.startswith(d["epic"]))
    row = (d["commits"], d["code"], moved, (start - first) / 86400, d["conf"], d["cost"])
    rows.append(row)
    print("  %s %3d %6d %4d %5.1f %3d %6.2f" % (d["id"], *row))


def rank(v):
    o = sorted(v)
    return [(o.index(x) + (len(o) - 1 - o[::-1].index(x))) / 2 for x in v]


for i, n in enumerate(("commits", "code", "trunk", "age")):
    print("rank correlation", n, "conflicts %.2f" % S.correlation(rank([r[i] for r in rows]), rank([r[4] for r in rows])),
          "cost %.2f" % S.correlation(rank([r[i] for r in rows]), rank([r[5] for r in rows])))
for lo, hi in ((0, 40), (40, 100), (100, 10 ** 6)):
    L = [r for r in rows if lo <= r[0] < hi]
    print("commits", lo, hi, "n", len(L), "conf mean %.1f cost mean %.2f total %.1f per-commit %.3f" % (
        S.mean(r[4] for r in L), S.mean(r[5] for r in L), sum(r[5] for r in L), sum(r[5] for r in L) / sum(r[0] for r in L)))
```

### base.py

```python
"""base.py mx.pickle replay.json: the 'ticket 07' baseline model, output sizes, questions."""
import sys, re, json, pickle, collections, datetime as D
import lib

M = pickle.load(open(sys.argv[1], "rb"))
READ, W1H, C0, CMAIN, STOP_OVERHEAD = 0.10e-6, 4e-6, 20000, 60000, 0.07
parts = collections.Counter()
per = {}
for d in M:
    startctx = {}
    conf = other = 0.0
    for t in d["turns"]:
        for k, v in t["p"].items():
            parts[(t["phase"], k)] += v
        fixed = t["cost"] - t["p"]["read"]
        if t["phase"] == "conflict":
            s0 = startctx.setdefault(t["stop"], t["ctx"])
            conf += fixed + READ * min(t["ctx"], C0 + max(0, t["ctx"] - s0))
        else:
            other += fixed + READ * min(t["ctx"], CMAIN)
    over = STOP_OVERHEAD * len(d["stops"])
    per[d["id"]] = {"now": d["cost"], "conf_now": sum(t["cost"] for t in d["turns"] if t["phase"] == "conflict"),
                    "conf07": conf + over, "other07": other + d["cost"] - d["main_cost"], "stops": len(d["stops"]), "over": over}
print("main session cost parts:", {k: round(v, 2) for k, v in sorted(parts.items())})
tot = lambda k: sum(v[k] for v in per.values())
print("total now %.1f conflict-phase now %.2f | 07: conflict %.2f (overhead %.2f) rest %.2f total %.2f | stops %d" % (
    tot("now"), tot("conf_now"), tot("conf07"), tot("over"), tot("other07"), tot("conf07") + tot("other07"), tot("stops")))
for k, v in per.items():
    if v["stops"]:
        print(" ", k, "stops %2d now %.2f conf_now %.2f conf07 %.2f" % (v["stops"], v["now"], v["conf_now"], v["conf07"]))
json.dump(per, open("base.json", "w"))


def kind(t):
    x, n = lib.tool_text(t), t["name"]
    if n != "Bash":
        return "Read tool" if n == "Read" else n
    if re.search(r"brief conflicts", x):
        return "gx brief conflicts"
    if re.search(r"\bgit\b[^\n|;&]*\b(rebase|merge)\b(?!-base)", x):
        return "git rebase/merge"
    if re.search(r"\bgit\b[^\n|;&]*\b(show|diff|log|blame)\b", x):
        return "git show/diff/log"
    if re.search(r"gx brief|gx check|go test|vitest|playwright|/gx/check/|tasks/\w+\.output", x):
        return "tests and checks"
    if re.search(r"\b(cat|sed|head|tail|awk)\b", x):
        return "cat/sed file"
    if lib.is_search(t):
        return "search"
    return "other bash"


for phase in ("conflict", None):
    n, ch, big = collections.Counter(), collections.Counter(), collections.Counter()
    for d in M:
        for t in d["turns"]:
            if phase and t["phase"] != phase:
                continue
            for tool in t["tools"]:
                k = kind(tool)
                n[k] += 1
                ch[k] += tool.get("rchars", 0)
                big[k] += max(0, tool.get("rchars", 0) - 4000)
    print("\nresults", phase or "all phases", "(calls, Kchars, Kchars above 4K per call)")
    for k, v in ch.most_common():
        print("  %-20s %4d %5.0f %5.0f" % (k, n[k], v / 1000, big[k] / 1000))
    print("  total %.0f above4K %.0f" % (sum(ch.values()) / 1000, sum(big.values()) / 1000))

for label, pick in (("all result text", lambda c: c), ("text above 4K per call", lambda c: max(0, c - 4000))):
    now = m07 = 0.0
    for d in M:
        left = collections.Counter((t["stop"], t["phase"]) for t in d["turns"])
        pos = collections.Counter()
        for n, t in enumerate(d["turns"]):
            key = (t["stop"], t["phase"])
            pos[key] += 1
            for tool in t["tools"]:
                tok = pick(tool.get("rchars", 0)) / 3.5
                now += tok * (W1H + READ * (len(d["turns"]) - n - 1))
                m07 += tok * (W1H + READ * (left[key] - pos[key]))
    print("%s: costs now $%.2f, in 07 model $%.2f" % (label, now, m07))

when = lambda t: D.datetime.fromisoformat(t["ts"].replace("Z", "+00:00"))
agg = collections.Counter()
for d in M:
    T = d["turns"]
    for n in d["asks"]:
        agg["asks"] += 1
        if n + 1 >= len(T):
            continue
        nxt = next((i for i in range(n + 1, len(T)) if (when(T[i]) - when(T[i - 1])).total_seconds() > 60), n + 1)
        pause = (when(T[nxt]) - when(T[nxt - 1])).total_seconds() / 60
        end = next((a for a in d["asks"] if a > nxt), len(T) - 1)
        after = T[nxt:end + 1]
        rew = T[nxt]["w"] * W1H
        extra = sum(max(0, t["ctx"] - 40000) * READ for t in after)
        agg.update({"resumed": 1, "rewrite": rew, "after": sum(t["cost"] for t in after), "extra": extra})
        print("  %s turn %3d ctx %3dk pause %.0fmin rewrite $%.2f after $%.2f readabove40K $%.2f" % (
            d["id"], n, T[n]["ctx"] / 1000, pause, rew, sum(t["cost"] for t in after), extra))
print({k: round(v, 2) for k, v in agg.items()})
```

### big.py

```python
"""big.py mx.pickle: command shapes behind large results."""
import sys, re, pickle, collections
import lib

shapes, chars = collections.Counter(), collections.Counter()
for d in pickle.load(open(sys.argv[1], "rb")):
    for t in d["turns"]:
        for tool in t["tools"]:
            if tool.get("rchars", 0) <= 4000:
                continue
            x = lib.tool_text(tool)
            if tool["name"] == "Read":
                s = "Read " + ("with limit" if tool["input"].get("limit") else "whole file")
            else:
                m = re.search(r"\bgit\b(?:\s+-C\s+\S+)?\s+(show|diff|log)|gx brief [\w-]+|\b(cat|sed|rg|gx tickets|gx check)\b", x)
                s = m.group(0) if m else "other"
                s = re.sub(r"git .*?(show|diff|log)$", r"git \1", s)
                if s in ("git show", "git diff", "git log"):
                    s += " (path given)" if re.search(r"\s--\s|:\S+\.\w+", x) else " (no path)"
            shapes[s] += 1
            chars[s] += tool["rchars"]
for s, n in sorted(shapes.items(), key=lambda kv: -chars[kv[0]])[:12]:
    print("%-28s %3d %5.0fK" % (s, n, chars[s] / 1000))
```

### asks.py

```python
"""asks.py mx.pickle: the result of each `gx tickets ask` call."""
import sys, re, pickle
import lib

for d in pickle.load(open(sys.argv[1], "rb")):
    for n in d["asks"]:
        for tool in d["turns"][n]["tools"]:
            if re.search(r"gx tickets ask\b", lib.tool_text(tool)):
                print(d["id"], n, "|", " ".join(tool["result"].split())[:160])
```

### save.py

```python
"""save.py replay.json base.json: price removed stops and hunks on top of the 'ticket 07' model."""
import sys, json

R = json.load(open(sys.argv[1]))
base = json.load(open(sys.argv[2]))
total = sum(v["conf07"] + v["other07"] for v in base.values())
stops = [s for r in R for s in r["rebase"]]
H = sum(sum(s["files"].values()) for s in stops)
conf = sum(v["conf07"] for v in base.values())
over = sum(v["over"] for v in base.values())
per_hunk = (conf - over) / H
print("07 total %.2f conflict %.2f work per hunk %.3f" % (total, conf, per_hunk))
SETS = {
    "named six": {".ai/fixture-knobs.md", "playwrightguard/budget_test.go", "webui/e2e/CATALOG.md", "testutil/gxfixture/limits.go",
                  "migrations/steps.go", "webui/src/generated/server.ts"},
    "lasting cause": {"playwrightguard/budget_test.go", "testutil/gxfixture/limits.go", "migrations/steps.go",
                      "migrations/backlogkind_test.go", "webui/src/generated/server.ts"},
    "rewrapped docs": {".ai/fixture-knobs.md", "webui/e2e/CATALOG.md"},
}
price = lambda ds, dh, o=0.07: o * ds + per_hunk * dh
one = [r["merge"] for r in R]
for name, s in SETS.items():
    ds = sum(1 for x in stops if set(x["files"]) <= s)
    dh = sum(n for x in stops for f, n in x["files"].items() if f in s)
    ods = sum(1 for m in one if m and set(m) <= s)
    odh = sum(n for m in one for f, n in m.items() if f in s)
    print("%-16s rebase: stops -%d hunks -%d $%.1f | one merge: stops -%d hunks -%d $%.1f | merges %d" % (
        name, ds, dh, price(ds, dh), ods, odh, price(ods, odh), sum(1 for r in R if set(r["merge"]) & s)))
ds = len(stops) - sum(map(bool, one))
dh = H - sum(sum(m.values()) for m in one)
for o in (0.04, 0.07, 0.10):
    print("resolve once, overhead %.2f: stops -%d hunks -%d $%.1f" % (o, ds, dh, price(ds, dh, o)),
          "| with 3 more stops $%.1f" % price(ds - 3, dh, o))
for k in ("3", "6"):
    L = [x for r in R for x in r["sync"][k]["conflicting"]]
    print("early sync", k, "saves $%.1f over one merge" % price(sum(map(bool, one)) - len(L),
          sum(sum(m.values()) for m in one) - sum(sum(x.values()) for x in L)))
```

### show.py

```python
"""show.py replay.json CLONE FILE...: the one-merge conflict hunks of each named file, long lines cut."""
import sys, re, json, subprocess

git = lambda *a: subprocess.run(["git", "-C", sys.argv[2], *a], capture_output=True, text=True, errors="replace").stdout
for r in json.load(open(sys.argv[1])):
    for f in sys.argv[3:]:
        if f not in r["merge"]:
            continue
        tree = git("-c", "merge.conflictstyle=zdiff3", "merge-tree", "--write-tree", r["onto"], r["tip"]).split("\n")[0]
        body = git("cat-file", "-p", tree + ":" + f)
        print("=====", r["id"], f)
        for h in re.findall(r"^<<<<<<< .*?^>>>>>>> [^\n]*", body, re.M | re.S)[:3]:
            lines = h.split("\n")
            print("\n".join(l[:110] for l in lines[:14]), "... (%d lines)" % len(lines) if len(lines) > 14 else "")
```
