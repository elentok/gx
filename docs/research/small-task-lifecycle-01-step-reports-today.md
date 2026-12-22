# Step reports and session records today

Research for map ticket `gx:small-task-lifecycle/01`. Code paths are relative to the repo root, at
branch `small-task-lifecycle-design` (HEAD `eb867451f`). Data was read on 2026-12-22.

## Answers in short

- **Reliability.** Claude Design conversations: 141 of 170 reported a step, 29 reported none (17%).
  Codex: 2 of 2 reported, too few to say anything. All 29 had the instruction and ran
  `gx agent link`, then never ran `gx agent step`.
- **Lifecycle.** `ReportedStep` is cleared only when the status *changes* to a promptable one. Exit,
  `/clear`, a relaunch and a server restart do not clear it by themselves. No event clears the
  session's identity fields. A forked session starts with a fresh record.
- **Web.** A meta write made through `UpdateSessionMeta` publishes an SSE event at once, and the page
  refetches the whole snapshot. There is no timer or debounce on that path.

## 1. How reliably agents call gx agent step

### Age of the data

- The `step_report` table came in commit `4b308a68b` (2026-12-16 15:38 UTC), first released in
  v0.60.0. The first row is at 2026-12-16 19:23:42 UTC. Sessions before that are not counted.
- The verb `gx agent step` is older (commit `ff93fb670`, 2026-10-25), but it kept no history then.
- Rows: `172 | 28 | 143 | 0` (reports, gx sessions, conversations, rows with no conversation id).
  Last row 2026-12-22 09:07:59 UTC.

### Population and filter

- One unit is one **conversation** (a Claude transcript or a Codex root rollout), because a run
  starts after `/clear` or `/new`. Subagent threads are left out.
- Start at or after the first report row (2 minutes of slack).
- Counted: a conversation given `gx-design` by command, or one that read its `SKILL.md` and then ran
  `gx agent link`. 5 conversations that only read the file are excluded. All 172 counted ones turned
  out to be given it by command.
- "Reported" means `step_report` has a row with that conversation id.

### Counts

Script output lines (see `Probe commands`):

```
claude {... 'has_row': 141, 'in_gx_or_unknown': 170, 'linked_no_step': 29, 'ran_link': 170, 'ran_step_cmd': 141}
codex {'has_row': 2, 'in_gx_or_unknown': 2, 'loaded_skill': 2, 'ran_link': 2, 'ran_step_cmd': 2}
spend.db Design roots in window: {'codex': 2, 'claude': 169}
  of them without a row: {'claude': 29}
rows whose conversation is outside the population: 0 of 143
```

- `spend.db` alone gives nearly the same result (`record.grp='Design'`: 169 Claude roots, 29 without
  a row).
- 141 Claude conversations ran `gx agent step`, and 141 have a row. So no conversation lost its
  reports to a failed command, a stopped server or a run outside gx. The misses are commands never
  run.

### Missed or never told

All counted conversations were given the skill, and its text holds the instruction
(`skills/gx-design/SKILL.md:161-163`: "At each detection, including after a chain, report the step
it starts with `gx agent step <step>`"). So these 29 are misses, not "never told". The line did not
change in the window: it was last changed on 2026-10-25 (`316bcdb4d`,
`git log -G"gx agent step <step>" -- skills/gx-design/SKILL.md`).

### What the missed reports have in common

| Split (Claude, `[with row, without row]`) | Script line |
| --- | --- |
| Started on a ticket address: 35% missed | `('link argument', 'ticket-address') [34, 18]` |
| Started on an epic: 9% missed | `('link argument', 'epic') [107, 11]` |
| Sonnet: 21% missed | `('model', 'claude-sonnet-5-5') [108, 28]` |
| Opus: 3% missed | `('model', 'claude-opus-5-5') [32, 1]`, `('model', 'claude-opus-5-6') [1, 0]` |

- 25 of the 29 read `skills/gx-design/ticket.md`, so they were map-ticket runs
  (`missed runs by (read ticket.md, ran gx tickets resolve): {(True, True): 21, (True, False): 4, (False, False): 4}`).
  With `reported runs that read ticket.md: 72`, that is 25 of 97 map-ticket runs missed (26%),
  against 4 of 73 other runs (5%).
- `ticket.md` never mentions `gx agent step`. The instruction is only in `SKILL.md`, before the
  detection list. `ticket.md` does tell the agent to write `--design-step resolve-tickets`, and 10
  missed runs did write it and still did not report. That the split placement *causes* the misses
  is an inference, not proven.
- Misses are spread over the days (1, 10, 4, 9 and 5 on 12-16, 17, 19, 20 and 21), not one bad day.

### Late reports

- Claude: 138 of 141 reported within 10 tool calls and 60 seconds of `gx agent link`
  (`tool calls between median=3 p90=6 max=35; seconds median=5 p90=9 max=2946`). The 3 late ones all
  had a typed reply from the Person between the link and the report (2 `review`, 1 `spec`).
- Codex: 1 of 2 late (`chart`, 13726 s), also after a typed reply.
- A step change inside one conversation (a chain after `gx agent context-window --fits`): `review`
  was reported after 17 of 18 "fits" verdicts. `spec` checks: 4 reported again, and 6 had already
  reported `spec`, so the step did not change.

### Limits of this data

- Codex: 2 conversations in one gx session. No reliability number for Codex is possible.
- It measures one skill with 170 runs, mostly one model. It does not show how a short skill such as
  `gx-small-task` would do.
- Reports per later turn were not measured. A report is cleared at each idle (section 2), and the
  skill asks for a report only at each detection.

## 2. The session record on each event

The record is `Meta` (`server/sessions/sessiontypes.go`), one JSON file per session.

**Not cleared by any event below** (only their own write verbs change them): `ID`, `Harness`,
`Project`, `Dir`, `MadeWorktree`, `Ticket`, `Flow`, `FlowKey`, `FixOf`, `Initiative`,
`InitiativeStep`, `LaunchDesign`, `DesignTicket`, `LinkedWorktree`, `RemoteControl`, `Tier`,
`CreatedAt`, `AutoAdvanceOff`, `AutoQueue`, `RebaseNote`. `Name` follows the terminal title while
`AutoName` is set.

### End of a turn

`server/sessions/sessionwatch.go:180-300`. "Promptable" is Idle, or Working with Background
(`server/wire/sessiontypes.go:221`). Blocked is not.

- Changes: `Status`, `StatusChangedAt`. `Unread` may be raised.
- Cleared: `ReportedStep`, `ReportedTitle`, but only inside the "status changed" branch
  (`sessionwatch.go:218-220`). A turn so short that the poll sees Idle then Idle (`missedTurn`)
  raises Unread and does **not** clear them.
- Also: `NextPrompt` is taken and sent, a pending `FirstPrompt` is typed and cleared, a pending model
  switch is recorded on the first idle, and a stepped session may get `Actionable` set.
- Kept: `Notices` (cleared later, when a gx send reads the input box cleanly,
  `server/sessions/prompt/typing.go`), `ConversationID`.

### /clear or /new

- The harness reports a new conversation id. Then: `ConversationID` replaced, `CodexTurnID` cleared,
  the old conversation's totals saved (`sessionwatch.go`, the `msg.ConversationID` branch).
- `ReportedStep` is not touched by the id change itself. It is normally already empty at Idle.
- All other fields kept, including `NextPrompt`, `Notices`, `LinkedWorktree`.
- Because the Person typed: a non-gx-raised `Actionable`, `AutoSends` and `AutoAdvanceWaiting` are
  cleared (`server/sessions/prompt/personinput.go`; web sends: `notePersonTyped` in
  `sessionprompt.go`). gx's own Design Continue clears `Actionable` and `AutoSends` too.
- Claude gets a new id on `/clear`: `harness/claudepid.go` (`newSession`). For Codex the id is the one
  its SessionStart hook saved (`harness/codexwatch.go:136`), and `webui/src/agents/SessionView.tsx`
  notes that the screen clears before the new id arrives.

### Compaction

- No code writes `Meta` for compaction. `server/sessions` only reads it (chat rows and usage
  counters). So the only effect is whatever status change the harness shows, with the end-of-turn
  rules.
- That the conversation id stays the same is **unconfirmed**.

### Model switch (gx's switch, Idle only)

`server/sessions/sessionswitch.go`.

- At the start: `Run` +1, `AutoAdvanceWaiting` false, auto-advance and auto-queue countdowns stopped.
- Relaunch (`sessionresume.go:124`): `Run` +1 again, `Status` empty (Starting), `StatusChangedAt`
  now, `Exit` empty, `Stopped`, `NoResume`, `RestoreCrashed` false, `CodexTurnID` empty,
  `CodexAppServer` false, `AddDirs` and `FirstPrefilled` rewritten.
- The old agent's exit is ignored, because `Run` moved. So no exit rules apply.
- `Model`, `Effort`, `SwitchedByHand`, `SwitchPrev`, `SwitchUnconfirmed`, `SwitchedAt` are written
  at the new agent's first idle. A failure rolls back and relaunches (`sessionconfirm.go`).
- Same conversation is resumed. `harness/vimprobe.go:63-65` says Claude makes a new id on resume;
  then the `/clear` id rules apply.
- `ReportedStep` survives the relaunch until the new agent reaches Idle.
- A model changed inside the agent (`/model`) is not written to `Meta.Model`: only gx's switch,
  Restore and launch write it.

### Server restart

`RestoreSessions`, `server/sessions/sessionresume.go:169`.

- **Holder still alive** (the usual case): nothing is reset. The watch reconnects, and the first
  status is compared with the saved one. If it changed while the server was down, the end-of-turn
  rules apply.
- **Holder left an exit code, or the Person had stopped it**: the Exit rules.
- **Holder dead, `agents.restore-sessions-on-start` off**: `markExited` only. `Status` Exited, `Exit`
  crashed, `AutoAdvanceWaiting` false, `RestoreCrashed` set. **Kept**: `Unread`, `Actionable`,
  `FirstPrompt`, `NextPrompt`, `CodexTurnID`, `ReportedStep`.
- **Same, setting on**: as Restore, but `RestoredAt` is zeroed, `NextPrompt` is not held, and
  `Unread.Resumed` is set when the session was Working.
- Memory-only state is lost: a pending switch, countdowns.

### Exit

`recordSessionExit`, `server/sessions/sessionwatch.go:420`.

- Changes: `Status` Exited, `StatusChangedAt`, `Exit` (clean or crashed), `RestoreCrashed`,
  `AutoAdvanceWaiting` false. A Stop also sets `Stopped` (and `NoResume` for Hold or Archive).
- Cleared: `FirstPrompt`, `CodexTurnID`, `Actionable` (kept only for the unknown-command card after a
  Stop).
- `Unread` raised, unless stopped or on screen.
- **Kept**: `ReportedStep`, `ReportedTitle`, `NextPrompt`, `ConversationID`, `Notices`.
- Remove deletes the whole session folder (`sessions.go`, `RemoveSession`).

### Restore

The web's Restore is `POST /v1/sessions/resume` (`ResumeSession`, `sessionresume.go:32`).

- Same id, name, `Unread`, `Actionable`, `Ticket`.
- Changes: `RestoredAt` now, `NextPrompt` marked held, `Run` +1, `Status` empty, `Exit` empty,
  `Stopped`, `NoResume`, `RestoreCrashed`, `AutoAdvanceWaiting` false. A picked model also clears
  `HandoffTier`, `SwitchUnconfirmed`, `SwitchPrev`.
- `ReportedStep` survives until the first idle.

### Fork

- **gx Session fork** (`/gx-fork`, `skills/gx-fork/SKILL.md`): the source record is not copied or
  reset. The skill runs `gx agent actionable` on the source, which sets `Actionable`. It saves drafts;
  starting a draft makes a new session with a fresh `Meta`. So nothing like a reported step moves
  over.
- **The harness's own fork** (Claude `/fork`, `--fork-session`): gx has no code for it. If the harness
  reports a new conversation id, the `/clear` rules would apply. **Unconfirmed**.

## 3. From record write to web page

| Step | Source | Interval |
| --- | --- | --- |
| `gx agent step` posts to the server | `cmd/agent/agents.go:333-363`, `server/sessions/sessionlink.go:72` | at once |
| Atomic meta write, then `session-changed` published | `server/sessions/sessions.go:810-840` | at once |
| Broker numbers the event and fans it out | `server/broker/broker.go` | at once; 64 buffered per subscriber, 256 replayable |
| SSE `/v1/events` writes and flushes it | `server/rootroutes.go:151` | at once; heartbeat 15 s when idle |
| Page reads any event and refetches `/v1/snapshot` | `webui/src/connection.ts:199,243` | at once, no debounce; one fetch in flight and one queued |
| Server builds the snapshot, reading every session's meta | `server/rootroutes.go:79-132` | per request; **time not measured** |
| Chat view also refetches the chat on an event for its session | `webui/src/design/chat.ts:44`, `webui/src/ticket/detail.ts:135-145` | at once |

Status changes come one step earlier:

- Claude's pid file is polled every 100 ms (`harness/claudepid.go:37`). The holder streams a status
  when it changes (`nativerunner/holder/holdersock.go:465-500`), and the watch writes the meta.
- The chat transcript is polled every 2 s (`server/sessions/chat/chat.go:22`, `poll.go`), only while
  Starting or Working or just after a slash command. It publishes `session-chat-changed`.

When the stream is down: reconnect backoff 1 s to 15 s, watchdog 45 s of silence, "Offline" shown
after 5 s (`webui/src/connection.ts:6-10`). Coming back to the tab always reconnects and refetches.
The 60 s tick only re-renders relative times. There is no periodic snapshot poll.

A new write path must publish. `UpdateSessionMeta` does it; code that calls `WriteMeta` directly has
to publish itself (some writes, such as the switch's `Run` bump, do not).

## Unconfirmed

- Compaction keeps the conversation id, and what status a `/compact` shows.
- Whether Claude's status leaves Idle during `/clear`.
- When Codex's SessionStart hook reports the new id after `/new`.
- What the harness's own fork reports to gx.
- The time from event to repaint. Only the code path was traced.

## Probe commands

Variables:

```sh
STATE="${XDG_STATE_HOME:-$HOME/.local/state}/gx"
CLAUDE_PROJECTS="$HOME/.claude/projects"
CODEX_DIR="$HOME/.codex"
PROBE=/path/to/an/empty/scratch/folder
```

`mode=ro` alone failed with `unable to open database file (14)`, so `immutable=1` was added
(journal mode is `delete`).

```sh
sqlite3 -header "file:$STATE/spend.db?mode=ro&immutable=1" "PRAGMA journal_mode; SELECT count(*) AS reports, count(DISTINCT session) AS sessions, count(DISTINCT conversation) AS convs, sum(conversation='') AS no_conv, datetime(min(at)/1000000000,'unixepoch') AS first, datetime(max(at)/1000000000,'unixepoch') AS last FROM step_report"
sqlite3 -header "file:$STATE/spend.db?mode=ro&immutable=1" "SELECT session, conversation, datetime(at/1000000000,'unixepoch') AS at_utc, step FROM step_report ORDER BY at"
sqlite3 -header "file:$STATE/spend.db?mode=ro&immutable=1" "WITH r AS (SELECT root, harness, min(at) AS first_at FROM record WHERE grp='Design' GROUP BY root, harness), n AS (SELECT r.*, (SELECT count(*) FROM step_report s WHERE s.conversation=r.root) AS by_conv, (SELECT count(*) FROM step_report s WHERE s.session=r.root) AS by_session FROM r WHERE first_at >= (SELECT min(at) FROM step_report)) SELECT harness, count(*) AS design_roots, sum(by_conv>0 OR by_session>0) AS with_report, sum(by_conv=0 AND by_session=0) AS without_report FROM n GROUP BY harness"
python3 -I "$PROBE/design_steps.py" "$STATE" "$CLAUDE_PROJECTS" "$CODEX_DIR"
python3 -I "$PROBE/peek.py" "$CLAUDE_PROJECTS" <conversation-id-prefix>...
```

`design_steps.py` (all counts in section 1):

```python
#!/usr/bin/env python3
"""Compare Design conversations on disk with the step_report rows in spend.db.

Usage: design_steps.py <state-dir> <claude-projects-dir> <codex-home> [--detail]
Read-only. Prints counts, and with --detail one line per conversation (no chat text).
"""
import collections
import glob
import json
import os
import re
import sqlite3
import sys
from datetime import datetime, timezone

state, claude_dir, codex_home = sys.argv[1:4]
detail = "--detail" in sys.argv

db = sqlite3.connect(f"file:{state}/spend.db?mode=ro&immutable=1", uri=True)
reports = collections.defaultdict(list)
for conv, at, step in db.execute("SELECT conversation, at, step FROM step_report ORDER BY at"):
    reports[conv].append((at / 1e9, step))
cutoff = db.execute("SELECT min(at) FROM step_report").fetchone()[0] / 1e9
end = db.execute("SELECT max(at) FROM step_report").fetchone()[0] / 1e9
spend_design = {
    r: h
    for r, h in db.execute(
        "SELECT root, harness FROM record WHERE grp='Design' GROUP BY root, harness HAVING min(at) >= ?",
        (int(cutoff * 1e9),),
    )
}

STEP_CMD = re.compile(r"(?:^|[;&|\n]\s*|\")gx agent step ([a-z-]+)")
LINK_CMD = re.compile(r"(?:^|[;&|\n]\s*|\")gx agent link ")
FITS_CMD = re.compile(r"(?:^|[;&|\n]\s*|\")gx agent context-window --fits ([a-z-]+)")
SET_CMD = re.compile(r"--design-step[ =]([a-z-]+)")


def ts(s):
    return datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()


def new():
    return {"start": None, "opening": "", "events": [], "outside": False, "model": "", "skill": False,
            "command": False, "ticket_md": False, "resolved": False, "user_turns": [], "results": {}}


def note_cmd(c, at, cmd, cid):
    c["resolved"] = c["resolved"] or "gx tickets resolve " in cmd
    c["ticket_md"] = c["ticket_md"] or "gx-design/ticket.md" in cmd
    for m in STEP_CMD.finditer(cmd):
        c["events"].append((at, "step", m.group(1), cid))
    if LINK_CMD.search(cmd):
        arg = re.search(r"gx agent link ([^\s;&|\"']+)", cmd)
        c["events"].append((at, "link", arg.group(1) if arg else "", cid))
    for m in FITS_CMD.finditer(cmd):
        c["events"].append((at, "fits", m.group(1), cid))
    if "gx tickets set" in cmd:
        for m in SET_CMD.finditer(cmd):
            c["events"].append((at, "set", m.group(1), cid))


def text_of(content):
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        return "\n".join(x.get("text", "") for x in content if isinstance(x, dict))
    return ""


def read_claude(path):
    c = new()
    first_user = True
    for line in open(path, errors="replace"):
        try:
            d = json.loads(line)
        except ValueError:
            continue
        if d.get("isSidechain"):
            continue
        t = d.get("type")
        if t not in ("user", "assistant"):
            continue
        at = ts(d["timestamp"])
        c["start"] = c["start"] or at
        msg = d.get("message", {})
        content = msg.get("content")
        if t == "user":
            text = text_of(content)
            # A turn the person typed (not a tool result or an injected note).
            if isinstance(content, str) and not d.get("isMeta"):
                c["user_turns"].append((at,))
            if first_user and text and not d.get("isMeta"):
                first_user = False
                m = re.search(r"<command-name>/?([^<]+)</command-name>", text)
                if m:
                    c["opening"] = m.group(1)
                else:
                    m = re.match(r"\s*[/$](\S+)", text)
                    c["opening"] = m.group(1) if m else "(text)"
            if "<command-name>/gx-design</command-name>" in text:
                c["skill"] = c["command"] = True
            if isinstance(content, list):
                for b in content:
                    if isinstance(b, dict) and b.get("type") == "tool_result":
                        out = text_of(b.get("content"))
                        c["results"][b.get("tool_use_id")] = out
        else:
            model = msg.get("model", "")
            if model and model != "<synthetic>":
                c["model"] = model
            for b in content if isinstance(content, list) else []:
                if not isinstance(b, dict) or b.get("type") != "tool_use":
                    continue
                inp = b.get("input", {})
                if b.get("name") == "Bash":
                    note_cmd(c, at, inp.get("command", ""), b.get("id"))
                if "gx-design/SKILL.md" in str(inp.get("file_path", "")):
                    c["skill"] = True
                if "gx-design/ticket.md" in str(inp.get("file_path", "")):
                    c["ticket_md"] = True
                c["events"].append((at, "tool", b.get("name"), b.get("id")))
    return c


def read_codex(path):
    c = new()
    meta = {}
    for line in open(path, errors="replace"):
        try:
            d = json.loads(line)
        except ValueError:
            continue
        p = d.get("payload") or {}
        if d.get("type") == "session_meta" and not meta:
            meta = p
            continue
        if "timestamp" not in d:
            continue
        at = ts(d["timestamp"])
        c["start"] = c["start"] or at
        if d.get("type") == "turn_context":
            c["model"] = p.get("model", c["model"])
        if d.get("type") != "response_item":
            continue
        kind = p.get("type")
        if kind == "message" and p.get("role") == "user":
            text = "\n".join(x.get("text", "") for x in p.get("content", []) if isinstance(x, dict))
            if not text.lstrip().startswith("<"):
                c["user_turns"].append((at,))
            m = re.match(r"\s*[/$]([a-z0-9-]+)", text)
            if m and not c["opening"]:
                c["opening"] = m.group(1)
            if re.match(r"\s*[/$]gx-design\b", text) or "<name>gx-design</name>" in text:
                c["skill"] = c["command"] = True
        elif kind in ("function_call", "custom_tool_call", "local_shell_call"):
            raw = p.get("arguments") or p.get("input") or json.dumps(p.get("action", {}))
            if "gx-design/SKILL.md" in raw:
                c["skill"] = True
            # Codex wraps commands in JSON or a JS snippet; match on the quoted command.
            note_cmd(c, at, raw.replace("\\\"", "\"").replace("\\n", "\n").replace("'", "\""), p.get("call_id"))
            c["events"].append((at, "tool", p.get("name", ""), p.get("call_id")))
        elif kind in ("function_call_output", "custom_tool_call_output"):
            c["results"][p.get("call_id")] = str(p.get("output"))
    c["subagent"] = bool(meta.get("parent_thread_id")) or "subagent" in json.dumps(meta.get("source", ""))
    c["id"] = meta.get("id") or meta.get("session_id")
    return c


convs = {}
for path in glob.glob(f"{claude_dir}/*/*.jsonl"):
    if os.path.getmtime(path) < cutoff:
        continue
    c = read_claude(path)
    if c["start"] and c["start"] >= cutoff - 120:
        c["harness"] = "claude"
        convs[os.path.basename(path)[:-6]] = c
for path in glob.glob(f"{codex_home}/sessions/*/*/*/*.jsonl") + glob.glob(f"{codex_home}/archived_sessions/*.jsonl"):
    if os.path.getmtime(path) < cutoff:
        continue
    c = read_codex(path)
    if c["start"] and c["start"] >= cutoff - 120 and not c["subagent"]:
        c["harness"] = "codex"
        convs[c["id"]] = c
codex_zst = [p for p in glob.glob(f"{codex_home}/*sessions/**/*.zst", recursive=True) if os.path.getmtime(p) >= cutoff]

# Population: a Design run, i.e. a conversation that was given gx-design (the only
# skill that says to call gx agent step) by command, or that read its SKILL.md and
# then ran `gx agent link`. Reading the file alone (to edit it) is not a run.
pop = {k: c for k, c in convs.items()
       if c["command"] or (c["skill"] and any(e[1] == "link" for e in c["events"]))}
print("read SKILL.md but not a Design run (excluded):", sum(1 for k, c in convs.items() if c["skill"] and k not in pop))


def iso(x):
    return datetime.fromtimestamp(x, timezone.utc).strftime("%m-%d %H:%M:%S")


def link_arg(c):
    for e in c["events"]:
        if e[1] == "link":
            return "ticket-address" if re.search(r"/\d", e[2]) else "epic"
    return "no-link"


for h in ("claude", "codex"):
    table = collections.defaultdict(lambda: [0, 0])
    lag = collections.Counter()
    missed_chain = collections.Counter()
    got_chain = collections.Counter()
    for k, c in pop.items():
        if c["harness"] != h:
            continue
        got = bool(reports.get(k))
        steps = [e for e in c["events"] if e[1] == "step"]
        has_set = sorted({e[2] for e in c["events"] if e[1] == "set"})
        for key in (("link argument", link_arg(c)), ("model", c["model"]), ("day", iso(c["start"])[:5]),
                    ("first reported / missed", steps[0][2] if steps else "none; set=" + ",".join(has_set))):
            table[key][0 if got else 1] += 1
        links = [e for e in c["events"] if e[1] == "link"]
        if links and steps:
            i, j = c["events"].index(links[0]), c["events"].index(steps[0])
            n = sum(e[1] == "tool" and e[3] not in (links[0][3], steps[0][3]) for e in c["events"][i:j])
            gap = steps[0][0] - links[0][0]
            lag["<=10 tool calls after link" if n <= 10 else ">10 tool calls after link"] += 1
            lag["<=60s after link" if gap <= 60 else ">60s after link"] += 1
            if n > 10 or gap > 60:
                print(h, "late report:", "step=" + steps[0][2], "link=" + link_arg(c), "model=" + c["model"],
                      "tool calls=%d" % n, "seconds=%.0f" % gap, "read ticket.md=%s" % c["ticket_md"],
                      "asked a question first=%s" % any(u[0] > links[0][0] and u[0] < steps[0][0] for u in c["user_turns"]))
        for idx, e in enumerate(c["events"]):
            if e[1] == "fits":
                out = c["results"].get(e[3], "").strip().splitlines()
                if out and out[-1].strip().strip('"}').endswith("fits"):
                    (got_chain if any(s[1] == "step" and s[2] == e[2] for s in c["events"][idx:]) else missed_chain)[e[2]] += 1
    print(h, "runs [with row, without row] by:")
    for key in sorted(table):
        print("  ", key, table[key])
    print(h, "first-report lateness:", dict(lag))
    print(h, "chains reported:", dict(got_chain), "chains not reported:", dict(missed_chain))
    mine = {k: c for k, c in pop.items() if c["harness"] == h}
    print(h, "runs given gx-design by command:", sum(c["command"] for c in mine.values()), "of", len(mine))
    miss = [c for k, c in mine.items() if not reports.get(k)]
    print(h, "missed runs by (read ticket.md, ran `gx tickets resolve`):",
          dict(collections.Counter((c["ticket_md"], c["resolved"]) for c in miss)))
    print(h, "reported runs that read ticket.md:", sum(c["ticket_md"] for k, c in mine.items() if reports.get(k)))
    unrep = collections.Counter()
    for k, c in mine.items():
        for idx, e in enumerate(c["events"]):
            if e[1] == "fits":
                before = any(s[1] == "step" and s[2] == e[2] for s in c["events"][:idx])
                after = any(s[1] == "step" and s[2] == e[2] for s in c["events"][idx:])
                if not after:
                    unrep[(e[2], "same step already reported" if before else "never reported")] += 1
    print(h, "fits checks with no later report of that name:", dict(unrep))


print(f"window: {iso(cutoff)} .. {iso(end)} UTC; codex compressed rollouts in window: {len(codex_zst)}")
for h in ("claude", "codex"):
    p = {k: c for k, c in pop.items() if c["harness"] == h}
    cnt = collections.Counter()
    lag_tools, lag_secs = [], []
    for k, c in p.items():
        ev = c["events"]
        steps = [e for e in ev if e[1] == "step"]
        link = [e for e in ev if e[1] == "link"]
        outside = any("not in a gx session" in c["results"].get(e[3], "") for e in link + steps)
        cnt["loaded_skill"] += 1
        if outside:
            cnt["outside_gx"] += 1
            continue
        cnt["in_gx_or_unknown"] += 1
        cnt["ran_link"] += bool(link)
        cnt["ran_step_cmd"] += bool(steps)
        cnt["has_row"] += bool(reports.get(k))
        if not link:
            cnt["no_link"] += 1
        if link and not steps:
            cnt["linked_no_step"] += 1
        if steps and not reports.get(k):
            cnt["step_cmd_no_row"] += 1
        if steps and link:
            i = ev.index(link[0])
            j = ev.index(steps[0])
            between = [e for e in ev[i:j] if e[1] == "tool" and e[3] not in (link[0][3], steps[0][3])]
            lag_tools.append(len(between))
            lag_secs.append(steps[0][0] - link[0][0])
        # chains: a fits check that said "fits" should be followed by a report of that step
        for e in ev:
            if e[1] == "fits":
                out = c["results"].get(e[3], "").strip().splitlines()
                if out and out[-1].strip().strip('"}') .endswith("fits"):
                    cnt["chain_fits"] += 1
                    cnt["chain_reported"] += any(s[1] == "step" and s[2] == e[2] for s in ev[ev.index(e):])
    print(h, dict(sorted(cnt.items())))
    if lag_tools:
        lag_tools.sort()
        lag_secs.sort()
        n = len(lag_tools)
        print(f"{h} link->first step: n={n} tool calls between median={lag_tools[n // 2]} p90={lag_tools[int(n * .9)]} max={lag_tools[-1]}; "
              f"seconds median={lag_secs[n // 2]:.0f} p90={lag_secs[int(n * .9)]:.0f} max={lag_secs[-1]:.0f}")

print("spend.db Design roots in window:", dict(collections.Counter(spend_design.values())))
print("  of them without a row:", dict(collections.Counter(h for r, h in spend_design.items() if r not in reports)))
print("  without a row, by (transcript found, loaded gx-design, opening):",
      dict(collections.Counter((r in convs, convs.get(r, {}).get("skill"), convs.get(r, {}).get("opening")) for r in spend_design if r not in reports)))
print("skill-loaded conversations not in spend Design:", sum(1 for k in pop if k not in spend_design))
print("rows whose conversation is outside the population:", sum(1 for k in reports if k not in pop),
      "of", len(reports))

if detail:
    for k, c in sorted(convs.items(), key=lambda kv: kv[1]["start"]):
        if not (c["skill"] or k in spend_design):
            continue
        if reports.get(k):
            continue
        ev = c["events"]
        short = " ".join(f"{e[1]}:{e[2]}" for e in ev if e[1] != "tool")
        print(c["harness"], k[:8], iso(c["start"]), "open=" + str(c["opening"]), "skill=%s" % c["skill"],
              "model=" + c["model"], "tools=%d" % sum(e[1] == "tool" for e in ev), "|", short[:200])
```

`peek.py` (used only to see, on this machine, what a few missed runs did):

```python
#!/usr/bin/env python3
"""Local-only view of one Claude transcript: tool names and the head of each command."""
import glob
import json
import re
import sys

for root in sys.argv[2:]:
    path = glob.glob(f"{sys.argv[1]}/*/{root}*.jsonl")[0]
    print("=====", root)
    for line in open(path, errors="replace"):
        d = json.loads(line)
        if d.get("isSidechain") or d.get("type") not in ("user", "assistant"):
            continue
        content = d.get("message", {}).get("content")
        if d["type"] == "user":
            text = content if isinstance(content, str) else " ".join(
                b.get("text", "") for b in content if isinstance(b, dict))
            m = re.search(r"<command-args>([^<]{0,80})", text)
            if m:
                print("ARGS", m.group(1))
            continue
        for b in content:
            if b.get("type") == "tool_use":
                i = b.get("input", {})
                s = i.get("command") or i.get("file_path") or i.get("skill") or i.get("description") or ""
                print(b["name"], s.replace("\n", " ; ")[:110])
```
