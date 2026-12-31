# AI Rules

**Web UI: format with `pnpm --dir webui format <files>` (Biome), paths relative to `webui`. Never
run prettier or `npx`.**

Web UI: name test-only helpers `*.testutil.ts(x)` (e.g. `diff/renderDiff.testutil.tsx`),
never plain `.ts` beside production code.

## Reading files

`Read` elides the middle of a long file, and unseen code gets edited blind. Read a whole file only
under 150 lines. Otherwise `rg -n` first, then `Read` with `offset` and `limit`.

## Shell is zsh

An unquoted `$var` is not split into words in zsh, so `for p in "35 29"; do set -- $p` and
`P="playwright-cli -s=x"; $P open` fail. Use an array: `args=(a b); cmd "${args[@]}"`. Or split
on purpose with `${=var}`.

## Agent skills

### Issue tracker

Issues are markdown files outside the repo: no `.scratch/` directory, no `gx tickets list`.

- `gx tickets root` prints the current project's folder in the ticket store, not the store itself.
- `gx tickets epics` lists the epics.
- `gx tickets show <addr>` shows a ticket or an epic.

Never clip ticket output (`head`, `tail`, `sed`, `awk`): sections drop silently.

- One ticket section: `gx tickets section <addr> <heading>`.
- One section across an epic: `gx tickets show <epic> --section <heading>`.
- An epic's ticket list: `gx tickets show <epic> --brief`.
- Find an epic: `gx tickets epics | rg <name>`.
- Run `gx tickets validate <addr>` alone, not chained to `show`.

### Hand-running changed gx code

The installed `gx` is older than the worktree. Only `gx check`, `gx brief`,
`gx tickets mock check|repair` and the server's mock review build and run the checkout (package
`selfbuild`), without migrating the real config; `go run .` and `go build` do migrate it, so give
them a scratch `HOME` when a ticket adds a config migration. Hand-run other changed CLI code with
`go run . <cmd>`.

To hand-run a command that needs a server, use a fixture server:

1. From the repo root, run `go run ./testutil/gxfixture start <scenario>` in one shell call with a
   time limit of 600000 ms (field names: the Tool names table of
   `skills/gx-local-tracker.md`). It returns when the fixture is ready.
2. Run the command with `go run ./testutil/gxfixture gx <scenario|pid> <cmd>`.
3. Stop the fixture with `go run ./testutil/gxfixture stop <pid>`.

In Codex, run `gxfixture` and `playwright-cli` commands escalated from the start. `start` builds `gx`
and, when needed, the web UI, so to hand-run changed gx code, stop the fixture and start it again.
Never run a web build in parallel with a Go test, and `start` can build.

Never run a server command that acts on the live server (restart, stop, start, queue or any other
write). The OS service manager is shared, so no service commands (install, start, stop, restart),
even through `gxfixture gx`. Scenarios, flags and output fields: `skills/gx-ui-check/FIXTURE.md`.

### Measuring real agents

Use these, don't rebuild them:

- `eval "$(scripts/scratch-server.sh start <dir>)"` runs this checkout as an isolated server. Run it
  from the folder the agents work in (Codex then trusts it), with a short empty `<dir>`. End your
  agent sessions, then `scripts/scratch-server.sh stop <dir>`.
- `scripts/watch-changes.sh [-i <seconds>] [-d <seconds>] -- <command>` timestamps each output change.
- `gx agents screen <session> --trim --tail <N>` prints the last N non-blank rows.

### Domain docs

Single-context: `GLOSSARY.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Adding a Migration step

A ticket or epic schema change (field, enum value, section name) needs a new step in
`migrations/steps.go`; never rename or reuse a released step name. Then update the snapshot
(a guard test fails until you do):
`go test ./migrations -run TestSchemaSnapshot -update-schema-snapshot`.

## Adding a config key

A new key reaches the settings page or is excluded with a reason:

1. Add an entry in `config/registry`, or an exclusion with a reason in
   `config/registry/exclusions.go`. Its category, section and group must exist in
   `config/registry/tree.go`.
2. Regenerate the schemas:
   `go test ./config/registry -run TestGeneratedSchemas -update`.
3. Run the guard, which names missing keys: `go test ./config -run TestSettingsGuard`.

The key is also wired in these places. Follow a similar key, such as `ticket-store.push-remote`:

- Config struct (`config/ticket_store.go` for that key), raw parsing in `config/rawconfig.go`, and
  the default and copy in `config/config.go`.
- Its label in `config/registry/labels.go`, and the tests that list keys:
  `config/registry/registry_test.go` and `config/registry/entries_agents_test.go`.
- A key that takes effect live: `server/settings/settings.go`, the changed-key list in
  `server/settings/reload.go`, and `liveKeys` in `config/registry/live_keys_test.go`. A key with no
  live reader needs `Restart: true` on its entry.

## Testing

- Test the packages you touched plus their direct importers (find importers with `findReferences`,
  see [gx-gopls](../skills/gx-gopls/SKILL.md)). Use `gx brief go-test` with a scoped `-run` on
  neighbour packages, never raw `go test` or `go test ./...`, and never add `-v`; `gx check` is the
  only whole-package run. Once a targeted run passes, stop.
- ralph-loop's land step only cherry-picks, with no tests. CI (`.github/workflows/ci.yml`) runs
  `make test` (`scripts/test.sh`, which includes the real-binary TUI suite
  `testutil/gxfixture/tuiflows`) and `make web-e2e`. `scripts/test.sh` budgets half the cores
  (`GX_TEST_CPUS=<n>` overrides); `gx brief go-test` caps itself with GOMAXPROCS unless it is set.
- Slow packages need a longer `-timeout` than the 60s used while iterating: `./testutil/gxfixture`
  needs `-timeout 400s` (the full run in `scripts/test.sh` uses `10m`), and a whole run of
  `./server/prflow` (about 263s) or `./server/merge` (about 301s) needs `-timeout 600s`. Pick the
  timeout before the first run; a too-short one only shows up as a panic after it expires.
- Shared test-writing rules: `skills/gx-test-guidelines/SKILL.md`; portable Go test rules:
  `skills/gx-go-tests/SKILL.md`. The rules below are gx-only.
- Fixture tests drive the running server through `apiclient` (`apiclient.New(r.Socket)`, never
  `r.Gx` or `r.TryGx`), because the spawn guard (`spawnguard`) refuses a new spawn. Never raise a
  seed or wrap the helper to get round the guard.
- The spawn guard counts `testutil.MustGitExported`. Other git helpers (`testutil.TempRepo`,
  `testutil.CommitAll`) start processes too, uncounted. `testutil.RepoLog` (commit subjects) and
  `testutil.TempEmptyBareRepo` need none.
- **Default to no new Playwright flow.** Cover render and component logic with vitest and server
  rules with Go tests. A flow needs a real server round trip, browser layout, or a multi-page
  journey, and extends an existing flow when it can. `playwrightguard` fails above `maxFlows`. Before
  touching a Playwright file, read `gx-only-e2es` (`.claude/skills/gx-only-e2es/SKILL.md`).
- Only the epic's verify ticket, the proof and the person run `gx check --full`; ticket agents run
  changed-file `gx check`. It outlasts the 600 s shell cap, so start it with `run_in_background`
  from the first call, with no pipe and no `( ... ) > file` wrapper. End the turn and wait for the
  completion notice: no Monitor and no `sleep`, `until` or `pgrep` loop. Then read the output file,
  and stop the shell with TaskStop if it is still listed, before reporting finished. Reuse sibling
  tickets' Results instead of re-running it.
- Never run `go clean -cache` directly, use `gx brief go-clean-cache`.
- `gx brief go-test` and `gx check` cap the process count themselves: never add `-exec` there. A raw
  `go test` (the Makefile) passes `$PWD/scripts/proc-cap` as `-exec`, default headroom 800
  (`GX_PROC_HEADROOM` overrides). The path must be absolute, because `go test` runs it from each
  package's directory. A test binary that forks itself fails under the cap: `TestMain` needs
  `servertest.RunSessionProcesses()` (or `cmdtest.Main`) for `servertest`, and
  `herdrfake.RunHelperProcess()` for `herdrfake`.
- Socket paths must be short (rule in `skills/gx-go-tests/SKILL.md`). A cmd test package that
  binds or dials a unix socket takes the dir from `cmdtest.ShortTempDir` and calls `cmdtest.Main`
  in `TestMain`. `nativerunner` and `nativerunner/holder` tests that bind `holder.sock` use
  `shortTempDir`.
- `server/` is the slowest package: run it only when you touched `server/` or `server/servertest/`,
  scoped with `-run`. In `gx check`, the `./server` tests alone take about 4 minutes.
- To time a package against a base ref (a verify story, a speed ticket), run
  `scripts/timing.sh ./server/ <base-ref>`. Do not build the runs or the load by hand. It takes
  several full runs, so start it with `run_in_background`.
- Tests must never read the developer's real Claude config. Pass `HOME`, `CLAUDE_CONFIG_DIR` and the
  rest through config (`claudeenv.In(home)`, for `server.Config.Env` or `exec.Cmd.Env`), never
  `t.Setenv` or `os.Setenv`. `envguard/envguard_test.go` bans new process-env reads and `exec.Command` without
  a `.Env =`.
- `gx brief` tools: `go-test`, `go-build`, `go-vet`, `vitest`, `tsc`, `biome`, `playwright`,
  `web-build`, `conflicts`. Use them instead of piped `go build`, `go vet` or `make web-build`.
  Sort a failing Go test with `gx brief sort-failure <test> <pkg>`.
- Quiet web runs, from anywhere in the repo (pass `-C webui`, never `cd webui`):
  - `gx brief -C webui vitest src/epic`
  - `gx brief -C webui tsc`
  - e2e flows: `gx brief -C webui playwright disk.e2e.ts 76 77`. Bare numbers become one `-g`
    pattern, also matching `describe` titles. `file.e2e.ts:148` runs that location; pass a title
    with `-g`, never with `^`. `--list` shows titles. `gx agent guard-bash` refuses `pnpm e2e` and
    `pnpm run e2e`, which can drop the filter.
  - Web build: brief builds a missing `webui/dist`, and the e2e global setup rebuilds a stale one.
    Do not run `make web-build` before `gx brief playwright`. When you need a build for something
    else, use `gx brief web-build` instead of an ad hoc `pnpm build`.
- `-v` on `gx brief` prints what passing and failing tests logged: `t.Log` for `go-test`, console
  output (`stdout` and `stderr`) for `vitest` and `playwright`. In `playwright`, a page's console
  shows only when the test forwards it (`page.on('console', ...)`).
- Tests build repos with `testutil.TempRepo`. Rule: real machine state in `skills/gx-go-tests/SKILL.md`.

## Adding a server route

A new route needs all of these; a missing one fails a test, not the build:

- The route in the owning package's `Routes() []wire.Route` (`server/wire/route.go`), gathered by
  `assembleRoutes` (`server/routes.go`; add new packages there). Routes of no subsystem go in
  `rootRoutes` (`server/rootroutes.go`).
- For every route with a socket `Handler`, a CLI verb with a `--json` flag, in the same change: the
  command plus `routeVerbs` in `cmd/server_parity_test.go`. A web-only route (no socket handler)
  needs none. Before finishing the ticket that adds the route, run
  `gx brief go-test -run '^TestRouteTableHasCLIVerbs$' ./cmd`. A ticket that adds a route names its
  verb, lists that test in its acceptance criteria, and never specifies such a verb without
  `--json`.
- For a web-served route, an entry in the `webAllowed` list of `TestWeb_EverythingElseIs404`
  (`server/web/web_test.go`).

The `Web` field of `wire.Route` decides what the web mux serves. Unset, it is `WebNone`:
socket-only. The web mux does not serve the route, and it must not be in the allowlist. The
web-served modes are:

- `WebRead`: a read served with `Handler`.
- `WebWrite`: a write served with `WebHandler`, or `Handler` when `WebHandler` is nil.
- `WebPublic`: a web-only route served with `WebHandler` before the login check.
- `WebReadPrefix`: a web-only GET behind the login, matched by path prefix on the raw escaped path
  and served with `WebHandler`. The pattern ends in `/`.

The allowlist test walks only routes with a socket `Handler`, so a web-only route (nil `Handler`)
needs no entry. After you add or change a route, run
`gx brief go-test -run '^TestWeb_EverythingElseIs404$' ./server/web`. Run it in the implement
ticket, not only in a later full run.

Server tests: build fixtures with `servertest.WriteTicketWith` (`server/servertest/store.go`)
instead of hand-written helpers. A web test that needs a project repo also needs
`SetProjectRepoNoAutoMerge`; `newFFFixture` does not provide one. Rig traps:
[server-test-rigs.md](server-test-rigs.md).

A failed `servertest` test prints the path of the server log; `SERVERTEST_DUMP=1` prints it whole.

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

`sizeguard` fails when a limit is passed; never raise one. Run `gx check --kind guards` (seconds)
after adding lines or waits: size, sleep, env, old-word, Playwright and setstate guards, plus skill
text tests when a skill or agent doc changes. Its failure line names the measure and limit. Split
files for a per-file or per-type breach. Package measures count one directory, so splitting does not
help: move or delete code, merge files, trim or merge tests.

Defaults per package (tracked `.go` files in the directory): 50 files, 4,500 source lines, 5,000
test lines, 180 `Test` funcs. Per file: 1000 lines. Per type: 50 methods. No exceptions unless a
split is proven infeasible.

## Core principle: gx must be visually beautiful

A feature that works but looks cluttered is not done.

- Check new UI against what is already on screen; render it (e.g. in tmux) when unsure.
- Prefer color and weight over boxes, pills and glyphs.
- Show only what the person needs now; details go to the help dialog or a modal.

## Web UI

Before adding or changing a page or component in `webui/`, read `webui/README.md`. Two rules apply
to every page:

- A page that shows server data repaints from a `sessionStorage` copy after a reload
  (`webui/src/pageCache.ts`).
- A page without data yet shows the centered `Spinner`, never skeleton placeholders.

A new web route is registered in several places: see "Adding a web route" in `webui/README.md`.

Before adding or changing a text box (an input or textarea a person types in), read
`docs/text-boxes.md`.

Web checks:

- Type-check with `gx brief -C webui tsc`; the webui has no `typecheck` pnpm script.
- `gx check` runs Biome (`webui/biome.jsonc`) and fails on any finding, infos included.
  `gx check --kind format` formats; `pnpm --dir webui run lint` lints.
- `make web-types` writes `webui/src/generated/server.ts` and `ops.ts` from `server/wire` and
  `server/wire/ops`. A new tygo package under `server/wire` needs a `tygo.yaml` entry with
  `type_mappings`. tygo emits `any` for another package's constant or alias: use literal values and
  map the types (plus an `import type` in the `server` entry's `frontmatter`), then check `git diff`
  for `any`. `gx check` fails on stale types: commit the regenerated files and rerun.
  `scripts/webtypes-diff.sh <base-sha>` compares against a base commit.
- tygo makes a union only when 2 or more constants all start with the full type name; else
  `string`, which `TestGeneratedStringTypesAreAllowlisted` fails unless listed in `stringTypes`.
  `tygo.yaml` lists wire files, so a moved type silently drops out; `server/wire/tygo_test.go`
  catches that (list intentional omissions in `notGenerated`) and duplicate type names. The guards
  step of `gx check` runs these and the other static wire type tests.

## UI

- See ./design-system.md for UI work
- Don't show any keymaps on the statusbar, only "? help"
- Transient feedback uses `ui/notify` (not `m.statusMsg`):
  emit `notify.Info/Success/Warning/Error/Progress()` as `tea.Cmd`
- Avoid creating `New()` functions and prefer more descriptive functions, e.g.
  `log.NewModel()`, `keys.NewManager()`, ...
