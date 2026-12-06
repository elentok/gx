# Fake agents: Claude and Codex

Read this before debugging a server test that runs on the fake Claude or the fake Codex. For launch logs, the
`Action*` list and env knobs of both fakes, see [fixture-knobs.md](fixture-knobs.md).

## Where they live

- Fake Claude (interactive, on a PTY): `testutil/agentfake/tuiclaude` (`TUIClaude`). Its controls and launch
  readers are in `testutil/agentfake/tui_control.go`. Binary: `testutil/agentfake/cmd/fakeclaude`.
- Fake Codex: `testutil/agentfake/codex` (`codex.go`, `codexhooks.go`, `codexinput.go`, `codexquestion.go`).
  Binary: `testutil/agentfake/cmd/fakecodex`.
- Server rigs: `server/servertest/rigs`.

## Fake Claude

### In a server test

- `servertest.Start` or `servertest.StartWithStore` with no runner option already runs fake Claude. The harness
  builds the PTY runner with the test binary as both the holder and the Claude TUI fake (`buildPty` in
  `server/servertest/ptyrunner.go`).
- `servertest.WithRunner` or `servertest.WithRunnerFor` replaces that runner.
- The package's `TestMain` must call `servertest.RunSessionProcesses()`, or the harness panics.
- This covers agents the runner launches. A session made through `Client.Sessions.Create` also needs
  `servertest.WithTestHolder()` and a `claude` on the server's `PATH`. `rigs.StartLaunchSession`
  (`server/servertest/rigs/launchsession.go`) sets up both.

### Controls and launches

- Send a control with `agentfake.SendTUIControl(h.Env("HOME"), conv, agentfake.Control{...})`. It returns once
  the fake has handled it, except for `ActionExit`, which gets no answer.
- `conv` is the conversation id, not the gx session id: `servertest.ReadMeta(t, h, id)["conversation_id"]`.
- Read each launch's argv with `agentfake.ReadTUILaunches(h.Env("HOME"), conv)`.

### Turn hooks

- `h.OnTurn(func(turn *servertest.Turn) {...})` runs on every prompt the runner sends, before the prompt reaches
  the fake. The turn ends at once unless the hook calls `Stall`, `Block`, `Exit` or `Hold`.
- `servertest.RegisterTurn(h)` registers a hook that does nothing and returns readers for the starts, the prompt
  texts and the latest start's directory.
- With no hook, a launch prompt still gets a turn that ends at once.
- Both are in `server/servertest/turn.go` and need the PTY runner.

### Fake judge (Claude)

The TUI fake plays a `judge` launch with no model when `.agentfake-worker.json` has a `judge` key
(`judgeplay.Config`), committed in the project repo. Without the key, a judge launch stays a plain
prompt.

- `judge.scripts` maps a judge or follow-up address to a `judgeplay.Script`.
- The launch prompt starts the `gx_judge` server of `--mcp-config`, calls `gx_ready`, makes the
  `before` calls (`open_ticket`, `git_history`), reads every assignment part, then sends each of
  `results` to `submit_result` until one is accepted. No `results` ends the turn with no submit.
- `hold: true` records a `hold` line before the submits, then waits while the worker config's `hold`
  file exists, bounded by `hold_timeout`.
- `behaviour` stops after `tools/list`: `never-ready` ends the turn with no `gx_ready`, `exit` stays
  busy for a moment, then exits with code 1. Both fail the launch.
- A later prompt, such as a stall nudge, is a plain one.
- `record` (absolute path) gets one `judgeplay.Event` per line; the last line of a play is `end`.
  A script without a record fails the start. A failed start writes its error on the `end` line,
  with `is_error`. A later error goes only to the fake's stderr, so read the holder screen when a
  play stops short.
- The server under test is the test binary: `servertest.RunSessionProcesses` serves `judge-mcp`.
- Set `server.Config.ClaudeVersion`, or the server runs the `claude` on `PATH`. Example:
  `server/sched/judgetest/judgeplay_test.go`.

## Fake Codex

### Launch

- A prompt as the last argument is submitted once the fake is idle, after any startup dialog, like a
  typed one.
- To make a launch exit before any turn with a reason on screen (as real Codex does when a
  `required=true` MCP server fails), give its `--model` the `agentfake.ModelExitAtStart` behaviour in
  the `agentfake.CommandsFileEnv` model list.

### Hook path

The fake reads the `-c hooks.<Event>=[...]` launch args and runs each command with `sh -c` and a
`CodexHookPayload` on stdin. `ReadCodexHookLog(codexHome, sessionID)` returns every run with its
output and exit code.

A server session launches with gx's real hooks (`harness.CodexArgs`). These are `PreToolUse` guards
and a `SessionStart` shell command that saves the hook payload for gx.

The guard commands (`harness.CodexGuardBashCommand`, `harness.CodexGuardQuestionCommand`) call a
bare `gx`, looked up on the session's `PATH`. The `StartCodexPromptSession*` rigs put a stand-in
`gx` first on that `PATH`. It writes `gx test stand-in: <args>` to stderr and exits 2, so the
guarded tool call is blocked. A test that launches the fake without these rigs gets no stand-in.

`ActionToolCall` runs the `PreToolUse` hooks. Exit 2 blocks the call and prints the hook's stderr.
Anything else prints `ran: <command>`. In a rig session, a `Bash` or `request_user_input` call is
always blocked.

A gx launch has no `PermissionRequest` hook (`harness.CodexHookArgs`), so
`agentfake.ActionPermission` reports Blocked and draws Codex's approval dialog. The keys come from
`agentrunner/codexui`. `agentfake.ActionPermissionScreen` draws the same dialog, and its
`Control.Dialog` replaces the rows.

A test can still configure a `PermissionRequest` hook on the fake. `ActionPermission` then runs it
instead of drawing the dialog (`(*codexFake).permission` in `codexhooks.go`). A deny (exit 2, or a
deny decision in the hook's stdout) prints `denied: <reason>` and ends the turn. Anything else
resumes the turn.

### Controls

Send them with `agentfake.SendProgramControl(conv, agentfake.Control{...})`. The Codex fake takes
only the actions in `(*codexFake).control` (`codex.go`) and fails on any other. `conv` is
`codex.CodexIDEnv` at launch, and must be unique per test.

### Helpers

- `rigs.StartCodexPromptSession(t, env...)` and its `With`, `WithGrace` and `As` variants
  (`server/servertest/rigs/promptsession.go`): an Idle session. `PromptFixture.Conv` and `.CodexHome` address the
  fake.
- `rigs.StartCodexPermissionSession(t)`: a session with a turn running, for permission tests.
- `PromptFixture.BlockCodex(t, command)`: sends `ActionPermission` and waits for the dialog's footer
  (`agentfake.CodexApprovalFooter`). An empty command draws a dialog gx cannot read.
- `servertest.FakeCodexDir(t)`: builds the binary once per package.

## A wait timed out

`servertest.WaitForSession`, `WaitSessionState` and `WaitForScreen` print the holder screen in the
failure. Read it first; do not add a sleep and a debug log.
