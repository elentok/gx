# Does the PR flow trunk-block test run with no file watch and a one hour poll?

Ticket: gx:load-test-hangs/19. Read and probed at commit `3d577b1ef`.

## Answer

Yes. It passes with the rescan and fails without it, in about 1-2s. No new rig or
harness option is needed, and no claim is needed in this scenario.

- With `defer s.idx.Rescan()` in `syncTrunk`: 10 of 10, then 50 of 50, then 30
  of 30 under load passed.
- Without it: 10 of 10 failed. The row stays `pr-open` after the block and after
  the merge. The files on disk are correct, so only the index is stale.
- Each of the two asserts catches its own write (3 runs each, see below).

## Settings

```go
f := openRig(t, "", rigs.PRFlowOpts{Server: []func(*server.Config){func(c *server.Config) {
	c.DisableWatch = true
	c.PollInterval = time.Hour
}}})
```

- Both lines override harness defaults. The harness sets `PollInterval` to 200ms
  (`server/servertest/start.go:137`), and `Server` options run after it.
- The rig's own `Rescan` calls stay in the setup (`openRig`, `StampPR`). With no
  watch and no poll, the index needs them to see the files the test writes.
- Do not call `Rescan` after `Tick` or after the merge.
- Read the row **once** after each step. `Tick` and `EpicMerge` return after the
  rescan, so no wait is needed. Without the fix the test then fails at once, and
  does not hang on a retry loop.

The row is read with `f.H.Client.Reads.Epics` and the merge is
`f.H.Client.Tickets.EpicMerge(ctx, "proj:epic-a")`, the client call for the
`epics merge` route.

| Step | Row with the rescan | Row without it |
| --- | --- | --- |
| Dirty Trunk, `Tick` | `merge-blocked`, `pr-dirty-trunk`, no `merged_at` | `pr-open`, no block |
| Clean, `EpicMerge` | `finished`, no block, `merged_at` set | `pr-open`, no `merged_at` |

## The one hour poll and claims

The same value is the scheduler's claim tick (`server/server.go:724`,
`server/sched/claim.go:35-53`). With one hour, the scheduler makes one pass at
start and after that only when a queue write kicks it.

This scenario does not need a claim: the test marks ticket 01 `done` itself and
queues nothing. So the long poll did no harm here. A later test on this setup
that waits for a claim with no queue kick would hang (from the source, not
probed).

## Results

| Variant | Runs | Result | Time per run |
| --- | --- | --- | --- |
| Rescan at the top of `syncTrunk` | 10 | pass | 1.0-1.3s |
| Same | 50 | pass | 1.2-2.1s |
| Same, while `./server/...` ran (load average about 12) | 30 | pass | 1.3-1.9s |
| No rescan | 10 | fail, both asserts | 1.0-1.5s |
| Rescan only on the block path | 3 | fail, the `merged_at` assert | 1.7-2.3s |
| Rescan only on the success path | 3 | fail, the block assert | 1.6-2.0s |
| No rescan, also reading the files | 1 | fail; disk has the block, then `merged_at` | 1.8s |

Not probed: only one of the two settings. From `server/index/watch.go`, either
one alone leaves a second way to refresh the index (the watch, or a 200ms poll),
which would make the red result depend on timing.

The `./server/...` run was only there to make load, and it was stopped after
about 17 minutes. `server/prflow` and `server/merge` passed in it, with the
rescan in place. It reported 3 failures in other packages:
`TestClaudeCollect_NewRootChildAndMoreCompleteCopy` (2, `server/limits/spendlimit`)
and `TestReplay_AfterARestartBetweenTheFailureAndTheAdd`
(`server/recovery/removedflows`). They were not investigated. That the probe
rescan did not cause them is an inference: `syncTrunk` serves merged pull
requests.

## Probe commands

All runs were in a throwaway worktree. None wrote to real gx state.

```bash
REPO=<a gx checkout>
WT=<scratch dir>/load-test-hangs-19
git -C "$REPO" worktree add -b research/load-test-hangs-19 "$WT" load-test-hangs-design
```

New file `server/prflow/zz_probe_test.go`:

```go
package prflow_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func probeRow(t *testing.T, f *rigs.PRFlow) wire.EpicListRow {
	t.Helper()
	list, err := f.H.Client.Reads.Epics(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range list.Epics {
		if row.Name == "epic-a" {
			return row
		}
	}
	t.Fatalf("no epic-a in %+v", list.Epics)
	return wire.EpicListRow{}
}

func TestProbe_TrunkBlockRowWithoutWatchOrPoll(t *testing.T) {
	began := time.Now()
	f := openRig(t, "", rigs.PRFlowOpts{Server: []func(*server.Config){func(c *server.Config) {
		c.DisableWatch = true
		c.PollInterval = time.Hour
	}}})
	openPR(f)
	f.StampPR(t, 5, prURL)
	f.Origin.SimulateSquashMerge("epic-a")
	clash := filepath.Join(f.Origin.Local, "epic-a.txt")
	if err := os.WriteFile(clash, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("PROBE rig ready after %s", time.Since(began))
	f.Tick(t)

	disk := tickets.LoadEpicAt(f.EpicDir())
	t.Logf("PROBE disk after tick: block %q", disk.MergeBlockKind)
	row := probeRow(t, f)
	t.Logf("PROBE after tick: state %q block %q merged_at %v", row.State, row.MergeBlockKind, row.MergedAt)
	if row.State != wire.EpicListMergeBlocked || row.MergeBlockKind != string(schema.PausePRDirtyTrunk) || !row.MergedAt.IsZero() {
		t.Errorf("row after tick: state %q block %q merged_at %v", row.State, row.MergeBlockKind, row.MergedAt)
	}
	if err := os.Remove(clash); err != nil {
		t.Fatal(err)
	}
	res, err := f.H.Client.Tickets.EpicMerge(context.Background(), "proj:epic-a")
	if err != nil || res.Refused {
		t.Fatalf("merge: %+v, %v", res, err)
	}
	disk = tickets.LoadEpicAt(f.EpicDir())
	t.Logf("PROBE disk after merge: block %q merged_at %v", disk.MergeBlockKind, disk.MergedAt)
	row = probeRow(t, f)
	t.Logf("PROBE after merge: state %q block %q merged_at %v", row.State, row.MergeBlockKind, row.MergedAt)
	if row.MergedAt.IsZero() || row.MergeBlockKind != "" {
		t.Errorf("row after merge: state %q block %q merged_at %v", row.State, row.MergeBlockKind, row.MergedAt)
	}
	t.Logf("PROBE done after %s", time.Since(began))
}
```

The rescan variants, in `server/merge/prtrunk.go`, `syncTrunk`:

```go
// fix: first line of the function
defer s.idx.Rescan()
// block path only: after s.pauseTrunkUpdate(root, e, p) inside `if p.kind != ""`
s.idx.Rescan()
// success path only: after s.stampAndDequeueMerged(root, e, repo, target, unlock)
s.idx.Rescan()
```

Runs, one per variant:

```bash
gx brief -C "$WT" go-test -v -count=10 -run '^TestProbe_' ./server/prflow   # fix, and no rescan
gx brief -C "$WT" go-test -v -count=3  -run '^TestProbe_' ./server/prflow   # each one-path variant
gx brief -C "$WT" go-test -v -count=1  -run '^TestProbe_' ./server/prflow   # no rescan, with the disk lines
gx brief -C "$WT" go-test -count=50 -run '^TestProbe_' ./server/prflow      # fix
```

Load run, with the fix (start the first in the background):

```bash
gx brief -C "$WT" go-test -count=2 ./server/...
gx brief -C "$WT" go-test -count=30 -run '^TestProbe_' ./server/prflow
```

Cleanup:

```bash
git -C "$WT" checkout -- server/merge/prtrunk.go
rm "$WT/server/prflow/zz_probe_test.go"
```

## Claims

All read at `3d577b1ef`.

| Claim | Proof |
| --- | --- |
| `PRFlowOpts.Server` can set both settings, after the harness defaults | `server/servertest/rigs/prflow.go` (`StartPRFlow`), `server/servertest/start.go:137-142` |
| `PollInterval` also sets the claim tick | `server/server.go:724`, `server/sched/claim.go:35-53` |
| With the watch off and a set poll, only the ticker and direct rescans refresh the index | `server/index/watch.go` (`KeepFresh`) |
| The test passes with the rescan | Results rows 1-3 |
| It fails without the rescan, in about 1-2s | Results row 4 |
| Each assert needs its own write's rescan | Results rows 5-6 |
| Without the rescan the disk is right and the row is stale | Results row 7 |
| The merge of a Trunk-blocked epic works with a stale index, because it loads from disk | `server/merge/epicmerge.go` (`LoadEpic`, `tickets.LoadResolved`), Results row 7 |
