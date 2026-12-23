# better-mocks2/21: Does the running gx server find the screen check's tools?

Probed on 2026-12-23 on the running server (macOS, started 2026-12-22). Source read at commit
`acaefa966`. The server was not stopped, restarted or signalled.

## Answer

- **Yes.** `playwright-cli`, `go`, `node` and `pnpm` all resolve on the running server's `PATH`.
  `make` and `git` do too. No `PATH` change is needed on this machine.
- A headless browser also opened and closed with only `HOME` and that `PATH` in the environment.
- The browser that opened is the installed **Google Chrome**, not Playwright's Chromium.
- The `PATH` is a **copy taken at `gx server install` time**, not the user's current shell `PATH`. It
  can go stale, so the screen check still needs its "missing tool" message.

This settles claim C35 for this machine and this server: verified.

## How the server is started

- It is the launchd user agent `com.elentok.gx.server`: parent pid 1, program `$HOME/go/bin/gx server`
  (`launchctl list`, `ps`).
- `gx server install` writes the plist. It copies one variable from the installing shell, `PATH`, plus
  `XDG_STATE_HOME` derived from the state dir (`cmd/serverctl/server_launchd.go`: `launchdEnvKeys`,
  `plist`). launchd's own default `PATH` would not find these tools.
- The running process's `PATH` matches the plist's `PATH`. The plist file is dated Nov 25, so the value
  is about four weeks older than the running process.
- Without an installed agent, `gx server start` (and the TUI's start) launches a detached child with
  the caller's whole environment (`cmd/serverctl/server.go`: `serverSpawn`, `spawnDetached`;
  `serverenv.go`: `serverSpawnEnv`).

## The server's PATH and what it resolves

Relevant entries, in order (`$HOME` replaces the home directory):

```
$HOME/go/bin
$HOME/.local/share/fnm/aliases/default/bin
$HOME/.local/bin
... (tool and script directories)
/opt/homebrew/bin
... (system directories)
```

| Tool | Resolves to | Version under that PATH |
| --- | --- | --- |
| `playwright-cli` | `$HOME/.local/share/fnm/aliases/default/bin/playwright-cli` | 0.1.23 |
| `node` | `$HOME/.local/share/fnm/aliases/default/bin/node` | v24.22.2 |
| `go` | `/opt/homebrew/bin/go` | 1.27.4 (`go.mod` asks 1.27.3) |
| `pnpm` | `/opt/homebrew/bin/pnpm` | 12.21.0; 12.8.1 inside `webui/` (its `packageManager` pin) |
| `make` | `/usr/bin/make` | not checked |
| `git` | `/opt/homebrew/bin/git` | not checked |

- Some entries no longer exist on disk, among them an fnm per-shell directory
  (`$HOME/.local/state/fnm_multishells/<id>/bin`). This shows that the value is a snapshot of one
  interactive shell. It does no harm now, because `fnm/aliases/default/bin` comes earlier.
- **Risk:** `playwright-cli` is a global npm package of one Node version
  (`fnm/node-versions/v24.22.2/installation/lib/node_modules/@playwright/cli`). The `default` alias
  points there. Changing the fnm default to a Node without that package would make it disappear.
  This is read from the directory layout; the change itself was not tried.
- The server's environment has no variable whose name starts with `PLAYWRIGHT`, `PNPM`, `NODE`, `GO`,
  `FNM` or `COREPACK` (names only were checked).
- `gx config show` has no `PATH=` row, so no `agents.env` entry changes `PATH` here.

## Restarts and the environment

From source, not tried live:

| How it starts again | PATH it gets |
| --- | --- |
| Login, reboot, crash (`KeepAlive`) | the plist's (crash: the loaded job's) |
| `gx server restart` from any shell, agent installed | the plist's: `Stop`, then `Start` kickstarts or reloads the plist on disk |
| Web UI restart | same. `server/lifecycle/restart.go` `spawnRestart` runs `gx server restart --continue` with the server's env |
| `Start` when launchd reports a refused spawn | **the caller's**: `Start` falls back to `Install`, which rewrites the plist |
| `gx server install` | **the caller's**, written to the plist |
| No agent installed: `gx server start` or `restart` from a shell | that shell's whole env |
| No agent installed: web UI restart | the old server's env, passed on |

- So a new shell `PATH` does not reach an installed server through `gx server restart`. Run
  `gx server install` from a shell that has the right `PATH`.
- `make install` only builds and installs the binary (`Makefile`). It does not rewrite the plist.

## How gx finds tools for what it starts

- The server keeps its environment as `server.Config.Env` and looks programs up over that `PATH` with
  `brief.LookPath(env, name)` (`brief/pathenv`). Examples: the Dev build's `make` and `go`
  (`server/devbuild/devbuild.go`, `target.go`), and the `node` check on every snapshot
  (`server/rootroutes.go`).
- For agents, the launch environment is the server env plus the global and per-project `agents.env`
  rows (`server/projects/launchenv.go`: `LaunchEnv`; `config/agentenv`). A `PATH` row there wins, and
  `${PATH}` expands. The harness lookup uses that `PATH` (`server/harness/harnesspath.go`).
- `mockcapture/runner.go` calls `exec.Command("playwright-cli", ...)` and then sets `cmd.Env`. Go
  searches the **process** `PATH` for the name, not `cmd.Env`'s. `devbuild.go` has a comment about
  this same trap. Today both are the same `PATH` in the server, so it works; it would ignore a `PATH`
  from `agents.env`.

## What the screen check should do

No tool is missing, so this is design advice for the build, not a repair.

1. **Run the server's check under the project's launch environment** (`LaunchEnv(project)`), not the
   bare server env. An agent's own check command then agrees with the server's check, and `agents.env`
   becomes the one place to fix a `PATH` per project, without reinstalling. Tradeoff: the build also
   gets the other `agents.env` variables, which agents already build with.
2. **Resolve every program with `brief.LookPath` on that environment** and run the resolved path. This
   includes `playwright-cli` in `mockcapture/runner.go`.
3. **Check the browser by opening it**, the same way the check will. A test for Playwright's Chromium
   could pass or fail wrongly, because the default `playwright-cli open` used Google Chrome here. The
   spec says "`playwright-cli` with Chromium": decide whether to pin a browser or to say "the browser
   `playwright-cli` opens".
4. **Name the fix in the missing-tool message:** the tool, and "add it to `agents.env` `PATH`, or run
   `gx server install` from a shell that has it" (no agent: restart from that shell).

Not recommended: hard-coded tool directories, a new config key for tool paths, or asking a login shell
for `PATH`. The first two repeat what `agents.env` already does. The third makes the server's behaviour
depend on shell startup files.

## Not covered

- A full screen check (web dependency install, web build, fixture start) was not run under the server
  environment. The check command does not exist yet.
- The probes used `env -i` with `HOME` and the server's `PATH`, as a child of a terminal session, not of
  the server itself. launchd also gives the server variables such as `USER` and `TMPDIR`.
- Whether the `pnpm` 12.8.1 copy was already cached or fetched during the probe was not checked.
- Linux has no service manager support, so only the detached-child rows apply there.

## Probe commands

`$SERVER_PID` is the running `gx server` pid, `$SCRATCH` an empty temporary directory and `$REPO` a
checkout of this repo. All probes read only, except that they open and close their own browser.

```sh
ps -axo pid=,ppid=,lstart=,tty=,command= | rg "^\s*\d+\s+\d+\s+.{24}\s+\S+\s+\S*gx (server|serve|web)\b" | cut -c1-200
launchctl list com.elentok.gx.server
plutil -extract EnvironmentVariables.PATH raw "$HOME/Library/LaunchAgents/com.elentok.gx.server.plist"
ls -l "$HOME/Library/LaunchAgents/com.elentok.gx.server.plist"
ps eww -o command= -p "$SERVER_PID" | rg -o " PATH=[^ ]*"
ls "$HOME/Library/Caches/ms-playwright" "$HOME/.local/share/fnm/node-versions"
gx config show | rg -n -o "PATH=[^\"]*|\"agents\"|\"env\"|\"server\""
```

`probe-server-tools.sh`, run as `bash "$SCRATCH/probe-server-tools.sh" "$SERVER_PID"`:

```bash
#!/usr/bin/env bash
# Resolve the screen check tools with only the running server's PATH.
# Prints PATH-derived facts only; no other environment value of the server.
set -u
pid="$1"
spath="$(ps eww -o command= -p "$pid" | rg -o ' PATH=[^ ]*' | head -n1)"
spath="${spath# PATH=}"

echo "== PATH entries (ok / MISSING) =="
IFS=: read -r -a dirs <<<"$spath"
for d in "${dirs[@]}"; do
  if [[ -d $d ]]; then echo "ok      $d"; else echo "MISSING $d"; fi
done

echo "== tools =="
for t in playwright-cli go node pnpm make git; do
  p="$(env -i HOME="$HOME" PATH="$spath" /bin/bash --noprofile --norc -c "command -v $t" || true)"
  if [[ -z $p ]]; then
    echo "$t: NOT FOUND"
    continue
  fi
  echo "$t: $p -> $(realpath "$p")"
done

echo "== versions under env -i (from /, so no project pin applies) =="
cd / || exit 1
for t in "playwright-cli --version" "go version" "node --version" "pnpm --version"; do
  echo "$t => $(env -i HOME="$HOME" PATH="$spath" /bin/bash --noprofile --norc -c "$t" 2>&1 | head -n3)"
done

echo "== names (not values) of tool-related variables in the server env =="
ps eww -o command= -p "$pid" | rg -o ' (PLAYWRIGHT|PNPM|NODE|GO|FNM|COREPACK)[A-Z0-9_]*=' | tr -d ' =' | sort -u
echo "(end)"
```

`probe-browser.sh`, run as `bash "$SCRATCH/probe-browser.sh" "$SERVER_PID" "$SCRATCH/pw" "$REPO/webui"`:

```bash
#!/usr/bin/env bash
# Open and close one headless browser with only HOME and the server's PATH.
# Args: server pid, empty scratch dir, webui dir of a checkout.
set -u
pid="$1" work="$2" webui="$3"
spath="$(ps eww -o command= -p "$pid" | rg -o ' PATH=[^ ]*' | head -n1)"
spath="${spath# PATH=}"
run() { env -i HOME="$HOME" PATH="$spath" "$@"; }

mkdir -p "$work" && cd "$work" || exit 1
run playwright-cli -s=gx-bm2-21 open 'data:text/html,<p>probe</p>'
run playwright-cli -s=gx-bm2-21 eval 'navigator.userAgent'
run playwright-cli -s=gx-bm2-21 close

echo "== pnpm inside the web app (packageManager pin applies) =="
cd "$webui" || exit 1
run pnpm --version
```

`probe-which-browser.sh`, run as `bash "$SCRATCH/probe-which-browser.sh" "$SERVER_PID" "$SCRATCH/pw"`:

```bash
#!/usr/bin/env bash
# Which browser binary does that default open start? Args: server pid, scratch dir.
set -u
pid="$1" work="$2"
spath="$(ps eww -o command= -p "$pid" | rg -o ' PATH=[^ ]*' | head -n1)"
spath="${spath# PATH=}"
run() { env -i HOME="$HOME" PATH="$spath" "$@"; }

mkdir -p "$work" && cd "$work" || exit 1
opened="$(run playwright-cli -s=gx-bm2-21 open about:blank)"
daemon="$(rg -o 'opened with pid ([0-9]+)' -r '$1' <<<"$opened")"
echo "daemon pid: $daemon"
# comm only: the executable path, without arguments.
ps -axo ppid=,comm= | awk -v p="$daemon" '$1 == p { $1 = ""; print }'
run playwright-cli -s=gx-bm2-21 close
```
