# TestClaudeLogin_AgentFailFailsOnlyTheAgentsTurns is over 20 s (gx:load-test-hangs/10)

Read and measured at commit 6088dd98b, on 2026-12-29, 12 cores. The 1-minute
load was 6 to 23 during the runs, from other work on the machine and from the
runs themselves. There is no idle-machine measurement.

## Short answer

- **The time goes into gx's 3 s finish debounce, three times in this test.**
  After a turn looks finished, gx waits 3 s and looks again
  (`ConfirmFinished`, `FinishDebounceMs`).
- **The fixture already has a switch for this.** `FastPacing` caps those waits at
  100 ms. The `claude-login` scenario does not set it.
- **Fix: set `FastPacing: true` in `spec.ClaudeLoginScenario`.** One line,
  test-only. The test goes from 18.6 s to 8.1 s.
- **No production change.** The debounce is deliberate.

## Where the time goes

One run without the fix, traced (load about 10). The test took 18.6 s.

| Part | Time |
| --- | --- |
| fixture start (with the `go build` of the fake Codex) | 6.1 s |
| error turn ends, then debounce, then the hold starts | 3.0 s |
| hold starts, then the test advances the clock and the retry is due | 0.2 s |
| `continue` typed into the agent | 0.1 s |
| fake turn (`stallTurnLength`) | 1.5 s |
| fake ticket work | 0.3 s |
| turn end seen, then **debounce**, then `resumed` | 3.1 s |
| **debounce again**, on the same turn end | 3.0 s |
| cherry-pick | 0.1 s |
| ticket done, seen by the test's 1 s poll | 0.9 s |

So the 4.9 s from "retry due" to `resumed` is: prompt 0.1 s, fake turn 1.5 s,
ticket work 0.3 s, seeing the turn end 0.1 s, debounce 3.0 s.

The 3 s from `resumed` to `cherry-picked` is the second debounce.
`HoldClaudeLogin` returns `held = true` after it logs `resumed`
(`ralphloop/supervise/login_hold.go`). The wait loop then looks at the same idle
session again and confirms it a second time. The comment there says why: the
agent can die right after its turn ends.

The options in the ticket's first question:

- **(a) the advance loop and the hold's poll: no.** The retry was due 0.1 s after
  the first advance. The hold wakes on the due channel, not on its 30 s poll.
- **(b) the fake's turn timing: partly**, 1.5 s.
- **(c) the server's finish handling: yes**, the debounce, the biggest part.

## Fix options

| Option | Verdict |
| --- | --- |
| `FastPacing` in the `claude-login` scenario | **Recommended.** One line, removes about 9 s of fixed waits. |
| Smaller fake turn | Saves at most 1.5 s. The failing turn needs it, so the fake needs a branch. Not needed. |
| Small `GuardPoll` for the hold | Saves nothing: the hold does not wait on its poll here. |
| Split the last step into its own test | The new test needs the error turn and the hold first, so it keeps almost all the time. |
| Skip the second debounce in gx | Product change. Saves 3 s once per login recovery, after a retry delay of 1 to 4 minutes. Not worth it. |

## Fixed waits and load

A debounce is a fixed timer. It costs the same 3 s on a fast or a slow machine,
so removing it gives the test a margin that load cannot take back.

## Measurements

The package run is `loginflows` with `-count=3` (54 tests, up to 4 fixtures at
once). "Time" is the value `gx brief` prints under "slowest tests".

| Run | AgentFail | TurnUnderALogout | package | load after |
| --- | --- | --- | --- | --- |
| unchanged | 15.3 s | 15.8 s | 3m11s | 18 |
| `FastPacing` | 7.8 s | 6.9 s | 2m33s | 15 |
| `FastPacing` + prebuilt fake Codex, two package runs at once, run A | 6.0 s | 5.9 s | 1m57s | 23 |
| run B of the same pair | 5.9 s | 5.5 s | 1m58s | 18 |

All tests passed in every run.

The single-test runs: 18.6 s unchanged, 8.1 s with `FastPacing` (start 4.7 s in
that run). The part from "retry due" to `resumed` went from 4.9 s to 2.0 s.

## Start and earlier assertions

- **Start:** ticket 09's prebuilt fake Codex is the saving here. A shared fixture
  does not help: the test changes the fixture's state.
- **Earlier assertions:** about 3 s of them is the first debounce. The same
  one-line fix removes it.

The fix for 09 and this fix are independent. Either order works.

## Other tests that benefit

Every test that starts `claude-login` with a ticket agent whose turn ends:
`TurnUnderALogoutEndsOnALoginError` (15.8 s to 6.9 s) and
`TurnUnderAPIOKFinishesTheTicket`. The package got 20% faster in the run above.

## What the fix changes

- **Test-only.** `GX_FAST_PACING` is read only by a `gxfixture` build
  (`cmd/serverctl/fixture_hooks_fixture.go`). A release build ignores it.
- It applies to every use of the `claude-login` fixture, all shapes. That
  includes the Playwright flows in `webui/e2e/claude-login.e2e.ts` and a hand
  run of the fixture.
- Besides the debounce it also caps gx's other ralph-loop sleeps at 100 ms (for
  example the 15 s blocked-pane dwell) and makes the index and claim poll 100 ms.
- The debounce itself stays tested in `ralphloop/waittest`.

**Not checked: the Playwright flows were not run.** The implementer must run
`webui/e2e/claude-login.e2e.ts`.

## Recommendation

1. Add `FastPacing: true` to the `Scenario` in `ClaudeLoginScenario`
   (`testutil/gxfixture/spec/claudelogin.go`), with a short comment: the flows
   wait on turn ends.
2. Do ticket 09's prebuilt fake Codex.
3. Change no limit and no product code.

Test seam: the existing tests in `testutil/gxfixture/loginflows`. No new test.
The path is `Scenario.FastPacing`, then `GX_FAST_PACING=1`
(`testutil/gxfixture/startup.go`), then `fastSleep` and `fastPollInterval`
(`cmd/serverctl`). Run the package and the Playwright file.

## Claims

All read at commit 6088dd98b.

- Every confirmed turn end sleeps `FinishDebounceMs` (3 s):
  `ralphloop/supervise/waitforfinish.go` (`ConfirmFinished`).
- A turn end that closes a login hold is confirmed twice:
  `ralphloop/supervise/login_hold.go` (`HoldClaudeLogin` returns `true` after
  `resumed`); the trace shows two debounces for one turn.
- The split of the 4.9 s and of the 18.6 s: traced run (Probe commands).
- The fake holds a `continue` turn for 1.5 s:
  `testutil/agentfake/tuiclaude/tui_loginturns.go` (`continueLoginTurns`,
  `stallTurnLength`).
- `FastPacing` sets `GX_FAST_PACING=1`: `testutil/gxfixture/startup.go`.
- It caps sleeps and the poll at 100 ms, in a fixture build only:
  `cmd/serverctl/fixture_hooks_fixture.go`, `cmd/serverctl/fixture_hooks.go`.
- `claude-login` does not set it: `testutil/gxfixture/spec/claudelogin.go`.
- The hold waits on the due channel, which reads the clock file every 100 ms:
  `server/claudelogin/clock.go`, `login_hold.go` (`waitLoginRetry`).
- The measured times: the brief logs `20261229T153653`, `153830`, `153900`,
  `154220` and two starting `154501` (`~/.local/share/gx/brief/`).

## Probe commands

Set these first. `WT` is a checkout of 6088dd98b that may be changed. `R` is a
scratch directory.

```sh
WT=/path/to/checkout
R=/path/to/scratch
mkdir -p "$R"
```

### Trace (temporary, not committed)

`$WT/zztrace/zztrace.go` (write the real path of `$R` in `Path`):

```go
// Package zztrace is throwaway probe code: it appends timestamped lines to a file.
package zztrace

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Path is the trace file. It is fixed, so no process needs an env variable.
const Path = "$R/trace.log"

// T appends "unix_ms pid program message".
func T(format string, args ...any) {
	f, err := os.OpenFile(Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%d %d %s %s\n", time.Now().UnixMilli(), os.Getpid(), filepath.Base(os.Args[0]), fmt.Sprintf(format, args...))
}
```

Import it and call `zztrace.T` at these places:

- `ralphloop/supervise/waitforfinish.go`, `ConfirmFinished`: before the sleep and
  after the `Runner.Wait`.
- `ralphloop/supervise/login_hold.go`: in `runLoginHold` before
  `waitLoginRetry`, inside `save` (with the delay), after the `if !sent` block,
  after `continueHeld`; in `HoldClaudeLogin` after `endLoginHold`.
- `nativerunner/pty.go`, `PromptNudged`: at the start, after `awaitNotBusy`,
  before and after `pr.deliver`.
- `testutil/agentfake/tuiclaude/tui_loginturns.go`, `continueLoginTurns`: before
  and after the sleep.
- `testutil/agentfake/tuiclaude/tui_prompt.go`, `work`: at the start and end.
- `ralphloop/mergequeue.go`, `mergeOne`: at the `cherry-picked` log line.
- `testutil/gxfixture/loginflows/claudelogin_test.go`, the AgentFail test: after
  each step and on each advance.

Then:

```sh
gx brief -C "$WT" go-test ./testutil/gxfixture/loginflows -run AgentFailFails -v -count=1
```

Read `$R/trace.log`. Run it again with `FastPacing: true` added (below), after
emptying the file. Remove the trace before the package runs.

### Package runs

Unchanged:

```sh
gx brief -C "$WT" go-test ./testutil/gxfixture/loginflows -v -count=3 -timeout 500s
```

For the fix, add `FastPacing: true,` to the `sc := Scenario{...}` literal in
`$WT/testutil/gxfixture/spec/claudelogin.go`, then run the same command.

For the prebuilt fake Codex effect, also add `"--fakecodex", FakeCodexBin` to
`args` in `launchProc`
(`$WT/testutil/gxfixture/fixturetest/fixturetest.go`). Then start these two at
the same time, in two shells:

```sh
gx brief -C "$WT" go-test ./testutil/gxfixture/loginflows -v -count=3 -timeout 500s
gx brief -C "$WT" go-test ./testutil/gxfixture/loginflows -v -count=3 -timeout 590s
uptime
```
