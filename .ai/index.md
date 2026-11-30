# AI Rules

**Web UI: format with `pnpm --dir webui format <files>` (Biome), paths relative to `webui`. Never
run prettier or `npx`.**

Web UI: name test-only helpers `*.testutil.ts(x)` (e.g. `diff/renderDiff.testutil.tsx`), never plain `.ts` beside production code.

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

- `gx tickets root` prints the store path.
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
themselves (package `selfbuild`). When a ticket changes any other gx CLI code, hand-run the command
with `go run . <cmd>`, not the installed `gx`.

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
  the tests in parallel and takes about 2 minutes.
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
    pattern. Never write `-g "^76\."`: Playwright matches `-g` against `[project] › file › title`,
    so a `^` anchor finds no tests. It adds the config and the line reporter. `--help` prints
    usage; `--list` shows flow titles.
    `gx agent guard-bash` refuses `pnpm e2e` and `pnpm run e2e`, because pnpm can drop the filter
    and run every flow.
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

## Package map

There is no `internal/` directory. Top-level packages live at the repo root:

- `cmd/` — CLI commands (`gx tickets`, `gx agent`, ...)
  - `cmd/` (root) — `Execute`, `newRootCmd`, `Deps` (embeds `cmdbase.Env`), the help groups, `gx recovery`, `gx version` and the `RoutePatterns` parity test (`server_parity_test.go`)
  - `cmd/cmdbase` — what every command package shares: `Env`, `ExitError`, `JSONRefusalExit` (a `--json` command prints its refusal body, then exits 1), provenance and JSON output, server-client helpers, `NewTicketsAnswerCmd` (root and `server tickets answer`), `LogFollowInterval`, `WriteConfigBlock` and `SetupCodeLine` (shared with `gx server status`)
  - `cmd/cmdtest` — test plumbing for the cmd packages (imports `testing`): `EnvFor`/`TempEnv`, `Main`/`MainWithGx` for TestMain, `Run` (mini root), `SetWaitHook`, ticket-store/git/server fixtures (`fixtures.go`: `IsolateTicketStore`, `AddProject`, `WriteTicketFile`, `MergeTestRepo`, `ShortTempDir`, ...)
  - `cmd/brief` — `gx brief` (`New`, `Deps` with the `go-clean-cache` gate hooks)
  - `cmd/check` — `gx check` (`New`, `Deps` with the `LoadAvg` hook)
  - `cmd/claude` — `gx claude` statusline, history, session-path, doctor and report-limits (`New`, `Deps` with the `UserHomeDir` hook, which root keeps because `gx evolve` also reads it)
  - `cmd/config` — `gx config` and `gx notify` (`New`, `NewNotify`, `Deps` with the `InitConfig` and `RunEditor` hooks, `DefaultDeps`); `cmdbase.RunEditorCommand` is the shared editor runner
  - `cmd/codex` — `gx codex` doctor and setup (`New`, `Deps` with the `StdinIsTerminal` hook)
  - `cmd/doctor` — `gx doctor` (`New`, `Deps` with the `ExplainAgent`, `ProbeGhostty`, `ConfirmForce` and `GOOS` hooks, `DefaultDeps`)
  - `cmd/evolve` — `gx evolve` run, skip, all, inputs and export (`New`, `Deps` with the `UserHomeDir` and `ConfirmForce` hooks)
  - `cmd/skills` — `gx skills install|uninstall` (`New`, `Deps` with the `skills*` hooks, `DefaultDeps`, `Refresh` for `gx server start`)
  - `cmd/term` — `gx term` (`New`, `Deps` with the `GOOS` field)
  - `cmd/schedules` — `gx schedules list` and `show <project:slug>` (`New`, `Deps` with no hooks of its own)
  - `cmd/limits` — `gx budget`, `gx usage`, `gx afk`, `gx vimode` (`New`, `NewUsage`, `NewAFK`, `NewViMode`, `Deps` with no hooks of its own; `BudgetLine` is called by `gx server status`)
  - `cmd/agent` — `gx agent`, `gx agents`, `gx designs` and the hidden `agent-holder` (`New`, `NewAgents`, `NewDesigns`, `NewHolder`; `Deps` with the `OpenTab`, `ReadClaudeOccupancy`, `VerifyCodexSession`, `ReadCodexContext`, `ReadAutoAdvance` and `ReadSessionHarness` hooks; `DefaultDeps`)
  - `cmd/gitops` — git-work verbs `gx push`, `merge`, `cleanup`, `bump`, `stashify`, the hidden `run`, and the `gx worktrees` subcommands `list`, `abs-path`, `clone` (`NewPush`, `NewMerge`, `NewCleanup`, `NewBump`, `NewStashify`, `NewRun`, `WorktreeCommands`; `Deps` with the `ChoosePushDivergence` and `ConfirmForce` hooks; `DefaultDeps`). Not `ui/gitops`
  - `cmd/project` — `gx project` (`New`, `Deps` with the `RunEditor` and `StdinIsTerminal` hooks, `DefaultDeps`)
  - `cmd/serverctl` — `gx server` and its lifecycle verbs (start, stop, restart, status, logs, launchd agent, migrate hooks, preflight); `New(Deps, extra...)` takes the `serverapi` verbs as children, `NewRestartCheck`, `Starter` and `LiveProbe` are used by root and `ui`
  - `cmd/tui` — the full-screen launchers `gx worktrees`, `status`, `log`, `show`, `stash`, `prs` and the tab launcher (`NewWorktrees(Deps, extra...)`, `NewStatus`, `NewLog`, `NewShow`, `NewStash`, `NewPRs`, `RunTab`, `LogOptions`; `Deps` with the `Run*` hooks; `DefaultDeps`). Imports `serverctl.LiveProbe` and `serverctl.Starter`; never imports `cmd/gitops` (root passes the worktree subcommands in)
  - `cmd/serverapi` — the `gx server` verbs that only call the server API (`Commands`, `Deps` with the `StdinIsTerminal` hook; the `gx server web-*` verbs live in `cmd/serverapi/webadmin` (`Commands`, its own `Deps` with the hook for the reset confirmation and password prompt); `gx server epics` lives in `cmd/serverapi/epicverbs` (`NewCmd`); the helpers these and the verbs here share (`WebClient`, `RunWebCall`, `Refusable`, `RunTargets`) live in the leaf `cmd/serverapi/apicall`, and no sub-package imports `cmd/serverapi`; the one-off verb lives in `cmd/serverapi/oneoff` (`NewCmd`, `DecideOneOff`, which `gx evolve` calls); `gx server build [status]` lives in `cmd/serverapi/devbuild` (`NewCmd`); also `NewAskCmd` and `NewAnswerCmd`, the `gx tickets ask|answer` verbs root registers)
  - `cmd/agentsession` — which coding-agent session a command runs in (`Detect`, `ServerSession`, `ServerHarness`; shared by `cmd/agent` and `cmd/tickets`)
  - `cmd/tickets` — `gx tickets` and its edit verbs `set`, `add`, `section`, `summary add`, `schema` (`New(Deps, extra...)`; `Deps` = Env + `OpenTab`, `ReadSessionHarness`, `Now`; hub helpers `BodyFrontmatter`, `CreateTicket`, `PrintTicketRef`, `RunEpicSet`). `New` also registers `move` and `close` from `cmd/ticketsmove`. Root passes `ticketsmigrate`, `ticketsvalidate`, `ticketsreview`, `ask`, `answer`, `block` and the `ticketsflow` verbs as extras. Shared helpers live in `cmd/ticketref` (`NewEpicScopedCmd`, `ResolveAddTarget`, `CompleteEpicNames`, `SplitProjectEpic`, `PingServer`, `PingLabels`)
  - `cmd/ticketsmove` — `gx tickets move` and `close` (`NewMoveCmd`, `NewCloseCmd`, both taking `cmdbase.Env`; `CloseFollowUp`, `ReasonPromoted` and `RefuseIfActive` are also called by `ticketsflow`; it never imports `cmd/tickets`)
  - `cmd/ticketsflow` — the workflow verbs of `gx tickets`: `epic`, `publish`, `follow-up`, the ensure verbs, `verify-plan`, `calibration`, `lint-claims`, `filter-run-log` (`Commands(Deps) []*cobra.Command`, passed to `tickets.New` as extras; `Deps` = Env + `WriteFile` + lazy `CommandTree` for lint-claims); `cmd/ticketsflow/triagecmd` holds the `triage` verbs (`NewCmd(cmdbase.Env)`, registered in `Commands`); `cmd/ticketsflow/runlogview` prints the filtered run log (`Filter`, `Print`, `IsSchedulerScan`)
  - `cmd/ticketsmigrate` — `gx tickets migrate` (`New`, `Deps` with no hooks of its own; `DryRunChanges` is also called by `gx restart-check`)
  - `cmd/ticketsvalidate` — `gx tickets validate` (`New`, `Deps` = Env only)
  - `cmd/ticketsreview` — `gx tickets review-bundle` (`New`, `Deps` = Env only; `CodeChangingTickets` is also used by `ensure-code-review`)
  - `cmd/ticketref` — ticket, epic and project resolution: addresses, paths, bare epic names (`FindTicket`, `ProjectRoot`, `ResolveEpicArg`, `TicketLabel`)
- `brief/` — runs a developer tool and prints a short report (the core of `gx brief`: tools, log, index, exit codes); `brief/conflicts/` lists merge conflicts and leftover markers (`Conflicts`, `CheckConflictMarkers`; imports `brief`, never the reverse); `brief/basetree/` checks out a branch's merge base with the changed tests (`AddBase`, `Base`, `ErrDirNotOnBase`); `brief/machine/` reads load and process count (`SystemSample`, `SystemLoad`, `Sample`, `SampleFunc`; never imports `brief`)
- `server/` — the gx server; `server/serverflows/` holds black-box tests of `server` (dev mode, heartbeat, runner options, unavailable, parallel); `server/servertest/` holds its test helpers (`server/servertest/rigs/` holds the leaf scenario rigs built on them, and the design, grilling, advancing, triage session and prompt session fixtures); `server/wire/` holds the
  wire types, consts and pure methods (no behaviour, no import of `server`); `server/wire/ops/` holds the wire types that hold only data (schedules, cleanup, settings page, restart, web info, design drafts), generated to `webui/src/generated/ops.ts` and re-exported by `server.ts`, plus the ask-hook, Default harness and project add types, which the web does not use (not generated); `server/schedules/` holds the per-machine Schedule state in the state dir (machine id, switch, baseline with forward-only `Advance`, skip log of the newest 10, cleanup; the scheduler comes later); `server/broker/` holds
  the SSE event broker and throttle (imports `wire` only); `server/webtls/` holds web TLS: the
  root and leaf certificates, SNI and source-IP listeners, host allowlist and the root downloads;
  `server/web/` holds the web listener: bind, the login-gated mux, static and dev proxy, the
  CLI-facing web calls and the stream bookkeeping (the root implements `Host`);
  `server/devvite/` holds the Dev mode Vite supervisor: install when `node_modules` is stale, start Vite on a free loopback port, report `running` only after a real HTTP probe, never restart on its own (`New`, `Set`, `Restart`, `Snapshot`, `Close`; the `Launcher` interface is the spawn and probe seam; imports only the standard library and `server/procgroup`); `server/procgroup/` puts a child in its own process group and stops the whole group, SIGTERM then SIGKILL after a grace (`Configure`, `Stop`; imports the standard library only); `server/devbuild/` runs the Dev build, `make install` in the Dev checkout, and owns its process and the last result, in memory only; each build's raw output goes to its own file under `logs/build` in the state dir (`New`, `Start`, `Snapshot`, `LogDir`, `Prune` for those files, and `Routes` for `GET /v1/dev-build` and `POST /v1/dev-build/start`; the checkout, the log folder and a change observer come through `Config`; imports the standard library, `x/ansi`, `brief`, `server/broker`, `server/procgroup` and `server/wire`); `server/webauth/` holds web login: the login store (password, TOTP, devices, setup code, rate
  limits), the cookie gate (`Gate`) and the login routes (imports `webtls` and `wire`; the root
  implements `Host`; `cmd` and `testutil/gxfixture` import it too);
  `server/disk/` holds disk watching: free-space status, the watch loop, the hold, the clean-now
  flow and the temp sweep (the root sets its `HealthSink`; `cmd` imports it for `FileFreeSpace`);
  `server/limits/` holds usage limits: the Claude limit store, limit history, per-harness usage
  samples with their gate and override, the usage summary, the burn stats and the token poll (the
  root passes `SpendDays`, from the budget ledger);
  `server/budget/` holds the daily spend budget: the ledger, the soft and hard latches, override and
  increase, the poll, the budget kill, the hard-limit grace countdown, the notices and the
  budget-changed events (imports `limits`; the root implements `Host.PauseTicket`; the extra-usage
  check and the long-ticket check stay in the root);
  `server/health/` holds the system health report: the CPU, memory and disk meters, the process
  and owner probes, the CPU spike watch and the start incident note (the root implements `Sessions`
  for the session meta read; `cmd` imports it for `CPUSpikeDir`, `CPUWatchConfig`,
  `StartIncidentPath`, `FileSystemHealth` and `FileProcesses`);
  `server/hostedfiles/` holds the hosted-file routes: resolve, link, the extra roots, and the raw
  and token file reads (the root hands it `Deps`, read on each request);
  `server/stats/` holds the stats read model behind GET /v1/stats: throughput, friction, cost and
  grilling (imports `limits`; the root implements `MapEpics`; `WebShare` lives here for the epic
  detail);
  `server/sessions/chat/` holds the session chat: the `Chat` (reads, failure banner), its `Poll`,
  `Routes()`, the parsed-chat `Cache`, the
  run-end parser, `ContinueAction` and `AcceptsKeys`. It reaches the sessions through the
  `Source` interface (the root implements it as `chatSource`); its tests use a fake `Source`;
  `server/sessions/chat/filecache/` holds the transcript path and file caches
  (`TranscriptPaths`, `FileCache`, `AuthFailures`, `DefaultTranscriptMissTTL`; it must not
  import `chat`);
  `server/sessions/chat/livereads/` holds the session reads the chat core never calls back into
  (`Reads` and its `Routes()`: the command list, the screen and the permission dialog; also the
  live holder dial `DialLive`, `QueueAgentRefusal`, `TicketPtyDir` and `ConversationUsage`; it
  imports `chat`);
  `server/sessions/chat/roundparse/` holds the Grilling round parser (`RoundCards`,
  `ParseRoundSegment`; it must not import `chat`);
  `server/sessions/agentlogs/` holds the daily pruning of every project's agent logs (`AgentLogs`);
  `server/sessions/` holds the interactive sessions: the `Manager` (create, stop, remove, focus,
  banner, watches, state) and the `Resumer` (resume, restore, handoff, link, step, fix agent), with
  `Routes()`. It imports `chat` (never the reverse); the root implements its `Host`, `Prompter`
  and back-call interfaces and calls `Watches.Close()` at the `session-watches-close` shutdown step;
  `server/ticketwrite/` holds single-ticket writes (so far the leaf types: `RecoveryHold` and
  `RecoveryState`, `PauseFold`, `NudgeLimiter`, `PauseChatDetail`, `RetroSubmit`; the `Server`
  methods follow in later tickets);
  `server/recovery/` holds failure recovery: planning, the rule/investigate/propose/escalate
  actions, the recovery verbs, the investigate flow, follow-ups, the bad round block filing and
  `LaunchSkill`/`LaunchPrompt`, with `Routes()` for `tickets/approve`. It imports `ticketwrite`; the
  root implements its `Host` (`LiveIteration`) and passes it the pause hold. Import it as
  `srvrecovery` (the name clashes with the top-level `recovery`);
  `server/settings/` holds the settings holder, config reload, config status and config file watch
  (imports `wire` only; the root registers its appliers); `server/runs/` holds the run registry
  (`Run`, `TrackedRun`, `Registry`); `server/index/` holds
  the ticket index, the store watch and the poll/watch loop, and the project, lock and history
  reads (imports `wire` and `broker`; the root registers the `OnRescan` steps and the migration gate);
  `server/projects/` holds the project `Registry`, the start-up `Migrator` and `Checks`, with their
  routes, the scratch and outbox projects and `AgentEnv` (imports `index`, `runs`, `settings` and
  `wire`; `cmd` imports it too); `server/queue/` holds the queue and its pause gate, the Queue agent
  rows, AFK and vi mode, and the one-offs (submit, sweep; the predicates `IsOneOffEpic` and `EpicAddress` live in `tickets`), with their routes
  (imports `index`, `projects`, `runs`, `broker` and `wire`; the root implements `Host`; `cmd`
  imports it too); `server/harness/` holds the harness and runner choice (resolution order, Default
  harness, labels, missing-program checks, runner selection) and the `/v1/settings/agents` routes
  (imports `index`, `projects`, `queue`, `runs`, `settings` and `wire`; the root implements `Host`
  and imports it as `harnesschoice`, since the top-level `harness/` clashes);
  `server/merge/` holds epic merging and landing: the `Merger` (epic merge, merge recovery, the
  late-finish and hand-merged scans), the `Landing` (dirty-trunk merge, stash-merge, trunk conflicts) and
  the `Reconciler` (parent-defect and late-finish scans the root registers as `OnRescan` steps),
  with `Routes()` for `epics/merge` and `epics/stash-merge`. The root implements its `Deps`; the
  merge guard's `closeAndWait` stays with the root's shutdown;
  `server/merge/mergetest/` (`github.com/elentok/gx/server/merge/mergetest`) holds the shared fixture
  helpers: `Fixture`, `PauseRoot`, `AssertRootQueued`, `EpicMD`, `AssertStamps`, `FinishCommitless`;
  `server/merge/mergeflows/` (`github.com/elentok/gx/server/merge/mergeflows`) holds the end-to-end
  merge tests;
  `server/epics/` holds the epic read models (ticket detail, epic list and detail, epic and design
  cards, map progress, recently finished) and the epic-state predicates, with `Routes()` for
  `tickets/detail`, `epics` and `epics/detail`. The root implements its `Deps`;
  `server/epics/epicflows/` is a test-only package for the epic-detail end-to-end tests;
  `server/workspaces/` holds the workspace store: ordered workspaces, membership, hold marks,
  persisted, publishing `workspaces-changed` (a leaf; imports `broker`, `wire` and `tickets`);
  `server/archive/` archives finished loop epics (stop Sessions, clear hold, rename into `.archive`,
  stamp, re-key Sessions), with `Routes()` for `epics/archive`; the root implements its `Deps` and
  `cleanup/archive-epic` calls it;
  `server/designs/` holds the Design sessions (open, worktree, delete, and the cleanup the Manager
  and the rescan call back), with `Routes()` for `designs/open`, `designs/delete` and
  `designs/worktree`;
  `server/triage/` publishes `triage-changed` (address: the project name) for the live Triage
  record, on a server write, on the `triage/changed` ping and on a rescan that sees a new
  revision (the store watcher only reacts to `.md` files);
  `server/sessions/prompt/` holds the session prompts: the auto-advance countdown, turn settle,
  draft clearing, the start clock, prompt send and keys, the first prompt, and the actions and
  actionables, with `Routes()` for all six prompt routes (`sessions/auto-advance` and `/cancel`
  among them). It has no `Host`; its tests share `servertest/rigs/promptsession.go`. Its
  sub-packages include `promptimages/` (Prompt images, their routes and the Draft history pick),
  `countdown/` (the per-session countdown set), `dialogkeys/` (claude dialog answers: keys and
  the held-call input) and `answerflows/` (test-only: the keys, question card, plan card,
  permission card and Codex question tests);
  `server/ticketops/` holds the ticket operations: ask and answer, the agent verbs, cancel, unmute,
  retry, recommend and the repair verbs (resume, start over, merge, verify), with `Routes()`. It
  reaches the run loop in the root through the `Launch` interface (the root implements it; the
  tests use `launchFake`)
  `server/sched/` holds the scheduling top of the lifecycle; so far the `Reclaimer` (startup reclaim of saved
  runs, `ResolveRun`, `Resume`) and the `Launcher` (`ClaimAndLaunch`, launch, `finishRun`/`settleRun`,
  `NotifyDone`) and the `Scheduler` (the claim loop and its caps, the base and merge-target rules, gate watchdog, deadlock check, finished-claim watchdog, live iterations) and the `Explainer` (verdicts, pending rows, claim holds, check-lock label), with `Routes()` for `iterations`, `queue` and `tickets/explain`. The root implements `ReclaimHost`; the `Scheduler` implements `LaunchHost` and the root's `Launch` hook (`LiveIteration`); the `Explainer` reads the `Scheduler` directly and the claim pass asks it for holds;
  `server/lifecycle/` holds the server's start, stop and restart plumbing: the state-dir lock, the
  log file, the start-up steps, the restart check and the config-reload apply order (the root
  implements `StartupHost` and `ReloadHost`);
  `server/sessions/banners/` holds the session banner, failure banner, AFK, draft and link tests
  (test-only package: it has no non-test code);
  `server/sessions/convflows/` holds the conversation sweep, conversations and grilling-conversation
  tests and the handoff test (test-only package: it has no non-test code);
  `server/sessions/infoflows/` holds the session info tests (context, model, usage, run-end line)
  and `server/sessions/watchflows/` the session, chat and subagent watch tests and the
  switch-confirm tests (both test-only);
  `server/sessions/convrecord/` holds a session's conversation record: its token and cost totals
  and Grilling round counts;
  `server/sessions/fixagent/` holds the `/gx-investigate` fix agent for a paused ticket or a failed
  migration (the root implements its `Host`)
- `server/prflow/` — the server logic of the PR flow (new on purpose: the packages that would host it are at their `sizeguard` limits); first part: the ticketless PR activity log `pr-activity.jsonl` beside an epic's `ticket.md` (`Append`, `Read` newest first, `ResetTime`, counting helpers that count only after the newest Try again reset)
- `triage/` — the durable state of a Triage: one JSON record per Triage under `<project dir>/.triage/` (record types, atomic create with a live marker, revision-checked save, live/by-id/history reads)
- `schedules/` — stored Schedules (prompt plus run times): one markdown file per Schedule under `<project dir>/.schedules/<slug>.md`, validation with stable reasons, `Store` create/get/list/update/delete; the dot-prefixed folder keeps every store scan blind to it
- `apiclient/` — the server client: one package with six sub-clients (`Sessions`, `Tickets`, `Admin`, `Reads`, `Queue`, `Web`) that share one transport. Call `c.Sessions.Stop(...)`, not a flat method; `Client` itself keeps only the transport-level calls. A new client method goes on the sub-client of its area
- `ralphloop/` — the root keeps the iteration lifecycle: `lifecycle.go` (`OneIteration`, `IterationWorktree`, the Prepare/Resume/Discard/Finish verbs, `WaitIterationFinished`), `finish.go` (finish path, adoption, cherry-pick merge) and `conflict.go` (cherry-pick conflict resolution); scheduling, landing and verification live in the subpackages below; `ralphloop/agent` — agent kind, tiers, skill names and launch args (leaf: imports no other ralphloop package); `ralphloop/runlog` — the run log (`Event`, `AppendEvent`, `ReadEvents`; owns the one `eventLogMu`) and the `EventSink` interface with `NoopEventSink` (imports `agent` only); `ralphloop/ticketops` — ticket status writes (`Claim`, `MarkDone*`, `SetStatus`, `UpdateTicket`, `Pause*`, `ResumeTicket*`, `UnmuteTicket`, friction stamping; imports `runlog` and below); `ralphloop/metrics` — session metrics and cost (`SessionHomes`, `SessionsTotals`, `SessionIDsTotals`, `SessionCost`, `ClaudeSessionDays`, `WriteMergedMetrics`; imports `agent`, `ticketops`); `ralphloop/deps` — the external operations table (`Deps`, `DepsOverrides`, `DefaultDeps*`, `OutputTail`) and dependency install; (imports `agent`, `metrics`); `ralphloop/worktree` — iteration naming (`IterationLabel`, `IterationBranch`, `IterationWorktreePath`, `IterationKey`, `IterationIdentity`, `ConflictLabel`), the one worktree lock (`Lock`, `WithWorktreeLock`), `BranchExists`, `FindIterationSession`, `RemoveIterationWorktree` (imports `deps`); `ralphloop/schedule` — scheduling (`RunScope`, `Frontier`, `PlanWaves`, `StuckPlanError`, `EpicQueue`, `TicketVerdict`, `AllDone`, `LoadNamedEpic`, `EpicCounts`, `CountsOf`, `EpicTotals`; imports `runlog`); `ralphloop/notify` — chat, Slack and Telegram notifications and their state (`ServerChat`, `NewServerChat`, `ServerChatConfig`, `ServerNotice`, `Destination`, `NotificationDestinations`, `NotifyTransports`, `NotificationState`, `LoadNotificationState`, `UpdateNotificationState`, `SendMessage`, `SendTestBatch`, `RenderCountsLine`; imports `agent`, `runlog`, `schedule`, `ticketops`; no engine package imports it, the server wires it through `EventSink`); `ralphloop/merge` — merge and landing mechanics (`MergeTicket`, `StampMerged`, `MergeDeps`, `MergeDepsOf`, `MergeParams`, `MergeResult`, `MergeSession`, `SourceRange`, outcome constants, the land lock and marker `AcquireMergeLock*`, `ReadMergeLock`, `MergePreflight`, `ClearMerge`, trailer keys and `TicketTrailerValue`, `MergedTickets`, `EpicTrailerLines`, `RecoverMergeSession`, `LatestMergedSHA`, `LatestCherryPickedSHA`; imports `agent`, `deps`, `metrics`, `runlog`); `ralphloop/verify` — done-ticket verification (`VerifyEpic`, `VerifyParams`, `VerifyDeps`, `DefaultVerifyDeps`, `TicketVerification`, `Merging*`, `Evidence*`, `Leftovers`; imports `deps`, `merge`, `runlog`, `worktree`); `ralphloop/supervise` — agent supervision: launch types, guards and the wait-for-finish and recovery files (`LaunchParams`, `Gate`, `NewGate`, `WaitForFinish`, `ConfirmFinished`, `WaitForBackgroundTasks`, `RunnerRateLimit`, `HoldRateLimit`, `RecordLiveSession`, `BlockedPausedError`, `NewContextCap`, `PersonInput`, `ModelGuard`, `ModelMismatchError`, `ModelMatches`, `IsImplementType`, `LongTicketGuard`, `ContextCapState`, `AlreadyFinished`; imports `agent`, `deps`, `runlog`, never the root); `ralphloop/supervise/startprompt` — the launch-and-prompt entry points (`StartAndPrompt`, `Hooks`, `Launched`, `PromptedLaunch`, `AdoptedLaunch`, `LaunchFailure`, `LaunchFailureKind`, `StallNudgeText`; imports `supervise`, `deps`, `runlog`); `ralphloop/internal/fixture` — file and transcript test helpers (imports no `ralphloop` package; helpers needing `Deps`, `EventSink` or `runnerfake` go elsewhere); `ralphloop/internal/fakes` — test doubles (`FakeDeps`, `TestDeps`, `RecordingRunner` and its `OnRunner*` hooks, `HostLiveAgent`, `RecordingSink`, `RecordingEventSink`, `AssertPaused`, `BlipRunner`, `BoundGiveUpRunner`, `OccupancySink`; imports `deps`, `agent`, `runlog`, `fixture`, `runnerfake`; packages below `deps` cannot import it)
- `tickets/`, `tickets/schema/` — local markdown ticket tracker; `tickets/tickettest` — its shared test helpers; `tickets/epicstamp` — the writers of an epic's `ticket.md` frontmatter (`WriteEpicTicketMD`, `EpicTiming`, the `StampEpic*`, `OverwriteEpicFields*` and `ClearEpicFields*` functions, `EditEpicFrontmatterInner`, `MappingKeyIndex`; imports `tickets/schema`, `fsutil` and `projectlock`, never `tickets`, and `tickets` imports it only in tests); `tickets/mockcheck` — missing mock files named by a ticket's "## Mock check" (`Misses`); `tickets/ticketlog` — the pause log (`LogEvent`, `AppendLog`, `ReadLog`) and pause-round readers (question, rounds, answered, start-over, pause detail); `tickets/oneoff` — one-off and slug helpers (`Slug`, `IsOneOffEpic`, `IsOneOffTicket`, `IsOneOffsEpicName`, `EpicAddress`, `OneOffFile`; imports `tickets`); `tickets/ticketmove` — ticket move, id allocation and ref rewriting; `tickets/ticketmigrate` — migrations and backfills (Migrate*, Backfill*, pause migration, store walk); `tickets/ticketgit` — trunk resolution, repo opening, epic spec path and iteration-branch parsing (imports `tickets`, never the reverse); `tickets/ticketspec` — publish-side code (lint-claims, manifest, verify plan, publish checks, estimates)

- `agentrunner/` — the agent-runner interface; `nativerunner/` — the PTY and headless runners; `nativerunner/holder` — the pty holder process, its socket protocol and client (`nativerunner` imports it, never the reverse); `nativerunner/proctable` — the process table and holder-exit watcher (imports only the standard library)
- `harness/` — what runs inside an interactive agent session
- `modelrules/` — pure model-switch rules: `ParseID` (family and version), `Latest` (latest model of a family from the discovered list), `Effort` (effort carry-over); imports the standard library only
- `herdr/` — herdr CLI client: the multiplexer's workspace calls and `Ping` (TUI split launch and the worktrees tab)
- `notifykind/` — the catalog of 16 notification kinds (stable id, name, hint, default flag); stdlib only, so `config`, the registry and the server all import it
- `runner/` — runs a child command with inherited stdio
- `git/` — git operations
  - `git/internal/run` — runs git children (`Run`, `RunWith`, `RunRaw`, `RunError`) and the `Exec`/`AllowFail` helpers; `git` re-exports the public names
  - `git/stage` — staging, unstaging, patch apply, delta/commit diffs, `StagedFiles`; imports `git`, never the reverse
  - `git/history` — fast-forward merge (`MergeBranchInto`, `MergeFastForward`), `TreeID`, cherry-pick, trailers, reword and amend; imports `git`, never the reverse
  - `git/pr` — GitHub pull requests via `gh` (list open/closed, comments, facets, PR URLs); imports `git`, never the reverse
- `ui/...` — TUI (`ui/app` is the root model; one package per tab or component)
  - `ui/tickets` — the Tickets tab root (`Model`); children never import it: `ui/tickets/rowfmt` (leaf: metrics, pause labels, live row), `ui/tickets/tabapi` (names `ui/app` and `ui/agents` use: `ServerAPI`, `ServerLink*`, messages), `ui/tickets/preview` (preview pane), `ui/tickets/rowactions` (row menus, row editor, watch modal), `ui/tickets/queue` (`QueueModel` and children), `ui/tickets/sidebar` (sidebar tree), `ui/tickets/serverlink` (`Binding`: the client, last snapshot, project scope and link state), `ui/tickets/internal/tickettest` (shared test helpers)
  - `ui` itself is the render kit and tokens (styles, frames, overlays, icons, key hints). A helper with a domain gets its own package
  - `ui/badge` — badges, chips and buttons (`RenderBadge*`, `RenderChip`, `RenderButton`); imports `ui`, never the reverse
  - `ui/gitops` — shared bump, push and pull handling for `ui/status` and `ui/log`
  - `ui/commitops` — shared commit handling for `ui/commit` and `ui/log`
  - `ui/fuzzy` — fuzzy matching and scoring
  - `ui/refrules` — important-ref rules and colour resolve (used by `ui/log`)
  - `ui/cmdoutput` — command-output recorder
  - `ui/program` — `New`, used in place of `tea.NewProgram` so every TUI gets the 15 fps cap
  - `ui/pushstate` — push-state styles (pushed, unpushed, diverged)
  - `ui/status/stagemodal` — the stage modal of `ui/status`
  - `ui/status/filetree` — the file tree pane of `ui/status` (`Pane`, `Data`, tree entries, layout and chrome)
  - `ui/status/statusflows` — test-only package holding the stage end-to-end flows of `ui/status`
  - `ui/tickets/queue/header` — the Queue tab header: title, run-state banner, epic status rows and recently finished epics (`Header`, `FinishedLines`)
  - `ui/tickets/queue/rows` — the Queue tab's tree builder and row renderer (`Rows`, `RowsEnv`, `Node`, `Row`)
  - `ui/worktrees/launch` — terminal launchers for `ui/worktrees` (the only `ui/worktrees` package that imports `herdr`; `cmd/serverctl` imports it for `Ping`)
  - `ui/worktrees/modal` — modals of `ui/worktrees`
  - `ui/agents/agentstyle` — shared agent row styles
  - `ui/agents/terminal` — the attached terminal pane and copy mode
  - `ui/agents/create` — the create-agent form
  - `ui/agents/jump` — the jump-to-agent popup
- `testutil/` — fakes and helpers: `testutil/agentfake` (fake Claude, shared core),
  `testutil/agentfake/codex` (fake Codex, imports `agentfake`),
  `testutil/agentfake/tuiclaude` (fake interactive claude, `TUIClaude`; imports `agentfake`),
  `testutil/runnerfake`, `testutil/vtterm` (terminal-emulator rig), `testutil/teatestv2`, `testutil/claudeenv`,
  `testutil/vitefake` (scripted fake `pnpm` for Dev mode fixtures; control file via
  `VITEFAKE_CONTROL`, binary in `cmd/pnpm`)
- Fake Codex hook path, permission dialog and rig helpers: [agentfake.md](agentfake.md)
- `testutil/gxfixture` — e2e fixture program (recipe for a new knob or scenario: `.ai/fixture-knobs.md`): `gxfixture <ready|mixed|finishing|edge>` starts an
  isolated real `gx server` (pty runner, `fakeclaude` as `claude`) and prints JSON with `web_url`,
  socket, state dir, hold file and `log_file` (the server's stdout+stderr, which holds the cleanup
  command's output tail); SIGTERM stops it. Per-ticket worker behaviour
  (finish/ask/fail) lives in `.agentfake-worker.json`, see `catalog/scenarios.go`. The scenario data model
  (`Scenario`, `Epic`, `Ticket`, `SessionSpec`) and the scenario definitions that need nothing from
  the fixture program live in the sub-package `testutil/gxfixture/spec` (the `epic-diff`
  scenario is in `spec/epicdiff`). `storeseed` seeds records before the server starts,
  `holderdiag` describes a session that did not start. The registry
  (`catalog.Scenarios`, `catalog.Names()`) lives in `testutil/gxfixture/catalog` (`scenarios.go`,
  `cachegate.go`, `launchstate.go`, `imagesscenarios.go`, `hostfiles.go`: data only; the
  `host-files` scenario's repo files and second origin are in `hostfileseed`, its layout and chat
  lines are `hostfiles.go` in `main`); `scenarios.go` in `main` keeps
  the spec aliases. New scenario definitions that take no `fixture` go there too
  (the package is near the `sizeguard` limits). `Output`, the JSON it prints, lives in `spec` too.
  Its scenario tests run in the test-only packages `designflows`, `limitsflows` and `webflows`
  (each with a `TestMain` calling `fixturetest.Run`); the harness they share (`Start`, the
  `Running` type, the web client, the binary builds) is the importable `fixturetest`. Only tests
  of the fixture program's own internals (`parseArgs`, `isolatedEnv`, the health and shutdown
  files) stay in `package main`. A new flow test goes in the flows package for its area; a
  helper two packages need goes in `fixturetest`. The `cache-gate` and
  `cache-gate-custom` scenarios (`catalog/cachegate.go`) output `gate_dir`: a fake `go` and `ps` in
  `bin/` (put it first on PATH), `go-hold` to hold a fake build, and `go-clean.log`. The
  `pr-flow-draft-ci-running`, `pr-flow-fixing` and `pr-flow-ready` scenarios (`spec/prflow.go`,
  `fakegh.go`) seed epic `ticket-search` with PR 412 under a `pr`-delivery project whose `gh` is the
  `testutil/ghfake` binary (first on PATH, `--fakegh` overrides the build) and whose `origin` is a
  bare repo (`pr-flow-ci-failing`, `pr-flow-merge-blocked`, `pr-flow-awaiting` and `pr-flow-merge-project` are in `spec/prflowblocked.go`); they output `gh_state` (the fake's state file: edit it to flip a check mid-run, the
  call log sits beside it) and `origin`. The `chat-capture` scenario (`chat.go`, endpoint in `chatcapture/`) outputs `chat_capture`: a JSONL
  file with one line per Slack or Telegram post the server makes (`transport`, `at`, `text`,
  `parse_mode`); CLI Telegram sends (`gx notify`) still go to the real host, so only Slack reaches it.

- `sizeguard/` — test-only guardrail on package, file and type size (see "File size"); like `envguard` and `playwrightguard`, it has no non-test source

Run `go list ./...` for the full list.

## File size

Keep a Go source file under about 1000 lines. When one grows past that, move a cohesive group of
declarations into a new file in the same package (for example `server/sessionstate.go` out of
`server/sessions.go`). Moves only: don't change behaviour in the same commit.

`sizeguard` (a test-only package) fails when a limit is passed; never raise a limit. Run
`gx check --kind guards` (seconds) after adding lines or waits to see it, with the other guards. A per-file or
per-type breach is fixed by splitting. The package measures (files, source lines, test lines, `Test`
funcs) are totals over the whole directory, so splitting a file cannot lower them (a new file adds
header lines): trim tests or move code to another package. Take the fix from sizeguard's line
("pkg: measure N, limit M, over by K"), not from this paragraph.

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

- Type-check with `gx brief -C webui tsc`, not a hand-built `pnpm exec tsc ... | tail`. The webui has no `typecheck` pnpm script.
- The web UI formats with Biome (`webui/biome.jsonc`: no semicolons, double quotes, width 100). `pnpm --dir webui run lint` runs the linter.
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
- Transient feedback uses `ui/notify` (not `m.statusMsg`): emit `notify.Info/Success/Warning/Error/Progress()` as `tea.Cmd`
- Avoid creating `New()` functions and prefer more descriptive functions, e.g.
  `log.NewModel()`, `keys.NewManager()`, ...
