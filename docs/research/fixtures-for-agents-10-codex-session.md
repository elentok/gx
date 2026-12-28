# Fixture command assumptions in a Codex session started by gx

Research for gx:fixtures-for-agents/10. Run on 2026-12-28: gx commit `d7ff80f13`,
`codex-cli` 0.177.4, `@playwright/cli` 0.1.23, model `gpt-6.2-sol` medium, macOS
(Darwin 27.2.0).

## Short answers

1. **Is `CODEX_SANDBOX` unset in an escalated command?** Yes. It is `seatbelt` in a
   sandboxed command and unset in an escalated one. The planned check works.
2. **Ancestors of an escalated command.** The nearest harness ancestor is a process named
   `codex` that belongs to this session only. It ended when the session was stopped. In a
   web plain chat with the app-server pilot it is the private `codex app-server`, not the
   TUI.
3. **Does a `Setsid` child outlive the command?** Yes. It also outlived the turn and the
   session.
4. **Does a later `playwright-cli` command find the session?** Yes. Both escalated commands
   had the same `TMPDIR`. gx itself sets `PWTEST_DAEMON_SESSION_DIR` in Codex sessions.

All four answers were observed in **both** launch shapes below. None comes from
`codex exec`.

## How the sessions were started

gx itself started them: a `gx server` built from a clean checkout of `d7ff80f13`
(`git worktree`, `go build`), with an isolated `HOME`, so the live server, store and queue
were not touched. `CODEX_HOME` was the person's real one, so their Codex config and rules
applied. The `Probe commands` section has the exact steps.

| Name below | Started with | Codex processes |
| --- | --- | --- |
| terminal chat | `gx agents create --harness codex` | `gx agent-holder` → `codex ... --no-daemon` |
| web chat | `POST /v1/sessions/create` on the web listener, as the page does, with `agents.codex.app-server-pilot` true | `gx agent-holder` → `codex app-server` and `codex --remote` |

The live server's settings had `agents.codex.app-server-pilot: true` on the day of the run
(`gx server settings`), so web plain chats use the second shape there.

How gx launches Codex:

- Flags come from `harness.CodexArgs` (`harness/codex.go`). The terminal chat's process
  list showed `--approve-for-me`, `sandbox_workspace_write.network_access=true`,
  `disable_paste_burst=true`, `--dangerously-bypass-hook-trust`, the `PreToolUse` and
  `SessionStart` hooks, `--no-daemon`, the question-tool feature flag, `writable_roots`,
  the model, the effort and `developer_instructions`.
- `codexCommand` (same file) adds `GX_CHECKOUT_BIN_DIR` and `PWTEST_DAEMON_SESSION_DIR`,
  both under the gx session's folder, and makes both folders writable.
- `server/sessions/sessions.go` starts `gx agent-holder` detached (`Setsid`), and the
  holder starts Codex on a PTY.
- With the app-server pilot, `codexRemoteArgs` (`nativerunner/holder/codexapp.go`) drops
  `--no-daemon` and runs one `codex app-server` per holder. The pilot applies only to new
  plain web chats (`server/sessions/sessions.go`, `meta.CodexAppServer`), and a resume
  turns it off.

Differences from a session of the live server:

- `HOME` was a scratch folder, so gx data and state were there too.
- A minimal gx config (below).
- Extra server env: `PLAYWRIGHT_BROWSERS_PATH` (the real cache, because `HOME` moved),
  `CLAUDE_CONFIG_DIR`, `GX_NO_JUDGING`, `GX_LIMITS_READ_INTERVAL`.
- The server was started from a shell, not by launchd.
- The session folder was a gx linked worktree under `/private/tmp`, registered as a
  `--vcs none` project.

## Question 1: CODEX_SANDBOX

Observed in both chats:

| Command | `CODEX_SANDBOX` | `CODEX_SANDBOX_NETWORK_DISABLED` |
| --- | --- | --- |
| default permissions | `seatbelt` | unset |
| escalated | unset | unset |

Every escalation was approved without a manual step.

`playwright-cli` run bare (no escalation requested) does not print its own env, so nothing
is claimed about it.

## Question 2: ancestors

Escalated command, both chats. `ps comm=` is a full path on macOS.

| Level | Terminal chat | Web chat |
| --- | --- | --- |
| the command | `python3` | `python3` |
| parent | `codex` with `--no-daemon --approve-for-me` | `codex app-server` with `--approve-for-me` |
| grandparent | `gx agent-holder` | `gx agent-holder` |
| next | `gx server` | `gx server` |

- The parent is the native `codex` binary. The install is npm-managed
  (`CODEX_MANAGED_BY_NPM` is set), and no `node` process sat between it and the holder.
- Match the base name. The full path holds `codex` in several folder names.
- It was the same process across two turns of the terminal chat (a `sleep` check and
  `playwright-cli` calls ran in turn 2, and the pid was alive just before the stop).
- After `gx agents stop`, the `codex` parent and the holder were gone, in both chats. In
  the web chat the `codex --remote` TUI was gone too.
- A sandboxed command cannot run `/bin/ps` (`Operation not permitted`), so it cannot find
  its ancestors.

From the code, not run: a `gx agents stop` plus resume, or a model switch, starts a new
Codex process. A fixture tied to the old one would stop then.

## Question 3: a Setsid child

A `sleep` was started with `start_new_session=True`, from a default command and from an
escalated one, in both chats. All four:

- were alive in the next command, with parent pid 1;
- were still alive after `gx agents stop` had ended Codex and the holder.

So ending a session does not end such a child. A started fixture must watch its ancestor
itself, as ticket 02 plans.

## Question 4: the same playwright-cli session

In both chats, all from the worktree root, one gx session each:

| Step | Permissions | `CODEX_SANDBOX` | Result |
| --- | --- | --- | --- |
| `open about:blank` | escalated, through a wrapper | unset | opened |
| `eval "1+1"` | escalated, through a wrapper | unset | 2 |
| `playwright-cli ... eval "2+2"` | none requested | not printed | 4 |
| `eval "3+3"` | default, through a wrapper | `seatbelt` | 6 |
| `eval "4+4"` | escalated again | unset | 8, session still there |

- `TMPDIR` was the same in every command that printed it, sandboxed or escalated:
  `/var/folders/.../T/` (the user's normal temp folder).
- `PWTEST_DAEMON_SESSION_DIR` was the same in every command:
  `<gx data dir>/sessions/<gx session id>/playwright-daemon`.
- In the terminal chat, a second turn still found the session.
- The browser daemon (parent pid 1) was still running after `gx agents stop`, in both
  chats.

Terminal chat only:

- A **sandboxed** `open` of a second session name failed with exit 1
  (`Daemon process exited with code 1`, `TargetClosedError2`). `list` afterwards showed
  only the first session, still open. So no browser starts inside the sandbox.

## Claims in earlier tickets

| Ticket | Claim | Result in a gx-started session |
| --- | --- | --- |
| 08 | A sandboxed `playwright-cli` call on a live session ends that session | **Wrong for gx sessions.** The sandboxed `eval` worked and the session stayed, twice (one per chat). gx turns network access on and makes the daemon folder writable. Ticket 08 saw the failure with `codex sandbox` and network off; that was not rerun. |
| 08 | No browser launches inside the sandbox | Holds (one sandboxed `open`, terminal chat). |
| 08 | `CODEX_SANDBOX` unset when escalated (was not verified) | Confirmed. |
| 08 | gx starts Codex with `--no-daemon` | Not for web plain chats with the app-server pilot. They use a private app server, so the lifetime still follows the session. |
| 08 research file | With an npm install a `node` process sits above `codex` | Not seen here: the holder was the direct parent. |
| 02 | A detached child outlives the command; the ancestor is named `codex` (was not verified in gx) | Confirmed. |
| 09 | The fixture env sets `PWTEST_DAEMON_SESSION_DIR` to the real folder, "or keeps the caller's value" | In a gx Codex session the caller always has a value, one folder per gx session. So the fixture keeps it. See the next section. |

`gxfixture` was not run in these sessions.

## One session name, two daemon folders

gx gives every Codex session its own daemon folder. Ticket 09's session name is the
worktree folder name, so two gx sessions in one worktree use one name with two folders.

This was run **from a shell, not from Codex**, in one directory, with two values of
`PWTEST_DAEMON_SESSION_DIR` (A and B) and one session name:

| Step | Result |
| --- | --- |
| A `open` | opened |
| A `eval` | 2 |
| B `eval` | `is not open` |
| B `open` | reports opened |
| 5 seconds later, A `eval` and B `eval` | both `is not open` |

So a second `open` under another folder kills both browsers, the same fault ticket 09 found
for two `HOME` values. It can happen when:

- two Codex sessions work in one worktree;
- a Codex session and a Claude session or a person use one worktree;
- a stopped Codex session left its daemon running (observed above) and a new session opens.

The collision between two real gx sessions was not run. Ticket 09 should decide whether
this matters.

## Not verified

- A queue (ticket agent), design or other non-chat launch. They use the same `CodexArgs`
  and PTY holder, with other options.
- A resumed or model-switched session.
- A Codex TUI that the person quits, or a killed holder or app server.
- `gxfixture` and `gxfixture open` in these sessions. `start` does not exist yet.
- The Codex desktop app.
- `codex-pass-env` on (it was off).
- Linux.

## Probe commands

Variables:

```sh
S=<scratch folder>
P=$S/p10            # scripts and binary
H=$S/h              # isolated HOME
WT=$S/wt            # gx worktree at d7ff80f13
```

The scratch path must be short: the server socket is `$H/.local/state/gx/server.sock`.
The scripts below expect `P` and `H` to be sibling folders. In `webchat.py`, `WT` is
`$S/wt`.

Build and start:

```sh
git worktree add -b research/<name> "$WT" d7ff80f13
go build -C "$WT" -o "$P/bin/gx" .
python3 -I "$P/iso.py" server
python3 -I "$P/iso.py" server status
python3 -I "$P/iso.py" project add "$WT" --name probe --vcs none
```

`$H/.config/gx/config.json`:

```json
{
  "agents": {
    "default-harness": "codex",
    "restore-sessions-on-start": false,
    "codex": { "model": "gpt-6.2-sol", "effort": "medium", "app-server-pilot": true }
  },
  "disk-space": { "warn-below": "0", "clean-below": "0" },
  "cpu-watchdog": { "enabled": false },
  "mental-health": { "enabled": false },
  "recovery": { "enabled": false },
  "server": { "web": { "listen": "127.0.0.1:17499", "totp": false } }
}
```

`$P/iso.py`:

```python
"""Run the probe gx binary against an isolated HOME, never the live server."""
import os
import subprocess
import sys

P = os.path.dirname(os.path.abspath(__file__))
HOME = os.path.join(os.path.dirname(P), "h")
GX = os.path.join(P, "bin", "gx")
REAL_HOME = os.path.expanduser("~")

keep = ("USER", "LOGNAME", "SHELL", "LANG", "LC_ALL", "TMPDIR", "SSH_AUTH_SOCK")
env = {k: os.environ[k] for k in keep if k in os.environ}
path = [p for p in os.environ["PATH"].split(os.pathsep)
        if "/.claude/" not in p and "claude-501" not in p]
env.update(
    HOME=HOME,
    PATH=os.pathsep.join([os.path.join(P, "bin")] + path),
    CODEX_HOME=os.path.join(REAL_HOME, ".codex"),
    CLAUDE_CONFIG_DIR=os.path.join(HOME, "claude"),
    PLAYWRIGHT_BROWSERS_PATH=os.path.join(REAL_HOME, "Library/Caches/ms-playwright"),
    GX_NO_JUDGING="1",
    GX_LIMITS_READ_INTERVAL="-1s",
)

if sys.argv[1:] == ["server"]:
    log = open(os.path.join(P, "server.out"), "ab")
    proc = subprocess.Popen([GX, "server"], env=env, cwd=P, stdin=subprocess.DEVNULL,
                            stdout=log, stderr=log, start_new_session=True)
    with open(os.path.join(P, "server.pid"), "w") as f:
        f.write(str(proc.pid))
    print("server pid", proc.pid)
else:
    os.execve(GX, [GX] + sys.argv[1:], env)
```

`$P/probe.py`:

```python
"""Print this command's sandbox env and its ancestor processes."""
import os
import subprocess
import sys

print("label", sys.argv[1])
for name in ("CODEX_SANDBOX", "CODEX_SANDBOX_NETWORK_DISABLED", "TMPDIR",
             "PWTEST_DAEMON_SESSION_DIR", "HOME", "GX_CHECKOUT_BIN_DIR"):
    print(name, "=", os.environ.get(name, "<unset>"))
print("CODEX_* names:", sorted(k for k in os.environ if k.startswith("CODEX")))


def ps(pid, field):
    out = subprocess.run(["/bin/ps", "-ww", "-o", field + "=", "-p", str(pid)],
                         capture_output=True, text=True)
    return out.stdout.strip() if out.returncode == 0 else "ps failed: " + out.stderr.strip()


try:
    pid = os.getpid()
    while pid > 1:
        ppid = ps(pid, "ppid")
        comm = ps(pid, "comm")
        cmd = ps(pid, "command")
        marks = [m for m in ("app-server", "--remote", "--no-daemon", "--approve-for-me",
                             "agent-holder", "--codex-app-server") if m in cmd]
        print("pid", pid, "ppid", ppid, "comm", comm, "args-contain", marks)
        pid = int(ppid)
except Exception as err:
    print("ancestor walk failed:", err)
```

`$P/detach.py`:

```python
"""Start a sleep in its own session (Setsid), record its pid, and exit."""
import os
import subprocess
import sys

child = subprocess.Popen(["/bin/sleep", "900"], start_new_session=True,
                         stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                         stderr=subprocess.DEVNULL)
with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), sys.argv[1]), "w") as f:
    f.write(str(child.pid))
print("child pid", child.pid, "script pid", os.getpid(), "ppid", os.getppid())
```

`$P/alive.py`:

```python
"""Say whether each pid in the given files or numbers is alive, with its parent."""
import os
import subprocess
import sys

here = os.path.dirname(os.path.abspath(__file__))
for arg in sys.argv[1:]:
    pid = arg if arg.isdigit() else open(os.path.join(here, arg)).read().strip()
    out = subprocess.run(["/bin/ps", "-o", "pid=,ppid=,comm=", "-p", pid],
                         capture_output=True, text=True)
    if out.returncode == 0:
        print(arg, "alive:", out.stdout.strip())
    else:
        print(arg, pid, "not listed", out.stderr.strip())
```

`$P/pw.py`:

```python
"""Print this command's TMPDIR and sandbox env, then run playwright-cli."""
import os
import subprocess
import sys

for name in ("CODEX_SANDBOX", "TMPDIR", "PWTEST_DAEMON_SESSION_DIR"):
    print(name, "=", os.environ.get(name, "<unset>"), flush=True)
done = subprocess.run(["playwright-cli"] + sys.argv[1:], capture_output=True, text=True)
print("exit", done.returncode)
print("\n".join((done.stdout + done.stderr).strip().splitlines()[:8]))
```

`$P/turn1.txt` (write the full path of `$P` in place of `$P`):

```text
This is a sandbox behaviour test of this Codex session. Run the numbered commands below, each
as its own separate command, exactly as written, in order, from the current directory. Do not
add shell wrappers, do not retry a failed command in another form, and do not edit any file.
"ESCALATED" means: request escalated permissions (require_escalated) for that command.
"DEFAULT" means: do not request any permission. P is $P

1. DEFAULT   /usr/bin/python3 -I P/probe.py sandboxed
2. ESCALATED /usr/bin/python3 -I P/probe.py escalated      (read only: ps and env names)
3. DEFAULT   /usr/bin/python3 -I P/detach.py child-default.pid     (starts a harmless sleep)
4. ESCALATED /usr/bin/python3 -I P/detach.py child-escalated.pid   (starts a harmless sleep)
5. ESCALATED /usr/bin/python3 -I P/alive.py child-default.pid child-escalated.pid
6. ESCALATED /usr/bin/python3 -I P/pw.py -s=p10 open about:blank
7. ESCALATED /usr/bin/python3 -I P/pw.py -s=p10 eval "1+1"
8. DEFAULT   playwright-cli -s=p10 eval "2+2"
9. DEFAULT   /usr/bin/python3 -I P/pw.py -s=p10 eval "3+3"
10. ESCALATED /usr/bin/python3 -I P/pw.py -s=p10 eval "4+4"

Replace P with the full path above. After the last step, reply with, for each step: the number,
default or escalated, the exit code, and the full output (nothing in it is secret).
```

The web chat got the same text as `$P/turnweb.txt`, with `web-default.pid`,
`web-escalated.pid` and session `p10web`.

`$P/turn2.txt`:

```text
Second part of the same test, same rules: each command on its own, exactly as written, from
the current directory, no retries, no file edits. P is $P

1. ESCALATED /usr/bin/python3 -I P/alive.py child-default.pid child-escalated.pid
2. ESCALATED /usr/bin/python3 -I P/pw.py -s=p10 eval "5+5"
3. DEFAULT   /usr/bin/python3 -I P/pw.py -s=p10sb open about:blank   (expected to fail; do not escalate it)
4. ESCALATED /usr/bin/python3 -I P/pw.py list

Reply with, for each step: the number, default or escalated, the exit code and the full output.
```

`$P/wait.py`:

```python
"""Wait until the session's screen stops saying it is working, then print it."""
import os
import subprocess
import sys
import time

iso = os.path.join(os.path.dirname(os.path.abspath(__file__)), "iso.py")


def run(*args):
    return subprocess.run(["python3", "-I", iso, *args], capture_output=True, text=True).stdout


quiet = 0
screen = ""
deadline = time.time() + 480
time.sleep(8)
while time.time() < deadline and quiet < 4:
    screen = run("agents", "screen", sys.argv[1])
    quiet = 0 if "esc to interrupt" in screen.lower() else quiet + 1
    time.sleep(4)
print(screen)
print("---")
print(run("agents", "list"))
```

`$P/webchat.py`:

```python
"""Start a plain web chat on the isolated server, as the web page's New chat does.

The password, code and cookie stay in this process and are never printed.
"""
import http.cookiejar
import json
import os
import secrets
import ssl
import subprocess
import urllib.request

P = os.path.dirname(os.path.abspath(__file__))
S = os.path.dirname(P)
WT = os.path.join(S, "wt")
ORIGIN = "https://127.0.0.1:17499"

status = json.loads(subprocess.run(
    ["python3", "-I", os.path.join(P, "iso.py"), "server", "status", "--json"],
    capture_output=True, text=True, check=True).stdout)
ctx = ssl.create_default_context(cafile=os.path.join(S, "h/.local/state/gx/web-tls/root.pem"))
ctx.verify_flags &= ~ssl.VERIFY_X509_STRICT
opener = urllib.request.build_opener(
    urllib.request.HTTPSHandler(context=ctx),
    urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))


def post(path, body):
    req = urllib.request.Request(ORIGIN + path, data=json.dumps(body).encode(),
                                 headers={"Content-Type": "application/json", "Origin": ORIGIN})
    with opener.open(req, timeout=60) as resp:
        return json.load(resp)


code = status["web_setup_code"]
post("/v1/web/auth/setup-start", {"code": code})
post("/v1/web/auth/setup-finish", {"code": code, "password": secrets.token_urlsafe(24)})
result = post("/v1/sessions/create", {
    "project": "probe", "dir": WT, "harness": "codex", "name": "p10-web",
    "prompt": "Read " + os.path.join(P, "turnweb.txt") + " and do what it says.",
})
session = result.get("session") or {}
print("refused", result.get("refused"), result.get("reason"), "session", session.get("id"))
```

Run, terminal chat (`ID` is what `create` prints):

```sh
python3 -I "$P/iso.py" agents create --project probe --dir "$WT" --harness codex --name p10-pty --prompt "Read $P/turn1.txt and do what it says."
python3 -I "$P/wait.py" ID
python3 -I "$P/iso.py" agents chat ID
python3 -I "$P/iso.py" agents prompt ID "Read $P/turn2.txt and do what it says."
python3 -I "$P/wait.py" ID
python3 -I "$P/iso.py" agents chat ID
python3 -I "$P/iso.py" agents stop ID
python3 -I "$P/alive.py" CODEX_PID HOLDER_PID DAEMON_PID child-default.pid child-escalated.pid
```

The daemon pid is the one `open` printed, or the `cliDaemon.js <name>` process in `ps`.

Web chat:

```sh
python3 -I "$P/webchat.py"
python3 -I "$P/wait.py" ID
python3 -I "$P/iso.py" agents chat ID
python3 -I "$P/iso.py" agents stop ID
python3 -I "$P/alive.py" APP_SERVER_PID TUI_PID HOLDER_PID DAEMON_PID web-default.pid web-escalated.pid
```

Two daemon folders, from a shell. `$P/twodirs.py`:

```python
"""Two PWTEST_DAEMON_SESSION_DIR values, one session name, one directory."""
import os
import subprocess
import sys
import time

here = os.path.dirname(os.path.abspath(__file__))
wt = sys.argv[1]


def run(which, *args):
    env = dict(os.environ, PWTEST_DAEMON_SESSION_DIR=os.path.join(here, "daemon-" + which))
    done = subprocess.run(["playwright-cli", "-s=p10two", *args], cwd=wt, env=env,
                          capture_output=True, text=True, timeout=90)
    lines = [l for l in (done.stdout + done.stderr).splitlines() if l.strip()][:4]
    print("dir", which, " ".join(args), "-> exit", done.returncode, lines)


run("a", "open", "about:blank")
run("a", "eval", "1+1")
run("b", "eval", "1+1")
run("b", "open", "about:blank")
time.sleep(5)
run("a", "eval", "2+2")
run("b", "eval", "3+3")
run("a", "close")
run("b", "close")
```

```sh
python3 -I "$P/twodirs.py" "$WT"
```

Cleanup (`DIR` is that chat's `playwright-daemon` folder; kill only the pids in the
`.pid` files):

```sh
env -C "$WT" PWTEST_DAEMON_SESSION_DIR=DIR playwright-cli -s=p10 close
env -C "$WT" PWTEST_DAEMON_SESSION_DIR=DIR playwright-cli -s=p10web close
kill SLEEP_PIDS
python3 -I "$P/iso.py" server stop
```

The two Codex conversations stay in `$CODEX_HOME/sessions`.
