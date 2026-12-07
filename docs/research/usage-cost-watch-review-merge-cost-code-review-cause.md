# Why gx-code-review runs got longer: cause from the transcripts

Map ticket `gx:usage-cost-watch-review-merge-cost/01` (Code review growth cause). All figures come from Claude Code transcripts under `~/.claude/projects/`: 94 `/gx-code-review` main sessions from Nov 7 to Dec 7 and their 476 subagents. Assistant messages are counted once per (message id, request id) and priced with the table in `ralphloop/metrics/pricing.go` (read at `f2730725c`). No run was replayed. Dates are 2026, UTC. A "run" is one main session plus its subagents. A "turn" is one assistant response.

## Summary

- The largest part of the step is bigger work. The first expensive run is Nov 28 13:16 ($12.13, a follow-ups epic with 131 commits and 13 subagents). It loaded the same skill text as the cheap runs of Nov 23 to 26.
- The Spec subagents carry 76 percent of the extra cost per run. gx starts one Spec subagent per 12 tickets, and each one is told to read the diff of the whole epic. Cost therefore grows with tickets times diff size.
- A second, smaller cause is a gx instruction. Commit `3613746fa` (Nov 27) told reviewers to read each diff chunk of their scope in full. It reached the sessions on Nov 29. At equal epic size, Spec subagents then read about 2.3 times as much diff text, and a run cost about 20 percent more.
- This is not the `gx-evolve` cause. No code review agent read `run-log.jsonl`, an agent `raw.log` or a Claude transcript in any period. At equal size the Spec subagents ran as many searches as before.
- A2 holds for code review in part. Bigger epics are real, and gx's skill and bundle layout multiply their cost.

## The two figures in the ticket

They are mean cost per run, subagents included (`figures.py`).

| Window | Runs | Mean | Median | Mean turns |
|---|---|---|---|---|
| Nov 14 to 27 | 41 | $2.88 | $2.56 | 82 |
| Nov 28 to Dec 4 | 18 | $8.94 | $6.70 | 172 |
| Dec 5 to Dec 6 19:13 | 5 | $3.94 | $3.04 | 113 |
| Dec 5 to Dec 7 | 7 | $3.65 | $3.04 | 104 |
| Nov 28 to Dec 7 | 25 | $7.46 | $4.05 | 153 |

So "$2.90, 80 turns" is the mean of Nov 14 to 27. "$8.70, 170 turns" is the week of Nov 28 and "$4" is the week that started Dec 5. This mapping is inferred from the numbers: $8.94 and $3.94 are within 3 percent of the quoted values, and the Initiative does not state its window edges.

## The day the step starts

Median cost per run by day (`overview.py`).

| Day | Runs | Median | Day | Runs | Median |
|---|---|---|---|---|---|
| Nov 14 | 5 | $3.24 | Nov 25 | 5 | $2.45 |
| Nov 15 | 5 | $2.48 | Nov 26 | 3 | $3.18 |
| Nov 16 | 3 | $2.47 | Nov 28 | 4 | $6.70 |
| Nov 17 | 4 | $1.82 | Nov 29 | 4 | $2.89 |
| Nov 18 | 1 | $8.48 | Nov 30 | 2 | $12.00 |
| Nov 19 | 2 | $2.86 | Dec 2 | 4 | $11.31 |
| Nov 21 | 4 | $1.60 | Dec 3 | 4 | $9.89 |
| Nov 22 | 2 | $4.34 | Dec 5 | 2 | $3.72 |
| Nov 23 | 4 | $2.51 | Dec 6 | 4 | $3.55 |
| Nov 24 | 3 | $2.97 | Dec 7 | 1 | $1.79 |

The step starts on Nov 28. It is not a clean step: cheap runs continue after it, and expensive runs happened before it (Nov 18 $8.48, Nov 22 $7.67, both large epics).

## Which part carries the extra cost

Per run, Nov 14 to 21 against Nov 28 to Dec 7 (`table.py`).

| Part | Agents | Turns | Tool calls | `rg`/`grep` calls | Cost | Cost per agent |
|---|---|---|---|---|---|---|
| Main, before | 1 | 28 | 36 | 3.1 | $0.75 | $0.75 |
| Main, after | 1 | 33 | 54 | 4.5 | $0.92 | $0.92 |
| Spec, before | 2.7 | 40 | 47 | 22.4 | $1.28 | $0.48 |
| Spec, after | 5.2 | 89 | 147 | 64.4 | $4.71 | $0.90 |
| Quality, before | 1 | 9 | 12 | 3.7 | $0.47 | $0.47 |
| Quality, after | 1 | 11 | 23 | 4.6 | $1.02 | $0.98 |
| Consultant, before | 1 | 9 | 10 | 7.1 | $0.45 | $0.45 |
| Consultant, after | 1 | 20 | 21 | 15.1 | $0.80 | $0.80 |
| All, before | 5.7 | 87 | 105 | 36.2 | $2.95 | |
| All, after | 8.3 | 153 | 244 | 88.7 | $7.46 | |

Of the $4.51 gap, Spec is $3.43. About $1.22 of that is more Spec agents at the old price and $2.20 is a higher price per agent. Quality adds $0.55, the consultant $0.35 and the main session $0.17. Only one Quality reviewer runs on each side (`gx-thermo-nuclear-code-quality-review`, from the `skills.code-review` setting as printed in run `3d96af7f` line 58).

## Size of the work under review

Size is the churn of the commits whose subject starts `<epic>/` and that were authored before the review (`size.py`). "Code lines" leaves out docs, fixtures and lockfiles. 88 of the 94 runs have a size; the other 6 are in other repos. Commit count stands in for ticket count.

| Window | Sized runs | Median code lines | Median commits | Runs with 30 or more commits |
|---|---|---|---|---|
| Nov 14 to 21 | 20 | 6,584 | 20 | 5 |
| Nov 22 to 27 | 17 | 5,054 | 16 | 1 |
| Nov 28 to Dec 4 | 16 | 11,302 | 48 | 10 |
| Dec 5 to 7 | 7 | 5,081 | 23 | 1 |

At equal commit count (`control.py`, median cost per run):

| Commits | Nov 14 to 21 | Nov 22 to 27 | Nov 28 to Dec 4 | Dec 5 to 7 |
|---|---|---|---|---|
| under 12 | $1.41 (n=5) | $1.25 (3) | $2.24 (1) | $1.56 (2) |
| 12 to 29 | $2.96 (10) | $2.56 (13) | $3.22 (5) | $3.55 (4) |
| 30 to 59 | $4.14 (2) | none | $9.65 (3) | none |
| 60 and more | $5.71 (3) | $7.67 (1) | $14.05 (7) | $7.91 (1) |

The top bands are not equal in size inside the band. The 60-and-more runs of Nov 28 to Dec 4 have a median of 27,000 code lines against 8,700 for Nov 14 to 21.

A fit of cost on code lines and commits, built on Nov 14 to 27, predicts the later runs too low: actual over predicted has a median of 1.64 for Nov 28 to Dec 4 and 1.33 for Dec 5 to 7. Size alone does not explain the step. The fit has few large epics to learn from, so read the first ratio with care.

## The instructions and what changed in them

### Skill text the main session loaded

| Loaded from | Characters | Commits it carries |
|---|---|---|
| Nov 22 | 16,557 | bundle (`dd02927b8`) |
| Nov 23 to Nov 28 | 18,081 | none near the step |
| Nov 29 07:24 | 19,351 | `3613746fa`, `0a31815f1`, `e6ac64258` (all Nov 27) |
| Dec 2 | 20,072 | Nov 30 and Dec 1 commits, among them `021fca392` |
| Dec 5 | 21,208 | Dec 3 commits |
| Dec 7 | 25,186 | `e4db500f1`, `19a6f570a`, `cadab76cf`, `f525f2ef1` (Dec 6) |

Source: `briefs.py`. The Nov 28 runs still loaded the old text. No commit touched `skills/gx-thermo-nuclear-code-quality-review` since Nov 14.

The three Nov 27 commits changed `skills/gx-code-review/SKILL.md` as follows:

- `3613746fa`: diff chunks cut from under 100 KB to at most 50 KB, and "a reviewer reads the index first, then each chunk of its own scope in full, once. If a read comes back cut, it reads the rest". Each report now ends with a `Not read:` line that lists unread chunks, and the ticket records it.
- `0a31815f1`: ticket digests, and one Spec subagent per digest of at most 12 code-changing tickets. The older text already split the Spec axis in ranges of about 12 tickets.
- The "scope" of a reviewer is by area (go, tests, web, docs), not by ticket. A Spec subagent with a 12-ticket range still gets the diff of the whole epic.

### Subagent briefs

The main session writes the briefs from the skill text.

- Before: run `14817edb` (Nov 25, `better-diff-impl`), both Spec briefs: "read it first, then the area diffs once each (diff-go-1, diff-web-1, diff-tests-1, diff-tests-2, diff-docs-1)". The two agents read the go and web diffs and mostly did not read the test diffs.
- After: run `39fb8ae4` (Dec 5, `design-to-initiative-impl`), Spec briefs: "then the diff chunks relevant to your range (B/diff-go-*.diff, diff-web-1.diff, diff-tests-*.diff, diff-docs-*.diff). Read each of those in full". Two of the three agents read nearly every chunk.
- "in full" is in 17 of 84 Spec and Quality briefs under the old text and 130 of 131 under the new (`phrases.py 'in\s+full'`).

### Effect at equal size

Epics with 12 to 29 commits, split by the skill text loaded (`skillsplit.py ... 12 30`). Median code lines are 5,209 and 5,297.

| | Old text (14 runs, Nov 23 to 28) | New text (8 runs, Nov 29 to Dec 6) |
|---|---|---|
| Median run cost | $2.76 | $3.36 |
| Spec: mean cost per agent | $0.53 | $0.68 |
| Spec: diff characters read per agent, median | 74K | 170K |
| Spec: agents that read test diffs | 14% | 73% |
| Quality: mean cost | $0.50 | $0.62 |
| Quality: diff characters read, median | 168K | 257K |
| Consultant: mean cost | $0.50 | $0.56 |

Almost all of the extra cost is cache writes, which is new text entering the context (`matched.py ... 12 30`: Spec cache write per run $0.66 to $0.96, Quality $0.32 to $0.46). The sample is small, and other skill commits landed in the same window. The reading of test diffs is what the `3613746fa` sentence asks for.

## What they read outside the review inputs

Review inputs are the bundle, the tickets and spec, and the files the epic's commits touch. Calls per agent, sized runs, Nov 14 to 21 then Nov 28 to Dec 7 (`table.py`). The categories come from a pattern match on each command, so treat them as close estimates.

| Agent | Other source | Repo-wide search | Git history | Skills and docs | run-log, raw.log, transcripts |
|---|---|---|---|---|---|
| Main | 0.3, 0.4 | 0.1, 0.0 | 3.2, 0.2 | 0.3, 1.4 | 0, 0 |
| Spec | 1.1, 4.4 | 0.6, 0.5 | 1.7, 2.7 | 1.0, 1.3 | 0, 0 |
| Quality | 1.3, 1.7 | 0.2, 0.2 | 0.4, 1.0 | 1.2, 0.9 | 0, 0 |
| Consultant | 1.0, 4.3 | 0.8, 1.0 | 0.5, 0.6 | 1.2, 1.0 | 0, 0 |

What the searches looked for (`samples.py`, a sample of about 20 of the search calls by subagents since Nov 28, of which there are about 770):

- Callers and users of symbols the diff changes, for example `rg -n 'ContextCap|NewForkGuard|...' -g '*.go'` or `rg -n 'FakeCodexDir\(' --type go`.
- The current body of functions next to a change, with `sed -n` or `cat`.
- E2e flow numbers in `webui/e2e/CATALOG.md`.

Since Dec, Spec agents also run `git show <commit>` to read one ticket's diff (`samples.py ... spec git-history`). The skill forbids `git diff` and `git log -p` but does not name `git show`. The area chunks have no per-ticket view.

At equal size (12 to 29 commits, Nov 14 to 27 against Nov 28 on, `matched.py`), the Spec agents of a run made 18.1 searches before and 17.9 after, and 40 then 49 tool calls. The consultant went from 7.2 searches and 9.6 turns to 10.7 and 14.4. That is $0.07 per run. The Dec 1 rule that a bug needs a proven call path (`021fca392`) fits this rise, but I did not isolate it.

## Comparison with the gx-evolve cause

| | gx-evolve | gx-code-review |
|---|---|---|
| Starts | Nov 26, with no skill change | Nov 28, with bigger epics; a skill change adds to it from Nov 29 |
| Helpers read outside their inputs | New: Go source, run-log, raw JSONL | Source reads existed before and the skill asks for them; no run-log, raw.log or transcript reads |
| Searches at equal size | About double | Flat for Spec, up for the consultant |
| What grows | Tool calls outside the digests | Diff text read, times the number of Spec agents |

The `gx-evolve` column comes from `docs/research/usage-cost-watch-evolve-cost-deepread-cause.md` on branch `research/evolve-deepread-cost-cause`.

## Claude Code version and model

`figures.py`, from the `version` and `model` fields.

- Main sessions: `claude-sonnet-5-5` on all 94 runs. Spec and Quality subagents: `claude-sonnet-5-5`. Consultant: `claude-opus-5-5`. No change at the step.
- Versions by first and last run: 2.1.319 (Nov 7 to 15), 2.1.325 (Nov 15 to 18), 2.1.328 (Nov 19 to 21), 2.1.330 (Nov 21 to 24), 2.1.331 (Nov 25), 2.1.332 (Nov 25 20:27 to Nov 30), 2.1.334 (Dec 2 to 7). Subagents carry their main session's version.
- The runs of Nov 25 20:27 and Nov 26 were cheap on 2.1.332, the version of the first expensive run.

## Verdict on A2 and candidate fixes

A2 says the growth has a cause gx can fix in its skills or prompts, not only bigger tickets. For code review it holds in part.

- Bigger work is the largest driver. It is batch epics with many tickets (follow-ups batches, `logout-impl`, `optimize-triage-impl`), not bigger tickets.
- gx controls how that size turns into cost: one Spec agent per 12 tickets, each reading the whole diff, plus the Nov 27 "in full" rule.
- Cost per run is already near the old level when epics are small: the median of Dec 5 to 7 is $3.04 against $2.86 for Nov 14 to 20. At equal size it is still about 20 percent higher.
- No transcript shows whether a cheaper layout finds as many problems.

Candidate fixes, none chosen:

- Have `gx tickets review-bundle` cut the diff per ticket-digest range, so a Spec agent reads only its range's diff. This also removes the need for `git show`.
- Size the Spec ranges by diff size rather than by 12 tickets, so a batch of small tickets gets fewer agents.
- Narrow "read each chunk in full": for example, Spec agents open test and docs chunks only to check a named requirement. The `Not read:` line then needs a matching rule, or it will report every skipped chunk.
- Cap the diff text per reviewer and record what was left out.
- Review large batches in parts, or cap the number of tickets in a follow-ups batch epic.
- Cut the shared files every agent reads again: `index.md` and `deviations.md` (68 KB in run `8b8ebd34`) could be split by range.
- Limit how far the consultant follows a call path.

## Limits

- Nov 28 to Dec 4 has few runs of ordinary size, so the equal-size figures rest on 8 or 9 later runs.
- The effect of the "in full" rule is a before and after comparison. Digest files, chunk sizes and other skill text changed in the same days.
- Commit churn is not the net diff the bundle holds. Where a merge-base was printed, `size.py` also records the net figure; it is much larger for some epics that merged the trunk.

## Probe commands

All scripts read local files and `git` only. They call no model and no `gx` command. Write each script into `$SCRATCH` with a file write, then run these in order.

```sh
SCRATCH=/path/to/your/scratchpad
REPO=/path/to/a/gx/worktree
cd "$SCRATCH"
python3 -I find_sessions.py sessions.tsv                      # every main transcript with its first prompts
python3 -I kinds.py sessions.tsv                              # how many sessions of each kind
python3 -I build.py sessions.tsv gx-code-review cr.pickle     # KIND may be a comma list
python3 -I size.py cr.pickle "$REPO" sizes.json
python3 -I overview.py cr.pickle                              # per run and per day
python3 -I figures.py cr.pickle 2026-11-14..2026-11-28 2026-11-28..2026-12-05 2026-12-05..2026-12-06T19:13 2026-12-05..2026-12-08 2026-11-28..2026-12-08
python3 -I table.py cr.pickle sizes.json 2026-11-14..2026-11-22 2026-11-28..2026-12-08
python3 -I control.py cr.pickle sizes.json
python3 -I matched.py cr.pickle sizes.json 12 30
python3 -I skillsplit.py cr.pickle sizes.json 12 30
python3 -I briefs.py cr.pickle sizes.json
python3 -I phrases.py cr.pickle 'in\s+full'
python3 -I samples.py cr.pickle sizes.json spec,quality,consultant search-other-source,search-repo-wide,transcript,run-log,raw.log 2026-11-28 2026-12-07 55
python3 -I samples.py cr.pickle sizes.json spec git-history 2026-12-02 2026-12-07 14
python3 -I samples.py cr.pickle sizes.json main,spec,quality,consultant run-log,raw.log,transcript 2026-11-14 2026-12-07 4   # prints 0
python3 -I showbrief.py cr.pickle 39fb8ae4 900
python3 -I showbrief.py cr.pickle 14817edb 900
git -C "$REPO" log --since=2026-11-12 --format='%h %ad %s' --date=format:'%m-%d %H:%M' -- skills/gx-code-review
git -C "$REPO" show 3613746fa 0a31815f1 e6ac64258 -U0 -- skills/gx-code-review/SKILL.md
git -C "$REPO" log --since=2026-11-14 --format='%h %ad %s' -- skills/gx-code-reviewer skills/gx-thermo-nuclear-code-quality-review
```

### Reuse for another session kind

- `lib.py`, `find_sessions.py`, `kinds.py`, `build.py`, `overview.py` and `figures.py` work for any kind. A kind is the first slash command, `judge`, or `plain`. Sessions that start with `/clear` have the kind `clear`, so interactive work is spread over `plain` and `clear`. The `judge` match is a word match; check it before relying on it.
- `lib.py` copies the price table. Compare it with `ralphloop/metrics/pricing.go` first.
- `roles.role()` and the categories in `roles.category()` name review roles and review inputs. Change `role()` for a kind with other helpers.
- `roles.PERIODS` holds the date windows.
- `size.py` reads an `<project>:<epic>/NN` command argument, so it fits implement and merge tickets, not interactive sessions.

### find_sessions.py

```python
"""List every main Claude transcript: start, path, first CC version, first prompt heads.
Usage: find_sessions.py OUT.tsv"""
import json, os, sys, glob

ROOT = os.environ.get("PROJ", os.path.expanduser("~/.claude/projects"))


def text_of(c):
    if isinstance(c, list):
        return " ".join(x.get("text", "") for x in c if isinstance(x, dict))
    return c or ""


def head(path, limit=60):
    ts = ver = None
    users = []
    with open(path, errors="replace") as f:
        for n, line in enumerate(f):
            if n > limit or len(users) >= 3:
                break
            try:
                d = json.loads(line)
            except Exception:
                continue
            ts = ts or d.get("timestamp")
            ver = ver or d.get("version")
            if d.get("type") == "user":
                t = text_of(d.get("message", {}).get("content"))
                if t:
                    users.append(t[:600])
    return ts, ver, users


if __name__ == "__main__":
    with open(sys.argv[1], "w") as out:
        rows = []
        for p in glob.glob(ROOT + "/*/*.jsonl"):
            ts, ver, users = head(p)
            if not ts or not users:
                continue
            rows.append((ts, p, ver or "", " || ".join(u[:200] for u in users).replace("\n", " ").replace("\t", " ")))
        rows.sort()
        for r in rows:
            out.write("\t".join(r) + "\n")
        print(len(rows))
```

`sessions.tsv` holds the first words of each prompt. Keep it in the scratchpad and do not commit it.

### lib.py

```python
"""Shared: pricing (copy of ralphloop/metrics/pricing.go), transcript loading, session kinds."""
import json, os, re, glob, collections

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
PAT = re.compile(r"(fable|mythos|opus|sonnet|haiku)((?:-\d+)*)")


def price(model):
    m = PAT.search((model or "").lower())
    tier, ver = ("sonnet", "") if not m else (m.group(1), "-".join(p for p in m.group(2).split("-") if p and len(p) < 8))
    if (tier, ver) not in PRICES:
        ver = next(v for t, v in PRICES if t == tier)
    return tier, ver, PRICES[(tier, ver)]


def cost_parts(model, u):
    tier, ver, p = price(model)
    inp = u.get("input_tokens") or 0
    cr = u.get("cache_read_input_tokens") or 0
    cc = u.get("cache_creation_input_tokens") or 0
    c1 = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens") or 0
    out = u.get("output_tokens") or 0
    if tier == "haiku" and ver == "5-5" and inp + cr + cc > 100000:
        p = HAIKU_LONG
    return {"input": inp * p[0] / 1e6, "write": ((cc - c1) * p[1] + c1 * p[2]) / 1e6,
            "read": cr * p[3] / 1e6, "output": out * p[4] / 1e6}


def text_of(c):
    if isinstance(c, str):
        return c
    if isinstance(c, list):
        return "\n".join(x.get("text", "") for x in c if isinstance(x, dict))
    return ""


def rows(path):
    with open(path, errors="replace") as f:
        for i, line in enumerate(f, 1):
            try:
                yield i, json.loads(line)
            except Exception:
                continue


def kind_of(first_prompts):
    m = re.search(r"<command-name>/([\w:-]+)</command-name>", first_prompts)
    if m:
        return m.group(1)
    if re.search(r"\bjudge\b", first_prompts[:300], re.I):
        return "judge"
    return "plain"


def analyze(path, seen):
    """One transcript. `seen` holds (message id, request id) already priced."""
    turns = collections.OrderedDict()
    versions, models = collections.Counter(), collections.Counter()
    tools, results, users = [], {}, []
    first = last = None
    for i, d in rows(path):
        if d.get("version"):
            versions[d["version"]] += 1
        if d.get("timestamp"):
            first = first or d["timestamp"]
            last = d["timestamp"]
        m = d.get("message") or {}
        c = m.get("content")
        if d.get("type") == "user":
            if isinstance(c, list):
                for x in c:
                    if isinstance(x, dict) and x.get("type") == "tool_result":
                        results[x.get("tool_use_id")] = text_of(x.get("content"))
            t = text_of(c)
            if t and len(users) < 4:
                users.append(t)
        if d.get("type") != "assistant":
            continue
        key = (m.get("id"), d.get("requestId"))
        if key in seen and key not in turns:
            continue
        seen.add(key)
        e = turns.setdefault(key, {"usage": None, "model": None, "tools": []})
        if m.get("usage") and m.get("model") != "<synthetic>":
            e["usage"], e["model"] = m["usage"], m.get("model")
        for x in c if isinstance(c, list) else []:
            if x.get("type") == "tool_use":
                rec = {"line": i, "id": x.get("id"), "name": x["name"], "input": x.get("input") or {}, "turn": len(turns) - 1}
                tools.append(rec)
                e["tools"].append(x.get("id"))
    parts = collections.Counter()
    turn_list = []
    for e in turns.values():
        if not e["usage"]:
            turn_list.append({"cost": 0, "ctx": 0, "tools": e["tools"]})
            continue
        models[e["model"]] += 1
        p = cost_parts(e["model"], e["usage"])
        parts.update(p)
        u = e["usage"]
        turn_list.append({"cost": sum(p.values()), "tools": e["tools"],
                          "ctx": (u.get("input_tokens") or 0) + (u.get("cache_read_input_tokens") or 0) + (u.get("cache_creation_input_tokens") or 0)})
    for t in tools:
        r = results.get(t["id"], "")
        t["rchars"] = len(r)
        t["result"] = r[:20000]
    return {"path": path, "first": first, "last": last, "cost": sum(parts.values()), "parts": dict(parts),
            "turns": sum(1 for t in turn_list if t["cost"]), "turn_list": turn_list, "tools": tools,
            "versions": dict(versions), "models": dict(models), "users": [u[:30000] for u in users]}


def analyze_run(main_path, seen):
    main = analyze(main_path, seen)
    subs = []
    for sp in sorted(glob.glob(main_path[:-6] + "/subagents/**/*.jsonl", recursive=True)):
        s = analyze(sp, seen)
        meta = sp[:-6] + ".meta.json"
        s["meta"] = json.load(open(meta)) if os.path.exists(meta) else {}
        subs.append(s)
    return main, subs


def is_search(t):
    if t["name"] in ("Grep", "Glob"):
        return True
    return t["name"] == "Bash" and re.search(r"(^|[|;&(]\s*|\bxargs\s+)(rg|grep|egrep|fd|find|git grep)\b", t["input"].get("command", ""), re.M) is not None


def tool_text(t):
    i = t["input"]
    return i.get("command") or i.get("file_path") or " ".join(str(i.get(k, "")) for k in ("pattern", "path", "glob")).strip()
```

### kinds.py and build.py

```python
"""kinds.py sessions.tsv [FROM_DATE]: count main sessions per kind."""
import sys, os, collections
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib

since = sys.argv[2] if len(sys.argv) > 2 else "2026-11-14"
c = collections.Counter()
for line in open(sys.argv[1]):
    ts, path, ver, prompts = line.rstrip("\n").split("\t", 3)
    if ts >= since:
        c[lib.kind_of(prompts)] += 1
print(c.most_common(14))
```

```python
"""build.py sessions.tsv KIND[,KIND] OUT.pickle [FROM_DATE]: collect every run of a session kind."""
import sys, os, pickle
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib

tsv, kind, out = sys.argv[1:4]
since = sys.argv[4] if len(sys.argv) > 4 else "2026-11-07"
seen, runs = set(), []
for line in open(tsv):
    ts, path, ver, prompts = line.rstrip("\n").split("\t", 3)
    if ts < since or lib.kind_of(prompts) not in kind.split(","):
        continue
    main, subs = lib.analyze_run(path, seen)
    runs.append({"start": ts, "path": path, "main": main, "subs": subs})
pickle.dump(runs, open(out, "wb"))
print(len(runs), "runs", sum(len(r["subs"]) for r in runs), "subagents")
```

### size.py

```python
"""size.py runs.pickle REPO SIZES.json
Size is the churn of the commits whose subject starts '<epic>/' and whose author date is before the
run start (the author date survives a rebase). Runs of other repos get no size."""
import sys, re, json, pickle, subprocess, calendar, time

runs = pickle.load(open(sys.argv[1], "rb"))
repo = sys.argv[2]
git = lambda *a: subprocess.run(["git", "-C", repo, *a], capture_output=True, text=True).stdout
log = [l.split(" ", 2) for l in git("log", "--all", "--format=%H %at %s").splitlines()]
DOC = re.compile(r"\.(md|snap|sum|lock)$|(^|/)(testdata|fixtures?|docs)/|lock\.(yaml|json)$")
out = {}
for r in runs:
    u = r["main"]["users"][0] if r["main"]["users"] else ""
    m = re.search(r"<command-args>\s*([\w-]+):([\w.-]+)/", u)
    if not m:
        continue
    project, epic = m.groups()
    blob = "\n".join(t["result"] for t in r["main"]["tools"])
    mb = re.search(r"merge-base: ([0-9a-f]{40})", blob)
    n_commits = re.search(r"^commits: (\d+)", blob, re.M)
    rec = {"project": project, "epic": epic, "commits": int(n_commits.group(1)) if n_commits else None}
    if project == "gx":
        start = calendar.timegm(time.strptime(r["start"][:19], "%Y-%m-%dT%H:%M:%S"))
        uniq = {}
        for h, ct, s in log:
            if s.startswith(epic + "/") and int(ct) <= start:
                uniq[s] = h
        if uniq:
            code = lines = 0
            files = set()
            for l in git("show", "--numstat", "--no-renames", "--format=", *uniq.values()).splitlines():
                if not l:
                    continue
                a, d, p = l.split("\t")
                n = 0 if a == "-" else int(a) + int(d)
                files.add(p)
                lines += n
                if not DOC.search(p):
                    code += n
            rec.update(ncommits=len(uniq), lines=lines, code=code, files=sorted(files), nfiles=len(files))
            if mb:
                heads = [(int(ct), h) for h, ct, s in log if s.startswith(epic + "/") and int(ct) <= start]
                net = git("diff", "--numstat", "--no-renames", mb.group(1), max(heads)[1]).splitlines()
                rec["net_code"] = sum(int(a) + int(d) for a, d, p in (l.split("\t") for l in net) if a != "-" and not DOC.search(p))
    out[r["path"]] = rec
json.dump(out, open(sys.argv[3], "w"))
print(len(out), "runs;", sum(1 for v in out.values() if "code" in v), "with git size")
```

### roles.py

```python
"""Roles, date windows and call categories. Imported by the scripts below."""
import sys, os, re
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib

PERIODS = (("A Nov14-21", "2026-11-14", "2026-11-22"), ("B Nov22-27", "2026-11-22", "2026-11-28"),
           ("C Nov28-Dec4", "2026-11-28", "2026-12-05"), ("D Dec5-7", "2026-12-05", "2026-12-08"))


def period(ts):
    return next((n for n, lo, hi in PERIODS if lo <= ts[:10] < hi), None)


def role(s):
    d = (s["meta"].get("description") or "").lower()
    p = s["users"][0] if s["users"] else ""
    if any("opus" in m for m in s["models"]):
        return "consultant"
    if d.startswith("spec") or "cr-spec" in p or "spec review" in d:
        return "spec"
    if "SKILL.md" in p or "quality" in d or "review" in d:
        return "quality"
    return "other"


def category(t, touched, bundles):
    name, x = t["name"], lib.tool_text(t)
    if name in ("SubagentHandback", "Yield", "Skill", "ToolSearch", "Agent", "SendMessage", "TaskStop"):
        return "meta"
    if name in ("Write", "Edit"):
        return "write"
    if re.search(r"run-log", x):
        return "run-log"
    if re.search(r"raw\.log", x):
        return "raw.log"
    if re.search(r"\.claude/projects[^\s\"']*\.jsonl|rollout-[^\s]*\.jsonl", x):
        return "transcript"
    if "tool-results" in x:
        return "scratch/report"
    if re.search(r"\bgit\b[^|;&\n]*\s(log|show|diff|blame|cat-file|grep|rev-list)\b", x):
        return "git-history"
    if re.search(r"gx brief|go test|\bvitest\b|playwright|gx check", x) and name == "Bash" and not lib.is_search(t):
        return "test-run"
    if "review-bundle" in x or any(b in x for b in bundles) or re.search(r"diff-(go|tests|web|docs)-\d+|\$B/|deviations\.md|tickets-\d+\.md", x):
        return "input:bundle"
    if re.search(r"scratchpad|tool-results|cr-(spec|quality)|\$S/", x):
        return "scratch/report"
    if re.search(r"gx tickets|docs/specs/|/tickets/\w", x):
        return "input:ticket/spec"
    if re.search(r"SKILL\.md|(^|[\s/])skills/|\.ai/|CLAUDE\.md|AGENTS\.md|gx-local-tracker|(^|[\s/])docs/|GLOSSARY", x):
        return "skills/docs"
    paths = re.findall(r"[\w./@-]*[\w-]\.(?:go|tsx?|css|js|json|toml|yaml|sh|py)\b", x)
    if paths and touched is not None:
        rel = [re.sub(r"^.*?/dev/[\w-]+/[\w.-]+/", "", p).lstrip("./") for p in paths]
        hit = lambda p: p in touched or any(f.endswith("/" + p) for f in touched)
        if all(hit(p) for p in rel):
            return "input:touched-file"
        return "search-other-source" if lib.is_search(t) else "read-other-source"
    if lib.is_search(t):
        return "search-repo-wide"
    if re.search(r"\b(cat|sed|head|tail|ls|wc|awk|fd|jq)\b", x) or name == "Read":
        return "read-other"
    return "other"
```

### reads_cat.py

```python
"""Coarse group of what one tool result holds."""
import re
import lib, roles


def group(t, touched):
    x = lib.tool_text(t)
    if re.search(r"diff-(go|tests|web|docs)-|\.diff\b|\.patch\b|\bgit\b[^|;&\n]*\s(diff|show)\b|diff\.txt", x):
        return "diff-text"
    if "deviations" in x:
        return "deviations"
    if re.search(r"index\.md", x):
        return "bundle-index"
    c = roles.category(t, touched, set())
    if c in ("input:ticket/spec", "input:bundle"):
        return "tickets/spec/digest"
    if c in ("search-other-source", "read-other-source", "search-repo-wide", "input:touched-file"):
        return "source"
    if c in ("scratch/report", "skills/docs", "git-history"):
        return c
    return "rest"
```

### overview.py

```python
"""overview.py runs.pickle: one line per run, then per day."""
import sys, os, pickle, collections, re, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib

runs = pickle.load(open(sys.argv[1], "rb"))
by_day = collections.defaultdict(list)
for r in runs:
    all_ = [r["main"]] + r["subs"]
    s = dict(cost=sum(a["cost"] for a in all_), turns=sum(a["turns"] for a in all_), n=len(r["subs"]),
             tools=sum(len(a["tools"]) for a in all_), search=sum(1 for a in all_ for t in a["tools"] if lib.is_search(t)))
    by_day[r["start"][:10]].append(s)
    args = re.search(r"<command-args>(.*?)</command-args>", r["main"]["users"][0] if r["main"]["users"] else "", re.S)
    print(r["start"][5:16], (args.group(1) if args else "")[:48].ljust(48),
          "$%5.2f main %5.2f n=%2d turns %3d tools %3d search %3d" % (s["cost"], r["main"]["cost"], s["n"], s["turns"], s["tools"], s["search"]),
          ",".join(sorted(r["main"]["versions"])), os.path.basename(r["path"])[:8])
print("\nday n median mean total median_turns")
for d in sorted(by_day):
    L = by_day[d]
    print(d, len(L), "%.2f %.2f %.1f %d" % (S.median(x["cost"] for x in L), S.mean(x["cost"] for x in L), sum(x["cost"] for x in L), S.median(x["turns"] for x in L)))
```

For interactive sessions, drop the `command-args` column before you paste any output, because it can hold the person's text.

### figures.py

```python
"""figures.py runs.pickle FROM..TO ...: cost and turns per run in each window, versions and models."""
import sys, os, pickle, statistics as S, collections

runs = pickle.load(open(sys.argv[1], "rb"))
for w in sys.argv[2:]:
    lo, hi = w.split("..")
    L = [r for r in runs if lo <= r["start"] < hi]
    c = [sum(a["cost"] for a in [r["main"]] + r["subs"]) for r in L]
    t = [sum(a["turns"] for a in [r["main"]] + r["subs"]) for r in L]
    print(w, "n=%d cost median %.2f mean %.2f | turns median %d mean %d | total $%.1f" % (len(L), S.median(c), S.mean(c), S.median(t), S.mean(t), sum(c)))
ver = collections.OrderedDict()
models = collections.Counter()
for r in runs:
    for v in r["main"]["versions"]:
        ver.setdefault(v, [r["start"][:16], r["start"][:16]])[1] = r["start"][:16]
    for who, a in [("main", r["main"])] + [("sub", s) for s in r["subs"]]:
        for m in a["models"]:
            models[(who, m, "after" if r["start"] >= "2026-11-28" else "before")] += 1
        if who == "sub" and set(a["versions"]) - set(r["main"]["versions"]):
            models[("sub-version-differs", "", "")] += 1
print("main CC versions, first and last run:", dict(ver))
for k, v in sorted(models.items()):
    print(k, v)
```

### table.py

```python
"""table.py runs.pickle SIZES.json FROM..TO FROM..TO: per role per run, and calls outside the inputs."""
import sys, os, json, pickle, collections
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib, roles

runs = pickle.load(open(sys.argv[1], "rb"))
sizes = json.load(open(sys.argv[2]))
OUT = {"search-other-source": "other source", "read-other-source": "other source", "search-repo-wide": "repo-wide",
       "run-log": "run-log", "raw.log": "raw.log", "git-history": "git", "transcript": "transcript", "skills/docs": "skills/docs"}
for w in sys.argv[3:]:
    lo, hi = w.split("..")
    L = [r for r in runs if lo <= r["start"][:10] < hi]
    c, o, nsized = collections.defaultdict(collections.Counter), collections.defaultdict(collections.Counter), collections.Counter()
    for r in L:
        s = sizes.get(r["path"], {})
        for who, a in [("main", r["main"])] + [(roles.role(x), x) for x in r["subs"]]:
            x = c[who]
            x["agents"] += 1
            x["turns"] += a["turns"]
            x["tools"] += len(a["tools"])
            x["search"] += sum(1 for t in a["tools"] if lib.is_search(t))
            x["cost"] += a["cost"]
            if "files" in s:
                nsized[who] += 1
                for t in a["tools"]:
                    g = OUT.get(roles.category(t, set(s["files"]), set()))
                    if g:
                        o[who][g] += 1
    n = len(L)
    print("\n##", w, "runs", n)
    print("part | agents/run | turns/run | calls/run | rg-grep/run | $/run | $/agent")
    tot = collections.Counter()
    for who in ("main", "spec", "quality", "consultant"):
        x = c[who]
        tot.update(x)
        print(who, "| %.1f | %.0f | %.0f | %.1f | %.2f | %.2f" % (x["agents"] / n, x["turns"] / n, x["tools"] / n, x["search"] / n, x["cost"] / n, x["cost"] / x["agents"]))
    print("all | %.1f | %.0f | %.0f | %.1f | %.2f" % (tot["agents"] / n, tot["turns"] / n, tot["tools"] / n, tot["search"] / n, tot["cost"] / n))
    print("outside-input calls per agent (sized runs):")
    for who in ("main", "spec", "quality", "consultant"):
        print(" ", who, nsized[who], " ".join("%s %.2f" % (g, o[who][g] / max(1, nsized[who])) for g in ("other source", "repo-wide", "git", "skills/docs", "run-log", "raw.log", "transcript")))
```

### control.py

```python
"""control.py runs.pickle SIZES.json: cost per run at equal work size."""
import sys, os, json, pickle, math, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import roles

runs = pickle.load(open(sys.argv[1], "rb"))
sizes = json.load(open(sys.argv[2]))
data = []
for r in runs:
    per = roles.period(r["start"])
    s = sizes.get(r["path"], {})
    if not per or "code" not in s:
        continue
    all_ = [r["main"]] + r["subs"]
    data.append(dict(per=per, code=s["code"], commits=s["ncommits"], files=s["nfiles"], cost=sum(a["cost"] for a in all_),
                     turns=sum(a["turns"] for a in all_), subs=len(r["subs"]),
                     spec=sum(a["cost"] for a in r["subs"] if roles.role(a) == "spec")))
PER = sorted({d["per"] for d in data})
for p in PER:
    L = [d for d in data if d["per"] == p]
    m = lambda k: S.median(d[k] for d in L)
    print(p, len(L), "code %d files %d commits %d cost %.2f turns %d subs %.1f" % (m("code"), m("files"), m("commits"), m("cost"), m("turns"), m("subs")),
          "| runs with 30+ commits", sum(d["commits"] >= 30 for d in L))
for key, bands in (("code", (0, 2000, 5000, 12000, 10**9)), ("commits", (0, 12, 30, 60, 10**9))):
    print("\nbands of", key)
    for lo, hi in zip(bands, bands[1:]):
        for p in PER:
            L = [d for d in data if d["per"] == p and lo <= d[key] < hi]
            if L:
                m = lambda k: S.median(d[k] for d in L)
                print("%d-%d %-13s n=%2d commits %3d code %6d | cost %.2f turns %d subs %.1f spec %.2f" % (
                    lo, hi, p, len(L), m("commits"), m("code"), m("cost"), m("turns"), m("subs"), m("spec")))


def solve(X, y):  # least squares by normal equations
    k = len(X[0])
    M = [[sum(r[i] * r[j] for r in X) for j in range(k)] + [sum(r[i] * v for r, v in zip(X, y))] for i in range(k)]
    for i in range(k):
        for j in range(i + 1, k):
            f = M[j][i] / M[i][i]
            M[j] = [a - f * b for a, b in zip(M[j], M[i])]
    w = [0] * k
    for i in reversed(range(k)):
        w[i] = (M[i][k] - sum(M[i][j] * w[j] for j in range(i + 1, k))) / M[i][i]
    return w


x = lambda d: [1, math.log(d["code"]), math.log(d["commits"])]
base = [d for d in data if d["per"][0] in "AB" and d["code"] > 0]
w = solve([x(d) for d in base], [math.log(d["cost"]) for d in base])
print("\nfit on Nov14-27: log cost = %.2f + %.2f log code + %.2f log commits" % tuple(w))
for p in PER:
    L = [d for d in data if d["per"] == p and d["code"] > 0]
    pred = [math.exp(sum(a * b for a, b in zip(w, x(d)))) for d in L]
    print("  %-13s actual/predicted median %.2f sum %.2f (n=%d)" % (p, S.median(d["cost"] / q for d, q in zip(L, pred)), sum(d["cost"] for d in L) / sum(pred), len(L)))
```

The script that ran also printed a one-factor fit and a list of runs from Nov 25; this copy leaves them out, and the bands and the two-factor fit are unchanged.

### matched.py

```python
"""matched.py runs.pickle SIZES.json LO HI: runs with LO <= epic commits < HI, Nov14-27 against Nov28 on."""
import sys, os, json, pickle, collections, statistics as S
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib, roles, reads_cat

runs = pickle.load(open(sys.argv[1], "rb"))
sizes = json.load(open(sys.argv[2]))
lo, hi = int(sys.argv[3]), int(sys.argv[4])
agg = collections.defaultdict(collections.Counter)
nrun = collections.Counter()
code = collections.defaultdict(list)
for r in runs:
    s = sizes.get(r["path"], {})
    d = r["start"][:10]
    if "code" not in s or not lo <= s["ncommits"] < hi or d < "2026-11-14":
        continue
    per = "before" if d < "2026-11-28" else "after"
    nrun[per] += 1
    code[per].append((s["code"], s["ncommits"]))
    for who, a in [("main", r["main"])] + [(roles.role(x), x) for x in r["subs"]]:
        c = agg[(who, per)]
        c["agents"] += 1
        c["$"] += a["cost"]
        c["turns"] += a["turns"]
        c["tools"] += len(a["tools"])
        c["search"] += sum(1 for t in a["tools"] if lib.is_search(t))
        for k in ("output", "write", "read"):
            c[k + "$"] += a["parts"].get(k, 0)
        for t in a["tools"]:
            c["Kchars:" + reads_cat.group(t, set(s["files"]))] += t["rchars"] / 1000
for per in ("before", "after"):
    print(per, "runs", nrun[per], "median code %d commits %d" % (S.median(x[0] for x in code[per]), S.median(x[1] for x in code[per])))
keys = sorted(set().union(*agg.values()))
for who in ("main", "spec", "quality", "consultant"):
    print("\n==", who, "(per run)  before  after")
    for k in keys:
        print("  %-26s %8.2f %8.2f" % (k, agg[(who, "before")][k] / nrun["before"], agg[(who, "after")][k] / nrun["after"]))
```

### skillsplit.py

```python
"""skillsplit.py runs.pickle SIZES.json LO HI: split bundle-era runs by the skill text loaded."""
import sys, os, re, json, pickle, statistics as S, collections
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import roles, reads_cat

runs = pickle.load(open(sys.argv[1], "rb"))
sizes = json.load(open(sys.argv[2]))
lo, hi = int(sys.argv[3]), int(sys.argv[4])
rows = collections.defaultdict(list)
agents = collections.defaultdict(list)
for r in runs:
    d = r["start"][:10]
    s = sizes.get(r["path"], {})
    if d < "2026-11-22" or "code" not in s or not lo <= s["ncommits"] < hi:
        continue
    skill = next((u for u in r["main"]["users"] if "Base directory for this skill" in u), "")
    group = "old skill" if len(re.sub(r"ARGUMENTS:.*", "", skill, flags=re.S)) < 19000 else "new skill"
    all_ = [r["main"]] + r["subs"]
    rows[group].append((d, s["code"], s["lines"], s["ncommits"], sum(a["cost"] for a in all_), sum(a["turns"] for a in all_)))
    for a in r["subs"]:
        diff = sum(t["rchars"] for t in a["tools"] if reads_cat.group(t, None) == "diff-text")
        tests = any(re.search(r"diff-tests-\d+\.diff$", t["input"].get("file_path", "")) for t in a["tools"] if t["name"] == "Read") or \
            any(re.search(r"(cat|sed -n)[^|;]*diff-tests", t["input"].get("command", "")) for t in a["tools"])
        agents[(group, roles.role(a))].append((a["cost"], diff / 1000, diff / max(1, s["lines"]), tests, a["turns"], len(a["tools"])))
for g in ("old skill", "new skill"):
    L = rows[g]
    if not L:
        continue
    m = lambda i: S.median(x[i] for x in L)
    print(g, "runs", len(L), L[0][0], "to", L[-1][0], "| median code %d lines %d commits %d | cost %.2f turns %d | mean cost %.2f" % (m(1), m(2), m(3), m(4), m(5), S.mean(x[4] for x in L)))
    for k in ("spec", "quality", "consultant"):
        A = agents[(g, k)]
        print("   %-10s agents %3d | mean $%.2f | diff K median %.0f mean %.0f | diff chars per changed line median %.1f | read test diffs %d%% | turns %.1f tools %.1f" % (
            k, len(A), S.mean(x[0] for x in A), S.median(x[1] for x in A), S.mean(x[1] for x in A), S.median(x[2] for x in A), 100 * sum(x[3] for x in A) / len(A), S.mean(x[4] for x in A), S.mean(x[5] for x in A)))
```

### briefs.py, phrases.py, showbrief.py and samples.py

```python
"""briefs.py runs.pickle SIZES.json: per run, the length and hash of the loaded skill text."""
import sys, os, re, json, pickle, hashlib

runs = pickle.load(open(sys.argv[1], "rb"))
sizes = json.load(open(sys.argv[2]))
for r in runs:
    if r["start"][:10] < "2026-11-21":
        continue
    skill = next((u for u in r["main"]["users"] if "Base directory for this skill" in u), "")
    body = re.sub(r"ARGUMENTS:.*", "", skill, flags=re.S)
    print(r["start"][5:16], sizes.get(r["path"], {}).get("code"), len(body), hashlib.md5(re.sub(r"/Users/\S+", "", body).encode()).hexdigest()[:6])
```

```python
"""phrases.py runs.pickle REGEX: how many skill texts and briefs carry a phrase, per skill-text group."""
import sys, os, re, pickle, collections
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import roles

runs = pickle.load(open(sys.argv[1], "rb"))
pat = re.compile(sys.argv[2], re.I)
c = collections.Counter()
first = {}
for r in runs:
    if r["start"] < "2026-11-22":
        continue
    skill = next((u for u in r["main"]["users"] if "Base directory for this skill" in u), "")
    g = "old skill" if len(re.sub(r"ARGUMENTS:.*", "", skill, flags=re.S)) < 19000 else "new skill"
    first.setdefault(g, r["start"][:16])
    c[(g, "skill", bool(pat.search(skill)))] += 1
    for a in r["subs"]:
        k = roles.role(a)
        if k in ("spec", "quality"):
            c[(g, k, bool(pat.search(a["users"][0])))] += 1
print(first)
for k in sorted(c):
    print(k, c[k])
```

```python
"""showbrief.py runs.pickle SESSIONPREFIX MAXCHARS: Spec briefs of one run and each agent's diff reads."""
import sys, os, pickle
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib, roles, reads_cat

runs = pickle.load(open(sys.argv[1], "rb"))
for r in runs:
    if not os.path.basename(r["path"]).startswith(sys.argv[2]):
        continue
    for a in r["subs"]:
        if roles.role(a) != "spec":
            continue
        print("---", os.path.basename(a["path"]), "$%.2f" % a["cost"])
        print(a["users"][0][:int(sys.argv[3])])
        for t in a["tools"]:
            if reads_cat.group(t, None) == "diff-text":
                print("   ", t["line"], t["name"], lib.tool_text(t).replace("\n", " ")[-120:], t["rchars"])
```

```python
"""samples.py runs.pickle SIZES.json ROLES CATEGORIES FROM TO EVERY: sample calls."""
import sys, os, json, pickle
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib, roles

runs = pickle.load(open(sys.argv[1], "rb"))
sizes = json.load(open(sys.argv[2]))
who_, cats, lo, hi, every = sys.argv[3].split(","), sys.argv[4].split(","), sys.argv[5], sys.argv[6], int(sys.argv[7])
found = []
for r in runs:
    if not lo <= r["start"][:10] <= hi:
        continue
    s = sizes.get(r["path"], {})
    touched = set(s["files"]) if "files" in s else None
    for who, a in [("main", r["main"])] + [(roles.role(x), x) for x in r["subs"]]:
        if who not in who_:
            continue
        for t in a["tools"]:
            c = roles.category(t, touched, set())
            if c in cats:
                found.append((r["start"][5:10], os.path.basename(a["path"])[:14], t["line"], who, c, t["rchars"], lib.tool_text(t).replace("\n", " ")[:170]))
print(len(found))
for f in found[::every]:
    print(*f)
```
