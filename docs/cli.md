Part of the [gx README](../README.md). See also the [git TUI](tui.md) and [configuration](configuration.md) docs.

## Usage

### Agent orchestrator

Start the server (it also installs the skill bundle) and check on it:

```sh
gx server start      # detached; no-op if it is already running
gx server status     # pid, build, web URL, setup code while setup is pending
gx server restart    # after upgrading gx
gx server install    # macOS: start at login and after a crash
gx server uninstall  # macOS: undo install (stops the server, agent holders keep running)
```

The launchd job serves the state dir of the shell that installed it. With another `XDG_STATE_HOME`,
`start`, `stop` and `restart` ignore the job, and `install` and `uninstall` refuse.

Work with tickets, then queue them from the tickets UI or from the CLI:

```sh
gx tickets                      # tickets UI (alias: gx tk)
gx tickets epic ...             # create and manage epics
gx tickets add ...              # add a ticket
gx tickets show <epic>/<id>     # print a ticket, or an epic and its tickets
gx server queue ...             # the server-wide queue
gx server one-off ...           # a top-level ticket from a prompt, queued at once
```

Run `gx tickets --help` and `gx server --help` for everything else. Other useful commands:

```sh
gx agents list       # interactive agent sessions
gx designs open ...  # an epic's design session
gx budget            # today's spend against the soft and hard limits
gx check             # the project's format, lint, typecheck and test checks
gx merge             # fast-forward an epic or branch onto trunk
```

#### Web UI

The web UI is on by default at `127.0.0.1:7422`, which only this machine can reach.
`gx server status` prints the web URL (`gx server web-url` prints just that). The server makes its
own root certificate on first start and serves HTTPS on the web port, so the browser warns until
you trust that certificate (Settings has the iOS profile and the Mac `.cer`).

To reach it from other devices, set `server.web.listen` to an address they can reach, add every host
name you use to `server.web.allowed-hosts`, and restart the server. Set `server.web.listen` to `""`
to turn the web UI off.

The first visit asks for the one-time setup code from `gx server status`, then a password of at
least 6 characters, then an authenticator app code. Each device gets its own web login, which ends
after 90 days without use. Set `server.web.totp` to `false` for password-only login.

```sh
gx server web-logins              # list web logins
gx server web-revoke <id>         # sign one out
gx server web-password            # set a new password, signs everyone out
gx server web-reset-authenticator # clear the authenticator, prints a new setup code
gx server web-reset               # clear everything, prints a new setup code
```

### Skills

Install (or refresh, after upgrading `gx`) gx's built-in agent skill bundle for Claude and Codex:

```sh
gx skills install                            # install/upgrade for both agents
gx skills install --dev                      # link this checkout's skill directories
gx skills install --force <relative-path>    # replace a specific detected conflict
gx skills uninstall                          # remove gx's managed copies
gx skills uninstall --force <relative-path>  # remove a specific locally-modified file
```

Each target is reported as `installed`, `updated`, `skipped` (already up to date), `conflicted`
(locally modified or unrelated content is left untouched — pass `--force <relative-path>` to
override), or `removed`. `gx server start` and `gx server restart` run this install for you and
keep a `--dev` install linked to its recorded checkout. Claude discovers skills under
`~/.claude/skills`; Codex uses `~/.agents/skills`. Switching mode or checkout requires force.
If a gx skill also exists under `$CODEX_HOME/skills`, install prints a `warning: skills:` line,
because Codex would find it twice; gx never deletes it. Changes retain recovery backups under gx's data directory. See [skills/gx.md](../skills/gx.md) for
migration, ownership and recovery details.

### Codex

gx can run agents under Codex as well as Claude. Codex 0.166.0 or newer is required.

- Pick the Default harness in Settings > Agents, or with the TUI "Default harness..." command. The
  config key is `agents.default-harness` (`claude` or `codex`). A ticket's `agent:` frontmatter
  overrides it.
- `gx codex doctor` runs short canned Codex sessions and prints one PASS, FAIL, WARN or SKIP line
  per check. A FAIL shows the last screen of its session under the line. Run it after each Codex
  upgrade. `--record <dir>` saves the raw PTY frames and rollouts of the sessions that worked;
  `--json` prints the results as JSON.
- `gx codex setup` writes the git approval rules that gx relies on. It shows the changes and asks
  first; `--yes` skips the question.
- Codex reads gx's skills from `~/.agents/skills`. `gx skills install` puts them there.
- Codex runs on the PTY runner.
- A coding agent for the orchestrator: Claude Code is hosted by `gx server` itself on the PTY runner (the default); the headless runner is the other choice.
