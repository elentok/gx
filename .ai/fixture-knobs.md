# Adding a gxfixture knob or scenario

Read this before probing `testutil/gxfixture`. Every path below was checked with `rg`.

## 1. Where a scenario lives

- The data model (`Scenario`, `Epic`, `Ticket`, `SessionSpec`, `CommandStep`, `RestartSpec`) is in
  `testutil/gxfixture/spec/spec.go`. A new knob is a new field on `spec.Scenario`.
  `Questions` (by ticket address) seeds an agent's open question and earlier answered rounds on a paused
  ticket through `testutil/gxfixture/questionseed`, in place of the bare by-gx round.
- Scenario definitions that need nothing from the fixture program are functions or vars in
  `testutil/gxfixture/spec/*.go` (one file per area: `agents.go`, `recovery.go`, `progress.go`, `stall.go`, ...).
- The registry is `catalog.Scenarios` (a `map[string]scenario`) in `testutil/gxfixture/catalog/scenarios.go`.
  Add the name there. `catalog.Names()` lists the keys, sorted. Bigger groups have their own
  catalog file (`cachegate.go`, `launchstate.go`, `imagesscenarios.go`, `hostfiles.go`).
- `catalog/scenarios.go` and `testutil/gxfixture/scenarios.go` (package `main`) only hold type aliases
  (`scenario = spec.Scenario`, ...) so the code stays short. Do not put data in `main`'s `scenarios.go`.
- Code that acts on a knob (seeding, starting children) is in `main`: `startup.go`, `seed.go`,
  `serve.go`, `sessions.go`. Seeding that needs only the state dir, store, root and git is in
  `storeseed` (`leftover.go`, `seedrest.go`, `seedschedules.go`).
- The packages are near their `sizeguard` limits. Prefer `spec` or a new file over growing a big one.

## 2. Env for the fixture's children

- `Scenario.Env` (`[]string` of `KEY=value`) is extra server environment: fake-agent knobs and server test hooks.
  Examples: `Env` in `spec/progress.go`, the `withEnv` helper in `spec/stall.go`.
- `spec.RootToken` (`{root}`, `spec/recovery.go`) in a value stands for the fixture's root dir.
  `startup.go` replaces it with `strings.ReplaceAll(kv, spec.RootToken, f.root)`. Use it for control files.
- `isolatedEnv(root, binDir)` in `testutil/gxfixture/env.go` builds the base env. It drops the real
  `HOME`, `XDG_*`, `GX_*`, `CLAUDE*` and `HERDR_*`, then sets temp ones. It returns `env` (for the server)
  and `cliEnv` (HOME, XDG, caches: what a CLI verb needs). The scenario `Env` is appended after it.
  Change `isolatedEnv` only for a variable every scenario needs; its test is `env_test.go`.

## 3. Extending `Output`

- `Output` is the JSON the fixture prints. It lives in `testutil/gxfixture/output/output.go`
  (apart from `spec` to keep `spec` under its size limit).
- Add a field with a `json:"snake_case"` tag, and a sub-struct for a group (see `HostFilesOutput`, `ModelFakesOutput`).
- Fill it in `startup.go` where `res` is built (see the `sc.ModelFakes` block that sets `res.ModelFakes`).
- Tests read it through `fixturetest.Running` (`testutil/gxfixture/fixturetest/fixturetest.go`); `Start`,
  `StartWith` and `Launch` start a scenario.

## 4. Fake agents and their launch logs

- Each fake records every launch's argv in a per-session file named `<id>.launches`.
- **The id is the conversation id, not the gx session id.** Read it from
  `<root>/data/gx/sessions/<session id>/meta.json`, field `conversation_id`. The helper is
  `(*running).conversationID` in `testutil/gxfixture/modelswitch_test.go`, which is also the worked example.
- Readers:
  - Claude TUI fake: `agentfake.ReadTUILaunches(home, conversationID)` in `testutil/agentfake/tui_control.go`
    (log path from `TUILaunchLogPath`).
  - Codex fake: `codex.ReadCodexLaunches(codexHome, conversationID)` in `testutil/agentfake/codex/codex.go`
    (`codexHome` is `<home>/.codex`).
  - Any log by path: `agentfake.ReadLaunches(path)` in `testutil/agentfake/models.go`.
- Poll for the count you expect (with a timeout); never sleep. See `waitIdle` in `modelswitch_test.go`.
- `Scenario.ModelFakes` makes the fixture print `Output.ModelFakes` (config file, query log, both launch dirs).

## 5. Wire types

- Server wire types are Go structs in `server/wire/*.go` (ops types in `server/wire/ops`), tagged `json:"..."`.
- To find a field: `rg -n 'json:"field_name"' server/wire`. Then `rg` the Go type name in `webui/src`.
- The web UI's copy is generated: `make web-types` runs tygo with `tygo.yaml` into
  `webui/src/generated/server.ts` and `ops.ts`. A file must be in `include_files` of `tygo.yaml` to appear.
  Do not edit the generated files by hand.

## 6. Index of fixture actions and scenario shapes

Fake-agent actions (`testutil/agentfake/claude.go`, constants `Action*`): `ActionFinish`, `ActionBlock`,
`ActionRateLimit`, `ActionStall`, `ActionBackground`, `ActionShell`, `ActionFast`, `ActionDialog`, `ActionBusy`,
`ActionAPIError`, `ActionModel`, `ActionUsage`, `ActionCommandOutput`, `ActionToolUse`, `ActionAskQuestion`,
`ActionPermission` and more. Per-ticket worker behaviour (finish/ask/fail) is set with `servertest.TicketOpts`
in the scenario; the worker file is `.agentfake-worker.json`.

| Shape | Defined in |
| --- | --- |
| Plain scenarios (`empty`, `web-setup`, `web-login`, `web-logins`, `fork-hooks`) | `catalog/scenarios.go` |
| Recovery / hang / classifier outage epics (`RootToken` users) | `spec/recovery.go` |
| Stall and fake-TUI quirks (`StallLeavesI`, `LateRegistry`, `LongVerifyNote`) | `spec/stall.go` |
| Slash-command output (`CommandStep.Output`) | `spec/commands.go` |
| Chat progress interval | `spec/progress.go` |
| TUI redraw delay and other agent knobs | `spec/agents.go` |
| Model switching (`ModelFakes`) | `spec/modelswitch.go`, `modelswitch_test.go` |
| Host files, cache gate, launch state, images | `catalog/hostfiles.go`, `cachegate.go`, `launchstate.go`, `imagesscenarios.go` |
| Context window / usage lines | `spec/contextwindow.go` |
| `dev-build`: Dev build with a fake `make` and `go` steered through `dev_build_dir` files, plus the restart controls; shapes `ready`, `mismatch`, `no-checkout` (control table in `webui/e2e/CATALOG.md`) | `spec/devbuild.go`, `devbuildseed`, `devbuild.go` |
| `worktree-diff`: chat, clone, Queue, Design and Fix targets; capped (501 untracked), oversize, clean and paused-ticket worktrees (`GitSetup` + `PostStart`) | `spec/wtd/worktreediff.go`, `spec/wtd/edges.go` |
| `one-offs-page`: One-offs in every status, old ones for the first age-out sweep, an old Schedule's runs; shapes `full` (default), `empty` | `spec/oneoffspage.go` |
| `judge`: the Follow-ups page (2 asking, 1 failed, 2 judging, 3 waiting, 5 results), judge One-offs held or queued, a Ready epic of 6 follow-ups; shapes `board` (default), `empty`, `queued` (Ready epic queued behind two running judges, `execution-queue.max-agents=2`); projects `gx` and `dotfiles`; shape `run` plays real judges from their follow-up's `judge:` directive (`judgeplay.TextScripts`), projects `demo`, `side` (repos) and `notes` (`PlainFolders`, no git), `judge_hook` output and `judge-records` dir; shape `batch` plays the `run` shape's judges over projects `demo` and `side` (each its own repo, no `notes`; `demo` has a Backlog, `side` none), and `demo` holds ten finished judged tickets per harness (`history` epic, ratios claude 2 and codex 3, printed as `judge_ratios`) and an unbuilt ticket for the "seen again" note; shape `source` (project `demo`, epics `checkout` and `legacy` unmerged, `shipped` merged, nothing queued) has `Output.Filers` (`epic`, `retro`, `chat`, `merged`: session id and cwd), the `reporter-follow-up` hook file in `Output.ForkHookDir` (`project:epic` lines) and cancels an epic by `status: cancelled` in its ticket.md; shape `upgrade` (project `demo`) is an old store: four follow-ups (1002 claimed), a version 2 Triage record, two stopped Triage sessions (`filers` `triage-old`, `triage-older`, set through `SessionSpec.Flow`), Triage ledger rows (`Scenario.Ledger`), the open epic `triage-ready`, the `follow-up-judge-fields` step pending (`PendingMigrations`) and held judges (`Scenario.Files` writes the hook and the record; remove `hold_file` to release); Codex judges need `--fakecodex`, `home/.codex/auth.json` and `default-harness` in demo's project.json | `spec/judgeseed/`, `seedjudges.go`, `catalog/judgescenario.go`, `spec/judgeseed/run.go`, `spec/judgeseed/batch.go`, `spec/judgeseed/source.go`, `spec/judgeseed/upgrade.go` |
| `stats-page`: data on every Stats page card (`StoreSeed` writes friction and rest records), projects `demo` and `docs-site`, 4 days ago quiet, restartable (`limit-burn` shape of the same name) | `spec/statspage/`, `limitseed/statspage.go` |
| `retro-links`: every Retro state on Designs, archived and name-reusing epics, Retros blocking Cleanup Archive, broken Retro links the pending repair step removes (`PendingMigrations`) | `spec/retrolinks.go` |
| `ticket-writers`: a Design at Create tickets with three running writer subagents and seeded drafts, handed in by real `draft submit` runs (`PostStart` with `Gx`); shapes `writing` (default), `planning`, `question`, `failed`, `waiting`, `codex`, `published`, `main` (no writer subagent: the main session writes 3 tickets); output `subagents` (session id, calls `writer1`..`writer3`) | `catalog/ticketwriters.go`, `bgtx/ticketwriters.go` |
| `long-question`: a long and a short open agent question (`Questions` knob) | `catalog/questionscenarios.go` |
| `one-off-question`: a One-off (`one-offs` epic) with an open agent question, for Cancel | `catalog/questionscenarios.go` |
| `permission`: an open agent question while the live agent is blocked at a Bash prompt (`agentfake.BehaviourAskPermission`, `ask-permission`: asks like `ask-options`, then blocks once the ticket is paused) | `catalog/questionscenarios.go` |

## 7. Check the component before you write a locator

Do not assume a test id exists. Open the component first. Example: `ProgressRing`
(`webui/src/ui/progress-ring/ProgressRing.tsx`) exposes `data-arc`, not a test id, so a flow locates it
with `[data-arc]`.

## 8. Timing knobs

Pick the knob by the code path under test. Most server hooks are read in
`cmd/serverctl/server.go:runServer`. A value is a Go duration (`3s`) unless the row says otherwise. Set
it in `Scenario.Env`, or with the field or flag named in the row. Defaults live in the code.

**A Go server test (`servertest`) does not run `runServer`**, so the server hooks below do nothing
there. Set the `server.Config` field instead (`server/servertest/start.go` shows the ones it already
shortens). Fake-agent knobs go through `servertest.WithEnv`. The `ralphloop` knobs read the test
process env (`t.Setenv`).

### Launch prompts: two paths, two knobs

The two launch settings reach different code. Neither one shortens the other path.

| Knob | Field or flag | Governs | Does **not** govern | Used by |
| --- | --- | --- | --- | --- |
| `GX_LAUNCH_UNKNOWN_GRACE` | none | The **runner's** launch (`Pty.PromptLaunch`, used by Queue iterations) through `ptyOverride`: the retype window is the value, the transcript proof waits three times the value for the user record. | Server-launched sessions (chat, Design, other first prompts). | `launch-rejected`, `hung-pane-twice`, `late-registry` |
| `GX_LAUNCH_RETYPE_EVERY` | none | The runner's wait between retypes. Read **only when `GX_LAUNCH_UNKNOWN_GRACE` is set**. Keep it below that window. | Server-launched sessions. | `launch-rejected` |
| `GX_LAUNCH_TIMINGS` | none | The **server's** first prompt (`server.Config.LaunchTimings`, `server/sessions/prompt/firstprompt.go`): both the retype window and the transcript proof's grace are the value. | The runner's launch (Queue iterations). The retype interval keeps its default. | `deliver-launch-rejected`, `rejected-first-prompt` (`spec.RejectedFirstPrompt`) |
| `GX_SERVERTEST_LAUNCH_GRACE` | `servertest.WithLaunchGrace` | Go server tests only: the runner's launch grace, window and retype interval. | The fixture, and the server's first prompt. | `server/servertest/ptyrunner.go` |

### Server and run loop

| Knob | Field or flag | Governs | Does **not** govern | Used by |
| --- | --- | --- | --- | --- |
| `GX_PROMPT_GRACE` | `Scenario.PromptGrace` | The server's wait for a typed key or prompt to take effect (first prompt, send, keys; `server/sessions/prompt`). | The runner's prompt grace (`PtyOverride.PromptGrace` has no env hook), so Queue launches. | `agents-blocked`, `draft-history` |
| `GX_AUTO_ADVANCE_DELAY` | flag `--auto-advance-delay`; e2e option `autoAdvanceDelay` | The countdown before a run-end Continue and before auto-queue. | Queue ticket claiming. | `design` flows in `webui/e2e/design.e2e.ts` |
| `GX_STALL_THRESHOLD` | `Scenario.StallThreshold`; flag `--stall-threshold` | How long a Working session's transcript stays untouched before the server shows it as stalled. | The run loop's stall nudge (config `execution-queue.stalled-nudge-delay`). | `agents-failures` |
| `GX_COMMAND_LIST_AGE` | flag `--command-list-age` | How long the server serves a cached command list. | How slow the command probe is (`Scenario.Commands.Delay`). | `agents-commands-slow` in `designflows/commandsscenarios_test.go` |
| `GX_GUARD_POLL` | none | The guard tick of a running iteration (`ralphloop/lifecycle.go`) and the wait between probes of an unreachable holder (`server/sched/run.go`). | The other `supervise.SmartZonePollMs` waits in `ralphloop/supervise`. | `slow-holder`, `holder-unreachable` |
| `GX_BUDGET_POLL_INTERVAL` | set by `Scenario.Spend` | The budget poll. | The usage and token polls. | `spend` |
| `GX_SPEND_NOW` (`YYYY-MM-DD`, not a duration; `gxfixture` build only) | flag `--now` (`spend` only) | The day of the seeded spend ledger and of the usage summary's spend windows. | The budget (its status and live usage lines stay on the real day). | `spend --shape short` |
| `GX_BUDGET_KILL_GRACE` | none | The wait between a hard limit's ctrl+c and closing the pane. | How soon the limit is seen (`GX_BUDGET_POLL_INTERVAL`). | `chat-server` |
| `GX_TOKEN_POLL_INTERVAL` | `Scenario.TokenPoll` | The token ledger poll. | The usage sample scan. | `limit-burn --shape live` |
| `GX_USAGE_POLL_INTERVAL` | every scenario; `Scenario.LimitBurn` and `RateLimitFromUsage` override it | The usage sample scan. | The token and budget polls. | `rate-limited` |
| `GX_RATE_LIMIT_BUFFER` | set by `Scenario.RateLimitFromUsage` | The wait past a rate limit's reset. | How soon the reset is seen (`GX_USAGE_POLL_INTERVAL`). | `rate-limited` |
| `GX_LIMITS_READ_INTERVAL` | `server.Config.LimitsReadInterval`; `servertest.WithLimitsReads`; flag `--limits-read-interval` | The slow interval of the limits reading timer. The fast interval is half of it. A negative value turns the timer off: `isolatedEnv` (`testutil/gxfixture/env.go`) sets `-1s` (a bare `-1` does not parse) and `servertest.Start` sets the field negative. A scenario that wants readings sets the interval again in `f.env`, where the later entry wins. | The usage sample scan (`GX_USAGE_POLL_INTERVAL`). | every scenario (off); `limits-timed` (30m, off in `no-number`) |
| `GX_LIMITS_READ_TIMEOUT` | `server.Config.LimitsReadTimeout`; `servertest.WithLimitsReads` | How long one limits reading may run. | The usage sample scan (`GX_USAGE_POLL_INTERVAL`). | `limits-timed` (2s) |
| `GX_DISK_WATCH_INTERVAL` | every scenario (`setupDisk`) | The disk watcher's read of free space. | The health read. | `disk-low` |
| `GX_HEALTH_INTERVAL` | every scenario (`setupHealth`) | The CPU and memory read. | The disk watcher. | `health` |
| `GX_CHAT_FLUSH_INTERVAL` | `Scenario.ChatFlush` (with a chat capture) | The notification batch tick. | The Progress interval. | `chat-batch` |
| `GX_CHAT_PROGRESS_INTERVAL` | none | The interval of Progress messages. | The batch tick. | `running-ticket-tick` |
| `GX_FAST_PACING` (`1`, not a duration; `gxfixture` build only) | `Scenario.FastPacing` | Caps `ralphloop` pacing sleeps and shortens the index and claim poll (`cmd/serverctl/fixture_hooks_fixture.go`). | Prompt, launch and poll knobs in the other rows. | `answer-queued` |
| `GX_BACKGROUND_TASK_HOLD_CAP` | none | How long a live background task holds an iteration before it pauses. | The guard tick. | `live-task-gate` |
| `GX_CLASSIFIER_RESEND_DELAY` | none | Every wait before a "continue" re-send in a classifier outage. | The number of re-sends. | `classifier-outage` |

### Fake agents

`TUI` knobs act on the Claude TUI fake. `PROGRAM` knobs act on the program fake
(`testutil/agentfake/program.go`).

| Knob | Field or flag | Governs | Does **not** govern | Used by |
| --- | --- | --- | --- | --- |
| `GX_AGENTFAKE_TUI_REDRAW_DELAY` | none | The redraw after a typed key or clear. | How long the server waits for it. | `agents-failures` |
| `GX_AGENTFAKE_TUI_REGISTRY_DELAY` | none | How long the skill registry stays empty after start. Pair it with a longer launch window. | The Codex fake. | `late-registry` |
| `GX_AGENTFAKE_TUI_COMPACT_DURATION` | none | When a running `/compact` ends by itself. | Other slash commands. | `server/sessions/prompt/promptflows/deliver_table_test.go` |
| `GX_AGENTFAKE_PROGRAM_START_DELAY` | none | The wait before the program enters raw mode. | The Claude TUI fake. | `server/sessions/askflows/sessionscreen_test.go` |
| `GX_AGENTFAKE_PROGRAM_READY_DELAY` | none | How long the input box takes to appear. | The Claude TUI fake. | `testutil/agentfake/programinput_test.go` |
| `GX_AGENTFAKE_PROGRAM_FIFO_DELAY` | none | The wait between making the control FIFO and opening it. | The Claude TUI fake. | `testutil/agentfake/harness_test.go` |
| `GX_FAKE_CODEX_QUESTION_REDRAW_MS` (milliseconds) | none | The Codex question overlay's redraw after each answer. | The Claude fake. | `server/sessions/prompt/answerflows/codexquestion_test.go` |

## 9. Seeding a paused ticket

The `paused` scenario in `testutil/gxfixture/catalog/scenarios.go` is the example to copy: one paused
ticket per recovery path (not every `schema.PauseReason`).

### The pause and its round

- `servertest.TicketOpts{PauseReason: "..."}` (`server/servertest/store.go`) writes `status: paused`
  with that `pause_reason`. `Status` is ignored.
- `testutil/gxfixture/seed.go` then opens the pause round with `seedPauseRound`: a question round when
  `schema.PauseReason.AsksQuestion()` is true, else a repair round. A Go server test that only calls
  `servertest.WriteTicketFile` gets no round.
- `Scenario.Questions` (key `project:epic/ID`) replaces that bare round with a real question and
  earlier answered rounds, through `testutil/gxfixture/questionseed`. Every question and every
  earlier round needs a `Handoff`; without it the fixture dies at start with
  `pause.question by agent needs a handoff`.
- `Scenario.Recommend` (same key) stores a recommendation on the bare round. It is ignored for a
  ticket that is also in `Questions`.

### What the server shows

- The status follows the reason's class (`PauseReason.Class()`, `tickets/schema/pause.go`): the wire
  status is the string of `schema.StatusLegacyAnswer` for the answer class and of
  `schema.StatusLegacyRepair` for the repair class, not `paused` (`tickets/schema/ticket.go` has the
  values).
- The round follows `AsksQuestion()`, which is not the same test. `manual`, `dirty-trunk` and
  `pr-dirty-trunk` are answer class but have a repair round and no question.

### Without a tracked run

Seeding alone starts no agent, so there is no run entry and no iteration worktree. If the page needs
a worktree, make it by hand in `Scenario.PostStart` (return `nil` output if you print nothing). Worked
example: `edgePostStart` in `testutil/gxfixture/spec/wtd/edges.go`.

- Name the branch with `worktree.IterationBranch(epic, id)` and the directory with
  `worktree.IterationWorktreePath(wtDir, epic, id)` (`ralphloop/worktree`). The example takes `wtDir`
  from the parent of a claimed session's directory.
- Base the branch on the epic branch, or on a blocker's iteration branch for a stacked ticket.

### With a tracked run

Do not set `PauseReason`: the agent pauses the ticket itself.

- Put the epic in `Scenario.Queue` and give the ticket a worker behaviour that asks and keeps its
  agent up: `Scenario.Behaviour[addr] = agentfake.BehaviourWriteAsk`. Example: the `wtdAsk` epic in
  `testutil/gxfixture/spec/wtd/worktreediff.go`.
- In `PostStart`, wait for the session whose `Queue` is true and `Ticket` is the address before you
  read it (`waitSession`). The example then waits for `agentfake.UncommittedFile` in its directory.
  The file is written before the question, so a test that reads the pause must still poll for it.
