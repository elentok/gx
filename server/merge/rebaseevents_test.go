package merge_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

func (r *rebaseRig) detail(t *testing.T) wire.EpicDetail {
	d, err := r.h.Client.Reads.EpicDetail(t.Context(), "proj:epic-a")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (r *rebaseRig) assertPanel(t *testing.T, d wire.EpicDetail, status, label string) {
	t.Helper()
	if p := d.RebasePanel; p == nil || p.Status != status {
		t.Errorf("panel = %+v, want status %q", p, status)
	}
	for _, row := range d.Rows {
		if row.RebaseLabel != label {
			t.Errorf("row %s label = %q, want %q", row.Address, row.RebaseLabel, label)
		}
	}
}

// assertLastStep waits, as the push flag shows only once the epic is rescanned.
func (r *rebaseRig) assertLastStep(t *testing.T, title string) {
	t.Helper()
	servertest.WaitUntil(t, "the last rebase to end "+title, func() bool {
		p := r.detail(t).RebasePanel
		return p != nil && p.Title == "Last rebase on main" && p.Steps[len(p.Steps)-1].Title == title
	})
}

type crashedRebase struct {
	lockDir, feature, ticketWt, epicFile, pdir string
	ticketTip, featureBefore, featureAfter     string
}

// startCrashedRebase stages a server that died during a rebase: the epic is
// rebasing, the feature branch holds its WIP commit, and the marker (when
// withMarker) names the tips from before the rebase moved anything.
func startCrashedRebase(t *testing.T, withMarker bool, opts ...func(*server.Config)) (*servertest.Harness, crashedRebase) {
	t.Helper()
	h, store, repo, lockDir := startCrashedMerge(t, opts...)
	ticketWt, _ := leaveIteration(t, h, store, repo, "pty")
	c := crashedRebase{lockDir: lockDir, ticketWt: ticketWt, feature: filepath.Join(filepath.Dir(ticketWt), "epic-a"),
		pdir: filepath.Join(store, "proj"), epicFile: filepath.Join(store, "proj", "epic-a", "ticket.md")}
	c.ticketTip = gitOut(t, ticketWt, "rev-parse", "HEAD")
	c.featureBefore = gitOut(t, c.feature, "rev-parse", "HEAD")
	testutil.WriteFile(t, c.feature, "edits.txt", "agent edits")
	if err := history.MakeWipCommit(c.feature); err != nil {
		t.Fatal(err)
	}
	c.featureAfter = gitOut(t, c.feature, "rev-parse", "HEAD")
	if withMarker {
		m := rlmerge.RebaseMarker{Epic: "epic-a", TicketTips: map[string]string{"01": c.ticketTip}, FeatureTipBefore: c.featureBefore, FeatureTipAfter: c.featureAfter}
		if err := rlmerge.WriteRebaseMarker(lockDir, m); err != nil {
			t.Fatal(err)
		}
	}
	testutil.WriteFile(t, filepath.Dir(c.epicFile), "ticket.md", "---\nstatus: open\nrebase_state: rebasing\nrebase_reason: Rebasing on main\n---\n")
	return h, c
}

func (c crashedRebase) settle(t *testing.T, h *servertest.Harness) {
	t.Helper()
	h.Restart(t)
	// Releasing the lock is the recovery's last step, after the state write.
	waitUntil(t, "rebase_state failed and the lock released", func() bool {
		b, _ := os.ReadFile(c.epicFile)
		owner, err := rlmerge.OrphanMergeLock(c.lockDir)
		return strings.Contains(string(b), "rebase_state: failed") && err == nil && owner == nil
	})
	log, _, err := runlog.ReadEvents(c.pdir, "epic-a")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range log {
		if e.Type == "rebase-failed" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("rebase-failed events = %d, want 1", n)
	}
	if m, err := rlmerge.ReadRebaseMarker(c.lockDir); err != nil || m != nil {
		t.Errorf("marker = %v, err = %v, want it removed", m, err)
	}
	if owner, err := rlmerge.OrphanMergeLock(c.lockDir); err != nil || owner != nil {
		t.Errorf("lock owner = %v, err = %v, want the lock released", owner, err)
	}
}

func TestRebaseRecovery_MarkerRestoresEveryBranchAndUndoesTheWip(t *testing.T) {
	t.Parallel()
	h, c := startCrashedRebase(t, true)
	runGitIn(t, c.ticketWt, "commit", "-q", "--allow-empty", "-m", "moved by the rebase")
	runGitIn(t, c.feature, "commit", "-q", "--allow-empty", "-m", "moved by the rebase")

	c.settle(t, h)

	if got := gitOut(t, c.ticketWt, "rev-parse", "HEAD"); got != c.ticketTip {
		t.Errorf("ticket tip = %s, want %s", got, c.ticketTip)
	}
	if got := gitOut(t, c.feature, "rev-parse", "HEAD"); got != c.featureBefore {
		t.Errorf("feature tip = %s, want %s (the WIP undone)", got, c.featureBefore)
	}
	if got := gitOut(t, c.feature, "status", "--porcelain"); !strings.Contains(got, "edits.txt") {
		t.Errorf("feature status = %q, want the agent edits back", got)
	}
}

func TestRebaseRecovery_NotifiesTheFailureOnce(t *testing.T) {
	t.Parallel()
	opt, count := chatRecorder(t)
	h, c := startCrashedRebase(t, true, opt)

	c.settle(t, h)

	if got := waitForChat(count, rebaseFailedText); got != 1 {
		t.Errorf("%q sent %d times, want once", rebaseFailedText, got)
	}
}

func TestRebaseRecovery_NoMarkerChangesNoBranch(t *testing.T) {
	t.Parallel()
	h, c := startCrashedRebase(t, false)

	c.settle(t, h)

	if got := gitOut(t, c.feature, "rev-parse", "HEAD"); got != c.featureAfter {
		t.Errorf("feature tip = %s, want %s untouched", got, c.featureAfter)
	}
	if got := gitOut(t, c.ticketWt, "rev-parse", "HEAD"); got != c.ticketTip {
		t.Errorf("ticket tip = %s, want %s untouched", got, c.ticketTip)
	}
}

func TestRebaseRecovery_HalfDoneRebaseIsAbortedBeforeTheRestore(t *testing.T) {
	t.Parallel()
	h, c := startCrashedRebase(t, true)
	// A conflicting rebase stopped in the feature worktree: replay the WIP
	// commit onto a side branch that changed the same file.
	runGitIn(t, c.feature, "checkout", "-q", "-b", "side", c.featureBefore)
	testutil.WriteFile(t, c.feature, "edits.txt", "side")
	testutil.CommitAll(t, c.feature, "side")
	runGitIn(t, c.feature, "checkout", "-q", "epic-a")
	if out, err := git.RebaseOnto(c.feature, "side", c.featureBefore); err == nil {
		t.Fatalf("rebase did not conflict: %s", out)
	}
	if rebasing, _ := history.RebaseInProgress(c.feature); !rebasing {
		t.Fatal("fixture has no rebase in progress")
	}

	c.settle(t, h)

	if rebasing, _ := history.RebaseInProgress(c.feature); rebasing {
		t.Error("a rebase is still in progress in the feature worktree")
	}
	if got := gitOut(t, c.feature, "rev-parse", "HEAD"); got != c.featureBefore {
		t.Errorf("feature tip = %s, want %s", got, c.featureBefore)
	}
}

// conflictOutcomes are the outcomes of the run log's ended conflicts.
func (r *rebaseRig) conflictOutcomes(t *testing.T) []string {
	t.Helper()
	var outcomes []string
	for _, e := range r.log(t) {
		if e.Type == "rebase-conflict" && e.Outcome != "" {
			outcomes = append(outcomes, e.Outcome)
		}
	}
	return outcomes
}

func TestWeb_EpicRebaseConflictTheAgentLeavesIsLoggedFailed(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{dirtyFeature: true})
	merge.SetRebaseHooks(r.h.Server.Merger(), merge.RebaseHooks{ResolveFeature: func(string) error { return nil }})

	if _, err := r.rebase(t); err != nil {
		t.Fatal(err)
	}

	if got := r.conflictOutcomes(t); !slices.Equal(got, []string{"failed"}) {
		t.Errorf("conflict outcomes = %v, want one failed", got)
	}
	if md := r.epicMD(t); !strings.Contains(md, "rebase_state: failed") {
		t.Errorf("epic has no failed state:\n%s", md)
	}
	if got := gitOut(t, r.feature, "rev-parse", "HEAD"); got != r.featureBefore {
		t.Errorf("feature at %s, want %s", got, r.featureBefore)
	}
	r.assertUnmoved(t, r.wt1, r.tip1)
	r.assertUnmoved(t, r.wt2, r.tip2)
}

// ticketSteps are the tickets the run log's "tickets" rebase-step events name.
func (r *rebaseRig) ticketSteps(t *testing.T) []string {
	t.Helper()
	evs, _, err := runlog.ReadEvents(r.pdir, "epic-a")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range evs {
		if e.Type == "rebase-step" && e.Reason == "tickets" && e.Ticket != "" {
			ids = append(ids, e.Ticket)
		}
	}
	return ids
}

func TestWeb_EpicRebaseProgressNamesTheMovingTicketBranches(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		firstDone         bool
		branches, rebased []string
	}{
		"both move":   {branches: []string{"01", "02"}, rebased: []string{"01"}},
		"first waits": {firstDone: true, branches: []string{"02"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startRebaseRig(t, rebaseRigOpts{ticketConflict: true, firstDone: tc.firstDone})
			var p merge.RebaseProgress
			merge.SetRebaseHooks(r.h.Server.Merger(), merge.RebaseHooks{ResolveTicket: func(string, string) error {
				p, _ = merge.RebaseProgressOf(r.h.Server.Merger(), queue.RootRef{Project: "proj", Epic: "epic-a"})
				return errors.New("cannot resolve")
			}})

			if _, err := r.rebase(t); err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(p.Branches, tc.branches) || p.TicketsTotal != len(tc.branches) {
				t.Errorf("branches = %v of %d, want %v", p.Branches, p.TicketsTotal, tc.branches)
			}
			if p.CurrentTicket != "02" || !slices.Equal(p.Rebased, tc.rebased) || p.TicketsDone != len(tc.rebased) {
				t.Errorf("current %q, rebased %v, done %d; want 02 and %v", p.CurrentTicket, p.Rebased, p.TicketsDone, tc.rebased)
			}
			if got := r.ticketSteps(t); !slices.Equal(got, tc.rebased) {
				t.Errorf("ticket rebase-step events = %v, want %v", got, tc.rebased)
			}
		})
	}
}

func TestWeb_EpicRebaseLogsAStepForAnAlreadyRebasedTicket(t *testing.T) {
	t.Parallel()
	r := startRebaseRig(t, rebaseRigOpts{})
	for range 2 {
		if res, err := r.rebase(t); err != nil || res.Refused {
			t.Fatalf("res = %+v, err %v", res, err)
		}
	}

	if got, want := r.ticketSteps(t), []string{"01", "02", "01", "02"}; !slices.Equal(got, want) {
		t.Errorf("ticket rebase-step events = %v, want %v", got, want)
	}
}
