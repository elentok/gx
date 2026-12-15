package mergeflows_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/epicstamp"

	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
)

const settleTimeout = 10 * time.Second

// holdWorktreeLock takes ralph-loop's worktree lock until the returned func runs.
func holdWorktreeLock(t *testing.T) (release func()) {
	t.Helper()
	acquired, done, stop := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_ = worktree.WithWorktreeLock(func() error {
			close(acquired)
			<-stop
			return nil
		})
	}()
	<-acquired
	var once bool
	release = func() {
		if !once {
			once = true
			close(stop)
			<-done
		}
	}
	t.Cleanup(release)
	return release
}

func (f *schedFixture) settle(t *testing.T) {
	t.Helper()
	if !f.H.Server.WaitSettled(settleTimeout) {
		t.Fatal("background work never settled")
	}
}

// assertWorktreeRemoved checks the feature worktree is gone from disk and from
// git, and the epic branch survived.
func (f *schedFixture) assertWorktreeRemoved(t *testing.T) {
	t.Helper()
	wt := f.featureWorktree(t)
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("feature worktree still on disk (err %v)", err)
	}
	if list := f.Git(t, "worktree", "list"); strings.Contains(list, filepath.Base(wt)) {
		t.Errorf("git still lists the worktree:\n%s", list)
	}
	if strings.TrimSpace(f.Git(t, "branch", "--list", schedEpic)) == "" {
		t.Errorf("branch %s was deleted", schedEpic)
	}
}

func (f *schedFixture) serverLog(t *testing.T) string {
	t.Helper()
	log, err := os.ReadFile(server.LogPath(f.H.StateDir))
	if err != nil {
		t.Fatal(err)
	}
	return string(log)
}

// assertKeptLogged checks one "kept" log line names the epic, the path and a reason containing want.
func (f *schedFixture) assertKeptLogged(t *testing.T, want string) {
	t.Helper()
	for _, line := range strings.Split(f.serverLog(t), "\n") {
		if !strings.Contains(line, "kept merged epic's feature worktree") {
			continue
		}
		for _, part := range []string{schedEpic, f.featureWorktree(t), want} {
			if !strings.Contains(line, part) {
				t.Errorf("kept line lacks %q:\n%s", part, line)
			}
		}
		return
	}
	t.Errorf("no kept line in the log:\n%s", f.serverLog(t))
}

// stampMergedByHand stamps merged_at on the epic as a merge would, without
// starting any removal.
func (f *schedFixture) stampMergedByHand(t *testing.T) {
	t.Helper()
	fields := map[string]any{"merged_at": time.Now().UTC()}
	if err := epicstamp.StampEpicFields(filepath.Join(f.Store, "proj", schedEpic), fields); err != nil {
		t.Fatal(err)
	}
}

// Large: the auto fast-forward merge could leave the feature worktree behind or delete the branch, which needs a real worktree and a real merge.
func TestWorktreeRemoval_FastForwardMergeRemovesTheWorktreeAndKeepsTheBranch(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	f.AssertStamps(t, true)

	f.settle(t)
	f.assertWorktreeRemoved(t)
}

// Large: an epic with nothing to merge could leave its feature worktree behind, which needs a real worktree.
func TestWorktreeRemoval_NothingToMergeRemovesTheWorktree(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(f *schedFixture, _ *servertest.Turn, id string) {
		f.FinishCommitless(t, id)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	f.AssertStamps(t, true)

	f.settle(t)
	f.assertWorktreeRemoved(t)
}

func TestWorktreeRemoval_HandMergeRemovesTheWorktree(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	commitOnBranch(t, repo, "blocker")
	writeCompleteEpic(t, store, "blocker")
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	wt := filepath.Join(h.Server.WorktreeDir("proj"), "blocker")
	runGitIn(t, repo, "worktree", "add", "-q", wt, "blocker")

	runGitIn(t, repo, "merge", "-q", "--ff-only", "blocker")

	waitUntil(t, "the worktree to be removed", func() bool {
		_, err := os.Stat(wt)
		return os.IsNotExist(err)
	})
	f := servertest.SchedFixture{Repo: repo}
	if strings.TrimSpace(f.Git(t, "branch", "--list", "blocker")) == "" {
		t.Error("branch blocker was deleted")
	}
}

// Large: a merge could delete a worktree that holds an untracked file, which needs a real worktree and a real merge.
func TestWorktreeRemoval_UntrackedFileKeepsTheWorktreeAndLogsWhy(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	testutil.WriteFile(t, f.featureWorktree(t), "scratch.txt", "keep me")

	if res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v, want a direct merge", res, err)
	}

	f.settle(t)
	f.assertFeatureKept(t, "the merge")
	f.assertKeptLogged(t, "untracked")
}

// Large: the removal could delete the worktree of a root still queued, which needs a real paused root and a real worktree.
func TestWorktreeRemoval_QueuedRootKeepsTheWorktree(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(f *schedFixture, p *servertest.Turn, id string) {
		commitWork(t, p, id)
		testutil.WriteFile(t, f.Repo, id+".txt", "local")
	})
	f.PauseRoot(t)
	f.AssertRootQueued(t)
	f.stampMergedByHand(t)

	f.H.Server.Reconciler().RemoveMergedWorktreeSettled("proj", schedEpic)

	f.settle(t)
	f.assertFeatureKept(t, "the removal")
	f.assertKeptLogged(t, "queued")
}

// Large: the removal could delete the worktree of an epic that still has an open ticket, which needs a real worktree.
func TestWorktreeRemoval_OpenTicketKeepsTheWorktree(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	servertest.WriteTicketWith(t, f.Store, "proj", schedEpic, "02", "late", servertest.TicketOpts{})
	f.stampMergedByHand(t)

	f.H.Server.Reconciler().RemoveMergedWorktreeSettled("proj", schedEpic)

	f.settle(t)
	f.assertFeatureKept(t, "the removal")
	f.assertKeptLogged(t, "02")
}

func TestWorktreeRemoval_OneOffsRootKeepsItsWorktree(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	wt := filepath.Join(f.H.Server.WorktreeDir("proj"), queue.OneOffsEpic)
	f.Git(t, "branch", "oneoffs-branch")
	f.Git(t, "worktree", "add", "-q", wt, "oneoffs-branch")

	f.H.Server.Reconciler().RemoveMergedWorktreeSettled("proj", queue.OneOffsEpic)

	f.settle(t)
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("one-offs worktree gone: %v", err)
	}
}

// Large: a completed epic that is not merged could lose its worktree, which needs a real worktree.
func TestWorktreeRemoval_CompletedUnmergedEpicKeepsItsWorktree(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)

	f.settle(t)
	f.assertFeatureKept(t, "completion without a merge")
}

// Serial: holds ralphloop's process-wide worktree lock, which would stall
// every parallel test that merges or prepares an iteration.
// Large: the removal could race the merge and delete the worktree while the lock is held, which needs the real worktree lock and a real merge.
func TestWorktreeRemoval_WaitsForTheWorktreeLockAfterTheMergeDequeuedTheRoot(t *testing.T) {
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	release := holdWorktreeLock(t)

	if res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v, want a direct merge", res, err)
	}
	if f.rootQueued(t) {
		t.Error("root still queued after the merge returned")
	}
	f.assertFeatureKept(t, "the merge, while the worktree lock was held")

	release()
	f.settle(t)
	f.assertWorktreeRemoved(t)
}
