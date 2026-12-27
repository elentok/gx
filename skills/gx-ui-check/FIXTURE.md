# Fixture server

Start and stop a throwaway gx server. This is all a CLI or server check needs. To drive its web UI
in a browser, follow [gx-ui-check](SKILL.md).

## Build and start a scenario

From the repo root, build the UI and start the fixture in one call:

```
go run ./testutil/gxfixture --web-build [--hold] <scenario>
```

The flag rebuilds `webui/dist` before the fixture builds the gx binary that embeds it. It prints
`web UI built` to stderr. With `--gx <binary>`, use a binary that already embeds the current UI.

To build and start separately, always build first. The page shows "This build has no web UI" if
the bundle is missing, and shows old UI if the bundle is stale.
Always run `gx brief web-build` first, even when `webui/dist` exists:

```
gx brief web-build
go run ./testutil/gxfixture [--hold] <scenario>
```

`gx brief web-build` must finish before any Go test or `go run ./testutil/gxfixture` starts.
Never run either web build in parallel with a Go test. The web build replaces files that Go embeds.

Follow the [Shell rules](../gx-shell-rules.md): never pipe `gx brief` or `gx check`. Do not fall back to a raw package-runner or raw `go test` run: use the matching `gx brief` verb (`gx brief -C webui vitest <paths>`, `gx brief go-test`).

- Do not run `go build` by hand. The fixture builds `gx` with `-tags gxfixture` (the `agents`
  scenario needs it for `fakecodex`) and `fakeclaude` into its own temp dir, so sibling worktree
  sessions never overwrite each other's binaries or kill each other's fixtures.
- A scenario that needs codex has the fake one already. To add it to any other scenario, build it
  into your own temp dir (the one exception to the rule above), then pass
  `--fakecodex <binary>`: `go build -o "$TMPDIR/fakecodex" ./testutil/agentfake/cmd/fakecodex`.
  The value must be an executable file.
- `go run ./testutil/gxfixture --help` lists every flag and scenario.
- Only a screen check and `gx mock save` pass `--stable-root`: the root is then one fixed dir, so
  the repo paths on screen are the same every run. One such fixture runs per machine; a second one,
  a save or a check, says it is waiting and starts when the first ends.
- Run it as a background shell call (see the Tool names table in
  [gx-local-tracker](../gx-local-tracker.md)). It prints one JSON line, then keeps running until SIGTERM.
- Never start it with `nohup` or `&`. Only a background shell call lets the harness track and stop it; a
  fixture started any other way keeps running after you finish, with its `gx server` and fake agents.
  As a backstop it exits when its parent process dies or after 2 hours.
- The scenario names are in the catalog (`webui/e2e/CATALOG.md`): `empty`, `ready`, `drafts` (`ready` plus three seeded New Design drafts, two images on one), `mixed`, `finishing`, `paused`, `united`,
  `dirty-trunk`, `design`, `design-*`, `many-done`, `review-bundle` (two all-done epics for `gx tickets review-bundle`; check the epic's branch out in the repo first, `first-name-epic` for `renamed-epic`), `edge`, `disk-low`, `health`, `claude-login` (see [How the fixture behaves](SKILL.md#how-the-fixture-behaves)), `agents`, `agents-failures`, `limits` (pick its seeded state with `--shape fresh|stale|past-reset|one-window`), `spend` (seeded budget ledger, `--shape normal|short|empty`, one held agent; its `agent_transcript` takes appended usage lines; `--now YYYY-MM-DD` moves the seeded days and the summary's "today", so the short shape's "since" notes show on any real day when it names a day that is not a Sunday or the 1st), `backlog` (three Backlogs, a half-filled map and the fake Start Design chat), `judge` (the Follow-ups page and its Judges, projects `gx` and `dotfiles`; `--shape board|empty|queued|run|batch|source|upgrade`; `board` has urgent marks on six `gx` follow-ups; `upgrade` is an old store with the judge and urgent-mark migrations pending, an urgent oldest follow-up, old Triage sessions and cost rows, and held judges (remove `hold_file`); `run` plays real judges from a `judge:` line in the follow-up, `batch` adds finished judged tickets per harness (`judge_ratios` in the output) for Ready batches and windows, `source` has epics `checkout`, `legacy` (cancel it by setting `status: cancelled` in its ticket.md) and `shipped`, the `filers` output, and the `reporter-follow-up` hook file in `fork_hook_dir`, see `webui/e2e/CATALOG.md`), `marketing` (the README screenshot scenario; every time is an offset from the seed-time `seeded_at`), `stats-page` (Stats page data; see "How the fixture behaves" in [SKILL.md](SKILL.md)), and the sign-in scenarios `web-setup`, `web-login`
  and `web-logins`, `initiative-images`, and the Promote to Initiative scenarios `promote-milestone`, `promote-claude`, `promote-codex`, `promote-web`, `promote-hooks` and `promote-no-agent` (start the last with `--hide-codex`, so every new session fails). An unknown name makes the command list
  the known ones.
- Pass `--hold` only for a flow that says so (flow 7, and the Stash flow on `dirty-trunk`). It
  freezes the workers until you delete the file named by `hold_file`.
- Each run is its own isolated server and state. Start one per flow.
- Resolve `gx tickets root` before any `cd`. It fails with "not inside a git repo" from `$TMPDIR`.
  Resolve it before you source the fixture env too: the env changes `HOME` and `XDG_*`, so `gx
  tickets root` then points at the fixture's empty state. For the same reason `~` moves: after
  `source fx.env`, a path under `~` (the installed skills folder) no longer reaches the real files.
  Read the repo's own skill files from the worktree, or read the real files before sourcing. `gx
  tickets` looks up the project name in the store that `HOME` and `XDG_*` name. With the fixture
  env sourced that is the fixture's store, which has no `gx` project, so it fails with
  `unknown-project: project "gx" is not a registered project`. The `cd` is not the cause: the git
  root of the cwd only fills in a bare epic name. Run it from the worktree, with the fixture env
  only when you mean the fixture's store.
- The build takes about 2 minutes. Redirect the run's stdout to `fx.json` and wait for it with:
  `until [ -s fx.json ]; do sleep 2; done`. (Use the `--env` file the same way.) The file holds the
  cookie, password and TOTP secret, so read from it only the field you need.
- To run `gx` against the fixture from the shell, pass `--env` and source the output. It prints
  `export` lines instead of the JSON: the `env` entries, plus `GXF_WEB_URL`, `GXF_GX`,
  `GXF_DISK_DIR`, `GXF_HEALTH_DIR`, `GXF_HOLD_FILE`, `GXF_STATE_DIR`, `GXF_SOCKET` and `GXF_LOG_FILE`. Redirect the background run's stdout to a file,
  wait for it to fill, then `source` it in the same shell as your `gx` calls. Do not retype the
  `HOME`/`XDG_*` exports.

## Judge manual setups

For checks on `judge --shape run`. Source the `--env` output first, so `HOME` is the fixture's.

- **Rate-limit hold:** run `gx server queue add demo:limited/01`. Its worker hits the rate limit,
  and gx then holds every Claude claim. Queue the ticket you want held only after
  `gx server snapshot --json` shows `rate-limited`, else gx claims it first. `gx server tickets
  explain <addr>` then shows `rate-limited` and the reset time, when the hold ends (about a minute
  or two).
- **Codex Judges:** start with `--fakecodex <binary>` (see above), add the new file
  `$HOME/.codex/auth.json` with content `{}`, then run
  `gx server settings-set --project demo --set agents.default-harness=codex`.
- **Extra usage:** add the new file `$HOME/.claude.json` with content
  `{"oauthAccount":{"hasExtraUsageEnabled":true}}`. gx reads it on each check, so no restart is
  needed.

## Judge usage readings

On any `judge` shape, `--judge-usage <source>:<window>=<percent>[,reset=<duration>][,age=<duration>]`
seeds a usage reading before the server starts. It is repeatable, and other scenarios refuse it.

- Sources: `claude-sample`, `codex-sample`, `claude-reading`, `codex-reading`.
- Windows: `5h` and `weekly`.
- `reset` is how far ahead the window resets (default `2h` for `5h`, `72h` for `weekly`).
- `age` is how long ago the reading was taken (default `1m`). The two windows of a sample take the
  same `age`.

To change the readings of a running fixture:

```
go run ./testutil/gxfixture judge-usage <scenario|pid> <value>...
```

Each named source is replaced whole, so a window you leave out of it is gone. Other sources stay.
The server reads the files at start only, so restart it. With `--shape run`, source the `--env`
output, then run `"$GXF_MIGRATE_DIR"/server kill && "$GXF_MIGRATE_DIR"/server start`. Other shapes
have no such script.

The state files are in `state_dir` (`GXF_STATE_DIR`). Read a seeded reset time from them:

| Source           | State file                |
| ---------------- | ------------------------- |
| `claude-sample`  | `usage-sample.json`       |
| `codex-sample`   | `usage-sample-codex.json` |
| `claude-reading` | `claude-limits.json`      |
| `codex-reading`  | `limit-history.json`      |

`gx usage refresh`, the web refresh icon and `--limits-read-interval` replace seeded readings.

## Output fields

The JSON line has these fields:

- `pages`: every page name the scenario holds, mapped to its full URL. Every scenario has `home`;
  seeded drafts are `draft_1`.. (Design) and `chat_draft_1`.. (chat), and agent sessions are
  `session_1`.. (the URL ends in the session id). `--env` exports each as `GXF_PAGE_<NAME>`, for
  example `$GXF_PAGE_DRAFT_1`. Read the page from here; do not guess ids or paths.
- `web_url`: the page URL. It is HTTPS from the fixture's own root certificate.
- `cookie_name` and `cookie`: the web login the fixture created. Add this cookie to the browser
  (secure, with `web_url` as its URL) and the page is signed in. Both are empty in the `web-setup`
  and `web-login` scenarios, which start signed out.
- `password`: the password of the fixture's web login.
- `totp_secret`: the TOTP secret. Absent when the fixture runs with `server.web.totp=false`, which
  you pass through `start`'s `config` in a Playwright flow (`{ "server.web.totp": "false" }`).
- `gx`: the gx binary to use for CLI steps.
- `env`: `KEY=value` entries. Set them for every `gx` call, so the call reaches this fixture's server
  and no other. They include the real `PLAYWRIGHT_BROWSERS_PATH`: the fixture replaces `HOME`, and
  Playwright would otherwise look for its browsers in the empty temp one. Keep it set for any
  Playwright script you run.
- `mock_url`: only with `--mock-dir <path>`. The fixture serves that directory over loopback http at
  this base URL (`file:` is blocked in the browser) and stops it with itself. `--env` exports it as
  `GXF_MOCK_URL`.
- `browser_session`: the worktree directory name. Pass it to every browser command as
  `playwright-cli -s=<browser_session> ...`. The default session is shared by concurrent sessions,
  so another session's tabs would interfere. `--env` exports it as `GXF_BROWSER_SESSION`. If
  `open` fails to launch, see "Open parameters" in gx-playwright-cli (`--browser=chromium`).
- `worktree`: the directory the fixture was started from. To tell your fixture from a sibling
  worktree's, compare it with your own `pwd`; never kill one that names another worktree. `--env`
  exports it as `GXF_WORKTREE`. It is the checkout, not the demo repo.
- `pid`: the fixture's own process id. `--env` exports it as `GXF_PID`. Stop the fixture with
  `go run ./testutil/gxfixture stop <scenario|pid>` (see "Stop the fixture"). A file you saved the
  JSON line to holds JSON, so `kill $(cat file)` fails with "illegal pid": read its `pid` field.
- `repo`: the fixture's demo repo (`<root>/repo`). `--env` exports it as `GXF_REPO`.
- `log_file`: the server's combined stdout and stderr. A failed cleanup command shows up there as
  `disk cleanup command failed`, with the command's exit code and output tail. Read it when the UI
  shows a failure you cannot explain. `--env` exports it as `GXF_LOG_FILE`.
- `hold_file`: the file that holds the workers when you passed `--hold`.
- `disk_dir`: the directory of the fake disk's control files (see
  ["How the fixture behaves"](SKILL.md#how-the-fixture-behaves)).
- `health_dir`: the directory of the fake CPU and memory control file (same section).

## Stop the fixture

Run `go run ./testutil/gxfixture stop <scenario|pid>` (the pid is `GXF_PID` or the JSON `pid` field, never a saved JSON file), or stop the background
task. It sends SIGTERM, and the fixture shuts down the server and its agents and removes its state.
`stop` only ends a fixture started from your own worktree and refuses a sibling's. Never use
`pkill -f gxfixture`: it matches every worktree's fixture. Stop it even when the flow failed.
