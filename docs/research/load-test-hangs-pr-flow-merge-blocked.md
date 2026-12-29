# Why `pr-flow-merge-blocked` takes 30.5s under load

Ticket: gx:load-test-hangs/05. Read at commit `6088dd98b`.

## Answer

The subtest waits twice for the server to notice **its own write** to the
epic's `ticket.md`.

- The server stores the merge block, and later `merged_at`, but does not rescan
  its ticket index. It learns of both writes only from the OS file watch.
- When the watch event does not arrive, the next chance is the 15s backstop
  poll (`watchedPollInterval`, `server/index/watch.go:22`).
- Two missed events cost two 15s ticks: about 30.5s. One costs about 15.5s.
  None costs under 2s. It is not slow fixture start.

What is **not known**: why the OS event is lost or late in a full run. My load
runs did not repeat it naturally, so I never saw a lost event on its own. That
the events are lost or late in the real failing runs is an inference from the
matching timings (see below).

The test is `testutil/gxfixture/prflows/prflow_test.go:122` (row) and `:182`
(`checkMergeAfterCleaning`). The scenario is `PRFlowMergeBlocked`
(`testutil/gxfixture/spec/prflowblocked.go:48`).

## The two waits

1. The watcher's first poll sees the PR is merged. The Trunk update fails on
   the dirty `same.txt`, and `syncTrunk` (`server/merge/prtrunk.go:30`) stores
   the block in `ticket.md`. The test polls `/v1/epics` for the "Merge blocked"
   pill, which comes from the index.
2. The test removes `same.txt` and runs `gx server epics merge`. `EpicMerge`
   (`server/merge/epicmerge.go:36-41`) calls the same `syncTrunk`, which stamps
   `merged_at`. The test polls the row for `MergedAt`.

Neither path calls `Index.Rescan`.

## Evidence

### Recorded durations

The `--- PASS` lines for this subtest in `~/.local/share/gx/brief/*.log`,
without this research's own runs:

| Duration | Runs |
| --- | --- |
| under 8s | 107 |
| 8-14s | 3 |
| 14-20s | 28 |
| 20-28s | 2 |
| 28-33s | 12 |

The clusters near 15.5s and 30.5s are the sign of a fixed 15s wait hit once or
twice. The check runs that failed on it:
`~/.local/share/gx/check/{20261228T012746.766779000,20261228T013355.765640000,20261228T025709.465999000,20261228T041010.410598000}/test.log`.

### Probes

| Probe | Row ready | Total |
| --- | --- | --- |
| Unchanged, alone, 5 runs | 1.2-3.2s | 1.6-3.9s |
| Every watch event dropped, 2 runs | 15.8s, 15.9s | 30.9s, 31.0s |
| Events dropped, `FastPacing` on the scenario, 3 runs | 1.0-2.6s | 1.4-3.1s |
| Events dropped, rescan after `syncTrunk`, 4 runs | 0.8-1.7s | 1.1-1.9s |
| Fallback (fsnotify) watcher forced, 4 runs | 0.9-2.7s | 1.2-3.1s |
| Under load: `prflows` x6 | about 1-2s | 1.0-2.4s |
| Under load: `testutil/gxfixture/...` x2 (load average about 20) | 1.1-1.3s | 1.5-1.9s |

- Dropping the events gives the recorded shape: about 15s for the first wait and
  15s for the second.
- In the load runs the events for the epic's `ticket.md` did arrive.
- The fsnotify fallback alone does not explain the loss.
- The `gxfixture` load run had one unrelated failure,
  `TestOutsideStormTreeIsLeftAlive` (`storm_test.go:116`, 20 sleepers of 40).
  It was not investigated.

### Signs that this machine loses file events under load

- The check run `20261228T025709.465999000` (30.60s here) also failed
  `TestStoreWatchSeesNewFilesAndSkipsGit` with "the OS delivered no file event"
  (same `test.log`, from brief log `20261228T025730.111301000-go-test.log`).
- Many test server logs in `~/.local/share/gx/brief/` say "FSEvents store watch
  unavailable" with "FSEvents stream start timed out" or "failed to start
  eventstream".
- Of the go-test logs where this subtest took 14s or more, 7 also hold one of
  those three messages. This is a link, not a proof.

### Ruled out

- An older scan overwriting a newer one: `Index.Refresh` is single-flight
  (`server/index/index.go:149-204`).
- A 30s wait in fixture stop (`DefaultMergeStopTimeout`): the measured waits
  end before `Stop`, at the row poll and the `MergedAt` poll.

## Other tests

- The other three subtests of the scenario are not affected. They read seeded
  data, and `pr-flow-awaiting` and `pr-flow-merge-project` also set
  `FastPacing` (`prflowblocked.go:64`), so their index polls every 100ms.
- gx:load-test-hangs/13 (`TestPRFlow_ARefusedPushStaysInOpeningPR`) is **not**
  this cause: `pr-flow-awaiting-refused` is built from `PRFlowAwaiting`, so it
  has `FastPacing`.
- The other `pr-flow-*` stage scenarios are built from `PRFlowAwaiting` too.
- `TestPRFlowScenarios_CardsShowTheScriptedPR` uses scenarios without
  `FastPacing`, but it waits on the watcher's in-memory view, not on a server
  write.

## Recommended fix

Fix it in gx: rescan the index after `syncTrunk` writes the epic, so the server
does not depend on the OS to see its own write.

- Where: `server/merge/prtrunk.go`, `syncTrunk`. It covers both waits (block
  stored, `merged_at` stamped). The probe used `defer s.idx.Rescan()` as the
  first line.
- Pattern copied: `s.idx.Rescan()` after a server write, in
  `server/merge/stashmerge.go:197` and `server/merge/latefinish.go:284`.
- Why not only the test: a person on the web page can see the same stale card
  for up to 15s. The `pr-flow-merge-blocked` web scenario gets the fix too.
- Cost (inference): one extra store scan per Trunk update try. A blocked epic
  retries on each watcher tick (3 minutes when idle).

Smaller option: `sc.FastPacing = true` in `PRFlowMergeBlocked`, as
`PRFlowAwaiting` does. It is one line and was proven by probe, but it only
hides the stale index from the test.

No limit changes and no new timer.

## Test seam

A server test beside `TestMerged_DirtyTrunkBlocksRetriesAndWritesOneEntry`
(`server/prflow/merged_test.go:158`), on `rigs.StartPRFlow`
(`server/servertest/rigs/prflow.go:74`), with a server option that sets
`DisableWatch = true` and `PollInterval = time.Hour`. Force a watcher `Tick`,
then assert through the client that the epic row shows the block, clean Trunk,
merge, and assert the row shows `merged_at`. Do not call the rig's `Rescan`
between the write and the assert. Without the fix the row stays stale. This
test was not written or run here (inference that it goes red).

## Probe commands

All runs were in a throwaway worktree. None wrote to real gx state.

```bash
REPO=<a gx checkout>
WT=<scratch dir>/research-load-test-hangs-05
git -C "$REPO" worktree add "$WT" -b research/load-test-hangs-05 load-test-hangs-design
RUN='^TestPRFlowScenarios_BlockedAndAwaitingCards$/^pr-flow-merge-blocked$'
```

Timing lines, added to `testutil/gxfixture/prflows/prflow_test.go`:

```go
// in the subtest, before r := start(t, tc.scenario)
began := time.Now()
// after start
t.Logf("PROBE started after %s", time.Since(began))
// after the status words / pill poll
t.Logf("PROBE row ready after %s", time.Since(began))
defer func() { t.Logf("PROBE done after %s", time.Since(began)) }()
// in checkMergeAfterCleaning, after the merge command
t.Logf("PROBE merge command returned at %s", time.Now().Format("15:04:05.000"))
```

Unchanged baseline, then read the lines from the log path gx prints:

```bash
gx brief -C "$WT" go-test -count=5 -run "$RUN" ./testutil/gxfixture/prflows
rg -o 'PROBE[^"\\]*|--- PASS: \S+ \([0-9.]+s\)' <log path>
```

Drop every watch event: in `server/index/watch.go`, `KeepFresh`, change
`if !relevant {` to `if !relevant || true {`. Then:

```bash
gx brief -C "$WT" go-test -count=2 -run '^TestPRFlowScenarios_BlockedAndAwaitingCards$' ./testutil/gxfixture/prflows
```

With events still dropped, try each fix on its own:

```go
// testutil/gxfixture/spec/prflowblocked.go, PRFlowMergeBlocked
sc.FastPacing = true
// or: server/merge/prtrunk.go, first line of syncTrunk
defer s.idx.Rescan()
```

```bash
gx brief -C "$WT" go-test -count=4 -run "$RUN" ./testutil/gxfixture/prflows
```

Force the fallback watcher: in `server/index/storewatch_darwin.go`,
`newStoreWatch`, after `w, err := newFSEventsWatch(root, c)`:

```go
if w != nil {
	w.Close()
	err = errors.New("probe")
}
```

```bash
gx brief -C "$WT" go-test -count=4 -run "$RUN" ./testutil/gxfixture/prflows
```

Load runs with a watch log. New file `server/index/zz_probe.go`:

```go
package index

import (
	"fmt"
	"os"
	"time"
)

func probeLog(what, path string) {
	f, err := os.OpenFile("<scratch dir>/probe-05.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s pid=%d %s %s\n", time.Now().Format("15:04:05.000"), os.Getpid(), what, path)
}
```

Calls in `KeepFresh` (`server/index/watch.go`, add the `fmt` import):

```go
// before armed()
probeLog(fmt.Sprintf("armed watch=%t poll=%s", events != nil, poll), i.storePath)
// in case <-ticker.C
probeLog("tick", i.storePath)
// after relevant, dir := storeEventKind(ev)
if strings.Contains(ev.Name, "ticket-search") && !strings.Contains(ev.Name, "/issues/") {
	probeLog("event "+ev.Op.String(), ev.Name)
}
```

```bash
gx brief -C "$WT" go-test -count=6 ./testutil/gxfixture/prflows
gx brief -C "$WT" go-test -count=2 ./testutil/gxfixture/...
```

Recorded durations and the link with watch trouble:

```bash
BRIEF=~/.local/share/gx/brief
rg --no-filename -o -r '$2' -g '!20261229T13[45]*' -e '--- (PASS|FAIL): TestPRFlowScenarios_BlockedAndAwaitingCards/pr-flow-merge-blocked \(([0-9.]+)s\)' "$BRIEF" |
  awk '{b=($1<8)?"a_under_8s":($1<14)?"b_8_14s":($1<20)?"c_14_20s":($1<28)?"d_20_28s":($1<33)?"e_28_33s":"f_over_33s"; n[b]++} END {for (b in n) print b, n[b]}' | sort
comm -12 \
  <(rg -l 'delivered no file event|FSEvents stream start timed out|failed to start eventstream' "$BRIEF" -g '*-go-test.log' -g '!20261229T1[3-4]*' | sort) \
  <(rg -l -e '--- PASS: TestPRFlowScenarios_BlockedAndAwaitingCards/pr-flow-merge-blocked \((1[4-9]|2[0-9]|3[0-9])\.' "$BRIEF" -g '!20261229T1[3-4]*' | sort)
```

Cleanup:

```bash
git -C "$WT" checkout -- server testutil
rm "$WT/server/index/zz_probe.go"
```

## Claims

All read at `6088dd98b`.

| Claim | Proof |
| --- | --- |
| A live watch stretches the index poll to 15s | `server/index/watch.go:22`, `:83-87` |
| `syncTrunk` writes the block or `merged_at` and never rescans | `server/merge/prtrunk.go:30-91` |
| Manual merge of a Trunk-blocked PR epic goes through `syncTrunk` | `server/merge/epicmerge.go:36-41`, `:59-63` |
| The PR watcher idles 3 minutes between polls | `server/prflow/watcher.go:19-23` |
| `FastPacing` shortens the index poll to 100ms | `cmd/serverctl/fixture_hooks_fixture.go:75-85` |
| `PRFlowMergeBlocked` does not set `FastPacing`; `PRFlowAwaiting` does | `testutil/gxfixture/spec/prflowblocked.go:48-66` |
| Server writes are followed by a rescan elsewhere | `server/merge/stashmerge.go:197`, `server/merge/latefinish.go:284` |
| Dropped events give 15s + 15s | Probe "Every watch event dropped" |
| Rescan after `syncTrunk` removes both waits with events dropped | Probe "rescan after `syncTrunk`" |
| Scans are single-flight | `server/index/index.go:149-204` |
| Real slow runs are caused by lost or late events | **Inference**: matching timings; not observed directly |
