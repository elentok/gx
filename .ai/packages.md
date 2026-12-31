# Package map

There is no `internal/` directory. Top-level packages live at the repo root. "Root" below means the
parent package of the entry. "Leaf" means it imports no sibling. "Test-only" means no non-test code.

## `cmd/`: CLI commands (`gx tickets`, `gx agent`, ...)

A command package exports `New...` and a `Deps` of test hooks (some have `DefaultDeps`).

- `cmd/` (root): `Execute`, `newRootCmd`, `Deps` (embeds `cmdbase.Env`), help groups, `gx recovery`, `gx version`,
  the `RoutePatterns` parity test (`server_parity_test.go`)
- `cmd/cmdbase`: shared by every command package:
  `Env`, `ExitError`, `JSONRefusalExit` (a `--json` refusal prints its body, exits 1),
  provenance and JSON output, server-client helpers, `NewTicketsAnswerCmd` (root and `server tickets answer`),
  `LogFollowInterval`, `WriteConfigBlock`, `SetupCodeLine` (also `gx server status`), `RunEditorCommand`
- `cmd/cmdtest`: test plumbing (imports `testing`):
  `EnvFor`/`TempEnv`, `Main`/`MainWithGx` for TestMain, `Run` (mini root), `SetWaitHook`,
  ticket-store/git/server fixtures in `fixtures.go`
  (`IsolateTicketStore`, `AddProject`, `WriteTicketFile`, `MergeTestRepo`, `ShortTempDir`, ...)
- `cmd/brief`: `gx brief` (`go-clean-cache` gate hooks)
- `cmd/check`: `gx check`
- `cmd/claude`: `gx claude` statusline, history, session-path, doctor, report-limits
  (root keeps `UserHomeDir` because `gx evolve` reads it too)
- `cmd/config`: `gx config|notify` (`New`, `NewNotify`)
- `cmd/codex`: `gx codex doctor|setup`
- `cmd/doctor`: `gx doctor`
- `cmd/evolve`: `gx evolve` run, skip, all, inputs, export
- `cmd/skills`: `gx skills install|uninstall` (`Refresh` for `gx server start`)
- `cmd/term`: `gx term`
- `cmd/mock`: `gx mock save|shot|look`
- `cmd/schedules`: `gx schedules list|show`
- `cmd/presentations`: `gx presentations create|save|show|list|add-image`
  (writes the docs folder, pings the server after a write)
- `cmd/limits`: `gx budget|usage|afk|vimode` (`gx server status` calls `BudgetLine`)
- `cmd/agent`: `gx agent`, `gx agents`, `gx designs`, hidden `agent-holder`
- `cmd/gitops`: `gx push`, `merge`, `cleanup`, `bump`, `stashify`, hidden `run`,
  and `gx worktrees list|abs-path|clone` (`WorktreeCommands`). Not `ui/gitops`
- `cmd/project`: `gx project`
- `cmd/serverctl`: `gx server` lifecycle verbs
  (start, stop, restart, status, logs, launchd agent, migrate hooks, preflight);
  `New(Deps, extra...)` takes the `serverapi` verbs as children;
  root and `ui` use `NewRestartCheck`, `Starter`, `LiveProbe`
- `cmd/tui`: full-screen launchers `gx worktrees`, `status`, `log`, `show`, `stash`, `prs`, tab launcher (`RunTab`).
  Imports `serverctl.LiveProbe` and `Starter`; never `cmd/gitops` (root passes the worktree subcommands in)
- `cmd/serverapi`: `gx server` verbs that only call the server API (`Commands`),
  plus `NewAskCmd`, `NewAnswerCmd` (`gx tickets ask|answer`, registered by root).
  Sub-packages never import it;
  shared helpers (`WebClient`, `RunWebCall`, `Refusable`, `RunTargets`) are in the leaf `cmd/serverapi/apicall`
  - `cmd/serverapi/webadmin`: `gx server web-*`
  - `cmd/serverapi/epicverbs`: `gx server epics`
  - `cmd/serverapi/judgeverbs`: `gx server judges`
  - `cmd/serverapi/oneoff`: the one-off verb (`gx evolve` calls `DecideOneOff`)
  - `cmd/serverapi/devbuild`: `gx server build [status]`
- `cmd/judgemcp`: hidden `gx judge-mcp`, the stdio MCP server of a Judge's gx tools
- `cmd/agentsession`: which coding-agent session a command runs in
  (`Detect`, `ServerSession`, `ServerHarness`; used by `cmd/agent`, `cmd/tickets`)
- `cmd/tickets`: `gx tickets` and edit verbs `set`, `add`, `section`, `summary add`, `schema`
  (hub helpers `BodyFrontmatter`, `CreateTicket`, `PrintTicketRef`, `RunEpicSet`).
  `New` registers `move` and `close` from `cmd/ticketsmove`;
  root passes `ticketsmigrate`, `ticketsvalidate`, `ticketsreview`, `ticketsslices`,
  `ticketsdraft`, `ticketspublish`, `ask`, `answer`, `block` and the `ticketsflow` verbs as extras
  - `cmd/tickets/repairtest`: tests only, of `gx tickets mock repair`
- `cmd/ticketsmove`: `gx tickets move` and `close`
  (`CloseFollowUp`, `ReasonPromoted` also serve `ticketspublish`, `RefuseIfActive` serves
  `ticketsflow`; never imports `cmd/tickets`)
- `cmd/claimlint`: claim lint checks (`gx claim-commands`), for `cmd/tickets`
  (`add --body`), `cmd/ticketsflow` (`lint-claims`), `cmd/ticketspublish` and `cmd/ticketsdraft`
- `cmd/ticketsflow`: workflow verbs `epic`, `follow-up`, ensure verbs,
  `verify-plan`, `calibration`, `lint-claims`, `filter-run-log`
  (`Commands`; `Deps` has a lazy `CommandTree`)
  - `cmd/ticketsflow/runlogview`: prints the filtered run log (`Filter`, `Print`, `IsSchedulerScan`)
- `cmd/ticketspublish`: `gx tickets publish` (`New`; `Deps` has `WriteFile`, `CloseFollowUp`
  and a lazy `CommandTree`)
- `cmd/ticketsdraft`: `gx tickets draft` (publish manifest and body skeletons)
- `cmd/ticketsmigrate`: `gx tickets migrate` (`gx restart-check` calls `DryRunChanges`)
- `cmd/ticketsvalidate`: `gx tickets validate`
- `cmd/ticketsreview`: `gx tickets review-bundle` (`ensure-code-review` uses `CodeChangingTickets`)
- `cmd/ticketsslices`: `gx tickets slices show`, `order`
- `cmd/ticketref`: ticket, epic and project resolution: addresses, paths, bare epic names
  (`FindTicket`, `ProjectRoot`, `ResolveEpicArg`, `TicketLabel`, `NewEpicScopedCmd`,
  `ResolveAddTarget`, `CompleteEpicNames`, `SplitProjectEpic`, `PingServer`, `PingLabels`)

## `presentations/`

- `presentations/`: the `slides.json` format, the checks a write runs (`Parse`) and its path in
  the docs folder (`File`, `Create`, `Save`, `Read`, `AddImage`, `List`, `Revision`)

## `cmdrules/`

- `cmdrules/`: shell rules of guard-bash, claim lint and Design stats (leaf, stdlib only)

## `timeutil/`

- `timeutil/`: `Later` and `Earlier` of two times (leaf, stdlib only)

## `brief/`

- `brief/`: runs a developer tool and prints a short report (core of `gx brief`: tools, log, index, exit codes).
  Sub-packages may import it, never the reverse
  - `brief/argnames/`: reads the test files and names a tool's args name
    (`TestFiles`, `TitleNames`, `FlagValues`, `Missing`; never imports `brief`)
  - `brief/gooutput/`: reads pieces of go test output: skipped tests with their messages and
    a dump's project frames (`NewSkip`, `SkipLines`, `ProjectFrames`; never imports `brief`)
  - `brief/conflicts/`: merge conflicts and leftover markers (`Conflicts`, `CheckConflictMarkers`)
  - `brief/loggrep/`: `gx brief log --grep` (`Run`)
  - `brief/basetree/`: checks out a branch's merge base with the changed tests
    (`AddBase`, `Base`, `ErrDirNotOnBase`); each checkout holds a file lock,
    and the next `AddBase` sweeps this repo's abandoned ones
  - `brief/machine/`: load and process count
    (`SystemSample`, `SystemLoad`, `Sample`, `SampleFunc`; never imports `brief`)
  - `brief/childproc/`: runs a child that receives this process's interrupts
    (`RunForwardingSignals`; never imports `brief`)
## `server/`, Tickets, PR flow and Schedules

These sections are in `.ai/packages-server.md`: `server/` (with `server/sessions/`, `server/merge/`,
`server/sched/` and the other `server/` packages), `schedules/`, `tickets/` and `apiclient/`.
Read it with the Read tool, as you read this file.

## `ralphloop/`

- `ralphloop/`: the iteration lifecycle:
  - `lifecycle.go` (`OneIteration`, `IterationWorktree`, Prepare/Resume/Discard/Finish, `WaitIterationFinished`),
  - `finish.go` (finish path, adoption, cherry-pick merge),
  - `conflict.go` (cherry-pick conflicts)
- `ralphloop/agent`: agent kind, tiers, skill names, launch args (leaf)
- `ralphloop/runlog`: run log (`Event`, `AppendEvent`, `ReadEvents`; owns the one `eventLogMu`),
  `EventSink`, `NoopEventSink` (imports `agent` only)
- `ralphloop/ticketops`: ticket status writes
  (`Claim`, `MarkDone*`, `SetStatus`, `UpdateTicket`, `Pause*`, `ResumeTicket*`, `UnmuteTicket`,
  friction stamping; imports `runlog` and below)
- `ralphloop/metrics`: session metrics and cost
  (`SessionHomes`, `SessionsTotals`, `SessionIDsTotals`, `SessionCost`, `ClaudeSessionDays`, `WriteMergedMetrics`;
  imports `agent`, `ticketops`)
- `ralphloop/deps`: external operations table (`Deps`, `DepsOverrides`, `DefaultDeps*`, `OutputTail`),
  dependency install (imports `agent`, `metrics`)
- `ralphloop/worktree`: iteration naming
  (`IterationLabel`, `IterationBranch`, `IterationWorktreePath`, `IterationKey`, `IterationIdentity`,
  `ConflictLabel`), the one worktree lock (`Lock`, `WithWorktreeLock`), `BranchExists`, `FindIterationSession`,
  `RemoveIterationWorktree` (imports `deps`)
- `ralphloop/schedule`: `RunScope`, `Frontier`, `PlanWaves`, `StuckPlanError`, `EpicQueue`, `TicketVerdict`,
  `AllDone`, `LoadNamedEpic`, `EpicCounts`, `CountsOf`, `EpicTotals` (imports `runlog`)
- `ralphloop/notify`: chat, Slack and Telegram notifications and state
  (`ServerChat`, destinations, `NotificationState`, `SendMessage`, `RenderCountsLine`;
  imports `agent`, `runlog`, `schedule`, `ticketops`; no engine package imports it,
  the server wires it through `EventSink`)
- `ralphloop/merge`: merge and landing mechanics, and the epic squash
  (`MergeTicket`, `StampMerged`, `MergePreflight`, `RecoverMergeSession`, outcome constants,
  land lock and marker `AcquireMergeLock*`, trailer keys and readers; imports `agent`, `deps`, `metrics`, `runlog`)
- `ralphloop/verify`: done-ticket verification
  (`VerifyEpic`, `VerifyParams`, `VerifyDeps`, `DefaultVerifyDeps`, `TicketVerification`, `Merging*`, `Evidence*`,
  `Leftovers`; imports `deps`, `merge`, `runlog`, `worktree`)
- `ralphloop/supervise`: agent supervision: launch types, guards, wait-for-finish and recovery files
  (`LaunchParams`, `Gate`, `NewGate`, `WaitForFinish`, `ConfirmFinished`, `WaitForBackgroundTasks`,
  `RunnerRateLimit`, `HoldRateLimit`, `RecordLiveSession`, `BlockedPausedError`, `NewContextCap`, `PersonInput`,
  `ModelGuard`, `ModelMismatchError`, `ModelMatches`, `IsImplementType`, `LongTicketGuard`, `ContextCapState`,
  `AlreadyFinished`; imports `agent`, `deps`, `runlog`, never the root)
- `ralphloop/supervise/startprompt`: launch-and-prompt entry points
  (`StartAndPrompt`, `Hooks`, `Launched`, `PromptedLaunch`, `AdoptedLaunch`, `LaunchFailure`, `LaunchFailureKind`,
  `StallNudgeText`; imports `supervise`, `deps`, `runlog`)
- `ralphloop/internal/fixture`: file and transcript test helpers
  (imports no `ralphloop` package; helpers needing `Deps`, `EventSink` or `runnerfake` go elsewhere)
- `ralphloop/internal/fakes`: test doubles
  (`FakeDeps`, `TestDeps`, recording runner and sinks;
  imports `deps`, `agent`, `runlog`, `fixture`, `runnerfake`; packages below `deps` cannot import it)

## Agents, tools and git

- `mockcapture/`: stored mocks (`Save`, `Parse`, `Shoot`, `Browser`)
- `agentrunner/`: the agent-runner interface
- `nativerunner/`: PTY and headless runners
  - `nativerunner/typedprompt`: the prompt gx last typed into a session, on disk
  - `nativerunner/holder`: pty holder process, socket protocol, client (`nativerunner` imports it, never the reverse)
  - `nativerunner/proctable`: process table and holder-exit watcher (stdlib only)
- `harness/`: what runs inside an interactive agent session
- `modelrules/`: pure model-switch rules:
  `ParseID` (family, version), `Latest` (latest of a family in the list), `Effort` (carry-over);
  stdlib only
- `herdr/`: herdr CLI client: multiplexer workspace calls and `Ping`
- `notifykind/`: catalog of 16 notification kinds (stable id, name, hint, default flag);
  stdlib only, so `config`, the registry and the server all import it
- `config/agentenv/`: agent env variable rules and expansion; stdlib only
- `runner/`: runs a child command with inherited stdio
- `git/`: git operations. Sub-packages may import it, never the reverse
  - `git/internal/run`: runs git children
    (`Run`, `RunWith`, `RunRaw`, `RunError`, `Exec`/`AllowFail`); `git` re-exports the public names
  - `git/stage`: staging, unstaging, patch apply, delta/commit diffs, `StagedFiles`
  - `git/history`: fast-forward merge, `TreeID`, cherry-pick, trailers, reword, amend
  - `git/pr`: GitHub PRs via `gh` (list open/closed, comments, facets, URLs)

## `ui/`: TUI

`ui/app` is the root model; one package per tab or component.

- `ui`: render kit and tokens (styles, frames, overlays, icons, key hints). A helper with a domain gets its own package
- `ui/tickets`: Tickets tab root (`Model`); children never import it
  - `ui/tickets/rowfmt`: leaf: metrics, pause labels, live row
  - `ui/tickets/tabapi`: names `ui/app` and `ui/agents` use: `ServerAPI`, `ServerLink*`, messages
  - `ui/tickets/preview`: preview pane
  - `ui/tickets/rowactions`: row menus, row editor, watch modal
  - `ui/tickets/queue`: `QueueModel` and children
  - `ui/tickets/queue/header`: title, run-state banner, epic status and recently finished rows
    (`Header`, `FinishedLines`)
  - `ui/tickets/queue/rows`: tree builder and row renderer (`Rows`, `RowsEnv`, `Node`, `Row`)
  - `ui/tickets/sidebar`: sidebar tree
  - `ui/tickets/serverlink`: `Binding`: client, last snapshot, project scope, link state
  - `ui/tickets/internal/tickettest`: shared test helpers
- `ui/badge`: badges, chips, buttons (`RenderBadge*`, `RenderChip`, `RenderButton`); imports `ui`, never the reverse
- `ui/gitops`: bump, push, pull handling shared by `ui/status`, `ui/log`
- `ui/commitops`: commit handling shared by `ui/commit`, `ui/log`
- `ui/fuzzy`: fuzzy matching and scoring
- `ui/refrules`: important-ref rules and colour resolve (used by `ui/log`)
- `ui/cmdoutput`: command-output recorder
- `ui/program`: `New`, used instead of `tea.NewProgram` so every TUI gets the 15 fps cap
- `ui/pushstate`: push-state styles (pushed, unpushed, diverged)
- `ui/status/stagemodal`: stage modal of `ui/status`
- `ui/status/filetree`: file tree pane (`Pane`, `Data`, tree entries, layout, chrome)
- `ui/status/statusflows`: test-only: stage end-to-end flows
- `ui/worktrees/launch`: terminal launchers
  (the only `ui/worktrees` package importing `herdr`; `cmd/serverctl` uses `Ping`)
- `ui/worktrees/modal`: modals of `ui/worktrees`
- `ui/agents/agentstyle`: shared agent row styles
- `ui/agents/terminal`: attached terminal pane and copy mode
- `ui/agents/create`: create-agent form
- `ui/agents/jump`: jump-to-agent popup

## `testutil/`: fakes and helpers

- `testutil/agentfake`: fake Claude, shared core.
  Fake Claude and Codex: controls, hooks and rig helpers: [agentfake.md](agentfake.md)
- `testutil/agentfake/codex`: fake Codex (imports `agentfake`)
- `testutil/agentfake/tuiclaude`: fake interactive claude, `TUIClaude` (imports `agentfake`)
- `testutil/runnerfake`, `testutil/vtterm` (terminal-emulator rig), `testutil/teatestv2`, `testutil/claudeenv`
- `testutil/vitefake`: scripted fake `pnpm` for Dev mode fixtures
  (control file `VITEFAKE_CONTROL`, binary in `cmd/pnpm`)
- `testutil/readfake`: scripted fake `claude` and `codex` for limits readings
- `testutil/ghfake`: fake `gh` for the PR flow scenarios
- `testutil/claudefake`: Claude login fakes (state and call log in `GX_CLAUDEFAKE_LOGIN_DIR`),
  fake macOS `security` in `cmd/security`

### `testutil/gxfixture`: e2e fixture program

New knob or scenario: `.ai/fixture-knobs.md`.

- `gxfixture start <scenario>` starts an isolated real `gx server` (pty runner, `fakeclaude` as
  `claude`), prints JSON without login secrets (`web_url`, `pages`, `pid`, `log_file`, ...) and leaves
  it running. `gx`, `open`, `env` and `stop` then take `<scenario|pid>`. Without `start`,
  `gxfixture <scenario>` runs in the foreground until SIGTERM. Usage: `skills/gx-ui-check/FIXTURE.md`
- `log_file` holds only what the server process prints, such as a crash trace. Warnings are in the
  server log, read with `gxfixture gx <scenario|pid> server logs`
- Per-ticket worker behaviour (finish/ask/fail) is in `.agentfake-worker.json`, see `catalog/scenarios.go`
- `testutil/gxfixture/spec`: scenario data model
  (`Scenario`, `Epic`, `Ticket`, `SessionSpec`), the printed `Output`,
  and scenarios needing nothing from the program (`spec/epicdiff`, `spec/slicepages`)
- `limitstimed` wires the `limits-timed` scenario (reading fakes, seed, interval env)
- `storeseed` seeds records before server start; `holderdiag` describes a session that did not start
- `presentationsseed`: the `presentations*` scenarios and the files they put on disk
- `stableroot` claims the fixture's root dir (`--stable-root`: one locked fixed dir, leftovers reaped)
- `lifetime` says when a fixture ends and why (parent gone, lifetime limit, signal, `stop`)
- `testutil/gxfixture/catalog`: scenario registry (`catalog.Scenarios`, `catalog.Names()`; data only)
- `hostfileseed`: `host-files` repo files and second origin (layout and chat lines in `main`'s `hostfiles.go`)
- `designflows`, `limitsflows`, `loginflows` (Claude login), `webflows`, `inlineflows`: test-only scenario tests
  (each `TestMain` calls `fixturetest.Run`). A new flow test goes in its area's flows package
- `fixturetest`: shared harness (`Start`, `Running`, web client, binary builds); helpers two packages need go here.
  Only tests of program internals (`parseArgs`, `isolatedEnv`, health and shutdown files) stay in `package main`
- `testutil/gxfixture/tuiflows`: real-binary TUI suite
- Outputs of the `cache-gate*`, `pr-flow-*` and `chat-capture` scenarios: `.ai/fixture-knobs.md`

## Guards

- `sizeguard/`: test-only limits on package, file and type size (see "File size" in `index.md`)
- `envguard/`, `playwrightguard/`: test-only guards on process-env use and the Playwright flow budget
- `adrguard/`: test-only guard that fails when two files in `docs/adr/` share a number

Run `go list ./...` for the full list.
