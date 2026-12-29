package recovery_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/tickets/schema"
)

type blockedRecovery struct {
	h    *servertest.Harness
	fake *claudefake.Fake
	// ran gets one value per remedy run.
	ran  chan struct{}
	sent func() []string
}

// startBlockedRecovery starts a server whose Claude login is blocking, with one
// rule remedy that resumes the ticket, or only counts its runs when stay is set.
func startBlockedRecovery(t *testing.T, hold time.Duration, stay bool, opts ...func(*server.Config)) blockedRecovery {
	t.Helper()
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	r := blockedRecovery{fake: fake, ran: make(chan struct{}, 4)}
	var h *servertest.Harness
	started := make(chan struct{})
	h, r.sent = startNotifyRecoveryWith(t, hold, recovery.Entry{
		ID: "TEST", Type: events.Paused, Kind: events.IterationError,
		Executor: recovery.ExecutorRule, Authority: recovery.AuthorityLow, Enabled: true,
		Remedy: func(recovery.Failure, recovery.Verbs) error {
			<-started
			if !stay {
				resume(t, h)
			}
			r.ran <- struct{}{}
			return nil
		},
	}, append([]func(*server.Config){servertest.WithClaudeLogin(fake)}, opts...)...)
	close(started)
	r.h = h
	servertest.WaitFor(t, 30*time.Second, "a blocking Claude login", func() bool {
		return h.Server.ClaudeLogin().Snapshot().Blocking
	})
	return r
}

func (r blockedRecovery) pause(t *testing.T) {
	t.Helper()
	pauseBoom(t, r.h)
}

func (r blockedRecovery) unblock() {
	r.fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
}

func (r blockedRecovery) assertNotRun(t *testing.T, window time.Duration) {
	t.Helper()
	select {
	case <-r.ran:
		t.Fatal("remedy ran")
	case <-time.After(window): // negative wait
	}
}

func (r blockedRecovery) waitRun(t *testing.T) {
	t.Helper()
	select {
	case <-r.ran:
	case <-time.After(30 * time.Second):
		t.Fatal("remedy never ran")
	}
}

// waitLoginRow polls the snapshot until the ticket's login row is there, or gone.
func (r blockedRecovery) waitLoginRow(t *testing.T, want bool) {
	t.Helper()
	var pending []wire.PendingRow
	if !servertest.Poll(10*time.Second, func() bool {
		snap, err := r.h.Client.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		pending = snap.Pending
		return slices.ContainsFunc(pending, func(row wire.PendingRow) bool {
			return row.Address == "proj:epic-a/01" && row.Verdict == wire.VerdictClaudeKeychainLocked
		}) == want
	}) {
		t.Fatalf("login row present = %v, want %v; pending = %+v", !want, want, pending)
	}
}

func TestClaudeLoginHeldRemedyShowsTheLoginLineAndCountsAsWaiting(t *testing.T) {
	t.Parallel()
	// Only Check again may see the unlock: a background check would end the wait
	// before the route reads who waits.
	r := startBlockedRecovery(t, time.Hour, false, func(c *server.Config) {
		c.WebAddr = "127.0.0.1:0"
		c.ClaudeLogin.CheckInterval, c.ClaudeLogin.BlockedCheckInterval = time.Hour, time.Hour
	})
	r.pause(t)

	r.waitLoginRow(t, true)
	ex, err := r.h.Client.Reads.Explain(context.Background(), "proj:epic-a/01")
	if err != nil || ex.Verdict != wire.VerdictClaudeKeychainLocked {
		t.Fatalf("explain = %+v, %v; want %q", ex, err, wire.VerdictClaudeKeychainLocked)
	}

	hs, err := r.h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	base := servertest.WebBase(hs.WebURL)
	cookie := servertest.Login(t, r.h.StateDir, base)
	r.unblock()
	code, body := servertest.WebPostJSON(t, base+"/v1/web/claude-login/check", "{}", cookie, "", servertest.JSONPost(base))
	var got loginwire.ClaudeCheckResult
	if err := json.Unmarshal([]byte(body), &got); err != nil || code != http.StatusOK || !got.TicketsWaiting {
		t.Fatalf("check again = %d %q, want tickets waiting", code, body)
	}

	r.waitRun(t)
	r.waitLoginRow(t, false)
}

func TestClaudeLoginLineDropsForATicketAPersonMovedOn(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, time.Hour, false)
	r.pause(t)
	r.waitLoginRow(t, true)

	resume(t, r.h)

	r.waitLoginRow(t, false)
}

// Large: a remedy could run while the Claude login is blocked, or never after the unblock; only a real pause and login check show it.
func TestClaudeLoginHoldsTheRemedyUntilUnblocked(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, 200*time.Millisecond, false)
	r.pause(t)

	if got := waitPauseMessages(t, r.sent, events.IterationError); len(got) != 1 {
		t.Fatalf("pause messages while held = %q, want one", got)
	}
	r.assertNotRun(t, 0)

	r.unblock()
	r.waitRun(t)
}

// Large: a remedy held for the login must not run after the server stops, which needs a real held pause and a real shutdown.
func TestClaudeLoginServerStopRunsNoHeldRemedy(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, time.Hour, false)
	r.pause(t)
	r.assertNotRun(t, time.Second)

	if err := r.h.Stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if !r.h.Server.WaitSettled(10 * time.Second) {
		t.Fatal("recovery still waits after the server stopped")
	}
	r.assertNotRun(t, 0)
}

// Large: a held remedy must be dropped for a ticket a person resumed, which needs a real held pause, a resume and a login unblock.
func TestClaudeLoginDropsTheRemedyOfATicketAPersonMovedOn(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, time.Hour, false)
	r.pause(t)
	r.assertNotRun(t, time.Second)

	resume(t, r.h)
	r.unblock()

	if !r.h.Server.WaitSettled(30 * time.Second) {
		t.Fatal("recovery still waits after the login unblocked")
	}
	r.assertNotRun(t, 0)
}

// The remedy leaves the ticket paused, so the old waiter of the first pause would
// run it and escalate a second time.
// Large: the old waiter of a first pause must not run the remedy again after a resume and a second pause, which needs real pauses and an unblock.
func TestClaudeLoginRunsOnlyTheNewestPausesRemedy(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, time.Hour, true)
	r.pause(t)
	resume(t, r.h)
	r.pause(t)

	r.unblock()
	if !r.h.Server.WaitSettled(30 * time.Second) {
		t.Fatal("recovery still waits after the login unblocked")
	}
	r.waitRun(t)
	waitRecoveryState(t, r.h, wire.RecoveryEscalated)
	if n := len(r.ran); n != 0 {
		t.Fatalf("%d more remedy runs", n)
	}
}

// Large: a Codex ticket's remedy must run at once while the Claude login is blocked, which needs a real pause on a real run.
func TestClaudeLoginDoesNotHoldACodexRemedy(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, time.Hour, false)
	path := r.h.TicketStore + "/proj/epic-a/issues/01-first.md"
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.Agent = "codex" }); err != nil {
		t.Fatal(err)
	}

	r.pause(t)

	r.waitRun(t)
	if !r.h.Server.ClaudeLogin().Snapshot().Blocking {
		t.Fatal("the login unblocked by itself")
	}
}
