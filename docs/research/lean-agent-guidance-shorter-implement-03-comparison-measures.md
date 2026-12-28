# What a before-and-after comparison can measure

Ticket: `gx:lean-agent-guidance-shorter-implement/03`. Run on 2026-12-28 against local data.

Sources are named per number. "script" means the script under [Probe commands](#probe-commands).

## Short answer

- A script can compute every measure asked for, except a real count of code review findings.
- Only the first call's tokens can show a text trim for sure (near exact). It holds the implement skill,
  not the other three files.
- Guidance tokens read before the first edit must change by about 40 to 65% to be seen. For the other
  three files, file size times the share of tickets that open them says more than a comparison.
- Cost, forks and review results can only show large changes. With 200 tickets per side the smallest
  visible cost change is about 50 to 65% per planned ticket, and 37 to 44% with 400.
- The launched skill is now about 7.5% of one ticket's cost. A 30% trim would save about 2%
  (arithmetic on that share). No comparison of this size can see it.
- The 2026-12-24 cut shows the launch getting 7,080 tokens smaller. It cannot tell what the cut did to
  cost, forks or findings.

## Sample and words used

All from the script, over `gx` implement tickets with `done_at` on or after 2026-12-21.

- 546 tickets, all with every Claude transcript. 408 ran on Sonnet 5.6 and 138 on Sonnet 5.5.
- By the start of their `parent` chain: 463 planned or forks, 41 code review fixes, 40 verify fixes,
  2 under an investigate ticket.
- **Planned ticket**: an implement ticket with no `parent`. 348 of them.
- **Family**: a planned ticket plus its implement descendants (its forks).
- Sonnet 5.6 planned tickets: 246, in 19 epics. 12.9 per epic on average, 22.0 weighted by size.
- Cost in USD: planned tickets' own sessions 235.3, their forks 103.6, review fixes 18.2, verify fixes 25.2.

## First-pass claims checked

| Claim in the map's Notes | Result | Source |
| --- | --- | --- |
| 541 implement tickets since 12-21 | 546 at this run | script |
| Every ticket gets `gx-implement/SKILL.md` at launch | Right: none without it | script |
| About 1 in 5 opens `.ai/index.md` | 16.1% before the first edit over all; 23.5% on the current text (Sonnet 5.6) | script |
| About 1 in 20 opens `gx-test-guidelines` | 3.8% over all; 8.4% on the current text | script |
| About 1 in 100 opens `gx-local-tracker.md` | 0.4%, about 1 in 250 | script |
| The median session opens no other guidance file before its first edit | True only when pooled (51% open none). **Wrong for the current text**: 68% open at least one file under `skills/`, `.ai/` or `CLAUDE.md`, median about 3,900 tokens | script |
| `0e2862bd3` cut the skill from 6,875 to 3,590 words | Right. It is 3,627 at `d7ff80f13` | `git show <rev>:skills/gx-implement/SKILL.md \| wc -w` |
| The launched skill is about 5% of a ticket's cost | Low. Median 7.5% (p90 14.9%) on the current text, 12.6% on the long text | script |
| 138 of the tickets ran on Sonnet 5.5 | Right | script |
| `67f54e4c5` raised the fork point from 90K to 105K | Right | old skill text says 90K (`git show 0e2862bd3~1:...`) |
| Clean baseline: Sonnet 5.6 after both commits | Right, but it holds three different skill texts | script |
| "53 of 191 implement tickets interrupted since 12-24" (marked not checked) | A different count now: 71 of 291 done since 12-24 have `fork-guard-fired` (122 of 546 since 12-21). The first definition is not known | script |

Not checked: the "up to about 17,000 words" figure.

Two faults in the first-pass scripts changed the results. They missed files loaded through the Skill
tool and read by subagents, and "letter forks" counted every lettered id, including review and verify
fixes. The 4 characters per token was also high: the script gets 2.83 from the difference in first-call
tokens between the long and short skill texts. Token counts for other files reuse that ratio, so they
are estimates.

Prices match the official table (Sonnet 5.6: $2 input, $4 one-hour cache write, $0.10 cache read, $10
output per million; <https://platform.claude.com/docs/en/about-claude/pricing>).
`ralphloop/metrics/pricing.go` has no Sonnet 5.6 row. It falls back to the 5.5 row, which has the same
prices today.

## Measures, sources and gaps

| Measure | Source | Gaps |
| --- | --- | --- |
| Cost of a family | Transcripts in `~/.claude/projects/*/<session_ids>.jsonl` plus `<session>/subagents/`, one count per message id. The ticket's `actual_cost` gives the same total (382.8 USD both ways, ratio 1.000 at p10 and p90) | Stamped at the prices of that day. Claude only |
| Cost of fix tickets | `parent` chain ending at a `code-review` or `verify` ticket | Belongs to the epic, not to one planned ticket. The script reports fix tickets per planned ticket, per epic |
| Time | `elapsed_time`, minus `friction.total_paused_secs` | `elapsed_time` covers the last session only (`ralphloop/metrics/report_metrics.go`, `WriteMergedMetrics`). Very long tail |
| Forks | Implement children by `parent` | A child is taken to be a fork. Not checked ticket by ticket |
| gx interrupts | `fork-guard-fired` in each epic's `run-log.jsonl`; `paused` for pauses | The friction stamp does not count `fork-guard-fired` (`ralphloop/ticketops/friction.go`, `frictionRunEvents`) |
| Over budget | `actual_context_window - prefix_tokens` against `expected_context_window`; gx's limit is over 2x (`tickets/ticketspec/estimates.go`) | Largest session only. A higher fork point raises it by design. Estimates change too |
| Review fix tickets | Children of `code-review` tickets | One ticket holds several findings |
| Review follow-ups | Follow-up tickets whose body names the review ticket | A finding added to an old follow-up without the address is lost |
| Review findings | **No structured source.** `## Consultant triage` is free text; a `Verdict:` pattern found verdicts in only 8 of 23 review tickets | A true count needs gx to stamp approved, deferred and rejected counts on the review ticket |
| `gx check` failures | `~/.local/share/gx/check/gx.jsonl`: `link`, `epic`, `ticket`, `exit` (1 is a failure) | 98% of planned tickets have a record. **Records are deleted after 30 days** (`check/record.go`, `Retention`). A failure can be a flake |
| Guidance read before the first edit | Transcript: Read results, `cat`/`sed`/`head`/`tail` of `.md` files, Skill loads, subagents started before the edit | First edit means Edit or Write. 56 first sessions have none; 21 wrote a product file through Bash earlier. Searches that print guidance lines are not counted |
| First call tokens | First assistant call's usage (also `prefix_tokens`, for the largest session) | Also holds `CLAUDE.md`, memory and tool lists, which change on their own |

The before side loses its `gx check` data from about 2027-01-22. The script should save its per-ticket
rows when the baseline is first taken. How long transcripts are kept was not checked.

## Which version a ticket ran with

- The launch message `Base directory for this skill: .../gx-implement` holds the whole skill text.
  Group tickets by a hash of it, without the first line and the `ARGUMENTS:` tail.
- To tie a group to a commit, look for the body of `git show <rev>:skills/gx-implement/SKILL.md`
  (frontmatter removed) inside it. The body at `d7ff80f13` matches 172 tickets word for word.
- Do not use commit times. Installed skills are copies under `~/.claude/skills`, so a commit reaches
  agents only after an install. There were 8 distinct texts since 12-21 (script).
- The other three files are not in the launch message. `.ai/index.md` comes from the ticket's worktree;
  `resolved_base` is set on all 546 tickets and is the likely pointer (not checked that it equals the
  worktree's start). The tracker guide and test guidelines show their text only when a session reads them.

## Variation and smallest visible change

Sonnet 5.6 planned tickets, 246 in 19 epics (script). Smallest change seen at 5% two-sided with 80%
power. Each pair is: resampling whole epics, then the design-effect formula. ICC is the share of the
variation that is between epics. The last column is the spread of epic means (epics with 5+ tickets).

| Measure (per planned ticket) | Mean | ICC | 200 per side | 400 per side | Epic means p10 / median / p90 |
| --- | --- | --- | --- | --- | --- |
| Family cost, USD | 1.04 | 0.22 | 52 to 63% | 37 to 44% | 0.38 / 0.74 / 2.15 |
| Family cost, log scale | - | 0.24 | 53 to 65% | 35 to 42% | - |
| Own cost only, USD | 0.74 | 0.38 | 33 to 53% | 23 to 37% | 0.38 / 0.69 / 1.09 |
| Family cost per 100K expected | 2.19 | 0.18 | 43 to 52% | 30 to 37% | 0.99 / 1.68 / 4.15 |
| API responses | 31.7 | 0.20 | 50 to 59% | 35 to 42% | 14.6 / 24.3 / 60.4 |
| Active seconds | 583 | 0.23 | 51 to 69% | 36 to 49% | 151 / 530 / 1,130 |
| Forked at all | 17% | 0.13 | 20 to 21 points | 14 to 15 points | 0 / 4% / 38% |
| Fork guard fired | 33% | 0.12 | 24 to 25 points | 17 to 18 points | 0 / 29% / 52% |
| Paused | 7% | 0.53 | 17 to 25 points | 12 to 18 points | 0 / 0 / 53% |
| Work over 2x expected | 18% | 0.20 | 21 to 25 points | 15 to 17 points | 0 / 12% / 58% |
| Work / expected | 1.51 | 0.27 | 20 to 27% | 15 to 19% | 0.93 / 1.46 / 2.08 |
| A `gx check` failed | 38% | 0.02 | 16 to 17 points | 11 to 12 points | 0 / 38% / 56% |
| Guidance tokens before first edit | 7,090 | 0.10 | 53 to 64% | 38 to 45% | 1,770 / 6,010 / 15,500 |
| Same, without `docs/` and specs | 5,780 | 0.20 | 59 to 77% | 42 to 54% | 1,170 / 5,480 / 13,500 |
| Review fix tickets (epic level) | 0.128 | - | 65 to 79% | 47 to 56% | 0 / 0.13 / 0.25 |
| Verify fix tickets (epic level) | 0.132 | - | 119 to 148% | 86 to 105% | 0 / 0.05 / 0.33 |
| Review follow-ups (epic level) | 0.235 | - | 88 to 110% | 61 to 78% | 0.08 / 0.25 / 0.71 |

How to read it:

- 200 tickets is about 16 epics, and 400 about 31. Many small epics show more than a few large ones.
- At the recent pace (37, 60 and 52 planned tickets done on 12-26 to 12-28) 200 tickets take about four
  busy days.
- The current-text Sonnet 5.6 baseline holds 177 planned tickets today, so it is still short of 200.
- The table counts only noise between epics. A different mix of work (for example many mock tickets)
  comes on top, so real limits are wider.
- First call tokens are left out: within one skill text they are nearly constant, so any trim shows.
  In the table's data their spread is the version change itself.

## The 2026-12-24 cut

Long text against short text, Sonnet 5.6 planned tickets only. Interval: 95%, resampling epics (script).

| Measure | Long (69 tickets, 4 epics) | Short (177 tickets, 17 epics) | Difference, interval |
| --- | --- | --- | --- |
| First call tokens | 33,000 | 25,900 | -7,080 [-7,120, -7,040] |
| Family cost, USD | 1.65 | 0.81 | -0.84 [-2.59, -0.28] |
| Own cost, USD | 0.85 | 0.69 | -0.16 [-1.40, 0.08] |
| Forked at all | 35% | 10% | -25 points [-59, 10] |
| Fork guard fired | 51% | 25% | -25 points [-49, 0] |
| Work over 2x expected | 9% | 22% | +13 points [1, 25] |
| A `gx check` failed | 46% | 35% | -11 points [-28, 27] |
| Guidance before first edit, `skills/` and `.ai/` only | 3,350 | 6,730 | +3,390 [500, 6,190] |
| Review fix tickets per ticket | 0.168 | 0.112 | -0.06 [-0.10, 0.05] |
| Verify fix tickets per ticket | 0.212 | 0.099 | -0.11 [-0.19, 0.09] |
| Review follow-ups per ticket | 0.174 | 0.260 | +0.09 [-0.33, 0.24] |

What the fork limit change makes impossible to conclude:

- Every ticket with the short text also had the 105K fork point. None ran the short text at 90K (the
  first short-text launch is 2026-12-24T17:18Z; the commit is 14:49Z).
- So fewer forks, fewer fork guard stops, lower family cost and more work over budget cannot be split
  between the cut and the new limit. A higher limit alone would push all four that way.

Other things mixed in:

- `e922eb060` (an hour later) refuses a child over the split limit. Later commits changed the skill again.
- The long side is 4 epics, mostly `better-mocks2-impl-1` and `rebase-mid-implement-impl-2`. An interval
  from 4 groups is too narrow to trust.

What can be said: the launch is 7,080 tokens smaller. Agents seem to read more guidance before the first
edit since the cut (part of the text moved behind links). By adding the skill (15,060 then 7,990 tokens)
to those reads, the fixed text before the first edit went from about 18,400 to 14,700 tokens. That sum
mixes a median with a mean and is only a rough size.

## Existing code to reuse

| Code | Reuse | Lacks |
| --- | --- | --- |
| `scripts/authoring-cost.py` | Price table (a Go test keeps it equal to gx's), one count per message id, subagent files | Measures Design authoring runs only. Its help says `actual_cost` counts every line, which is no longer true (`transcript/messages.go`) |
| `scripts/ralph-stats.mjs` | Run-log walking, including archived epics | Its intervention list lacks `fork-guard-fired`. No cost, no versions, one tracker root |
| Friction stamps, `tickets/epicstats` | Pauses, paused time | No fork guard count |
| `gx tickets calibration` (`cmd/ticketsflow/tickets_calibration.go`) | Work / expected per epic | One epic at a time, no comparison |
| `server/stats/statsdesigns.go` (`addImpl`) | Already defines fixes per ticket, paused share, overrun share, build cost per Design | No version grouping, no forks, no uncertainty |
| `cmd/evolve/evolve_inputs.go` | Per-ticket rows with events and fix tickets | No version, no totals across epics |

## What this suggests for the script

For ticket 05 to decide:

- Group by skill text hash, count per planned ticket with its forks, and give intervals by resampling epics.
- Report first call tokens as the result of the skill trim, and file sizes with open shares for the other
  three files. Show guidance read before the first edit beside them.
- Report cost, forks, fix tickets and `gx check` failures as alarms that only catch large harm. Do not
  read "no visible change" as "no change".
- Compare against the current text only. The long text is not a usable baseline.
- If a count of review findings is wanted, stamp it on the review ticket. Parsing free text is not
  reliable.

## Probe commands

Read-only. Needs the local ticket store, check records and transcripts. `REPO` is a checkout of this
repo, and `DOC` is this file.

```sh
REPO=/path/to/gx-worktree
DOC="$REPO/docs/research/lean-agent-guidance-shorter-implement-03-comparison-measures.md"

# run the script below straight from this file
REPO="$REPO" python3 -I -c 'import sys,re; exec(re.search(r"^```python\n(.*?)^```", open(sys.argv[1]).read(), re.M|re.S).group(1))' "$DOC"

# word counts and the old fork point
for rev in '0e2862bd3~1' 0e2862bd3 67f54e4c5 d7ff80f13; do
  echo "$rev $(git -C "$REPO" show "${rev}:skills/gx-implement/SKILL.md" | wc -w)"
done
git -C "$REPO" show '0e2862bd3~1:skills/gx-implement/SKILL.md' | rg -n '90K|105K' -
```

```python
import collections, glob, hashlib, json, math, os, random, re, statistics as st, subprocess

HOME = os.path.expanduser("~")
STORE = HOME + "/.local/share/gx/tickets/gx"
CHECKS = HOME + "/.local/share/gx/check/gx.jsonl"
PROJ = HOME + "/.claude/projects"
SINCE = "2026-12-21"
LONG = 35000  # launched skill chars: at or over this is the text before 0e2862bd3
# input, 5m write, 1h write, cache read, output; USD per million tokens
PRICES = {"sonnet-5-6": (2, 2.5, 4, .10, 10), "sonnet-5-5": (2, 2.5, 4, .10, 10),
          "opus-5-6": (4, 5, 8, .20, 20), "opus-5-5": (4, 5, 8, .20, 20),
          "fable-5-2": (8, 10, 16, .20, 40), "fable-5-1": (10, 12.5, 20, .25, 50),
          "haiku-4-5": (1, 1.25, 2, .10, 5), "haiku-5-5": (.10, .125, .20, .01, .50)}
unpriced = collections.Counter()


def price(u, model):
    m = re.search(r"(sonnet|opus|fable|haiku)-(\d+)-(\d+)", model or "")
    k = "-".join(m.groups()) if m else ""
    if k not in PRICES:
        unpriced[model] += 1
        k = "sonnet-5-6"
    i, w5, w1, r, o = PRICES[k]
    h = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0)
    return (u.get("input_tokens", 0) * i + (u.get("cache_creation_input_tokens", 0) - h) * w5 + h * w1
            + u.get("cache_read_input_tokens", 0) * r + u.get("output_tokens", 0) * o) / 1e6


def occ(u):
    return sum(u.get(k, 0) for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens"))


# ---- tickets
def scalar(fm, k):
    m = re.search(r"^%s: (.*)$" % k, fm, re.M)
    return m.group(1).strip("\"'") if m else ""


def block(fm, k):
    m = re.search(r"^%s:\n((?:[ \t]+.*\n?)+)" % k, fm, re.M)
    return m.group(1) if m else ""


tickets = {}
for f in glob.glob(STORE + "/*/issues/*.md") + glob.glob(STORE + "/.archive/**/issues/*.md", recursive=True):
    body = open(f, errors="replace").read()
    m = re.match(r"---\n(.*?\n)---\n", body, re.S)
    if not m:
        continue
    fm = m.group(1)
    epic = os.path.basename(os.path.dirname(os.path.dirname(f)))
    tickets[(epic, scalar(fm, "id"))] = dict(
        epic=epic, id=scalar(fm, "id"), type=scalar(fm, "type"), status=scalar(fm, "status"),
        parent=scalar(fm, "parent"), done=scalar(fm, "done_at"), body=body[m.end():],
        base=scalar(fm, "resolved_base"), cost=float(scalar(fm, "actual_cost") or 0),
        elapsed=int(scalar(fm, "elapsed_time") or 0),
        ctx=int(scalar(fm, "actual_context_window") or 0), prefix=int(scalar(fm, "prefix_tokens") or 0),
        expected=int(scalar(fm, "expected_context_window") or 0),
        paused=int((re.search(r"total_paused_secs: (\d+)", block(fm, "friction")) or [0, 0])[1]),
        sids=re.findall(r"- ['\"]?([0-9a-f-]{36})", block(fm, "session_ids")))
kids = collections.defaultdict(list)
for t in tickets.values():
    if t["parent"]:
        kids[(t["epic"], t["parent"])].append(t)


def family(t):
    """t plus its implement descendants."""
    out = [t]
    for c in kids[(t["epic"], t["id"])]:
        if c["type"] == "implement":
            out += family(c)
    return out


def origin(t):
    """What started the chain t is in: planned, code-review, verify or another type."""
    seen = set()
    while t["parent"] and t["id"] not in seen:
        seen.add(t["id"])
        p = tickets.get((t["epic"], t["parent"]))
        if not p:
            return "missing-parent"
        if p["type"] != "implement":
            return p["type"]
        t = p
    return "planned"


# ---- run logs, check records
events = collections.defaultdict(collections.Counter)
for f in glob.glob(STORE + "/*/run-log.jsonl") + glob.glob(STORE + "/.archive/**/run-log.jsonl", recursive=True):
    epic = os.path.basename(os.path.dirname(f))
    for line in open(f, errors="replace"):
        try:
            e = json.loads(line)
        except ValueError:
            continue
        if e.get("ticket"):
            events[(epic, str(e["ticket"]))][e.get("type")] += 1
checks = collections.defaultdict(list)
check_times = []
for line in open(CHECKS):
    r = json.loads(line)
    check_times.append(r["time"])
    if r.get("link") == "ticket":
        checks[(r.get("epic"), r.get("ticket"))].append(r["exit"])

# ---- transcripts
paths = collections.defaultdict(list)
for p in glob.glob(PROJ + "/*/*.jsonl"):
    paths[os.path.basename(p)[:-6]].append(p)


def guidance_name(p):
    p = re.sub(r"^.*/(?:\.claude|\.codex|\.agents)/skills/", "skills/", p)
    m = re.search(r"(?:^|/)(skills/.*\.md|\.ai/.*\.md|docs/.*\.md|webui/README\.md|GLOSSARY\.md|CLAUDE\.md|AGENTS\.md)$", p)
    return m.group(1) if m else None


SCRATCH = re.compile(r"scratchpad|^/tmp|/private/tmp|/\.claude/")
BASH_WRITE = re.compile(r"(?:^|[;&|\n]\s*)(?:sed\s+(?:-\w+\s+)*-i|git\s+(?:-C\s+\S+\s+)?apply)\b|(?:cat|tee)\s[^\n;|]*>\s*(?!\S*(?:scratchpad|/tmp/|/dev/))[\w./-]+\.(?:go|ts|tsx|md|css|py|sh)\b")


def parse(path, sub=False):
    s = dict(cost=0.0, resp=0, models=set(), skill="", reads=[], edit_at=None, bash_write_first=False,
             first_usage=None, start=None, agents_before_edit=0, subcost=0.0, subreads=[])
    msgs, order, pend = {}, [], {}
    for line in open(path, errors="replace"):
        try:
            o = json.loads(line)
        except ValueError:
            continue
        ts = o.get("timestamp")
        if ts and not s["start"]:
            s["start"] = ts
        m = o.get("message") or {}
        c = m.get("content")
        if o.get("type") == "assistant" and m.get("id") and m.get("model") != "<synthetic>":
            if m["id"] not in msgs:
                order.append(m["id"])
            msgs[m["id"]] = (m.get("usage", {}), m.get("model"))  # last line of a message id wins
        if isinstance(c, str):
            c = [{"type": "text", "text": c}]
        if not isinstance(c, list):
            continue
        for b in c:
            if not isinstance(b, dict):
                continue
            kind = b.get("type")
            if kind == "text" and o.get("type") == "user" and b["text"].startswith("Base directory for this skill"):
                name = os.path.basename(b["text"].split("\n", 1)[0].rstrip("/"))
                if name == "gx-implement":
                    s["skill"] = s["skill"] or b["text"]
                else:
                    s["reads"].append(("skills/%s/SKILL.md" % name, len(b["text"]), s["edit_at"] is None))
            elif kind == "tool_use":
                i = b.get("input") or {}
                n = b.get("name")
                if n in ("Edit", "Write", "MultiEdit", "NotebookEdit"):
                    if not SCRATCH.search(str(i.get("file_path", ""))) and s["edit_at"] is None:
                        s["edit_at"] = ts
                elif n == "Read":
                    g = guidance_name(str(i.get("file_path", "")))
                    if g:
                        pend[b["id"]] = [g]
                elif n == "Bash":
                    cmd = i.get("command", "")
                    if s["edit_at"] is None and BASH_WRITE.search(cmd):
                        s["bash_write_first"] = True
                    if re.search(r"\b(cat|sed|head|tail)\b", cmd) and not re.search(r"sed\s+-i|cat\s*>", cmd):
                        gs = [g for g in map(guidance_name, re.findall(r"[^\s'\";|&<>]+\.md", cmd)) if g]
                        if gs:
                            pend[b["id"]] = gs
                elif n in ("Agent", "Task") and s["edit_at"] is None:
                    s["agents_before_edit"] += 1
            elif kind == "tool_result":
                r = b.get("content")
                size = len(r) if isinstance(r, str) else sum(len(x.get("text", "")) for x in r or [] if isinstance(x, dict))
                gs = pend.pop(b.get("tool_use_id"), None)
                if gs and not b.get("is_error"):
                    for g in gs:
                        s["reads"].append((g, size // len(gs), s["edit_at"] is None))
    s["resp"] = len(order)
    for mid in order:
        u, model = msgs[mid]
        s["cost"] += price(u, model)
        s["models"].add(model)
    if order:
        s["first_usage"] = msgs[order[0]][0]
    if not sub:
        for p in glob.glob(path[:-6] + "/subagents/*.jsonl"):
            a = parse(p, True)
            s["subcost"] += a["cost"]
            early = s["edit_at"] is None or bool(a["start"] and a["start"] < s["edit_at"])
            s["subreads"] += [(g, n, early) for g, n, _ in a["reads"]]
    return s


cache = {}


def sessions(t):
    out = []
    for sid in t["sids"]:
        if len(paths.get(sid, [])) == 1:
            if sid not in cache:
                cache[sid] = parse(paths[sid][0])
            out.append(cache[sid])
    return out


implement = [t for t in tickets.values() if t["type"] == "implement" and t["status"] == "done" and t["done"] >= SINCE]
for t in implement:
    ss = sessions(t)
    t["ss"] = ss
    t["claude"] = bool(ss) and len(ss) == len(t["sids"])
    t["models"] = set().union(*[s["models"] for s in ss]) if ss else set()
    sk = next((s["skill"] for s in ss if s["skill"]), "")
    t["skill"] = len(sk)
    t["skilltext"] = sk
    t["skillhash"] = hashlib.sha1(sk.split("\n", 1)[-1].split("\nARGUMENTS:")[0].encode()).hexdigest()[:8] if sk else ""
    t["fork105"] = "105K" in sk
    t["start"] = min((s["start"] for s in ss if s["start"]), default="")
claude = [t for t in implement if t["claude"]]


def current(t):
    return t["models"] == {"claude-sonnet-5-6"} and 0 < t["skill"] < LONG


# chars per token: the skill text is the only large thing that differs between the first calls
def side(lo, hi):
    v = [(t["skill"], occ(t["ss"][0]["first_usage"])) for t in claude
         if lo <= t["skill"] < hi and t["models"] == {"claude-sonnet-5-6"}]
    return st.median(a for a, b in v), st.median(b for a, b in v)


(lc, lt), (sc, stk) = side(LONG, 10**9), side(1, LONG)
CPT = (lc - sc) / (lt - stk)

print("== coverage")
print("implement done since", SINCE, len(implement), "| with every Claude transcript", len(claude))
print("origin", collections.Counter(origin(t) for t in implement))
print("models", collections.Counter(tuple(sorted(x.split("claude-")[-1] for x in t["models"])) for t in implement))
print("unpriced models", dict(unpriced))
print("chars per token %.2f (long %.0f chars / %.0f tokens, short %.0f / %.0f)" % (CPT, lc, lt, sc, stk))
print("tickets with no launched skill text:", sum(not t["skill"] for t in claude))
print("with resolved_base:", sum(bool(t["base"]) for t in implement))
for since in (SINCE, "2026-12-24"):
    sel = [t for t in implement if t["done"] >= since]
    print("fork-guard-fired since", since, ":",
          sum(events.get((t["epic"], t["id"]), {}).get("fork-guard-fired", 0) > 0 for t in sel), "of", len(sel))
repo = os.environ.get("REPO")
if repo:
    for rev in ("0e2862bd3~1", "d7ff80f13"):
        src = subprocess.run(["git", "-C", repo, "show", rev + ":skills/gx-implement/SKILL.md"],
                             capture_output=True, text=True, check=True).stdout
        src = re.sub(r"\A---\n.*?\n---\n", "", src, flags=re.S).strip()
        print("launched skill holds the body of %s:" % rev, sum(src in t["skilltext"] for t in claude))
print("check records", len(check_times), min(check_times), max(check_times))

withcost = [t for t in claude if t["cost"]]
rec = [sum(s["cost"] + s["subcost"] for s in t["ss"]) for t in withcost]
diff = sorted(r / t["cost"] for r, t in zip(rec, withcost))
print("recomputed/stamped cost: median %.3f p10 %.3f p90 %.3f | totals %.1f vs %.1f" %
      (st.median(diff), diff[len(diff) // 10], diff[len(diff) * 9 // 10], sum(rec), sum(t["cost"] for t in withcost)))

print("\n== skill texts: (hash, chars, says 105K)")
vers = collections.defaultdict(list)
for t in claude:
    vers[(t["skillhash"], t["skill"], t["fork105"])].append(t)
print("distinct hashes:", len({k[0] for k in vers}))
for k, v in sorted(vers.items(), key=lambda kv: min(t["start"] for t in kv[1])):
    print(k, len(v), min(t["start"] for t in v)[:16], max(t["start"] for t in v)[:16])

# ---- guidance reads
FOUR = (".ai/index.md", "skills/gx-local-tracker.md", "skills/gx-test-guidelines/SKILL.md")


def reads_of(t, before):
    out = collections.Counter()
    for s in t["ss"][:1] if before else t["ss"]:
        for g, n, early in s["reads"] + s["subreads"]:
            if early or not before:
                out[g] += n
    return out


def agent_tok(t):
    return sum(n for g, n in reads_of(t, True).items() if not g.startswith(("docs/", "webui/", "GLOSSARY"))) / CPT


for name, sel in (("all", claude), ("current text, sonnet 5.6", [t for t in claude if current(t)])):
    v = [agent_tok(t) for t in sel]
    print("\n== guidance reads:", name, len(sel))
    print("skills/.ai/CLAUDE only, before first edit: median %.0f mean %.0f none %.0f%%" %
          (st.median(v), st.mean(v), 100 * sum(x == 0 for x in v) / len(v)))
    for before in (True, False):
        all_ = [reads_of(t, before) for t in sel]
        count, chars = collections.Counter(), collections.Counter()
        for c in all_:
            for g, n in c.items():
                count[g] += 1
                chars[g] += n
        print(" before first edit" if before else " whole ticket")
        top = [g for g, _ in chars.most_common(12)]
        for g in top + [g for g in FOUR if g not in top]:
            print("   %-52s %4.1f%% mean tokens %5.0f" % (g, 100 * count[g] / len(sel), chars[g] / CPT / len(sel)))
print("\nfirst session with no Edit/Write:", sum(t["ss"][0]["edit_at"] is None for t in claude),
      "| Bash product write first:", sum(t["ss"][0]["bash_write_first"] for t in claude),
      "| subagent before first edit:", sum(t["ss"][0]["agents_before_edit"] > 0 for t in claude))

# ---- skill share of cost
print("\n== launched skill share of one ticket's cost")
for name, lo, hi in (("long", LONG, 10**9), ("short", 1, LONG)):
    for model in ("claude-sonnet-5-6", "claude-sonnet-5-5"):
        sh, toks = [], []
        for t in withcost:
            if t["models"] != {model} or not lo <= t["skill"] < hi:
                continue
            usd = 0
            for s in t["ss"]:
                if s["skill"]:
                    tok = len(s["skill"]) / CPT
                    h = (s["first_usage"].get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0)
                    usd += tok * ((4 if h else 2.5) + .10 * (s["resp"] - 1)) / 1e6
                    toks.append(tok)
            sh.append(usd / t["cost"])
        if sh:
            sh.sort()
            print(" %-5s %-18s n=%3d skill tokens %.0f share median %.1f%% p90 %.1f%%" %
                  (name, model, len(sh), st.median(toks), 100 * st.median(sh), 100 * sh[int(len(sh) * .9)]))


# ---- per planned ticket
def row(t):
    fam = family(t)
    if not all(x["status"] in ("done", "cancelled") for x in fam):
        return None
    fam = [x for x in fam if x["status"] == "done"]
    if not all(x.get("claude") for x in fam):
        return None
    ev = collections.Counter()
    for x in fam:
        ev.update(events.get((x["epic"], x["id"]), {}))
    ck = [c for x in fam for c in checks.get((x["epic"], x["id"]), [])]
    work = max(t["ctx"] - (t["prefix"] or 48000), 0)
    cost = sum(s["cost"] + s["subcost"] for x in fam for s in x["ss"])
    exp = t["expected"]
    return {
        "epic": t["epic"], "t": t,
        "cost": cost,
        "own_cost": sum(s["cost"] + s["subcost"] for s in t["ss"]),
        "log_cost": math.log(cost),
        "api_responses": sum(s["resp"] for x in fam for s in x["ss"]),
        "elapsed_s": sum(x["elapsed"] for x in fam),
        "active_s": sum(max(x["elapsed"] - x["paused"], 0) for x in fam),
        "forked": int(len(fam) > 1),
        "fork_children": len(fam) - 1,
        "fork_guard": int(ev["fork-guard-fired"] > 0),
        "paused_event": int(ev["paused"] > 0),
        "over_budget_1x": int(work > exp) if exp else None,
        "over_budget_2x": int(work > 2 * exp) if exp else None,
        "check_failed": int(any(c == 1 for c in ck)) if ck else None,
        "check_failed_runs": sum(c == 1 for c in ck) if ck else None,
        "guidance_tok_before_edit": sum(reads_of(t, True).values()) / CPT,
        "work_per_expected": work / exp if exp else None,
        "family_cost_per_expected_100k": cost / exp * 1e5 if exp else None,
        "guidance_tok_agent_only": agent_tok(t),
        "first_call_tokens": occ(t["ss"][0]["first_usage"]),
    }


planned = [r for r in (row(t) for t in claude if not t["parent"]) if r]
MEASURES = [k for k in planned[0] if k not in ("epic", "t")]
print("\nplanned tickets:", len(planned), "epics:", len({r["epic"] for r in planned}))
print("USD: planned own %.1f, fork children %.1f, review fixes %.1f, verify fixes %.1f" % (
    sum(r["own_cost"] for r in planned), sum(r["cost"] - r["own_cost"] for r in planned),
    sum(t["cost"] for t in implement if origin(t) == "code-review"), sum(t["cost"] for t in implement if origin(t) == "verify")))
print("check record coverage: %.0f%%" % (100 * sum(r["check_failed"] is not None for r in planned) / len(planned)))

# epic-level outcomes: every planned ticket of an epic carries the epic's ratio
epic_rows = collections.defaultdict(list)
for r in planned:
    epic_rows[r["epic"]].append(r)
follow = [t for t in tickets.values() if t["epic"].startswith("follow-ups")]


def followups_of(t):
    ref = re.compile(r"gx:%s/%s(?![0-9a-z])" % (re.escape(t["epic"]), re.escape(t["id"])))
    return sum(bool(ref.search(f["body"])) for f in follow)


verdicts = collections.Counter()
for epic, rs in epic_rows.items():
    every = [t for (e, _), t in tickets.items() if e == epic]
    n_all = sum(t["type"] == "implement" and t["status"] == "done" and not t["parent"] for t in every)
    reviews = [t for t in every if t["type"] == "code-review" and t["status"] == "done"]
    for t in reviews:
        sec = re.search(r"^## Consultant triage\n(.*?)(?=^## |\Z)", t["body"], re.M | re.S)
        verdicts["review tickets"] += 1
        verdicts["with Verdict lines"] += bool(sec and re.search(
            r"Verdict:?\*{0,2}:?\s*\*{0,2}(approved|deferred|rejected)", sec.group(1), re.I))
    fixes = sum(t["type"] == "implement" and t["status"] == "done" and origin(t) == "code-review" for t in every)
    vfix = sum(t["type"] == "implement" and t["status"] == "done" and origin(t) == "verify" for t in every)
    for r in rs:
        r["review_fix_tickets_per_ticket"] = fixes / n_all if reviews else None
        r["verify_fix_tickets_per_ticket"] = vfix / n_all if any(t["type"] == "verify" for t in every) else None
        r["review_followups_per_ticket"] = sum(map(followups_of, reviews)) / n_all if reviews else None
EPIC_LEVEL = ["review_fix_tickets_per_ticket", "verify_fix_tickets_per_ticket", "review_followups_per_ticket"]
MEASURES += EPIC_LEVEL
print("review verdict parsing", dict(verdicts))
print("planned done per day", sorted(collections.Counter(r["t"]["done"][:10] for r in planned).items()))

v56 = [r for r in planned if r["t"]["models"] == {"claude-sonnet-5-6"}]
print("planned sonnet 5.6:", len(v56), "epics", len({r["epic"] for r in v56}))


def by_epic(rs, k):
    g = collections.defaultdict(list)
    for r in rs:
        if r.get(k) is not None:
            g[r["epic"]].append(r[k])
    return g


def icc(g):
    k, N = len(g), sum(map(len, g.values()))
    mean = sum(map(sum, g.values())) / N
    msb = sum(len(v) * (st.mean(v) - mean) ** 2 for v in g.values()) / (k - 1)
    msw = sum((x - st.mean(v)) ** 2 for v in g.values() for x in v) / (N - k)
    n0 = (N - sum(len(v) ** 2 for v in g.values()) / N) / (k - 1)
    return max((msb - msw) / (msb + (n0 - 1) * msw), 0) if msb + (n0 - 1) * msw else 0


def draw(groups, n, rng):
    """Whole epics, with replacement, until n tickets."""
    tot = cnt = 0
    while cnt < n:
        v = groups[rng.randrange(len(groups))][:n - cnt]
        tot += sum(v)
        cnt += len(v)
    return tot / cnt


print("\n== smallest visible change: design-effect formula / epic resampling")
for k in MEASURES:
    g = by_epic(v56, k)
    groups = list(g.values())
    vals = [x for v in groups for x in v]
    N, mean, sd, rho = len(vals), st.mean(vals), st.stdev(vals), icc(g)
    deff = 1 + (sum(len(v) ** 2 for v in groups) / N - 1) * rho
    out = []
    for n in (200, 400):
        rng = random.Random(1)
        boot = st.stdev(draw(groups, n, rng) for _ in range(4000))
        a, b = 2.8 * sd * math.sqrt(2 * deff / n), 2.8 * math.sqrt(2) * boot
        rel = (lambda x: 100 * (math.exp(x) - 1)) if k == "log_cost" else (lambda x: 100 * x / mean)
        out.append("%.3g/%.3g (%.0f/%.0f%%)" % (a, b, rel(a), rel(b)))
    em = sorted(st.mean(v) for v in groups if len(v) >= 5)
    print("%-31s n=%d ep=%d mean %.3g sd %.3g ICC %.2f DEFF %.2f | 200: %s | 400: %s | epic means %.3g/%.3g/%.3g" %
          (k, N, len(g), mean, sd, rho, deff, out[0], out[1], em[len(em) // 10], st.median(em), em[len(em) * 9 // 10]))
print("planned per epic %.1f, size-weighted %.1f" % (
    len(v56) / len({r["epic"] for r in v56}), sum(len(v) ** 2 for v in by_epic(v56, "cost").values()) / len(v56)))

# ---- the 2026-12-24 cut
print("\n== long against short skill text, sonnet 5.6")
A = [r for r in v56 if r["t"]["skill"] >= LONG]
B = [r for r in v56 if 0 < r["t"]["skill"] < LONG]
for name, rs in (("long", A), ("short", B)):
    print(name, len(rs), "epics", dict(collections.Counter(r["epic"] for r in rs).most_common()),
          "started", min(r["t"]["start"] for r in rs)[:16], max(r["t"]["start"] for r in rs)[:16],
          "with 105K:", sum(r["t"]["fork105"] for r in rs))
for k in MEASURES:
    ga, gb = list(by_epic(A, k).values()), list(by_epic(B, k).values())
    m = lambda g: sum(map(sum, g)) / sum(map(len, g))
    rng = random.Random(2)
    d = sorted(m([gb[rng.randrange(len(gb))] for _ in gb]) - m([ga[rng.randrange(len(ga))] for _ in ga])
               for _ in range(4000))
    print("%-31s long %9.3g short %9.3g diff %9.3g [%.3g, %.3g]" % (k, m(ga), m(gb), m(gb) - m(ga), d[100], d[3899]))
```
