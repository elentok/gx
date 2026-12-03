# Package map

There is no `internal/` directory. Top-level packages live at the repo root. "Root" below means the
parent package of the entry. "Leaf" means it imports no sibling. "Test-only" means no non-test code.

## `cmd/`: CLI commands (`gx tickets`, `gx agent`, ...)

A command package exports `New...` constructors and a `Deps` struct holding its test hooks (some
have a `DefaultDeps`).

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
- `cmd/config`: `gx config` and `gx notify` (`New`, `NewNotify`)
- `cmd/codex`: `gx codex` doctor and setup
- `cmd/doctor`: `gx doctor`
- `cmd/evolve`: `gx evolve` run, skip, all, inputs, export
- `cmd/skills`: `gx skills install|uninstall` (`Refresh` for `gx server start`)
- `cmd/term`: `gx term`
- `cmd/schedules`: `gx schedules list` and `show <project:slug>`
- `cmd/limits`: `gx budget`, `gx usage`, `gx afk`, `gx vimode` (`gx server status` calls `BudgetLine`)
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
  root passes `ticketsmigrate`, `ticketsvalidate`, `ticketsreview`, `ticketsdraft`, `ask`,
  `answer`, `block` and the `ticketsflow` verbs as extras
- `cmd/ticketsmove`: `gx tickets move` and `close`
  (`CloseFollowUp`, `ReasonPromoted`, `RefuseIfActive` also serve `ticketsflow`; never imports `cmd/tickets`)
- `cmd/claimlint`: claim lint checks (`gx claim-commands`), for `cmd/tickets`
  (`add --body`), `cmd/ticketsflow` (`publish`, `lint-claims`) and `cmd/ticketsdraft`
- `cmd/ticketsflow`: workflow verbs `epic`, `publish`, `follow-up`, ensure verbs,
  `verify-plan`, `calibration`, `lint-claims`, `filter-run-log`
  (`Commands`; `Deps` has `WriteFile` and a lazy `CommandTree`)
  - `cmd/ticketsflow/runlogview`: prints the filtered run log (`Filter`, `Print`, `IsSchedulerScan`)
- `cmd/ticketsdraft`: `gx tickets draft` (publish manifest and body skeletons)
- `cmd/ticketsmigrate`: `gx tickets migrate` (`gx restart-check` calls `DryRunChanges`)
- `cmd/ticketsvalidate`: `gx tickets validate`
- `cmd/ticketsreview`: `gx tickets review-bundle` (`ensure-code-review` uses `CodeChangingTickets`)
- `cmd/ticketref`: ticket, epic and project resolution: addresses, paths, bare epic names
  (`FindTicket`, `ProjectRoot`, `ResolveEpicArg`, `TicketLabel`, `NewEpicScopedCmd`,
  `ResolveAddTarget`, `CompleteEpicNames`, `SplitProjectEpic`, `PingServer`, `PingLabels`)

## `cmdrules/`

- `cmdrules/`: shell rules of guard-bash, claim lint and Design stats (leaf, stdlib only)

## `brief/`

- `brief/`: runs a developer tool and prints a short report (core of `gx brief`: tools, log, index, exit codes).
  Sub-packages may import it, never the reverse
  - `brief/conflicts/`: merge conflicts and leftover markers (`Conflicts`, `CheckConflictMarkers`)
  - `brief/loggrep/`: `gx brief log --grep` (`Run`)
  - `brief/basetree/`: checks out a branch's merge base with the changed tests
    (`AddBase`, `Base`, `ErrDirNotOnBase`); each checkout holds a file lock,
    and the next `AddBase` sweeps this repo's abandoned ones
  - `brief/machine/`: load and process count
    (`SystemSample`, `SystemLoad`, `Sample`, `SampleFunc`; never imports `brief`)
  - `brief/childproc/`: runs a child that receives this process's interrupts
    (`RunForwardingSignals`; never imports `brief`)

## `server/`: the gx server

Most packages expose `Routes()`. The root implements their `Host` or `Deps` interface; they never
import the root.

- `server/serverflows/`: black-box tests of `server` (dev mode, heartbeat, runner options, unavailable, parallel)
- `server/servertest/`: test helpers; `server/servertest/rigs/`:
  leaf scenario rigs and the design, grilling, advancing and prompt session fixtures (`promptsession.go`)
- `server/wire/`: wire types, consts, pure methods (no behaviour, no import of `server`)
- `server/wire/ops/`: data-only wire types (schedules, cleanup, settings page, restart, web info, design drafts),
  generated to `webui/src/generated/ops.ts`, re-exported by `server.ts`;
  also ask-hook, Default harness and project add types (web-unused, not generated)
- `server/schedules/`: per-machine Schedule state in the state dir
  (machine id, switch, baseline with forward-only `Advance`, skip log of newest 10, cleanup; scheduler comes later)
- `server/broker/`: SSE event broker and throttle (imports `wire` only)
- `server/webtls/`: web TLS: root and leaf certificates, SNI and source-IP listeners, host allowlist, root downloads
- `server/web/`: web listener: bind, login-gated mux, static and dev proxy, CLI-facing web calls, stream bookkeeping
- `server/devvite/`: Dev mode Vite supervisor:
  installs when `node_modules` is stale, starts Vite on a free loopback port,
  reports `running` only after a real HTTP probe, never restarts on its own
  (`New`, `Set`, `Restart`, `Snapshot`, `Close`; `Launcher` is the spawn and probe seam;
  imports stdlib and `server/procgroup`)
- `server/procgroup/`: runs a child in its own process group, stops the group with SIGTERM then SIGKILL after a grace
  (`Configure`, `Stop`; stdlib only)
- `server/devbuild/`: Dev build (`make install` in the Dev checkout):
  owns the process and the in-memory last result, one raw log per build under `logs/build` in the state dir
  (`New`, `Start`, `Snapshot`, `LogDir`, `Prune`; `GET /v1/dev-build`, `POST /v1/dev-build/start`;
  checkout, log folder, change observer via `Config`;
  imports stdlib, `x/ansi`, `brief`, `broker`, `procgroup`, `wire`)
- `server/webauth/`: web login: login store (password, TOTP, devices, setup code, rate limits),
  cookie gate (`Gate`), login routes (imports `webtls`, `wire`; also used by `cmd`, `testutil/gxfixture`)
- `claudeauth/`: the Claude login `State`, `Snapshot` and error classification (`IsLoginError`; leaf, no gx imports)
- `server/claudelogin/`: the Claude login state: keychain and `claude auth status` checks, the
  `claude -p` test request that declares and ends a logout, their schedule and login clock, saved state
  (root wires it in `claudeloginwire.go`; `servertest.WithClaudeLogin`; imports `claudeauth`, `procgroup`)
- `server/disk/`: free-space status, watch loop, hold, clean-now flow, temp sweep
  (root sets `HealthSink`; `cmd` uses `FileFreeSpace`)
- `server/limits/`: Claude limit store, limit history, per-harness usage samples with gate and override,
  usage summary, burn stats, token poll (root passes `SpendDays` from the budget ledger)
- `server/budget/`: daily spend budget:
  ledger, soft and hard latches, override and increase, poll, budget kill, hard-limit grace countdown, notices,
  budget-changed events
  (imports `limits`; calls `Host.PauseTicket`; extra-usage and long-ticket checks stay in root)
- `server/health/`: system health report:
  CPU, memory, disk meters, process and owner probes, CPU spike watch, start incident note
  (root implements `Sessions` for session meta;
  `cmd` uses `CPUSpikeDir`, `CPUWatchConfig`, `StartIncidentPath`, `FileSystemHealth`, `FileProcesses`)
- `server/hostedfiles/`: hosted-file routes: resolve, link, extra roots, raw and token file reads
  (`Deps` read on each request)
- `server/judges/`: a Judge's assignment in parts, the tickets it lists, its pinned git history,
  tools, ready and submit (`Judges`); its `Records`; its `FollowUps` (scan, retry, person actions)
- `server/wire/judges/`: wire types of a Judge's calls, its tool names, result shape and the part size limit
- `server/wire/ticketwriting/`: ticket-writing progress wire types (generated)
- `server/wire/prompttext/`: typed-text checks
- `server/stats/`: read model behind `GET /v1/stats`: throughput, friction, cost, grilling, pins
  (imports `limits`; root implements `MapEpics`; `WebShare` for epic detail)
- `server/sessions/`: interactive sessions:
  `Manager`, `Stopper`, `Launcher`, `PageWatches`
  and `Resumer` (resume, restore, handoff, link, step, fix agent).
  Imports `chat`, never the reverse;
  root implements `Host`, `Prompter`, back-calls, and calls `Watches.Close()`
  at the `session-watches-close` shutdown step
  - `server/sessions/chat/`: session chat:
    `Chat` (reads, failure banner), `Poll`, parsed-chat `Cache`, run-end parser, `ContinueAction`, `AcceptsKeys`;
    reaches sessions through `Source` (root's `chatSource`; tests fake it)
  - `server/sessions/chat/filecache/`: transcript path and file caches
    (`TranscriptPaths`, `FileCache`, `AuthFailures`, `DefaultTranscriptMissTTL`; never imports `chat`)
  - `server/sessions/chat/livereads/`: session reads the chat core never calls back into
    (`Reads`: command list, screen, permission dialog;
    `DialLive`, `QueueAgentRefusal`, `TicketPtyDir`, `ConversationUsage`; imports `chat`)
  - `server/sessions/chat/roundparse/`: Grilling round parser
    (`RoundCards`, `ParseRoundSegment`; never imports `chat`)
  - `server/sessions/agentlogs/`: daily pruning of all projects' agent logs (`AgentLogs`)
  - `server/sessions/alerting/`: banners, chat Questions (`Banners`)
  - `server/sessions/prompt/`: session prompts:
    auto-advance countdown, turn settle, draft clearing, start clock, prompt send and keys, first prompt,
    actions, actionables; all six prompt routes (incl. `sessions/auto-advance`, `/cancel`); no `Host`
  - `server/sessions/prompt/promptimages/`: Prompt images, their routes, Draft history pick
  - `server/sessions/prompt/countdown/`: per-session countdown set
  - `server/sessions/prompt/dialogkeys/`: claude dialog answers: keys and held-call input
  - `server/sessions/prompt/answerflows/`: test-only: keys, question, plan, permission and Codex cards
  - `server/sessions/banners/`: test-only: banner, failure, AFK, draft, link
  - `server/sessions/convflows/`: test-only: conversation sweep, conversations, grilling conversation, handoff
  - `server/sessions/infoflows/`: test-only: session info (context, model, usage, run end)
  - `server/sessions/watchflows/`: test-only: session, chat, subagent watches, switch confirm
  - `server/sessions/convrecord/`: conversation record: token and cost totals, Grilling round counts
  - `server/sessions/fixagent/`: `/gx-investigate` fix agent for a paused ticket or failed migration
  - `server/sessions/claudegate/`: `Gate`, the refusal of new Claude sessions while the login blocks
  - `server/sessions/modelrows/`: the model picker's rows from the cached model lists
- `server/ticketwrite/`: single-ticket writes, so far leaf types:
  `RecoveryHold`, `RecoveryState`, `PauseFold`, `NudgeLimiter`, `PauseChatDetail`, `RetroSubmit`
  (`Server` methods come later)
- `server/recovery/`: failure recovery:
  planning, rule/investigate/propose/escalate actions, recovery verbs, investigate flow, follow-ups,
  bad round block filing, `LaunchSkill`/`LaunchPrompt`; route `tickets/approve`.
  Imports `ticketwrite`; root implements `Host` (`LiveIteration`) and passes the pause hold.
  Import as `srvrecovery` (clashes with top-level `recovery`)
- `server/settings/`: settings holder, config reload, status and file watch
  (imports `wire` only; root registers appliers)
- `server/runs/`: run registry (`Run`, `TrackedRun`, `Registry`)
- `server/index/`: ticket index, store watch, poll/watch loop, project, lock and history reads
  (imports `wire`, `broker`; root registers `OnRescan` steps and the migration gate)
- `server/projects/`: project `Registry`, start-up `Migrator` and `Checks`, their routes,
  scratch and outbox projects, `AgentEnv` (imports `index`, `runs`, `settings`, `wire`; also used by `cmd`)
- `server/queue/`: queue and pause gate, Queue agent rows, AFK and vi mode, one-offs
  (submit, sweep; `IsOneOffEpic`, `EpicAddress` live in `tickets`);
  imports `index`, `projects`, `runs`, `broker`, `wire`; also used by `cmd`
- `server/harness/`: harness and runner choice
  (resolution order, Default harness, labels, missing-program checks, runner selection),
  `/v1/settings/agents` routes (imports `index`, `projects`, `queue`, `runs`, `settings`, `wire`).
  Root imports it as `harnesschoice` (clashes with top-level `harness/`)
- `server/merge/`: epic merging and landing:
  `Merger` (merge, recovery, late-finish and hand-merged scans),
  `Landing` (dirty-trunk merge, stash-merge, trunk conflicts),
  `Reconciler` (parent-defect and late-finish `OnRescan` steps); routes `epics/merge`, `epics/stash-merge`.
  The merge guard's `closeAndWait` stays with root shutdown
  - `server/merge/mergetest/`: shared fixtures:
    `Fixture`, `PauseRoot`, `AssertRootQueued`, `EpicMD`, `AssertStamps`, `FinishCommitless`
  - `server/merge/mergeflows/`: end-to-end merge tests
- `server/epics/`: epic read models
  (ticket detail, epic list and detail, epic and design cards, map progress, recently finished)
  and epic-state predicates; routes `tickets/detail`, `epics`, `epics/detail`
  - `server/epics/epicflows/`: test-only: epic-detail end-to-end tests
- `server/workspaces/`: ordered workspaces, membership, hold marks, persisted;
  publishes `workspaces-changed` (leaf; imports `broker`, `wire`, `tickets`)
- `server/archive/`: archives finished loop epics
  (stop Sessions, clear hold, rename into `.archive`, stamp, re-key Sessions);
  route `epics/archive`, also called by `cleanup/archive-epic`
- `server/designs/`: Design sessions (open, worktree, delete, cleanup the Manager and rescan call back);
  routes `designs/open`, `designs/delete`, `designs/worktree`; `Drafts`: New Design drafts
- `server/designs/ticketwriting/`: writer and ticket states of ticket writing (pure; `Build`)
- `server/ticketops/`: ticket operations:
  ask and answer, agent verbs, cancel, unmute, retry, recommend, repair (resume, start over, merge, verify).
  Reaches the root run loop through `Launch` (tests use `launchFake`)
- `server/sched/`: scheduling top of the lifecycle:
  `Reclaimer` (startup reclaim of saved runs, `ResolveRun`, `Resume`),
  `Launcher` (`ClaimAndLaunch`, launch, `finishRun`/`settleRun`, `NotifyDone`),
  `Scheduler` (claim loop and caps, base and merge-target rules, gate watchdog, deadlock check,
  finished-claim watchdog, live iterations),
  `Explainer` (verdicts, pending rows, claim holds, check-lock label);
  routes `iterations`, `queue`, `tickets/explain`.
  Root implements `ReclaimHost`; `Scheduler` implements `LaunchHost` and the root `Launch` hook (`LiveIteration`);
  `Explainer` reads `Scheduler` directly and the claim pass asks it for holds
- `server/lifecycle/`: start, stop, restart plumbing:
  state-dir lock, log file, start-up steps, restart check, config-reload apply order
  (root implements `StartupHost`, `ReloadHost`)

## Tickets, PR flow and Schedules

- `server/prflow/`: server logic of the PR flow (separate because likely hosts are at `sizeguard` limits);
  so far the ticketless PR activity log `pr-activity.jsonl` beside an epic's `ticket.md`
  (`Append`, `Read` newest first, `ResetTime`, counts only after the newest Try again reset)
- `schedules/`: stored Schedules (prompt plus run times):
  one markdown file per Schedule at `<project dir>/.schedules/<slug>.md`,
  validation with stable reasons, `Store` create/get/list/update/delete;
  the dot folder hides it from every store scan
- `tickets/`, `tickets/schema/`: local markdown ticket tracker
  - `tickets/tickettest`: shared test helpers
  - `tickets/candidates`: the duplicate candidates of a project (`List`) and the "code not on trunk" predicate
    (`Unbuilt`)
  - `tickets/epicstamp`: writers of an epic's `ticket.md` frontmatter
    (`WriteEpicTicketMD`, `EpicTiming`, `StampEpic*`, `OverwriteEpicFields*`, `ClearEpicFields*`,
    `EditEpicFrontmatterInner`, `MappingKeyIndex`;
    imports `tickets/schema`, `fsutil`, `projectlock`, never `tickets`; `tickets` imports it only in tests)
  - `tickets/mockcheck`: missing mock files named by a ticket's "## Mock check" (`Misses`)
  - `tickets/ticketlog`: pause log (`LogEvent`, `AppendLog`, `ReadLog`)
    and pause-round readers (question, rounds, answered, start-over, pause detail)
  - `tickets/oneoff`: one-off and slug helpers
    (`Slug`, `IsOneOffEpic`, `IsOneOffTicket`, `IsOneOffsEpicName`, `EpicAddress`, `OneOffFile`; imports `tickets`)
  - `tickets/ticketmove`: ticket move, id allocation, ref rewriting
  - `tickets/ticketmigrate`: migrations and backfills (`Migrate*`, `Backfill*`, pause migration, store walk)
  - `tickets/ticketgit`: trunk resolution, repo opening, epic spec path, iteration-branch parsing
    (imports `tickets`, never the reverse)
  - `tickets/ticketspec`: publish side (lint-claims, manifest, verify plan, publish checks, estimates)
- `apiclient/`: server client:
  six sub-clients (`Sessions`, `Tickets`, `Admin`, `Reads`, `Queue`, `Web`) on one transport.
  Call `c.Sessions.Stop(...)`; a new method goes on its area's sub-client, and `Client` keeps only transport calls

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
  (`ServerChat`, `NewServerChat`, `ServerChatConfig`, `ServerNotice`, `Destination`, `NotificationDestinations`,
  `NotifyTransports`, `NotificationState`, `LoadNotificationState`, `UpdateNotificationState`, `SendMessage`,
  `SendTestBatch`, `RenderCountsLine`;
  imports `agent`, `runlog`, `schedule`, `ticketops`; no engine package imports it,
  the server wires it through `EventSink`)
- `ralphloop/merge`: merge and landing mechanics
  (`MergeTicket`, `StampMerged`, `MergeDeps`, `MergeDepsOf`, `MergeParams`, `MergeResult`, `MergeSession`,
  `SourceRange`, outcome constants, land lock and marker `AcquireMergeLock*`, `ReadMergeLock`, `MergePreflight`,
  `ClearMerge`, trailer keys, `TicketTrailerValue`, `MergedTickets`, `EpicTrailerLines`, `RecoverMergeSession`,
  `LatestMergedSHA`, `LatestCherryPickedSHA`; imports `agent`, `deps`, `metrics`, `runlog`)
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
  (`FakeDeps`, `TestDeps`, `RecordingRunner` and `OnRunner*` hooks, `HostLiveAgent`, `RecordingSink`,
  `RecordingEventSink`, `AssertPaused`, `BlipRunner`, `BoundGiveUpRunner`, `OccupancySink`;
  imports `deps`, `agent`, `runlog`, `fixture`, `runnerfake`; packages below `deps` cannot import it)

## Agents, tools and git

- `agentrunner/`: the agent-runner interface
- `nativerunner/`: PTY and headless runners
  - `nativerunner/typedprompt`: the prompt gx last typed into a session, on disk
  - `nativerunner/holder`: pty holder process, socket protocol, client (`nativerunner` imports it, never the reverse)
  - `nativerunner/proctable`: process table and holder-exit watcher (stdlib only)
- `harness/`: what runs inside an interactive agent session
- `modelrules/`: pure model-switch rules:
  `ParseID` (family, version), `Latest` (latest of a family in the discovered list), `Effort` (carry-over);
  stdlib only
- `herdr/`: herdr CLI client: multiplexer workspace calls and `Ping` (TUI split launch, worktrees tab)
- `notifykind/`: catalog of 16 notification kinds (stable id, name, hint, default flag);
  stdlib only, so `config`, the registry and the server all import it
- `runner/`: runs a child command with inherited stdio
- `git/`: git operations. Sub-packages may import it, never the reverse
  - `git/internal/run`: runs git children
    (`Run`, `RunWith`, `RunRaw`, `RunError`, `Exec`/`AllowFail`); `git` re-exports the public names
  - `git/stage`: staging, unstaging, patch apply, delta/commit diffs, `StagedFiles`
  - `git/history`: fast-forward merge (`MergeBranchInto`, `MergeFastForward`), `TreeID`, cherry-pick, trailers,
    reword, amend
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
- `testutil/claudefake`: Claude login fakes. State and call log in `GX_CLAUDEFAKE_LOGIN_DIR`,
  read by the fake claude's `auth status` and test request (`State.API`) and the fake macOS `security`
  (`cmd/security`)

### `testutil/gxfixture`: e2e fixture program

New knob or scenario: `.ai/fixture-knobs.md`.

- `gxfixture <ready|mixed|finishing|edge>` starts an isolated real `gx server`
  (pty runner, `fakeclaude` as `claude`) and prints JSON
  (`web_url`, socket, state dir, hold file,
  `log_file` with server stdout+stderr and the cleanup command's output tail). SIGTERM stops it
- Per-ticket worker behaviour (finish/ask/fail) is in `.agentfake-worker.json`, see `catalog/scenarios.go`
- `testutil/gxfixture/spec`: scenario data model
  (`Scenario`, `Epic`, `Ticket`, `SessionSpec`), the printed `Output`,
  and scenarios needing nothing from the program (`epic-diff` in `spec/epicdiff`).
  New scenarios taking no `fixture` go there too (the program is near `sizeguard` limits);
  `scenarios.go` in `main` keeps the aliases
- `limitstimed` wires the `limits-timed` scenario (reading fakes, seed, interval env)
- `storeseed` seeds records before server start; `holderdiag` describes a session that did not start
- `testutil/gxfixture/catalog`: registry (`catalog.Scenarios`, `catalog.Names()`)
  in `scenarios.go`, `cachegate.go`, `launchstate.go`, `imagesscenarios.go`, `hostfiles.go`
  (data only; `host-files` repo files and second origin in `hostfileseed`,
  layout and chat lines in `main`'s `hostfiles.go`)
- `designflows`, `limitsflows`, `loginflows` (sign-in), `webflows`: test-only scenario tests
  (each `TestMain` calls `fixturetest.Run`). A new flow test goes in its area's flows package
- `fixturetest`: shared harness (`Start`, `Running`, web client, binary builds); helpers two packages need go here.
  Only tests of program internals (`parseArgs`, `isolatedEnv`, health and shutdown files) stay in `package main`
- `testutil/gxfixture/tuiflows`: real-binary TUI suite
- `cache-gate`, `cache-gate-custom` (`catalog/cachegate.go`) output `gate_dir`:
  fake `go` and `ps` in `bin/` (first on PATH), `go-hold` holds a fake build, `go-clean.log`
- `pr-flow-draft-ci-running`, `pr-flow-fixing`, `pr-flow-ready` (`spec/prflow.go`, `fakegh.go`)
  seed epic `ticket-search` with PR 412 in a `pr`-delivery project;
  `gh` is `testutil/ghfake` (first on PATH, `--fakegh` overrides), `origin` a bare repo.
  `pr-flow-ci-failing`, `pr-flow-merge-blocked`, `pr-flow-awaiting`, `pr-flow-merge-project`
  are in `spec/prflowblocked.go`.
  Output `gh_state` (edit to flip a check mid-run; call log beside it) and `origin`
- `chat-capture` (`chat.go`, endpoint in `chatcapture/`) outputs `chat_capture`:
  JSONL, one line per Slack or Telegram post (`transport`, `at`, `text`, `parse_mode`).
  CLI Telegram (`gx notify`) still hits the real host, so only Slack reaches it

## Guards

- `sizeguard/`: test-only limits on package, file and type size (see "File size" in `index.md`)
- `envguard/`, `playwrightguard/`: test-only guards on process-env use and the Playwright flow budget
- `adrguard/`: test-only guard that fails when two files in `docs/adr/` share a number

Run `go list ./...` for the full list.
