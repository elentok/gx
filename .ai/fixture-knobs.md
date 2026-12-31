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

### Worked example: add a scenario

Model: `projectNamesScenario` in `testutil/gxfixture/catalog/projectnames.go`. Read that file with
`Read`, not a `cat | head` chain.

- **Register it.** In an `init()` of a catalog file: `Scenarios["project-names"] = projectNamesScenario()`.
  The function returns a `scenario` (alias of `spec.Scenario`).
- **Epics.** `Epics: []spec.Epic{{Project, Name, Tickets: ...}}`, with
  `spec.Ticket{ID, Slug, Opts: servertest.TicketOpts{...}}`. A ticket's `Opts` set its state
  (for example `PauseReason: "iteration-error"`). An epic with no `Tickets` is a map or design epic.
- **Epic meta and design steps.** `EpicMeta` maps `project:epic` to frontmatter text
  (`"status: open\nkind: map\n"`). `DesignSteps` maps a map address to its step
  (`string(tickets.StepChart)`).
- **Sessions.** `Sessions: []spec.SessionSpec{{Project, Name, Prompt, ...}}` seeds chats. Useful
  fields: `Read`, `NoProject` (a chat with no project), `Workspace` (needs a `Steps` entry that
  creates it).
- **Drafts.** `Drafts: []spec.Draft{{Project: "gx", Images: 1}}`. An image keeps the draft, because
  the server deletes empty drafts at start. `ChatDrafts` seeds a chat draft:
  `spec.ChatDraft{Project: "blog", Folder: ops.ChatDraftFolderSource}`.
- **StoreSeed.** `StoreSeed func(storeDir, stateDir string) error` writes what no other field can,
  after the seed and before the store is committed.
- **Unread.** A finished session turn raises Unread, and `SessionSpec.Read: true` clears it. For epic
  cards, `markEpicsSeen` (used as `StoreSeed`) writes `epic-seen.json` as
  `{"seeded":true,"seen":{}}` into `stateDir`: the first scan is done and nothing is seen, so a card in
  Needs you or Merged is unread. Other ways to seed Unread through `StoreSeed`: `unverified`.
- **Row names.** Read them from the scenario's own catalog file. `projectnames.go` keeps the long
  ones in constants (`longDesign`, `longEpic`, `longProject`).
- A second small example: `ChatDraftScenario` in `testutil/gxfixture/spec/fork.go`.

A designflows fixture start takes about 2 minutes (retro runs: 33s, 83s, 119s, 74s). Any
`gx brief go-test` that starts one must pass `-timeout 300s`: 120s passed once at 1m59.7s.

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
- tygo makes a TypeScript union only when every constant in the const block starts with the full type
  name, and the block has 2 or more such constants. Otherwise the type is `string`, which fails the
  guards unless the type is in `stringTypes` (`server/wire/tygo_test.go`).
- Two const groups that share a name prefix can also merge into one declared type, which fails the
  guards too.

## 6. Index of fixture actions and scenario shapes

Fake-agent actions (`testutil/agentfake/claude.go`, constants `Action*`): `ActionFinish`, `ActionBlock`,
`ActionRateLimit`, `ActionStall`, `ActionBackground`, `ActionShell`, `ActionFast`, `ActionDialog`, `ActionBusy`,
`ActionAPIError`, `ActionModel`, `ActionUsage`, `ActionCommandOutput`, `ActionToolUse`, `ActionAskQuestion`,
`ActionPermission` and more. Per-ticket worker behaviour (finish/ask/fail) is set with `servertest.TicketOpts`
in the scenario; the worker file is `.agentfake-worker.json`.

Each entry says what a shape seeds and where it is defined.

- Plain scenarios (`empty`, `web-setup`, `web-login`, `web-logins`, `fork-hooks`)
  - Defined in: `catalog/scenarios.go`
- Recovery / hang / classifier outage epics (`RootToken` users)
  - Defined in: `spec/recovery.go`
- Stall and fake-TUI quirks (`StallLeavesI`, `LateRegistry`, `LongVerifyNote`)
  - Defined in: `spec/stall.go`
- Slash-command output (`CommandStep.Output`)
  - Defined in: `spec/commands.go`
- Chat progress interval
  - Defined in: `spec/progress.go`
- TUI redraw delay and other agent knobs
  - Defined in: `spec/agents.go`
- Model switching (`ModelFakes`)
  - Defined in: `spec/modelswitch.go`, `modelswitch_test.go`
- Host files, cache gate, launch state, images
  - Defined in: `catalog/hostfiles.go`, `cachegate.go`, `launchstate.go`, `imagesscenarios.go`
- Context window / usage lines
  - Defined in: `spec/contextwindow.go`
- Seed-time `now`: `spec.Scenario.AtSeed` and the output's `seeded_at`
  - `run` reads the clock once and passes that `now` to every seed step
  - `AtSeed func(now) Scenario` builds the scenario from it, after `installBinaries` and before
    the env is applied; nil leaves the scenario as is
  - `seeded_at` (RFC 3339) is in every scenario's output and equals that `now`
  - Defined in: `spec/spec.go`, `main.go`, `output/output.go`
- `marketing`
  - Seeds: the README screenshot scenario: Designs, an Initiative with Milestones, running and queued
    tickets, a weekly gateway spend and archived Throughput history, all built from the seed-time `now`
    (no fixed dates; `TestNoFixedDate` enforces it)
  - Defined in: `spec/marketing/` (`marketing.go`, `designs.go`, `initiative.go`, `spend.go`, `history.go`),
    registered in `catalog/marketing.go` (`AtSeed: marketing.Scenario`)
- `Scenario.GatewaySpend func(now) spendlimitseed.Stored`
  - Seeds: a gateway spend period before the server starts, from the seed-time `now`; nil seeds nothing
  - Defined in: `spec/spec.go`, `spendlimitseed/stored.go` (`SeedGateway`); used by `spec/marketing/spend.go`
- `Scenario.DesignTextByMap` (scripted design text)
  - Seeds: the text of an `agentfake.DesignTurnScripted` turn, by map address (`design-scripted-text`
    shows one question card)
  - Defined in: `spec/spec.go`, `catalog/designscripted.go`
- `ArchivedEpic.Full` (archived-ticket option)
  - Writes each archived ticket with all its `Opts` front matter, not only id, status, unique and
    `original_address`; used by the archived Throughput history
  - Defined in: `spec/spec.go`, `coreseed/epics.go`, `spec/marketing/history.go`
- `dev-build`
  - Seeds: Dev build with a fake `make` and `go` steered through `dev_build_dir` files, plus the restart
    controls
  - Shapes: `ready`, `mismatch`, `no-checkout` (control table in `webui/e2e/CATALOG.md`)
  - Defined in: `spec/devbuild.go`, `devbuildseed`, `devbuild.go`
- `worktree-diff`
  - Seeds: chat, clone, Queue, Design and Fix targets; capped (501 untracked), oversize, clean and
    paused-ticket worktrees (`GitSetup` + `PostStart`)
  - Defined in: `spec/wtd/worktreediff.go`, `spec/wtd/edges.go`
- `one-offs-page`
  - Seeds: One-offs in every status, old ones for the first age-out sweep, an old Schedule's runs
  - Shapes: `full` (default), `empty`
  - Defined in: `spec/oneoffspage/`
- `env-vars`
  - Seeds: global and `web-app` `agents.env` lists, `web-app` epics (build and clash per harness,
    spare), an `other-app` epic, a Codex login; nothing queued
  - Fake agents append each launch (harness, cwd, argv, env) to `env_vars.launch_log`; output also
    has `claude_bin`, `codex_bin`, `path_without_agents`, `gocache_dir`
  - Queueing `web-app:clash-claude` or `web-app:clash-codex` (one at a time) makes a ticket whose work
    conflicts with its epic, so a merge-conflict agent runs and logs a launch (`agentfake/conflict.go`)
  - `ServerControl`: output has `migrate_dir` with a `server pid|kill|start` script; `start` sources
    `<migrate_dir>/override` (shell `export` lines) after the fixture env
  - A fake `claude` started with `--input-format` and a session flag logs a launch and runs headless
  - Defined in: `spec/envvars.go`, `catalog/envvars.go`, `envvarsseed/`, `agentfake/envlog.go`
- `judge`
  - Seeds: the Follow-ups page (2 asking, 1 failed, 2 judging, 5 waiting with urgent marks, 5 results),
    judge One-offs held or queued, a Ready epic of 6 follow-ups
  - Shapes: `board` (default), `empty`, `queued`, `run`, `batch`, `source`, `upgrade`, below
  - Projects: `gx` and `dotfiles`
  - Codex judges need the setup in `skills/gx-ui-check/FIXTURE.md` ("Judge manual setups")
  - Any shape takes a repeatable `--judge-usage <value>`, and `judge-usage <scenario|pid> <value>...`
    rewrites a running fixture's readings (`skills/gx-ui-check/FIXTURE.md`, "Judge usage readings")
  - Defined in: `usageseed/`, `spec/judgeseed/`, `seedjudges.go`, `catalog/judgescenario.go`,
    `spec/judgeseed/run.go`, `spec/judgeseed/batch.go`, `spec/judgeseed/source.go`,
    `spec/judgeseed/upgrade.go`
- `judge` shape `board`
  - The default shape
  - Urgent follow-ups in `gx`: `1053` to `1055` and, in Waiting, `1057`, `1059`, `1060` (`1056` and
    `1058` stay normal; Results have no mark)
- `judge` shape `empty`
- `judge` shape `queued`
  - Ready epic queued behind two running judges, `execution-queue.max-agents=2`
- `judge` shape `run`
  - Plays real judges from their follow-up's `judge:` directive (`judgeplay.TextScripts`)
  - Projects `demo`, `side` (repos) and `notes` (`PlainFolders`, no git)
  - `judge_hook` output and `judge-records` dir
  - A done Judge `demo:one-offs/01` and the unqueued `demo:limited/01`, whose worker hits the rate limit
    (manual setups in `skills/gx-ui-check/FIXTURE.md`)
- `judge` shape `batch`
  - Plays the `run` shape's judges over projects `demo` and `side` (each its own repo, no `notes`; `demo`
    has a Backlog, `side` none)
  - `demo` holds ten finished judged tickets per harness (`history` epic, ratios claude 2 and codex 3,
    printed as `judge_ratios`) and an unbuilt ticket for the "seen again" note
- `judge` shape `source`
  - Project `demo`, epics `checkout` and `legacy` unmerged, `shipped` merged, nothing queued
  - Has `Output.Filers` (`epic`, `retro`, `chat`, `merged`: session id and cwd)
  - Has the `reporter-follow-up` hook file in `Output.ForkHookDir` (`project:epic` lines)
  - Cancels an epic by `status: cancelled` in its ticket.md
- `judge` shape `upgrade`
  - Project `demo`, an old store: four follow-ups (1002 claimed), a version 2 Triage record
  - Two stopped Triage sessions (`filers` `triage-old`, `triage-older`, set through `SessionSpec.Flow`)
  - Triage ledger rows (`Scenario.Ledger`) and the open epic `triage-ready`
  - The `follow-up-judge-fields`, `judge-skip-pace-field` and `follow-up-urgent-mark` steps pending
    (`PendingMigrations`); the oldest follow-up `1001` is already urgent
  - Held judges (`Scenario.Files` writes the hook and the record; remove `hold_file` to release)
- `cleanup-list`
  - `--shape empty` keeps the projects and leaves no quiet work; project `idle` has none in either shape
  - Holds first scans: write `<root>/cleanup-scan-hold` before the first cleanup read. Empty holds every
    project, else one project name per line. Remove the file to release
  - Holds the clean job: `<root>/cleanup-job-hold` is seeded with `demo:branch:local-only`, so a clean with that
    row ticked stops before it. One row id per line, empty holds before every row. Remove the file to release
  - A seeded ref lock keeps branch `merged-02`, so every clean of it leaves one refused row
  - Fails the scan of `second`: add a bad line (`[broken`) to `<root>/second-repo/.git/config`, then open
    the page, which rescans
  - The `scanning` and `failed` mock pages do those two steps for `second` when opened, so the mock check
    reaches both notices
  - `demo` has a broken worktree record, `gone-wt`
  - Names a page after the `one-project` mock state's address, so the mock check opens `?project=demo`
  - Defined in: `spec/standalone/cleanup.go`, `server/cleanup/hold_fixture.go`
- `stats-page`
  - Seeds: data on every Stats page card (`StoreSeed` writes friction and rest records), projects `demo`
    and `docs-site`, 4 days ago quiet, restartable (`limit-burn` shape of the same name)
  - Defined in: `spec/statspage/`, `limitseed/statspage.go`
- `retro-links`
  - Seeds: every Retro state on Designs, archived and name-reusing epics, Retros blocking Cleanup Archive,
    broken Retro links the pending repair step removes (`PendingMigrations`)
  - Defined in: `spec/retrolinks.go`
- `retro-links-two-slice`
  - Seeds: finished Design `demo:rl-two` with merged Slices `rl-two-impl` (done Retro) and
    `rl-two-part-2` (draft Retro); no Retro of its own
  - Defined in: `spec/retrolinks.go`
- `split-design`
  - Seeds: the Design `demo:big` at Create tickets, its spec (user stories 1 to 4 and their Verification
    entries) on `big-design`, and its design worktree. No draft and no Slice epic or branch
  - Shipped in `$GXF_REPO/../split-design/`: `big-plan.yaml` (30 tickets, Slices `big-impl-1` and
    `big-impl-2`), `small-plan.yaml` (3 tickets, no Slices) and `hand-in.sh` (run with `sh` in the
    worktree after `draft`: writes each unwritten body and hands in every one)
  - Worktree path: `"$GXF_GX" designs worktree demo:big --json`. Read it before a check creates any
    `big-*` branch
  - Defined in: `spec/splitdesign/`, `catalog/splitdesignscenarios.go`
- `ticket-writers`
  - Seeds: a Design at Create tickets with three running writer subagents and seeded drafts, handed in by
    real `draft submit` runs (`PostStart` with `Gx`)
  - Shapes: `writing` (default), `planning`, `question`, `failed`, `waiting`, `codex`, `published`, `main`
    (no writer subagent: the main session writes 3 tickets)
  - Output: `subagents` (session id, calls `writer1`..`writer3`)
  - Defined in: `catalog/ticketwriters.go`, `bgtx/ticketwriters.go`
- `claude-login`
  - Seeds: a fake Claude login over a running and a queued ticket on a Claude and on a Codex epic, a
    Claude, a Codex and an ended chat, and the design `demo:login-design`
  - Shapes: `ok` (default: logged in on a subscription that ends in 30 days), `logged-out` and `locked`
    (keychain; blocked before the queue starts, so no Claude ticket agent runs), `ending` (ends in 10
    days with a warning), `no-subscription` (an API key login, so the snapshot omits `claude_login`)
  - Control: `gxfixture claude <scenario|pid> <action> [value]` changes the login: `login ok|logged-out`,
    `keychain locked|unlocked`, `auth-method claude.ai|api-key|missing`, `api <claudefake API value>`,
    `login-ends <days>`, `advance <duration>` (moves the login clock), `turn <ticket|session>` (runs one
    turn of a ticket agent, or prompts a Claude chat or design session),
    `sign-in ok|hold-link|hold-code|bad-code|refused-code|fail|no-link` (how the next sign-in goes,
    default `ok`; an open one keeps its mode; `advance 60s` fails a `no-link` one and `advance 15m`
    expires an open one)
  - Restart: `go run ./testutil/gxfixture claude <pid> restart` (`<pid>` is `GXF_PID`) restarts the
    fixture's server as the web does, keeps the fake login, and returns once the new server answers;
    `gx server restart` with the printed env set (`GX_SERVER_ENV_FILE` names the server's full env) keeps
    the fixture server's env; without that env it acts on your own server
  - Output: `Output.ClaudeLogin` names `calls_file`, a JSONL log of every fake `claude` and `security` call
  - Defined in: `spec/claudelogin.go`, `fixturectl/claude.go`, `fixturectl/clauderestart.go`,
    `loginflows/signin_test.go`, `loginflows/claudelogin_test.go`, `loginflows/claudeloginshapes_test.go`
- `app-notices`
  - Seeds: one app notice at a time over project `demo` with one small epic
  - Shapes: `node-missing` (default: no `node` on the server's PATH), `skills-problem` (a recorded skill
    install problem, re-read from `state/gx/skills-install.json` on every snapshot), `failed-migration`
    (a second project `gx` whose migration fails), `new-version` (no notice until the caller writes a
    build name to `<app_notices_dir>/build`, which the snapshot then reports as `build`; empty or
    missing file: the real build; the server reads it through `GX_SNAPSHOT_BUILD_FILE`, `gxfixture`
    build only)
  - Defined in: `spec/appnotices.go`, `webflows/appnotices_test.go`,
    `cmd/serverctl/fixture_hooks_fixture.go`
- `long-question`
  - Seeds: a long and a short open agent question (`Questions` knob)
  - Defined in: `catalog/questionscenarios.go`
- `one-off-question`
  - Seeds: a One-off (`one-offs` epic) with an open agent question, for Cancel
  - Defined in: `catalog/questionscenarios.go`
- `permission`
  - Seeds: an open agent question while the live agent is blocked at a Bash prompt
    (`agentfake.BehaviourAskPermission`, `ask-permission`: asks like `ask-options`, then blocks once the
    ticket is paused)
  - Defined in: `catalog/questionscenarios.go`

Scenarios with their own outputs:

- `cache-gate`, `cache-gate-custom` (`catalog/cachegate.go`) output `gate_dir`:
  fake `go` and `ps` in `bin/` (first on PATH), `go-hold` holds a fake build, `go-clean.log`
- `pr-flow-draft-ci-running`, `pr-flow-fixing`, `pr-flow-ready` (`spec/prflow.go`, `fakegh/`)
  seed epic `ticket-search` with PR 412 in a `pr`-delivery project;
  `gh` is `testutil/ghfake` (first on PATH, `--fakegh` overrides), `origin` a bare repo.
  `pr-flow-ci-failing`, `pr-flow-merge-blocked`, `pr-flow-awaiting`, `pr-flow-merge-project`
  are in `spec/prflowblocked.go`.
  Output `gh_state` (edit to flip a check mid-run; call log beside it) and `origin`
  - Control: `gxfixture gh <scenario|pid> <action> [check]` changes the open PR and polls it before
    it returns: `fail <check>`, `pass <check>`, `merge` (no merge commit on `origin`), `close`, and
    `poll` (changes nothing; use it after a hand edit of `gh_state`).
  - Check counts move only when the head SHA or the rollup changes, or the rollup is failing. So
    passing one of two running checks leaves the shown counts: the rollup stays pending.
- `chat-capture` (`chat.go`, endpoint in `chatcapture/`) outputs `chat_capture`:
  JSONL, one line per Slack or Telegram post (`transport`, `at`, `text`, `parse_mode`).
  CLI Telegram (`gx notify`) still hits the real host, so only Slack reaches it

## 7. Check the component before you write a locator

Do not assume a test id exists. Open the component first. Example: `ProgressRing`
(`webui/src/ui/progress-ring/ProgressRing.tsx`) exposes `data-arc`, not a test id, so a flow locates it
with `[data-arc]`.

## 8. Timing knobs

Pick the knob by the code path under test. Most server hooks are read in
`cmd/serverctl/server.go:runServer`. A value is a Go duration (`3s`) unless the knob's entry says
otherwise. Set it in `Scenario.Env`, or with the field or flag named in the entry. Defaults live in the
code.

**A Go server test (`servertest`) does not run `runServer`**, so the server hooks below do nothing
there. Set the `server.Config` field instead (`server/servertest/start.go` shows the ones it already
shortens). Fake-agent knobs go through `servertest.WithEnv`. The `ralphloop` knobs read the test
process env (`t.Setenv`).

### Launch prompts: two paths, two knobs

The two launch settings reach different code. Neither one shortens the other path.

- `GX_LAUNCH_UNKNOWN_GRACE`
  - Field or flag: none
  - Governs: the **runner's** launch (`Pty.PromptLaunch`, used by Queue iterations) through
    `ptyOverride`: the retype window is the value, the transcript proof waits three times the value for
    the user record.
  - Does **not** govern: server-launched sessions (chat, Design, other first prompts).
  - Used by: `launch-rejected`, `hung-pane-twice`, `late-registry`
- `GX_LAUNCH_RETYPE_EVERY`
  - Field or flag: none
  - Governs: the runner's wait between retypes. Read **only when `GX_LAUNCH_UNKNOWN_GRACE` is set**. Keep
    it below that window.
  - Does **not** govern: server-launched sessions.
  - Used by: `launch-rejected`
- `GX_LAUNCH_TIMINGS`
  - Field or flag: none
  - Governs: the **server's** first prompt (`server.Config.LaunchTimings`,
    `server/sessions/prompt/firstprompt.go`): both the retype window and the transcript proof's grace are
    the value.
  - Does **not** govern: the runner's launch (Queue iterations). The retype interval keeps its default.
  - Used by: `deliver-launch-rejected`, `rejected-first-prompt` (`spec.RejectedFirstPrompt`)
- `GX_SERVERTEST_LAUNCH_GRACE`
  - Field or flag: `servertest.WithLaunchGrace`
  - Governs: Go server tests only: the runner's launch grace, window and retype interval.
  - Does **not** govern: the fixture, and the server's first prompt.
  - Used by: `server/servertest/ptyrunner.go`

### Server and run loop

- `GX_PROMPT_GRACE`
  - Field or flag: `Scenario.PromptGrace`
  - Governs: the server's wait for a typed key or prompt to take effect (first prompt, send, keys;
    `server/sessions/prompt`).
  - Does **not** govern: the runner's prompt grace (`PtyOverride.PromptGrace` has no env hook), so Queue
    launches.
  - Used by: `agents-blocked`, `draft-history`
- `GX_AUTO_ADVANCE_DELAY`
  - Field or flag: flag `--auto-advance-delay`; e2e option `autoAdvanceDelay`
  - Governs: the countdown before a run-end Continue and before auto-queue.
  - Does **not** govern: Queue ticket claiming.
  - Used by: `design` flows in `webui/e2e/design.e2e.ts`
- `GX_STALL_THRESHOLD`
  - Field or flag: `Scenario.StallThreshold`; flag `--stall-threshold`
  - Governs: how long a Working session's transcript stays untouched before the server shows it as
    stalled.
  - Does **not** govern: the run loop's stall nudge (config `execution-queue.stalled-nudge-delay`).
  - Used by: `agents-failures`
- `GX_COMMAND_LIST_AGE`
  - Field or flag: flag `--command-list-age`
  - Governs: how long the server serves a cached command list.
  - Does **not** govern: how slow the command probe is (`Scenario.Commands.Delay`).
  - Used by: `agents-commands-slow` in `designflows/commandsscenarios_test.go`
- `GX_GUARD_POLL`
  - Field or flag: none
  - Governs: the guard tick of a running iteration (`ralphloop/lifecycle.go`) and the wait between probes
    of an unreachable holder (`server/sched/run.go`).
  - Does **not** govern: the other `supervise.SmartZonePollMs` waits in `ralphloop/supervise`.
  - Used by: `slow-holder`, `holder-unreachable`
- `GX_BUDGET_POLL_INTERVAL`
  - Field or flag: set by `Scenario.Spend`
  - Governs: the budget poll.
  - Does **not** govern: the usage and token polls.
  - Used by: `spend`
- `GX_SPEND_NOW` (`YYYY-MM-DD`, not a duration; `gxfixture` build only)
  - Field or flag: flag `--now` (`spend` only)
  - Governs: the day of the seeded spend ledger and of the usage summary's spend windows.
  - Does **not** govern: the budget (its status and live usage lines stay on the real day).
  - Used by: `spend --shape short`
- `GX_BUDGET_KILL_GRACE`
  - Field or flag: none
  - Governs: the wait between a hard limit's ctrl+c and closing the pane.
  - Does **not** govern: how soon the limit is seen (`GX_BUDGET_POLL_INTERVAL`).
  - Used by: `chat-server`
- `GX_TOKEN_POLL_INTERVAL`
  - Field or flag: `Scenario.TokenPoll`
  - Governs: the token ledger poll.
  - Does **not** govern: the usage sample scan.
  - Used by: `limit-burn --shape live`
- `GX_USAGE_POLL_INTERVAL`
  - Field or flag: every scenario; `Scenario.LimitBurn` and `RateLimitFromUsage` override it
  - Governs: the usage sample scan.
  - Does **not** govern: the token and budget polls.
  - Used by: `rate-limited`
- `GX_RATE_LIMIT_BUFFER`
  - Field or flag: set by `Scenario.RateLimitFromUsage`
  - Governs: the wait past a rate limit's reset.
  - Does **not** govern: how soon the reset is seen (`GX_USAGE_POLL_INTERVAL`).
  - Used by: `rate-limited`
- `GX_LIMITS_READ_INTERVAL`
  - Field or flag: `server.Config.LimitsReadInterval`; `servertest.WithLimitsReads`; flag
    `--limits-read-interval`
  - Governs: the slow interval of the limits reading timer. The fast interval is half of it. A negative
    value turns the timer off: `isolatedEnv` (`testutil/gxfixture/env.go`) sets `-1s` (a bare `-1` does
    not parse) and `servertest.Start` sets the field negative. A scenario that wants readings sets the
    interval again in `f.env`, where the later entry wins.
  - Does **not** govern: the usage sample scan (`GX_USAGE_POLL_INTERVAL`).
  - Used by: every scenario (off); `limits-timed` (30m, off in `no-number`)
- `GX_LIMITS_READ_TIMEOUT`
  - Field or flag: `server.Config.LimitsReadTimeout`; `servertest.WithLimitsReads`
  - Governs: how long one limits reading may run.
  - Does **not** govern: the usage sample scan (`GX_USAGE_POLL_INTERVAL`).
  - Used by: `limits-timed` (2s)
- `GX_DISK_WATCH_INTERVAL`
  - Field or flag: every scenario (`setupDisk`)
  - Governs: the disk watcher's read of free space.
  - Does **not** govern: the health read.
  - Used by: `disk-low`
- `GX_HEALTH_INTERVAL`
  - Field or flag: every scenario (`setupHealth`)
  - Governs: the CPU and memory read.
  - Does **not** govern: the disk watcher.
  - Used by: `health`
- `GX_CHAT_FLUSH_INTERVAL`
  - Field or flag: `Scenario.ChatFlush` (with a chat capture)
  - Governs: the notification batch tick.
  - Does **not** govern: the Progress interval.
  - Used by: `chat-batch`
- `GX_CHAT_PROGRESS_INTERVAL`
  - Field or flag: none
  - Governs: the interval of Progress messages.
  - Does **not** govern: the batch tick.
  - Used by: `running-ticket-tick`
- `GX_FAST_PACING` (`1`, not a duration; `gxfixture` build only)
  - Field or flag: `Scenario.FastPacing`
  - Governs: caps `ralphloop` pacing sleeps and shortens the index and claim poll
    (`cmd/serverctl/fixture_hooks_fixture.go`).
  - Does **not** govern: prompt, launch and poll knobs in the other entries.
  - Used by: `answer-queued`
- `GX_BACKGROUND_TASK_HOLD_CAP`
  - Field or flag: none
  - Governs: how long a live background task holds an iteration before it pauses.
  - Does **not** govern: the guard tick.
  - Used by: `live-task-gate`
- `GX_CLASSIFIER_RESEND_DELAY`
  - Field or flag: none
  - Governs: every wait before a "continue" re-send in a classifier outage.
  - Does **not** govern: the number of re-sends.
  - Used by: `classifier-outage`
- `GX_CLAUDE_LOGIN_CLOCK_FILE` (a file holding a duration)
  - Field or flag: `Config.ClaudeLogin.ClockFile`
  - Governs: how far the Claude login clock runs ahead of real time, re-read every 100 ms, so writing
    an offset fires a due login check.
  - Does **not** govern: every other server clock.
  - Used by: `testutil/gxfixture/spec/claudelogin.go` (the `claude-login` scenario)
- `GX_CLAUDE_LOGIN_GOOS` (an OS name, not a duration)
  - Field or flag: `Config.ClaudeLogin.GOOS`; `servertest.WithClaudeLogin` sets `darwin`
  - Governs: which platform's login checks run: `darwin` adds the keychain check.
  - Does **not** govern: the login schedule.
  - Used by: `testutil/gxfixture/spec/claudelogin.go` (the `claude-login` scenario)

### Fake agents

`TUI` knobs act on the Claude TUI fake. `PROGRAM` knobs act on the program fake
(`testutil/agentfake/program.go`).

- `GX_AGENTFAKE_TUI_REDRAW_DELAY`
  - Field or flag: none
  - Governs: the redraw after a typed key or clear.
  - Does **not** govern: how long the server waits for it.
  - Used by: `agents-failures`
- `GX_AGENTFAKE_TUI_REGISTRY_DELAY`
  - Field or flag: none
  - Governs: how long the skill registry stays empty after start. Pair it with a longer launch window.
  - Does **not** govern: the Codex fake.
  - Used by: `late-registry`
- `GX_AGENTFAKE_TUI_COMPACT_DURATION`
  - Field or flag: none
  - Governs: when a running `/compact` ends by itself.
  - Does **not** govern: other slash commands.
  - Used by: `server/sessions/prompt/promptflows/deliver_table_test.go`
- `GX_AGENTFAKE_PROGRAM_START_DELAY`
  - Field or flag: none
  - Governs: the wait before the program enters raw mode.
  - Does **not** govern: the Claude TUI fake.
  - Used by: `server/sessions/askflows/sessionscreen_test.go`
- `GX_AGENTFAKE_PROGRAM_READY_DELAY`
  - Field or flag: none
  - Governs: how long the input box takes to appear.
  - Does **not** govern: the Claude TUI fake.
  - Used by: `testutil/agentfake/programinput_test.go`
- `GX_AGENTFAKE_PROGRAM_FIFO_DELAY`
  - Field or flag: none
  - Governs: the wait between making the control FIFO and opening it.
  - Does **not** govern: the Claude TUI fake.
  - Used by: `testutil/agentfake/harness_test.go`
- `GX_FAKE_CODEX_QUESTION_REDRAW_MS` (milliseconds)
  - Field or flag: none
  - Governs: the Codex question overlay's redraw after each answer.
  - Does **not** govern: the Claude fake.
  - Used by: `server/sessions/prompt/answerflows/codexquestion_test.go`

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
