# Why `TestPRFlow_ARefusedPushStaysInOpeningPR` took 21.6s

Ticket: gx:load-test-hangs/13. Read at commit `6088dd98b`.

## Answer

The slow runs are **already fixed**. They ran before commit `7309dbdc4`
("make the server see their writes quickly"), which set `FastPacing` on
`PRFlowAwaiting`, the base of this test's scenario. No new code is needed.

- Without `FastPacing` the server learned of a finished ticket from a file watch
  event, or from the 15s backstop poll. A lost or late event cost one 15s tick.
- The step that grows is the wait for Opening PR (`r.waitState` before
  `nextPoll`). It is not fixture start, the restart, the refused push or stop.
- The fix is in HEAD and in tags `v0.64.1` and later.

**Not seen directly:** a lost event in one of the real 21s runs. That step is an
inference from the dates, the timings and the probe below.

## Dates

| Time (local, 2026-12-28) | What |
| --- | --- |
| 03:32 and 03:35 | the two full checks with 21.58s and 21.87s (branch `ralph-loop/better-prs-impl-2-item-08a1`) |
| 04:16 | `7309dbdc4` adds `FastPacing` to `PRFlowAwaiting` |
| 11:16 | squash `8694edc69` brings it to `main` |

The trees of the slow runs (`3b287a79f5ee`, and `6b2f20b298cd` for the 11-16s
runs) have no `FastPacing`. The commit message of `7309dbdc4` says: "The pr-flow
fixtures built on PRFlowAwaiting waited for the server's 15s backstop rescan".

The findings for gx:load-test-hangs/05 say this ticket is not the watch cause
because its scenario has `FastPacing`. That is true at HEAD, but not for the runs
this ticket cites.

## Recorded durations

From the `--- PASS/FAIL` lines in `~/.local/share/gx/brief/*-go-test.log`
(log names are UTC):

| When | Durations |
| --- | --- |
| before the fix, focused runs | 5.4-6.6s (the ticket's "6.6s" is one of these) |
| before the fix, full runs | 11.6, 12.8, 15.8, 21.6, 21.9s |
| before the fix, older tree of the flow (package `webflows`) | three FAILs at 32s (waits that timed out) |
| after the fix, ticket branches (02:16-06:00 UTC) | 1.9-14.9s |
| after `main` had it, 33 runs, without this research's runs | 1.6-3.9s |

The slow full runs also had 15-17s in sibling tests of the same scenario family
(`pr-flow-text-failed` 15.46s, `pr-flow-writing` 15.58s,
`AClosedPRReturnsTheEpicToAwaitingPR` 17.22s, `pr-flow-merge-blocked` 15.42s).

The one 14.9s after the fix (`20261228T040424`, load average 11, a tree with
`FastPacing`) is not explained. It is under the 20s limit. Other tests in that
run were failing on work in progress.

## Step timings

Seconds. "Events dropped" means `KeepFresh` ignores every watch event.

| Step | HEAD, alone or package | HEAD, full `./...` | No `FastPacing`, alone (6 runs) | No `FastPacing`, events dropped (3) | HEAD, events dropped (3) |
| --- | --- | --- | --- | --- | --- |
| fixture start | 0.3-1.5 | 0.40 | 0.3-1.3 | 0.3-1.3 | 0.4-1.3 |
| worktree + Create PR | under 0.4 | 0.04 | under 0.3 | under 0.3 | under 0.2 |
| **wait for Opening PR** | 0.8-0.9 | 0.91 | **3.8-5.8** | **19.4-19.7** | 0.8-0.9 |
| restart (`nextPoll`) | 0.23-0.39 | 0.36 | 0.23-0.61 | 0.24-0.25 | 0.35-0.44 |
| refused push + row | under 0.25 | 0.25 | under 0.4 | under 0.25 | under 0.15 |
| stop | 0.11-0.14 | 0.16 | 0.11-0.33 | 0.12-0.15 | 0.14-0.25 |
| test total | 1.6-3.3 | 2.12 | about 6.4 | about 20.5 | about 1.8 |

- Without `FastPacing` the unloaded test takes about 6.4s, as the ticket's 6.6s.
  One more 15s tick gives about 21.6s.
- With `FastPacing`, losing every event costs nothing.
- Why the Opening PR wait takes about 5s without `FastPacing` even when events
  arrive was not traced.
- My load runs did not repeat a slow run at HEAD: the package four times, and
  `./...` once with load average 10-18.

## The options in the ticket

| Option | Judgment |
| --- | --- |
| Cut fixture startup cost (with gx:test-health/59) | Not this cause. Start is 0.3-1.5s here. The scenario has no Codex, so the fake Codex rebuild (ticket 09) does not apply. |
| Replace the restart in `nextPoll` | Saves at most about 0.6s. A fixture-only poll route already exists (`prflow.PollRoutePath`, used by `fixturectl.ApplyGH`), so it is possible later, as cleanup. |
| Limit parallel prflows fixtures | Already capped: `maxParallelLaunches = 4` for all test binaries. In my probe no launch waited 1s or more for a slot (1525 launches). |
| Rescan after the server's own write (ticket 05's fix) | Does not cover this wait: the ticket is finished by the fake agent, not by the server. |
| **No change** (recommended) | The fix is already in. |

Fixture stop has a silent 15s path: `testutil/gxfixture/shutdown.go` kills a
server that does not exit and returns no error. It never ran in about 1500
fixture stops in my probe, so it is not part of this cause.

## Other tests

- The sibling slow tests above got the same fix from the same line.
- `pr-flow-merge-blocked` has no `FastPacing` and stays with ticket 05.
- Any other scenario without `FastPacing` that waits for an outside write can
  still pay 15s per lost event. Why events are lost or late under load is not
  known.

## Test seam

The existing test, `TestPRFlow_ARefusedPushStaysInOpeningPR`, in
`testutil/gxfixture/prflows/prflow_test.go`. No new test is proposed. To check
that the fix still holds, run the "events dropped" probe: the test must stay near
2s.

## Seen on the way

- The first load run and the next one failed because the automatic disk clean ran
  `go clean -cache` after its build wait cap. Filed: gx:follow-ups/3050.
- In the full `./...` run, two tests failed that are not part of this ticket:
  `TestClaudeCollect_NewRootChildAndMoreCompleteCopy`
  (`server/limits/spendlimit`) and
  `TestReplay_AfterARestartBetweenTheFailureAndTheAdd`
  (`server/recovery/removedflows`). Not investigated.

## Probe commands

All edits were in a throwaway worktree.

```bash
REPO=<a gx checkout>
WT=<scratch dir>/research-load-test-hangs-13
LOG=<scratch dir>/probe-13.log
BRIEF=~/.local/share/gx/brief
git -C "$REPO" worktree add -b research/load-test-hangs-13 "$WT" 6088dd98b
```

Step timings: replace the body of `TestPRFlow_ARefusedPushStaysInOpeningPR` with:

```go
t.Parallel()
last := time.Now()
mark := func(step string) {
	t.Logf("PROBE %-12s %6.2fs", step, time.Since(last).Seconds())
	last = time.Now()
}
r := start(t, "pr-flow-awaiting-refused")
mark("start")
dir := filepath.Join(r.Repo(), ".worktrees", spec.PRFlowEpic)
info, err := git.IdentifyDir(r.Repo())
if err == nil {
	err = git.AddWorktreeOnBranch(info.Repo, spec.PRFlowEpic, dir)
}
if err != nil {
	t.Fatal(err)
}
mark("worktree")
r.createPR(t)
mark("createPR")
r.unhold(t, r.HoldFile)
r.waitState(t, wire.EpicStateOpeningPR)
mark("openingPR")
r.nextPoll(t)
mark("nextPoll")
r.waitFor(t, "a refused push", func() bool {
	log, err := ghfake.ReadPushLog(r.Origin)
	return err == nil && len(log) > 0 && log[0].Refused
})
mark("refusedPush")
r.waitRow(t, wire.EpicListOpeningPR, "Could not open PR")
mark("waitRow")
r.assertNoOpenPR(t)
r.Stop(t)
mark("stop")
```

Fixture phase log: new file `probelog/probelog.go` (replace the path):

```go
package probelog

import (
	"fmt"
	"os"
	"time"
)

const path = "<LOG>"

func Logf(format string, args ...any) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s pid=%d %s\n", time.Now().Format("15:04:05.000"), os.Getpid(), fmt.Sprintf(format, args...))
}
```

Calls (import `github.com/elentok/gx/probelog` in each file):

```go
// testutil/gxfixture/fixturetest/fixturetest.go, launchBy: first line
began := time.Now()
// after `defer release()`, around launchProc
got := time.Now()
r, err := launchProc(startupWait(time.Now(), deadline), register, scenario, env, flags...)
probelog.Logf("launch scenario=%s slotwait=%.2f startup=%.2f", scenario, got.Sub(began).Seconds(), time.Since(got).Seconds())

// same file, WaitExit, after r.stopped = true
stopBegan := time.Now()
defer func() {
	probelog.Logf("stop test=%s took=%.2f", t.Name(), time.Since(stopBegan).Seconds())
}()

// testutil/gxfixture/shutdown.go, shutdown: first lines
probeBegan := time.Now()
probe := func(step string) {
	probelog.Logf("fixture-shutdown %s after=%.2f restarted=%v", step, time.Since(probeBegan).Seconds(), f.restarted)
}
probe("begin")
// probe("server-exited") in the `case <-exited:` branch,
// probe("server-kill-after-15s") in the 15s branch

// server/server.go, recordShutdown
probelog.Logf("server-stop %s state=%s", step, s.cfg.StateDir)
```

Runs, then read the `PROBE` lines from the log path gx prints:

```bash
RUN='^TestPRFlow_ARefusedPushStaysInOpeningPR$'
gx brief -C "$WT" go-test -count=3 -v -run "$RUN" ./testutil/gxfixture/prflows
gx brief -C "$WT" go-test -count=4 -v ./testutil/gxfixture/prflows
gx brief -C "$WT" go-test -count=3 -v ./testutil/gxfixture/...
gx brief -C "$WT" go-test -count=1 -v ./...
rg -o -e 'PROBE [a-zA-Z]+ +[0-9.]+s' -e '--- (PASS|FAIL): TestPRFlow\S* \([0-9.]+s\)' <log path>
rg -c 'launch scenario' "$LOG"
rg -c 'slotwait=([1-9]|[1-9][0-9])\.' "$LOG"
rg -c 'server-kill-after' "$LOG"
```

No `FastPacing`: in `testutil/gxfixture/spec/prflowblocked.go`, `PRFlowAwaiting`,
change the third `true` to `false`. Then:

```bash
gx brief -C "$WT" go-test -count=6 -v -run "$RUN" ./testutil/gxfixture/prflows
```

Events dropped: in `server/index/watch.go`, `KeepFresh`, change `if !relevant {`
to `if !relevant || true {`. Run once without `FastPacing`, then set it back to
`true` and run again:

```bash
gx brief -C "$WT" go-test -count=3 -v -run "$RUN" ./testutil/gxfixture/prflows
```

Recorded durations and trees:

```bash
rg -o -r '$1 $2' -e '--- (PASS|FAIL): TestPRFlow_ARefusedPushStaysInOpeningPR \(([0-9.]+)s\)' "$BRIEF" --sort path
rg -e '20261228T(013222|013524|015417|015633|040424)\.[0-9]+-go-test\.log' "$BRIEF/index/2026-12-28.jsonl" |
  rg -o '"(time|branch|tree_id|load_start)":("[^"]*"|[0-9.]+)' -
git -C "$WT" grep -c FastPacing <tree_id> -- testutil/gxfixture/spec/prflowblocked.go
```

Cleanup:

```bash
git -C "$WT" checkout -- server testutil
rm -r "$WT/probelog"
```

## Claims

All read at `6088dd98b`.

| Claim | Proof |
| --- | --- |
| `PRFlowAwaiting` sets `FastPacing` at HEAD | `testutil/gxfixture/spec/prflowblocked.go:64` |
| The refused-push scenario is built from it | `testutil/gxfixture/catalog/stages/prflowawaitingrefused.go:7` |
| `FastPacing` sets the index poll to 100ms | `cmd/serverctl/fixture_hooks_fixture.go:75-85` |
| A live watch otherwise stretches the poll to 15s | `server/index/watch.go`, `watchedPollInterval`, `KeepFresh` |
| `7309dbdc4` added the line, and `8694edc69` is in HEAD and `v0.64.1` on | `git show 7309dbdc4`, `git merge-base --is-ancestor`, `git tag --contains` |
| The 21s runs ran on a tree without it | brief index `tree_id` `3b287a79f5ee`; `git grep` finds no `FastPacing` |
| Without it, dropped events make the Opening PR wait 19.5s | probe |
| With it, dropped events change nothing | probe |
| Launch slots are capped at 4 | `testutil/gxfixture/fixturetest/fixturetest.go`, `maxParallelLaunches` |
| The real 21s runs lost a watch event | **Inference**: dates and timings; not observed |
