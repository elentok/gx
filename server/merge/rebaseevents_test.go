package merge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
)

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
	waitUntil(t, "rebase_state failed", func() bool {
		b, _ := os.ReadFile(c.epicFile)
		return strings.Contains(string(b), "rebase_state: failed")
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

func TestRebaseEvents_EachHelperAppendsOneEventOfItsType(t *testing.T) {
	pdir := t.TempDir()
	if err := os.Mkdir(filepath.Join(pdir, "e"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		typ, ticket, reason, outcome string
		write                        func() error
	}{
		{"rebase-started", "", "", "", func() error { return merge.RebaseStarted(pdir, "e") }},
		{"rebase-step", "", "fetch", "", func() error { return merge.RebaseStep(pdir, "e", "fetch") }},
		{"rebase-conflict", "", "s1: a.go, b.go", "", func() error { return merge.RebaseConflictStarted(pdir, "e", "s1", "a.go, b.go") }},
		{"rebase-conflict", "", "s1: a.go, b.go", "resolved", func() error { return merge.RebaseConflictEnded(pdir, "e", "s1", "a.go, b.go", "resolved") }},
		{"rebase-ticket-old-base", "03", "boom", "", func() error { return merge.RebaseTicketOldBase(pdir, "e", "03", "boom") }},
		{"rebase-finished", "", "", "", func() error { return merge.RebaseFinished(pdir, "e") }},
		{"rebase-failed", "", "s2: boom", "", func() error { return merge.RebaseFailed(pdir, "e", "s2", "boom") }},
		{"rebase-push-refused", "", "non-fast-forward", "", func() error { return merge.RebasePushRefused(pdir, "e", "non-fast-forward") }},
		{"rebase-abandoned", "", "", "", func() error { return merge.RebaseAbandoned(pdir, "e") }},
	}
	for _, s := range steps {
		if err := s.write(); err != nil {
			t.Fatalf("%s: %v", s.typ, err)
		}
	}
	log, _, err := runlog.ReadEvents(pdir, "e")
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != len(steps) {
		t.Fatalf("got %d events, want %d", len(log), len(steps))
	}
	for i, s := range steps {
		ev := log[i]
		if ev.Type != s.typ || ev.Ticket != s.ticket || ev.Reason != s.reason || ev.Outcome != s.outcome {
			t.Errorf("event %d = {%s %q %q %q}, want {%s %q %q %q}", i, ev.Type, ev.Ticket, ev.Reason, ev.Outcome, s.typ, s.ticket, s.reason, s.outcome)
		}
	}
}
