package runs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/server/sched/rebasenote"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

const rebaseAddr = "proj:epic-a/01"

func rebaseFixture(t *testing.T) (*Stopper, TrackedRun, *runnerfake.Runner, *int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "01-x.md")
	if err := os.WriteFile(path, []byte("---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\n# T\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := runnerfake.NewRunner()
	sess, err := fake.Start(agentrunner.StartOptions{Label: "iter-01"})
	if err != nil {
		t.Fatal(err)
	}
	reg, _, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := TrackedRun{TicketPath: path}
	tr.Address, tr.Session = rebaseAddr, sess
	reg.Put(tr)
	paused := 0
	s := &Stopper{
		Registry:   reg,
		RunnerOf:   func(Run) (agentrunner.Runner, error) { return fake, nil },
		ProjectDir: func(string) (string, error) { return t.TempDir(), nil },
		PauseTicket: func(string, tickets.Address, string, events.Kind, string, Run) error {
			paused++
			return nil
		},
	}
	return s, tr, fake, &paused
}

// Seams 1 and 2: the session is saved once, the ticket is open, nothing paused,
// and the run's own settle skips its pause.
func TestStopForRebase_SavesSessionOnceReopensAndNeverPauses(t *testing.T) {
	t.Parallel()
	s, tr, _, paused := rebaseFixture(t)

	for range 2 {
		if err := s.StopForRebase(tr); err != nil {
			t.Fatal(err)
		}
	}
	stopping, err := s.SettleStop(tr)
	if err != nil || !stopping {
		t.Fatalf("SettleStop = %v, %v, want stopping with no error", stopping, err)
	}

	got, err := schema.ParseTicket(tr.TicketPath)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != schema.StatusOpen || len(got.SessionIDs) != 1 {
		t.Errorf("status %q, session ids %v, want open with one id", got.Status, got.SessionIDs)
	}
	if *paused != 0 {
		t.Errorf("PauseTicket ran %d times, want none", *paused)
	}
}

func TestStopForRebase_WritesStopMarker(t *testing.T) {
	t.Parallel()
	s, tr, _, _ := rebaseFixture(t)
	store := t.TempDir()
	s.ProjectDir = func(string) (string, error) { return store, nil }
	if err := s.StopForRebase(tr); err != nil {
		t.Fatal(err)
	}
	if !rebasenote.HasStopped(store, tickets.Address{Project: "proj", Epic: "epic-a", ID: "01"}) {
		t.Error("stop marker missing after StopForRebase")
	}
}

func wipRepo(t *testing.T) string { t.Helper(); return testutil.TempRepo(t) }

// Seams 3 and 4: a dirty and a clean branch each end on a WIP commit; the
// commit contents are covered by history's own WIP tests.
func TestWipTicketBranch_DirtyAndCleanBranchesEndOnWip(t *testing.T) {
	t.Parallel()
	dirty, clean := wipRepo(t), wipRepo(t)
	testutil.WriteFile(t, dirty, "a.txt", "x\n")
	for _, dir := range []string{dirty, clean} {
		if err := WipTicketBranch(dir); err != nil {
			t.Fatal(err)
		}
		if wip, err := history.TipIsWip(dir); err != nil || !wip {
			t.Errorf("TipIsWip(%s) = %v, %v, want true", dir, wip, err)
		}
	}
}

// Seam 5: the feature-branch commit needs the lock and no cherry-pick.
func TestWipFeatureBranch_NeedsLockAndNoCherryPick(t *testing.T) {
	t.Parallel()
	dir := wipRepo(t)
	if err := WipFeatureBranch(dir, false); !errors.Is(err, ErrLockNotHeld) {
		t.Errorf("without the lock err = %v, want ErrLockNotHeld", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "CHERRY_PICK_HEAD"), []byte(strings.Repeat("a", 40)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WipFeatureBranch(dir, true); !errors.Is(err, ErrCherryPickInProgress) {
		t.Errorf("mid cherry-pick err = %v, want ErrCherryPickInProgress", err)
	}
	if err := os.Remove(filepath.Join(dir, ".git", "CHERRY_PICK_HEAD")); err != nil {
		t.Fatal(err)
	}
	if err := WipFeatureBranch(dir, true); err != nil {
		t.Errorf("with the lock and no cherry-pick: %v", err)
	}
}
