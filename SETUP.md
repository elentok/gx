# Set up gx

This file installs gx and starts its server. A coding agent can follow it, and so can you by hand. For what gx is, see the [README](README.md).

## For the agent

- Do the steps in order. Run each check before the next step.
- When a check fails, stop. Say which check failed. Give the person the one command or link from the [failure table](#when-a-check-fails). Never install anything or log in on your own.
- Read command output only for the fields named here.

## Requirements

- Git
- A coding agent: Claude Code, or Codex 0.166.0 or newer
- macOS or Linux

The release binary needs neither Go nor pnpm. A source build needs Go 1.27.3 and pnpm 12.8.1 (the version pinned in `webui/package.json`).

## Step 1: install gx

### macOS

Needs [Homebrew](https://brew.sh). Check with `command -v brew`.

```sh
brew tap elentok/stuff
brew install --cask gx
```

The cask quarantine step is not yet tried on a clean machine. If macOS blocks `gx`, report it and stop.

### Linux

This part is not yet tried on a clean machine. If a command here fails, report it and stop. Do not improvise.

1. Run `uname -m`. Use `x86_64` or `arm64`. For any other value, stop and see the table.
2. From the latest release on GitHub (`github.com/elentok/gx/releases`), download the tarball for your CPU (`gx_Linux_x86_64.tar.gz` or `gx_Linux_arm64.tar.gz`) and the checksums file (`gx_<version>_checksums.txt`).
3. Run `sha256sum -c --ignore-missing gx_<version>_checksums.txt`. Every line must say `OK`.
4. Run `mkdir -p ~/.local/bin`, then extract the `gx` binary from the tarball into `~/.local/bin`.
5. Check that `~/.local/bin` is on the PATH.

### Source build (fallback)

Run `make install` in a clone of the repo. It builds the web UI, then installs the binary. The binary lands in `$(go env GOBIN)`, or in `$(go env GOPATH)/bin` when GOBIN is empty (usually `~/go/bin`). That folder must be on the PATH.

A plain `go install` build has no web UI, so do not use it.

### Check

`gx --version` runs.

## Step 2: check the harness

1. Run `command -v claude`.
2. If it exists, run `claude auth status --json`. The output holds an email address. Read only `loggedIn` and `authMethod`, and do not repeat the rest. `loggedIn` must be true.
3. If `claude` is missing and `command -v codex` works, this is a Codex-only setup:
   - Run `codex --version`. It must be 0.166.0 or newer.
   - Run `codex login status`. Read the text and the exit code (0 is logged in, 1 is not). If the text is unclear, stop and ask the person to run `codex login`.

The login checks are free. They do not call a model.

## Step 3: Codex-only config

Skip this step when `claude` works.

1. Merge `"agents": {"default-harness": "codex"}` into `~/.config/gx/config.json`. Keep every other key. If the file or its folder is missing, create them.
2. Check: read the file back. `agents.default-harness` must be `"codex"`.
3. Run `gx codex setup --yes`. It writes the git approval rules that gx relies on.
4. Check: `$CODEX_HOME/rules/allow-git-commands.rules` exists. The default is `~/.codex/rules/allow-git-commands.rules`.

Do this before the first start. The server does not start without the default harness on the PATH.

## Step 4: start the server

### macOS

1. Run `gx server install` in the shell where the default harness program (`claude` or `codex`) resolves. It stores that shell's PATH in the launchd job, and launchd then starts the server.
2. Run `gx server start`. It prints `started` or `already running`. Either is fine.
3. Run `gx server status`.

Do not run `gx server start` first. Its server would hold the lock, and the launchd job would fail and restart again and again.

### Linux

1. Run `gx server start`.
2. Run `gx server status`.

gx does not start at login on Linux. Run `gx server start` again after a reboot.

### Check

`gx server status` prints `running`. That word alone passes the check.

Two lines are expected on a fresh install and are not failures:

- `gx server status` warns "ticket store has no push remote configured".
- `gx server start` prints a stray `skills backups:` line.

If the server does not start, run `gx server logs`, show the last lines and stop.

## Step 5: hand off

Run `gx server web-url`. It prints the setup link and a `setup code:` line. Then print the text below as is, with the placeholders filled in.

```
gx is running. Do these steps in your browser:

1. Open: <link from gx server web-url>
   Your setup code is <code>. It works for 1 hour.
2. Your browser warns about the certificate, because gx makes its own.
   - macOS: open Keychain Access, import the file from <link base>/gx-root.cer, and set it to Always Trust.
   - Linux (Chrome): click through the warning, or run the certificate commands printed below this text.
3. Check the setup code and continue, choose a password (6+ characters), and enter the code from your authenticator app.
4. Open the menu at the bottom of the Epics page, choose Projects, then Add project, and pick your first folder.
```

Placeholders:

- `<link from gx server web-url>`: the setup link that `gx server web-url` prints. It ends in `/#/setup?code=...`.
- `<code>`: the code on the `setup code:` line of `gx server web-url`.
- `<link base>`: the scheme, host and port of that link, with no path and no `#` (for example `https://host:port`).

Print only the bullet for the person's OS in step 2. Drop the other one.

### Certificate

This part is not yet tried on a clean machine. If a step fails, report it and stop.

**macOS.** After the text, say in one line: click through the browser warning to reach the page, or open "Browser warns about this page?" on the setup page. Both offer `gx-root.cer`. Then import it in Keychain Access and set it to Always Trust.

**Linux.** After the text, print these four Chrome steps with `<link base>` filled in. Do not run them. `libnss3-tools` needs sudo, and you never install on your own.

1. Install `libnss3-tools`. It provides `certutil`.
2. Download the file: `curl -k -o gx-root.cer <link base>/gx-root.cer`
3. Create the folder: `mkdir -p $HOME/.local/share/pki/nssdb`. If the folder has no database, run `certutil -d sql:$HOME/.local/share/pki/nssdb -N --empty-password`.
4. Run `certutil -d sql:$HOME/.local/share/pki/nssdb -A -t "C,," -n gx-root -i gx-root.cer`

## When a check fails

| Check | What a failure looks like | What the person gets |
| --- | --- | --- |
| `brew` missing (macOS) | `command -v brew` prints nothing | The install link on [brew.sh](https://brew.sh) |
| Linux CPU is not x86_64 or arm64 | `uname -m` prints another value | Build from source (`make install`) |
| Linux checksum mismatch | `sha256sum -c --ignore-missing` reports FAILED | Stop. Download the tarball and checksums file again |
| `gx --version` | "command not found" | Put the install folder on the PATH (`~/.local/bin`, `go env GOBIN`, or `go env GOPATH`/bin) |
| `claude` and `codex` missing | `command -v claude` and `command -v codex` print nothing | The [Claude Code install page](https://docs.claude.com/en/docs/claude-code/overview), or the [Codex install page](https://github.com/openai/codex) |
| `claude` not logged in | `claude auth status --json` shows `loggedIn` false (exit 1) | `claude auth login` |
| `codex` too old | `codex --version` is below 0.166.0 | Update Codex |
| `codex` not logged in | `codex login status` exits 1, or its text is unclear | `codex login` |
| Config key not read back (Codex-only) | `~/.config/gx/config.json` does not show `"default-harness": "codex"` under `agents` | The agent shows the file and stops |
| `allow-git-commands.rules` missing (Codex-only) | `$CODEX_HOME/rules/allow-git-commands.rules` does not exist after `gx codex setup --yes` | `gx codex setup --yes` |
| `gx server install` fails (macOS) | The command prints an error (for example, a launchd job that serves another state dir) | `gx server logs` and the printed error |
| Server not running | `gx server status` does not print `running` | `gx server logs`, then `gx server start` after the cause is fixed |
