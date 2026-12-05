package runs

import (
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
)

func TestRunRegistry_LoginHoldMarkSetsClearsAndReportsChange(t *testing.T) {
	t.Parallel()
	r, _, err := Open(t.TempDir(), slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	const addr = "p:e/01"
	r.runs[addr] = TrackedRun{Run: Run{Address: addr}}
	hold := claudeauth.LoginHold{Error: "authentication_failed", Status: 401, Since: time.Now()}
	held := func() *claudeauth.LoginHold {
		run, _ := r.Tracked(addr)
		return run.LoginHold
	}
	mark := func(what, address string, h *claudeauth.LoginHold, changed bool) {
		t.Helper()
		if got := MarkLoginHold(r, address, h); got != changed {
			t.Errorf("%s: changed = %v, want %v", what, got, changed)
		}
	}

	mark("set", addr, &hold, true)
	if got := held(); got == nil || *got != hold {
		t.Fatalf("hold = %+v, want %+v", got, hold)
	}
	same := hold
	mark("same hold again", addr, &same, false)
	other := hold
	other.Status = 403
	mark("another error", addr, &other, true)
	mark("clear", addr, nil, true)
	if got := held(); got != nil {
		t.Errorf("hold after clear = %+v, want none", got)
	}
	mark("clear again", addr, nil, false)
	mark("untracked run", "p:e/02", &hold, false)
}

const holdGrace = 10 * time.Minute

func holdSince(r *Registry, address string, since time.Time) {
	MarkLoginHold(r, address, &claudeauth.LoginHold{Error: "authentication_failed", Since: since})
}

func released(t *testing.T, r *Registry, addresses ...string) (out []bool) {
	t.Helper()
	for _, a := range addresses {
		run, ok := r.Tracked(a)
		if !ok {
			t.Fatalf("no run %s", a)
		}
		out = append(out, run.SlotReleased)
	}
	return out
}

func TestRunRegistry_LoginHoldReleasesAfterGraceOldestFirstUnderOneCap(t *testing.T) {
	t.Parallel()
	// 01 waits for an answer; 02 to 04 are held.
	r, now := waitingRegistry(t, 30*time.Minute, 0, 0, 0)
	const answer, old, young, fresh = "proj:epic-a/01", "proj:epic-a/02", "proj:epic-a/03", "proj:epic-a/04"
	for _, a := range []string{old, young, fresh} {
		r.ClearWaiting(a)
	}
	holdSince(r, old, now.Add(-time.Hour))
	holdSince(r, young, now.Add(-20*time.Minute))
	holdSince(r, fresh, now.Add(-time.Minute))

	if got := r.ReleaseWaiting(now, holdGrace, 2); got != 2 {
		t.Fatalf("released = %d, want 2", got)
	}
	if got, want := released(t, r, answer, old, young, fresh), []bool{true, true, false, false}; !slices.Equal(got, want) {
		t.Errorf("released = %v, want %v", got, want)
	}
	if got := r.CountRoot("proj:epic-a"); got != 2 {
		t.Errorf("countRoot = %d, want 2", got)
	}
	if got := r.CountProject("proj"); got != 2 {
		t.Errorf("countProject = %d, want 2", got)
	}
	for _, a := range []string{old, young} {
		if got := r.WaitStateOf(a, now, holdGrace, 2); got != (WaitState{}) {
			t.Errorf("wait state of held %s = %+v, want none", a, got)
		}
	}
}

func TestRunRegistry_LoginHoldTakesTheSlotBack(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		next *claudeauth.LoginHold
	}{
		{"continue sent", &claudeauth.LoginHold{Error: "authentication_failed", Working: true}},
		{"hold over", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, now := waitingRegistry(t, 0)
			const addr = "proj:epic-a/01"
			r.ClearWaiting(addr)
			holdSince(r, addr, now.Add(-time.Hour))
			r.ReleaseWaiting(now, holdGrace, 1)

			MarkLoginHold(r, addr, tc.next)

			if got := r.Count(); got != 1 {
				t.Errorf("count = %d, want 1", got)
			}
			if got := r.ReleaseWaiting(now, holdGrace, 1); got != 0 {
				t.Errorf("released %d while not waiting, want 0", got)
			}
			// A new wait starts a new grace.
			holdSince(r, addr, now)
			if got := r.ReleaseWaiting(now.Add(holdGrace-time.Second), holdGrace, 1); got != 0 {
				t.Errorf("released %d inside the new grace, want 0", got)
			}
			if got := r.ReleaseWaiting(now.Add(holdGrace), holdGrace, 1); got != 1 {
				t.Errorf("released %d after the new grace, want 1", got)
			}
		})
	}
}

func TestRunRegistry_LoginHoldLeavesAnAnsweredWaitUntouched(t *testing.T) {
	t.Parallel()
	r, now := waitingRegistry(t, time.Hour)
	const addr = "proj:epic-a/01"
	r.ReleaseWaiting(now, holdGrace, 1)
	holdSince(r, addr, now)

	if got := r.WaitStateOf(addr, now, holdGrace, 1); got != (WaitState{}) {
		t.Errorf("wait state while held = %+v, want none", got)
	}
	MarkLoginHold(r, addr, &claudeauth.LoginHold{Working: true})
	MarkLoginHold(r, addr, nil)

	if got := released(t, r, addr); !got[0] {
		t.Error("the run waiting for an answer took its slot back")
	}
}

func TestRunRegistry_LoginHoldAndItsReleasedSlotSurviveARestart(t *testing.T) {
	t.Parallel()
	r, now := waitingRegistry(t, 0)
	const addr = "proj:epic-a/01"
	r.ClearWaiting(addr)
	hold := claudeauth.LoginHold{Error: "authentication_failed", Status: 401, Since: now.Add(-time.Hour).UTC().Round(0)}
	MarkLoginHold(r, addr, &hold)
	r.ReleaseWaiting(now, holdGrace, 1)
	// A later change of the hold is saved too.
	hold.Tries, hold.Blocks, hold.Releases, hold.Successes = 2, 1, 3, 4
	MarkLoginHold(r, addr, &hold)

	_, saved, err := Open(filepath.Dir(r.path), nil)

	if err != nil || len(saved) != 1 {
		t.Fatalf("saved = %+v, %v; want one run", saved, err)
	}
	if got := saved[0].LoginHold; got == nil || *got != hold {
		t.Errorf("saved hold = %+v, want %+v", got, hold)
	}
	if !saved[0].SlotReleased {
		t.Error("the restart took the released slot back")
	}
}
