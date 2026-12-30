# Is the session status right at the end of a turn?

Research for map ticket `gx:small-task-stats/07`. Code read at commit `a56822931`.

**The live runs did not happen.** The permission check declined the step that linked the Claude
login, settings and `Library` folders into the probe's own `HOME`. It was not retried another way.
So nothing here was seen on a running harness in this research. Claim C15 of the map stays **not
verified**. Every live fact is in [Waiting for the Person](#waiting-for-the-person).

Words used below:

- **Code**: read from gx code, not run.
- **Earlier run**: an older research file in this repo saw it, on an older harness version. It does
  not settle the fact for today (Claude Code 2.1.358, codex-cli 0.177.4 are installed).
- **Waiting**: needs the live run.

## Summary

- The rule "Promptable, exited or gone" is **not safe enough as the measuring rule**. The code shows
  ways it can read "turn over" early, and ways it can stay "not over" for a long time.
- The clearest one: Claude reports idle **before** it writes the last lines of the turn. gx says so
  itself and already waits for them (`transcript/turn_end.go:5-9`,
  `server/sessions/prompt/turnsettle.go:12-14`).
- A run is measured once and the values are kept. So an early read is a permanent error: the closing
  message's cost, time and question cards are lost.
- Fix: read the turn's end **from the transcript**. Use the status only to decide when to look.

## Status and cases

How the status is made (code):

- Claude: the pid status file, read every 100 ms (`harness/claudepid.go:37`). Claude's own OSC 7501
  report wins over it, except with an open picker, or a `shell` state (`claudepid.go:585-614`). A
  held `AskUserQuestion` hook wins over both (`claudepid.go:587`).
- Codex: OSC 7501 reports, with the terminal title as the fallback (`harness/codexwatch.go:54-89`).
- Promptable is `idle`, or `working` with `Background` (`server/wire/sessiontypes.go:226-230`).
- `server/sessions/sessionwatch.go:161-276` saves it to the session's `meta.json`.

"On disk" means: were the last message and its tokens written when the status changed?

| Case | Claude: expected status | Codex: expected status | When it changed, and on disk |
| --- | --- | --- | --- |
| 1. Normal end after `progress finish` | `idle`, Promptable (code) | `idle`, Promptable (code) | Claude: idle can come first, lines later (code comment). Size of the gap: waiting. Codex: waiting |
| 2. Turn ends, background command runs | `working` + background, Promptable, from pid `shell` (code) | Promptable **only if** the title is exactly `Ready`, else `working` (code). Never checked on a real Codex | Waiting |
| 3a. Printed question card | The turn ends, so `idle`, Promptable (code) | Same (code) | Same as case 1 |
| 3b. Native dialog | `blocked` / question, not Promptable (code; earlier run on 2.1.332) | `blocked` / question (code; earlier run on 0.171.0) | Turn is not over. Right answer |
| 4a. Long tool call | `working` (code) | `working` (code) | Too early: waiting |
| 4b. Foreground subagent | `working` (code) | `working`, or Promptable if the title turns `Ready` (code allows it) | Waiting |
| 4c. Background subagent, turn ended | `idle` or `shell`: gx reads both as Promptable (code). Which one: waiting | Waiting | Waiting |

Earlier runs: `docs/research/question-detection-diagnosis.md` (dialog states). The missing real
Codex background flag is in `docs/specs/codex-support-fixtures/README.md`, "Gaps": in that
recording the title during the background command was not `Ready`.

One related fact, from a recorded rollout and not from this probe: in codex-cli 0.166.0 the file
order is assistant message, `token_count`, `task_complete`
(`docs/specs/codex-support-fixtures/rollouts/plain-turn.jsonl`). It says nothing about when the
status changes.

## Too early, or never

All from code. Whether each happens in practice is waiting, except where noted.

Can read "turn over" too early:

1. **Claude: idle before the flush.** The turn's last lines and `turn_duration` come after idle.
2. **The agent will wake again.** A background command or subagent leaves the chat Promptable. Its
   later wake is a new turn. This is by design, but work after the reporting turn is outside the run.
3. **Codex title `Ready`.** `working` + title `Ready` is Promptable (`codexwatch.go:73`). gx cannot
   tell "turn ended, command runs" from "turn still runs, waiting on that command". If Codex shows
   `Ready` in the second state, this fires in the middle of a turn.
4. **Claude OSC `done` beats a busy pid file** (`claudepid.go:597-604`). If Claude reports `done`
   and then goes on (for example after a Stop hook), the status is idle for that moment.
5. **Old status after a server restart.** `meta.json` keeps the last status until the new watch gets
   its first message (`server/sessions/sessionresume.go:318-340`). A measuring pass that runs in
   that gap can read an old `idle`.

Can stay "not over" for a long time, or for good:

1. **Rate limited** is not Promptable and not exited.
2. **Codex turn error** shows as `blocked` (`codexwatch.go:85-103`), though the turn is over. It
   stays until the next prompt or the exit.
3. **A dialog opened after the turn**: Claude picker (`dialog open`), Codex rate-limit model dialog
   (`codexwatch.go:57`), permission prompt.
4. **Codex background command with another title**: `working` for as long as it runs. A dev server
   can run for hours.
5. **The chat is busy at every pass.** The pass runs every 30 s. A queued Next prompt or a quick
   reply can hide the idle time. This only delays.

## What it means for measuring

If the pass measures while the last lines are missing:

- **Cost.** It is not stored, but the run's end is, and cost is summed up to that end. The closing
  response then falls outside the window for good.
- **Agent time.** The last busy span is lost. It is often the closing message.
- **Question count.** A card in the closing message is lost. This matters most for `stop` runs.

For Claude the window is probably small: the pass runs every 30 s, and gx waits at most 2 s for the
flush. So it is likely rare (not measured), but nothing corrects it later.

A background subagent that still runs at `finish`: its later lines are after the run's end, so they
count in neither time nor cost. That follows the spec's end rule.

## Recommendation

A choice for the map owner, not yet a decision.

**Define "turn over" by the transcript, not by the status.** After the report's line, look for:

1. the turn's end line: Claude `system` / `turn_duration`, Codex `task_complete` or `turn_aborted`.
   Found: measure now, whatever the status says. This removes "too early" and most of "never";
2. else a later Person message or a new Codex `task_started`: the turn ended before it;
3. else, the session exited or gone: measure what is on disk;
4. else, Promptable and the transcript unchanged since the last pass: measure. This covers a turn
   cut with Esc, which may write no end line. It is the only case that waits.

- No fixed delay is needed. A pass that finds no end line tries again 30 s later.
- The end time and the measured values then come from the same lines.
- Cost of this fix: one new function, "turn end after time T", for each harness. The existing
  `TurnMark.TurnEnded` (`server/sessions/chat/turnmark.go:19`) looks only at the end of the file, and
  the Codex one ignores `turn_aborted` (`codexsession/turnend.go`).
- A delay of a few seconds on top of the status rule would be a workaround: it fixes only the flush
  gap.

The live run can still change this: rule 1 rests on both harnesses writing an end line on every
normal turn, also with a background task left.

## Waiting for the Person

Question each fact answers: the ticket's cases 1 to 4.

- When the status changes, for every case and both harnesses.
- Whether the last message, its tokens and the end line are on disk at that moment, and how late.
- Claude with a background subagent: `idle` or `shell`? Does `turn_duration` appear while a task is
  left?
- Codex with a background command: is the title `Ready`? Does the status read Promptable inside a
  turn that waits on a command or subagent?
- Which lines an Esc interrupt writes.

One script does all cases. It needs the one link step below, which the Agent was not allowed to
run. It gives the throwaway server its own `HOME` and lets Claude and Codex use the Person's login.
The throwaway Claude and Codex write their transcripts to the real `~/.claude` and `~/.codex`, and
may add a trust entry for the probe repo. Answering "skip" is fine: the facts then stay unverified.

Setup values: probe root `/private/tmp/gx-probe-07`, server `127.0.0.1:17911`, build commit
`a56822931`, build worktree `/private/tmp/gx-probe-07/build`, models = gx's light tier. The run takes
about 20 to 40 minutes and uses a little of the usage limit. See [Probe commands](#probe-commands)
for the files and commands. Paste back all the output. It holds types, times and token counts, no
message text. Check it for secrets before pasting.

## Probe commands

What ran in this research, in other folders: the `go build`, the probe repo setup (with a README in
its first commit), and a first start of the server with `gxp.py` in an older form (real `HOME`). That server started no session and was stopped. It
read the real `config.json`, because gx reads `$HOME/.config/gx` and ignores `XDG_CONFIG_HOME`
(`config/dirs.go:102-113`). Its web port failed to bind, since the real server held it.

**Never run:** the link step (declined), the server with the probe `HOME`, `run.py` (only its syntax
was checked) and the `worktree add` line. Treat them as a guess until they work.

Setup:

```sh
R=/private/tmp/gx-probe-07
mkdir -p $R/bin $R/probe $R/repo $R/home/.config/gx $R/xdg/data/gx/tickets/probe
git -C "$HOME/dev/gx/small-task-stats-design" worktree add --detach $R/build a56822931
go build -C $R/build -o $R/bin/gx .
git -C $R/repo init -q -b main
git -C $R/repo -c user.name=probe -c user.email=probe@example.com commit -q --allow-empty -m init
# The link step. It was declined for the Agent: read it before you run it.
ln -s "$HOME/.claude" "$HOME/.claude.json" "$HOME/Library" $R/home/
```

Save as `$R/home/.config/gx/config.json`:

```json
{
  "agents": {
    "banners": { "enabled": false },
    "sounds": { "enabled": false },
    "claude": { "model": "haiku", "effort": "low" },
    "codex": { "model": "gpt-6-luna", "effort": "low" }
  },
  "mental-health": { "enabled": false },
  "recovery": { "enabled": false },
  "server": { "web": { "listen": "127.0.0.1:17911" } }
}
```

Save as `$R/xdg/data/gx/tickets/probe/project.json`:

```json
{"name":"probe","repo":"/private/tmp/gx-probe-07/repo"}
```

Save as `$R/probe/gxp.py`:

```python
"""Run the probe's gx with an isolated config, state, data and ticket folder.

HOME is <probe root>/home, so gx reads the probe's own config. Usage: python3 -I gxp.py <gx args>
"""
import os
import sys

R = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DROP = ("GX_", "XDG_", "CLAUDE", "HERDR_", "CODEX_", "AI_AGENT")
env = {k: v for k, v in os.environ.items() if not k.startswith(DROP)}
REAL = os.environ["HOME"]
env.update(
    # gx reads $HOME/.config/gx, not XDG_CONFIG_HOME, so HOME is a probe folder.
    # Its links (made by setup, see the findings) keep claude's login.
    HOME=f"{R}/home",
    CODEX_HOME=f"{REAL}/.codex",
    DISABLE_AUTOUPDATER="1",
    XDG_CONFIG_HOME=f"{R}/xdg/config",
    XDG_STATE_HOME=f"{R}/xdg/state",
    XDG_DATA_HOME=f"{R}/xdg/data",
    XDG_CACHE_HOME=f"{R}/xdg/cache",
    PATH=f"{R}/bin:{env['PATH']}",
    GIT_CONFIG_GLOBAL=os.devnull,
    GX_NOTIFY="off",
    GX_NO_JUDGING="1",
    GX_LIMITS_READ_INTERVAL="-1s",
)
os.execve(f"{R}/bin/gx", ["gx", *sys.argv[1:]], env)
```

Save as `$R/probe/run.py`:

```python
"""Record gx session status against transcript lines, per case and harness.

Prints types, times and token counts only, never message text.
Usage: python3 -I run.py [case ...]   (no case: all)
"""
import glob
import json
import os
import subprocess
import sys
import time

R = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REAL = os.environ["HOME"]
GXP = ["python3", "-I", f"{R}/probe/gxp.py"]
SESSIONS = f"{R}/xdg/data/gx/sessions"

ASK = "one question, header Color, question Which color?, options Red and Blue"
CASES = {
    "finish": "Run `gx agent progress start Build`, then `gx agent progress finish`, "
    "then write five sentences about the sea.",
    "background": "Start `sleep 45` as a background command. Do not wait for it. "
    "End your turn at once with one sentence.",
    "card": "Reply with exactly this line and nothing else: ❓ **Q1** Tabs or spaces?",
    "dialog": {
        "claude": f"Call the AskUserQuestion tool now with {ASK}.",
        "codex": f"Call the request_user_input tool now with {ASK}.",
    },
    "longtool": "Run `sleep 60` in the foreground and wait for it. Then say done.",
    "subagent": "Start one subagent that runs `sleep 45` and reports. Wait for it. Then say done.",
    "subagent-bg": "Start one subagent in the background that runs `sleep 45` and reports. "
    "Do not wait for it. End your turn at once with one sentence.",
    "interrupt": "Run `sleep 60` in the foreground and wait for it. Then say done.",
}


def gx(*args):
    return subprocess.run(GXP + list(args), capture_output=True, text=True, timeout=60)


def files(harness, conv):
    if not conv:
        return []
    if harness == "claude":
        base = f"{REAL}/.claude/projects/*/{conv}"
        return glob.glob(base + ".jsonl") + glob.glob(base + "/subagents/*.jsonl")
    day = f"{REAL}/.codex/sessions/*/*/*/rollout-*"
    found = glob.glob(day + conv + ".jsonl")
    # A Codex subagent has its own rollout, which names its parent in line 1.
    for path in glob.glob(day + ".jsonl"):
        if path not in found and os.path.getmtime(path) > START:
            with open(path, errors="replace") as f:
                if conv in f.readline():
                    found.append(path)
    return found


def describe(line):
    """The shape of one transcript line, without its text."""
    try:
        row = json.loads(line)
    except ValueError:
        return "unreadable"
    out = [row.get("type", "?")]
    p = row.get("payload")
    if isinstance(p, dict):
        out += [str(p[k]) for k in ("type", "role", "name", "reason", "phase") if p.get(k)]
        last = (p.get("info") or {}).get("last_token_usage") if isinstance(p.get("info"), dict) else None
        if last:
            out.append(f"out={last.get('output_tokens')}")
    else:
        if row.get("subtype"):
            out.append(row["subtype"])
        msg = row.get("message")
        if isinstance(msg, dict):
            content = msg.get("content")
            if isinstance(content, list):
                out += [b.get("type", "?") + (":" + b["name"] if b.get("name") else "") for b in content]
            elif isinstance(content, str):
                out.append("task-notification" if content.startswith("<task-notification>") else "text")
            if msg.get("stop_reason"):
                out.append("stop=" + msg["stop_reason"])
            if msg.get("usage"):
                out.append(f"out={msg['usage'].get('output_tokens')}")
    if row.get("timestamp"):
        out.append("ts=" + row["timestamp"][11:23])
    return " ".join(out)


def clock():
    return time.strftime("%H:%M:%S", time.gmtime()) + f".{int(time.time() * 1000) % 1000:03d}"


def record(harness, case):
    prompt = CASES[case]
    if isinstance(prompt, dict):
        prompt = prompt[harness]
    print(f"\n=== {harness} {case} (times are UTC)", flush=True)
    res = gx("agents", "create", "--project", "probe", "--dir", f"{R}/repo", "--harness", harness,
             "--tier", "light", "--prompt", prompt, "--json")
    try:
        session = json.loads(res.stdout)["session"]["id"]
    except (ValueError, KeyError, TypeError):
        print("create failed:", res.stdout, res.stderr)
        return
    meta_path = f"{SESSIONS}/{session}/meta.json"
    offsets, last_status, conv = {}, None, ""
    start = quiet_since = scanned = time.time()
    paths, interrupted = [], False
    while time.time() - start < 240 and time.time() - quiet_since < 90:
        try:
            with open(meta_path) as f:
                meta = json.load(f)
        except (OSError, ValueError):
            meta = {}
        st = meta.get("status") or {}
        status = (st.get("state"), st.get("kind", ""), bool(st.get("background")), meta.get("exit", ""))
        if meta.get("conversation_id", "") != conv or time.time() - scanned > 0.5:
            conv, scanned = meta.get("conversation_id", ""), time.time()
            paths = files(harness, conv)
        # Status first, then the files: a line printed above a status line was on disk before it.
        for path in paths:
            with open(path, "rb") as f:
                f.seek(offsets.get(path, 0))
                data = f.read()
            done = data[: data.rfind(b"\n") + 1]
            offsets[path] = offsets.get(path, 0) + len(done)
            for line in done.splitlines():
                name = "sub " if ("subagents" in path or (conv and conv not in path)) else "main"
                print(f"{clock()} line {name} {describe(line)}")
                quiet_since = time.time()
        if status != last_status:
            print(f"{clock()} STATUS state={status[0]} kind={status[1]} background={status[2]} exit={status[3]}")
            last_status, quiet_since = status, time.time()
        if status[0] in ("working", "starting") and not status[2]:
            quiet_since = time.time()
        if case == "interrupt" and not interrupted and status[0] == "working" and time.time() - start > 25:
            print(f"{clock()} interrupt sent")
            gx("agents", "interrupt", session)
            interrupted = True
        time.sleep(0.02)
    gx("agents", "stop", session)


missing = [p for p in (".claude", ".claude.json", "Library") if not os.path.exists(f"{R}/home/{p}")]
if missing:
    sys.exit(f"run the link step first, missing in {R}/home: {missing}")
START = time.time()
with open(f"{R}/server.out", "w") as out:
    server = subprocess.Popen(GXP + ["server"], stdout=out, stderr=out)
try:
    for _ in range(150):
        if gx("server", "status").stdout.startswith("running"):
            break
        time.sleep(0.2)
    else:
        sys.exit(f"the probe server did not start, see {R}/server.out")
    for h in ("claude", "codex"):
        for c in sys.argv[1:] or CASES:
            record(h, c)
finally:
    server.terminate()
    server.wait(timeout=30)
```

Run (it starts the server, runs every case on both harnesses, then stops that server):

```sh
python3 -I /private/tmp/gx-probe-07/probe/run.py
```

Clean up:

```sh
git -C "$HOME/dev/gx/small-task-stats-design" worktree remove --force /private/tmp/gx-probe-07/build
rm /private/tmp/gx-probe-07/home/.claude /private/tmp/gx-probe-07/home/.claude.json /private/tmp/gx-probe-07/home/Library
rm -r /private/tmp/gx-probe-07
```
