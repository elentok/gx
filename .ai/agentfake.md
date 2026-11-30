# Fake Codex

Read this before debugging a server test that runs on the fake Codex. For launch logs, the `Action*`
list and env knobs of both fakes, see [fixture-knobs.md](fixture-knobs.md).

## Where it lives

- The fake: `testutil/agentfake/codex` (`codex.go`, `codexhooks.go`, `codexinput.go`,
  `codexquestion.go`). Binary: `testutil/agentfake/cmd/fakecodex`.
- Server rigs: `server/servertest/rigs/promptsession.go`.

## Hook path

The fake reads the `-c hooks.<Event>=[...]` launch args and runs each command with `sh -c` and a
`CodexHookPayload` on stdin. `ReadCodexHookLog(codexHome, sessionID)` returns every run with its
output and exit code.

A server session launches with gx's real hooks (`harness.CodexArgs`), so a permission request
(`agentfake.ActionPermission`) takes the hook path:

1. The fake reports Blocked, then runs the `PermissionRequest` hooks and stays blocked while they run.
2. A deny (exit 2, or a deny decision in the hook's stdout) prints `denied: <reason>` and ends the
   turn. Anything else resumes the turn.
3. **No dialog is drawn**, so a test that waits for one, or answers with a key, times out.

The hook command is `harness.CodexPermissionCommand`, a bare `gx` looked up on the session's `PATH`.
The rigs add no stand-in, so what it does depends on the machine: no `gx` resumes the turn at once,
an installed `gx` holds until the session dir has a decision. Do not build a test on it. To test the
answer path, write the request with `holder.WritePermissionRequest` and send an `ActionReport` with
`State: "blocked", Kind: "permission"` (see `hookCodex` in
`server/sessions/prompt/answerflows/keys_permission_codex_test.go`).

To get the dialog Codex draws when no hook answers (keys from `agentrunner/codexui`), use one of:

- `codex.CodexNoPermissionHookEnv=1` at launch. `rigs.StartCodexPermissionSession(t, true)` sets it
  and starts a turn.
- `agentfake.ActionPermissionScreen`: the dialog for one request. `Control.Dialog` replaces its rows.

A launch with no `PermissionRequest` hook draws the dialog too.

`ActionToolCall` runs the `PreToolUse` hooks: exit 2 blocks the call and prints the hook's stderr,
anything else prints `ran: <command>`.

## Controls

Send them with `agentfake.SendProgramControl(conv, agentfake.Control{...})`. The Codex fake takes
only the actions in `(*codexFake).control` (`codex.go`) and fails on any other. `conv` is
`codex.CodexIDEnv` at launch, and must be unique per test.

## Helpers

- `rigs.StartCodexPromptSession(t, env...)` and its `With`, `WithGrace` and `As` variants: an Idle
  session. `PromptFixture.Conv` and `.CodexHome` address the fake.
- `rigs.StartCodexPermissionSession(t, withDialog)`: the same, for permission tests.
- `PromptFixture.BlockCodex(t, command)`: sends `ActionPermission` and waits for the text
  `Blocked by hook`.
- `servertest.FakeCodexDir(t)`: builds the binary once per package.

## A wait timed out

`servertest.WaitForSession`, `WaitSessionState` and `WaitForScreen` print the holder screen in the
failure. Read it first; do not add a sleep and a debug log.
