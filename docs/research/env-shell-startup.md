# Do gx's agent env values survive the agent's shell startup files

Ticket: gx:env-vars/05. Probed on 2026-12-07 on macOS.

Versions: Claude Code 2.1.334, codex-cli 0.174.0, zsh 5.9, bash 5.3.20 (Homebrew), fish 4.9.3.
gx source read at 0a7ccf1b5. Codex source read at tag `rust-v0.174.0` (commit
`2d42293d1d32079068f1e4ed8aa70fdbf146ec01`).

Words used below: the **setting** is the value gx puts on the agent process. A **clash** is a name
that both the setting and a startup file set.

## Short answers

1. **A name that only gx sets reaches shell commands**, in Claude and in Codex, in every setup
   probed.
2. **Claude, zsh (also when `$SHELL` is fish).** `.zshenv` wins a clash. `.zprofile`, `.zshrc`,
   `.zlogin` and `config.fish` do not. `PATH` is exactly the `claude` process's `PATH`, so the
   setting's entries stay first.
3. **Claude, bash.** `.bashrc` wins a clash when the process env has no `SHLVL`. `PATH` still
   comes from the `claude` process.
4. **Codex.** `.zshenv`, `.zprofile`, `.zshrc` and `.zlogin` all win a clash. `config.fish` does
   not.
5. **Codex `PATH`.** The setting's entry ends up behind the system directories even with **no**
   user startup file, because Codex runs a login shell and macOS `/etc/zprofile` runs
   `path_helper`. A file that rewrites `PATH` removes the entry.
6. **Two config files can also beat gx**, without any shell file. Claude's `settings.json` `env`
   key replaces the process value. So does Codex's `[shell_environment_policy.set]`, and the four
   `-c` flags from gx:env-vars/04 do not cancel it.

## How gx launches the agents

gx does not use a login shell, or any shell.

- The server starts a holder process with an argv, and the holder runs `claude` or `codex` with
  `exec.Command` (`nativerunner/pty_launch.go` `spawn`, `nativerunner/holder/holder.go:180`).
- The env is the server's env minus a few `CLAUDE*` names, plus `DISABLE_AUTOUPDATER`, the
  caller's pairs, `TERM` and `COLORTERM` (`harness/claude.go` `LaunchEnv`, `harness/codex.go`
  `codexCommand`, `holder.go:182-188`).
- An installed server runs under launchd with no shell. The plist sets `PATH` (copied from the
  installing shell) and `XDG_STATE_HOME` (`cmd/serverctl/server_launchd.go`).

So startup files run only when the agent itself starts a shell for a command.

## Claude Code

### What runs for each command

Each Bash call is a new `zsh -c` or `bash -c` that first sources a snapshot file (probe
`m-snapshot`):

```
/bin/zsh -c source <config>/shell-snapshots/snapshot-zsh-<id>.sh 2>/dev/null || true && ...
```

- The shell is `$SHELL` when it is zsh or bash. With `$SHELL` set to fish, commands ran in zsh.
  The env-var reference says the same: "Auto-detection uses your `$SHELL` when it points to `bash`
  or `zsh`, otherwise it picks the first working `zsh` then `bash`"
  (https://code.claude.com/docs/en/env-vars, `CLAUDE_CODE_SHELL`).
- zsh reads `.zshenv` in every `zsh -c`, so `.zshenv` runs before every command.
- The snapshot sources `.zshrc` or `.bashrc` once and keeps aliases, functions and shell options
  (https://code.claude.com/docs/en/tools-reference, "Bash tool behavior"). The probe's alias and
  function were in the snapshot. Exports from `.zshrc` did not reach commands.
- The snapshot ends with `export PATH=<the claude process's PATH>`. This replaces any `PATH` that
  `.zshenv` or `.zshrc` built, for the command's own shell. The docs do not state this. It is
  observed behaviour of 2.1.334.

### Results

`gx` is the setting's value. `PATH` "kept" means the final `PATH` equals the process `PATH`, with
the setting's entry first.

| Probe | `$SHELL` | Files present | Clash winner | `PATH` |
|---|---|---|---|---|
| z-none | zsh | none | gx | kept |
| z-all | zsh | zshenv, zprofile, zshrc, zlogin | **zshenv** | kept |
| z-zshenv | zsh | zshenv | **zshenv** | kept |
| z-zprofile | zsh | zprofile | gx | kept |
| z-zshrc | zsh | zshrc | gx | kept |
| z-rewrite-env | zsh | zshenv that rewrites `PATH` | **zshenv** | kept |
| z-rewrite-rc | zsh | zshrc that rewrites `PATH` | gx | kept |
| b-all, b-bashrc | bash | bashrc (and others) | **bashrc** | kept |
| b-bash_profile | bash | bash_profile | gx | kept |
| m-bashrc-shlvl1, -shlvl2 | bash, `SHLVL` set | bashrc | gx | kept |
| f-fish-only | fish | config.fish | gx | kept |
| f-all | fish | config.fish and the zsh files | **zshenv** | kept |

Interactive runs in a pty (`tui-z-all`, `tui-z-rewrite-rc`, `tui-f-all`) gave the same results as
`-p`. They used `--permission-mode default`, not gx's `auto`, because auto mode needs a server-side
check that the fake API does not have.

Why bash reads `.bashrc` for `bash -c`: bash does this when it thinks a remote shell daemon started
it, which depends on `SHLVL` being low. This cause is an inference. The effect is observed. A
launchd server normally has no `SHLVL`, and a server started from a terminal has one. The real
server's env was not read.

### Child shells

The command's own shell is not the end. A `zsh` that the command starts (a `#!/bin/zsh` script, for
example) reads `.zshenv` again. In `m-snapshot` the child shell printed the `.zshenv` value and a
`PATH` with the `.zshenv` entry in front.

### Settings that set env

| Mechanism | Beats gx's process env | Beats `.zshenv` / `.bashrc` | Probe |
|---|---|---|---|
| `env` in the user's `settings.json` | yes, names and `PATH` | no for names | x-user-settings, x-user-settings-path |
| `--settings '{"env":{...}}'` | yes, and beats the user's `env` | no for names, yes for `PATH` | x-flag-vs-user, x-flag-vs-files |
| `CLAUDE_ENV_FILE` (a script run before each command) | yes | **yes** | x-envfile-z, -z-rewrite, -b, -fish |
| `CLAUDE_CODE_SHELL=/opt/homebrew/bin/bash` | no | no, `.bashrc` still won | x-code-shell-bash |

Docs for `env`: "the settings file value applies in most sessions. Claude Code writes each `env`
entry into the process environment, replacing the value inherited from the shell."
Docs for `CLAUDE_ENV_FILE`: "Path to a shell script whose contents Claude Code runs before each
Bash command in the same shell process" (both on https://code.claude.com/docs/en/env-vars).

More on `CLAUDE_ENV_FILE`:

- It also beats the user's `settings.json` `env` (x-envfile-user-settings).
- A `SessionStart` hook still gets its own env file, and its exports still apply (m-envfile-hook).
- A `CLAUDE_ENV_FILE` entry in the user's `settings.json` `env` replaces the one on the process
  (m-envfile-process-vs-user). Passing it inside `--settings` `env` beats that
  (m-envfile-flag-vs-user). gx already merges every `--settings` flag into one
  (`harness/claudesettings.go`).
- It covers only the command's own shell. A child `zsh` reads `.zshenv` again and the file wins
  there (m-envfile-nested).
- A `PATH` line that prepends gives the entry twice. This is harmless.

## Codex

### What runs for each command

- Codex picks the shell from the account database (`getpwuid_r`), not from `$SHELL`
  (`codex-rs/shell-command/src/shell_detect.rs`). It knows no fish, so on macOS a fish account gets
  zsh (`default_user_shell_from_path`). The probe machine's account shell is fish, and commands ran
  in zsh.
- `allow_login_shell` defaults to `true` (`core/src/config/mod.rs`), so the command is `zsh -lc`
  (`core/src/shell.rs` `derive_exec_args`).
- The `shell_snapshot` feature is stable and on by default (`features/src/lib.rs`). Codex runs a
  login shell that also sources `.zshrc`, saves its exports, then runs the command as: source the
  snapshot, restore the `shell_environment_policy.set` names, `exec zsh -c <command>`
  (`core/src/tools/runtimes/mod.rs` `maybe_wrap_shell_lc_with_snapshot`). That last `zsh -c` reads
  `.zshenv` again.
- One probe run behaved as if the snapshot was not used (`.zshrc` was never read), and a rerun
  used it. A likely cause is that the first command ran before the snapshot was ready. This is an
  inference. Without a snapshot, `.zshrc` is not read, but `.zshenv`, `.zprofile` and `.zlogin`
  are (x-no-snapshot).

### Results

| Probe | Files present | Clash winner | Setting's `PATH` entry |
|---|---|---|---|
| z-none | none | gx | **behind the system directories** |
| z-all | all four zsh files | **zshenv** | behind system and file entries |
| z-zprofile | zprofile | **zprofile** | behind |
| z-zshrc | zshrc | **zshrc** | behind |
| z-rewrite-env | zshenv rewrites `PATH` | **zshenv** | **gone** |
| z-rewrite-rc | zshrc rewrites `PATH` | **zshrc** | **gone** |
| f-fish-only | config.fish | gx | behind |

The final `PATH` for `z-all`, in order:

```
/probe/zshenv : <codex-path> : /probe/zshrc : /probe/zlogin : /probe/zprofile :
<path_helper> : /probe/zshenv : <codex-arg0> : <codex-path> : /probe/gx-added : <node>
```

`<path_helper>` is the `/etc/paths` and `/etc/paths.d` block. `<codex-path>` and `<codex-arg0>`
are directories Codex adds itself.

Interactive runs with gx's flags (`tui-z-all`, `tui-z-zshrc`, `tui-x-set-no-login`) matched
`codex exec`.

Bash was probed only as a shell the model asks for inside a zsh session. With the snapshot on, no
bash file was read (b-all). With the snapshot off, `.bash_profile` won (b-no-snapshot). **Not
probed:** an account whose login shell is bash.

### Settings

| Mechanism | Result | Probe |
|---|---|---|
| `-c allow_login_shell=false` | Only `.zshenv` still runs. With no `.zshenv`, gx wins and `PATH` keeps the setting's order behind Codex's own two entries. A model call with `login: true` gets the error "login shell is disabled by config" | x-no-login, x-no-login-no-zshenv, x-login-true-arg-denied |
| `-c features.shell_snapshot=false` | `.zshenv`, `.zprofile`, `.zlogin` still win. Not a fix | x-no-snapshot |
| `-c 'shell_environment_policy.set={...}'` | Beats `.zprofile`, `.zshrc`, `.zlogin`, `path_helper` and the user's own `set`. Loses to `.zshenv`. Without a snapshot it loses to `.zprofile` | x-set, x-set-no-zshenv, x-set-no-snapshot, x-user-set-vs-flag-set |
| `set` plus `allow_login_shell=false` | `.zshenv` still wins | x-set-no-login |
| User's own `[shell_environment_policy.set]` | Beats gx's process env, with or without the four flags | x-user-set, x-user-set-four-flags |

About `set`:

- It takes a whole `PATH` value, so gx would have to build the full string.
- With `PATH` in `set`, the `<codex-arg0>` directory was missing from the final `PATH`
  (x-set-nofiles). That directory holds Codex's helper command aliases. Whether `apply_patch` in
  the shell then breaks was **not probed**.
- The values appear on the command line, which `ps` shows.

## A gx-owned `ZDOTDIR`

This was probed because it is the one option that runs after every zsh startup file.

gx points `ZDOTDIR` at a directory it writes. Each of `.zshenv`, `.zprofile`, `.zshrc` and
`.zlogin` there sources the user's own file and then re-applies the setting. The full text is
`write_wrapper` in the probe script.

- Claude: the setting won with all files present and with files that rewrite `PATH`, **including
  in a child `zsh`** (w-wrapper, w-wrapper-rewrite, w-wrapper-nested).
- Codex: the setting won with a login shell, without one and without a snapshot, and its `PATH`
  entry was first (w-wrapper, w-wrapper-no-login, w-wrapper-no-snapshot, w-wrapper-rewrite).

An empty `ZDOTDIR` also lets gx win a clash (x-zdotdir), but it drops all of the user's zsh setup,
and Codex's `path_helper` reorder stays (it comes from `/etc/zprofile`).

## Options for the next round

Nothing here is decided.

| Option | Exact change | What still wins over gx | Cost or breakage |
|---|---|---|---|
| A. Change nothing, document it | none | everything in the tables | The setting's `PATH` entries do not work as described for Codex, with no user file at all |
| B. Per-agent switches | Claude: write the pairs to a script and pass `--settings '{"env":{"CLAUDE_ENV_FILE":"<script>"}}'`. Codex: `-c allow_login_shell=false`, and `-c 'shell_environment_policy.set={...}'` if the user's `set` must lose | Codex: `.zshenv`. Both: child shells. Claude: nothing for the command's own shell | Codex commands lose what `.zprofile` and `.zshrc` set up (tool managers, extra `PATH`), and see only the server's `PATH`. Claude: gx replaces a `CLAUDE_ENV_FILE` the Person set |
| C. gx-owned `ZDOTDIR` | `ZDOTDIR=<gx dir>` on the agent env, `GX_USER_ZDOTDIR=<the old one>` | bash files, the user's `settings.json` `env`, Codex's user `set` | gx maintains a shell shim. Commands see a changed `ZDOTDIR`. A startup file that reads `$ZDOTDIR` can misbehave. macOS `/etc/zshrc` puts `HISTFILE` under `$ZDOTDIR` for interactive shells. zsh only |
| B plus C | both | bash files in child shells | Covers the most cases and costs the most |

Notes for whoever decides:

- The cause differs per agent. For Codex's `PATH` it is the login shell. For a `.zshenv` clash it
  is zsh itself, which only C reaches. For the config files it is a later layer in the agent.
- C without `allow_login_shell=false` keeps the user's whole shell setup and still puts the
  setting last.
- C was probed with a simple wrapper. Not probed: a user `.zshenv` that moves `ZDOTDIR`, and the
  wrapper in an interactive child shell.
- B for Claude with bash also covers the `.bashrc` case (x-envfile-b).

## Not covered

- Claude background commands and subagent Bash calls.
- Hooks and MCP servers, which are not the shell tool.
- A bash account shell under Codex.
- Linux, where there is no `path_helper`.
- Provider terms and non-interactive data interfaces do not apply: the question is about the
  agents' local process env, not about getting data from a provider.

## Claim list

| Claim | Proof | Read at |
|---|---|---|
| gx runs the agents by argv, with no shell | `nativerunner/pty_launch.go` `spawn`, `holder/holder.go:180-188`, `harness/claude.go` `claudeCommand` | gx 0a7ccf1b5 |
| Claude runs `zsh -c` plus a snapshot, in zsh also for a fish `$SHELL` | m-snapshot, f-all, env-var reference | 2.1.334 |
| `.zshenv` wins a clash in Claude, other zsh files do not | z-* | 2.1.334 |
| Claude's command `PATH` is the process `PATH` | m-snapshot, z-rewrite-env, z-rewrite-rc | 2.1.334 |
| `.bashrc` wins under bash only with no `SHLVL` | b-*, m-bashrc-shlvl1, -shlvl2 | 2.1.334, bash 5.3.20 |
| `CLAUDE_ENV_FILE` beats startup files and `settings.json` `env` | x-envfile-* , m-envfile-* | 2.1.334 |
| Codex takes the account shell and falls back to zsh | `shell_detect.rs`, f-fish-only | rust-v0.174.0 |
| Codex defaults to a login shell with a snapshot | `config/mod.rs`, `shell.rs`, `features/src/lib.rs`, `runtimes/mod.rs` | rust-v0.174.0 |
| All four zsh files can win a clash in Codex | z-* | 0.174.0 |
| Codex moves the setting's `PATH` entry back with no user file | z-none, `/etc/zprofile` | 0.174.0, macOS |
| `allow_login_shell=false` leaves only `.zshenv` | x-no-login* | 0.174.0 |
| `shell_environment_policy.set` loses to `.zshenv` | x-set | 0.174.0 |
| A user `set` beats the process env despite the four flags | x-user-set, x-user-set-four-flags | 0.174.0 |
| A wrapper `ZDOTDIR` makes the setting win | w-* | 2.1.334, 0.174.0 |

## Probe commands

Both agents talked to a fake model API on `127.0.0.1` that the script runs itself. It asks for one
shell command and records the output. No real account, credential or model was used. `HOME`,
`CLAUDE_CONFIG_DIR` and `CODEX_HOME` were scratch directories, and the env was built from
scratch. Probe names in this file are the scenario names in the script.

```sh
SCRATCH=<an empty directory>
# save the script below as $SCRATCH/probe/probe.py
python3 -I "$SCRATCH/probe/probe.py" claude "$SCRATCH/work"            # all Claude scenarios
python3 -I "$SCRATCH/probe/probe.py" codex "$SCRATCH/work"             # all Codex scenarios
python3 -I "$SCRATCH/probe/probe.py" codex "$SCRATCH/work" z-all w-wrapper   # a few
# config.fish is read by any fish, so a command that starts fish gets the file's value
# (uses the scratch HOME that the f-fish-only run left behind)
env -i HOME="$SCRATCH/work/claude/f-fish-only/home" PATH=/usr/bin:/bin PROBE_CLASH=from-gx \
  /opt/homebrew/bin/fish -c 'echo "CLASH=$PROBE_CLASH PATH=$PATH"'
# printed: CLASH=from-fish PATH=/probe/fish:/usr/bin:/bin
dscl . -read "/Users/$USER" UserShell   # the account shell: fish
```

Source for the Codex reading:

```sh
git clone --depth 1 --branch rust-v0.174.0 https://github.com/openai/codex "$SCRATCH/codex-src"
```

The script:

```python
"""Run claude / codex against a local fake model API and print what their shell tool sees.

usage: python3 -I probe.py <claude|codex> <work-dir> [scenario-name ...]
"""

import fcntl
import json
import os
import pty
import re
import select
import shutil
import struct
import subprocess
import sys
import termios
import threading
import time
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

CLAUDE = shutil.which("claude")
CODEX = shutil.which("codex")
NODE_DIR = os.path.dirname(shutil.which("node"))
ZSH, BASH, FISH = "/bin/zsh", "/opt/homebrew/bin/bash", "/opt/homebrew/bin/fish"

# The PATH the "server" has, and the entry the gx setting prepends.
BASE_PATH = "/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin:" + NODE_DIR
GX_PATH = "/probe/gx-added:" + BASE_PATH

COMMAND = (
    'echo "ONLY=[$PROBE_ONLY] CLASH=[$PROBE_CLASH]"; '
    'echo "TRACE=[$PROBE_TRACE]"; '
    'echo "FILEVARS=[$(/usr/bin/env | /usr/bin/grep ^PROBEF_ | /usr/bin/cut -d= -f1 | /usr/bin/tr \'\\n\' \' \')]"; '
    'echo "PATH=$PATH"; '
    'echo "SHELLKIND=${ZSH_VERSION:+zsh}${BASH_VERSION:+bash}"'
)

state = {"command": COMMAND, "output": None, "tool_args": {}, "tools": None}


class Fake(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def sse(self, events):
        self.send_response(200)
        self.send_header("content-type", "text/event-stream")
        self.end_headers()
        for name, data in events:
            data = dict(data, type=name)
            self.wfile.write(f"event: {name}\ndata: {json.dumps(data)}\n\n".encode())
        self.wfile.flush()

    def reply_json(self, obj):
        raw = json.dumps(obj).encode()
        self.send_response(200)
        self.send_header("content-type", "application/json")
        self.send_header("content-length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        self.reply_json({"data": [], "models": []})

    def do_HEAD(self):
        self.send_response(200)
        self.end_headers()

    def do_POST(self):
        length = int(self.headers.get("content-length", 0))
        raw = self.rfile.read(length)
        try:
            body = json.loads(raw)
        except ValueError:
            return self.reply_json({})
        if "count_tokens" in self.path:
            return self.reply_json({"input_tokens": 1})
        if "/messages" in self.path:
            return self.anthropic(body)
        if "/responses" in self.path:
            return self.openai(body)
        return self.reply_json({})

    def anthropic(self, body):
        results = [
            block
            for message in body.get("messages", [])
            if isinstance(message.get("content"), list)
            for block in message["content"]
            if block.get("type") == "tool_result"
        ]
        has_bash = any(t.get("name") == "Bash" for t in body.get("tools", []))
        if results:
            content = results[-1].get("content")
            if isinstance(content, list):
                content = "".join(c.get("text", "") for c in content)
            state["output"] = content
        if has_bash and not results:
            block = {"type": "tool_use", "id": "toolu_probe", "name": "Bash", "input": {}}
            delta = {"type": "input_json_delta", "partial_json": json.dumps({"command": state["command"]})}
            stop = "tool_use"
        else:
            block = {"type": "text", "text": ""}
            delta = {"type": "text_delta", "text": "probe-done"}
            stop = "end_turn"
        usage = {"input_tokens": 1, "output_tokens": 1}
        message = {
            "id": "msg_probe", "type": "message", "role": "assistant", "model": body.get("model"),
            "content": [], "stop_reason": None, "stop_sequence": None, "usage": usage,
        }
        if not body.get("stream"):
            message["content"] = [{"type": "text", "text": "ok"}]
            message["stop_reason"] = "end_turn"
            return self.reply_json(message)
        self.sse([
            ("message_start", {"message": message}),
            ("content_block_start", {"index": 0, "content_block": block}),
            ("content_block_delta", {"index": 0, "delta": delta}),
            ("content_block_stop", {"index": 0}),
            ("message_delta", {"delta": {"stop_reason": stop, "stop_sequence": None}, "usage": usage}),
            ("message_stop", {}),
        ])

    def openai(self, body):
        items = body.get("input", [])
        results = [i for i in items if i.get("type") in ("function_call_output", "custom_tool_call_output")]
        state["tools"] = [t.get("name") or t.get("type") for t in body.get("tools", [])]
        if results:
            state["output"] = results[-1].get("output")
            item = {
                "type": "message", "role": "assistant", "id": "msg_probe",
                "content": [{"type": "output_text", "text": "probe-done"}],
            }
        else:
            name = "exec_command" if "exec_command" in state["tools"] else "shell_command"
            key = "cmd" if name == "exec_command" else "command"
            args = dict({key: state["command"]}, **state["tool_args"])
            item = {
                "type": "function_call", "id": "fc_probe", "call_id": "call_probe",
                "name": name, "arguments": json.dumps(args),
            }
        usage = {"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}
        self.sse([
            ("response.created", {"response": {"id": "resp_probe"}}),
            ("response.output_item.done", {"output_index": 0, "item": item}),
            ("response.completed", {"response": {"id": "resp_probe", "usage": usage}}),
        ])


def sh_file(name):
    return (
        f'export PROBE_TRACE="${{PROBE_TRACE}},{name}"\n'
        f"export PROBE_CLASH=from-{name}\n"
        f"export PROBEF_{name}=1\n"
        f'export PATH="/probe/{name}:$PATH"\n'
    )


def fish_file(name):
    return (
        f'set -gx PROBE_TRACE "$PROBE_TRACE,{name}"\n'
        f"set -gx PROBE_CLASH from-{name}\n"
        f"set -gx PROBEF_{name} 1\n"
        f"set -gx PATH /probe/{name} $PATH\n"
    )


def rewrite_file(name):
    return sh_file(name).replace(
        f'export PATH="/probe/{name}:$PATH"', f"export PATH=/probe/rewritten-by-{name}:/usr/bin:/bin"
    )


FILES = {
    "zshenv": (".zshenv", sh_file),
    "zprofile": (".zprofile", sh_file),
    "zshrc": (".zshrc", sh_file),
    "zlogin": (".zlogin", sh_file),
    "bash_profile": (".bash_profile", sh_file),
    "bashrc": (".bashrc", sh_file),
    "profile": (".profile", sh_file),
    "fish": (".config/fish/config.fish", fish_file),
    "zshenv-rewrite": (".zshenv", lambda _: rewrite_file("zshenv")),
    "zshrc-rewrite": (".zshrc", lambda _: rewrite_file("zshrc")),
}

ZALL = ["zshenv", "zprofile", "zshrc", "zlogin"]
BALL = ["bash_profile", "bashrc", "profile"]


def scenario(shell=ZSH, files=(), **extra):
    return dict(shell=shell, files=list(files), **extra)


def gx_exports(work):
    return f"export PROBE_CLASH=from-gx\nexport PATH='/probe/gx-added':\"$PATH\"\n"


CLAUDE_SCENARIOS = {
    "z-none": scenario(),
    "z-all": scenario(files=ZALL),
    "z-zshenv": scenario(files=["zshenv"]),
    "z-zprofile": scenario(files=["zprofile"]),
    "z-zshrc": scenario(files=["zshrc"]),
    "z-rewrite-env": scenario(files=["zshenv-rewrite"]),
    "z-rewrite-rc": scenario(files=["zshrc-rewrite"]),
    "b-none": scenario(BASH),
    "b-all": scenario(BASH, BALL),
    "b-bashrc": scenario(BASH, ["bashrc"]),
    "b-bash_profile": scenario(BASH, ["bash_profile"]),
    "f-fish-only": scenario(FISH, ["fish"]),
    "f-all": scenario(FISH, ["fish"] + ZALL),
    "x-user-settings": scenario(user_env={"PROBE_CLASH": "from-user-settings"}),
    "x-flag-vs-user": scenario(
        user_env={"PROBE_CLASH": "from-user-settings"}, flag_env={"PROBE_CLASH": "from-flag-settings"}
    ),
    "x-flag-vs-files": scenario(
        files=ZALL, flag_env={"PROBE_CLASH": "from-flag-settings", "PATH": "/probe/flag-added:" + BASE_PATH}
    ),
    "x-user-settings-path": scenario(user_env={"PATH": "/probe/user-settings:" + BASE_PATH}),
    "x-envfile-z": scenario(files=ZALL, env_file=True),
    "x-envfile-z-rewrite": scenario(files=["zshenv-rewrite", "zshrc"], env_file=True),
    "x-envfile-b": scenario(BASH, BALL, env_file=True),
    "x-envfile-fish": scenario(FISH, ["fish"] + ZALL, env_file=True),
    "x-envfile-user-settings": scenario(files=ZALL, env_file=True, user_env={"PROBE_CLASH": "from-user-settings"}),
    "x-code-shell-bash": scenario(files=ZALL + BALL, code_shell=BASH),
    "x-zdotdir": scenario(files=ZALL, zdotdir=True),
}

SET_TOML = 'shell_environment_policy.set={PROBE_CLASH="from-set",PATH="/probe/set-added:' + BASE_PATH + '"}'

CODEX_SCENARIOS = {
    "z-none": scenario(),
    "z-all": scenario(files=ZALL),
    "z-zshenv": scenario(files=["zshenv"]),
    "z-zprofile": scenario(files=["zprofile"]),
    "z-zshrc": scenario(files=["zshrc"]),
    "z-rewrite-env": scenario(files=["zshenv-rewrite"]),
    "z-rewrite-rc": scenario(files=["zshrc-rewrite"]),
    "f-fish-only": scenario(FISH, ["fish"]),
    "b-none": scenario(BASH, tool_args={"shell": BASH}),
    "b-all": scenario(BASH, BALL, tool_args={"shell": BASH}),
    "b-bashrc": scenario(BASH, ["bashrc"], tool_args={"shell": BASH}),
    "x-login-false-arg": scenario(files=ZALL, tool_args={"login": False}),
    "x-login-true-arg-denied": scenario(files=ZALL, args=["-c", "allow_login_shell=false"], tool_args={"login": True}),
    "x-no-login": scenario(files=ZALL, args=["-c", "allow_login_shell=false"]),
    "x-no-login-nofiles": scenario(args=["-c", "allow_login_shell=false"]),
    "x-no-snapshot": scenario(files=ZALL, args=["-c", "features.shell_snapshot=false"]),
    "x-set": scenario(files=ZALL, args=["-c", SET_TOML]),
    "x-set-no-zshenv": scenario(files=["zprofile", "zshrc", "zlogin"], args=["-c", SET_TOML]),
    "x-set-nofiles": scenario(args=["-c", SET_TOML]),
    "x-set-no-login": scenario(files=ZALL, args=["-c", SET_TOML, "-c", "allow_login_shell=false"]),
    "x-no-login-no-zshenv": scenario(files=["zprofile", "zshrc", "zlogin"], args=["-c", "allow_login_shell=false"]),
    "x-zdotdir": scenario(files=ZALL, zdotdir=True),
    "x-zdotdir-no-login": scenario(files=ZALL, zdotdir=True, args=["-c", "allow_login_shell=false"]),
    "x-b-no-login": scenario(BASH, BALL, tool_args={"shell": BASH}, args=["-c", "allow_login_shell=false"]),
}


MECH = (
    'echo "argv: $(/bin/ps -ww -o command= -p $$ | /usr/bin/cut -c1-260)"; '
    'echo "SHLVL=$SHLVL CLASH=[$PROBE_CLASH]"; '
    'echo "--- snapshot lines"; '
    '/usr/bin/grep -h -E "PATH|PROBE|probe_alias|probe_fn" "$CLAUDE_CONFIG_DIR"/shell-snapshots/* | /usr/bin/cut -c1-200; '
    'echo "--- nested shell"; '
    '/bin/zsh -c \'echo "nested zsh CLASH=[$PROBE_CLASH] PATH=$PATH"\''
)

HOOK = {"SessionStart": [{"hooks": [{
    "type": "command",
    "command": 'echo "export PROBE_HOOK=from-hook" >> "$CLAUDE_ENV_FILE"; echo "export PROBE_HOOKFILE=$CLAUDE_ENV_FILE" >> "$CLAUDE_ENV_FILE"',
}]}]}
HOOKCMD = 'echo "CLASH=[$PROBE_CLASH] HOOK=[$PROBE_HOOK] hook-wrote-to=[$PROBE_HOOKFILE]"; echo "CLAUDE_ENV_FILE=[$CLAUDE_ENV_FILE]"'

CLAUDE_SCENARIOS.update({
    "m-snapshot": scenario(files=ZALL, command=MECH, rc_extra="alias probe_alias=true\nprobe_fn() { :; }\n"),
    "m-envfile-nested": scenario(files=ZALL, env_file=True, command=MECH),
    "m-bashrc": scenario(BASH, ["bashrc"], command=MECH),
    "m-bashrc-shlvl2": scenario(BASH, ["bashrc"], env={"SHLVL": "2"}),
    "m-envfile-hook": scenario(files=ZALL, env_file=True, user_hooks=HOOK, command=HOOKCMD),
    "m-nofile-hook": scenario(files=ZALL, user_hooks=HOOK, command=HOOKCMD),
    "m-envfile-in-flag-settings": scenario(files=ZALL, env_file="flag"),
    "m-envfile-flag-vs-user": scenario(files=ZALL, env_file="flag", user_env={"CLAUDE_ENV_FILE": "/nonexistent"}),
    "m-envfile-process-vs-user": scenario(files=ZALL, env_file=True, user_env={"CLAUDE_ENV_FILE": "/nonexistent"}),
    "m-envfile-missing": scenario(files=ZALL, env={"CLAUDE_ENV_FILE": "/nonexistent"}),
})


def write_wrapper(root, env):
    """A gx-owned ZDOTDIR: each file runs the user's own, then re-applies the setting."""
    wrap = os.path.join(root, "gx-zdotdir")
    os.makedirs(wrap)
    files = {
        "gx-env.sh": gx_exports(None),
        ".zshenv": (
            "_gx_wrap=$ZDOTDIR\n"
            "ZDOTDIR=${GX_USER_ZDOTDIR:-$HOME}\n"
            '[[ -r $ZDOTDIR/.zshenv ]] && . "$ZDOTDIR/.zshenv"\n'
            "export GX_USER_ZDOTDIR=$ZDOTDIR\n"
            "ZDOTDIR=$_gx_wrap\n"
            '. "$_gx_wrap/gx-env.sh"\n'
        ),
    }
    for name in (".zprofile", ".zshrc", ".zlogin"):
        files[name] = f'[[ -r $GX_USER_ZDOTDIR/{name} ]] && . "$GX_USER_ZDOTDIR/{name}"\n. "$ZDOTDIR/gx-env.sh"\n'
    for name, text in files.items():
        with open(os.path.join(wrap, name), "w") as f:
            f.write(text)
    env["ZDOTDIR"] = wrap


CLAUDE_SCENARIOS.update({
    "w-wrapper": scenario(files=ZALL, wrapper=True),
    "w-wrapper-rewrite": scenario(files=["zshenv-rewrite", "zshrc-rewrite"], wrapper=True),
    "w-wrapper-nested": scenario(files=ZALL, wrapper=True, command=MECH),
    "m-bashrc-shlvl1": scenario(BASH, ["bashrc"], env={"SHLVL": "1"}),
})
CODEX_SCENARIOS.update({
    "b-no-snapshot": scenario(BASH, BALL, tool_args={"shell": BASH}, args=["-c", "features.shell_snapshot=false"]),
    "x-set-no-snapshot": scenario(files=["zprofile"], args=["-c", SET_TOML, "-c", "features.shell_snapshot=false"]),
    "w-wrapper": scenario(files=ZALL, wrapper=True),
    "w-wrapper-rewrite": scenario(files=["zshenv-rewrite", "zshrc-rewrite"], wrapper=True),
    "w-wrapper-no-login": scenario(files=ZALL, wrapper=True, args=["-c", "allow_login_shell=false"]),
    "w-wrapper-no-snapshot": scenario(files=ZALL, wrapper=True, args=["-c", "features.shell_snapshot=false"]),
})


USER_SET = '\n[shell_environment_policy.set]\nPROBE_CLASH = "from-user-set"\n'
FOUR = [
    "-c", "shell_environment_policy.inherit=all", "-c", "shell_environment_policy.ignore_default_excludes=true",
    "-c", "shell_environment_policy.exclude=[]", "-c", "shell_environment_policy.include_only=[]",
]
CODEX_SCENARIOS.update({
    "x-user-set": scenario(toml_extra=USER_SET),
    "x-user-set-four-flags": scenario(toml_extra=USER_SET, args=FOUR),
    "x-user-set-vs-flag-set": scenario(toml_extra=USER_SET, args=["-c", SET_TOML]),
})


def run_interactive(kind, argv, cwd, env):
    """Start the TUI in a pty, as gx's holder does, until the tool result arrives."""
    env = dict(env, COLORTERM="truecolor")
    if kind == "claude":
        argv = [argv[0], "run the probe", "--session-id", str(uuid.uuid4()), "--permission-mode", "default",
                "--allowedTools", "Bash"] + argv[argv.index("Bash") + 1:]
        with open(os.path.join(env["CLAUDE_CONFIG_DIR"], ".claude.json"), "w") as f:
            json.dump({
                "hasCompletedOnboarding": True, "theme": "dark",
                "customApiKeyResponses": {"approved": [env["ANTHROPIC_API_KEY"][-20:]], "rejected": []},
                "projects": {os.path.realpath(cwd): {"hasTrustDialogAccepted": True}},
            }, f)
    else:
        argv = [argv[0], "-c", "check_for_update_on_startup=false", "--approve-for-me",
                "-c", "sandbox_workspace_write.network_access=true", "-c", "disable_paste_burst=true",
                "--dangerously-bypass-hook-trust"] + argv[argv.index("--dangerously-bypass-hook-trust") + 1:]
        with open(os.path.join(env["CODEX_HOME"], "config.toml"), "a") as f:
            f.write(f'\n[projects."{os.path.realpath(cwd)}"]\ntrust_level = "trusted"\n')
    parent, child = pty.openpty()
    fcntl.ioctl(child, termios.TIOCSWINSZ, struct.pack("HHHH", 50, 160, 0, 0))
    proc = subprocess.Popen(argv, cwd=cwd, env=env, stdin=child, stdout=child, stderr=child, start_new_session=True)
    os.close(child)
    screen, deadline = b"", time.time() + 45
    while time.time() < deadline and state["output"] is None and proc.poll() is None:
        if select.select([parent], [], [], 0.2)[0]:
            try:
                screen += os.read(parent, 65536)
            except OSError:
                break
    proc.kill()
    proc.wait()
    os.close(parent)
    if state["output"] is None:
        text = re.sub(r"\x1b\[[0-9;?<>]*[A-Za-z]|\x1b\][^\x07]*\x07", " ", screen.decode(errors="replace"))
        return "NO TOOL RESULT\n" + text[-1500:]
    return state["output"]


for table, picks in (
    (CLAUDE_SCENARIOS, ["z-all", "z-rewrite-rc", "x-envfile-fish", "f-all"]),
    (CODEX_SCENARIOS, ["z-all", "z-zshrc", "x-set-no-login"]),
):
    for pick in picks:
        table["tui-" + pick] = dict(table[pick], interactive=True)


def run(kind, name, sc, work, port):
    root = os.path.join(work, kind, name)
    shutil.rmtree(root, ignore_errors=True)
    home, cwd = os.path.join(root, "home"), os.path.join(root, "cwd")
    os.makedirs(home)
    os.makedirs(cwd)
    for key in sc["files"]:
        rel, make = FILES[key]
        path = os.path.join(home, rel)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w") as f:
            f.write(make(key))
    env = {
        "HOME": home, "PATH": GX_PATH, "SHELL": sc["shell"], "USER": "probe", "LOGNAME": "probe",
        "TERM": "xterm-256color", "LANG": "en_US.UTF-8",
        "PROBE_ONLY": "from-gx", "PROBE_CLASH": "from-gx",
    }
    if sc.get("zdotdir"):
        env["ZDOTDIR"] = os.path.join(root, "empty-zdotdir")
        os.makedirs(env["ZDOTDIR"])
    state.update(output=None, tools=None, tool_args=sc.get("tool_args", {}), command=sc.get("command", COMMAND))
    env.update(sc.get("env", {}))
    if sc.get("wrapper"):
        write_wrapper(root, env)
    if "rc_extra" in sc:
        with open(os.path.join(home, ".zshrc"), "a") as f:
            f.write(sc["rc_extra"])
    if kind == "claude":
        config = os.path.join(root, "claude-config")
        os.makedirs(config)
        env.update({
            "CLAUDE_CONFIG_DIR": config, "ANTHROPIC_BASE_URL": f"http://127.0.0.1:{port}",
            "ANTHROPIC_API_KEY": "sk-probe-fake", "DISABLE_AUTOUPDATER": "1",
            "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
        })
        if "user_env" in sc or "user_hooks" in sc:
            with open(os.path.join(config, "settings.json"), "w") as f:
                json.dump({"env": sc.get("user_env", {}), "hooks": sc.get("user_hooks", {})}, f)
        flag_env = dict(sc.get("flag_env", {}))
        if sc.get("env_file"):
            env_file = os.path.join(root, "gx-env.sh")
            with open(env_file, "w") as f:
                f.write(gx_exports(work))
            if sc["env_file"] == "flag":
                flag_env["CLAUDE_ENV_FILE"] = env_file
            else:
                env["CLAUDE_ENV_FILE"] = env_file
        if "code_shell" in sc:
            env["CLAUDE_CODE_SHELL"] = sc["code_shell"]
        argv = [CLAUDE, "-p", "run the probe", "--allowedTools", "Bash"]
        if flag_env:
            argv += ["--settings", json.dumps({"env": flag_env})]
    else:
        codex_home = os.path.join(root, "codex-home")
        os.makedirs(codex_home)
        with open(os.path.join(codex_home, "config.toml"), "w") as f:
            f.write(
                'model_provider = "probe"\nmodel = "gpt-5.1-codex"\n\n[model_providers.probe]\nname = "probe"\n'
                f'base_url = "http://127.0.0.1:{port}/v1"\nwire_api = "responses"\nenv_key = "PROBE_API_KEY"\n'
            )
            f.write(sc.get("toml_extra", ""))
        env.update({"CODEX_HOME": codex_home, "PROBE_API_KEY": "sk-probe-fake"})
        argv = [
            CODEX, "exec", "--skip-git-repo-check", "-s", "workspace-write",
            "-c", "check_for_update_on_startup=false", "-c", "sandbox_workspace_write.network_access=true",
            "--dangerously-bypass-hook-trust",
        ] + sc.get("args", [])
        argv.append("run the probe")
    if sc.get("interactive"):
        out = run_interactive(kind, argv, cwd, env)
    else:
        proc = subprocess.run(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=90)
        out = state["output"]
        if out is None:
            out = f"NO TOOL RESULT exit={proc.returncode}\n{proc.stdout[-800:]}\n{proc.stderr[-1500:]}"
    out = str(out).replace(root, "<root>")
    # Shorten PATH: macOS path_helper's system block and Codex's own entries.
    out = re.sub(r"/usr/local/bin:/System/Cryptexes.*?/pkg/env/global/bin:/opt/homebrew/bin", "<path_helper>", out)
    out = re.sub(r"<root>/codex-home/tmp/arg0[^:\n]*", "<codex-arg0>", out)
    out = re.sub(r"/[^:=\n]*/vendor/[^:\n]*/codex-path", "<codex-path>", out)
    out = out.replace(NODE_DIR, "<node>")
    out = re.sub(r"(?s)^Chunk ID:.*?Output:\n", "", out)
    print(f"=== {kind} {name} (SHELL={sc['shell']} files={','.join(sc['files']) or '-'})")
    print(out.strip())
    sys.stdout.flush()


def main():
    kind, work, names = sys.argv[1], sys.argv[2], sys.argv[3:]
    table = CLAUDE_SCENARIOS if kind == "claude" else CODEX_SCENARIOS
    server = ThreadingHTTPServer(("127.0.0.1", 0), Fake)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    for name in names or table:
        try:
            run(kind, name, table[name], work, server.server_address[1])
        except subprocess.TimeoutExpired:
            print(f"=== {kind} {name}\nTIMEOUT output={state['output']}")
    server.shutdown()


if __name__ == "__main__":
    main()
```
