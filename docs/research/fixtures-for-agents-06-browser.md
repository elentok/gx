# fixtures-for-agents/06: how an Agent gets a browser for `playwright-cli`

Read and probed on 2026-12-28, checkout `d7ff80f13`, `@playwright/cli` 0.1.23 (its own
`playwright-core` 1.65.0-alpha-2026-10-30), macOS, Claude Code session. Codex was not tried.

Paths below:

- `$CLI` = `<npm global>/node_modules/@playwright/cli`
- `$PW` = `$CLI/node_modules/playwright-core/lib`
- `coreBundle.js:N` = `$PW/coreBundle.js`, line N

## Short answer

- **Add no browser code.** Do not detect a browser, export a path or document a Chrome path.
- In this repo the fix is already committed: `.playwright/cli.config.json` picks Playwright's own
  Chromium (`channel: chromium`), so Chrome is not needed. It works when `open` runs from the
  worktree root.
- What is left is skill text: remove a stale claim, and say what to run for the two launch errors.

## Today's state against the ticket

- "Chrome is at `~/Applications`" is no longer true: it is at `/Applications/Google Chrome.app`, and
  `~/Applications/Google Chrome.app` does not exist. The CLI only ever looked in `/Applications`
  (`coreBundle.js:34918-34921`, `35139-35141`).
- So plain `open` now works even without a config (probe `plain`).
- "`chrome-for-testing` is not installed": the CLI needs `chromium-1252`
  (`$CLI/node_modules/playwright-core/browsers.json`), which is in the cache today. `--browser=chromium`
  works (probe `cr`).
- "The cache holds chromium-1208..1248": today it holds 1248, 1252 and 1255.
- `PLAYWRIGHT_BROWSERS_PATH` is not set in this agent session; the default cache is used.
- `gx-playwright-cli/SKILL.md` ("Open parameters") still says the `chrome` channel "is not installed
  here". That is stale.

## What playwright-cli supports

Ways to pick the browser, in `resolveCLIConfigForCLI` (`coreBundle.js:75051-75097`). Later wins:

1. Built-in default: Chromium, channel `chrome`, the system Google Chrome (`75105-75111`).
2. Global file `~/.playwright/cli.config.json` (`75076-75081`).
3. One project file: `--config`, else `./.playwright/cli.config.json`, else `PLAYWRIGHT_MCP_CONFIG`
   (`75052-75058`, `75073-75082`).
4. `PLAYWRIGHT_MCP_*` variables, such as `PLAYWRIGHT_MCP_BROWSER` and
   `PLAYWRIGHT_MCP_EXECUTABLE_PATH` (`75083`, `75265-75284`).
5. Flags: `--browser` (`75063`, `75084`).

Facts that matter:

- The project file is looked up in the **current directory only**, with no walk up to parents
  (`75054`).
- When that file exists, `PLAYWRIGHT_MCP_CONFIG` is ignored (probe `ignored`).
- Variables beat the project file (probe `envwins`).
- There is **no `--executable-path` flag** (`Unknown option`, probe `flag`). A path is set only by the
  variable or by the config key `browser.launchOptions.executablePath`.
- `--browser=chromium` is accepted although `--help` does not list it. It means channel
  `chrome-for-testing`, the same downloaded build (`75158-75159`).
- Sessions are scoped by "workspace": the nearest parent directory that holds `.playwright`, up to 10
  levels (`$PW/tools/cli-client/registry.js:137-162`). From a subdirectory of the worktree a command
  still finds the session. From outside it does not (probe `ws`).
- The session list lives under `$HOME` (`registry.js:122-132`), so a command with another `HOME` does
  not find the session (probe `home`).
- The CLI never downloads a browser by itself.

## When the repo config is used

| `open` runs from | Config used | Browser |
| --- | --- | --- |
| Worktree root | yes | Playwright Chromium |
| Subdirectory, such as `webui/` | **no** | system Chrome (probe `sub`) |
| Fixture demo repo or other temp dir | **no** | system Chrome (probe `plain`) |
| Another gx worktree | its own committed file, if its branch has `ad61b9d20` | Playwright Chromium |
| Another project with only the installed gx skills | **no** (nothing installs it) | system Chrome |

Without the config a fixture `web_url` also loses `ignoreHTTPSErrors` (ticket 07's subject).

## Who launches a browser today

- `gxfixture open` runs `playwright-cli -s=<worktree name> open about:blank` with no `--config`, no
  `cmd.Dir` and no extra env (`testutil/gxfixture/fixturectl/open.go:56-65,70-91`). So it takes the
  caller's directory. `go run ./testutil/gxfixture open` from the root gets the repo config.
  `--webkit` adds `--browser=webkit`.
- The fixture's `env` passes the real `PLAYWRIGHT_BROWSERS_PATH`, because it replaces `HOME`
  (`testutil/gxfixture/env.go:46-50,78-92`).
- `gx mock shot`, `look` and `save` drive a session that the Agent already opened, in the caller's
  directory (`cmd/mock/shot.go`, `mock.go`, and `--help`).
- The mock-check run does a preflight `open` and `close` in the worktree root
  (`tickets/mockrun/real.go:27`, `mockcapture/preflight.go:32-48`).
- Skills: `gx-ui-check` section 0 runs `playwright-cli -s=preflight open about:blank` and asks the
  Person when it fails. `gx-prototype` `MOCK.md` runs `playwright-cli open` and `open --mobile`.
  `gx-prototype` `UI.md` says to open a session and run every later command from the same directory.

## Browser builds and version bumps

- Cache: `PLAYWRIGHT_BROWSERS_PATH`, else `~/Library/Caches/ms-playwright`.
- The CLI and the web UI tests use **different builds**: `playwright-cli` needs 1252,
  `webui`'s `@playwright/test` 1.64.1 needs 1248 (`webui/pnpm-lock.yaml`, both `browsers.json`,
  `playwright-cli install-browser --list`).
- `make web-e2e` installs only the web UI's build. A `webui` version bump does nothing for the CLI.
- A CLI upgrade can need a new revision. `open` then fails until
  `playwright-cli install-browser chromium` is run once on that machine.
- Installing does not remove builds that another Playwright install still refers to
  (`coreBundle.js:35254`, `35496-35511`; read, not run).

### The errors

Build missing (probe `none`, run with an empty cache directory):

```
Error: Browser "chromium" is not installed; expected executable at <cache>/chromium-1252/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing. Run `playwright-cli install-browser chromium` to install
```

With `--browser=chromium` the name in both places is `chrome-for-testing`. The text is wrapped in a
Node stack trace, exit 1.

No system Chrome, no config (from source, `coreBundle.js:35146-35149`; not run, Chrome is here):

```
Chromium distribution 'chrome' is not found at /Applications/Google Chrome.app/Contents/MacOS/Google Chrome
Run "npx playwright install chrome"
```

That hint is bad for Agents: `npx` is forbidden here, and it installs system Chrome.

## Options

| Option | Verdict |
| --- | --- |
| Document a Chrome path (skill) | No. Machine-specific, and it already went stale once. |
| `gxfixture` detects a browser and exports it (ticket's direction) | No. It repeats Playwright's lookup. `open` does not use the exported env. The variable would override every project config. It helps only inside fixtures. |
| `gxfixture open` passes `--config=<worktree>/.playwright/cli.config.json` | Not needed: `go run ./testutil/gxfixture` already runs from the root. |
| Global `~/.playwright/cli.config.json` | No. gx cannot ship it, it is hand-built setup, and it moves the session workspace of every project under home that has no `.playwright`. |
| gx sets `PLAYWRIGHT_MCP_BROWSER` for agent sessions | No. Product code for a test setting, it overrides project choices, and it misses sessions gx did not start. |
| **Committed project config (exists) plus correct skill text** | **Yes.** No new code. |

## Recommendation

Skill text only:

1. `gx-playwright-cli`, "Open parameters": replace the stale paragraph with:
   - In gx, run `open` from the worktree root: the config there picks Playwright's Chromium.
   - In a project with no config, `open` uses system Google Chrome. On "distribution 'chrome' is not
     found", run `playwright-cli open --browser=chromium`. Never follow the `npx` hint.
   - On `Browser "..." is not installed`, run the `playwright-cli install-browser ...` command that the
     error prints, once, then retry.
2. `gx-ui-check` section 0: run the preflight from the worktree root, and try the printed
   `install-browser` command before asking the Person.

`gx-playwright-cli` and `gx-prototype` are used outside this repo, and so are the mock checks in
`gx-implement` and `gx-verify-epic` ("Projects without the gx fixture"). The mock checks reach item 1
through `gx-ui-check/MOCK-CHECK.md`, which links `gx-playwright-cli`. `gx-prototype` (`UI.md`,
`MOCK.md`) calls `open` but has **no link** to it, so it needs one line that points to "Open
parameters". `gx-ui-check` itself is about gx only.

Choice for the Person or the design: may an Agent run `install-browser` without asking? It downloads a
browser into the shared cache. Recommended: yes, only when the error asks for it.

### Command in the recommendation

`playwright-cli install-browser [browser]`: "Install browser". Options: `--with-deps`, `--dry-run`,
`--list`, `--force`, `--only-shell`, `--no-shell`. Only `--help` and `--list` were run.

## Notes for other tickets

- Ticket 04 (`gxfixture gx`): it runs in the demo repo with the fixture's `HOME`. A
  `gx mock shot|look|save -s <session>` run through it would not find a session opened in the worktree
  (probes `ws` and `home`; the combination itself was not run).
- Ticket 09 ("browser is not open"): a sourced fixture env (other `HOME`) and a command from outside
  the worktree both give exactly that error. Whether the reported sessions did this was not checked.
- Ticket 07: `ignoreHTTPSErrors` comes only from the repo config.

## Not verified

- Codex: nothing was run there. The same config and lookup apply by source. Sandbox launch failure is
  ticket 08. A Codex session would run, from the worktree root,
  `playwright-cli -s=codex-check open about:blank`, then `playwright-cli -s=codex-check close`.
- A fixture page was not opened.
- `install-browser` was not run.
- The "no system Chrome" error was not reproduced.
- Linux and Windows were not tried.
- When Chrome moved from `~/Applications`, and why the old cache lacked build 1252, were not traced.

## Probe commands

`$W` is a checkout of this repo, `$P` an empty scratch directory. Every opened session was closed with
`playwright-cli -s=<name> close` from the directory that opened it.

`$P/fakehome/.playwright/cli.config.json`:

```json
{ "browser": { "browserName": "chromium", "launchOptions": { "channel": "chromium" } } }
```

Setup:

```bash
mkdir -p $P/plain $P/empty-browsers $P/fakehome/.playwright
```

Versions and cache:

```bash
playwright-cli --version
playwright-cli open --help
playwright-cli install-browser --list
ls ~/Library/Caches/ms-playwright
```

Launch probes (each line starts in the directory shown). `playwright-cli list --all` shows the
`browser-type` of each open session.

```bash
cd $W && playwright-cli -s=r06-root open about:blank                      # root: chromium
cd $P/plain && playwright-cli -s=r06-plain open about:blank               # plain: chrome
cd $W/webui && playwright-cli -s=r06-sub open about:blank                 # sub: chrome
cd $P/plain && playwright-cli -s=r06-cr open --browser=chromium about:blank  # cr: chrome-for-testing
cd $P/plain && PLAYWRIGHT_BROWSERS_PATH=$P/empty-browsers playwright-cli -s=r06-none open --browser=chromium about:blank
cd $W && PLAYWRIGHT_BROWSERS_PATH=$P/empty-browsers playwright-cli -s=r06-none2 open about:blank
cd $P/plain && PLAYWRIGHT_MCP_CONFIG=$W/.playwright/cli.config.json playwright-cli -s=r06-envcfg open about:blank  # chromium
cd $P/plain && PLAYWRIGHT_MCP_BROWSER=chromium playwright-cli -s=r06-envbr open about:blank     # chrome-for-testing
cd $P/plain && PLAYWRIGHT_MCP_EXECUTABLE_PATH=/nonexistent/chrome playwright-cli -s=r06-envexe open about:blank  # fails
cd $P/plain && PWTEST_CLI_GLOBAL_CONFIG=$P/fakehome playwright-cli -s=r06-global open about:blank  # chromium
cd $W && PLAYWRIGHT_MCP_CONFIG=/nonexistent.json playwright-cli -s=r06-ignored open about:blank  # ignored: opens
cd $W && PLAYWRIGHT_MCP_EXECUTABLE_PATH=/nonexistent/chrome playwright-cli -s=r06-envwins open about:blank  # envwins: fails
cd $P/plain && playwright-cli -s=r06-flag open --executable-path=/nonexistent about:blank  # flag: Unknown option
```

Session scoping:

```bash
cd $W && playwright-cli -s=r06-ws open about:blank
cd $P/plain && playwright-cli -s=r06-ws snapshot                          # ws: not open
cd $W && playwright-cli -s=r06-home open about:blank
cd $W && HOME=$P/fakehome playwright-cli -s=r06-home snapshot             # home: not open
```

`PWTEST_CLI_GLOBAL_CONFIG` is a test hook of the CLI. It was used so that no file under the real home
was written.
