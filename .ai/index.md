# AI Rules

**Web UI: format with `pnpm --dir webui format <files>` (Biome), paths relative to `webui`. Never
run prettier or `npx`.**

Web UI: name test-only helpers `*.testutil.ts(x)` (e.g. `diff/renderDiff.testutil.tsx`),
never plain `.ts` beside production code.

## Reading files

The harness elides the middle of a long `Read` ("... (N lines omitted)"), and code you did not see
gets edited blind. Read a whole file only when it is under 150 lines. Otherwise run `rg -n` first,
then `Read` with `offset` and `limit` around the match. Use line numbers or symbols the ticket
already names.

## Shell is zsh

An unquoted `$var` is not split into words in zsh, so `for p in "35 29"; do set -- $p` and
`P="playwright-cli -s=x"; $P open` fail. Use an array: `args=(a b); cmd "${args[@]}"`. Or split
on purpose with `${=var}`.

## Agent skills

### Issue tracker

Issues live as local markdown files outside the repo. There is no `.scratch/` directory and no
`gx tickets list` command. Use these instead:

- `gx tickets root` prints the current project's folder in the ticket store, not the store itself.
- `gx tickets epics` lists the epics.
- `gx tickets show <addr>` shows a ticket or an epic.

Never clip ticket output with `head`, `tail`, `sed` or `awk`: it drops sections without telling you.

- One part of a ticket: `gx tickets section <addr> <heading>`.
- One section across an epic: `gx tickets show <epic> --section <heading>`, not a loop over tickets.
- An epic's ticket list: `gx tickets show <epic> --brief`.
- Finding an epic: `gx tickets epics | rg <name>`.
- Validating: run `gx tickets validate <addr>` alone. Do not chain `show` to it.

See `~/.dotfiles/core/ai/skills/setup-elentok-skills/issue-tracker-local.md`.

### Hand-running changed gx code

The installed `gx` binary is older than the worktree, so it shows old behaviour. `gx check` and
`gx brief` are the exception: inside a gx checkout they build that checkout and run the build by
themselves (package `selfbuild`). That build never migrates the real config file on load; `go run .`
and `go build` still do, so give them a scratch `HOME` when a ticket adds a config migration.
When a ticket changes any other gx CLI code, hand-run the command with `go run . <cmd>`, not the
installed `gx`.

To hand-run a command that needs a server, use a fixture server:

1. Run `gx brief web-build`, and wait for it to finish.
2. Start `go run ./testutil/gxfixture --env <scenario>` as a background call, with stdout redirected
   to a file in your scratch folder.
3. Wait for the file to fill, then `source` it and run `go run . <cmd>` in the same shell.
4. Stop the fixture with `go run ./testutil/gxfixture stop "$GXF_PID"`.

For a fixture that already runs, get its env with `go run ./testutil/gxfixture env <pid>`, never `--env` again.

Never run a server command that acts on the live server (restart, stop, start, queue or any other
server write). The OS service manager is shared, so leave out service commands (install, start,
stop, restart) even with the fixture env; tests cover them. Scenarios and exported variables are in
`skills/gx-ui-check/FIXTURE.md`.

### Measuring real agents

Do not rebuild the setup by hand:

- `eval "$(scripts/scratch-server.sh start <dir>)"` builds this checkout and runs it as an isolated
  server (temporary `HOME`, state, data and `CODEX_HOME`). Run it from the folder the agents work
  in, which Codex then trusts. Use a short empty `<dir>`. End your agent sessions, then
  `scripts/scratch-server.sh stop <dir>`.
- `scripts/watch-changes.sh [-i <seconds>] [-d <seconds>] -- <command>` prints an
  epoch-millisecond line each time the command's output changes.
- `gx agents screen <session> --trim --tail <N>` prints the last N non-blank rows.

### Domain docs

Single-context: `GLOSSARY.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Adding a Migration step

- A change to the ticket or epic schema (field, enum value, section name) needs a new named step
  in `migrations/steps.go`. Add one; never rename or reuse a released step name.
- Then update `migrations/testdata/schema.snapshot`:
  `go test ./migrations -run TestSchemaSnapshot -update-schema-snapshot`. The guard test fails
  until you do.

## Adding a config key

A new config key must reach the settings page or be excluded with a reason:

1. Add its entry in `config/registry`, or an exclusion entry (with a reason) in
   `config/registry/exclusions.go`. The entry names its category, section and group; they must
   exist in the tree in `config/registry/tree.go`.
2. Regenerate the schemas:
   `go test ./config/registry -run TestGeneratedSchemas -update`.
3. Run the guard: `go test ./config -run TestSettingsGuard`. It names any key missing from the
   registry.

## Testing

- Test the packages you touched plus their direct importers (find importers with `findReferences`,
  see [gx-gopls](../skills/gx-gopls/SKILL.md)). Don't run `go test ./...` for a local change.
- ralph-loop's land step runs no tests: it only cherry-picks commits onto the feature branch. The
  full suite runs in CI (`.github/workflows/ci.yml`, on pushes and PRs to `main`): `make test`
  (`scripts/test.sh`: race, other Go, server and web unit tests side by side) and `make web-e2e`.
  With `GX_TEST_E2E=1`, `scripts/test.sh` starts e2e once race ends. `make test` includes the
  real-binary TUI suite (`testutil/gxfixture/tuiflows`, driven through `testutil/vtterm`).
  `scripts/test.sh` aims to stay within about 8 of 12 cores (no hard cap). Its Go steps use a CPU
  budget, half the cores by default; set `GX_TEST_CPUS=<n>` to change it. Every `gx brief go-test`
  run caps itself the same way (GOMAXPROCS at two fifths of that budget) unless the environment
  already sets GOMAXPROCS.
- Slow packages need a longer `-timeout` than the 60s used while iterating: `./testutil/gxfixture`
  needs `-timeout 400s` (the full run in `scripts/test.sh` uses `10m`). Pick the timeout before the
  first run; a too-short one only shows up as a panic after it expires.
- Test-writing rules shared with other projects are in `skills/gx-test-guidelines/SKILL.md`, and the
  portable Go test rules (test state, socket paths, clocks, real machine state, fakes on idle paths)
  are in `skills/gx-go-tests/SKILL.md`. The rules below are gx-only.
- **Default to no new Playwright flow.** Cover render and component logic with vitest and server
  rules with Go tests. A flow needs a real server round trip, browser layout, or a multi-page
  journey, and extends an existing flow when it can. `playwrightguard` fails above `maxFlows`. Before
  touching a Playwright file, read `gx-only-e2es` (`.claude/skills/gx-only-e2es/SKILL.md`).
- Ticket agents run changed-file `gx check` and never `gx check --full`. The epic's verify ticket,
  the proof and the person run `gx check --full`; the verify ticket runs it and the soak in the
  background and polls.
- `gx check --full` outlasts the 600 s shell cap, so start it with `run_in_background` from the first
  call, never foreground, piped or in a `( ... ) > file` wrapper. Load Monitor's schema with
  ToolSearch, wait with Monitor (no `sleep`/`until`/`pgrep` loops), read the output file once it
  ends, and stop the shell with TaskStop before reporting finished. Run it once: reuse the Results
  of sibling tickets rather than re-running it.
- Never run `go clean -cache` directly, use `gx brief go-clean-cache`.
- Once a targeted run passes, stop. Don't rerun the full suite to double-check.
- `gx brief go-test` and `gx check` cap the process count themselves: never add `-exec` there. Only a
  raw `go test` (the Makefile does) passes `scripts/proc-cap` as its `-exec` program. The cap is the current
  process count plus the headroom. The default headroom (800) lives only in `scripts/proc-cap`;
  `GX_PROC_HEADROOM` overrides it. A test binary that forks itself (a `TestMain` missing
  `servertest.RunSessionProcesses()` or `herdrfake.RunHelperProcess()`) fails fast under the cap
  instead of crashing the laptop. A package using `servertest` needs `servertest.RunSessionProcesses()` (or
  `cmdtest.Main`); the testmainguard check requires only that call.
- A cmd test package that reaches a unix socket, by bind or dial, must take the socket dir from
  `cmdtest.ShortTempDir` and call `cmdtest.Main` in `TestMain`.
- Verify with `gx check` in the foreground, unpiped. Iterate with `gx brief`. Never pipe, `tail` or
  background either. No extra pipe is needed: `gx brief` already prints the failing test names,
  the first assertion and the log path, and the guard hook refuses `gx brief ... | tail`.
- `server/` is the slowest package. Run it only when you touched `server/` or
  `server/servertest/`, and scope it with `-run` while iterating. A plain `go test ./server` runs
  the tests in parallel and takes about 2 minutes. In `gx check`, the `./server` tests alone take
  about 4 minutes.
- To time a package against a base ref (a verify story, a speed ticket), run
  `scripts/timing.sh ./server/ <base-ref>`. Do not build the runs or the load by hand. It takes
  several full runs, so start it with `run_in_background`.
- Tests must never read the developer's real Claude config (their `editorMode: vim` changes
  outcomes). Pass `HOME`, `CLAUDE_CONFIG_DIR` and the rest through config (`claudeenv.In(home)`
  returns the env entries for `server.Config.Env` or `exec.Cmd.Env`, with a vim-mode `~/.claude.json`
  as a canary: code that reads `HOME` instead of `CLAUDE_CONFIG_DIR` fails loudly). Never use
  `t.Setenv` or `os.Setenv` for these. `envguard/envguard_test.go` bans new process-env
  reads of `HOME`, `PATH`, `XDG_*`, `CLAUDE_CONFIG_DIR` and `CODEX_HOME`, `os.UserHomeDir()` and
  `exec.Command` without a `.Env =`; its allowlist lists what is left.
- Run web tests through `make web-test`. gx installs dependencies when it creates an iteration
  worktree, so web tests work in a fresh worktree. `make web-test` still installs first, at the cost
  of a slower run.
- `gx brief` tools: `go-test`, `go-build`, `go-vet`, `vitest`, `tsc`, `biome`, `playwright`,
  `web-build`, `conflicts`. Any other name exits 2 with `unknown tool`. Use
  `gx brief go-build ./...` and `gx brief go-vet ./cmd/...`, never `go build ./... | tail`. Use
  `gx brief web-build`, never `make web-build | tail`. Sort a failing Go test with
  `gx brief sort-failure <test> <pkg>`.
- Quiet web runs, from anywhere in the repo (always pass `-C webui`; the shell cwd persists between
  calls, so never `cd webui`):
  - `gx brief -C webui vitest src/epic`
  - `gx brief -C webui tsc`
  - e2e flows: `gx brief -C webui playwright disk.e2e.ts 76 77`. Bare flow numbers become one `-g`
    pattern. A number also matches a `test.describe` title, so it finds flows inside one; an
    unmatched number is refused. Never write `-g "^76\."`: Playwright matches `-g` against
    `[project] › file › title`, so a `^` anchor finds no tests. `file.e2e.ts:148` runs that location;
    a bare flow title is refused, so use `-g`. A failed run prints the command that re-runs only the
    failed flows. It adds the config and the line reporter. `--help` prints usage; `--list` shows
    flow titles. `gx agent guard-bash` refuses `pnpm e2e` and `pnpm run e2e`, because pnpm can drop
    the filter and run every flow.
  - Web build: brief builds a missing `webui/dist`, and the e2e global setup rebuilds a stale one.
    Do not run `make web-build` before `gx brief playwright`. When you need a build for something
    else, use `gx brief web-build` instead of an ad hoc `pnpm build`.
- Holder-socket tests (anything that binds `holder.sock`) use `shortTempDir` in `nativerunner` and
  `nativerunner/holder` tests. Rule: socket paths in `skills/gx-go-tests/SKILL.md`.
- Tests build repos with `testutil.TempRepo`. Rule: real machine state in `skills/gx-go-tests/SKILL.md`.

## Adding a server route

A new route needs all of these. A missing one fails a test, not the build:

- The route in the owning package's `Routes() []wire.Route` (`server/wire/route.go`: pattern,
  socket handler, web mode, web variant). `assembleRoutes` in `server/routes.go` gathers every
  package's list; a new package is added there. Routes of no subsystem live in `rootRoutes`
  (`server/rootroutes.go`). The web mode decides what the web mux serves.
- A CLI verb: `routeVerbs` in `cmd/server_parity_test.go` plus the command itself
  (`TestRouteTableHasCLIVerbs`).
- The allowlist in `TestWeb_EverythingElseIs404` (`server/web/web_test.go`).

Server tests: build fixtures with `servertest.WriteTicketWith` (`server/servertest/store.go`)
instead of hand-written helpers. A web test that needs a project repo also needs
`SetProjectRepoNoAutoMerge`; `newFFFixture` does not provide one. Rig traps:
[server-test-rigs.md](server-test-rigs.md).

A failed `servertest` test prints only the path of a kept copy of the server log (beside the
`gx brief` run log, else in the temp dir). `SERVERTEST_DUMP=1` prints the whole log too.

New idle-path or finish-path behaviour gets an off switch that is off by default in `servertest`
fakes. Rule: fakes on idle paths in `skills/gx-go-tests/SKILL.md`.

## Pauses

Pause only when gx cannot recover on its own. Every pause needs a web button that ends it, never
a gx CLI step. A new pause kind needs a row in the pause-to-verb table. See
[ADR 0042](../docs/adr/0042-few-pauses-all-recoverable-from-the-web.md).

## Web UI is primary

No web copy or flow sends the person to the TUI, a terminal or a `gx` CLI command.
In specs and questions, name the exact surface (web Screen view, TUI Agents tab or a shell),
not just "terminal". Pause buttons: see [Pauses](#pauses).

## Package map

The map is in [packages.md](packages.md) and [packages-server.md](packages-server.md) (the `server/`,
tickets and Schedules packages): what each package holds and may import. Read both with the file
read tool (Read) before you look for or add a package.

## File size

Keep a Go source file under about 1000 lines. When one grows past that, move a cohesive group of
declarations into a new file in the same package (for example `server/sessionstate.go` out of
`server/sessions.go`). Moves only: don't change behaviour in the same commit.

`sizeguard` (a test-only package) fails when a limit is passed; never raise a limit. Run
`gx check --kind guards` (seconds) after adding lines or waits. It runs the
size, sleep, env, old-word, Playwright and setstate guards, and the skill text tests (`./skills`,
`./skills/skilltext`, `./skills/skilltext/designtext`) when a skill or agent doc changes. A per-file or
per-type breach is fixed by splitting. The package measures count only files directly in the
directory (a subdirectory is its own total). Source lines: non-test files only; move code to another
package or delete it. Test lines and `Test` funcs: test files only; trim, merge into table tests, or
move tests with their code. Files: both kinds; merge files or move code. Splitting a file cannot
lower a package measure (it raises the file count). Take the fix and the largest files from
sizeguard's line ("pkg: measure N, limit M, over by K"), not from this paragraph.

Defaults per package (a directory of tracked `.go` files, `_test` packages and `package main`
included): 50 files, 4,500 source lines, 5,000 test lines, 180 `Test` funcs. Per file: 1000 lines
(test files count). Per type: 50 declared methods (test-file methods and promoted methods ignored).
Its exception list is empty and stays that way unless a split is proven infeasible.

## Core principle: gx must be visually beautiful

Beauty is a requirement, not polish. A feature that works but looks cluttered is not done.

- Before adding UI, check how it sits next to what is already on screen (headers, footer, panels).
- Prefer fewer visual elements: color and weight over boxes, pills and extra glyphs.
- Show only what the person needs right now. Move details (pids, versions, debug info) to the help
  dialog or a modal.
- When unsure, render the screen (e.g. in tmux) and look at it before calling the work done.

## Web UI

Before adding or changing a page or component in `webui/`, read `webui/README.md`. Two rules apply
to every page:

- A page that shows server data repaints from a `sessionStorage` copy after a reload
  (`webui/src/pageCache.ts`).
- A page without data yet shows the centered `Spinner`, never skeleton placeholders.

Testing a click on a Chakra menu item needs `waitFor`. See "Testing a Chakra menu" in
`webui/README.md`.

Before adding or changing a text box (an input or textarea a person types in), read
`docs/text-boxes.md`.

Web checks:

- Type-check with `gx brief -C webui tsc`, not a hand-built `pnpm exec tsc ... | tail`.
  The webui has no `typecheck` pnpm script.
- The web UI formats with Biome (`webui/biome.jsonc`: no semicolons, double quotes, width 100).
  `pnpm --dir webui run lint` runs the linter.
  `gx check` runs `gx brief -C webui biome`, which fails on any finding, infos included.
  Run `pnpm --dir webui format <files>`, with paths relative to `webui`. `gx check --kind format`
  does the same. Never run prettier or npx.
- `make web-types` writes `webui/src/generated/server.ts` from `server/wire` and
  `webui/src/generated/ops.ts` from `server/wire/ops`. The `server/wire` entry has the frontmatter
  `export * from './ops';`, so web code keeps importing `generated/server`. A new tygo package under
  `server/wire` needs its own `tygo.yaml` entry with its `type_mappings`. tygo emits `any` for a
  constant or alias from another package, so give wire types literal values and map cross-package
  types in `type_mappings` (a wire type used by a `server` type needs an `import type` in the
  `server` entry's `frontmatter` too). Check `git diff` for `any`.
  `gx check` fails on stale generated web types (`scripts/webtypes-check.sh`). It leaves the
  regenerated files in the tree: review and commit them, then rerun `gx check`.
  tygo makes a TypeScript union only when every constant in the block starts with the full type
  name (tygo v0.2.21 also needs 2 or more such constants). Otherwise the type is `string`, which
  `TestGeneratedStringTypesAreAllowlisted` fails unless the type is in `stringTypes`.
  `scripts/webtypes-diff.sh <base-sha>` regenerates the types on a base commit and on the working
  tree and compares them.
  `tygo.yaml` lists wire files, so moving a type to another file drops it from the generated
  TypeScript silently. `TestTygoCoversWireTypes` and `TestGeneratedTypesAreUnique`
  (`server/wire/tygo_test.go`) cover every tygo package under `server/wire`. The first fails when a
  listed file is gone or has no exported types, or an exported type sits in an unlisted file and is
  not in the shared `notGenerated` list. The second fails when a type name is declared twice across
  the generated files.
- Run the whole e2e suite with `make web-e2e`. It always rebuilds the web bundle first. The guard
  refuses the `pnpm` form, which can drop the filter. For single flows use `gx brief playwright`.

## UI

- See ./design-system.md for UI work
- Don't show any keymaps on the statusbar, only "? help"
- Whenever possible prefer the LSP tool over grepping, see [gx-gopls](../skills/gx-gopls/SKILL.md)
- Run Go tests per package (`go test ./<pkg>/...`), never `go test ./...`: the whole repo is slow
  and loud, and has caused context blowups. Never add `-v`.
- Transient feedback uses `ui/notify` (not `m.statusMsg`):
  emit `notify.Info/Success/Warning/Error/Progress()` as `tea.Cmd`
- Avoid creating `New()` functions and prefer more descriptive functions, e.g.
  `log.NewModel()`, `keys.NewManager()`, ...
