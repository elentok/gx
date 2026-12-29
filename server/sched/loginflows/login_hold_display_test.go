package loginflows_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	wirelogin "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil/claudefake"
)

// shown is what the server says about the held ticket.
type shown struct {
	explain wire.Explanation
	pending []wire.PendingRow
	hold    wirelogin.LoginHold
	status  string
}

func (r slotRig) shown(t *testing.T) (s shown) {
	t.Helper()
	ex, err := r.f.H.Client.Reads.Explain(r.ctx, heldAddress)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	snap, err := r.f.H.Client.Snapshot(r.ctx)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	s.explain = ex
	for _, row := range snap.Pending {
		if row.Address == heldAddress {
			s.pending = append(s.pending, row)
		}
	}
	i := slices.IndexFunc(snap.Sessions, func(i wire.SessionInfo) bool { return i.Queue && i.Ticket == heldAddress })
	if i < 0 {
		t.Fatalf("no Queue row for %s in %+v", heldAddress, snap.Sessions)
	}
	s.hold, s.status = snap.Sessions[i].LoginHold, snap.Sessions[i].Status.State
	return s
}

// Large: the explain, pending and session rows could disagree, go stale or change with time, or a nudge could
// get through; only a real server builds them all.
func TestClaudeLoginHoldIsShownByTheLoginState(t *testing.T) {
	t.Parallel()
	clock := filepath.Join(t.TempDir(), "login-clock")
	// No time-based step may fire within the test's advances.
	const never = 10000 * time.Hour
	r := startSlotRig(t, 5, func(c *server.Config) {
		c.ClaudeLogin.ClockFile = clock
		c.ClaudeLogin.RetryDelays = []time.Duration{never}
		c.ClaudeLogin.TestInterval = never
		c.ClaudeLogin.UnclearWindow = never
	})
	evs := r.f.QueueEpic(r.ctx, t, "01")
	r.waitHeld(t, heldAddress)
	servertest.WaitState(t, rigs.DetectWait, "the released slot", func() (bool, string) {
		return r.released(heldAddress), ""
	})
	status := r.shown(t).status
	login := r.f.H.Server.ClaudeLogin()
	advances := 0

	assertShown := func(step, line string, hold wirelogin.LoginHold) {
		t.Helper()
		check := func(when string) {
			t.Helper()
			got := r.shown(t)
			if want := (wire.Explanation{Address: heldAddress, Verdict: line}); got.explain != want {
				t.Errorf("%s%s: explain = %+v, want %+v", step, when, got.explain, want)
			}
			if len(got.pending) != 1 || got.pending[0].Verdict != line || got.pending[0].Reason != "" {
				t.Errorf("%s%s: pending rows = %+v, want one with %q", step, when, got.pending, line)
			}
			if got.hold != hold || got.status != status {
				t.Errorf("%s%s: session row = %q, %q; want %q, %q", step, when, got.hold, got.status, hold, status)
			}
			res, err := r.f.H.Client.Tickets.Nudge(r.ctx, heldAddress, "go on")
			if err != nil || !res.Refused || res.Reason != wirelogin.ReasonClaudeLoginWait || res.Message != line {
				t.Errorf("%s%s: nudge = %+v, %v; want a %s refusal", step, when, res, err, wirelogin.ReasonClaudeLoginWait)
			}
		}
		check("")
		// Each advance is a further 48h, the file stays, and the clock is read now
		// so the offset is applied before the assertions.
		advances++
		if err := os.WriteFile(clock, fmt.Appendf(nil, "%dh", 48*advances), 0o644); err != nil {
			t.Fatal(err)
		}
		login.Now()
		check(" a clock advance later")
	}

	// A success with no blocking state before it leaves the run waiting, so the
	// retrying case goes first.
	servertest.WaitState(t, rigs.DetectWait, "the first test request", func() (bool, string) {
		return rigs.TestRequests(r.fake) == 1, ""
	})
	succeedTest(r.ctx, t, r.f.H, r.fake)
	// The advance must find the retry delay pending.
	servertest.WaitState(t, rigs.DetectWait, "the retry delay's due time", func() (bool, string) {
		run, _ := r.f.H.Server.Registry().Tracked(heldAddress)
		return run.LoginHold != nil && !run.LoginHold.Due.IsZero(), fmt.Sprintf("hold %+v", run.LoginHold)
	})
	assertShown("retrying", wire.VerdictClaudeLoginError, wirelogin.LoginHoldError)

	setAPI := func(api string, want claudelogin.State) {
		t.Helper()
		r.fake.Update(func(s *claudefake.State) { s.API = api })
		out, err := login.CheckAgain(r.ctx)
		servertest.WaitState(t, rigs.DetectWait, string(want), func() (bool, string) {
			s := login.Status().State
			return s == want, fmt.Sprintf("%s after %q, %v", s, out, err)
		})
	}
	setAPI(claudefake.APIRefresh401, claudelogin.StateUnclear)
	assertShown("unclear", wire.VerdictClaudeLoginError, wirelogin.LoginHoldError)

	setAPI(claudefake.APILoggedOut, claudelogin.StateLoggedOut)
	assertShown("logged out", wire.VerdictClaudeLoggedOut, wirelogin.LoginHoldLoggedOut)

	r.fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	if s := login.Check(r.ctx); s.State != claudelogin.StateLocked {
		t.Fatalf("login = %s, want locked", s.State)
	}
	assertShown("locked", wire.VerdictClaudeKeychainLocked, wirelogin.LoginHoldKeychainLocked)

	r.fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
	succeedTest(r.ctx, t, r.f.H, r.fake)
	servertest.WaitForEvent(r.ctx, t, evs, wire.EventRootCompleted, "")

	ex, err := r.f.H.Client.Reads.Explain(r.ctx, heldAddress)
	if err != nil || ex.Verdict != "done" {
		t.Errorf("explain after the hold = %+v, %v; want done", ex, err)
	}
	snap, err := r.f.H.Client.Snapshot(r.ctx)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	for _, row := range snap.Pending {
		if row.Address == heldAddress && row.Verdict != "done" {
			t.Errorf("pending row after the hold = %+v", row)
		}
	}
	for _, s := range snap.Sessions {
		if s.LoginHold != "" {
			t.Errorf("session row after the hold = %+v", s)
		}
	}
}
