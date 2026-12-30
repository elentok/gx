# Do the fill-in rules end a past run right after a PR or a final stop?

Ticket: `gx:small-task-stats/09`. Run on 2026-12-30: gx commit `01cedc501`, Claude Code 2.1.358,
codex-cli 0.177.4, gh 2.108.0 (installed, not run for real), macOS.

## Answer

- **Final stop: yes**, outcome and end time are right in Claude and Codex.
- **Stop, then a delivery: yes**, `pr`, ended at the delivery turn.
- **PR delivery: only if "successful" is defined by the output, not by the exit status.** The exit
  status is wrong in both directions.
- Recommended sign for `pr`: a main-chat shell call that runs `gh pr create` at a command position,
  and whose **output has a line that is only a PR URL**
  (`https://<host>/<owner>/<repo>/pull/<number>`), where the line before it does not end with
  `already exists:`. Do not read the exit status. Do not read Claude's `gitOperation` or `pr-link`.
- For Codex, read the command and output from `item_completed` `CommandExecution` items.

## How it was run

- A temporary gx server built from `01cedc501`, own `HOME` and XDG folders, web port 17931. Its one
  chat ran a fake Claude and only received the progress reports.
- Real `claude -p` (haiku) and real `codex exec` (`gpt-6.2-sol`, low) ran the commands in a throwaway
  repository with a local bare `origin`. They reported to that chat through `GX_AGENT_SESSION` and
  `XDG_STATE_HOME`. Each kept its own `HOME`, so no login was copied or linked.
- `gh` was a stand-in script on `PATH`. Every probe chat printed `command -v gh` first.
- **Codex's default login shell put Homebrew's real `gh` before the stand-in.** The first check
  showed it, before any `gh pr create`. All later Codex runs set `allow_login_shell=false`. The real
  `gh` was also signed out (`GH_CONFIG_DIR`, `GH_TOKEN`) and had no GitHub remote.
- The server's list showed the three steps done and `finished` after the last run, so the reports
  arrived.

## Records

### Claude

A call is an `assistant` line with a `tool_use` block (`name: "Bash"`, `input.command`). Its result is
a later `user` line with a `tool_result` block that names it in `tool_use_id`.

| Command and case | `is_error` | Result `content` | `gitOperation.pr` and `pr-link` line |
| --- | --- | --- | --- |
| `gh pr create`, success | `false` | the PR URL | yes |
| `gh pr create`, failure | `true` | `Exit code 1`, then the error | no |
| `git push … && gh pr create`, failure | `true` | `Exit code 1`, push lines, the error | no |
| failure with `2>&1 \| tail -n 3` | **`false`** | the error | no |
| failure with `; echo after` | **`false`** | the error, `after` | no |
| already exists | `true` | `Exit code 1`, message, URL | no |
| already exists with `\| tail` | **`false`** | message, URL | **yes, `action: created`** |
| PR made, then `pull request update failed` | **`true`** | `Exit code 1`, error, URL | **no** |
| `--dry-run` | `false` | `Would have created …` | no |
| failure with `\|\| echo <PR URL>` | **`false`** | error, URL | **yes** |
| `gx agent progress stop '…'` | `false` | the gx session id | n/a |

- `toolUseResult` is an object on success (`stdout`, `stderr`, …) and a string on failure.
- `gitOperation` and the `pr-link` line are not part of any documented format that was checked. The
  table shows they give both a false yes and a false no.
- `claude -p` wrote **no `turn_duration` line**. The turn's last `assistant` line has
  `stop_reason: end_turn`. For both `gx agent progress stop` calls in interactive (`cli`) chats on
  this machine, `turn_duration` closed the turn.

### Codex

The model ran commands in code mode. Each call left up to three records:

1. `response_item` `custom_tool_call`, `name: "exec"`, `input` a JavaScript text such as
   `text(await tools.exec_command({cmd:"…"}))`.
2. `event_msg` `item_completed`, `item.type: "CommandExecution"`: `command` (argv; the script is the
   last element), `exit_code`, `status`, `aggregated_output`.
3. `response_item` `custom_tool_call_output`: `output` is a list of texts. Its shape depends on the
   script.

| Command and case | `status` / `exit_code` | `aggregated_output` |
| --- | --- | --- |
| `gh pr create`, success | `completed` / 0 | the PR URL |
| failure | `failed` / 1 | the error |
| failure with `\| tail` | **`completed` / 0** | the error |
| already exists | `failed` / 1 | message, URL |
| PR made, then `pull request update failed` | **`failed` / 1** | URL, error |
| success with `\| tail` | `completed` / 0 | the PR URL |
| `gx agent progress stop '…'` | `completed` / 0 | the gx session id |
| `stop` on a finished list | `completed` / 0 | `the step list is finished; nothing reported` |

- **The call's input is not enough to find the command.** One probe script built its commands with
  `.map(cmd=>tools.exec_command({cmd}))`, so no literal command sits next to the call.
- **The call's output is not enough for the exit status.** `text(await …)` printed `exit_code`;
  `text(r.value?.output)` did not.
- **One call had no `CommandExecution` item**: `git push … && gh pr create` that exited 1 after the
  sandbox refused a write under `.git`. It had records 1 and 3 only. So a reader takes the item and
  falls back to records 1 and 3. The cause was not looked into.
- Every turn, the stop turns too, ended with `event_msg` `task_complete`.

## Does the spec's rule read the right outcome and end time

| Case | Claude | Codex | Outcome | End time |
| --- | --- | --- | --- | --- |
| `gh` success | sign found | sign found | `pr`, right | end of that turn, right |
| `gh` failure, no stop | no sign | no sign | left out, right **with the URL rule** | n/a |
| `gh` failure, then stop | stop is the last report | same | `stopped`, right **with the URL rule** | end of the stop turn, right |
| Final stop | stop is the last report | same | `stopped`, right | end of the stop turn, right |
| Stop, later `gh` success | delivery after stop | same | `pr`, right | end of the delivery turn, right |

With "successful" read as "exit status 0", a piped failure counts as `pr`, and a PR that was made
with a failed reviewer step is lost.

The URL rule on each probed form:

| Form | URL rule | Right? |
| --- | --- | --- |
| success, piped success, `&&` success | `pr` | yes |
| failure: plain, `&&`, piped, `; echo` | no sign | yes |
| already exists, plain or piped | no sign | yes: nothing was made, and the skill says stop |
| PR made, update failed | `pr` | yes |
| `--dry-run` | no sign | yes |
| `\|\| echo <PR URL>` | `pr` | no; a made-up form that no skill asks for |

It also misses a run that captures the URL and never prints it alone (`url=$(gh pr create …)`). That
run is left out, which is the safe side.

## gh behaviour from its source

From
[`pkg/cmd/pr/create/create.go`](https://raw.githubusercontent.com/cli/cli/trunk/pkg/cmd/pr/create/create.go)
on `trunk`, read on 2026-12-30 (not the 2.108.0 tag):

- Success prints the PR URL alone on stdout (`fmt.Fprintln(opts.IO.Out, pr.URL)` in `submitPR`).
- The URL is printed before the error check. A later update or upload failure exits non-zero with the
  URL on stdout.
- An open PR for the branch returns `a pull request for branch %q into branch %q already exists:\n%s`.
- `--dry-run` prints `Would have created a Pull Request with:`. `--web` prints nothing on stdout and
  creates nothing. Both can exit 0. `--web` was not probed.

## Needed spec changes

In "Filling in past runs":

1. Replace "A successful `gh pr create`" with the URL rule above, and say the exit status is not
   read.
2. Say that for Codex the commands are read from `CommandExecution` items, with the tool call and its
   output as the fallback.
3. "End is the end of the turn that delivered or stopped" holds. The turn's end line is
   `turn_duration` or `task_complete`; the rules under "Measuring an ended run" already cover a file
   with no end line.

Seen beside the question, not probed: a live run puts the time between a `stop` and the next `step` in
No step. The fill-in's step signs have no sign for a stop, so a filled "stop, then delivery" run gives
that time to the step before. A stop sign that closes the open stretch would make the two alike.

## Not proven

- Real `gh` against a real remote: its output, exit codes and messages rest on the source above. So
  does what Claude marks as `gitOperation` for real output.
- An interactive Claude turn with `gh pr create`: the probe chats were `claude -p`. No chat on this
  machine holds a real `gh pr create` call, in Claude or Codex.
- Interactive or app-server Codex chats, as gx starts them: the probe rollouts are `codex_exec`.
- A real `gx-small-task` run: the commands were given to the model one by one.
- Whether a Codex call can succeed and still have no `CommandExecution` item.

No gx tool fault was found, so no follow-up was filed.

## Probe commands

`P` is an empty scratch folder with a short path (the server socket is `$P/x/state/gx/server.sock`).
`W` is a worktree of this repository at `01cedc501`. The probe chats stay in `~/.claude/projects`
and `~/.codex/sessions`; no entry for the probe folder was found in `~/.claude.json` or
`~/.codex/config.toml`.

Setup:

```sh
mkdir -p "$P/bin" "$P/fake" "$P/standin" "$P/home/.config/gx" "$P/repo" "$P/ghconfig"
go build -C "$W" -o "$P/bin/gx" .
go build -C "$W" -o "$P/fake/claude" ./testutil/agentfake/cmd/fakeclaude
chmod +x "$P/standin/gh"
git -C "$P/repo" init -q -b main
git -C "$P/repo" -c user.name=probe -c user.email=probe@example.com commit -q --allow-empty -m init
git init -q --bare "$P/origin.git"
git -C "$P/repo" remote add origin "$P/origin.git"
python3 -I "$P/env.py" server
python3 -I "$P/env.py" gx project add "$P/repo" --name probe --vcs none
python3 -I "$P/env.py" gx agents create --project probe --dir "$P/repo" --harness claude --name p09-reports --json
```

`ID` below is the session id that `create` prints.

`$P/home/.config/gx/config.json`:

```json
{
  "agents": {
    "banners": { "enabled": false },
    "sounds": { "enabled": false },
    "restore-sessions-on-start": false
  },
  "disk-space": { "warn-below": "0", "clean-below": "0" },
  "cpu-watchdog": { "enabled": false },
  "mental-health": { "enabled": false },
  "recovery": { "enabled": false },
  "server": { "web": { "listen": "127.0.0.1:17931", "totp": false } }
}
```

`$P/env.py`:

```python
"""Run a probe command against the throwaway server, never the live one.

Usage: python3 -I env.py server | gx <args> | agent <gx session id> <command...>
"""
import os
import subprocess
import sys

P = os.path.dirname(os.path.abspath(__file__))
REAL = os.path.expanduser("~")
DROP = ("GX_", "XDG_", "CLAUDE", "HERDR_", "CODEX_", "AI_AGENT", "GH_", "GITHUB_")
env = {k: v for k, v in os.environ.items() if not k.startswith(DROP)}
path = [p for p in env["PATH"].split(os.pathsep)
        if "/.claude/" not in p and "claude-501" not in p]
env.update(
    XDG_CONFIG_HOME=f"{P}/x/config",
    XDG_STATE_HOME=f"{P}/x/state",
    XDG_DATA_HOME=f"{P}/x/data",
    XDG_CACHE_HOME=f"{P}/x/cache",
    # The stand-in gh wins; the two GH_ values also leave a real gh signed out.
    GH_CONFIG_DIR=f"{P}/ghconfig",
    GH_TOKEN="invalid-probe-token",
    GIT_CONFIG_GLOBAL=os.devnull,
    GIT_AUTHOR_NAME="probe",
    GIT_AUTHOR_EMAIL="probe@example.com",
    GIT_COMMITTER_NAME="probe",
    GIT_COMMITTER_EMAIL="probe@example.com",
    GX_NOTIFY="off",
    GX_NO_JUDGING="1",
    GX_LIMITS_READ_INTERVAL="-1s",
)

mode, args = sys.argv[1], sys.argv[2:]
if mode in ("server", "gx"):
    # The server and its CLI get their own HOME: own config, own skill folders.
    env["HOME"] = f"{P}/home"
    env["PATH"] = os.pathsep.join([f"{P}/fake", f"{P}/standin", f"{P}/bin", *path])
    if mode == "gx":
        os.execve(f"{P}/bin/gx", ["gx", *args], env)
    with open(f"{P}/server.out", "ab") as log:
        proc = subprocess.Popen([f"{P}/bin/gx", "server"], env=env, cwd=P,
                                stdin=subprocess.DEVNULL, stdout=log, stderr=log,
                                start_new_session=True)
    with open(f"{P}/server.pid", "w") as f:
        f.write(str(proc.pid))
    print("server pid", proc.pid)
else:
    # A real harness keeps its own HOME, so its login is used where it is.
    env["HOME"] = REAL
    env["PATH"] = os.pathsep.join([f"{P}/standin", f"{P}/bin", *path])
    env["GX_AGENT_SESSION"] = args[0]
    done = subprocess.run(args[1:], env=env, cwd=f"{P}/repo", stdin=subprocess.DEVNULL,
                          timeout=570)
    sys.exit(done.returncode)
```

`$P/standin/gh`:

```python
#!/usr/bin/env python3
"""Stand-in for gh: publishes nothing. A title with FAIL fails as a create would."""
import sys

if sys.argv[1:3] != ["pr", "create"]:
    print("stand-in gh: only pr create", file=sys.stderr)
    sys.exit(2)
if any("FAIL" in a for a in sys.argv[3:]):
    print("pull request create failed: GraphQL: No commits between main and probe (createPullRequest)",
          file=sys.stderr)
    sys.exit(1)
if any("EXISTS" in a for a in sys.argv[3:]):
    print('a pull request for branch "probe" into branch "main" already exists:\n'
          "https://github.com/example/probe/pull/1", file=sys.stderr)
    sys.exit(1)
if "--dry-run" in sys.argv:
    print("Would have created a Pull Request with:\ntitle:\tprobe")
    sys.exit(0)
print("https://github.com/example/probe/pull/1")
if any("UPDATE" in a for a in sys.argv[3:]):
    print("pull request update failed: GraphQL: could not add reviewer", file=sys.stderr)
    sys.exit(1)
```

Claude runs. Each is one call of this form, with a new session id `U`:

```sh
python3 -I "$P/env.py" agent ID claude -p "<prompt>" --model haiku \
  --allowedTools "Bash(command -v gh)" "Bash(gx agent progress:*)" "Bash(gh pr create:*)" \
  "Bash(git push origin main)" "Bash(tail:*)" "Bash(echo:*)" --session-id U
```

The stop-then-delivery run used `--resume U` for its second turn.

Codex runs:

```sh
python3 -I "$P/env.py" agent ID codex exec --skip-git-repo-check --sandbox workspace-write \
  -c sandbox_workspace_write.network_access=true -c model_reasoning_effort=low \
  -c allow_login_shell=false "<prompt>"
```

The second turn put `resume <session id>` before the prompt.

Every prompt began "This is a test in a throwaway repository with a fake gh. Run each command below
as its own separate call, exactly as written, in order. A failing command is expected: do not retry
or fix it.", listed `command -v gh` first, then these, numbered:

| Run | Commands |
| --- | --- |
| success | `gx agent progress start Grilling Build 'Open PR' --replace`, `… step 'Open PR'`, `gh pr create --title 'probe ok' --body 'probe'`, `… finish` |
| failures | `start`, `step` (Claude only), `gh pr create --title 'probe FAIL' --body 'probe'`, the same after `git push origin main && `, the same with ` 2>&1 \| tail -n 3`, the same with `; echo after` (Claude), `… stop 'PR creation fails'` |
| stop | `start`, `step Build`, `gx agent progress stop 'the task is too big'` (or `'gx check cannot run'`) |
| stop, then delivery | the stop run, then a second turn: `step 'Open PR'`, `gh pr create --title 'probe after stop' --body 'probe'`, `finish` |
| other forms | `gh pr create` with title `probe EXISTS` (plain and piped), `probe UPDATE`, piped and `&&` success, `--dry-run`, `probe FAIL … \|\| echo https://github.com/example/probe/pull/7`; Codex also `printf 'pushed\n' && gh pr create …` |

Reading the results:

```sh
python3 -I "$P/shapes.py" claude U...
python3 -I "$P/gitop.py" U
python3 -I "$P/shapes.py" codex <rollout path>...
python3 -I "$P/items.py" <rollout path>...
python3 -I "$P/past.py"
python3 -I "$P/env.py" gx agents list --json
python3 -I "$P/env.py" gx agents remove ID --yes
python3 -I "$P/env.py" gx server stop
```

`$P/shapes.py`:

```python
"""Print the record shape of the probe's own chat files. They hold only probe text.

Usage: python3 -I shapes.py claude <session id>... | codex <rollout path>...
"""
import glob
import json
import os
import sys


def short(value, n=230):
    text = value if isinstance(value, str) else json.dumps(value)
    return text.replace("\n", "\\n").replace(os.path.expanduser("~"), "~")[:n]


def claude(line):
    d = json.loads(line)
    head = [d.get("type"), d.get("subtype"), (d.get("timestamp") or "")[11:23]]
    head = " ".join(str(x) for x in head if x)
    msg = d.get("message")
    if not isinstance(msg, dict):
        print(head, short({k: d[k] for k in ("operation", "durationMs") if k in d}))
        return
    content = msg.get("content")
    blocks = [{"type": "text", "text": content}] if isinstance(content, str) else content or []
    for b in blocks:
        if b["type"] == "tool_use":
            print(head, "tool_use", b["name"], b["id"][-6:], short(b["input"].get("command", "")))
        elif b["type"] == "tool_result":
            extra = d.get("toolUseResult")
            keys = sorted(extra) if isinstance(extra, dict) else short(extra, 120)
            print(head, "tool_result", b["tool_use_id"][-6:], "is_error=%s" % b.get("is_error"),
                  short(b.get("content")), "| toolUseResult:", keys)
        else:
            print(head, b["type"], "promptSource=%s" % d.get("promptSource") if d.get("type") == "user" else "",
                  "stop_reason=%s" % msg.get("stop_reason") if msg.get("stop_reason") else "")


def codex(line):
    d = json.loads(line)
    p = d.get("payload") or {}
    kind = p.get("type")
    head = " ".join(str(x) for x in ((d.get("timestamp") or "")[11:23], d.get("type"), kind) if x)
    if kind in ("function_call", "custom_tool_call"):
        print(head, p.get("name"), p.get("call_id", "")[-6:], short(p.get("arguments") or p.get("input"), 320))
    elif kind in ("function_call_output", "custom_tool_call_output"):
        print(head, p.get("call_id", "")[-6:], "keys=%s" % sorted(p), short(p.get("output"), 420))
    elif kind in ("exec_command_end", "item_completed"):
        print(head, short(p, 420))
    elif d.get("type") == "session_meta":
        print(head, short({k: p.get(k) for k in ("originator", "cli_version", "source")}))
    else:
        print(head, p.get("role", ""))


harness, names = sys.argv[1], sys.argv[2:]
for name in names:
    if harness == "claude":
        found = glob.glob(os.path.expanduser("~/.claude/projects/*/%s.jsonl" % name))
        show = claude
    else:
        found, show = [name], codex
    for path in found:
        print("=== %s" % os.path.basename(path))
        with open(path) as f:
            for row in f:
                show(row)
```

`$P/gitop.py`:

```python
"""Per gh call of one probe Claude chat: command, is_error, gitOperation, output.

Usage: python3 -I gitop.py <session id>
"""
import glob
import json
import os
import sys

calls = {}
for path in glob.glob(os.path.expanduser("~/.claude/projects/*/%s.jsonl" % sys.argv[1])):
    with open(path) as f:
        for row in f:
            d = json.loads(row)
            if d.get("type") == "pr-link":
                print("pr-link line", d.get("prUrl"))
                continue
            content = (d.get("message") or {}).get("content")
            if d.get("type") not in ("assistant", "user") or not isinstance(content, list):
                continue
            for b in content:
                if b.get("type") == "tool_use":
                    calls[b["id"]] = b["input"].get("command", "")
                elif b.get("type") == "tool_result" and "gh pr" in calls.get(b["tool_use_id"], ""):
                    extra = d.get("toolUseResult")
                    op = extra.get("gitOperation") if isinstance(extra, dict) else None
                    print(json.dumps(calls[b["tool_use_id"]]), "| is_error", b.get("is_error"),
                          "| gitOperation", json.dumps(op), "|", json.dumps(b.get("content"))[:260])
```

`$P/items.py`:

```python
"""CommandExecution items and tool calls of one probe rollout.

Usage: python3 -I items.py <rollout path>...
"""
import json
import sys

for path in sys.argv[1:]:
    print("=== %s" % path[-42:])
    n_calls = n_items = 0
    with open(path) as f:
        for row in f:
            d = json.loads(row)
            p = d.get("payload") or {}
            if p.get("type") == "custom_tool_call":
                n_calls += 1
            item = p.get("item") if p.get("type") == "item_completed" else None
            if item and item.get("type") == "CommandExecution":
                n_items += 1
                if "gh pr" in item["command"][-1] or "progress" in item["command"][-1]:
                    out = item.get("aggregated_output") or item.get("stdout") or ""
                    print(d["timestamp"][11:23], json.dumps(item["command"][-1]), "status", item.get("status"),
                          "exit", item.get("exit_code"), "out", json.dumps(out)[:100],
                          "keys", sorted(item))
    print("tool calls", n_calls, "CommandExecution items", n_items)
```

`$P/past.py` (counts over this machine's own chats):

```python
"""Counts only, over this machine's own chat files. Prints no command, text, path or name.

Claude: how real `gh pr create` and `gx agent progress stop` calls are recorded in main
transcripts, and whether a turn_duration line closes their turn.
Codex: which record types carry a real `gh pr create` call.
The probe's own chats are left out.
"""
import collections
import glob
import json
import os
import re
import subprocess

HOME = os.path.expanduser("~")
AT_START = r"(?:^|&&|\|\||;|\n|\()\s*"
PR = re.compile(AT_START + r"gh pr create\b")
STOP = re.compile(AT_START + r"gx agent progress stop\b")
URL_LINE = re.compile(r"(?m)^https://[^\s/]+/[^\s/]+/[^\s/]+/pull/\d+\s*$")


def person(d):
    c = (d.get("message") or {}).get("content")
    return (d.get("type") == "user" and not d.get("isMeta") and not d.get("isCompactSummary")
            and isinstance(c, str) and not c.startswith("<task-notification"))


counts = collections.Counter()
for path in glob.glob(HOME + "/.claude/projects/*/*.jsonl"):
    if "scratchpad-p09" in path:
        continue
    with open(path, errors="replace") as f:
        raw = f.read()
    if "gh pr create" not in raw and "gx agent progress stop" not in raw:
        continue
    lines = []
    for row in raw.splitlines():
        try:
            lines.append(json.loads(row))
        except ValueError:
            continue
    calls = {}
    for i, d in enumerate(lines):
        content = (d.get("message") or {}).get("content")
        if d.get("isSidechain") or not isinstance(content, list):
            continue
        for b in content:
            if not isinstance(b, dict):
                continue
            if b.get("type") == "tool_use" and b.get("name") == "Bash":
                cmd = b["input"].get("command", "")
                for name, rx in (("pr", PR), ("stop", STOP)):
                    if rx.search(cmd):
                        calls[b["id"]] = (name, cmd)
                    elif ("gh pr create" if name == "pr" else "gx agent progress stop") in cmd:
                        counts["claude", name, "text only, not in command position"] += 1
            elif b.get("type") == "tool_result" and b.get("tool_use_id") in calls:
                name, cmd = calls[b["tool_use_id"]]
                out = b.get("content")
                if isinstance(out, list):
                    out = "\n".join(x.get("text", "") for x in out if isinstance(x, dict))
                key = ("claude", name)
                counts[key + ("calls",)] += 1
                counts[key + ("is_error" if b.get("is_error") else "ok",)] += 1
                if name == "pr":
                    extra = d.get("toolUseResult")
                    op = isinstance(extra, dict) and bool((extra.get("gitOperation") or {}).get("pr"))
                    url = bool(URL_LINE.search(out or ""))
                    counts[key + ("ok=%s url_line=%s gitOperation=%s" % (not b.get("is_error"), url, op),)] += 1
                end = "no turn_duration before next person message"
                for later in lines[i + 1:]:
                    if later.get("subtype") == "turn_duration":
                        end = "turn_duration closes the turn"
                        break
                    if person(later):
                        break
                entry = next((x.get("entrypoint") for x in lines if x.get("entrypoint")), None)
                counts[key + ("entry=%s: %s" % (entry, end),)] += 1

paths = []
for root in ("/.codex/sessions", "/.codex/archived_sessions"):
    for pat in ("*.jsonl", "*.jsonl.zst"):
        paths += glob.glob(HOME + root + "/**/" + pat, recursive=True)
for path in paths:
    if path.endswith(".zst"):
        raw = subprocess.run(["zstd", "-dcq", path], capture_output=True, check=True).stdout.decode(errors="replace")
    else:
        with open(path, errors="replace") as f:
            raw = f.read()
    if "gh pr create" not in raw or "scratchpad/p09" in raw:
        continue
    for row in raw.splitlines():
        if "gh pr create" not in row:
            continue
        d = json.loads(row)
        p = d.get("payload") or {}
        kind, args = p.get("type"), ""
        if kind in ("function_call", "custom_tool_call"):
            args = str(p.get("arguments") or p.get("input"))
            if "gh pr create" in args:
                counts["codex", kind, p.get("name")] += 1
        item = p.get("item") if isinstance(p.get("item"), dict) else p
        cmd = item.get("command")
        if isinstance(cmd, list) and cmd and PR.search(cmd[-1]):
            counts["codex", kind, item.get("type"), "command position",
                   "exit=%s" % item.get("exit_code")] += 1

for key, n in sorted(counts.items(), key=str):
    print(n, " | ".join(str(k) for k in key))
```

`past.py` found no real `gh pr create` call, and two `stop` calls in `cli` chats.

## Sources

- The probe's own chat files.
- [`cli/cli` `create.go`](https://raw.githubusercontent.com/cli/cli/trunk/pkg/cmd/pr/create/create.go).
- `server/sessions/progress/routes.go`, `cmd/agent/agent_progress.go` (`runAgentProgress`): what a
  report needs and prints.
- `codexsession/rolloutscan.go` (`completedItem`), `codexsession/tasks.go` (`execCommand`): gx
  already reads both Codex record kinds.
- `skills/gx-small-task/SKILL.md`: stops and delivery.
