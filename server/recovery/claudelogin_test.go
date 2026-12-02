package recovery_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server/servertest"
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
// rule remedy that resumes the ticket.
func startBlockedRecovery(t *testing.T, hold time.Duration) blockedRecovery {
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
			resume(t, h)
			r.ran <- struct{}{}
			return nil
		},
	}, servertest.WithClaudeLogin(fake))
	close(started)
	r.h = h
	servertest.WaitFor(t, 30*time.Second, "a blocking Claude login", func() bool {
		return h.Server.ClaudeLogin().Snapshot().Blocking
	})
	return r
}

func (r blockedRecovery) pause(t *testing.T) {
	t.Helper()
	if err := r.h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatalf("pause: %v", err)
	}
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

func TestClaudeLoginHoldsTheRemedyUntilUnblocked(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, 200*time.Millisecond)
	r.pause(t)

	if got := waitPauseMessages(t, r.sent, events.IterationError); len(got) != 1 {
		t.Fatalf("pause messages while held = %q, want one", got)
	}
	r.assertNotRun(t, 0)

	r.unblock()
	r.waitRun(t)
}

func TestClaudeLoginServerStopRunsNoHeldRemedy(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, time.Hour)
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

func TestClaudeLoginDropsTheRemedyOfATicketAPersonMovedOn(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, time.Hour)
	r.pause(t)
	r.assertNotRun(t, time.Second)

	resume(t, r.h)
	r.unblock()

	if !r.h.Server.WaitSettled(30 * time.Second) {
		t.Fatal("recovery still waits after the login unblocked")
	}
	r.assertNotRun(t, 0)
}

func TestClaudeLoginDoesNotHoldACodexRemedy(t *testing.T) {
	t.Parallel()
	r := startBlockedRecovery(t, time.Hour)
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
