---
name: gx-ui-check
description: >-
  Check how gx's web UI behaves by driving a fixture server with `playwright-cli`. Starts a named
  scenario, opens its `web_url`, runs flows from the shared e2e flow catalog, and stops the fixture.
  Use to research existing UI behavior or to confirm a UI change in a real browser. On demand only,
  not part of CI.
---

# gx UI check

Drive the web UI of a throwaway gx server and compare what you see with the flow catalog. The
catalog is `webui/e2e/CATALOG.md`, the same file the Playwright suite (`make web-e2e`) follows, so
agents and the suite check the same flows. Read the catalog entry for the flow you run, not the whole
file. Read [gx-playwright-cli](../gx-playwright-cli/SKILL.md) for the browser commands.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.

## 0. Preflight the browser

Before building the UI or starting a fixture, run `playwright-cli -s=preflight open about:blank`,
then `playwright-cli -s=preflight close`. A sandboxed agent can fail here (for example
`Failed to get the path for 1001`), and finding that out after the build and fixture wastes them.
If `open` fails to launch, stop at once and follow "When only a person can answer" in
[gx-local-tracker](../gx-local-tracker.md): run `gx tickets ask` naming the launch error. Never
retry with the sandbox disabled on your own.

## 1. Build and start a scenario

Build, then start the scenario, from the repo root. The `gx` binary embeds `webui/dist`; without
it the page shows "This build has no web UI", and with a stale one you check old UI. The fixture
rebuilds neither. Always run `gx brief web-build` first, even when `webui/dist` exists:

```
gx brief web-build
go run ./testutil/gxfixture [--hold] <scenario>
```

`gx brief web-build` must finish before any Go test or `go run ./testutil/gxfixture` starts. Never
run it in parallel with `gx brief go-test`: a racing build makes every package fail to build.

- Do not run `go build` by hand. The fixture builds `gx` with `-tags gxfixture` (the `agents`
  scenario needs it for `fakecodex`) and `fakeclaude` into its own temp dir, so sibling worktree
  sessions never overwrite each other's binaries or kill each other's fixtures.
- A scenario that needs codex has the fake one already. To add it to any other scenario, build it
  into your own temp dir (the one exception to the rule above), then pass
  `--fakecodex <binary>`: `go build -o "$TMPDIR/fakecodex" ./testutil/agentfake/cmd/fakecodex`.
  The value must be an executable file.
- `go run ./testutil/gxfixture --help` lists every flag and scenario.
- Run it as a background shell call (see the Tool names table in
  [gx-local-tracker](../gx-local-tracker.md)). It prints one JSON line, then keeps running until SIGTERM.
- Never start it with `nohup` or `&`. Only a background shell call lets the harness track and stop it; a
  fixture started any other way keeps running after you finish, with its `gx server` and fake agents.
  As a backstop it exits when its parent process dies or after 2 hours.
- The scenario names are in the catalog (`empty`, `ready`, `drafts` (`ready` plus three seeded New Design drafts, two images on one), `mixed`, `finishing`, `paused`, `united`,
  `dirty-trunk`, `design`, `design-*`, `many-done`, `edge`, `disk-low`, `health`, `agents`, `agents-failures`, `limits` (pick its seeded state with `--shape fresh|stale|past-reset|one-window`), `spend` (seeded budget ledger, `--shape normal|short|empty`, one held agent; its `agent_transcript` takes appended usage lines; `--now YYYY-MM-DD` moves the seeded days and the summary's "today", so the short shape's "since" notes show on any real day when it names a day that is not a Sunday or the 1st), and the sign-in scenarios `web-setup`, `web-login`
  and `web-logins`). An unknown name makes the command list
  the known ones.
- Pass `--hold` only for a flow that says so (flow 7, and the Stash flow on `dirty-trunk`). It
  freezes the workers until you delete the file named by `hold_file`.
- Each run is its own isolated server and state. Start one per flow.
- Resolve `gx tickets root` before any `cd`. It fails with "not inside a git repo" from `$TMPDIR`.
  Resolve it before you source the fixture env too: the env changes `HOME` and `XDG_*`, so `gx
  tickets root` then points at the fixture's empty state.
- The build takes about 2 minutes. Redirect the run's stdout to `fx.json` and wait for it with:
  `until [ -s fx.json ]; do sleep 2; done`. (Use the `--env` file the same way.) The file holds the
  cookie, password and TOTP secret, so read from it only the field you need.
- To run `gx` against the fixture from the shell, pass `--env` and source the output. It prints
  `export` lines instead of the JSON: the `env` entries, plus `GXF_WEB_URL`, `GXF_GX`,
  `GXF_DISK_DIR`, `GXF_HEALTH_DIR`, `GXF_HOLD_FILE`, `GXF_STATE_DIR`, `GXF_SOCKET` and `GXF_LOG_FILE`. Redirect the background run's stdout to a file,
  wait for it to fill, then `source` it in the same shell as your `gx` calls. Do not retype the
  `HOME`/`XDG_*` exports.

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
  `go run ./testutil/gxfixture stop <scenario|pid>` (see step 3).
- `repo`: the fixture's demo repo (`<root>/repo`). `--env` exports it as `GXF_REPO`.
- `log_file`: the server's combined stdout and stderr. A failed cleanup command shows up there as
  `disk cleanup command failed`, with the command's exit code and output tail. Read it when the UI
  shows a failure you cannot explain. `--env` exports it as `GXF_LOG_FILE`.
- `hold_file`: the file that holds the workers when you passed `--hold`.
- `disk_dir`: the directory of the fake disk's control files (see "How the fixture behaves").
- `health_dir`: the directory of the fake CPU and memory control file (see "How the fixture behaves").

## 2. Open the page and run a flow

Service workers are blocked by default (`serviceWorkers: "block"` in `.playwright/cli.config.json`),
because requests a worker answers bypass `page.route`. A check that needs the worker opens with a copy
of that config whose `contextOptions.serviceWorkers` is `"allow"`:
`playwright-cli -s=<browser_session> open --config=<copy>.json`.

1. Sign in and open `web_url`, from the repo root:
   ```
   go run ./testutil/gxfixture open <scenario|pid>
   ```
   It waits for a fixture that is still seeding, sets the cookie in the `browser_session` session
   (none in the signed-out scenarios), and prints `web_url`, `mock_url`, the session, the pid and a
   snapshot, never the secrets. Do not print the fixture JSON just to get the URL. It refuses
   another worktree's fixture, and a name that matches several of yours (pass a pid). Run it again
   if the browser closed. For a copied config, run its `open --config` first and set the cookie by
   hand (see the gotchas), because `open` here starts the browser with the default config.

   Then open the page you need and wait for it, once. With the `--env` output sourced:
   `playwright-cli -s=$GXF_BROWSER_SESSION goto "$GXF_PAGE_DRAFT_1"`, then `playwright-cli -s=$GXF_BROWSER_SESSION run-code "async page => {
   await page.getByRole('heading').first().waitFor() }"` (any role or text the page shows when
   ready). Do not `sleep`.
   Run each line as its own call. In a Playwright script use
   `waitUntil: "domcontentloaded"`: the page keeps a live connection, so `load` can time out. A flow
   that types a TOTP code uses the `nextTotpCode()` helper in `webui/e2e/fixture.ts`. It waits for a
   TOTP step the server has not accepted yet, because a code works once per step.
2. Do the flow's steps from the catalog with `playwright-cli`. Use roles and visible text; the page
   has no `data-testid`.
3. Never reload the page. The UI updates by itself, and a reload would hide a missing update. If a
   step needs a CLI call (flow 6 runs `gx server queue add`), run it with the `env` entries set.
4. Compare the page with the flow's **Pass** lines. Report each line as seen or not seen.

### `playwright-cli` gotchas

- **Url and cookie:** after `source`-ing the `--env` output, use `$GXF_WEB_URL` and
  `$GXF_WEB_COOKIE` (`name=value`). Do not parse the JSON line.
- **Cookie flags:** `playwright-cli -s=$GXF_BROWSER_SESSION cookie-set --domain=127.0.0.1 --path=/ --secure -- <name> <value>`.
  Keep `--` before the name: a value that starts with `-` is otherwise read as a flag.
  `--url ... --secure` ends on a 404. Set the cookie, then `goto` the page.
- **Print only an eval result:** `playwright-cli --raw -s=$GXF_BROWSER_SESSION eval "() => document.title"`.
  `--raw` goes before the verb and drops the status and code lines.
- **Script files:** `run-code` has no `require` or `import`. Follow
  [Run a script file](../gx-playwright-cli/references/running-code.md#run-a-script-file).
- **Routes use the hash:** the page is `$GXF_WEB_URL#/settings`, not `/settings`.
- **Framed refs carry a prefix:** a ref in an iframe is `f1e270`, not `e270`. Copy the ref exactly from
  the snapshot. A ref from an older snapshot fails with "Ref ... not found": take a new snapshot.
- **Role locators:** when a CSS selector or ref fails, use `run-code` with
  `page.getByRole('button', { name: /Dev mode/ }).click()`.
- **Verbs:** run `playwright-cli --help` once and read the verb list (`open`, `goto`, `snapshot`,
  `click`, `select`, `resize`, `screenshot`, `cookie-set`, `run-code`, `eval`, `close`). Do not
  grep the help per verb.

## 3. Stop the fixture

Run `go run ./testutil/gxfixture stop <scenario|pid>` (the pid is `GXF_PID`), or stop the background
task. It sends SIGTERM, and the fixture shuts down the server and its agents and removes its state.
`stop` only ends a fixture started from your own worktree and refuses a sibling's. Never use
`pkill -f gxfixture`: it matches every worktree's fixture. Stop it even when the flow failed.

## How the fixture behaves

Read this before you guess; each wrong guess costs a rebuild.

- **Fake disk.** Every scenario reads free space from `<disk_dir>/free`, one fake disk named
  `fixture disk`. It starts at `100G`, so no scenario shows a disk strip or holds dispatch unless a
  flow lowers it. The server rereads it about every 250ms. Write a size string (`15G`) to change it.
  The `disk-low` scenario also sets the project's cleanup command to a script that reads
  `<disk_dir>/clean`: a size string is written to `free` (the cleanup "frees" up to that value),
  `fail` prints a message and exits 1, and an empty or missing file does nothing. Set `clean` first,
  then `free`. Write each file to a temp file and `mv` it over, so the server never reads half a file.
  `free` also takes `free/total` (`8G/500G`); the total defaults to `500G`.

- **Fake CPU and memory.** Every scenario reads them from `<health_dir>/system`, space-separated
  `key=value` pairs: `cpu=20` (percent busy, or `cpu=unavailable` for the unknown state), `mem=50`
  (percent used), optional `total=16G` (memory size) and `pressure=none|normal|warn|critical`. It
  starts at `cpu=20 mem=50 pressure=none`, so no scenario shows a warning unless a flow raises it.
  The server rereads it about every 100ms; the 12-reading average settles in about a second. An
  empty or malformed file is a failed read. Write it through a temp file and `mv`, as for the disk.
  The `health` scenario is `disk-low` plus one queued epic whose first ticket is held running by
  a fake agent, so `gx server queue pause` has a queue to pause.

- **Fake process table.** The popover's cause lists read `<health_dir>/processes`, one entry per
  line, fields separated by spaces. Every scenario starts with two idle rows and no agent:
  - `proc <pid> <ppid> <start> <cpu> <mem> <comm> [argv...]`: `start` is Unix seconds, `mem` a
    size such as `200M`, `argv` the rest of the line (it names the row: `go test ./...` shows as
    `go test`).
  - `hidden <pid>`: an unreadable row.
  - `busy <ticks>`: machine ticks busy per read; whatever it holds above the rows' sum is shown as
    "other users" (needs a `hidden` row). Without it, the rows' sum.

  `cpu` and `busy` are ticks _per read_, out of 10000 ticks a read: `cpu=1500` is 15% of the
  machine for as long as the file stays. An empty or malformed file is a failed read (the lists
  show "unavailable"). Write it through a temp file and `mv`, as for the disk. The `health`
  scenario writes the fake agent's real claude and holder pids under its ticket (`demo:health-epic/01`,
  with a busy `go test` child), a plain `node build.js` row and a hidden row, once the agent runs.

- **Fake worker outcome → ticket status.** The worker's behaviour is per ticket
  (`agentfake.Behaviour*`, set by a scenario's `behaviour`):
  - `finish` (default): commits and reports finished. The ticket merges and ends `done`.
  - `ask`: pauses with a question. The ticket shows as asking.
  - `fail`: the fake exits non-zero. The ticket becomes `needs-repair · Run failed`.
  - `permission`: the fake blocks on a Bash permission prompt that only the pty runner can approve.
  - Anything that goes idle with no commit and no report is read as a stalled agent. The server
    nudges it after about 120s. Never wait for that: pick `fail` for a failed run.
- **CLI writes reach the server late.** `gx tickets section/set/add` against the fixture changes
  files, and the server picks them up some time later. Do not add `sleep` or `waitForTimeout`. Poll
  the page with `expect(...).toPass()` or `expect.poll`. The delay is a known gap, not a bug in your
  flow.
- **Epic summary.** The page summary is the epic body's `## Summary` section (`## Destination` for a
  map). A scenario's `epicMeta` writes only frontmatter, so set the summary with
  `gx tickets section <epic> Summary -` after the fixture is up (see the late-write note above).
- **Find a locator from the failure.** On a locator failure, read
  `webui/test-results/<test>/error-context.md` first. It holds the page snapshot with the exact
  accessible names (for example "Done 03 timed 2m", not "03 timed"). Fix all the locators it shows
  before you re-run.

## Porting e2e flows

- Run one flow at a time with `gx brief -C webui playwright <file> <flow numbers>`, or
  `make web-e2e ARGS='<file> <flow numbers>'`. A whole-file run makes every wrong locator wait the
  full 60s timeout. `pnpm run e2e -- <filter>` is unreliable (the filter can be dropped and every
  flow runs), so do not use it.
- When you write an explore ticket for UI or e2e work, run the suite and check each locator and
  card placement against the running UI. Reading the code is not enough. Record which flows fail
  now.

## Reporting

Say which flows you ran, which Pass lines held, and which did not, with what the page showed
instead. If you find behavior the catalog does not describe, say so and do not edit the catalog from
here.
