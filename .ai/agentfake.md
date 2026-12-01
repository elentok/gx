# Fake Codex

Read this before debugging a server test that runs on the fake Codex. For launch logs, the `Action*`
list and env knobs of both fakes, see [fixture-knobs.md](fixture-knobs.md).

## Where it lives

- The fake: `testutil/agentfake/codex` (`codex.go`, `codexhooks.go`, `codexinput.go`,
  `codexquestion.go`). Binary: `testutil/agentfake/cmd/fakecodex`.
- Server rigs: `server/servertest/rigs/promptsession.go`.

## Launch

- A prompt as the last argument is submitted once the fake is idle, after any startup dialog, like a
  typed one.
- To make a launch exit before any turn with a reason on screen (as real Codex does when a
  `required=true` MCP server fails), give its `--model` the `agentfake.ModelExitAtStart` behaviour in
  the `agentfake.CommandsFileEnv` model list.

## Hook path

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

## Controls

Send them with `agentfake.SendProgramControl(conv, agentfake.Control{...})`. The Codex fake takes
only the actions in `(*codexFake).control` (`codex.go`) and fails on any other. `conv` is
`codex.CodexIDEnv` at launch, and must be unique per test.

## Helpers

- `rigs.StartCodexPromptSession(t, env...)` and its `With`, `WithGrace` and `As` variants: an Idle
  session. `PromptFixture.Conv` and `.CodexHome` address the fake.
- `rigs.StartCodexPermissionSession(t)`: a session with a turn running, for permission tests.
- `PromptFixture.BlockCodex(t, command)`: sends `ActionPermission` and waits for the dialog's footer
  (`agentfake.CodexApprovalFooter`). An empty command draws a dialog gx cannot read.
- `servertest.FakeCodexDir(t)`: builds the binary once per package.

## A wait timed out

`servertest.WaitForSession`, `WaitSessionState` and `WaitForScreen` print the holder screen in the
failure. Read it first; do not add a sleep and a debug log.
