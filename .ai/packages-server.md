# Package map: server and tickets

The `server/` packages and the Tickets, PR flow and Schedules packages. The entry point is
`.ai/packages.md`. The terms "root", "leaf" and "test-only" are defined there.

## `server/`: the gx server

Most expose `Routes()`; the root implements their `Host` or `Deps`; they never import the root.

- `server/serverflows/`: black-box tests of `server` (dev mode, heartbeat, runner options, unavailable, parallel)
- `server/servertest/`: test helpers; `server/servertest/rigs/`:
  leaf scenario rigs and the design, grilling, advancing and prompt session fixtures (`promptsession.go`)
  - `server/servertest/diskrig/`: `DiskRig`, a test server with faked disks
- `server/notifyadapters/`: the Desktop and Web toast notification channels, the chat policy and the
  gates every server channel shares (`Deps`, filled by the root)
- `server/wire/`: wire types, consts, pure methods (no behaviour, no import of `server`)
- `server/wire/statspage/`: the `/v1/stats` payload (generated to `webui/src/generated/statspage.ts`,
  re-exported by `server.ts`)
- `server/scratchpad/`: the Scratchpad, one plain-text note per server as a JSON file in the state dir
  (`Store` with revision check, web-only read and save routes; a damaged file is never overwritten)
- `server/wire/limitburn/`: wire types of a usage limit's burn, chip and forecast (generated to
  `webui/src/generated/limitburn.ts`, re-exported by `server.ts`; imports nothing from `server`)
- `server/wire/ops/`: data-only wire types (schedules, cleanup, settings page, restart, web info, design drafts,
  Scratchpad),
  generated to `webui/src/generated/ops.ts`, re-exported by `server.ts`;
  also ask-hook and Default harness types (web-unused, not generated)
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
- `claudeauth/`: Claude login `State`, `Snapshot`, `IsLoginError` (leaf)
- `server/claudelogin/`: Claude login state: keychain and `claude auth status` checks, the
  `claude -p` request that declares and ends a logout, schedule, login clock, saved state
  (`claudeloginwire.go`; `servertest.WithClaudeLogin`; imports `claudeauth`, `procgroup`)
- `server/disk/`: free-space status, watch loop, hold, clean-now flow, temp sweep
  (root sets `HealthSink`; `cmd` uses `FileFreeSpace`)
- `server/limits/`: Claude limit store, limit history, per-harness usage samples with gate and override,
  usage summary, burn stats, token poll (root passes `SpendDays` from the budget ledger)
- `server/limits/spendlimit/`: parser of the Spend limit text in `claude -p /usage` and the stored Spend
  limit (imports `server/wire/spendlimit`; `server/limits` imports it, never the reverse)
- `server/wire/spendlimit/`: wire shape of the `spend_limit` block of the usage summary (imports nothing
  from `server`)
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
- `server/wire/{ticketwriting,epicslice}/`: ticket-writing, Slice types
- `server/wire/prompttext/`: typed-text checks
- `server/sessions/progress/`: a chat's Progress list: the report and remove routes and the step rules
- `server/wire/progress/`: Progress list types, requests and the limit checks the CLI shares
  (generated)
- `server/wire/checkstatus/`: project check config types (generated)
- `server/wire/startdesign/`: start-design and finish-move request, result and refusal reasons
  (generated)
- `server/judgeratio/`: the work-to-estimate ratio a Judge is given
- `server/stats/`: read model behind `GET /v1/stats`: throughput, friction, cost, grilling, pins
  (imports `limits`; root implements `MapEpics`; `WebShare` for epic detail)
- `server/sessions/`: interactive sessions:
  `Manager`, `Stopper`, `Launcher`, `PageWatches`
  and `Resumer` (resume, restore, handoff, link, step, fix agent).
  Imports `chat`, never the reverse;
  root implements `Host`, `Prompter`, back-calls, and calls `Watches.Close()`
  at the `session-watches-close` shutdown step
  - `server/sessions/sessmeta/`: `Meta`, the record a session's state dir keeps (`sessions.Meta`
    is an alias), and `SwitchTarget`
  - `server/sessions/sessionroute/`: the decode handler, `CreateOrOpenLive` (create a chat with a
    fixed name, or return the live one) and the Queue agent and plain chat refusals the session
    routes share
  - `server/sessions/focus/`: `FocusReports`, which clients are connected and what they have on screen
  - `server/sessions/switchstate/`: the running and failed hand switches (`States`)
  - `server/sessions/webflows/`: test-only: web session create and focus, commands, grilling
  - `server/sessions/mapepics/`: `MapEpics` (map epic of an address, design-start stamp, launch
    tier) and the claim of a Design's next map ticket
  - `server/sessions/chattext/`: groups sessions and conversation records into chats, finds their
    conversation files, reads the text the Person and agent wrote (used by `closedchats`)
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
  - `server/sessions/prompt/autoqueuer/`: auto-queue switch, countdown and readiness rules; `Prompt` embeds it
  - `server/sessions/prompt/dialogkeys/`: claude dialog answers: keys and held-call input
  - `server/sessions/prompt/keyinput/`: checks session keys, plans Codex question answers
  - `server/sessions/prompt/answerflows/`: test-only: keys, question, plan, permission and Codex cards
  - `server/sessions/banners/`: test-only: banner, failure, AFK, draft, link
  - `server/sessions/convflows/`: test-only: conversation sweep, conversations, grilling conversation, handoff
  - `server/sessions/infoflows/`: test-only: session info (context, model, usage, run end)
  - `server/sessions/restoreflows/`: test-only: Restore of Codex plain chats whose rollout is compressed or archived
  - `server/sessions/watchflows/`: test-only: session, chat, subagent watches, switch confirm
  - `server/sessions/convrecord/`: conversation record: token and cost totals, Grilling round counts
  - `server/sessions/fixagent/`: `/gx-investigate` fix agent for a paused ticket or failed migration
  - `server/sessions/startinitiative/`: `Starter` of an Initiative's `/gx-initiative` session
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
- `server/slicereorder/`: `POST /v1/epics/slices-order`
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
  - `server/merge/rebase/`: `Rebaser`, rebase on main: actions, hooks, progress, run-log events,
    restart recovery and the `epics/rebase*` routes. It imports `server/merge`, never the reverse:
    recovery reaches `merge` through `Deps.RecoverRebase`
  - `server/merge/prrebase/`: rebases a PR epic's branch onto its origin branch and
    `origin/<trunk>` and pushes it with a lease (imports `git`, `git/history`)
  - `server/merge/mergetest/`: shared fixtures:
    `Fixture`, `PauseRoot`, `AssertRootQueued`, `EpicMD`, `AssertStamps`, `FinishCommitless`
  - `server/merge/mergeflows/`: end-to-end merge tests
  - `server/merge/prupdateflows/`: end-to-end tests of rebasing a conflicting PR's branch
- `server/mockreview/`: `EnsureAdded` adds an epic's one mock review ticket when a ticket has a
  `## Mock check` (imports `tickets` packages only). `Check` runs the end-of-epic review;
  `mockreviewrun.Branch` runs it with the gx built from a gx checkout, through the hidden
  `gx mock review-check`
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
  - `server/sched/deadlocks/`: the roots now in deadlock
  - `server/sched/notefiles/`: names and removes a ticket's launch note files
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
  - `tickets/promotecopy`: saved copy of an unfinished promote and the names it holds (leaf: `fsutil` only)
  - `tickets/oneoff`: one-off and slug helpers
    (`Slug`, `IsOneOffEpic`, `IsOneOffTicket`, `IsOneOffsEpicName`, `EpicAddress`, `OneOffFile`; imports `tickets`)
  - `tickets/ticketmove`: ticket move, id allocation, ref rewriting
  - `tickets/ticketmigrate`: migrations and backfills (`Migrate*`, `Backfill*`, pause migration, store walk)
  - `tickets/ticketgit`: trunk resolution, repo opening, epic spec path, iteration-branch parsing
    (imports `tickets`, never the reverse)
  - `tickets/ticketspec`: publish side (lint-claims, manifest, verify plan, publish checks, estimates)
  - `tickets/ticketspec/flowcatalog`: the e2e flow numbers lint-claims checks against (`Load`, `Nearest`)
- `apiclient/`: server client:
  six sub-clients (`Sessions`, `Tickets`, `Admin`, `Reads`, `Queue`, `Web`) on one transport.
  Call `c.Sessions.Stop(...)`; a new method goes on its area's sub-client, and `Client` keeps only transport calls
