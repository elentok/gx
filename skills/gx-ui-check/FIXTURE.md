# Fixture server

Start and stop a throwaway gx server. This is all a CLI or server check needs. To drive its web UI
in a browser, follow [gx-ui-check](SKILL.md).

**In Codex**, run every `gxfixture` and `playwright-cli` command escalated from the start,
including the browser preflight. That is not a retry.

## Start a scenario

From the repo root, in one shell call with a time limit of 600000 ms (the field name is in the Tool
names table of [gx-local-tracker](../gx-local-tracker.md#tool-names)):

```
go run ./testutil/gxfixture start [--hold] <scenario>
```

It returns when the fixture is ready, prints one JSON object without the login secrets, and leaves
the fixture running. Keep the time limit: a web build can outlast the default, and a killed `start`
stops its fixture.

`start` builds the web UI only when the build is missing or stale, so run no build before it.
`--web-build` forces a build. `--gx <binary>` builds nothing, so use a binary that already embeds
the current UI. To hand-run changed gx code, stop the fixture and start it again.

Never run a web build in parallel with a Go test, and `start` can build. The web build replaces
files that Go embeds.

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
- Do not add `nohup` or `&`: `start` detaches the fixture itself. As a backstop the fixture ends
  with the agent session that started it, or after 2 hours.
- The scenario names are in the catalog (`webui/e2e/CATALOG.md`): `empty`, `ready`, `drafts` (`ready` plus three seeded New Design drafts, two images on one), `mixed`, `finishing`, `paused`, `united`,
  `dirty-trunk`, `design`, `design-*`, `many-done`, `review-bundle` (two all-done epics for `gxfixture gx review-bundle tickets review-bundle`; check the epic's branch out in the repo first, `first-name-epic` for `renamed-epic`), `edge`, `disk-low`, `health`, `claude-login` (see [How the fixture behaves](SKILL.md#how-the-fixture-behaves)), `agents`, `agents-failures`, `limits` (pick its seeded state with `--shape fresh|stale|past-reset|one-window`), `spend` (seeded budget ledger, `--shape normal|short|empty`, one held agent; its `agent_transcript` takes appended usage lines; `--now YYYY-MM-DD` moves the seeded days and the summary's "today", so the short shape's "since" notes show on any real day when it names a day that is not a Sunday or the 1st), `backlog` (three Backlogs, a half-filled map and the fake Start Design chat), `judge` (the Follow-ups page and its Judges, projects `gx` and `dotfiles`; `--shape board|empty|queued|run|batch|source|upgrade`; `board` has urgent marks on six `gx` follow-ups; `upgrade` is an old store with the judge and urgent-mark migrations pending, an urgent oldest follow-up, old Triage sessions and cost rows, and held judges (remove `hold_file`); `run` plays real judges from a `judge:` line in the follow-up, `batch` adds finished judged tickets per harness (`judge_ratios` in the output) for Ready batches and windows, `source` has epics `checkout`, `legacy` (cancel it by setting `status: cancelled` in its ticket.md) and `shipped`, the `filers` output, and the `reporter-follow-up` hook file in `fork_hook_dir`, see `webui/e2e/CATALOG.md`), `marketing` (the README screenshot scenario; every time is an offset from the seed-time `seeded_at`), `stats-page` (Stats page data; see "How the fixture behaves" in [SKILL.md](SKILL.md)), `check-stats`, `check-stats-gaps`, `check-stats-new`, `check-stats-notests`, `check-stats-empty` (`ready` plus 14 days of `demo`'s check records for the Stats page's Checks section: all days full; two days of each week empty; run times and test counts on the last 3 days only; no test counts; no records), and the sign-in scenarios `web-setup`, `web-login`
  and `web-logins`, `initiative-images`, and the Promote to Initiative scenarios `promote-milestone`, `promote-claude`, `promote-codex`, `promote-web`, `promote-hooks` and `promote-no-agent` (start the last with `--hide-codex`, so every new session fails). An unknown name makes the command list
  the known ones.
- Pass `--hold` only for a flow that says so (flow 7, and the Stash flow on `dirty-trunk`). It
  freezes the workers until you delete the file named by `hold_file`.
- Each run is its own isolated server and state. Start one per flow.
- Resolve `gx tickets root` before any `cd`. It fails with "not inside a git repo" from `$TMPDIR`.

## Run gx against the fixture

```
go run ./testutil/gxfixture gx <scenario|pid> <gx arguments>
```

It runs the fixture's own gx in its demo repo, with its server's env, and passes stdin through. The
plain `gx` on your PATH reaches your real server, so never use it for a fixture step. Pass the pid
when several of your fixtures have the same scenario.

## Judge manual setups

For checks on `judge --shape run`. `<fixture-home>` below is the value of the `HOME=` entry in the
output's `env`. Write the files there with a file write (Write).

- **Rate-limit hold:** run `gxfixture gx <scenario|pid> server queue add demo:limited/01`. Its
  worker hits the rate limit, and gx then holds every Claude claim. Queue the ticket you want held
  only after `gxfixture gx <scenario|pid> server snapshot --json` shows `rate-limited`, else gx
  claims it first. `gxfixture gx <scenario|pid> server tickets explain <addr>` then shows
  `rate-limited` and the reset time, when the hold ends (about a minute or two).
- **Codex Judges:** start with `--fakecodex <binary>` (see above), add the new file
  `<fixture-home>/.codex/auth.json` with content `{}`, then run
  `gxfixture gx <scenario|pid> server settings-set --project demo --set agents.default-harness=codex`.
- **Extra usage:** add the new file `<fixture-home>/.claude.json` with content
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
The server reads the files at start only, so restart it. With `--shape run`, run this as one call
(other shapes have no such script):

```
eval "$(go run ./testutil/gxfixture env <pid>)" && "$GXF_MIGRATE_DIR"/server kill && "$GXF_MIGRATE_DIR"/server start
```

The state files are in `state_dir`. Read a seeded reset time from them:

| Source           | State file                |
| ---------------- | ------------------------- |
| `claude-sample`  | `usage-sample.json`       |
| `codex-sample`   | `usage-sample-codex.json` |
| `claude-reading` | `claude-limits.json`      |
| `codex-reading`  | `limit-history.json`      |

`gx usage refresh`, the web refresh icon and `--limits-read-interval` replace seeded readings.

## Output fields

The JSON object has these fields:

- `pages`: every page name the scenario holds, mapped to its full URL. Every scenario has `home`;
  seeded drafts are `draft_1`.. (Design) and `chat_draft_1`.. (chat), and agent sessions are
  `session_1`.. (the URL ends in the session id). Each Design also has `design_<address>`, one per
  map, and each session with a given name has `session_<name>`. The name is lower-cased and every
  character outside `a-z0-9` becomes `_` (`demo:composer-idle` gives `design_demo_composer_idle`,
  `idle chat` gives `session_idle_chat`); a repeat gets `_2`, `_3` in session list order. Read drafts
  and sessions from here; do not guess ids or paths.
- `web_url`: the site's base URL. A tab is `<web_url>/#/<tab>`, for example `<web_url>/#/settings`.
  It is HTTPS from the fixture's own root certificate. The certificate is accepted only through the
  committed config, so use `gxfixture open`, or run `playwright-cli` from the worktree root. The
  server listens on loopback: never widen the fixture's bind address without asking the Person.
- `cookie_name`: the name of the web login cookie. `gxfixture open` sets the cookie for you.
- `gx`: the gx binary the fixture runs. Run it through `gxfixture gx`.
- `env`: the `KEY=value` entries that replace `HOME` and `XDG_*`. They include the real
  `PLAYWRIGHT_BROWSERS_PATH`, because Playwright would otherwise look for its browsers in the empty
  temp `HOME`. Keep it set for any Playwright script you run.
- `mock_url`: only with `--mock-dir <path>`. The fixture serves that directory over loopback http at
  this base URL (`file:` is blocked in the browser) and stops it with itself.
- `browser_session`: the worktree directory name. Pass it to every browser command as
  `playwright-cli -s=<browser_session> ...`. The default session is shared by concurrent sessions,
  so another session's tabs would interfere. If `open` fails to launch, see "Open parameters" in
  gx-playwright-cli (`--browser=chromium`).
- `worktree`: the directory the fixture was started from. It is the checkout, not the demo repo.
  Never stop a fixture that names another worktree.
- `pid`: the fixture's own process id, which every `gxfixture` verb takes.
- `repo`: the fixture's demo repo (`<root>/repo`).
- `log_file`: only what the server process prints, such as a crash trace. Warnings such as
  `disk cleanup command failed` are in the server log: read it with
  `gxfixture gx <scenario|pid> server logs` (`--level`, `--follow`, `--json`) when the UI shows a
  failure you cannot explain. The log goes away with the fixture's root dir, so pass
  `--evidence-dir <path>` to `start` to keep it after a crash.
- `hold_file`: the file that holds the workers when you passed `--hold`.
- `disk_dir`: the directory of the fake disk's control files (see
  ["How the fixture behaves"](SKILL.md#how-the-fixture-behaves)).
- `health_dir`: the directory of the fake CPU and memory control file (same section).

## Login secrets

`start` prints no login secrets, and they must not reach your transcript. Use them only inside
`eval "$(...)"`, in the same call as the command that needs them:

```
eval "$(go run ./testutil/gxfixture env <scenario|pid> --show-secrets)" && <command>
```

It exports `GXF_WEB_COOKIE` (`name=value`), `GXF_WEB_PASSWORD` and `GXF_WEB_TOTP_SECRET`, next to
the fixture's env, `GXF_WEB_URL` and `GXF_BROWSER_SESSION`. You need it in two cases only:

- A browser you opened with a copied config needs the cookie set by hand (see the
  [gotchas](SKILL.md#playwright-cli-gotchas)).
- The `web-setup` and `web-login` scenarios start signed out and get no cookie, so you sign in by
  hand. Run `gxfixture open` first to start the browser. `playwright-cli` echoes what it types, so
  end such a command with `>/dev/null`. Unless the check is about the TOTP code, start with
  `--config server.web.totp=false`, so the password alone signs in.

## Stop the fixture

Run `go run ./testutil/gxfixture stop <scenario|pid>`. It sends SIGTERM, waits, and the fixture
shuts down the server and its agents and removes its state.
`stop` only ends a fixture started from your own worktree and refuses a sibling's. Never use
`pkill -f gxfixture`: it matches every worktree's fixture. Stop it even when the flow failed.
