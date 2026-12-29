# Two server tests that hung under load

Research for `gx:load-test-hangs/08`. Code read and probes run at commit `6088dd98b`, unless a line says another.

Tests:

- `server.TestSnapshot_ListsStoreTicketsByAddressWithSequence` (short: Snapshot)
- `server/chatdrafts.TestForkHooks_StartFailKeepsAWorktreeWithChangesAndNamesIt` (short: ForkHooks)

## Answer

- **The cause is not known, and the hangs could not be repeated.** No goroutine dump and no server log of the two runs is left. The hang kill writes neither.
- **Close both tests with proof.** Keep the tests, the fixture and the 20s and 60s limits as they are.
- **Fix the message, in gx.** `HUNG: <test> ran longer than 1m0s and was killed` names no step. The hang watcher should kill with `SIGQUIT` and `GOTRACEBACK=all`, and the report should show the stuck stacks.
- The best single lead is the unbounded FSEvents start, which commit `888ac0d0e` (`gx:ready-follow-ups-2/77`) has since limited to 5s. This is a lead, not a proof.

## The two runs

Both are `gx brief go-test ./server ./server/chatdrafts ./server/designs ./server/designs/promotetest ./server/lifecycle` on tree `fc3922d6c2c17b763c66eec4fce2def55b92a75e`, head `a81ee31f1`. Sources: `test.log` and `summary.txt` in `~/.local/share/gx/check/<run>/`, and `~/.local/share/gx/check/gx.jsonl`. The `gx brief` logs they name are gone.

### Run 20261205T193804.767957000

- Load average 62.01 at the start of the check, 12.61 at the end. The load during the test step is not recorded.
- Another full check (worktree `design-to-initiative-impl-item-20`, run `20261205T193104.703969000`) ran just before it and ended at load 57.56. From its step times, it ended about when this run started.
- The guards step took 294s, against 36s in the passing run `20261205T195100.264127000`.
- The test step took 123.7s, with the re-runs. The first `go test` run took 85.1s.
- Times: Snapshot killed at 60s, `TestHandshake_ReturnsAPIVersionAndBuild` 59.7s, `TestServer_SecondServerOnSameStateDirIsRefused` 57.3s, ForkHooks 42.7s, `TestChatDraftStart_RefusedEditAnswersLikeASaveAndKeepsTheDraft` 39.4s.
- **The next slowest finished test took 1.2s.** So a few tests were stuck. Not every test was slow.
- `TestHandshake` only starts a server, makes one call and stops it. It has no worktree, no session and no agent run.

### Run 20261205T194738.379543000

- Load average 12.9 at the start, 12.28 at the end. This is normal for this machine.
- ForkHooks was killed at 60s. The slowest other finished test took 1.9s.
- So machine load alone does not explain this run.

### An earlier failure of the same day

Run `20261205T191604.485208000` (another worktree) failed only on the slow limit: ForkHooks 25.6s, `TestForkHooks_StartFailRemovesTheWorktreeAndTheBranchThenStartWorks` 23.5s and `promotetest.TestDetailNamesTheInitiativeOnceThePromoteEnds` 25.3s. The two packages took 111s. The follow-up does not name it.

## Where the time could have gone

- **FSEvents start: possible.** At `a81ee31f1`, `server/index/storewatch_darwin.go` calls `EventStream.Start` with no limit. A harness server starts two streams (the store watch and the migration failure watch), and `Serve` waits for both loops before it stops (`wait-fresh`, `wait-migration-failures` in `server/server.go`). One blocked start therefore blocks the test's cleanup. A start that returns late also explains tests that passed at 40 to 60s. `fseventsd` is shared by the whole machine, which fits several stuck tests in two processes (inference).
- **Machine starved by parallel runs: not enough alone.** See the two points above on 1.2s and load 12.9. It may have made a stall more likely in run 1.
- **Fork, exec or git stall: not ruled out.** ForkHooks runs many `git` commands and a `post-checkout` hook. `TestHandshake` uses much less of this.
- **Slow cleanup (session holders, `WaitSettled`): unlikely for run 1.** `TestHandshake` starts no session and no run, and `WaitSettled` ends after 10s (`server/servertest/start.go`).

## Load runs on 2026-12-29

12 cores, load average 13 to 25 (`uptime`). The two tests passed in every run. Logs are in `~/.local/share/gx/brief/`.

| Run | Result | Log |
| --- | --- | --- |
| ForkHooks `-count=20` | 20 passed, 20.95s | `20261229T150831.358478000-go-test.log` |
| Snapshot `-count=20` | 20 passed, 9.23s | `20261229T150853.065489000-go-test.log` |
| Both tests `-count=100`, beside two package runs | 200 passed, 1m13.67s | `20261229T151153.792464000-go-test.log` |
| The five packages `-count=3` | 1443 passed, 2m37s | `20261229T150910.969537000-go-test.log` |
| The five packages `-count=3`, two at once | 1443 passed, 3m17s | `20261229T151319.151788000-go-test.log` |
| Same, the second of the two | 1443 passed, 3m18s | `20261229T151319.146474000-go-test.log` |
| `./server/chatdrafts ./server -count=3` | ForkHooks 3 of 3 and Snapshot 2 of 2 passed; `./server` then timed out on another test (below) | `20261229T150910.970179000-go-test.log` |

The last run's `./server` hung in `TestJudgeQuestionNotice_RestartAndReadyResultGiveNone` (`server_notify_test.go:346`). That is the known test bug of `gx:load-test-hangs/07`, not fixed at `6088dd98b`. So its third round of Snapshot never ran.

The brief index from 2026-12-15 on (`~/.local/share/gx/brief/index/*.jsonl`):

- Snapshot: 235 runs, none failed, slowest 7.0s.
- ForkHooks: 97 runs, slowest 5.7s. One run failed (`20261221T181956.426737000`), on an assertion about a changed refusal reason, in 8.7s. It was work in progress, not a hang.

`gx.jsonl` names the two tests as failed or slow only in the three 2026-12-05 runs above.

## What changed since the tree fc3922d6

- `888ac0d0e` (`gx:ready-follow-ups-2/77`): the FSEvents start waits at most 5s, then falls back to fsnotify (the directory watch returns an error). The stream **stop** is still not limited.
- `9c66084a1` and `e2dc2b733`: a package ended by a hang kill is now reported as `cut off`, with the tests that never finished.
- `72863c03c` and `1b8eb258b`: harness cleanup of test session holders changed.
- `13471c5e2` is older than the two runs: ForkHooks already had all its steps.

## The other package in each run

It did not fail by itself. The hang kill ended it.

- The kill sends `SIGINT` to the whole process group (`brief/childproc/signal.go`, `brief/brief.go` `execute`), so every test binary dies, not only the hung one.
- Run 1: `server/chatdrafts` (44.492s) was cut off by the Snapshot hang. Run 2: `server` (61.036s) was cut off by the ForkHooks hang.
- The log of each shows `package failed` with no failing test.
- This reporting gap is already closed. The probe below prints `cut off: the run was killed when ...` and `started and never finished: ...`.

## Other load-only families

- **Do not join them on the evidence there is.** The logs of these two runs cannot show a shared stuck step.
- `gx:test-health/56` (a store watch test and others time out) and `/90` (no file event, a Claude login wait) name failures with their own messages, not a 60s server hang. The store watch ones may share `fseventsd` trouble (inference).
- `/91` is the same kind of gap: a package ended with no failing test, and the ticket asks for a dump on hang kill. The message fix here serves it too.
- `gx:test-health/69` and `/92` do not resolve today (`unknown-ticket`).

## Recommended fix

One change, in gx, so that every future hang names its step:

1. **Kill with a dump.** When the hang watcher stops a run, send `SIGQUIT` to the process group, not `SIGINT`. Set `GOTRACEBACK=all` in the run's env when a hang limit is set. A caller's own interrupt stays `SIGINT`. `go test` itself ignores `SIGQUIT` and relays the dump (`cmd/go/internal/base/signal_unix.go`, and the probe).
2. **Show the stacks.** In `brief/gotest.go`, under the `HUNG:` line, add the project frames of the hung package's goroutines that hold the test function (also its closures, `.TestX.`) or `testing.(*common).runCleanup`. `gooutput.ProjectFrames` already does the frame part. The dump lines can be attributed to another test in the JSON stream, so read all lines of the package.
3. **Keep the cut-off report.** A package that was only cut off now ends with a `SIGQUIT: quit` dump and `exit status 2`, not `130`. Update `goPkg.cutOff` to match.
4. **`scripts/proc-cap`: do not forward `QUIT`.** Replace `trap 'forward QUIT' QUIT` with `trap 'forwarded=1' QUIT`. The group signal already reaches the test binary. With the forward, the probe's dump starts with `fatal error: semasleep on Darwin signal stack`; without it, with `SIGQUIT: quit`.

Limits of this fix:

- A hang in cleanup shows the test waiting for the server to stop. The server goroutine that is really stuck is only in the full dump, in the log file.
- Fixture processes in the group now get `SIGQUIT`, not `SIGINT`, so one that cleans up on `SIGINT` no longer does (inference, from `testutil/gxfixture/lifetime` not catching `SIGQUIT`, see `gx:load-test-hangs/03`). Test this with a hung fixture test.

**Test seam:** the existing `TestBrief_GoTestHangKillsAndNamesTest` in `cmd/brief/brief_test.go` (a real `go test` with `GX_CHECK_HANG=2s`). Make the stuck test call a named function and expect that name in the output. Add a second case that hangs in `t.Cleanup`. The cut-off change uses the pure `Parse` tests in `brief/gotest_report_test.go`.

**Acceptance:**

```sh
gx brief go-test -run '^TestBrief_GoTestHang' ./cmd/brief
gx brief go-test ./brief/... ./cmd/brief ./scripts
```

The two flaky tests need no new run: the table above is their record. The follow-up's `-count=20` on ForkHooks passes on unchanged code, so it proves nothing alone.

**Not recommended:**

- Turning the store watch off in the harness (`DisableWatch`). It hides a cause that is not proven, and server tests would stop covering the watch.
- Bounding the FSEvents stop now. No log shows it.
- Longer waits or a higher limit.

## Choices made by the researcher

- Treated a few stuck tests beside fast ones as evidence against plain starvation.
- Recommended one gx change and no change to the two tests or the fixture.
- Put the cleanup frames into the report instead of every goroutine, to keep the report short. The full dump stays in the log.

## Probe commands

`$REPO` is a checkout at `6088dd98b`. `$S` is an empty scratch directory.

Load runs, from `$REPO` (run several at once, in the background, for load):

```sh
uptime
gx brief go-test ./server/chatdrafts -run '^TestForkHooks_StartFailKeepsAWorktreeWithChangesAndNamesIt$' -count=20 -timeout 500s
gx brief go-test ./server -run '^TestSnapshot_ListsStoreTicketsByAddressWithSequence$' -count=20 -timeout 500s
gx brief go-test ./server/chatdrafts ./server -run '^(TestForkHooks_StartFailKeepsAWorktreeWithChangesAndNamesIt|TestSnapshot_ListsStoreTicketsByAddressWithSequence)$' -count=100 -timeout 500s
gx brief go-test ./server ./server/chatdrafts ./server/designs ./server/designs/promotetest ./server/lifecycle -count=3 -timeout 560s
gx brief go-test ./server/chatdrafts ./server -count=3 -timeout 560s
```

History of the two tests, `python3 -I $S/history.py`:

```python
import glob
import json
import os

NAMES = [
    "github.com/elentok/gx/server.TestSnapshot_ListsStoreTicketsByAddressWithSequence",
    "github.com/elentok/gx/server/chatdrafts.TestForkHooks_StartFailKeepsAWorktreeWithChangesAndNamesIt",
]
stats = {n: {"runs": 0, "failed": [], "durations": []} for n in NAMES}
for path in sorted(glob.glob(os.path.expanduser("~/.local/share/gx/brief/index/*.jsonl"))):
    with open(path) as f:
        for line in f:
            if '"go-test"' not in line:
                continue
            entry = json.loads(line)
            durations = next((v for k, v in entry.items() if "durations" in k.lower() and v), {})
            for name in NAMES:
                s = stats[name]
                if name in entry.get("tests", []):
                    s["runs"] += 1
                    if name in durations:
                        s["durations"].append(durations[name])
                if name in entry.get("failed", []):
                    s["failed"].append((entry["time"], entry["duration_ms"], entry["log"]))
for name, s in stats.items():
    d = sorted(s["durations"], reverse=True)
    print(name, s["runs"], d[:5], sum(x > 20000 for x in d), s["failed"])
```

Today's hang message. `$S/hangprobe/go.mod` is `module example.com/hangprobe` and `go 1.25`. `$S/hangprobe/hang_test.go`:

```go
package hangprobe

import (
	"sync"
	"testing"
)

func stuckStep() {
	var mu sync.Mutex
	mu.Lock()
	mu.Lock()
}

func TestStuck(t *testing.T) {
	t.Parallel()
	done := make(chan struct{})
	go func() { stuckStep(); close(done) }()
	<-done
}

func TestOther(t *testing.T) {
	t.Parallel()
	select {}
}
```

```sh
cd $S/hangprobe && env GX_CHECK_HANG=3s gx brief go-test ./... -count=1
```

It printed `HUNG: TestStuck ran longer than 3s and was killed`, then `package failed`, `cut off: ...` and `started and never finished: TestOther`. No stack.

`SIGQUIT` probe. `$S/quitprobe/go.mod` is `module example.com/quitprobe` and `go 1.25`. `$S/quitprobe/main.go`:

```go
// quitprobe runs `go test -json` in its own process group, sends the group
// SIGQUIT after 8s and prints what came out. It signals only that group.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func main() {
	// args: <dir of the hang probe module> [-exec <proc-cap>]
	argv := append([]string{"test", "-json", "-count=1"}, os.Args[2:]...)
	argv = append(argv, ".")
	cmd := exec.Command("go", argv...)
	cmd.Dir = os.Args[1]
	cmd.Env = append(os.Environ(), "GOTRACEBACK=all")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	time.AfterFunc(8*time.Second, func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGQUIT) })
	err := cmd.Wait()
	fmt.Println("go test ended:", err)
}
```

`$S/hangprobe2` is the same kind of module (`module example.com/hangprobe2`) with this test:

```go
package hangprobe2

import "testing"

func waitServerStop() { select {} }

func TestStuckInCleanup(t *testing.T) {
	t.Cleanup(func() { waitServerStop() })
}
```

`$S/quitprobe/proc-cap-noforward` is a copy of `$REPO/scripts/proc-cap` with `trap 'forward QUIT' QUIT` replaced by `trap 'forwarded=1' QUIT`.

```sh
cd $S/quitprobe
go run . $S/hangprobe
go run . $S/hangprobe -exec $REPO/scripts/proc-cap
go run . $S/hangprobe -exec $S/quitprobe/proc-cap-noforward
go run . $S/hangprobe2
```

Each dump listed the test goroutines with their project functions (`stuckStep`, `TestStuck`, `TestOther`, and `waitServerStop` under `testing.(*common).runCleanup`). go 1.27.5, bash 5.3.20.
