# Why gx-implement sessions read more since Nov 26: cause from the transcripts

Map ticket `gx:usage-cost-watch-review-merge-cost/04` (Implement file reads cause). All figures come from Claude Code transcripts under `~/.claude/projects/`, main sessions and subagents. Assistant messages are counted once per (message id, request id) and priced with the table in `ralphloop/metrics/pricing.go`. The repo was read at `f2730725c`. No session was replayed. Dates are 2026, UTC. A "turn" is one assistant response. Side A is Nov 14 to 21 and side B is Nov 28 to Dec 7.

## Summary

- The agents did not start to read more files. They started to read more text with each call. From side A to side B, at equal diff size, file reads went from 13.1 to 14.2 per ticket and the text those reads returned went from 31K to 52K characters.
- Text per search call doubled too. Search text per ticket went from 9K to 19K characters while search calls fell from 10.5 to 8.3.
- The step starts on Nov 26, in the first sessions of that day (09:00 UTC on). No gx skill, prompt, Claude Code version, model id, request parameter, system prompt or tool definition changed with it.
- On Dec 6, from about 05:00 UTC, the text per session fell back to the side A level, again with the same requests. This points to a change in the model's behavior on the server side. That is an inference.
- One small part is gx's own. Since Nov 29 every implement session reads a launch note file that holds one sentence. It accounts for most of the pooled rise in the read count (0.8 of 1.1).
- Cost per ticket rose a little at equal size ($0.59 to $0.67 mean). Fewer turns paid for most of the bigger text.

## Method

- Sessions: first command `/gx-implement gx:<epic>/<ticket>`, in a gx worktree, from Nov 14. All ran `claude-sonnet-5-5`.
- Ticket size: lines added plus removed in the commits whose subject starts with `<epic>/<ticket>:`.
- Matching: each side A ticket is paired with a side B ticket within 15 percent (or 5 lines). 645 pairs, median 139 changed lines on both sides, median ticket body 3,581 and 3,648 characters.
- A "file read" is one file named by the Read tool or by `cat`, `sed`, `head`, `tail`, `nl` or `awk`. A "search" is `rg`, `grep`, `fd`, `find` or the Grep and Glob tools.
- "Standardized" figures weight each window to side A's mix of epic kind (planned or follow-up) and diff size.

## Matched tickets, side A against side B

| Mean per ticket | A | B |
|---|---|---|
| Sessions | 1.00 | 1.01 |
| Turns | 28.4 | 23.0 |
| Tool calls | 43.2 | 50.0 |
| File reads | 13.1 | 14.2 |
| Distinct files | 9.7 | 12.2 |
| `rg` or `grep` calls | 10.5 | 8.3 |
| Git history calls | 1.1 | 1.45 |
| File read text, characters | 31.1K | 51.6K |
| All tool result text, characters | 51.7K | 86.5K |
| Cost, mean (median) | $0.59 ($0.45) | $0.67 ($0.63) |

The rise depends on size. Tickets under 50 lines went from 5.1 to 10.1 reads and $0.28 to $0.46. Tickets over 350 lines went from 22.7 to 19.4 reads and $0.96 to $0.93.

Pooled matching pairs planned tickets with follow-up tickets. When pairs must be of the same epic kind, and the launch note is left out, reads rise more: 15.2 to 17.6 in planned epics (483 pairs) and 5.6 to 6.7 in follow-up epics (148 pairs). The day split below shows no step in that count.

## The day the step starts

Standardized, per Sonnet session. Read counts leave out ticket files.

| Window | Sessions | File reads | Read text | Search text | Searches | Turns | Cost |
|---|---|---|---|---|---|---|---|
| Nov 14 to 21 | 648 | 13.3 | 31K | 9K | 10.6 | 28.6 | $0.59 |
| Nov 22 to 26 09:00 | 413 | 15.5 | 40K | 11K | 12.7 | 35.1 | $0.74 |
| Nov 26 09:00 to 27 | 131 | 12.7 | 53K | 20K | 8.3 | 22.7 | $0.72 |
| Nov 28 to 30 | 476 | 14.1 | 58K | 23K | 8.8 | 23.5 | $0.74 |
| Dec 1 to 3 13:00 | 546 | 16.5 | 59K | 20K | 10.1 | 26.6 | $0.75 |
| Dec 3 13:00 to 5 | 92 | 12.2 | 59K | 17K | 8.0 | 22.7 | $0.70 |
| Dec 6 to 7 | 172 | 13.6 | 33K | 8K | 8.0 | 27.3 | $0.58 |

- The read count has no step on Nov 26. In every size band it fell from Nov 22 to 26 against Nov 26 to 27.
- The text steps up on Nov 26 and down on Dec 6.
- Example transcripts, all in `~/.claude/projects/`: before, `-Users-david-dev-gx-subagents-impl-item-12/a698eae7-ad05-4771-8f6f-aa76933a9abe.jsonl` (Nov 25 19:45, 2.1.332). After, `-Users-david-dev-gx-back-fwd-nav-impl-item-02/228a5f08-55a7-45ed-95bf-5b45b7028fb8.jsonl` (Nov 26 09:55, 2.1.332). Fallen back, `-Users-david-dev-gx-ready-follow-ups-2-item-04/d1a03fca-9eea-4cf9-82df-232773d6b47a.jsonl` (Dec 6 12:37, 2.1.334).

## What the extra reads are

Matched tickets, per ticket. "Changed" means a file in the ticket's own commits.

| Read target | Reads A, B | Text A, B |
|---|---|---|
| File the ticket changed | 5.94, 6.00 | 16.1K, 26.3K |
| Other Go source, same folder as a change | 1.13, 1.49 | 3.0K, 5.8K |
| Other Go source, elsewhere | 1.68, 2.40 | 4.3K, 8.6K |
| Web source, not changed | 2.39, 1.24 | 4.8K, 4.1K |
| Skill and doc text | 0.50, 0.62 | 2.4K, 4.7K |
| Ticket files, almost all the launch note or own ticket | 0.02, 0.84 | 0.1K, 1.1K |
| Scratch files and saved tool output | 1.22, 1.41 | 0.4K, 0.6K |
| Other files | 0.21, 0.17 | 0.3K, 0.4K |
| `run-log.jsonl`, `raw.log`, Claude transcripts | 0, 0 | 0, 0 |

- Files the ticket changed hold half of the extra read text (10K of 20.5K), with the same number of reads. So the same files come back in bigger pieces.
- Git history calls (`git log`, `show`, `blame`) went from 1.10 to 1.45, and their text from 0.6K to 1.5K.
- The shift between Go and web follows the mix of epics.

## How the calls changed

Per window, all Sonnet implement sessions, not standardized.

| | Nov 14 to 21 | Nov 22 to 26 09:00 | Nov 26 09:00 to 27 | Nov 28 to 30 | Dec 6 to 7 |
|---|---|---|---|---|---|
| Read tool calls per session | 4.6 | 5.0 | 9.3 | 10.0 | 6.3 |
| Shell file reads per session | 5.1 | 5.3 | 1.1 | 1.5 | 4.0 |
| Characters per Read call | 3.1K | 3.5K | 4.5K | 4.4K | 2.6K |
| Characters per search call | 1.3K | 1.4K | 2.8K | 3.3K | 1.8K |
| Searches that ask for context lines | 21% | 21% | 32% | 32% | 26% |
| Results over 8K characters per session | 1.1 | 1.4 | 2.7 | 2.7 | 1.6 |

The agents ask for more in each call. They take larger ranges, use the Read tool where they used `sed -n`, and add context flags to `rg`.

## Instructions, version and model

- By committer date, which is when a commit landed, nothing reached `skills/gx-implement`, `skills/gx-to-tickets`, `harness/systemprompt.go` or `server/sched/launch.go` between Nov 23 and Nov 28 15:31. The step falls in that gap. The commits authored on Nov 27 (from `be49d7229` on) landed on Nov 28.
- The typed prompt is the same on both sides, `/gx-implement` and the ticket address. The commits to `.ai/index.md` near the step document features.
- Claude Code: 2.1.319 to 2.1.328 on side A, 2.1.332 to 2.1.334 on side B. The step is inside 2.1.332.
- Model: `claude-sonnet-5-5` for every implement session on both sides. There is no Opus implement session to compare.
- Main-thread request parameters (model, betas, effort `medium`, thinking, max tokens) are identical in all windows. Effort, speed, service tier and region in the replies are identical too.
- The system prompt hash (paths and ids removed) is the same in every session from Nov 25 12:00 to Nov 26. The tool definition hash of the 22 latest sessions before the step is the one all sessions after it have.
- Output tokens per request went from 520 (Nov 25 12:00 to Nov 26 09:00) to 759 (Nov 26 09:00 to 27), and thinking tokens from 95 to 176. On Dec 6 to 7 they were 490 and 73.

## Attempts to disprove the batching explanation

Ticket 03 found that Sonnet agents began to send more tool calls per turn on Nov 26.

1. **Read count by day.** More batching did not bring more reads. The count shows no step. So batching does not explain any rise in the number of files.
2. **Equal batching.** After the step, the third of sessions with the fewest multi-call turns (29 percent of turns) read 40K characters. Before the step, the third with the most (38 percent) read 39K, on tickets about twice the size (195 against 101 median lines). Text grows without more batching, so the size of each call is a separate change.
3. **Same day, same version.** Claude Code 2.1.332 ran both sides of the step. By 6-hour block, search text per call was 1.2K to 1.7K on Nov 25 and 2.1K to 3.1K from Nov 26 on.
4. **Reversal.** On Dec 6 all Sonnet agents fell back, implement and other flows alike. Calls per turn were 2.6 to 2.7 from 00:00 to 02:59, then 1.3 to 1.7 from 05:00 to 11:59. Implement search text per call was 1.5K to 1.8K, against 3.1K from Nov 26 to Dec 5.
5. **Other model.** Opus 5.5 agents show no step: 1.11 and 1.13 calls per turn, and search text per call did not rise.

Batching and bigger calls appear and leave together. I read them as two signs of one change in the model's behavior. The transcripts cannot prove where that change was made.

On Dec 7 the non-implement Sonnet agents were high again (2.04 calls per turn, 76 agents). Only 6 implement sessions ran. The behavior is not stable.

## The launch note read

- `server/sched/launch.go:117` holds `closeVerbNote`, one sentence of 145 characters. `launchNote` adds it for every implement and verify launch.
- A non-empty note goes to `<epic>/launch/<ticket>-note.md`, and the prompt tells the agent to read it first (`server/sched/launchnote.go`, `harness/systemprompt.go:87`).
- `70971ecb7` added the sentence. It was authored on Nov 27 10:34 and landed on Nov 28 15:31. The share of implement sessions that read a note went from 0 to 1 percent a day to 100 percent on Nov 29.
- It costs one extra call per session. The text is small, so the cost effect is small. I did not price it alone.

## How cost per ticket stayed flat

Cost parts per matched ticket:

| | A | B |
|---|---|---|
| Cache read | $0.215 (2.15M tokens) | $0.172 (1.72M) |
| Cache write | $0.231 (58K tokens) | $0.333 (85K) |
| Output | $0.139 (13.9K tokens) | $0.165 (16.5K) |
| Requests | 28.4 | 23.0 |
| First request context, median | 42.8K | 36.1K |
| Last request context, median | 73.6K | 89.7K |

- Fewer turns, because each turn carries more calls. This saves cache reads.
- A smaller start context from about Nov 28. It also makes each turn cheaper. The `Artifact` tool left the tool list then (`3ba77db34`, Nov 29). I did not trace the whole drop.
- Bigger results raise cache writes, which is the largest increase.
- Retries did not change (1.000 and 1.004 implement sessions per ticket). The model did not change.
- "Flat" holds across the step itself ($0.74 to $0.72, standardized). Against side A it is a rise of about 14 percent at equal size.

## Comparison with the gx-evolve cause

- Same: starts on Nov 26 with no skill, model id or version change.
- Different: implement agents do not search outside their task. They read no run log, raw log or transcript on either side. Reads of changed files are the same share of reads (45 percent, ticket files left out), and search calls fell.
- The likely shared trigger is the model behavior. In evolve, an open role, it led to new targets. In implement, a bounded role, it led to bigger pieces of the same targets.
- Digests copy tool results, so more result text per implement session makes bigger digests. The sessions are not longer in turns. I did not rebuild a digest to measure the share.

## Candidate fixes

None is picked.

1. Remove the launch note read. Either drop `closeVerbNote` where `skills/gx-implement` already says it, or put the note text into the per-launch prompt file so there is nothing to read (`server/sched/launchnote.go`).
2. Bound what one call returns for implement agents, in the one place all flows share: the loop prompt or `skills/gx-implement` (ranged reads, no wide context flags). Not tested, and the behavior already reversed once.
3. Enforce the bound in `gx agent guard-bash` or a Claude Code output limit setting instead of prose. Not tested.
4. Give the implement ticket the file paths and line ranges it needs, so there is less to search.
5. Add calls per turn and tool result text per session to the cost monitoring (`ralphloop/metrics`), so a model-side change is visible with no gx commit.
6. Change nothing for implement. At equal size the step moved cost little.

Any before and after measurement of a fix that starts on Dec 6 or later is confounded by the fall back. Compare runs with the same behavior, which calls per turn shows.

## Limits

- Diff size is a rough measure of task size.
- The read parser works on shell text. It can miss a file read inside a script, and it counts a glob as one file.
- The Read tool adds line numbers, so a shift from `sed` to Read adds some characters by itself. I did not measure that share.
- Reads and turns were already higher on Nov 22 to 26 than on side A. I did not find why.
- A file that the ticket did not change can still be needed for the change. The "changed" split does not say that other reads were waste.
- Dec 6 to 7 is a small window, and its tickets come from few epics.
- Claude Code deletes old transcripts, so a later rerun loses the oldest days.

## Probe commands

The scripts read local files, git history and the ticket store. They call no model and no `gx` command. `load.py` takes `lib.py` straight from the findings file of ticket 03 on branch `research/interactive-cost-cause`. Save the blocks below in `$SCRATCH` under the names in their headings.

```sh
SCRATCH=/path/to/your/scratchpad
export REPO=/path/to/a/gx/checkout
python3 -I $SCRATCH/load.py $SCRATCH/all.pickle              # every session since Nov 7
python3 -I $SCRATCH/impl.py $SCRATCH/all.pickle build        # implement sessions with diff sizes
python3 -I $SCRATCH/impl.py $SCRATCH/all.pickle match        # matched tickets and size bands
python3 -I $SCRATCH/impl.py $SCRATCH/all.pickle reads        # read targets
python3 -I $SCRATCH/impl.py $SCRATCH/all.pickle days         # by day, window and 6 hours
python3 -I $SCRATCH/impl.py $SCRATCH/all.pickle control      # models, size bands, equal batching
python3 -I $SCRATCH/std.py $SCRATCH/all.pickle               # standardized windows
python3 -I $SCRATCH/kind.py $SCRATCH/all.pickle              # pairs of the same epic kind
python3 -I $SCRATCH/shape.py $SCRATCH/all.pickle             # how each call is made
python3 -I $SCRATCH/fields.py $SCRATCH/all.pickle            # request fields, hashes, 6-hour blocks
python3 -I $SCRATCH/cost.py $SCRATCH/all.pickle              # cost parts, Dec 6 edge, other agents
python3 -I $SCRATCH/note.py $SCRATCH/all.pickle              # the launch note
git log --since=2026-11-23 --format='%h A=%ad C=%cd %s' --date=format:'%m-%d %H:%M' -- skills/gx-implement skills/gx-to-tickets harness/systemprompt.go server/sched/launch.go
```

### load.py

```python
"""Load lib.py from the sibling findings file (no copy on disk) and cache all sessions."""
import re, subprocess, types, sys, pickle, os

DOC = "research/interactive-cost-cause:docs/research/usage-cost-watch-review-merge-cost-interactive-cause.md"
REPO = os.environ.get("REPO", os.getcwd())


def lib():
    md = subprocess.check_output(["git", "-C", REPO, "show", DOC], text=True)
    src = md.split("### lib.py", 1)[1].split("```python\n", 1)[1].split("\n```", 1)[0]
    m = types.ModuleType("lib")
    exec(compile(src, "lib.py", "exec"), m.__dict__)
    return m


if __name__ == "__main__":
    runs = lib().build()
    pickle.dump(runs, open(sys.argv[1], "wb"))
    print(len(runs), "sessions", sum(len(r["subs"]) for r in runs), "subagents")
```

### impl.py

```python
"""impl.py CACHE build|match|reads|days|control   (env REPO = a gx checkout)"""
import sys, os, re, glob, pickle, shlex, hashlib, subprocess, collections as C, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import load

lib = load.lib()
cache, section = sys.argv[1], sys.argv[2]
HOME = os.path.expanduser("~")
A, B = ("2026-11-14", "2026-11-22"), ("2026-11-28", "2026-12-08")
mean = lambda L: S.mean(L) if L else 0
med = lambda L: S.median(L) if L else 0


def diffs():
    out = subprocess.check_output(["git", "-C", load.REPO, "log", "--all", "--no-merges", "--since=2026-11-10", "--numstat",
                                   "--format=@%s"], text=True, errors="replace")
    commits, cur = [], None
    for line in out.splitlines():
        if line.startswith("@"):
            cur = [line[1:], []]
            commits.append(cur)
        elif line.strip() and cur:
            a, d, p = line.split("\t", 2)
            cur[1].append((0 if a == "-" else int(a), 0 if d == "-" else int(d), p))
    lines, files, seen = C.Counter(), C.defaultdict(set), set()
    for subj, fs in commits:
        m = re.match(r"([\w.-]+)/(\d+[a-z0-9]*):", subj)
        key = (subj, tuple(fs))
        if not m or key in seen:
            continue
        seen.add(key)
        for a, d, p in fs:
            lines[m.groups()] += a + d
            files[m.groups()].add(p)
    return lines, files


def ticket_of(r):
    m = re.search(r"<command-args>\s*gx:([\w.-]+)/(\d+[a-z0-9]*)", lib.real_prompts(r)[0]["t"])
    return m.groups() if m else None


def rel(p):
    p = p.strip("'\"")
    p = re.sub(r"^%s/dev/gx/[^/]+/" % HOME, "", p)
    return p[2:] if p.startswith("./") else p


READERS = ("cat", "sed", "head", "tail", "nl", "awk", "bat")


def segments(cmd):
    lex = shlex.shlex(cmd.replace("\n", " ; "), posix=True, punctuation_chars=";&|<>()")
    lex.whitespace_split = True
    try:
        toks = list(lex)
    except ValueError:
        toks = cmd.split()
    seg = []
    for t in toks:
        if t and set(t) <= set(";&|()"):
            if seg:
                yield seg
            seg = []
        else:
            seg.append(t)
    if seg:
        yield seg


def read_targets(t):
    if t["name"] == "Read":
        return [t["input"].get("file_path", "")]
    if t["name"] != "Bash":
        return []
    out = []
    for seg in segments(t["input"].get("command", "")):
        if seg[0] not in READERS or (seg[0] == "sed" and "-i" in seg):
            continue
        if any(x in (">", ">>") for x in seg) and not any(re.match(r"\d?>&?\d?$", x) for x in seg):
            continue
        args = [a for a in seg[1:] if not a.startswith("-") and re.match(r"^[~$\w./{}*-]+$", a)
                and ("/" in a or re.search(r"\.[A-Za-z]{1,5}$", a)) and not re.match(r"^[\d,$]+p$|^/dev/|^\d", a)]
        out += args
    return out


def classify(p, changed):
    r = rel(p)
    if "run-log" in r:
        return "run-log"
    if "raw.log" in r:
        return "raw.log"
    if re.search(r"\.claude/projects/.*\.jsonl", r):
        return "claude transcript"
    if re.search(r"scratchpad|tool-results|^/private/tmp|^/tmp|/var/folders|^\$", r):
        return "scratch or saved output"
    if any(r == c or r.endswith("/" + c) for c in changed):
        return "changed by ticket"
    if "/gx/tickets/" in r or "/.scratch/" in r:
        return "ticket file"
    if not r.endswith(".go") and re.search(r"(^|/)(skills|\.ai|\.claude|docs)/|SKILL\.md|CLAUDE\.md|AGENTS\.md|\.md$", r):
        return "skill or doc text"
    near = os.path.dirname(r) in {os.path.dirname(c) for c in changed}
    if r.endswith(".go"):
        return "Go, same folder as change" if near else "Go, elsewhere"
    if re.search(r"\.(tsx?|jsx?|css|html|vue|svelte)$", r):
        return "web, same folder as change" if near else "web, elsewhere"
    return "other file"


def git_kind(t):
    c = t["input"].get("command", "") if t["name"] == "Bash" else ""
    if re.search(r"(^|[;&|(]\s*)git\b[^;&|\n]*?\s(log|show|blame)\b", c, re.M):
        return "git history"
    if re.search(r"(^|[;&|(]\s*)git\b[^;&|\n]*?\s(diff|status)\b", c, re.M):
        return "git diff/status"


def other_kind(t):
    c = t["input"].get("command", "") or ""
    if git_kind(t):
        return git_kind(t)
    if lib.is_search(t):
        return "search (rg/grep/fd)"
    if t["name"] == "LSP" or c.startswith("gopls"):
        return "LSP/gopls"
    if re.search(r"\bgx tickets\b", c):
        return "gx tickets"
    if re.search(r"\bgx (check|brief)\b|\bgo (test|build|vet)\b|\bpnpm\b", c):
        return "test/check/build"
    if t["name"] in ("Edit", "Write"):
        return "edit"
    if t["name"] == "Skill":
        return "skill load"
    return "other call"


def session(r, changed):
    ag = lib.agents(r)
    tools = [t for a in ag for t in a["tools"]]
    turns = [t for a in ag for t in a["turns"]]
    reads, cats, chars, files = 0, C.Counter(), C.Counter(), []
    readcalls = 0
    for t in tools:
        tg = read_targets(t)
        if tg:
            readcalls += 1
            for p in tg:
                k = classify(p, changed)
                cats[k] += 1
                chars[k] += t["rchars"] / len(tg)
                files.append(rel(p))
            reads += len(tg)
        else:
            chars[other_kind(t)] += t["rchars"]
    return {"sessions": 1, "turns": len(turns), "calls": len(tools), "reads": reads, "readcalls": readcalls,
            "Read tool": sum(t["name"] == "Read" for t in tools), "distinct": len(set(files)),
            "rg": sum(lib.is_search(t) for t in tools), "git": sum(git_kind(t) == "git history" for t in tools),
            "cost": r["main"]["cost"] + sum(s["cost"] for s in r["subs"]), "subs": len(r["subs"]),
            "result": sum(t["rchars"] for t in tools), "readchars": sum(v for k, v in chars.items() if k in READ_CATS),
            "cats": cats, "chars": chars, "multi": sum(t["ntools"] > 1 for t in turns), "edits": sum(t["name"] in ("Edit", "Write") for t in tools)}


READ_CATS = ("run-log", "raw.log", "claude transcript", "scratch or saved output", "changed by ticket", "ticket file",
             "skill or doc text", "Go, same folder as change", "Go, elsewhere", "web, same folder as change", "web, elsewhere", "other file")


def add(x, y):
    for k, v in y.items():
        if isinstance(v, C.Counter):
            x.setdefault(k, C.Counter()).update(v)
        else:
            x[k] = x.get(k, 0) + v


def implement(runs):
    lines, files = diffs()
    L = []
    for r in runs:
        if lib.flow(r) != "gx-implement" or r["start"] < "2026-11-14" or "/dev/gx/" not in r["main"]["cwd"]:
            continue
        k = ticket_of(r)
        if not k or not r["main"]["turns"]:
            continue
        s = session(r, files.get(k, set()))
        s.update(start=r["start"], key=k, path=r["path"], lines=lines.get(k, 0), model=r["main"]["turns"][0]["model"],
                 version=max(r["main"]["versions"], key=r["main"]["versions"].get))
        L.append(s)
    return L


def body_len(key):
    for base in (lib.STORE, lib.STORE + "/.archive"):
        for p in glob.glob("%s/%s/issues/%s-*.md" % (base, key[0], key[1])):
            txt = open(p, errors="replace").read()
            parts = re.split(r"^## ", txt, flags=re.M)[1:]
            return sum(len(x) for x in parts if not re.match(r"(Summary|Resolution|Iteration|Comments|Log|Verified|Metrics)", x))


if section == "build":
    pickle.dump(implement(pickle.load(open(cache, "rb"))), open(cache + ".impl", "wb"))
    print("ok")
    sys.exit()
L = pickle.load(open(cache + ".impl", "rb"))


def tickets(side, sonnet=True):
    T = {}
    for s in L:
        if side[0] <= s["start"][:10] < side[1]:
            t = T.setdefault(s["key"], {"key": s["key"], "lines": s["lines"], "models": set(), "start": s["start"]})
            t["models"].add(s["model"])
            add(t, {k: v for k, v in s.items() if isinstance(v, (int, float, C.Counter)) and k != "lines"})
    # a ticket with sessions outside the window is cut, so drop it
    outside = {s["key"] for s in L if not side[0] <= s["start"][:10] < side[1]}
    return [t for k, t in T.items() if k not in outside and t["lines"] > 0 and (not sonnet or t["models"] == {"claude-sonnet-5-5"})]


def matched():
    a, b = tickets(A), tickets(B)
    free = sorted(b, key=lambda t: (t["lines"], t["key"]))
    pairs = []
    for t in sorted(a, key=lambda t: (hashlib.md5("/".join(t["key"]).encode()).hexdigest())):
        best = min(free, key=lambda u: (abs(u["lines"] - t["lines"]), u["key"]), default=None)
        if best and abs(best["lines"] - t["lines"]) <= max(5, 0.15 * t["lines"]):
            free.remove(best)
            pairs.append((t, best))
    return a, b, pairs


KEYS = ("sessions", "turns", "calls", "reads", "readcalls", "Read tool", "distinct", "rg", "git", "edits", "multi", "result", "readchars", "cost")

if section == "match":
    a, b, pairs = matched()
    print("tickets A %d B %d pairs %d" % (len(a), len(b), len(pairs)))
    for name, X in (("A matched", [p[0] for p in pairs]), ("B matched", [p[1] for p in pairs]), ("A all", a), ("B all", b)):
        bl = [body_len(t["key"]) for t in X]
        print(name, "lines med %d mean %.0f | body med %d" % (med([t["lines"] for t in X]), mean([t["lines"] for t in X]), med([v for v in bl if v])))
        print("   mean", " ".join("%s=%.2f" % (k, mean([t[k] for t in X])) for k in KEYS))
        print("   med ", " ".join("%s=%.2f" % (k, med([t[k] for t in X])) for k in KEYS))
    print("by size bucket (all tickets)")
    for lo, hi in ((1, 50), (50, 150), (150, 350), (350, 10**9)):
        for name, X in (("A", a), ("B", b)):
            Y = [t for t in X if lo <= t["lines"] < hi]
            print("  %d-%s %s n=%d" % (lo, hi if hi < 10**9 else "", name, len(Y)), " ".join("%s=%.1f" % (k, mean([t[k] for t in Y])) for k in ("calls", "reads", "readchars", "rg", "turns")), "$%.2f" % mean([t["cost"] for t in Y]))

if section == "reads":
    a, b, pairs = matched()
    for name, X in (("A matched", [p[0] for p in pairs]), ("B matched", [p[1] for p in pairs]), ("A all", a), ("B all", b)):
        cats, chars = C.Counter(), C.Counter()
        for t in X:
            cats.update(t["cats"]); chars.update(t["chars"])
        n = len(X)
        print(name, "n", n)
        for k in READ_CATS:
            print("   read %-28s %.2f per ticket  %6.0f chars" % (k, cats[k] / n, chars[k] / n))
        for k, v in chars.most_common():
            if k not in READ_CATS:
                print("   call %-28s %6.0f chars" % (k, v / n))
        print("   chars per read call %.0f" % (sum(chars[k] for k in READ_CATS) / max(1, sum(t["readcalls"] for t in X))))

if section == "days":
    def row(name, X):
        if X:
            n = len(X)
            print("%-16s n=%3d lines %4.0f | turns %4.1f calls/turn %.2f multi %2.0f%% | reads %4.1f readK %5.1f rg %4.1f git %.1f resultK %5.1f | $%.2f" % (
                name, n, med([s["lines"] for s in X]), mean([s["turns"] for s in X]), sum(s["calls"] for s in X) / sum(s["turns"] for s in X),
                100 * sum(s["multi"] for s in X) / sum(s["turns"] for s in X), mean([s["reads"] for s in X]), mean([s["readchars"] for s in X]) / 1000,
                mean([s["rg"] for s in X]), mean([s["git"] for s in X]), mean([s["result"] for s in X]) / 1000, mean([s["cost"] for s in X])))
    S5 = [s for s in L if s["model"] == "claude-sonnet-5-5"]
    for d in sorted({s["start"][:10] for s in S5}):
        row(d[5:], [s for s in S5 if s["start"][:10] == d])
    print("-- Nov 25-27 by 6h and version")
    for s in S5:
        s["blk"] = "%s %02dh %s" % (s["start"][5:10], int(s["start"][11:13]) // 6 * 6, s["version"])
    for b_ in sorted({s["blk"] for s in S5 if "2026-11-24" <= s["start"] < "2026-11-28"}):
        row(b_, [s for s in S5 if s["blk"] == b_])

if section == "control":
    print("models", C.Counter((s["model"], s["start"] >= "2026-11-26T09") for s in L))
    print("-- reads per session by line bucket, before and after the step")
    for name, lo, hi in (("before", "2026-11-22T10", "2026-11-26T09"), ("after", "2026-11-26T09", "2026-11-27T10")):
        X = [s for s in L if s["model"] == "claude-sonnet-5-5" and lo <= s["start"] < hi and s["lines"]]
        for l, h in ((1, 50), (50, 150), (150, 350), (350, 10**9)):
            Y = [s for s in X if l <= s["lines"] < h]
            print(name, l, "n=%d reads %.1f readK %.1f rg %.1f calls %.1f" % (len(Y), mean([s["reads"] for s in Y]), mean([s["readchars"] for s in Y]) / 1000, mean([s["rg"] for s in Y]), mean([s["calls"] for s in Y])))
    print("-- sessions split by share of multi-call turns")
    for name, lo, hi in (("before", "2026-11-14", "2026-11-26T09"), ("after", "2026-11-26T09", "2027")):
        X = sorted([s for s in L if s["model"] == "claude-sonnet-5-5" and lo <= s["start"] < hi and s["lines"]], key=lambda s: s["multi"] / s["turns"])
        q = len(X) // 3
        for tag, Y in (("low", X[:q]), ("mid", X[q:2 * q]), ("high", X[2 * q:])):
            print(name, tag, "multi %.0f%% lines %d reads %.1f readK %.1f" % (
                100 * sum(s["multi"] for s in Y) / sum(s["turns"] for s in Y), med([s["lines"] for s in Y]),
                mean([s["reads"] for s in Y]), mean([s["readchars"] for s in Y]) / 1000))
```

### std.py

```python
"""std.py CACHE : per window and per day, weighted to side A's mix of epic kind x diff size (Sonnet 5.5 sessions)"""
import sys, os, collections as C, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
sys.argv = [sys.argv[0], sys.argv[1], "none"]
import impl


def cell(s):
    kind = "impl" if s["key"][0].endswith("-impl") else "follow"
    return kind, sum(s["lines"] >= x for x in (50, 150, 350))


L = [s for s in impl.L if s["model"] == "claude-sonnet-5-5" and s["lines"] > 0]
base = C.Counter(cell(s) for s in L if "2026-11-14" <= s["start"] < "2026-11-22")
M = {"reads": lambda s: s["reads"] - s["cats"]["ticket file"], "distinct": lambda s: s["distinct"] - min(s["distinct"], 1 if s["cats"]["ticket file"] else 0),
     "readK": lambda s: s["readchars"] / 1000, "searchK": lambda s: s["chars"]["search (rg/grep/fd)"] / 1000, "rg": lambda s: s["rg"], "turns": lambda s: s["turns"], "$": lambda s: s["cost"]}


def row(name, X):
    cells = C.defaultdict(list)
    for s in X:
        cells[cell(s)].append(s)
    used = [c for c in cells if base[c]]
    w = sum(base[c] for c in used)
    cover = w / sum(base.values())
    print("%-18s n=%4d cover %3.0f%% " % (name, len(X), 100 * cover) + " ".join(
        "%s %.2f" % (k, sum(base[c] * S.mean(f(s) for s in cells[c]) for c in used) / w) for k, f in M.items()))


for name, lo, hi in (("A 11-14..21", "2026-11-14", "2026-11-22"), ("11-22..26 09h", "2026-11-22", "2026-11-26T09"), ("11-26 09h..27", "2026-11-26T09", "2026-11-28"),
                     ("11-28..30", "2026-11-28", "2026-12-01"), ("12-01..12-03 13h", "2026-12-01", "2026-12-03T13"), ("12-03 13h..05", "2026-12-03T13", "2026-12-06"), ("12-06..07", "2026-12-06", "2027")):
    row(name, [s for s in L if lo <= s["start"] < hi])
print("-- by day")
for d in sorted({s["start"][:10] for s in L}):
    X = [s for s in L if s["start"][:10] == d]
    if len(X) >= 40:
        row(d[5:], X)
```

### kind.py

```python
"""kind.py CACHE : matched-size comparison split by epic kind; read counts without ticket files"""
import sys, os, hashlib, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
sys.argv = [sys.argv[0], sys.argv[1], "none"]
import impl
mean = lambda v: S.mean(v) if v else 0


def kind(t):
    return "planned (-impl)" if t["key"][0].endswith("-impl") else "follow-up epic" if "follow-ups" in t["key"][0] else "other"


a, b = impl.tickets(impl.A), impl.tickets(impl.B)
for k in ("planned (-impl)", "follow-up epic", "other"):
    free = [t for t in b if kind(t) == k]
    pairs = []
    for t in sorted([t for t in a if kind(t) == k], key=lambda t: hashlib.md5("/".join(t["key"]).encode()).hexdigest()):
        u = min(free, key=lambda u: (abs(u["lines"] - t["lines"]), u["key"]), default=None)
        if u and abs(u["lines"] - t["lines"]) <= max(5, 0.15 * t["lines"]):
            free.remove(u)
            pairs.append((t, u))
    print(k, "tickets A %d B %d pairs %d" % (sum(kind(t) == k for t in a), sum(kind(t) == k for t in b), len(pairs)))
    for name, i in (("A", 0), ("B", 1)):
        X = [p[i] for p in pairs]
        if X:
            print("   %s lines %.0f reads %.2f without ticket files %.2f distinct %.2f readK %.1f rg %.1f turns %.1f $%.2f" % (
                name, mean([t["lines"] for t in X]), mean([t["reads"] for t in X]), mean([t["reads"] - t["cats"]["ticket file"] for t in X]),
                mean([t["distinct"] for t in X]), mean([t["readchars"] for t in X]) / 1000, mean([t["rg"] for t in X]), mean([t["turns"] for t in X]), mean([t["cost"] for t in X])))
```

### shape.py

```python
"""shape.py CACHE : how each read and search call is made, per window (gx-implement, Sonnet 5.5, main + subagents)"""
import sys, os, re, pickle, collections as C, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
sys.argv, cache = [sys.argv[0], sys.argv[1], "none"], sys.argv[1]
import impl
lib = impl.lib
runs = {r["path"]: r for r in pickle.load(open(cache, "rb"))}
L = [s for s in impl.L if s["model"] == "claude-sonnet-5-5"]
W = (("11-14..21", "2026-11-14", "2026-11-22"), ("11-22..26 09h", "2026-11-22", "2026-11-26T09"), ("11-26 09h..27", "2026-11-26T09", "2026-11-28"),
     ("11-28..30", "2026-11-28", "2026-12-01"), ("12-01..12-03 13h", "2026-12-01", "2026-12-03T13"), ("12-03 13h..05", "2026-12-03T13", "2026-12-06"),
     ("12-06..07", "2026-12-06", "2027"))
mean = lambda v: S.mean(v) if v else 0
for name, lo, hi in W:
    X = [s for s in L if lo <= s["start"] < hi]
    n = len(X)
    tools = [t for s in X for a in lib.agents(runs[s["path"]]) for t in a["tools"]]
    R = [t for t in tools if t["name"] == "Read"]
    whole = [t for t in R if not t["input"].get("limit") and not t["input"].get("offset")]
    BR = [t for t in tools if t["name"] == "Bash" and impl.read_targets(t)]
    SR = [t for t in tools if lib.is_search(t) and not impl.read_targets(t)]
    flag = [bool(re.search(r"\b(rg|grep)\b[^|;&\n]*\s-(-context|[A-Za-z]*[ABC]\s?\d)", t["input"].get("command", ""))) for t in SR]
    print("%-17s n=%d | Read/sess %.1f chars/Read %.0f | Bash-read/sess %.1f | search/sess %.1f chars %.0f context-flag %.0f%% | results >8K per sess %.2f | versions %s" % (
        name, n, len(R) / n, mean([t["rchars"] for t in R]), len(BR) / n, len(SR) / n, mean([t["rchars"] for t in SR]), 100 * mean(flag),
        sum(t["rchars"] > 8000 for t in tools) / n, dict(C.Counter(s["version"] for s in X).most_common(3))))
```

### fields.py

```python
"""fields.py CACHE : per-request fields and 6-hour split of gx-implement main sessions"""
import sys, os, re, json, pickle, hashlib, collections as C, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
sys.argv, cache = [sys.argv[0], sys.argv[1], "none"], sys.argv[1]
import impl
lib = impl.lib
runs = {r["path"]: r for r in pickle.load(open(cache, "rb"))}
L = [s for s in impl.L if s["model"] == "claude-sonnet-5-5"]
mean = lambda v: S.mean(v) if v else 0


def block(s):
    return "%s %02dh" % (s["start"][5:10], int(s["start"][11:13]) // 6 * 6)


def norm(x):
    return re.sub(r"/Users/[^\s\"\\]+|[0-9a-f]{8}-[0-9a-f-]{20,}|[0-9a-f]{7,}|\d{4}-\d\d-\d\d[T\d:.Z]*", "X", x)


print("== 6h blocks")
for lo, hi in (("2026-11-25", "2026-11-28"), ("2026-12-03", "2027")):
    X = [s for s in L if lo <= s["start"] < hi]
    for b in sorted({block(s) for s in X}):
        Y = [s for s in X if block(s) == b]
        tools = [t for s in Y for a in lib.agents(runs[s["path"]]) for t in a["tools"]]
        rd = [t["rchars"] for t in tools if impl.read_targets(t)]
        se = [t["rchars"] for t in tools if lib.is_search(t) and not impl.read_targets(t)]
        print(b, "n=%3d calls/turn %.2f chars/read %5.0f chars/search %5.0f" % (
            len(Y), sum(s["calls"] for s in Y) / sum(s["turns"] for s in Y), mean(rd), mean(se)))

print("== request fields per window")
W = (("A 11-14..21", "2026-11-14", "2026-11-22"), ("pre 11-25 12h..26 09h", "2026-11-25T12", "2026-11-26T09"),
     ("post 11-26 09h..27", "2026-11-26T09", "2026-11-27"), ("B 11-28..12-02", "2026-11-28", "2026-12-02"), ("12-03..05", "2026-12-03", "2026-12-06"), ("12-06..07", "2026-12-06", "2027"))
for name, lo, hi in W:
    X = [s for s in L if lo <= s["start"] < hi]
    params, fields = C.defaultdict(C.Counter), C.defaultdict(C.Counter)
    sysh, toolh = C.Counter(), C.Counter()
    think, out, nreq = 0, 0, 0
    for s in X:
        got, seen = set(), set()
        for line in open(s["path"], errors="replace"):
            if '"type":"api-request"' in line and "p" not in got:
                d = json.loads(line)
                if d.get("querySource") == "repl_main_thread":
                    got.add("p")
                    for k, v in d["params"].items():
                        params[k][norm(json.dumps(v, sort_keys=True))] += 1
            elif '"type":"api-request-shape"' in line and "s" not in got:
                got.add("s")
                sh = json.loads(line)["shape"]
                sysh[hashlib.md5(norm(re.sub(r"\d+", "", json.dumps(sh.get("system")))).encode()).hexdigest()[:5]] += 1
                toolh[hashlib.md5(norm(json.dumps(sh.get("tools") or [], sort_keys=True)).encode()).hexdigest()[:5]] += 1
            elif '"type":"assistant"' in line:
                d = json.loads(line)
                m = d.get("message") or {}
                u = m.get("usage") or {}
                if m.get("id") in seen or not u:
                    continue
                seen.add(m.get("id"))
                nreq += 1
                out += u.get("output_tokens") or 0
                think += (u.get("output_tokens_details") or {}).get("thinking_tokens") or 0
                for k, v in (("effort", d.get("effort")), ("speed", u.get("speed")), ("tier", u.get("service_tier")), ("geo", u.get("inference_geo"))):
                    fields[k][str(v)] += 1
    print(name, "n=%d requests %d out/req %.0f thinking/req %.0f" % (len(X), nreq, out / max(1, nreq), think / max(1, nreq)))
    for k, v in fields.items():
        print("     ", k, dict(v.most_common(3)))
    for k, v in params.items():
        print("      param", k, [(hashlib.md5(val.encode()).hexdigest()[:5], n) for val, n in v.most_common(3)])
    print("      system hashes", dict(sysh.most_common(3)), "tool hashes", dict(toolh.most_common(3)))
```

### cost.py

```python
"""cost.py CACHE : cost parts per matched ticket, retries, the Dec 6 edge and other agents as a control"""
import sys, os, json, pickle, collections as C, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
sys.argv, cache = [sys.argv[0], sys.argv[1], "none"], sys.argv[1]
import impl
lib = impl.lib
runs = {r["path"]: r for r in pickle.load(open(cache, "rb"))}
mean = lambda v: S.mean(v) if v else 0


def parts(path):
    r = runs[path]
    out = C.Counter()
    for p in [r["path"]] + [s["path"] for s in r["subs"]]:
        seen = {}
        for line in open(p, errors="replace"):
            if '"type":"assistant"' in line:
                d = json.loads(line)
                m = d.get("message") or {}
                u = m.get("usage")
                if u and not str(m.get("model")).startswith("<"):
                    seen[(m.get("id"), d.get("requestId"))] = (m.get("model"), u)
        for model, u in seen.values():
            keys = {"input": ("input_tokens",), "cache read": ("cache_read_input_tokens",), "cache write": ("cache_creation_input_tokens", "cache_creation"), "output": ("output_tokens",)}
            for name, ks in keys.items():
                out["$ " + name] += lib.turn_cost(model, {k: u.get(k) for k in ks})
            out["Mtok read"] += (u.get("cache_read_input_tokens") or 0) / 1e6
            out["Ktok written"] += (u.get("cache_creation_input_tokens") or 0) / 1e3
            out["Ktok out"] += (u.get("output_tokens") or 0) / 1e3
            out["requests"] += 1
    return out


a, b, pairs = impl.matched()
keys = {"A": {p[0]["key"] for p in pairs}, "B": {p[1]["key"] for p in pairs}}
win = {"A": impl.A, "B": impl.B}
for side in "AB":
    X = [s for s in impl.L if s["key"] in keys[side] and win[side][0] <= s["start"][:10] < win[side][1]]
    tot = C.Counter()
    for s in X:
        tot.update(parts(s["path"]))
    n = len(keys[side])
    print(side, {k: round(v / n, 3) for k, v in sorted(tot.items())})
    print("   start ctx med %.1fK | last ctx med %.1fK" % (
        S.median(runs[s["path"]]["main"]["turns"][0]["ctx"] for s in X) / 1000, S.median(runs[s["path"]]["main"]["turns"][-1]["ctx"] for s in X) / 1000))
for side, X in (("A", a), ("B", b)):
    print("retries", side, "mean %.3f" % mean([t["sessions"] for t in X]))


def agent_rows(filterfn, lo, hi):
    calls, turns, se, rd, n = 0, 0, [], [], 0
    for r in runs.values():
        for ag in lib.agents(r):
            T = [t for t in ag["turns"] if lo <= t["ts"] < hi and filterfn(r, t["model"])]
            if not T or not (lo <= ag["turns"][0]["ts"] < hi):
                continue
            n += 1
            turns += len(T)
            calls += sum(t["ntools"] for t in T)
            se += [t["rchars"] for t in ag["tools"] if lib.is_search(t) and not impl.read_targets(t)]
            rd += [t["rchars"] for t in ag["tools"] if impl.read_targets(t)]
    return "agents %4d calls/turn %.2f chars/search %5.0f chars/read %5.0f" % (n, calls / max(1, turns), mean(se), mean(rd))


E = (("11-19..26 09h", "2026-11-19", "2026-11-26T09"), ("11-26 09h..12-06", "2026-11-26T09", "2026-12-06T00"),
     ("12-06 00h..06h", "2026-12-06T00", "2026-12-06T06"), ("12-06 06h..12h", "2026-12-06T06", "2026-12-06T12"), ("12-06 12h..24h", "2026-12-06T12", "2026-12-07T00"), ("12-07", "2026-12-07", "2027"))
for name, fn in (("sonnet, not gx-implement", lambda r, m: m.startswith("claude-sonnet-5-5") and lib.flow(r) != "gx-implement"),
                 ("sonnet gx-implement", lambda r, m: m.startswith("claude-sonnet-5-5") and lib.flow(r) == "gx-implement"),
                 ("opus 5.5, all flows", lambda r, m: m.startswith("claude-opus-5-5"))):
    for w, lo, hi in E:
        print("%-26s %-18s %s" % (name, w, agent_rows(fn, lo, hi)))
H = C.defaultdict(lambda: [0, 0])
for r in runs.values():
    for ag in lib.agents(r):
        for t in ag["turns"]:
            if "2026-12-05T18" <= t["ts"] < "2026-12-06T12" and t["model"].startswith("claude-sonnet-5-5"):
                h = H[t["ts"][5:13]]
                h[0] += t["ntools"]; h[1] += 1
for k, v in sorted(H.items()):
    print(k, "turns %4d calls/turn %.2f" % (v[1], v[0] / v[1]))
```

### note.py

```python
"""note.py CACHE : share of implement sessions that read a launch note, by day, and the note's first line"""
import sys, os, re, json, collections as C
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
sys.argv = [sys.argv[0], sys.argv[1], "none"]
import impl
has = C.defaultdict(list)
heads = C.Counter()
for s in sorted(impl.L, key=lambda s: s["start"]):
    ids, got = set(), False
    for line in open(s["path"], errors="replace"):
        if "-note.md" not in line and not ids:
            continue
        d = json.loads(line)
        c = (d.get("message") or {}).get("content")
        for x in c if isinstance(c, list) else []:
            if x.get("type") == "tool_use" and re.search(r"/launch/[\w]+-note\.md", json.dumps(x.get("input"))):
                ids.add(x["id"])
                got = True
            if x.get("type") == "tool_result" and x.get("tool_use_id") in ids:
                t = x.get("content") if isinstance(x.get("content"), str) else " ".join(y.get("text", "") for y in x.get("content") or [])
                first = re.sub(r"^\s*\d+\t", "", t.split("\n")[0])
                heads[re.sub(r"\d+|gx:\S+", "N", first)[:70]] += 1
    has[s["start"][5:10]].append(got)
print(" ".join("%s:%d%%" % (d, 100 * sum(v) / len(v)) for d, v in sorted(has.items())))
print(heads.most_common(6))
```
