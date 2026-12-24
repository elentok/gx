# Telling /clear apart

Research for map ticket `gx:small-task-lifecycle/08`. gx code paths are relative to the repo root, at
`67c01c331`. Versions: Claude Code 2.1.358, Codex CLI 0.177.4 (source read at tag `rust-v0.177.4`,
commit `50c90d2e`). Probes and local data: 2026-12-24.

Words used for each claim: **confirmed** (seen in a probe, or stated by the owner's code or docs),
**inferred** (follows from them, not seen), **unconfirmed**.

## Answers in short

- **Compaction keeps the conversation id**, manual and automatic, in Claude and Codex. Confirmed.
- **The id alone cannot be the rule.** Resume, fork, branch and Codex side chats also replace it.
- **The `SessionStart` hook's `source` tells them apart.** Claude reports `clear` at once. Codex
  reports `clear` for `/clear` but **`startup` for `/new`**, both only at the **next prompt**.
- gx installs no Claude `SessionStart` hook today. Its Codex one keeps only the last payload, and gx
  reads only `session_id` and `cwd` from it, not `source`.
- Claude's plan option "Yes, clear context" (off by default) reports `clear`, the same as `/clear`.

## 1. Compaction and the conversation id

| Case | Result | Proof |
| --- | --- | --- |
| Claude `/compact` | same id; `SessionStart` `source=compact` | probe, confirmed |
| Claude auto | same id; `PreCompact`/`PostCompact` `trigger=auto`, `source=compact` | probe, confirmed |
| Codex `/compact` | same id; `source=compact`, sent at the **next** turn | probe, confirmed |
| Codex auto | same id | local rollouts, confirmed for the id |

- Local data, counts only. Claude: 53 compactions (33 manual, 20 auto) in 38 of 7057 transcripts.
  Every boundary line carries the file's own id. Codex: 16 compactions in 15 of 592 rollouts; all 15
  files keep the id in their name, and all 15 have a later turn in the same file.
- Codex source: compaction only queues a start source, `core/src/session/mod.rs:5444`.
- One probe run showed Claude's `PreCompact` (`auto`) with no compaction after it. So `PreCompact`
  does not prove that a compaction happened.

## 2. /clear and /new

### Claude

- `/clear` sends `SessionEnd` `reason=clear` (old id), then `SessionStart` `source=clear` (new id).
  Confirmed by probe and by the [hooks docs](https://code.claude.com/docs/en/hooks).
- It arrives **at once**: the hook ran within 0.1 s of the pid file showing the new `sessionId`.
- Claude holds the next prompt until synchronous `SessionStart` hooks finish (hooks docs). So a
  removal done in that hook lands before the new conversation can report a step. Inferred.
- `/new` and `/reset` are aliases of `/clear`
  ([commands](https://code.claude.com/docs/en/commands)). Confirmed by docs.

### Codex

- Codex queues the source when the thread is made (`core/src/session/session.rs:2362-2398`) and runs
  the hook only inside a turn (`core/src/hook_runtime.rs:143`, `core/src/session/turn.rs:390`).
- So after `/new` or `/clear` **nothing arrives until the next prompt**. Confirmed by probe.
- `/clear` gives `source=clear` (`tui/src/app/event_dispatch.rs:713-727`). Confirmed.
- `/new` gives `source=startup`, the same as a launch
  (`tui/src/app/event_dispatch.rs:389-394`, `session_lifecycle.rs:1434-1443`). Confirmed.
- Queued sources run one after the other. `/clear` then `/compact` with no prompt between would run
  `clear` then `compact` at the same turn, and gx's file would keep only `compact`. Inferred.

## 3. Other events that replace the id

"New id" means the id gx would read changes. "List by id alone" is what an id-only rule would do.

### Claude

| Event | New id | `source` | List by id alone | Status |
| --- | --- | --- | --- | --- |
| `/clear`, `/new`, `/reset` | yes | `clear` | removed (right) | confirmed |
| Plan accept, "Yes, clear context" | yes | `clear` | removed (**same work goes on**) | confirmed |
| `/branch` | yes | `fork` | removed by mistake | confirmed |
| `/resume` to another conversation | yes | `resume` | removed (debatable) | confirmed |
| `/rewind`, "previous session" entry after `/clear` | yes | `resume` | removed by mistake | confirmed |
| `/rewind`, restore conversation | no | none | kept | confirmed |
| `/rewind`, summarize | no | not probed | kept | docs ([checkpointing](https://code.claude.com/docs/en/checkpointing)) |
| `/fork` (background copy) | no, for this process | `fork`, from **another** process | kept | confirmed |
| `claude --resume <id>` (gx Restore, model switch) | no | `resume` | kept | confirmed |
| `/compact`, auto compaction | no | `compact` | kept | confirmed |
| `/cd` | no | not probed | kept | inferred from [commands](https://code.claude.com/docs/en/commands) ("keeping the conversation") |

- `/branch` sends `SessionEnd` with `reason=resume` for the old conversation.
- The background `/fork` copy inherits the launch's `--settings`, so it runs the same hooks with its
  own new id. A gx hook must not act on an event that is not this chat's own. Confirmed by probe.
- The plan option needs `showClearContextOnPlanAccept`, default `false`
  ([settings](https://code.claude.com/docs/en/settings-reference)). Its hooks are identical to
  `/clear`. The only difference seen: the new transcript's first user entry has a `planContent` key.
  That is Claude's internal format, which the
  [sessions docs](https://code.claude.com/docs/en/sessions) say can change in any release.
- `harness/vimprobe.go:64-65` says Claude makes a new id on resume. In this probe, interactive
  `--resume` kept it.

### Codex

| Event | New id | `source` | List by id alone | Status |
| --- | --- | --- | --- | --- |
| `/new` | yes | `startup` | removed (right) | confirmed |
| `/clear` | yes | `clear` | removed (right) | confirmed |
| Plan accept, "Yes, clear context and implement" | yes | `clear` | removed (**same work goes on**) | source (`session_lifecycle.rs:1591-1602`, `chatwidget/plan_implementation.rs`) |
| `/fork` | yes | `fork` | removed by mistake | confirmed |
| `/side`, `/btw` | yes, and **gx stays on it** | `fork` | removed by mistake | confirmed for `/side`; `/btw` is its alias |
| `/resume` to another conversation | yes | `resume` | removed (debatable) | confirmed |
| Edit an earlier prompt (Esc Esc) | no | none | kept | confirmed |
| `/compact` | no | `compact` | kept | confirmed |

- All new ids arrive only at the next prompt in that thread.
- **Side chat today:** its hook writes the side id into `codex-session.json`. Closing it and sending a
  prompt in the main thread sends no hook, so gx keeps the side chat's id until another event. Seen
  in the hook file; what the gx page then shows was not probed.
- Title and recap helper threads run with hooks off
  (`tui/src/temporary_structured_request.rs:85`). Subagents send `SubagentStart`, not `SessionStart`
  (`core/src/hook_runtime.rs:149-173`). So they cannot replace the id.
- Codex also has `SessionEnd`, but its reason is always `other`
  (`hooks/src/events/session_end.rs:24`). It does not help.

### gx's own replacements

`restartConversation` (`server/sessions/sessionhandoff.go:140-150`) writes a new id itself, for the
charting handoff to the worker tier and for `RestartFresh`. No harness signal is needed: gx can decide
there whether the list stays.

## 4. How gx learns the id today

- **Claude:** polls the pid file every 100 ms and reads `sessionId` (`harness/claudepid.go:240-295`,
  `366-372`). Any change counts.
- **Codex:** a `SessionStart` hook copies its whole payload over `codex-session.json`
  (`harness/codex.go:45-61`). The watcher reads `session_id` and `cwd`
  (`harness/codexwatch.go:120-139`).
- Both end in one branch that replaces `Meta.ConversationID`, with no reason attached
  (`server/sessions/sessionwatch.go:243-249`).
- **Hooks gx installs for chats.** Claude: `PreToolUse` `Bash` guard (Design chats), `PreToolUse`
  `AskUserQuestion` (plain and Fix chats), `server/sessions/sessions.go:477-483`; `PostToolUse`
  context note for implement agents (`server/sched/contextnote.go:16`). No `SessionStart`. Codex:
  `PreToolUse` guards and the `SessionStart` copy (`harness/codex.go:130-135`, `396-408`), launched
  with `--dangerously-bypass-hook-trust`.

## 5. Rules gx could use

### A. Remove on the hook's source (recommended)

Never remove the list because the id changed. Remove it on a `SessionStart` event:

- **Claude:** `source=clear`.
- **Codex:** `source=clear`, or `source=startup` with an id that differs from the chat's current one.
- Every other source keeps the list: `compact`, `resume`, `fork`.

Needed:

- A `SessionStart` hook on every Claude chat launch **and resume** (`--settings` is not restored on
  resume, per the sessions docs).
- The hook hands gx **each event** (a gx command, or an appended line). A file that is overwritten can
  lose a `clear` behind a `compact`.

Gaps:

- Claude plan "clear context" removes the list. Off by default. Accept it, or also check the new
  transcript for `planContent` (internal format).
- Codex plan "clear context and implement" removes the list. It looks the same as `/clear` to a hook.
- Codex is late: after `/new` or `/clear` the old list stays on screen until the next prompt.
- Codex's agents view can start another thread, which would also report `startup`. Unconfirmed.
- gx's own restarts: Claude reports `startup` (list kept), Codex reports `startup` with a new id (list
  removed). Handle it in `restartConversation` so both harnesses agree.
- If hooks are turned off (`disableAllHooks`, or a managed-hooks-only policy), Claude sends nothing
  and the list stays after `/clear`. Inferred from the hooks docs.
- Claude `/clear` then the rewind menu's previous session: the list is already gone.

### B. Id changed, with exceptions read from the transcript

Read the new transcript to see why it started (a `/clear` command entry, copied history). No new
hook, but it rests on internal formats, and Codex's id still comes from the hook. Not probed beyond
the key names in section 3.

### C. Id changed, no exceptions

No work. Removes the list by mistake on `/branch`, `/resume`, Codex `/fork` and `/side`, and on
rewinding to the previous session.

### Possible addition for Codex lateness

gx sees what is sent from the web page, so it could remove the list when `/clear` or `/new` is sent
there. It would miss commands typed in the terminal, so it adds to rule A and cannot replace it.
Inferred; the send path was not traced for this.

## Not confirmed

- Claude `/resume` onto a still-running background session, `←` to agent view, `/background` and
  `/teleport`: not probed.
- Claude `/cd` and rewind summarize: docs only.
- Codex plan clear-context and agents view: source only.
- Codex with the App Server pilot on: probed only as a plain TUI.
- What the gx web page shows after a Codex side chat.

## Sources

- [Claude hooks](https://code.claude.com/docs/en/hooks),
  [sessions](https://code.claude.com/docs/en/sessions),
  [commands](https://code.claude.com/docs/en/commands),
  [checkpointing](https://code.claude.com/docs/en/checkpointing),
  [settings reference](https://code.claude.com/docs/en/settings-reference).
- [openai/codex at `rust-v0.177.4`](https://github.com/openai/codex/tree/rust-v0.177.4/codex-rs);
  Codex paths above are under `codex-rs/`.
- The gx code at `67c01c331`.

## Probe commands

No probe was denied. All runs used a private tmux server and an empty folder.

```sh
P=/path/to/an/empty/probe/folder
mkdir -p "$P/work" "$P/codexwork"
```

`$P/log.py`:

```python
"""Hook logger: append only structural fields of a hook payload."""
import json
import os
import sys
import time

d = json.load(sys.stdin)
keep = {k: d.get(k) for k in ("hook_event_name", "source", "reason", "trigger", "session_id") if k in d}
tp = d.get("transcript_path")
keep["transcript"] = os.path.basename(tp)[-42:] if tp else None
keep["t"] = round(time.time(), 2)
with open(sys.argv[1], "a") as f:
    f.write(json.dumps(keep) + "\n")
```

`$P/watch.py`:

```python
"""Log each change of the watched file's conversation id and status.

watch.py <file> <out> <seconds>
"""
import json
import sys
import time

path, out, secs = sys.argv[1], sys.argv[2], float(sys.argv[3])
last = None
end = time.time() + secs
while time.time() < end:
    try:
        d = json.load(open(path))
        cur = (d.get("sessionId") or d.get("session_id"), d.get("status") or d.get("source"))
    except (OSError, ValueError):
        cur = last
    if cur != last:
        with open(out, "a") as f:
            f.write(json.dumps({"t": round(time.time(), 2), "id": cur[0], "state": cur[1]}) + "\n")
        last = cur
    time.sleep(0.1)
```

`$P/settings.json` (write the real path in place of `$P`):

```json
{
  "hooks": {
    "SessionStart": [{"hooks": [{"type": "command", "command": "python3 -I $P/log.py $P/claude-hooks.jsonl"}]}],
    "SessionEnd": [{"hooks": [{"type": "command", "command": "python3 -I $P/log.py $P/claude-hooks.jsonl"}]}],
    "PreCompact": [{"hooks": [{"type": "command", "command": "python3 -I $P/log.py $P/claude-hooks.jsonl"}]}],
    "PostCompact": [{"hooks": [{"type": "command", "command": "python3 -I $P/log.py $P/claude-hooks.jsonl"}]}],
    "UserPromptSubmit": [{"hooks": [{"type": "command", "command": "python3 -I $P/log.py $P/claude-hooks.jsonl"}]}]
  }
}
```

`$P/settings-plan.json`: the same `SessionStart`, `SessionEnd` and `UserPromptSubmit` groups, writing
to `$P/claude-plan.jsonl`, plus `"showClearContextOnPlanAccept": true` at the top level.

Claude runs. Each line typed below was sent with `tmux -L probe08 send-keys -t <s> -l '<text>'`, then
`send-keys -t <s> Enter`, with a wait for the reply. Menus were driven with `Up`, `Down` and `Enter`.

```sh
BASE="env -i HOME=$HOME PATH=$PATH USER=$USER SHELL=/bin/zsh LANG=en_US.UTF-8 TERM=xterm-256color DISABLE_AUTOUPDATER=1"
tmux -L probe08 -f /dev/null new-session -d -s c -x 200 -y 50 -c "$P/work" "$BASE claude --model haiku --settings $P/settings.json"
tmux -L probe08 display -p -t c '#{pane_pid}'   # accept the folder trust dialog first
python3 -I "$P/watch.py" "$HOME/.claude/sessions/<pane_pid>.json" "$P/claude-pid.jsonl" 420 &
# typed: Reply with the single word ok | /compact | /branch | Reply with the single word two |
#        /clear | /resume (pick the branch) | /fork reply with the single word three |
#        /rewind (restore conversation, resend) | /clear | /rewind (previous session entry) | /exit
claude agents --json                 # find the /fork background copy
claude stop <its-short-id>
# auto compaction and --resume
tmux -L probe08 -f /dev/null new-session -d -s d -x 200 -y 50 -c "$P/work" "$BASE CLAUDE_AUTOCOMPACT_PCT_OVERRIDE=20 CLAUDE_CODE_AUTO_COMPACT_WINDOW=100000 claude --model haiku --resume <branch-id> --settings $P/settings.json"
# typed: two one-word prompts | /exit
# plan clear context
tmux -L probe08 -f /dev/null new-session -d -s q -x 200 -y 50 -c "$P/work" "$BASE claude --model haiku --permission-mode plan --settings $P/settings-plan.json"
# typed: Write a one line plan to print hello, then call ExitPlanMode right away. Do not read any files.
# then Enter on "Yes, clear context", then /exit
python3 -I "$P/keys.py" "$HOME/.claude/projects" <plan-clear-id> <slash-clear-id>
```

`$P/keys.py`:

```python
"""Print the entry types and keys of the first lines of Claude transcripts (no content).

keys.py <projects-dir> <session-id>...
"""
import glob
import json
import sys

for sid in sys.argv[2:]:
    path = glob.glob(f"{sys.argv[1]}/*/{sid}.jsonl")[0]
    print("==", sid[:8])
    shown = 0
    for line in open(path):
        d = json.loads(line)
        if d.get("type") not in ("user", "system"):
            continue
        content = (d.get("message") or {}).get("content")
        head = ""
        if isinstance(content, str) and content.startswith("<command-name>"):
            head = content.split("</command-name>")[0][14:]
        print(d.get("type"), d.get("subtype", ""), sorted(d.keys()), head)
        shown += 1
        if shown == 4:
            break
```

`$P/codex.sh`. The launch flags match gx's: the same hook command, `--no-daemon` and
`--dangerously-bypass-hook-trust`. Without the last one Codex asks to review the hook.

```sh
#!/bin/sh
# Start a throwaway Codex with gx's own SessionStart hook command.
# codex.sh <probe-dir> <model>
P="$1"
HOOK='[ -n "$GX_CODEX_SESSION_FILE" ] && cat > "$GX_CODEX_SESSION_FILE.tmp" && mv "$GX_CODEX_SESSION_FILE.tmp" "$GX_CODEX_SESSION_FILE"'
ESC=$(printf '%s' "$HOOK" | sed 's/"/\\"/g')
exec env -i HOME="$HOME" PATH="$PATH" USER="$USER" SHELL=/bin/zsh LANG=en_US.UTF-8 TERM=xterm-256color \
  GX_CODEX_SESSION_FILE="$P/codex-session.json" \
  codex -m "$2" -c 'model_reasoning_effort="low"' -c check_for_update_on_startup=false \
  --no-daemon --dangerously-bypass-hook-trust \
  -c "hooks.SessionStart=[{hooks=[{type=\"command\",command=\"$ESC\"}]}]"
```

`$P/step.sh`:

```sh
#!/bin/sh
# Type one line into the probe Codex, wait, and log the time.
# step.sh <probe-dir> <wait-seconds> <text>
tmux -L probe08 send-keys -t x -l "$3"
sleep 1
tmux -L probe08 send-keys -t x Enter
python3 -I -c 'import json,sys,time; print(json.dumps({"t": round(time.time(),2), "typed": sys.argv[1]}))' "$3" | tee -a "$1/codex-typed.jsonl"
sleep "$2"
```

Codex runs:

```sh
tmux -L probe08 -f /dev/null new-session -d -s x -x 200 -y 50 -c "$P/codexwork" "sh $P/codex.sh $P gpt-6-luna"
python3 -I "$P/watch.py" "$P/codex-session.json" "$P/codex-hook.jsonl" 420 &
for s in "Reply with the single word ok" "/compact" "Reply with the single word two" "/new" \
  "Reply with the single word three" "/clear" "Reply with the single word four"; do
  sh "$P/step.sh" "$P" 15 "$s"
done
# then, with step.sh: /side Reply with the single word five | archive the side chat (Ctrl+C,
# Right, Enter) | a prompt | /fork | a prompt | /resume (pick an older one) | a prompt
# then Esc Esc, Enter (rewind one prompt), Enter (resend)
tmux -L probe08 kill-server
```

Local data, read-only, counts only:

```sh
python3 -I "$P/compaction_ids.py" "$HOME/.claude/projects" "$HOME/.codex"
```

`$P/compaction_ids.py`:

```python
"""Count compaction marks in local transcripts and check the id around them.

compaction_ids.py <claude-projects-dir> <codex-home>
Read-only; prints counts only.
"""
import collections
import glob
import json
import sys

claude, codex = sys.argv[1:3]

c = collections.Counter()
for path in glob.glob(f"{claude}/*/*.jsonl"):
    name = path.rsplit("/", 1)[1][:-6]
    boundaries, after = [], []
    for line in open(path, errors="replace"):
        try:
            d = json.loads(line)
        except ValueError:
            continue
        if d.get("subtype") == "compact_boundary":
            boundaries.append(((d.get("compactMetadata") or {}).get("trigger"), d.get("sessionId")))
            after.append(False)
        elif d.get("type") == "assistant" and d.get("sessionId") == name:
            after = [True] * len(after)
    c["transcripts"] += 1
    c["transcripts with a compaction"] += bool(boundaries)
    for (trigger, sid), went_on in zip(boundaries, after):
        c[f"compaction trigger={trigger} same id as file={sid == name} later reply in same file={went_on}"] += 1
print("claude")
for k, v in sorted(c.items()):
    print("  ", k, v)

x = collections.Counter()
for path in glob.glob(f"{codex}/sessions/*/*/*/*.jsonl") + glob.glob(f"{codex}/archived_sessions/*.jsonl"):
    ids, compacted, later = [], 0, False
    for line in open(path, errors="replace"):
        try:
            d = json.loads(line)
        except ValueError:
            continue
        p = d.get("payload") or {}
        if d.get("type") == "session_meta":
            ids.append(p.get("id") or p.get("session_id"))
        elif d.get("type") == "compacted":
            compacted += 1
        elif compacted and d.get("type") == "turn_context":
            later = True
    x["rollouts"] += 1
    if compacted:
        x["rollouts with a compaction"] += 1
        x["compactions"] += compacted
        x["compacted rollouts with a later turn in the same file"] += later
        x["compacted rollouts whose file name holds the first session_meta id"] += bool(ids) and ids[0] in path
print("codex")
for k, v in sorted(x.items()):
    print("  ", k, v)
```
