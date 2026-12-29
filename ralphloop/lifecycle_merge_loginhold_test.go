package ralphloop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// loggedOutLogin blocks until release; with reported set, only after a report.
type loggedOutLogin struct {
	released, stopped chan struct{}
	reported          chan struct{}
}

func (l loggedOutLogin) ReportAgentError(claudeauth.AgentError) bool {
	select {
	case l.reported <- struct{}{}:
		return true
	default:
		return false
	}
}

func (l loggedOutLogin) Snapshot() claudeauth.Snapshot {
	select {
	case <-l.released:
		return claudeauth.Snapshot{Releases: 1}
	default:
		return claudeauth.Snapshot{State: claudeauth.StateLoggedOut, Blocking: l.reported == nil || len(l.reported) > 0}
	}
}

func (l loggedOutLogin) Changed() <-chan struct{} { return l.released }
func (l loggedOutLogin) Done() <-chan struct{}    { return l.stopped }

// No test request succeeds here, so no retry delay starts.
func (l loggedOutLogin) After(time.Duration) (<-chan struct{}, func()) { return nil, func() {} }
func (l loggedOutLogin) Now() time.Time                                { return time.Time{} }
func (l loggedOutLogin) RetryDelays() []time.Duration                  { return nil }

func TestMergeBuilt_LoginHoldOfTheLockHolderDoesNotUseUpTheDeferCap(t *testing.T) {
	t.Parallel()
	const holdWait = 10 * time.Second
	capRetries := int(mergeDeferCap / mergeDeferRetryInterval)

	// The holder's conflict resolver stops on a login error under the lock.
	holder, hp, hbuilt, ticketPath := serverMergeFixture(t)
	picked := false
	holder.CherryPickRange = func(string, string, string) error { picked = true; return &fakeConflictErr{} }
	holder.CherryPickInProgress = func(string) (bool, error) { return picked, nil }
	// One report only: the turn that "continue" starts ends without an error.
	login := loggedOutLogin{released: make(chan struct{}), stopped: make(chan struct{}), reported: make(chan struct{}, 1)}
	holder.ClaudeLogin, holder.GuardPoll, holder.Now = login, time.Millisecond, time.Now
	holder.Runner.(fakes.RecordingRunner).SetTurnError(worktree.ConflictLabel("01a"),
		claudeauth.NewAgentError("t.jsonl", "line-1", "authentication_failed", "", 401, time.Time{}))
	held := make(chan struct{}, 1)
	hp.onLoginHold = func(h *claudeauth.LoginHold) {
		if h != nil {
			held <- struct{}{}
		}
	}
	var holderErr error
	holderDone := make(chan struct{})
	go func() {
		defer close(holderDone)
		holderErr = mergeBuilt(holder, hp, hbuilt)
	}()
	t.Cleanup(func() {
		close(login.stopped)
		<-holderDone
	})
	select {
	case <-held:
	case <-holderDone:
		t.Fatalf("holder ended without a Login hold: %v", holderErr)
	case <-time.After(holdWait):
		t.Fatal("no Login hold")
	}

	waiterPath := filepath.Join(filepath.Dir(ticketPath), "02-b.md")
	if err := os.WriteFile(waiterPath, []byte("---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	epics, err := tickets.Load(hp.ScratchDir)
	if err != nil {
		t.Fatalf("tickets.Load: %v", err)
	}
	wp := hp
	wp.onLoginHold = nil
	for _, tk := range epics[0].Tickets {
		if tk.Identifier == "02" {
			wp.Ticket = tk
		}
	}
	wbuilt := &builtAwaitingMergeError{job: mergeJob{
		ticket: wp.Ticket, base: "base", branch: worktree.IterationBranch("epic", "02"), path: worktree.IterationWorktreePath("/fake/worktrees", "epic", "02"),
	}}
	waiter, _, _ := fakes.FakeDeps()
	retries := 0
	waiter.Sleep = func(time.Duration) {
		retries++
		if retries != capRetries+1 {
			return
		}
		close(login.released)
		select {
		case <-holderDone:
		case <-time.After(holdWait):
			t.Error("holder did not finish after the release")
		}
	}

	if err := mergeBuilt(waiter, wp, wbuilt); err != nil {
		t.Fatalf("waiter mergeBuilt() after %d retries error = %v", retries, err)
	}
	if retries != capRetries+1 {
		t.Errorf("retries = %d, want %d", retries, capRetries+1)
	}
}

func TestMergeBuilt_HeldMergeLockUsesUpTheDeferCapOnlyWhileTheLoginWorks(t *testing.T) {
	t.Parallel()
	d, p, built, ticketPath := serverMergeFixture(t)
	lockDir, err := mergeLockDirFor(d, p.ScratchDir, p.FeatureBranch)
	if err != nil {
		t.Fatal(err)
	}
	if err := merge.AcquireMergeLockFor(lockDir, "epic", "99"); err != nil {
		t.Fatal(err)
	}
	capRetries, retries := int(mergeDeferCap/mergeDeferRetryInterval), 0
	login := loggedOutLogin{released: make(chan struct{})}
	d.ClaudeLogin = login
	d.Sleep = func(time.Duration) {
		if retries++; retries == capRetries+1 {
			close(login.released)
		}
	}

	if err = mergeBuilt(d, p, built); err != nil {
		t.Errorf("mergeBuilt() error = %v, want the waiting ticket paused", err)
	}
	if want := 2 * capRetries; retries != want {
		t.Errorf("retries = %d, want %d", retries, want)
	}
	assertCapPause(t, ticketPath, "99", built.job.branch)
}

// assertCapPause checks the ticket is paused as a merge conflict, naming holder
// and saying its iteration branch is intact.
func assertCapPause(t *testing.T, ticketPath, holder, branch string) {
	t.Helper()
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	fakes.AssertRawPaused(t, string(raw), schema.PauseClassRepair, schema.PauseMergeConflict)
	for _, want := range []string{holder, branch + " is intact", "Use Merge again"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("ticket lacks %q:\n%s", want, raw)
		}
	}
}

// A person's conflicted `gx server tickets merge` leaves a marker and usually
// keeps the lock too; either way the pause must send the person to that merge.
func TestMergeBuilt_CapPauseNamesThePendingMergeConflict(t *testing.T) {
	t.Parallel()
	for name, lockHeld := range map[string]bool{"lock held": true, "lock free": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, p, built, ticketPath := serverMergeFixture(t)
			lockDir, err := mergeLockDirFor(d, p.ScratchDir, p.FeatureBranch)
			if err != nil {
				t.Fatal(err)
			}
			if err := merge.WriteMergeMarker(lockDir, merge.MergeMarker{Epic: "epic", Ticket: "99"}); err != nil {
				t.Fatal(err)
			}
			if lockHeld {
				if err := merge.AcquireMergeLockFor(lockDir, "epic", "99"); err != nil {
					t.Fatal(err)
				}
			} else {
				d.CherryPickInProgress = func(string) (bool, error) { return true, nil }
			}
			aborted := false
			d.AbortCherryPick = func(string) error { aborted = true; return nil }
			d.Sleep = func(time.Duration) {}

			if err := mergeBuilt(d, p, built); err != nil {
				t.Fatalf("mergeBuilt() error = %v, want the waiting ticket paused", err)
			}

			addr := tickets.Address{Project: tickets.ProjectName(p.ScratchDir), Epic: "epic", ID: "99"}.String()
			assertCapPause(t, ticketPath, "a person's pending merge conflict on "+addr, built.job.branch)
			raw, err := os.ReadFile(ticketPath)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{lockDir, "merge " + addr + " --continue", "merge " + addr + " --abort"} {
				if !strings.Contains(string(raw), want) {
					t.Errorf("ticket lacks %q:\n%s", want, raw)
				}
			}
			for _, unwanted := range []string{"pid ", "another ticket"} {
				if strings.Contains(string(raw), unwanted) {
					t.Errorf("ticket has %q:\n%s", unwanted, raw)
				}
			}
			if aborted {
				t.Error("the person's pick was aborted")
			}
		})
	}
}

func TestMergeBuilt_UnreadableMergeMarkerKeepsTheLockHolder(t *testing.T) {
	t.Parallel()
	d, p, built, ticketPath := serverMergeFixture(t)
	lockDir, err := mergeLockDirFor(d, p.ScratchDir, p.FeatureBranch)
	if err != nil {
		t.Fatal(err)
	}
	if err := merge.AcquireMergeLockFor(lockDir, "epic", "99"); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, lockDir, "land.marker.json", "not json")
	d.Sleep = func(time.Duration) {}
	// Otherwise the merge attempt itself fails on the marker, before the cap.
	d.CherryPickInProgress = func(string) (bool, error) { return false, errors.New("no git") }

	if err := mergeBuilt(d, p, built); err != nil {
		t.Fatalf("mergeBuilt() error = %v, want the waiting ticket paused", err)
	}

	assertCapPause(t, ticketPath, "(epic/99) holds the feature worktree", built.job.branch)
}

func TestMergeBuilt_SiblingResolverUsesUpTheDeferCapAndPausesNamingItsParent(t *testing.T) {
	t.Parallel()
	d, p, built, ticketPath := serverMergeFixture(t)
	issues := filepath.Dir(ticketPath)
	for name, body := range map[string]string{
		"02-b.md":                    "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# B\n",
		"02a-conflict-resolution.md": "---\nid: \"02a\"\nstatus: claimed\ntype: conflict-resolution\nparent: \"02\"\n---\n# R\n",
	} {
		if err := os.WriteFile(filepath.Join(issues, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d.CherryPickInProgress = func(string) (bool, error) { return true, nil }
	aborted := false
	d.AbortCherryPick = func(string) error { aborted = true; return nil }
	capRetries, retries := int(mergeDeferCap/mergeDeferRetryInterval), 0
	d.Sleep = func(time.Duration) { retries++ }

	if err := mergeBuilt(d, p, built); err != nil {
		t.Errorf("mergeBuilt() error = %v, want the waiting ticket paused", err)
	}
	if retries != capRetries {
		t.Errorf("retries = %d, want %d", retries, capRetries)
	}
	if aborted {
		t.Error("the sibling's pick was aborted")
	}
	assertCapPause(t, ticketPath, "02 holds the feature worktree", built.job.branch)
}
