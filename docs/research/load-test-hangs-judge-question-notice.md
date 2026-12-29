# TestJudgeQuestionNotice_RestartAndReadyResultGiveNone runs past 60s

Research for gx:load-test-hangs/07. Code read and probed at commit 6088dd98b,
on 2026-12-29, 12 cores, load average 10 to 24.

## Answer

The test's `toasts()` loop spins forever on a closed channel. Candidate (a) is
right.

- The restarted server has to migrate the hand-written project `proj`. Each
  start-up migration step publishes one `migration-progress` event.
- The test subscribes right after `go s.Serve`, and reads nothing until the
  migrations have ended. The subscriber holds 64 events.
- Normally the migration stops at step 10, `ticket-creation`: the store is a git
  repo with no commit yet, so `git log` fails. Only 12 events are published.
- When the store's first commit lands before step 10, the step passes and all 71
  steps run. 72 progress events overflow the buffer, the broker closes the
  channel, and `case ev := <-ch` then receives zero values forever.

The commit comes from the restarted server itself: `Serve` starts
`go s.migrator.MigrateAll(ctx)` and then calls `StartStoreCommits`, which flushes
the store into a commit. The two race. Load decides who wins.

## Evidence

- A stack dump of a hung run (unchanged test, `-count=2000`) shows the test
  goroutine `[runnable]` in `toasts()`, called from the restarted server's
  `judgeQuestionNotes` (`server/server_notify_test.go`, test line
  `restarted, restartedToasts := ...`). Both `Serve` goroutines were idle in
  their main `select`.
- The `go test` timeout printed the same three frames:
  `~/.local/share/gx/brief/20261229T143948.690597000-go-test.log`.
- With a check for the closed channel, a second run failed after 3 minutes:
  subscriber dropped at seq 75, 72 `migration-progress` and 3 `ticket-changed`.
  Log `~/.local/share/gx/brief/20261229T144959.910783000-go-test.log`.
- A passing run: 11 `migration-progress` events, 9 applied steps, the next step
  `ticket-creation`, and the server log says `migration failed ... your current
  branch 'master' does not have any commits yet`. Log
  `~/.local/share/gx/brief/20261229T145427.393336000-go-test.log`.
- Fault injection: commit the store before the restarted server starts. The
  unchanged test code hangs every time, at the same line. Log
  `~/.local/share/gx/brief/20261229T145540.680866000-go-test.log`.

## The candidates

| Candidate | Result |
| --- | --- |
| (a) `toasts()` spins on a closed channel | Confirmed by dump and fault injection |
| (b) `Rescan` waits on migrations | Ruled out: the dump is past `Rescan` |
| (c) a cleanup waits on `Serve` shutdown | Ruled out: the test had not reached cleanup |
| (d) something else | Not needed, except perhaps for the first report (below) |

## Old logs

| Run | Log kept | Raw go test log | Migration steps at that commit |
| --- | --- | --- | --- |
| 20261205T155703 (7035d99c7) | yes | gone | 42 |
| 20261224T204756 (a41597dae) | yes | yes | 67 |
| 20261227T131436 (tree c258fd64) | yes | yes | 70 |
| 20261228T205943 | yes | yes | not counted |
| 20261229T131628 | yes | yes | not counted |

None of the kept logs holds a goroutine dump: the hang limit kills without one.

**The first report (2026-12-05) is not explained by this cause.** With 42 steps,
about 46 events fit in the buffer of 64. Its cause is unknown. One guess, not
proven: the FSEvents stream start had no time limit until 888ac0d0e
(2026-12-06), and another test in the same run took 38.7s.

## The first server

Does it matter that it still runs? Not for the hang.

- It gets the toast for the written question. The test does not read its
  subscriber again, so nothing spins there.
- Stopping it first would not help. Its stop flushes a store commit, so the
  restarted server would then pass `ticket-creation` and overflow. (Inference
  from `storecommit` and the fault injection; not run.)

## MaxJudges

The fallback to 2 is real (`server/sched/claim.go`, `JudgeLimit`), but no Judge
can start here:

- Follow-up judging runs only when `Config.JudgeFollowUps` is set
  (`server/server.go`). Only `cmd/serverctl/server.go` sets it.
- `claimJudges` reads queued items, and each test server has its own empty
  state dir, so its queue is empty.

## Recommended fix

In `server/server_notify_test.go`, `judgeQuestionNotes`:

1. Set `Migrations: &migrations.Registry{}` in the `Config`, as
   `server/servertest/start.go` does for its servers. No migration events, and
   the race with the store commit no longer matters to this test.
2. In `toasts()`, read `ev, ok := <-ch` and `t.Fatal` when `!ok`, with a message
   that says the subscriber was dropped.

```go
// No start-up migrations: each step is an event, more than a subscriber holds.
s, err := New(serverenv.Isolate(t, Config{ ...,
	Migrations: &migrations.Registry{},
```

```go
case ev, ok := <-ch:
	if !ok {
		t.Fatal("the toast subscriber was dropped: the server published more events than it holds between two reads")
	}
```

Test seam: the existing test. No new test.

Proof of the fix:

- Forced condition with the fix: passes. Log
  `~/.local/share/gx/brief/20261229T145654.244262000-go-test.log`.
- Forced condition with only the closed check (migrations on): fails in under
  10s with the new message. Log
  `~/.local/share/gx/brief/20261229T145710.345892000-go-test.log`.
- The test 1000 times: passed. Log
  `~/.local/share/gx/brief/20261229T145724.827291000-go-test.log`.
- The whole `./server` package three times: 354 tests passed. Log
  `~/.local/share/gx/brief/20261229T150329.590000000-go-test.log`.

`-count=20`, which the follow-up asks for, passes on the unchanged code, so it
proves nothing
(`~/.local/share/gx/brief/20261229T143933.518721000-go-test.log`).

## Related finding in gx itself

The same race is in the real server, outside this test's fix. On a store that is
a git repo with no commit, the `ticket-creation` migration fails with `your
current branch 'master' does not have any commits yet`. It is likely only on a
new store. Two ways to fix it, not tried:

- `Serve` starts the store commits before `MigrateAll`.
- `git.FirstCommitOfFile` treats a branch with no commit as "no history".

## Choices made by the researcher

- Empty migration registry, not a larger buffer or a reader goroutine: it is one
  line, copies the test rig, and removes the event source.
- The related gx race is reported, not added to this ticket's fix.
- No gx follow-up was filed: it is a bug in the repo under research.

## Probe commands

`$WT` is a checkout of commit 6088dd98b.

The follow-up's acceptance run, then the reproduction (it hung within 3 minutes
in both tries):

```sh
cd "$WT"
gx brief go-test ./server -run '^TestJudgeQuestionNotice_RestartAndReadyResultGiveNone$' -count=20
gx brief go-test ./server -run '^TestJudgeQuestionNotice_RestartAndReadyResultGiveNone$' -count=2000 -timeout 500s
```

Stack dump before the hang limit: add this to a file `server/zz_probe_test.go`,
call `probeWatch(t)` after `t.Parallel()` in the test, and set `PROBE_DIR`:

```go
package server

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"
)

func probeWatch(t *testing.T) {
	t.Helper()
	start := time.Now()
	dump := time.AfterFunc(30*time.Second, func() {
		buf := make([]byte, 64<<20)
		n := runtime.Stack(buf, true)
		name := fmt.Sprintf("%s/stack-%d-%d.txt", os.Getenv("PROBE_DIR"), os.Getpid(), start.UnixNano())
		_ = os.WriteFile(name, buf[:n], 0o644)
	})
	t.Cleanup(func() { dump.Stop() })
}
```

Event types of a dropped subscriber: in `toasts()` call `probeDropped(t, s)`
when the receive reports `!ok`, and add to the same file (import `strings`):

```go
func probeDropped(t *testing.T, s *Server) {
	t.Helper()
	seq := s.events.CurrentSeq()
	since := uint64(0)
	if seq > 256 {
		since = seq - 256
	}
	ch, cancel, err := s.events.Subscribe(since)
	if err != nil {
		t.Fatalf("PROBE dropped at seq %d: %v", seq, err)
	}
	defer cancel()
	count := map[string]int{}
	var tail []string
	for len(ch) > 0 {
		ev := <-ch
		count[ev.Type]++
		tail = append(tail, fmt.Sprintf("%d %s %s", ev.Seq, ev.Type, ev.Address))
	}
	t.Fatalf("PROBE subscriber dropped, seq %d, types %v\n%s", seq, count, strings.Join(tail, "\n"))
}
```

The passing run's counts and the failed step: call `probeEvents(t, s)` in
`judgeQuestionNotes` right after `s.Rescan()` (import `path/filepath` and
`github.com/elentok/gx/migrations`), then run the test with `-v -count=1`:

```go
func probeEvents(t *testing.T, s *Server) {
	t.Helper()
	ch, cancel, err := s.events.Subscribe(0)
	if err != nil {
		t.Log(err)
		return
	}
	defer cancel()
	count := map[string]int{}
	for len(ch) > 0 {
		count[(<-ch).Type]++
	}
	applied, err := os.ReadFile(s.cfg.TicketStore + "/proj/" + migrations.AppliedFile)
	t.Logf("PROBE types %v; steps %d; applied %d %v", count, len(migrations.Default.Names()), strings.Count(string(applied), "\n"), err)
	logs, _ := filepath.Glob(s.cfg.StateDir + "/*.log")
	for _, p := range logs {
		b, _ := os.ReadFile(p)
		for _, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, "migration") {
				t.Log("PROBE log " + line)
			}
		}
	}
}
```

Fault injection, as `server/zz_forced_test.go` (on the unchanged test file):

```go
package server

import (
	"os/exec"
	"testing"

	"github.com/elentok/gx/server/judges/judgestest"
)

func TestProbe_RestartOnCommittedStore(t *testing.T) {
	store := t.TempDir()
	judgeQuestionNotes(t, store)
	judgestest.WriteFollowUp(t, store, "proj", "01")
	judgestest.WriteAskingFollowUp(t, store, "proj", "02", "proj:one-offs/02", "Which way?")
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"-c", "user.name=probe", "-c", "user.email=probe@example.invalid", "commit", "-qm", "probe"},
	} {
		out, err := exec.Command("git", append([]string{"-C", store}, args...)...).CombinedOutput()
		// The first server's commit loop may init at the same time.
		if err != nil && args[0] != "init" {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	judgeQuestionNotes(t, store)
}
```

```sh
gx brief go-test ./server -run '^TestProbe_RestartOnCommittedStore$' -count=1 -timeout 40s
```

Load runs with the fix applied:

```sh
gx brief go-test ./server -run '^TestJudgeQuestionNotice_RestartAndReadyResultGiveNone$' -count=1000 -failfast -timeout 450s
gx brief go-test ./server -count=3 -timeout 500s
```

Step counts at old commits:

```sh
git grep -c "Default.Register(Step" 7035d99c7 a41597dae -- migrations/steps.go
```
