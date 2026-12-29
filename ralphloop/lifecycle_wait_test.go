package ralphloop

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/tickets"
)

func TestClassifierResendDelay_EnvReplacesEveryDelay(t *testing.T) {
	for i, want := range classifierResendDelays {
		if got := classifierResendDelay(i); got != want {
			t.Errorf("delay %d = %s, want %s", i, got, want)
		}
	}
	t.Setenv(ClassifierResendDelayEnv, "5ms")
	for i := range classifierResendDelays {
		if got := classifierResendDelay(i); got != 5*time.Millisecond {
			t.Errorf("delay %d = %s, want 5ms", i, got)
		}
	}
}

// heldMergeLock takes the epic's merge lock and frees it when the test ends.
func heldMergeLock(t *testing.T, scratchDir string) string {
	t.Helper()
	lockDir := mustMergeLockDir(t, scratchDir, "epic")
	if err := merge.AcquireMergeLock(lockDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = merge.ReleaseMergeLock(lockDir) })
	return lockDir
}

func runEventsOf(t *testing.T, scratch, epic, typ string) []runlog.Event {
	t.Helper()
	evs, _, err := runlog.ReadEvents(scratch, epic)
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(evs, func(e runlog.Event) bool { return e.Type != typ })
}

// A held merge lock is routine; mergeBuilt retries instead of failing the finish.
func TestMergeBuilt_RetriesWhileMergeLockHeld(t *testing.T) {
	scratchDir := fixture.WriteEpic(t, "epic", map[string]string{
		"01-a.md": "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n# A\n",
	})
	lockDir := heldMergeLock(t, scratchDir)
	d, _, _ := fakes.FakeDeps()
	var sleeps int
	d.Sleep = func(time.Duration) {
		sleeps++
		if sleeps == 3 {
			_ = merge.ReleaseMergeLock(lockDir)
		}
	}
	p := iterationParams{FeatureBranch: "epic", ScratchDir: scratchDir, Gate: supervise.NewGate(), Sink: runlog.NoopEventSink{}}
	built := &builtAwaitingMergeError{job: mergeJob{ticket: tickets.Ticket{Identifier: "01"}}}

	err := mergeBuilt(d, p, built)
	if err != nil && strings.Contains(err.Error(), "merge deferred") {
		t.Fatalf("mergeBuilt gave up on a held lock: %v", err)
	}
	if sleeps != 3 {
		t.Errorf("retry sleeps = %d, want 3 (held 3 times, then the lock was free)", sleeps)
	}
}

// driveDeferredMerge drives the fixture ticket through FinishIteration with its
// merge deferred, calling onRetry(n) at the n-th merge retry sleep and returning
// the outcome and how many retry sleeps there were.
func driveDeferredMerge(t *testing.T, d deps.Deps, scratchDir, path string, onRetry func(n int)) (FinishOutcome, int) {
	t.Helper()
	retries := 0
	d.Sleep = func(dur time.Duration) {
		if dur == mergeDeferRetryInterval {
			retries++
			onRetry(retries)
		}
	}
	out := driveIteration(t, d, scratchDir, path, runlog.NoopEventSink{})
	return out, retries
}

// A held merge lock defers the merge without picking or failing the ticket; the
// merge happens once the lock frees.
func TestMergeBuilt_LockHeld_DefersThenMergesOnceReleased(t *testing.T) {
	t.Parallel()
	scratchDir, path := finishFixture(t)
	lockDir := heldMergeLock(t, scratchDir)
	d, _, _ := fakes.FakeDeps()
	picks := 0
	d.CherryPickRange = func(dir, fromExclusive, toInclusive string) error {
		picks++
		return nil
	}

	out, retries := driveDeferredMerge(t, d, scratchDir, path, func(n int) {
		if picks != 0 {
			t.Errorf("CherryPickRange calls = %d while the lock was held, want 0", picks)
		}
		if n == 3 {
			if err := merge.ReleaseMergeLock(lockDir); err != nil {
				t.Error(err)
			}
		}
	})

	if retries != 3 {
		t.Errorf("retry sleeps = %d, want 3 (held 3 times, then free)", retries)
	}
	if !out.Merged {
		t.Errorf("outcome = %+v, want merged", out)
	}
	if picks != 1 {
		t.Errorf("CherryPickRange calls = %d, want 1", picks)
	}
}

// With a merge marker, in-progress sequencer state is a person's pending
// conflict, so the merge defers and must not abort it.
func TestMergeBuilt_MergeMarkerPresent_SkipsStaleAbort(t *testing.T) {
	t.Parallel()
	scratchDir, path := finishFixture(t)
	lockDir := mustMergeLockDir(t, scratchDir, "epic")
	if err := merge.WriteMergeMarker(lockDir, merge.MergeMarker{Epic: "epic", Ticket: "01"}); err != nil {
		t.Fatal(err)
	}
	d, _, _ := fakes.FakeDeps()
	inProgress := true
	d.CherryPickInProgress = func(dir string) (bool, error) { return inProgress, nil }
	aborts := 0
	d.AbortCherryPick = func(dir string) error {
		aborts++
		return nil
	}

	out, retries := driveDeferredMerge(t, d, scratchDir, path, func(n int) {
		if aborts != 0 {
			t.Errorf("AbortCherryPick calls = %d with a marker, want 0", aborts)
		}
		if n == 3 {
			inProgress = false
			if err := merge.ClearMerge(lockDir); err != nil {
				t.Error(err)
			}
		}
	})

	if retries != 3 {
		t.Errorf("retry sleeps = %d, want 3 (deferred while the marker stood)", retries)
	}
	if !out.Merged {
		t.Errorf("outcome = %+v, want merged after the marker cleared", out)
	}
}

// A worktree that stays dirty past the cap pauses naming the files, not a holder.
func TestMergeBuilt_DirtyFeatureWorktreePausesNamingTheFiles(t *testing.T) {
	t.Parallel()
	scratchDir, path := finishFixture(t)
	d, _, _ := fakes.FakeDeps()
	d.UncommittedChanges = func(string) ([]git.Change, error) {
		return []git.Change{{Kind: git.ChangeModified, Path: "notes.md"}}, nil
	}

	driveDeferredMerge(t, d, scratchDir, path, func(int) {})

	deferred := runEventsOf(t, scratchDir, "epic", string(events.MergeDeferred))
	if len(deferred) != 1 || !strings.Contains(deferred[0].Reason, "uncommitted changes: notes.md") {
		t.Errorf("merge-deferred events = %+v, want one naming notes.md", deferred)
	}
	paused := runEventsOf(t, scratchDir, "epic", string(events.Paused))
	if len(paused) != 1 || paused[0].Kind != string(events.MergeConflict) {
		t.Fatalf("paused events = %+v, want one merge conflict", paused)
	}
	reason := paused[0].Reason
	if !strings.Contains(reason, "uncommitted changes: notes.md") || strings.Contains(reason, "holds the feature worktree") {
		t.Errorf("pause reason = %q, want the uncommitted files and no holder", reason)
	}
}

// Many retries under one contention episode log a single merge-deferred event.
func TestMergeBuilt_LockHeld_LogsDeferredOncePerEpisode(t *testing.T) {
	t.Parallel()
	scratchDir, path := finishFixture(t)
	lockDir := heldMergeLock(t, scratchDir)
	d, _, _ := fakes.FakeDeps()

	const holds = 20
	_, retries := driveDeferredMerge(t, d, scratchDir, path, func(n int) {
		if n == holds {
			if err := merge.ReleaseMergeLock(lockDir); err != nil {
				t.Error(err)
			}
		}
	})

	if retries != holds {
		t.Fatalf("retry sleeps = %d, want %d", retries, holds)
	}
	if n := len(runEventsOf(t, scratchDir, "epic", string(events.MergeDeferred))); n != 1 {
		t.Errorf("merge-deferred events = %d, want 1", n)
	}
}
