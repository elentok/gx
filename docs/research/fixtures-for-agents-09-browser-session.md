# Why `gxfixture open` leaves no usable browser session

Research for gx ticket `gx:fixtures-for-agents/09`. Read and run at commit `d7ff80f13`, with
`@playwright/cli` 0.1.23, on macOS, in a Claude session, on 2026-12-28.

## Short answer

- A fixture env changes `HOME`. `playwright-cli` keeps its session list under `HOME`, but it names
  the daemon's socket without `HOME`.
- So the same session name in the same worktree gives **two session lists and one socket**.
- A command with the other `HOME` says `The browser '...' is not open`.
- An `open` with the other `HOME` starts a second daemon on the same socket. The two daemons then
  shut each other down within about one second. `open` has already passed its first step, so a later
  step fails.
- Recommended fix: the fixture env also keeps the `playwright-cli` session list under the real home.
  Then the skills stop teaching `source` before browser commands.

## How playwright-cli keys a session

All paths are under `@playwright/cli/node_modules/playwright-core/lib/`.

| Thing | Built from | Source |
| --- | --- | --- |
| Workspace | the nearest folder, from the current one upward (10 levels), that holds `.playwright/` | `tools/cli-client/registry.js`, `findWorkspaceDir` |
| Session list (`<name>.session` files) | `$HOME/Library/Caches/ms-playwright/daemon/<sha1(workspace)>/` on macOS | `registry.js`, `computeBaseDaemonDir`, `createClientInfo` |
| Session name | `-s`, else `PLAYWRIGHT_CLI_SESSION`, else `default` | `registry.js`, `resolveSessionName` |
| Daemon socket | the temp dir (`TMPDIR`, or `XDG_RUNTIME_DIR`), the user name, `<sha1(workspace)>-<name>`. **Not `HOME`.** | `coreBundle.js`, `daemonSocketPath`, `makeSocketPath` |

What follows from this:

- `open` stops an old daemon only when it is in its own session list (`program.js`, `startSession`).
- A new daemon removes an existing socket file and listens on the same path (`coreBundle.js`,
  `startCliDaemonServer`).
- A daemon checks its socket every second. When the file is replaced or gone, it exits
  (`monitorSocketPath`). On exit it removes the socket path, which may now belong to the other daemon
  (`deleteSessionFile`).
- A client that cannot connect removes the socket file too (`tools/cli-client/session.js`,
  `_connect`).

`PWTEST_DAEMON_SESSION_DIR` replaces the session list folder (`computeBaseDaemonDir`). It is an
internal test variable. It is not in `--help` or in the CLI's skill files.

## Why the browser was not open in the three sessions

The fixture env sets `HOME` to the fixture's home (`testutil/gxfixture/env.go`, `isolatedEnv`;
`output/output.go`, `ShellEnv`). Each Bash call is a new shell, so only the calls that ran `source`
had that `HOME`.

### Session 26addb39 (12a1, three sub-agents, one after another)

| Sub-agent | What happened | Cause |
| --- | --- | --- |
| `abd1ebed` | `source fx.env; gxfixture open` worked. The next `playwright-cli` calls had no `source` and said "not open". | (a) |
| `a7022699` | The same, after a sourced `open`. Sourcing in each call then worked. At the end it ran `close` **without** `source`, with output sent to `/dev/null`, so the fixture-`HOME` daemon stayed alive after `stop`. | (a) |
| `a5621d64` | `gxfixture open 3648` (no `source`) failed with `run-code failed ... is not open`. A manual `playwright-cli open` and a second `gxfixture open` worked. | (d): the daemon left by `a7022699` held the socket |

### Session 50416abb (40e21)

1. `gxfixture open design-model-tiers` with a clean env: worked. The browser was never closed.
2. `gxfixture stop 11775`, then a new fixture `model-switch` with `--env`.
3. `source fx2.env && ... && gxfixture open model-switch`: `goto failed ... is not open`.
4. A manual `playwright-cli open` (clean env, a new daemon), then `source fx2.env && gxfixture open`
   in the same line: the same failure.
5. `gxfixture open model-switch` with a clean env: worked.

### Session ed0ddc9e (40e21)

No browser command failed. The only "is not open" matches are skill text that the session read.

### The options in the ticket

- (a) `HOME` changed: **yes**. It is the root cause of every real failure.
- (b) another directory or session name: **not in these sessions**. It is a real trap: from outside
  the worktree the session is not found. From a subfolder such as `webui/` it is found.
- (c) `gx mock shot` or `playwright-cli` before `open`: **no**.
- (d) the daemon failed or died: **yes, as a result of (a)**.

## Why open itself failed after a fixture was stopped

- (a) `open` exited 0 and left no browser: **partly**. The `open about:blank` step exits 0, and the
  daemon dies about one second later.
- (b) a stale daemon or env was reused: **yes**. The stopped fixture's browser session was still
  running with the real `HOME`. The new `open` ran with a fixture `HOME`, did not see that session,
  and started a second daemon on its socket.
- (c) another command's error: **no**. The output starts with `gxfixture: goto failed`.

`gxfixture stop` does not close the browser. A session still answered on the old page after its
fixture stopped.

## Where the fix goes

Both: code and guidance.

### Code

1. **The fixture env keeps the real session list.** Add `PWTEST_DAEMON_SESSION_DIR` to `cliEnv` in
   `isolatedEnv`, next to `PLAYWRIGHT_BROWSERS_PATH`, which solves the same `HOME` problem. Value:
   the caller's own value, else `<real home>/Library/Caches/ms-playwright/daemon` (Linux:
   `~/.cache/ms-playwright/daemon`). This covers `source`, `eval "$(... env ...)"` and
   `gxfixture gx`.
2. **`gxfixture stop` closes the browser of the fixture it stops.** It asks the worktree's session
   for `location.origin` and runs `close` only when that is the fixture's `web_url`. A browser that
   already moved to another fixture stays open. A failure here never fails `stop`.
3. **No change to the steps of `open`, and no retry.**

Tried: with the variable set, `open` from a sourced env replaced a running clean-env session, and
commands with and without the env then read the same page.

### How an Agent keeps driving the browser

- Run `go run ./testutil/gxfixture open <scenario|pid>` from the worktree root.
- Then run `playwright-cli -s=<browser_session> <command>` from any folder inside the worktree. No
  env is needed. `<browser_session>` is the worktree folder name, as `open` prints it.
- A **second fixture**: `open` it. The one browser of the worktree is replaced by a new one, signed
  in to the second fixture. Old element refs are gone. The first fixture keeps running.
- A **stopped fixture**: `stop` closes the browser if it still shows that fixture.
- "Not open" later (a headless browser shuts down after one hour with no command): run `open` again.

### Guidance

- `gx-ui-check/SKILL.md`, section 2: replace "With the `--env` output sourced" with the three rules
  above. Use the page URLs that the fixture printed, not `$GXF_PAGE_*`.
- `SKILL.md` gotchas and `FIXTURE.md`: write `-s=<browser_session>` instead of
  `$GXF_BROWSER_SESSION`. Keep `eval "$(... env <pid> --show-secrets)"` only for a hand-set cookie
  (ticket 05).
- `FIXTURE.md`, `browser_session`: add "one browser per worktree; run `open` again to switch".
- `MOCK-TERMINAL.md`: step 2 and step 3 already agree. No change needed.
- `MOCK-CHECK.md`: no change. `gx tickets mock check` uses its own session names
  (`mockcapture/openstate.go`, `preflight.go`).

### Options not chosen

- **Only guidance** ("never source before `playwright-cli`"): the failure is silent until a later
  command, and it happened in two of the three sessions.
- **`open` sets `HOME` itself**: fixes `open`, not the commands after it.
- **A symlink from the fixture home to the real session folder**: no internal variable, but a fixture
  that cleans its own home could then reach real files.
- **One session name per fixture**: two browsers side by side, but it does not fix the `HOME` split,
  and the name changes at each start.
- **A retry in `open`**: hides the fault. With fix 1 the fixture env no longer creates rival daemons.

## Not verified

- Codex: nothing was run there. The socket path depends on `TMPDIR`. If Codex gives each command a
  different `TMPDIR`, the saved socket path still points to the daemon, but this was not tried.
- Newer `@playwright/cli` versions (the CLI reports 0.1.27 as available). The fix relies on an
  internal variable, so check it after an upgrade.
- Linux.
- The `stop` change. Only its two parts were run: `eval "location.origin"` answered after the
  fixture had stopped, and `close` closed the session.
- Two agents in one worktree at the same time share one browser. This was not in the evidence.

## Probe commands

`$W` is a new worktree of the repo at `d7ff80f13`. `$S` is a scratch folder. `$GX` is an installed
`gx` binary (used so that no web build is needed). `<name>` is the folder name of `$W`.

The two-daemon fault without a fixture, run in `$W`:

```bash
mkdir -p "$S/home"
playwright-cli -s=probe open about:blank
env HOME="$S/home" PLAYWRIGHT_BROWSERS_PATH="$HOME/Library/Caches/ms-playwright" playwright-cli -s=probe snapshot
# -> The browser 'probe' is not open
env HOME="$S/home" PLAYWRIGHT_BROWSERS_PATH="$HOME/Library/Caches/ms-playwright" playwright-cli -s=probe open about:blank; playwright-cli -s=probe eval "1+1"; sleep 3; env HOME="$S/home" playwright-cli -s=probe eval "1+1"; playwright-cli -s=probe eval "1+1"
# -> the second open works, the first eval answers, then both say "not open"
```

`$S/in-env.sh`:

```bash
#!/usr/bin/env bash
# usage: in-env.sh <pid> <command...>  — run a command with a fixture's env; prints no env value.
pid=$1
shift
eval "$(go run ./testutil/gxfixture env "$pid")" || exit 1
"$@"
```

`$S/in-env-fixed.sh`:

```bash
#!/usr/bin/env bash
# usage: in-env-fixed.sh <pid> <command...>  — fixture env, plus the candidate fix:
# keep playwright-cli's session registry under the caller's HOME.
pid=$1
shift
daemons="$HOME/Library/Caches/ms-playwright/daemon"
eval "$(go run ./testutil/gxfixture env "$pid")" || exit 1
export PWTEST_DAEMON_SESSION_DIR="$daemons"
"$@"
```

The fault with a fixture, run in `$W`. The first command runs in the background. `$PID` is the `pid`
that `open` prints.

```bash
go run ./testutil/gxfixture --gx "$GX" ready > "$S/fx1.json"
until [ -s "$S/fx1.json" ]; do sleep 3; done; go run ./testutil/gxfixture open ready
playwright-cli -s=<name> eval "location.pathname"
bash "$S/in-env.sh" $PID playwright-cli -s=<name> eval "location.pathname"   # not open
bash "$S/in-env.sh" $PID go run ./testutil/gxfixture open $PID               # run-code failed, not open
bash "$S/in-env.sh" $PID go run ./testutil/gxfixture open $PID               # works: no daemon is left
go run ./testutil/gxfixture stop $PID
sleep 6; playwright-cli list    # the fixture-HOME daemon is alive but not listed
```

A leftover daemon breaks the next `open`, then the fix. `$PID2` is the second fixture's pid. The
first command runs in the background.

```bash
go run ./testutil/gxfixture --gx "$GX" ready > "$S/fx2.json"
until [ -s "$S/fx2.json" ]; do sleep 3; done; go run ./testutil/gxfixture open ready; go run ./testutil/gxfixture open ready
# -> the first open fails with "goto failed ... not open", the second works
bash "$S/in-env-fixed.sh" $PID2 go run ./testutil/gxfixture open $PID2
sleep 3; playwright-cli -s=<name> --raw eval "location.origin"
bash "$S/in-env-fixed.sh" $PID2 playwright-cli -s=<name> --raw eval "location.origin"
(cd webui && playwright-cli -s=<name> --raw eval "location.origin")     # found
(cd "$S" && playwright-cli -s=<name> --raw eval "location.origin")      # not open
go run ./testutil/gxfixture stop $PID2
sleep 6; playwright-cli list                                            # the session is still open
playwright-cli -s=<name> --raw eval "location.origin"                   # still answers
playwright-cli -s=<name> close
```

The session facts come from the Claude transcripts of the three sessions, read with small scripts
that list each browser command, its time and its result.
