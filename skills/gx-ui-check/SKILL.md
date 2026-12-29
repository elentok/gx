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

Before building the UI or starting a fixture, run `playwright-cli -s=preflight open about:blank`
from the worktree root, then `playwright-cli -s=preflight close`. In Codex, run both escalated (see
[FIXTURE.md](FIXTURE.md)). A launch failure found after the build and fixture wastes them.
If `open` fails to launch, stop at once and follow
[When only a person can answer](../gx-implement/SKILL.md#when-only-a-person-can-answer): run
`gx tickets ask` naming the launch error. For a missing browser, the question names the
`playwright-cli install-browser ...` command that the error prints. Never retry with the sandbox
disabled on your own.

### Hand-built Playwright scripts

A script you write yourself (not `playwright-cli`) must fail fast. Pin its Playwright version to a
cached Chromium (see `ms-playwright` in [gx-playwright-cli](../gx-playwright-cli/SKILL.md)).

- Launch the browser first, with a short timeout (`launch({ timeout: 15000 })`). On failure print the
  launch error and exit non-zero, before the fixture is used for anything else.
- Wrap every step after the fixture starts in `try`/`finally`. The `finally` closes the browser and
  stops the fixture, on every failure.
- Run the script with a timeout shorter than the tool timeout. A script that hangs is stopped, and
  the fixture is stopped by pid (`go run ./testutil/gxfixture stop <pid>`) before anything else.

## 1. Start a scenario

Follow [FIXTURE.md](FIXTURE.md): run `gxfixture start`, and read the output fields the steps below
use. Run every `gx` command of a flow as `gxfixture gx <scenario|pid> ...`.

## 2. Open the page and run a flow

Service workers are blocked by default (`serviceWorkers: "block"` in `.playwright/cli.config.json`),
because requests a worker answers bypass `page.route`. A check that needs the worker opens with a copy
of that config whose `contextOptions.serviceWorkers` is `"allow"`, and which also adds
`--ignore-certificate-errors` to `browser.launchOptions.args` (without it no worker registers):
`playwright-cli -s=<browser_session> open --config=<copy>.json`.

1. Sign in and open `web_url`, from the repo root:
   ```
   go run ./testutil/gxfixture open <scenario|pid>
   ```
   It sets the cookie in the `browser_session` session
   (none in the signed-out scenarios), and prints `web_url`, `mock_url`, the session and the pid,
   never the secrets. Add `--snapshot` to also print the page snapshot. Do not print the fixture JSON just to get the URL. It refuses
   another worktree's fixture, and a name that matches several of yours (pass a pid). Run it again
   if the browser closed. For a copied config, run its `open --config` first and set the cookie by
   hand (see the gotchas), because `open` here starts the browser with the default config.

   Then open the page you need and wait for it, once. Take the URL from `pages`, or use
   `<web_url>/#/<tab>`:
   `playwright-cli -s=<browser_session> goto "<page URL>"`, then `playwright-cli -s=<browser_session> run-code "async page => {
   await page.getByRole('heading').first().waitFor() }"` (any role or text the page shows when
   ready). Do not `sleep`.
   Run each line as its own call. In a Playwright script use
   `waitUntil: "domcontentloaded"`: the page keeps a live connection, so `load` can time out. A flow
   that types a TOTP code uses the `nextTotpCode()` helper in `webui/e2e/fixture.ts`. It waits for a
   TOTP step the server has not accepted yet, because a code works once per step.
2. Do the flow's steps from the catalog with `playwright-cli`. Use roles and visible text; the page
   has no `data-testid`.
3. Never reload the page. The UI updates by itself, and a reload would hide a missing update. If a
   step needs a CLI call (flow 6 adds to the queue), run
   `gxfixture gx <scenario|pid> server queue add <addr>`.
4. Compare the page with the flow's **Pass** lines. Report each line as seen or not seen.

### `playwright-cli` gotchas

- **Cookie by hand** (only for a copied config): set it by URL with `secure: true`, never a domain
  (it is `__Host-`), then `goto`. The command echoes the value, so drop its output:
  `eval "$(go run ./testutil/gxfixture env <pid> --show-secrets)" && playwright-cli -s=$GXF_BROWSER_SESSION run-code "async page => { await page.context().addCookies([{ name: '${GXF_WEB_COOKIE%%=*}', value: '${GXF_WEB_COOKIE#*=}', url: '$GXF_WEB_URL', secure: true }]) }" >/dev/null`
- **Print only an eval result:** `playwright-cli --raw -s=<browser_session> eval "() => document.title"`.
  `--raw` goes before the verb and drops the status and code lines.
- **Script files:** `run-code` has no `require` or `import`. Run one as
  `playwright-cli --raw -s=<session> run-code --filename=<absolute path>`, or the whole script is
  echoed back. Follow
  [Run a script file](../gx-playwright-cli/references/running-code.md#run-a-script-file).
- **Routes use the hash:** the page is `<web_url>/#/settings`, not `/settings`. A Settings section is
  `<web_url>/#/settings/s/<slug>`, for example `#/settings/s/access`. Without the hash the page says
  "404 page not found" or stays on "Loading page". Slugs (`config/registry/tree.go`): `project`, `agents`,
  `models`, `execution-queue`, `budget`, `pull-requests`, `evolve-and-recovery`, `desktop`,
  `notifications`, `slack`, `telegram`, `push`, `mental-health`, `access`, `keybindings`,
  `display-and-development`, `server`, `ticket-store`, `disk-space`, `watchdogs`, `checks`.
- **Framed refs carry a prefix:** a ref in an iframe is `f1e270`, not `e270`. Copy the ref exactly from
  the snapshot. A ref from an older snapshot fails with "Ref ... not found": take a new snapshot.
- **Role locators:** when a CSS selector or ref fails, use `run-code` with
  `page.getByRole('button', { name: /Dev mode/ }).click()`.
- **Verbs:** run `playwright-cli --help` once and read the verb list (`open`, `goto`, `snapshot`,
  `click`, `select`, `resize`, `screenshot`, `cookie-set`, `run-code`, `eval`, `close`). Do not
  grep the help per verb.

## 3. Stop the fixture

Follow [Stop the fixture](FIXTURE.md#stop-the-fixture), even when the flow failed.

## How the fixture behaves

Read this before you guess; each wrong guess costs a rebuild.

- **Stats data.** Use the `stats-page` scenario to look at the Stats page: every card has data,
  for projects `demo` and `docs-site`, and 4 days ago is a quiet day (Web performance excepted).
- **Fake disk.** Every scenario reads free space from `<disk_dir>/free`, one fake disk named
  `fixture disk`. It starts at `100G`, so no scenario shows a disk strip or holds dispatch unless a
  flow lowers it. The server rereads it about every 250ms. Write a size string (`15G`) to change it.
  The `disk-low` scenario also sets the project's cleanup command to a script that reads
  `<disk_dir>/clean`: a size string is written to `free` (the cleanup "frees" up to that value),
  `fail` prints a message and exits 1, and an empty or missing file does nothing. `hold` keeps the
  clean running (the "cleaning" state); change the value or remove the file to end it, with free
  space unchanged. Set `clean` first, then `free`. Write each file to a temp file and `mv` it over, so the server never reads half a file.
  `free` also takes `free/total` (`8G/500G`); the total defaults to `500G`.

- **Fake Claude login.** The `claude-login` scenario (`--shape ok`, the default) starts logged in.
  `--shape logged-out` and `--shape locked` (keychain) start blocked, with no Claude ticket agent.
  `--shape ending` shows the early warning, and `--shape no-subscription` is an API key login, which
  has no `claude_login`. `auth-method api-key` and `auth-method missing` stop all later login checks.
  Change the login with `go run ./testutil/gxfixture claude <scenario|pid> <action> [value]`; an
  unknown action lists the known ones. The output's `claude_login.calls_file` logs every fake `claude`
  and `security` call, and notifications are written to `chat_capture` and `push_capture` (push only once
  a device subscribes).
  Before you start a sign-in, `claude <scenario|pid> sign-in <mode>` picks how it goes: `ok` (the
  default) succeeds after any code, `bad-code` rejects the code and stays open, `refused-code` fails
  a second after the code, `fail` fails with no link, `hold-link` and `no-link` stay starting, and
  `hold-code` stays checking. An open sign-in keeps its mode, so cancel it first. `advance 60s`
  fails a `no-link` sign-in and `advance 15m` expires an open one.
  To restart the fixture's server, run `go run ./testutil/gxfixture claude <pid> restart`. It
  returns once the new server answers, with the same fake login and control files. Use it for every
  restart here.

- **App notices.** The `app-notices` scenario raises one notice per shape, except `stacked`: `--shape node-missing`
  (the default), `--shape skills-problem` and `--shape failed-migration` (project `gx`). To change
  the skills problem text on a running fixture, rewrite `<state_dir>/skills-install.json`
  (`{"problem":"..."}`) through a temp file and `mv`. `--shape new-version` starts with no notice:
  once the page is open, write a name such as `fixture-next` to `<app_notices_dir>/build` to raise
  "New version, reload"; empty the file to report the real build again. `--shape stacked` starts
  logged out of Claude with a low disk; write the build file the same way to add the new version row,
  and set the browser offline last for the Offline row. The open event stream survives that, so then
  run `page.evaluate(() => window.dispatchEvent(new Event('pageshow')))` to make the page reconnect.

- **Fake CPU and memory.** Every scenario reads them from `<health_dir>/system`, space-separated
  `key=value` pairs: `cpu=20` (percent busy, or `cpu=unavailable` for the unknown state), `mem=50`
  (percent used), optional `total=16G` (memory size) and `pressure=none|normal|warn|critical`. It
  starts at `cpu=20 mem=50 pressure=none`, so no scenario shows a warning unless a flow raises it.
  The server rereads it about every 100ms; the 12-reading average settles in about a second. An
  empty or malformed file is a failed read. Write it through a temp file and `mv`, as for the disk.
  The `health` scenario is `disk-low` plus one queued epic whose first ticket is held running by
  a fake agent, so `gxfixture gx health server queue pause` has a queue to pause.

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
- **CLI writes reach the server late.** `gxfixture gx <scenario|pid> tickets section/set/add` changes
  files, and the server picks them up some time later. Do not add `sleep` or `waitForTimeout`. Poll
  the page with `expect(...).toPass()` or `expect.poll`. The delay is a known gap, not a bug in your
  flow.
- **Epic summary.** The page summary is the epic body's `## Summary` section (`## Destination` for a
  map). A scenario's `epicMeta` writes only frontmatter, so set the summary with
  `gxfixture gx <scenario|pid> tickets section <epic> Summary -` after the fixture is up (see the
  late-write note above).
- **Find a locator from the failure.** On a locator failure, read
  `webui/test-results/<run>/<test>/error-context.md` first (the exact path is the one `gx brief`
  prints). It holds the page snapshot with the exact
  accessible names (for example "Done 03 timed 2m", not "03 timed"). Fix all the locators it shows
  before you re-run.

## Porting e2e flows

- Run one flow at a time with `gx brief -C webui playwright <file> <flow numbers>`. A whole-file
  run makes every wrong locator wait the full 60s timeout. `pnpm run e2e -- <filter>` is unreliable
  (the filter can be dropped and every flow runs), so do not use it.
- When you write an explore ticket for UI or e2e work, run the suite and check each locator and
  card placement against the running UI. Reading the code is not enough. Record which flows fail
  now.

## Reporting

Say which flows you ran, which Pass lines held, and which did not, with what the page showed
instead. If you find behavior the catalog does not describe, say so and do not edit the catalog from
here.
