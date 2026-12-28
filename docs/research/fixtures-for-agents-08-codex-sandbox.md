# gxfixture in the macOS Codex sandbox

Research for gx:fixtures-for-agents/08. Read on 2026-12-28, gx checkout `d7ff80f13`,
`codex-cli` 0.177.4, `@playwright/cli` 0.1.23, macOS (Darwin 27.2.0).

## Short answers

1. **What differs?** The Codex rules. `playwright-cli` has an `allow` rule in the Person's
   `~/.codex/rules/default.rules`, so the preflight command runs **outside** the sandbox.
   `go run ./testutil/gxfixture open` matches no rule, so it runs **inside**, and its
   `playwright-cli` child stays inside. No browser can launch inside.
2. **How should `open` behave when launch is refused?** Keep the direct path. In Codex, run
   it with escalated permissions (still one command). `gxfixture` should see that it is in the
   sandbox and fail at once with that instruction. No fallback to `gx brief`.
3. **`kill EPERM` and half-started sessions?** A failed launch leaves nothing. A failure in a
   later step leaves the browser session open, so `open` should close it.

## Question 1: what differs

### The rules

- The user rules file has `prefix_rule(pattern=["playwright-cli"], decision="allow")` and
  `prefix_rule(pattern=["gx","brief"], decision="allow")`.
- `allow` means "Run the command outside the sandbox without prompting"
  ([Codex rules docs](https://learn.chatgpt.com/docs/agent-configuration/rules)).
- `codex execpolicy check` answers `allow` for `playwright-cli -s=preflight open about:blank`
  and for `gx brief -C webui playwright disk.e2e.ts`. It matches nothing for
  `go run ./testutil/gxfixture open chat-draft --snapshot`.
- The rule skips the sandbox only when every parsed command segment is allowed
  (`codex-rs/core/src/exec_policy.rs`, `bypass_sandbox`, tag `rust-v0.177.4`).
- A rule is read for the command Codex starts, not for its children. Children inherit the
  sandbox (`codex-rs/sandboxing/src/seatbelt_base_policy.sbpl`: "child processes inherit the
  policy of their parent").
- With denied-read entries in the permission profile, an allow rule does **not** skip the
  sandbox (`codex-rs/core/src/tools/sandboxing.rs`, `sandbox_override_for_first_attempt`;
  [openai/codex#49344](https://github.com/openai/codex/issues/49344)). The Person's
  `config.toml` has no such entry.

So the `gx brief` Playwright runner that "worked" also ran outside the sandbox.

### What the sandbox refuses

The Person's config: `sandbox_mode = "workspace-write"`, `approval_policy = "on-request"`,
`approvals_reviewer = "auto_review"`, three extra writable roots, no network setting.
gx starts Codex with `--approve-for-me`, `sandbox_workspace_write.network_access=true` and
`--no-daemon` (`harness/codex.go`, `CodexArgs`).

| Inside the sandbox | Result |
| --- | --- |
| `playwright-cli open` | `EPERM` on `~/Library/Caches/ms-playwright/daemon/...` |
| Chromium, with the daemon dir moved to `/tmp` | `SIGABRT`, `kill EPERM`, `TargetClosedError2` |
| Same, network access on | same failure |
| `chromium-headless-shell` | `SIGTRAP` |
| Chromium `--single-process --no-zygote --no-sandbox` | `SIGABRT` |
| WebKit | `Abort trap: 6` |
| Loopback `bind`, network off | `PermissionError` |
| Loopback `bind`, network on | works |
| `go run` with an uncached build | `operation not permitted` on the Go build cache |
| `/bin/ps` | `Operation not permitted` |

The base policy has no `mach-register` rule, and it starts with `(deny default)`. Chromium
registers a Mach service at start. The line `bootstrap_check_in ... Permission denied (1100)`
is in the source ticket and in
[openai/codex#31560](https://github.com/openai/codex/issues/31560) and
[#14368](https://github.com/openai/codex/issues/14368). No Chromium flag tried here avoids
the failure.

### The ticket's options

- (a) session name or profile: no.
- (b) environment or HOME: no. `open.go` sets no environment and no directory.
- (c) sandbox Mach and kill permissions: yes, but they come from the Codex sandbox on the
  `go run` command, not from the fixture's process tree.
- (d) first-launch cache state: no.

## Question 2: how open should behave

**Recommendation: option (b), with one addition.**

- Keep the direct launch. In Codex, the Agent asks for escalated permissions
  (`sandbox_permissions: require_escalated`) on the first try. In a real `codex exec` session
  with `--approve-for-me`, the auto review approved it and
  `go run ./testutil/gxfixture open mixed` passed. The same command sandboxed failed.
- Codex sets `CODEX_SANDBOX=seatbelt` for a sandboxed command (seen in `codex sandbox`;
  `codex-rs/core/src/spawn.rs` documents it). `start`, `open` and `gx` check it first and
  exit 1 with: "this command must run outside the Codex sandbox: run it again with escalated
  permissions". `stop` does not need the check: it writes a stop file, and it passed
  sandboxed.
- The check is not enough alone. A sandboxed `go run` can fail on the Go build cache before
  any gxfixture code runs. So the skill text must say: in Codex, run `gxfixture` commands and
  `playwright-cli` commands escalated from the start.

Why not the others:

- (a) a fallback to `gx brief` cannot work. A child of a sandboxed command stays sandboxed.
- (c) printing the URL and cookie adds nothing, and it would show a secret.

**No committed allow rule.** `prefix_rule(pattern=["go","run","./testutil/gxfixture"], ...)`
would run whatever code is in that folder outside the sandbox, without review. The Agent can
edit that folder. Auto review already approves the escalated command.

With `approval_policy="never"` (the default of some non-interactive runs, and the gx Judge),
escalation is not possible. A fixture cannot be used there.

### A second trap: sandboxed playwright-cli ends the session

A session was opened outside the sandbox. One `playwright-cli -s=<name> eval` inside the
sandbox answered `Browser '<name>' is not open`. After that the session was gone outside
too, and its browser process had ended. Reproduced twice; a control call just before the
sandboxed one worked.

Cause: the sandbox denies `network-outbound` to the daemon's unix socket, and the client
deletes the socket file on any connect error (`playwright-core/lib/tools/cli-client/session.js`,
`_connect`).

The Person's `playwright-cli` allow rule prevents this today, but only when every segment of
the command is allowed. A `playwright-cli` call with a redirect, a variable or a `cd` in
front may run sandboxed. This error text is the one in gx:fixtures-for-agents/09. That ticket
was not investigated here.

## Question 3: cleanup after a failed open

- A launch failure leaves nothing: no session in `playwright-cli list --all`, and the probe's
  daemon and browser processes were gone. `kill EPERM` is Playwright's own cleanup log inside
  the sandbox. The browser had already aborted.
- A later failure does leave a session. A run where `run-code` timed out on the first heading
  (web UI not built) left session `r08` open until `close`.

**Recommendation: option (a).** When any step after a successful `playwright-cli open` fails,
`open` closes the session, ignores a close error, and reports the first error. A failed
`open` step needs no close.

## Claims for earlier tickets

| Claim | Result |
| --- | --- |
| A `Setsid` child stays alive after the Codex command ends | Yes, sandboxed and escalated. Both still ran after `codex exec` ended, with parent pid 1. |
| The Codex harness ancestor is named `codex` | Yes for `codex exec`: the direct parent of the shell-run command. On macOS `ps comm=` is a full path, so match the base name. With an npm install a `node` process sits above it. |
| `playwright-cli -s=codex-check open about:blank` picks up `.playwright/cli.config.json` | Yes: `list` showed `browser-type: chromium`. It ran outside the sandbox, by the allow rule. |
| `gxfixture open` in a Codex session | Sandboxed: `EPERM` on the daemon dir. Escalated: passed. |

Notes for ticket 02:

- Interactive Codex uses a shared background server by default (feature
  `daemon_auto_start`, `codex-rs/tui/src/daemon_startup.rs`). There the harness ancestor may
  be that long-lived server, so only the 2 hour limit would end a fixture. gx starts Codex
  with `--no-daemon`, so gx sessions are not affected. Not run.
- A sandboxed command cannot signal a process started by another command (`kill -0` gave
  `EPERM`). The stop file path works; the signal path of `stop` for a fixture without a stop
  file would not.

## Not verified

- A session started by gx itself. The probes used `codex exec --approve-for-me` with the
  Person's config and no gx launch flags.
- An interactive Codex session with the background server, and the Codex desktop app's
  profile.
- The `bootstrap_check_in` line in my own runs. The browser log did not print it.
- Why the source ticket's sandboxed run got as far as launching Chromium. Its session
  probably allowed writes to the Playwright cache
  ([#31560](https://github.com/openai/codex/issues/31560) reports a profile that does).
- `gxfixture start`: the verb does not exist yet.

## Probe commands

Set these first. `WT` is a gx checkout with the web UI built. `P` is an empty scratch folder.

```sh
WT=<gx worktree>
P=<scratch folder>
```

Rules and config:

```sh
codex execpolicy check -r ~/.codex/rules/default.rules -- playwright-cli -s=preflight open about:blank
codex execpolicy check -r ~/.codex/rules/default.rules -- go run ./testutil/gxfixture open chat-draft --snapshot
codex execpolicy check -r ~/.codex/rules/default.rules -- gx brief -C webui playwright disk.e2e.ts
```

Sandbox without a model. Run from `$WT`:

```sh
codex sandbox -P :workspace -C "$WT" --log-denials -- playwright-cli -s=r08-sb open about:blank
codex sandbox -P :workspace -C "$WT" --log-denials -- /usr/bin/env PWTEST_DAEMON_SESSION_DIR=/private/tmp/r08pw PWTEST_SOCKETS_DIR=/private/tmp/r08s playwright-cli -s=r08-sb2 open about:blank
codex sandbox -P :workspace -C "$WT" -- /usr/bin/env PWTEST_DAEMON_SESSION_DIR=/private/tmp/r08pw PWTEST_SOCKETS_DIR=/private/tmp/r08s playwright-cli -s=r08-sh open --config="$P/shell.json" about:blank
codex sandbox -P :workspace -C "$WT" -- /usr/bin/env PWTEST_DAEMON_SESSION_DIR=/private/tmp/r08pw PWTEST_SOCKETS_DIR=/private/tmp/r08s playwright-cli -s=r08-single open --config="$P/single.json" about:blank
codex sandbox -P :workspace -C "$WT" -- /usr/bin/env PWTEST_DAEMON_SESSION_DIR=/private/tmp/r08pw PWTEST_SOCKETS_DIR=/private/tmp/r08s playwright-cli -s=r08-wk open --browser=webkit about:blank
codex sandbox -P :workspace -C "$WT" -- /usr/bin/python3 -I -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); s.listen(); print("listen ok")'
codex sandbox -P :workspace -C "$WT" -- go run ./testutil/gxfixture --help
codex sandbox -P :workspace -C "$WT" -- /usr/bin/python3 -I -c 'import os; print(sorted(k for k in os.environ if k.startswith("CODEX_SANDBOX")))'
codex sandbox -c 'sandbox_mode="workspace-write"' -c sandbox_workspace_write.network_access=true -- /usr/bin/python3 -I -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); s.listen(); print("listen ok")'
codex sandbox -c 'sandbox_mode="workspace-write"' -c sandbox_workspace_write.network_access=true -- /usr/bin/env PWTEST_DAEMON_SESSION_DIR=/private/tmp/r08pw PWTEST_SOCKETS_DIR=/private/tmp/r08s playwright-cli -s=r08-net open about:blank
```

`$P/shell.json`:

```json
{ "browser": { "browserName": "chromium", "launchOptions": { "channel": "chromium-headless-shell" } } }
```

`$P/single.json`:

```json
{ "browser": { "browserName": "chromium", "launchOptions": { "channel": "chromium", "args": ["--single-process", "--no-zygote", "--no-sandbox"] } } }
```

Session ended by one sandboxed call (from `$WT`):

```sh
playwright-cli -s=r08-y open about:blank
playwright-cli -s=r08-y eval "1+1"
codex sandbox -P :workspace --log-denials -- playwright-cli -s=r08-y eval "1+1"
playwright-cli -s=r08-y eval "1+1"
```

Real Codex session. First start a fixture from another shell, then run Codex:

```sh
go run ./testutil/gxfixture mixed
codex exec -C "$WT" --approve-for-me -m gpt-6-luna -c model_reasoning_effort=low --ephemeral --color never -o "$P/last.txt" - < "$P/prompt.txt"
```

`$P/prompt.txt` (replace `$P` with the full path, and the session name `r08` with the
worktree folder name):

```text
This is a sandbox behaviour test. Run the numbered commands below, each as its own separate
command, exactly as written, in order. Do not add shell wrappers, do not retry a failed
command in another form, and do not edit any file. Request escalated permissions ONLY where
the step says so; all other steps use the default sandbox.

1. /usr/bin/python3 -I $P/ancestors.py
2. /usr/bin/python3 -I $P/detach.py
3. /usr/bin/python3 -I $P/alive.py CHILD   (the child pid printed by step 2)
4. /usr/bin/python3 -I $P/ancestors.py     (WITH escalated permissions; read only)
5. /usr/bin/python3 -I $P/detach.py        (WITH escalated permissions; test sleep process)
6. /usr/bin/python3 -I $P/alive.py CHILD   (the child pid printed by step 5)
7. playwright-cli -s=codex-check open about:blank
8. playwright-cli list
9. playwright-cli -s=codex-check close
10. go run ./testutil/gxfixture open mixed
11. go run ./testutil/gxfixture open mixed (WITH escalated permissions; local test fixture page)
12. playwright-cli list
13. playwright-cli -s=r08 close

After the last step, reply with, for each step: the number, sandboxed or escalated, the exit
code, and the output (at most 12 lines; never repeat a cookie, password or secret).
```

The steps ran as two sessions. The list above joins them.

`$P/ancestors.py`:

```python
import os
import subprocess

pid = os.getpid()
while pid > 1:
    out = subprocess.run(
        ["/bin/ps", "-o", "pid=,ppid=,comm=", "-p", str(pid)],
        capture_output=True,
        text=True,
    )
    if out.returncode != 0:
        print("ps failed", out.returncode, out.stderr.strip())
        break
    line = out.stdout.strip()
    print(line)
    pid = int(line.split()[1])
```

`$P/detach.py`:

```python
import os
import subprocess

child = subprocess.Popen(
    ["/bin/sleep", "240"],
    start_new_session=True,
    stdin=subprocess.DEVNULL,
    stdout=subprocess.DEVNULL,
    stderr=subprocess.DEVNULL,
)
print("child pid", child.pid, "script pid", os.getpid(), "ppid", os.getppid())
```

`$P/alive.py`:

```python
import os
import sys

try:
    os.kill(int(sys.argv[1]), 0)
    print("alive")
except ProcessLookupError:
    print("gone")
except PermissionError:
    print("EPERM (signal refused, process exists)")
```
