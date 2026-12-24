# Does the harness wait for SessionStart hooks?

Research for map ticket `gx:small-task-lifecycle/09`. It settles claim C12 of
`docs/specs/small-task-lifecycle.md`. gx paths are relative to the repo root, at `f108af36e`.
Versions: Claude Code 2.1.358 (probed, model `haiku`), Codex CLI 0.177.4 (source read at tag
`rust-v0.177.4`, commit `50c90d2e`; not probed). Probes and docs: 2026-12-24.

Words used for each claim: **confirmed** (seen in a probe, or stated by the owner's code or docs),
**inferred** (follows from them, not seen).

## Answers in short

- **Claude waits.** After `/clear`, on a launch with a first prompt and on `claude --resume`, the
  prompt reached the model only after the hook ended. Claim C12 holds. Confirmed.
- **The wait ends at the hook's timeout.** Claude then kills the hook (`SIGTERM`) and sends the
  prompt. The default is **600 s**; a hook's `timeout` (seconds) changes it. Confirmed.
- **Codex waits too.** It runs a synchronous `SessionStart` hook inside the turn, before the model
  request, with the same 600 s default. Confirmed by source.
- **What is left:** a hook that times out. Claude goes on, and a removal that the server applies
  later could remove a list the new conversation has just declared. See
  [What gx should do](#what-gx-should-do).

## Claude: order of events

Every run used a `SessionStart` hook that sleeps, plus logging hooks on `UserPromptSubmit`,
`PreToolUse`, `PostToolUse` and `Stop`. Model reply times come from the transcript. Times are seconds
from the hook's start.

| Run | Hook start (Unix) | Prompt typed or given | Hook end | `UserPromptSubmit` | First model reply | Tool run |
| --- | --- | --- | --- | --- | --- | --- |
| Launch with a first prompt | 1798146720.02 | argv | 10.07 | 10.13 | 10.92 | 10.95 |
| `/clear`, prompt typed at once | 1798146751.62 | 1.45 | 10.01 | 10.06 | 10.64 | 10.92 |
| `--resume <id> "<prompt>"` | 1798146779.19 | argv | 10.07 | 10.14 | 10.77 | 10.81 |
| `--resume <id>`, prompt typed | 1798146814.08 | 3.27 | 10.03 | 10.12 | 11.07 | no tool |
| `/clear`, then a custom slash command | 1798146911.62 | 1.47 | 15.00 | 15.08 | 15.47 | no tool |
| `/clear`, prompt, `Esc`, `Enter` | 1798146938.64 | 1.48, again 5.09 | 15.08 | 15.13 | 15.54 | no tool |
| Plan accept, "Yes, clear context" | 1798147017.21 | automatic | 10.07 | none fired | 10.72 | 10.77 |

- While it waits, the screen shows `running SessionStart hook`. Confirmed.
- `Esc` puts the prompt back in the input box. The hook keeps running, and sending again still waits.
  Confirmed.
- The plan path sends no `UserPromptSubmit`, but the model and its tool still waited. Confirmed.
- The [hooks docs](https://code.claude.com/docs/en/hooks#sessionstart) say the same for a start and
  for `/clear`: "Claude Code sends your prompt once the synchronous SessionStart hooks finish". They
  do not name `--resume`; the probe covers it.
- The docs add one exception: a plugin that finishes loading after the session starts. gx passes its
  hooks with `--settings`, so this does not apply. Inferred.
- `async: true` hooks do not block (hooks docs). The gx hook must stay synchronous.

## Claude: hook timeout

| Setting | Hook sleeps | Result |
| --- | --- | --- |
| `timeout: 3`, launch with a prompt | 10 s | hook got `SIGTERM` at 3.01 s, prompt sent at 3.05 s |
| `timeout: 3`, `/clear` then a prompt | 10 s | hook got `SIGTERM` at 3.02 s, prompt sent at 3.06 s |
| no `timeout` | 660 s | hook got `SIGTERM` at **600.00 s**, prompt sent at 600.07 s |

- Docs ([timeouts](https://code.claude.com/docs/en/hooks#timeouts)): command hooks default to 600 s;
  a timed-out hook is cancelled and its output discarded. `SessionStart` has no own default.
- `Esc` does not shorten the wait. So a hung hook with no `timeout` blocks a chat for 10 minutes.
  Inferred from the `Esc` run and the 600 s run.

## Codex (read, not probed)

Paths are under `codex-rs/` at `rust-v0.177.4`.

- The turn calls `run_pending_session_start_hooks` and awaits it before the sampling loop
  (`core/src/session/turn.rs:390`, `core/src/hook_runtime.rs:143-214`). So the hook ends before the
  turn's model request and tool runs.
- Synchronous handlers are all awaited. Only `async` handlers are set aside
  (`hooks/src/engine/dispatcher.rs:170-211`).
- One step runs **before** the hook: pre-turn auto compaction (`turn.rs:273-285`). A thread made by
  `/new` or `/clear` is empty, so it does not compact there. Inferred.
- Timeout: default 600 s (`hooks/src/engine/discovery.rs:1042`). On timeout the run is marked failed
  and its process group is killed (`hooks/src/engine/command_runner.rs:337-403`,
  `hooks/src/events/session_start.rs:235-242`). The turn goes on, and the source is used up
  (`hook_runtime.rs:207`): the event is not sent again.
- An interrupted turn can drop the hook before the source is used up, and then it runs again on the
  next turn (`hook_runtime.rs:196-207`, `core/src/tasks/mod.rs:1291-1296`). So gx can get the same
  event twice. Inferred.

## What gx should do

The spec's order holds in the normal case, with both harnesses. Do not add a delay or a poll. Close
the timeout gap with two changes.

1. **Make the removal safe in any order (the real fix).** The list stores the id of the conversation
   that declared it. `gx agent progress start` sends it: `CLAUDE_CODE_SESSION_ID` or
   `CODEX_THREAD_ID`. A `clear` (or Codex `startup`) event removes the list only when the stored id
   **differs** from the event's `session_id`.
   - A late or repeated event then never removes the new conversation's list.
   - Claude updates the variable on `/clear`, and it equals the hook's `session_id`. Confirmed by
     probe and by the [env vars docs](https://code.claude.com/docs/en/env-vars).
   - Codex sets `CODEX_THREAD_ID` for shell tools (`protocol/src/shell_environment.rs:174`). That it
     equals the hook's `session_id` in a root thread is inferred
     (`core/src/session/session.rs:729-731`). Check it in the implementation.
   - Set the id on `start` only. A `step` in the new conversation on a not-yet-removed old list must
     not make that list look new.
   - With no id stored, apply the removal, as the spec says now.
2. **Keep the wait short.** Give the `SessionStart` hook a small `timeout` (about 10 s) and give
   `gx agent session-start` a shorter request deadline (about 5 s). A stuck server then delays a
   prompt by seconds, not 10 minutes. This alone is not enough: the server can still apply a request
   after the client gave up.

The cost of change 2: with a server that is down or slow, the removal is lost and the old list stays.
The Person can remove it from the page, and `gx-small-task` replaces it with `--replace`.

The spec sentence "so a removal lands before the new conversation can report a step" should say that
this holds while the hook finishes within its timeout, and that change 1 covers the rest.

## Not confirmed

- Codex: nothing was probed.
- Claude: a slow `SessionEnd` hook before `/clear`, and a message queued during a running turn, were
  not probed.
- Claude: interactive `/resume` and `/branch` were not timed. gx keeps the list there.

## Sources

- [Claude hooks](https://code.claude.com/docs/en/hooks),
  [env vars](https://code.claude.com/docs/en/env-vars).
- [openai/codex at `rust-v0.177.4`](https://github.com/openai/codex/tree/rust-v0.177.4/codex-rs).
- `docs/specs/small-task-lifecycle.md` and `harness/codex.go` at `f108af36e`.
- The probe setup builds on `research/telling-clear-apart-08`.

## Probe commands

No probe was denied. All runs used a private tmux server, an empty folder, the model `haiku` (the
plan run used Claude's own plan-mode model, `claude-sonnet-5-6`) and `--setting-sources
project,local`, so the user settings and their hooks were not loaded. The folder trust dialog was
accepted by hand for the empty folder.

```sh
P=/path/to/an/empty/probe/folder
mkdir -p "$P/work/.claude/commands"
```

`$P/work/.claude/commands/probe-slash.md`:

```markdown
Reply with the single word slash.
```

`$P/log.py`:

```python
"""Hook logger with an optional sleep.

log.py <out.jsonl> [sleep-seconds]
"""
import json
import os
import signal
import sys
import time

out = sys.argv[1]
nap = float(sys.argv[2]) if len(sys.argv) > 2 else 0
d = json.load(sys.stdin)


def emit(phase):
    keep = {k: d[k] for k in ("hook_event_name", "source", "reason", "session_id") if k in d}
    keep["phase"] = phase
    keep["t"] = round(time.time(), 2)
    keep["pid"] = os.getpid()
    if d.get("prompt"):
        keep["prompt"] = d["prompt"][:60]
    if d.get("tool_name"):
        keep["tool"] = d["tool_name"]
    resp = d.get("tool_response")
    if isinstance(resp, dict) and "stdout" in resp:
        keep["stdout"] = resp["stdout"][:80]
    with open(out, "a") as f:
        f.write(json.dumps(keep) + "\n")


def killed(signum, frame):
    emit("killed-" + signal.Signals(signum).name)
    sys.exit(1)


signal.signal(signal.SIGTERM, killed)
signal.signal(signal.SIGINT, killed)
signal.signal(signal.SIGHUP, killed)
emit("start")
if nap:
    time.sleep(nap)
    emit("end")
```

`$P/mksettings.py`:

```python
"""Write a probe settings file.

mksettings.py <probe-dir> <name> <sleep> [hook-timeout] [plan]

Writes <probe-dir>/<name>.json; its hooks log to <probe-dir>/<name>.jsonl.
"""
import json
import sys

p, name, nap = sys.argv[1], sys.argv[2], sys.argv[3]
timeout = sys.argv[4] if len(sys.argv) > 4 else "-"
plan = len(sys.argv) > 5


def group(sleep=None, limit=None):
    cmd = f"python3 -I {p}/log.py {p}/{name}.jsonl"
    if sleep:
        cmd += f" {sleep}"
    hook = {"type": "command", "command": cmd}
    if limit:
        hook["timeout"] = int(limit)
    return [{"hooks": [hook]}]


settings = {
    "permissions": {"allow": ["Bash(printenv CLAUDE_CODE_SESSION_ID)"]},
    "hooks": {
        "SessionStart": group(nap, None if timeout == "-" else timeout),
        "UserPromptSubmit": group(),
        "PreToolUse": group(),
        "PostToolUse": group(),
        "Stop": group(),
    },
}
if plan:
    settings["showClearContextOnPlanAccept"] = True
with open(f"{p}/{name}.json", "w") as f:
    json.dump(settings, f, indent=2)
```

`$P/run.sh`:

```sh
#!/bin/sh
# Helpers for the probe Claude in a private tmux server.
# run.sh <probe-dir> start <name> [claude args...]   start session <name> using <name>.json
# run.sh <probe-dir> type <name> <text>              type a line, press Enter, log the time
P="$1"
CMD="$2"
NAME="$3"
shift 3
now() {
  python3 -I -c 'import json,sys,time; print(json.dumps({"t": round(time.time(),2), "typed": sys.argv[1]}))' "$1" >>"$P/$NAME.typed.jsonl"
}
case "$CMD" in
start)
  now "launch $*"
  tmux -L probe09 -f /dev/null new-session -d -s "$NAME" -x 200 -y 50 -c "$P/work" \
    env -i HOME="$HOME" PATH="$PATH" USER="$USER" SHELL=/bin/zsh LANG=en_US.UTF-8 TERM=xterm-256color DISABLE_AUTOUPDATER=1 \
    claude --model haiku --setting-sources project,local --settings "$P/$NAME.json" "$@"
  ;;
type)
  tmux -L probe09 send-keys -t "$NAME" -l "$1"
  sleep 0.3
  now "$1"
  tmux -L probe09 send-keys -t "$NAME" Enter
  ;;
esac
```

`$P/timeline.py`:

```python
"""Merge a run's hook log, typed lines and transcript times into one timeline.

timeline.py <probe-dir> <name>
"""
import datetime
import glob
import json
import os
import sys

p, name = sys.argv[1], sys.argv[2]
rows = []
sids = []


def read(path):
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return [json.loads(x) for x in f]


for d in read(f"{p}/{name}.jsonl"):
    sid = d.get("session_id", "")
    if sid not in sids:
        sids.append(sid)
    extra = d.get("source") or d.get("prompt") or d.get("stdout") or d.get("tool") or ""
    rows.append((d["t"], f"hook {d.get('hook_event_name')} {d['phase']} {sid[:8]} {extra}"))
for d in read(f"{p}/{name}.typed.jsonl"):
    rows.append((d["t"], f"typed {d['typed']}"))
home = os.path.expanduser("~/.claude/projects")
for sid in sids:
    for path in glob.glob(f"{home}/*/{sid}.jsonl"):
        for line in open(path):
            d = json.loads(line)
            if d.get("type") != "assistant" or not d.get("timestamp"):
                continue
            t = datetime.datetime.fromisoformat(d["timestamp"].replace("Z", "+00:00")).timestamp()
            kinds = ",".join(c.get("type", "") for c in d["message"].get("content", []))
            rows.append((round(t, 2), f"transcript assistant {sid[:8]} {d['message'].get('model')} {kinds}"))
if rows:
    first = min(r[0] for r in rows)
    for t, text in sorted(rows):
        print(f"{t:.2f} +{t - first:7.2f}  {text}")
```

Runs. `ASK` asks for a tool run, so the order of the tool is visible. Wait for each reply before the
next step. After each run, print it with `python3 -I $P/timeline.py $P <name>` and end it with
`tmux -L probe09 kill-session -t <name>`.

```sh
ASK="Run the command: printenv CLAUDE_CODE_SESSION_ID . Then reply done."

# launch with a first prompt, then /clear and a prompt typed at once
python3 -I $P/mksettings.py $P a-launch 10
sh $P/run.sh $P start a-launch "$ASK"            # accept the folder trust dialog
sh $P/run.sh $P type a-launch /clear; sleep 1; sh $P/run.sh $P type a-launch "$ASK"

# resume with a prompt, and resume with a typed prompt
python3 -I $P/mksettings.py $P c-resume 10
sh $P/run.sh $P start c-resume --resume <id-after-clear> "$ASK"
python3 -I $P/mksettings.py $P d-resume 10
sh $P/run.sh $P start d-resume --resume <id-after-clear>
sleep 3; sh $P/run.sh $P type d-resume "Reply with the single word typed-resume."

# default timeout (run next to the others; takes 10 minutes)
python3 -I $P/mksettings.py $P f-default 660
sh $P/run.sh $P start f-default "Reply with the single word ok."

# timeout: 3
python3 -I $P/mksettings.py $P e-timeout 10 3
sh $P/run.sh $P start e-timeout "Reply with the single word ok."
sleep 20; sh $P/run.sh $P type e-timeout /clear; sleep 1
sh $P/run.sh $P type e-timeout "Reply with the single word two."

# slash command, then Esc while the hook runs
python3 -I $P/mksettings.py $P g-esc 15
sh $P/run.sh $P start g-esc "Reply with the single word ok."
sleep 25; sh $P/run.sh $P type g-esc /clear; sleep 1; sh $P/run.sh $P type g-esc /probe-slash
sleep 25; sh $P/run.sh $P type g-esc /clear; sleep 1
sh $P/run.sh $P type g-esc "Reply with the single word escaped."
sleep 2; tmux -L probe09 send-keys -t g-esc Escape; sleep 1; sh $P/run.sh $P type g-esc ""

# plan accept with cleared context
python3 -I $P/mksettings.py $P h-plan 10 - plan
sh $P/run.sh $P start h-plan --permission-mode plan
sleep 14; sh $P/run.sh $P type h-plan "Write a one line plan to print hello, then call ExitPlanMode right away. Do not read any files."
sleep 25; sh $P/run.sh $P type h-plan ""          # Enter on "Yes, clear context"

tmux -L probe09 kill-server
```

Sources read for the answers:

```sh
curl -sSfL https://code.claude.com/docs/en/hooks.md -o "$P/hooks.md"
curl -sSfL https://code.claude.com/docs/en/env-vars.md -o "$P/env-vars.md"
git clone --depth 1 --branch rust-v0.177.4 https://github.com/openai/codex "$P/codex"
```
