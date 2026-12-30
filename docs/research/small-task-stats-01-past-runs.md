# What past small task chats can tell about each run

Ticket: `gx:small-task-stats/01`. Read on 2026-12-30, code at commit `f7f0fd361`. All data is from one
machine. Days and times are local (UTC+2). No chat text is quoted.

## Answer

- **22 calls** of `gx-small-task` in 21 chats, 2026-12-24 to 2026-12-29. All Claude, all project
  `gx`. **No Codex run exists.**
- **20 were delivered** (all merged, no PR). **1 has no sure end** (waits on a grilling card).
  **1 was refused at the start check**, so no task started. **0 ended as stopped.**
- Start and end can be read from the main transcript with a small set of rules. The rules below come
  from these 22 calls only. No PR run and no final stop has happened yet, so those two rules are
  untested.
- Elapsed time, agent time and cost come out plausible for all 22.
- `grillround.Count` alone is **not** enough for questions: it misses `AskUserQuestion` (2 runs).
- The first of these chats will be deleted **around 2027-01-23**. The fill-in must run before that,
  or copy what it needs.

## Runs

- **Elapsed**: from the command line to the end of the turn that delivered. With no delivery, to the
  last line.
- **Agent**: union of busy spans of the main chat and the subagents started in the window, as
  `designstats` computes it.
- **Q**: `grillround.Count` questions + `AskUserQuestion` questions.
- **$ / sub $**: `spend.db` records with `root` = the chat and `at` in the window; the second figure
  is the part from subagent transcripts.
- **Steps**: G(rilling card), W(orktree), P(lan), B(uild), C(heck), D(elivery). `-` = no sign.

| Chat | Start | End day | Outcome | End sign | Elapsed min | Agent min | Q | $ | sub $ | Steps |
|---|---|---|---|---|---|---|---|---|---|---|
| 25ec850e | 12-24 15:04 | 12-24 | merged | gx merge | 23.0 | 10.3 | 2+0 | 1.31 | 0.70 | GW-BCD |
| 3cf20347 | 12-24 15:36 | 12-24 | **unclear** | none | 2.5 | 1.2 | 2+0 | 0.54 | 0 | G----- |
| 3a57e534 | 12-24 17:33 | 12-24 | merged | gx merge | 21.2 | 11.8 | 7+0 | 2.45 | 1.35 | GWPBCD |
| 7dbc7782 | 12-24 21:45 | 12-24 | merged | gx merge | 30.0 | 4.3 | 0+5 | 0.35 | 0 | GW--CD |
| 2edc6dbd | 12-24 22:06 | 12-24 | **refused** | reply only | 0.1 | 0.1 | 0+0 | 0.06 | 0 | ------ |
| ee726f69 | 12-24 22:08 | 12-24 | merged | git ff | 14.6 | 4.0 | 0+0 | 0.81 | 0.32 | -W-BCD |
| 4584fd38 | 12-24 22:09 | 12-24 | merged | git ff | 15.9 | 12.4 | 2+0 | 1.74 | 0.98 | GWPBCD |
| 61e67a3a | 12-24 22:55 | 12-24 | merged | gx merge | 14.9 | 13.1 | 1+0 | 1.34 | 0.98 | GW-BCD |
| 603871ba (1) | 12-24 23:54 | 12-24 | merged | gx merge | 4.7 | 3.5 | 2+0 | 1.07 | 0.41 | GW-BCD |
| 603871ba (2) | 12-25 00:02 | 12-25 | merged | gx merge | 8.3 | 8.1 | 1+0 | 1.37 | 0.57 | GW-BCD |
| b14fd7aa | 12-25 09:12 | 12-25 | merged | gx merge | 5.3 | 4.2 | 1+0 | 1.14 | 0.42 | GW-BCD |
| 9ccd60f0 | 12-25 12:08 | 12-26 | merged | gx merge | 2010.6 | 17.9 | 3+0 | 2.07 | 0.90 | GWPBCD |
| e15a3875 | 12-26 21:04 | 12-26 | merged | gx merge | 15.6 | 8.6 | 1+0 | 0.99 | 0.41 | GW-BCD |
| 7562fa75 | 12-26 21:18 | 12-26 | merged | gx merge | 28.2 | 26.1 | 3+0 | 1.58 | 0.97 | GW-BCD |
| e2bafc1a | 12-27 07:28 | 12-27 | merged | gx merge | 64.5 | 10.4 | 2+0 | 0.82 | 0.35 | GW-BCD |
| c3f2d7b1 | 12-27 08:19 | 12-27 | merged | gx merge | 22.0 | 15.6 | 3+0 | 1.57 | 0.96 | GW-BCD |
| e49676ce | 12-27 09:57 | 12-27 | merged | gx merge | 71.7 | 5.5 | 1+0 | 0.97 | 0.31 | GW-BCD |
| 9a4195ff | 12-27 21:50 | 12-27 | merged | gx merge | 5.1 | 5.1 | 0+0 | 0.59 | 0.22 | -W-BCD |
| 87cb6c91 | 12-28 07:36 | 12-28 | merged | git ff, finish | 146.1 | 34.5 | 5+0 | 4.16 | 3.15 | GWPBCD |
| 50258087 | 12-29 13:43 | 12-29 | merged | gx merge, finish | 24.9 | 15.5 | 3+0 | 0.98 | 0.49 | GW-BCD |
| c5496f1e | 12-29 13:51 | 12-29 | merged | gx merge, finish | 10.9 | 10.1 | 0+2 | 1.10 | 0.56 | GW-BCD |
| bb95e99e | 12-29 21:41 | 12-30 | merged | gx merge, finish | 571.8 | 10.1 | 1+0 | 1.56 | 0.48 | GW-BCD |

Delivered per **end** day: 12-24: 7, 12-25: 2, 12-26: 3, 12-27: 4, 12-28: 1, 12-29: 2, 12-30: 1.

## Start

A real call is a line in a **main** Claude transcript with all of:

- `type` is `user`, not a sidechain;
- `message.content` is a **string** that starts with `<command-message>` or `<command-name>`;
- its `<command-name>` is `/gx-small-task`.

What this leaves out, and why it matters:

- Text that only mentions the command: tool results (about 1,400 lines), assistant text, compaction
  summaries, meta lines and subagent briefs.
- Two subagent transcripts hold the command as a `queued_command` attachment. Reading only main
  transcripts avoids counting them.
- Independent check: `~/.claude/history.jsonl` has exactly 22 prompts that start with
  `/gx-small-task`.

Codex: 1,046 rollouts were read, 421 of them `.jsonl.zst`, in `sessions/` and `archived_sessions/`.
5 hold the word, none as a call (`$gx-small-task` or a `<skill>` block in a user message).
`~/.codex/history.jsonl` has no such prompt. So the shape of a real Codex call is **not observed**.

## End and outcome

Signs found in the 22 calls:

| Sign | Runs | Sure? |
|---|---|---|
| `gx merge` result: JSON `"status": "merged"` or text `merged onto …` | 17 | yes |
| `git merge --ff-only` that printed `Fast-forward` | 3 | yes |
| `gx server cleanup-remove` succeeded | 19 | no, supporting only |
| `gx agent progress finish` | 4 | yes, when it follows a delivery |
| `gx agent progress stop` | 1 | **no**: that run resumed and merged |
| `gh pr create` printed a PR link | 0 | expected yes, not observed |

- `cleanup-remove` alone does not prove a delivery: the "too big" path also uses it. It also misses 1
  delivered run (`7562fa75`).
- 3 runs merged with plain `git`, not `gx merge`. A rule that looks only for `gx merge` loses them.
  In `87cb6c91` the Skill tool refused `gx-merge` (it has `disable-model-invocation`), the Agent
  stopped the list, and the Person then asked it to merge.
- Before 12-28 there is no `progress` command at all.

Runs without a sure end:

- `3cf20347`: the last message is a grilling card with no answer. Nothing was made. It could still be
  answered.
- `2edc6dbd`: not a gx chat, so the start check refused. Only the reply text says so: no `progress`
  command and no worktree. Whether a refused call counts as a task is a choice for the design.

## Several runs

- **Two calls in one chat: 1 of 21** (`603871ba`). The first part ends at its merge, before the next
  command.
- **More work after a run without a command:** in the same chat, after run 2, the Person approved a
  fix and the Agent made a new worktree, built, checked and merged again (12-25, 00:16 to 00:19). By
  "one run of the command" it is not a small task. It is **not** in the table.
- **Resumed after a stop: 1** (`87cb6c91`).
- **`/clear` inside a run: 0.** **Compaction inside a run: 0.** Five `/compact` calls in these chats
  all fall between runs.
- **Where a run's part ends:** at the end of the turn that delivered (`turn_duration` line). If there
  is no delivery, at the next `gx-small-task` call or the last line of the file. No subagent response
  came after that point. Later messages in the chat are other work.

## Steps

Signs that mark a step start, all in the main transcript:

| Step | Sign | Runs with it (of 20 delivered) |
|---|---|---|
| Grilling | the command line itself; a card shows it asked something | 20 (card in 18) |
| Worktree | first `gx worktrees add` or `gx agents link-worktree <path>` | 20 |
| Plan | first write to `docs/plans/`, or the plan card | 4 (the skill skips Plan for a one-step task) |
| Build | first `Agent` call after Worktree | 19 (`7dbc7782` built with no subagent) |
| Check | first main-chat `gx check` after Build (or after Worktree) | 20 |
| Merge / Open PR | first `gx-merge` skill call, `gx merge`, `git merge --ff-only` or `gh pr create` | 20 |

- Check against the 4 runs that have `progress` reports: the inferred start differs by 0 to 1 s for
  Worktree, Check and Merge, 3 s for Plan (one run), and 8 to 10 s for Build. Grilling reports come 5
  to 15 s after the command.
- So cost per step can be split for past runs: record time inside the step window; a subagent's
  records go to the step it started in.
- `gx agent progress` reports are **not** in `spend.db`: its `step_report` table has no row for any
  of these runs. It is filled by `gx agent step` (Design steps) only. The transcript is the only
  record of them.

## Questions, agent time and cost

**Questions**

- `grillround.Count` over the run's messages matches the cards in every run.
- It returns 0 for `7dbc7782` (5 questions) and `c5496f1e` (2), which asked with
  `AskUserQuestion`. It reads agent text only. Add the `AskUserQuestion` questions.
- **The plan approval card counts**: it is a normal `❓ **Q` card. It adds 1 in the 4 runs with a
  plan.
- Cards asked during the build count too. A card that is asked again after a side question counts
  twice.
- Past small task chats have no saved counts: their conversation records are `kind: session`, with no
  `grilling` and no `totals`. `convrecord` counts Design sessions only.

**Agent time**

- Plausible for all runs: never above elapsed, and long waits drop out (2010 min elapsed, 18 min
  agent).
- It can be too low when the main chat waits for a **background shell** (1 run, `9ccd60f0`, one
  `gx check`).
- It can be too high when the chat waits on a **permission prompt**: only `AskUserQuestion` and
  `ExitPlanMode` answers, and plain person messages, are treated as waiting.

**Cost**

- For all 22 runs, the response ids in the transcripts and in `spend.db` match exactly: none missing,
  none extra, none under another root.
- A record has no subagent mark, so **subagent cost needs the transcripts** (match by record id,
  `<request id>/<message id>`). After the files are deleted it cannot be worked out again.
- The first response of a run re-reads the chat's earlier context, so a run started late in a long
  chat costs more. This is real spend, not an error.
- Dollar figures are gx's own prices. They were not checked against a bill.

## How long the files last

- **Claude Code deletes them.** Transcripts older than `cleanupPeriodDays` are removed, 30 days by
  default; subagent files go with their parent
  ([claude-directory, "Application data"](https://code.claude.com/docs/en/claude-directory#application-data)).
  The setting is not set in the user settings here.
- The page does not say how age is measured. Local files agree with "last write": among main
  transcripts over 30 days old, 9 are Claude desktop sessions (exempt by default, same page) and 1 is
  a CLI file at exactly 30.0 days.
- All 21 chats are CLI. The oldest, last written 2026-12-24 (`25ec850e`, `7dbc7782`, `2edc6dbd`,
  `ee726f69`, `4584fd38`), go **around 2027-01-23**. A resumed chat lasts longer.
- `history.jsonl`, `spend.db` and gx conversation records are not removed by this. The same page says
  `history.jsonl` is kept (except under HIPAA settings). `spendstore` has no delete statement.
- Codex: rollouts here go back to 2026-03-06, compressed to `.zst`. No age deletion was seen. No run
  depends on it.

## Open points

- PR runs and runs that stop for good have never happened: their end rules are untested.
- A real Codex call has never happened: its shape is unknown from past data.
- The rules read what the Agent did. An Agent that delivers some other way (a new command form) would
  show as "unclear".
- Design choices this raises: does a refused start count; does uncommanded follow-up work count; is a
  run with an unanswered card left out for good.

## Probe commands

`P` is a scratch folder outside the repository that holds the scripts. `W` is a worktree of this
repository. Scripts print ids, times, counts and command names; `text.py` prints chat text and was
used locally only.

```sh
cp ~/.local/state/gx/spend.db "$P/spend-copy.db"
python3 -I "$P/survey.py"
python3 -I "$P/codex.py"
python3 -I "$P/analyze.py" "$P/spend-copy.db" "$P/runs.json"
python3 -I "$P/checks.py" "$P/runs.json"
python3 -I "$P/text.py" 2edc6dbd 12-24T20:06:00 12-24T20:59:00
# copy the two Go probes to $W/designstats/zz_probe_test.go and $W/zzprobe/probe_test.go
cd "$W" && PROBE_DIR="$P" gx brief go-test ./designstats ./zzprobe -run '^TestZZProbe' -count=1
cat "$P/busy.txt" "$P/count.txt"
```

`survey.py`

```python
import collections, glob, json, os, re

HOME = os.path.expanduser("~")
shapes = collections.Counter()


def texts(content):
    if isinstance(content, str):
        yield "str", content
        return
    for b in content or []:
        if isinstance(b, dict):
            if b.get("type") == "text":
                yield "text-block", b.get("text", "")
            elif b.get("type") == "tool_use":
                yield "tool_use", json.dumps(b.get("input"))
            elif b.get("type") == "tool_result":
                yield "tool_result", json.dumps(b.get("content"))


for path in glob.glob(HOME + "/.claude/projects/**/*.jsonl", recursive=True):
    sub = "/subagents/" in path
    with open(path, errors="replace") as f:
        for line in f:
            if "gx-small-task" not in line:
                continue
            d = json.loads(line)
            t = d.get("type")
            msg = d.get("message") or {}
            found = False
            for kind, s in texts(msg.get("content") if isinstance(msg, dict) else None):
                if "gx-small-task" not in s:
                    continue
                found = True
                start = s.lstrip()[:40]
                if re.match(r"<command-(message|name)>", start) and re.search(r"<command-name>/?gx-small-task</command-name>", s):
                    shape = "COMMAND"
                elif start.startswith(("/gx-small-task", "$gx-small-task")):
                    shape = "PLAIN"
                else:
                    shape = "mention"
                if t == "user" or shape != "mention":
                    shapes[(t, kind, shape, sub, bool(d.get("isMeta")))] += 1
            if not found and re.search(r'"(content|prompt|display)":\s*"(<command-[a-z]+>)?[^"]{0,30}/gx-small-task', json.dumps(d)):
                shapes[(t, (d.get("attachment") or {}).get("type"), "slash-start", sub)] += 1

for k, v in sorted(shapes.items(), key=str):
    print(v, k)
for base in ("/.claude/", "/.codex/"):
    n = 0
    for line in open(HOME + base + "history.jsonl", errors="replace"):
        d = json.loads(line)
        n += str(d.get("display") or d.get("text") or "").lstrip().startswith(("/gx-small-task", "$gx-small-task"))
    print(base + "history.jsonl", n)
```

`codex.py`

```python
import glob, json, os, subprocess

HOME = os.path.expanduser("~")
paths = []
for root in ("/.codex/sessions", "/.codex/archived_sessions"):
    for pat in ("*.jsonl", "*.jsonl.zst"):
        paths += glob.glob(HOME + root + "/**/" + pat, recursive=True)
mention = real = 0
oldest = None
for p in paths:
    if p.endswith(".zst"):
        raw = subprocess.run(["zstd", "-dcq", p], capture_output=True, check=True).stdout.decode(errors="replace")
    else:
        raw = open(p, errors="replace").read()
    day = os.path.basename(p)[8:18]
    oldest = min(oldest or day, day)
    if "gx-small-task" not in raw:
        continue
    mention += 1
    for line in raw.splitlines():
        if "gx-small-task" not in line:
            continue
        pl = json.loads(line).get("payload") or {}
        if pl.get("type") == "message" and pl.get("role") == "user":
            for b in pl.get("content") or []:
                s = b.get("text", "").lstrip()
                if s.startswith("$gx-small-task") or s.startswith("<skill>\n<name>gx-small-task<"):
                    real += 1
print("rollouts", len(paths), "zst", sum(p.endswith(".zst") for p in paths), "with the word", mention, "real calls", real, "oldest", oldest)
```

`analyze.py`

```python
"""Usage: python3 -I analyze.py <copy of spend.db> <runs.json out>"""
import datetime, glob, json, os, re, sqlite3, sys

HOME = os.path.expanduser("~")
CMD = re.compile(r"^\s*<command-(?:message|name)>.*?<command-name>/?gx-small-task</command-name>", re.S)


def t(s):
    return datetime.datetime.fromisoformat(s.replace("Z", "+00:00"))


def load(path):
    return [json.loads(l) for l in open(path, errors="replace") if l.strip()]


def blocks(d):
    c = (d.get("message") or {}).get("content")
    return [{"type": "text", "text": c}] if isinstance(c, str) else (c or [])


def is_call(d):
    c = (d.get("message") or {}).get("content")
    return d.get("type") == "user" and not d.get("isSidechain") and isinstance(c, str) and bool(CMD.search(c))


def person_line(d):
    c = (d.get("message") or {}).get("content")
    return (d.get("type") == "user" and not d.get("isMeta") and not d.get("isCompactSummary")
            and isinstance(c, str) and not c.lstrip().startswith("<task-notification"))


def signals(lines):
    calls, out = {}, []
    for d in lines:
        ts = d.get("timestamp")
        if d.get("isSidechain") or d.get("type") not in ("user", "assistant"):
            continue
        for b in blocks(d):
            if d["type"] == "assistant" and b.get("type") == "tool_use":
                name, inp = b["name"], b.get("input") or {}
                cmd = inp.get("command", "") if name == "Bash" else ""
                found = []
                for kind, rx in (
                    ("wt-add", r"gx worktrees add"), ("wt-link", r"gx agents link-worktree (?!--clear)"),
                    ("check", r"(?:^|&&|;|\n)\s*gx check\b"),
                    ("merge", r"(?:^|&&|;|\n)\s*(?:gx merge\s|git (?:-C \S+ )?merge --ff-only)"),
                    ("pr", r"gh pr create"), ("cleanup", r"gx server cleanup-remove"),
                    ("finish", r"gx agent progress finish"), ("stop", r"gx agent progress stop")):
                    if re.search(rx, cmd):
                        found.append(kind)
                for m in re.finditer(r'gx agent progress (step|skip) "?(Open PR|\w+)', cmd):
                    found.append("report-%s-%s" % (m.group(1), m.group(2)))
                if name == "Agent":
                    found.append("agent")
                if name == "Skill" and inp.get("skill") == "gx-merge":
                    found.append("merge-skill")
                if name in ("Write", "Edit") and "/docs/plans/" in inp.get("file_path", ""):
                    found.append("planfile")
                if name == "AskUserQuestion":
                    found.append("auq:%d" % len(inp.get("questions") or []))
                for kind in found:
                    calls.setdefault(b["id"], []).append(len(out))
                    out.append({"at": ts, "kind": kind, "ok": None, "merged": None})
            elif d["type"] == "assistant" and b.get("type") == "text":
                n = len(re.findall(r"(?m)^[ \t]*❓ \*\*Q", b["text"]))
                if n:
                    kind = "plancard" if "Start the build with this plan" in b["text"] else "card"
                    out.append({"at": ts, "kind": "%s:%d" % (kind, n), "ok": True})
            elif b.get("type") == "tool_result":
                for i in calls.get(b.get("tool_use_id"), []):
                    res = json.dumps(b.get("content"))
                    out[i]["ok"] = not b.get("is_error")
                    if out[i]["kind"] == "merge":
                        out[i]["merged"] = bool(re.search(r'status\\*": \\*"merged|Fast-forward|merged onto ', res))
    return out


def turn_end(lines, at):
    end = at
    for d in lines:
        ts = d.get("timestamp")
        if not ts or t(ts) <= t(at):
            continue
        if person_line(d):
            break
        if d.get("type") in ("user", "assistant"):
            end = ts
        if d.get("subtype") == "turn_duration":
            return ts
    return end


def responses(path, start, end):
    out = {}
    for d in load(path):
        m = d.get("message") or {}
        if d.get("type") != "assistant" or not d.get("requestId") or not m.get("id"):
            continue
        if t(start) <= t(d["timestamp"]) <= t(end):
            out[d["requestId"] + "/" + m["id"]] = d["timestamp"]
    return out


db = sqlite3.connect("file:%s?mode=ro" % sys.argv[1], uri=True)
runs = []
for path in glob.glob(HOME + "/.claude/projects/*/*.jsonl"):
    if "gx-small-task</command-name>" not in open(path, errors="replace").read():
        continue
    lines = load(path)
    idx = [i for i, d in enumerate(lines) if is_call(d)]
    for n, i in enumerate(idx):
        sid = os.path.basename(path)[:-6]
        start = lines[i]["timestamp"]
        part = lines[i:idx[n + 1] if n + 1 < len(idx) else len(lines)]
        sig = signals(part)
        delivered = next((s for s in sig if (s["kind"] == "merge" and s["merged"]) or (s["kind"] == "pr" and s["ok"])), None)
        last = max((d["timestamp"] for d in part if d.get("type") in ("user", "assistant") and d.get("timestamp")), key=t)
        if delivered:
            outcome = "merged" if delivered["kind"] == "merge" else "pr"
            end = turn_end(part, delivered["at"])
        else:
            outcome, end = "none", last
        sig_in = [s for s in sig if t(s["at"]) <= t(end)]
        subs = glob.glob(path[:-6] + "/subagents/*.jsonl")
        main_r = responses(path, start, end)
        sub_r, late_sub = {}, {}
        for p in subs:
            sub_r.update(responses(p, start, end))
            first = next((d["timestamp"] for d in load(p) if d.get("timestamp")), None)
            if first and t(start) <= t(first) <= t(end):
                late_sub.update(responses(p, end, "2999-01-01T00:00:00Z"))
        ns = lambda s: int(t(s).timestamp() * 1e9)
        rows = db.execute("select id, dollars from record where root=? and at between ? and ?", (sid, ns(start), ns(end))).fetchall()
        ids = {r[0] for r in rows}
        both = set(main_r) | set(sub_r)
        other_root = db.execute("select count(*) from record where id in (%s) and root<>?" % ",".join("?" * len(both)), [*both, sid]).fetchone()[0] if both else 0
        runs.append({
            "id": sid[:8], "path": path, "cwd": lines[i].get("cwd"), "start": start, "end": end, "outcome": outcome,
            "after_end_person_msgs": sum(1 for d in part if person_line(d) and t(d["timestamp"]) > t(end) and not d["message"]["content"].startswith("<")),
            "compact_inside": sum(1 for d in part if d.get("subtype") == "compact_boundary" and t(d["timestamp"]) <= t(end)),
            "dollars": sum(r[1] for r in rows), "records": len(rows),
            "sub_dollars": sum(r[1] for r in rows if r[0] in sub_r),
            "transcript_responses": len(both), "missing_in_db": len(both - ids), "db_not_in_transcripts": len(ids - both),
            "other_root": other_root, "late_sub_responses": len(late_sub), "subagent_files": len(subs),
            "step_reports": db.execute("select count(*) from step_report where conversation=? and at between ? and ?", (sid, ns(start), ns(end))).fetchone()[0],
            "signals": sig_in,
        })
runs.sort(key=lambda r: t(r["start"]))
json.dump(runs, open(sys.argv[2], "w"), indent=1)


def first(r, *kinds, after=None):
    for s in r["signals"]:
        if s["kind"].split(":")[0] in kinds and (after is None or t(s["at"]) >= t(after)):
            return s["at"]
    return None


total = {}
for r in runs:
    wt = first(r, "wt-add", "wt-link")
    agent = first(r, "agent", after=wt) if wt else None
    steps = {
        "card": first(r, "card", "auq"), "worktree": wt, "plan": first(r, "planfile", "plancard"), "build": agent,
        "check": first(r, "check", after=agent) if agent else first(r, "check", after=wt) if wt else None,
        "deliver": first(r, "merge-skill", "merge", "pr"),
    }
    for k, v in steps.items():
        total[k] = total.get(k, 0) + bool(v)
    count = lambda p: sum(int(s["kind"].split(":")[1]) for s in r["signals"] if s["kind"].startswith(p))
    print(r["id"], t(r["start"]).astimezone().strftime("%m-%d %H:%M"), t(r["end"]).astimezone().strftime("%m-%d %H:%M"), r["outcome"],
          round((t(r["end"]) - t(r["start"])).total_seconds() / 60, 1), round(r["dollars"], 2), round(r["sub_dollars"], 2),
          *(r[k] for k in ("records", "transcript_responses", "missing_in_db", "db_not_in_transcripts", "other_root",
                           "late_sub_responses", "after_end_person_msgs", "compact_inside", "step_reports")),
          "| cards", count("card:"), "plan", count("plancard:"), "auq", count("auq:"),
          "| steps " + "".join(k[0] if v else "-" for k, v in steps.items()))
    names = {"Grilling": "start", "Worktree": "worktree", "Plan": "plan", "Build": "build", "Check": "check", "Merge": "deliver"}
    seen = set()
    for s in r["signals"]:
        if s["kind"].startswith("report-step-"):
            name = s["kind"][len("report-step-"):]
            if name in seen or name not in names:
                continue
            seen.add(name)
            sign = r["start"] if name == "Grilling" else steps.get(names[name])
            if sign:
                print("    reported vs sign", name, round((t(sign) - t(s["at"])).total_seconds()))
print("runs", len(runs), "step sign counts", total)
```

`checks.py`

```python
import collections, glob, json, os, re, sys, time

HOME = os.path.expanduser("~")
runs = json.load(open(sys.argv[1]))
ids = {r["path"].rsplit("/", 1)[1][:-6] for r in runs}
now = time.time()
records = [json.load(open(p)) for p in glob.glob(HOME + "/.local/share/gx/conversations/*.json")]

for r in runs:
    cmds, bg = set(), 0
    for line in open(r["path"]):
        d = json.loads(line)
        if d.get("type") != "assistant" or not r["start"] <= d.get("timestamp", "") <= r["end"]:
            continue
        for b in d["message"]["content"]:
            if b.get("type") != "tool_use" or b["name"] != "Bash":
                continue
            c = b["input"].get("command", "")
            bg += bool(b["input"].get("run_in_background"))
            for tag, rx in (("gx-merge", r"gx merge "), ("git-ff", "merge --ff-only"), ("gh-pr", "gh pr create")):
                if re.search(rx, c):
                    cmds.add(tag)
    ok = lambda kind: any(s["kind"] == kind and s["ok"] for s in r["signals"])
    rec = next((x for x in records if x["id"].startswith(r["id"])), None)
    entry = {json.loads(l).get("entrypoint") for l in open(r["path"])} - {None}
    written = os.path.getmtime(r["path"])
    print(r["id"], r["outcome"], sorted(cmds), "cleanup", ok("cleanup"), "finish", ok("finish"),
          "stop", any(s["kind"] == "stop" for s in r["signals"]), "bg", bg,
          "record", rec and (rec.get("kind"), "grilling" if rec.get("grilling") is not None else "-", "totals" if rec.get("totals") else "-"),
          entry, "gone-about", time.strftime("%Y-%m-%d", time.localtime(written + 30 * 86400)))

for line in open(HOME + "/.claude/history.jsonl"):
    x = json.loads(line)
    d = str(x.get("display", "")).strip()
    if x.get("sessionId") in ids and d.startswith(("/clear", "/compact", "/resume", "/branch", "/rewind")):
        print("history", x["sessionId"][:8], d.split()[0], x["timestamp"])

old = collections.Counter()
ages = []
for p in glob.glob(HOME + "/.claude/projects/*/*.jsonl"):
    age = (now - os.path.getmtime(p)) / 86400
    ages.append(age)
    if age > 30:
        old.update({json.loads(l).get("entrypoint") for l in open(p, errors="replace")} - {None})
print("main transcripts", len(ages), "oldest days", round(max(ages), 1), "over 30 days", sum(a > 30 for a in ages), dict(old))
```

`text.py`

```python
import glob, json, os, sys

HOME = os.path.expanduser("~")
sid, start, end = sys.argv[1], sys.argv[2], sys.argv[3]
for p in glob.glob(HOME + "/.claude/projects/*/" + sid + "*.jsonl"):
    for line in open(p, errors="replace"):
        d = json.loads(line)
        at = d.get("timestamp") or ""
        if not (start <= at[5:19] <= end) or d.get("type") not in ("user", "assistant"):
            continue
        c = d["message"].get("content")
        for b in [{"type": "text", "text": c}] if isinstance(c, str) else c:
            if b.get("type") == "text":
                print(at[11:19], d["type"], b["text"][:400].replace("\n", " / "))
            elif b.get("type") == "tool_use":
                print(at[11:19], "tool", json.dumps(b.get("input"))[:300])
            elif b.get("type") == "tool_result":
                print(at[11:19], "result", b.get("is_error", ""), json.dumps(b.get("content"))[:300])
```

Go probe for agent time (`designstats/zz_probe_test.go`)

```go
package designstats

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestZZProbeBusy(t *testing.T) {
	dir := os.Getenv("PROBE_DIR")
	if dir == "" {
		t.Skip("no PROBE_DIR")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "runs.json"))
	if err != nil {
		t.Fatal(err)
	}
	var runs []struct {
		ID, Path   string
		Start, End time.Time
	}
	if err := json.Unmarshal(raw, &runs); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	var c *Cache
	for _, r := range runs {
		agents, err := c.readAgents([]string{r.Path})
		if err != nil {
			t.Fatal(err)
		}
		w := span{r.Start, r.End}
		var all, main []span
		for _, a := range agents {
			if a.kind != mainAgent && !w.contains(a.start()) {
				continue
			}
			for _, b := range a.busy() {
				all = append(all, b.within(w))
				if a.kind == mainAgent {
					main = append(main, b.within(w))
				}
			}
		}
		fmt.Fprintf(&out, "%s %s elapsed=%.1f agent=%.1f main=%.1f\n", r.ID, r.Start.Local().Format("01-02 15:04"),
			r.End.Sub(r.Start).Minutes(), unionSeconds(all)/60, unionSeconds(main)/60)
	}
	if err := os.WriteFile(filepath.Join(dir, "busy.txt"), []byte(out.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
```

Go probe for question counts (`zzprobe/probe_test.go`)

```go
package zzprobe

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/chatreader"
	"github.com/elentok/gx/grillround"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/transcript"
)

func TestZZProbeCount(t *testing.T) {
	dir := os.Getenv("PROBE_DIR")
	if dir == "" {
		t.Skip("no PROBE_DIR")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "runs.json"))
	if err != nil {
		t.Fatal(err)
	}
	var runs []struct {
		ID, Path   string
		Start, End time.Time
	}
	if err := json.Unmarshal(raw, &runs); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, r := range runs {
		res, ok, err := chatreader.ReadFile(harness.Claude, r.Path, transcript.Images{})
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		var msgs []transcript.ChatMessage
		for _, m := range res.Messages {
			if !m.At.Before(r.Start) && !m.At.After(r.End) {
				msgs = append(msgs, m)
			}
		}
		questions, rounds, summaries := 0, 0, 0
		for _, it := range grillround.Count(msgs) {
			questions += it.Questions
			if it.Questions > 0 {
				rounds++
			} else {
				summaries++
			}
		}
		fmt.Fprintf(&out, "%s %s msgs=%d questions=%d rounds=%d summaries=%d\n", r.ID, r.Start.Local().Format("01-02 15:04"),
			len(msgs), questions, rounds, summaries)
	}
	if err := os.WriteFile(filepath.Join(dir, "count.txt"), []byte(out.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
```

## Sources

- `skills/gx-small-task/SKILL.md`: steps, stops, delivery, removal.
- `grillround/count.go`, `grillround/grillround.go`: what counts as a question.
- `designstats/agents.go`, `designstats/states.go`, `designstats/designstats.go`: busy spans and their
  union.
- `spendstore/store.go`, `spendstore/stepreport.go`, `server/sessions/sessionlink.go`: record fields
  and step reports.
- `migrations/claudecollect.go`: a record's `root` is the parent chat, for subagents too.
- `server/sessions/convrecord/convrecord.go`, `conversations/conversations.go`: conversation records.
- `server/cleanup/write.go`: removal refuses a branch that is not proven merged.
- [Claude Code, the .claude directory](https://code.claude.com/docs/en/claude-directory#application-data):
  retention.
