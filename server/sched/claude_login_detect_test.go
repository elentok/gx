package sched_test

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/transcript"
)

const detectWait = 30 * time.Second

// watchLogin turns the login checks on over fake and keeps the schedule out, so
// that only a report starts a test request.
func watchLogin(fake *claudefake.Fake) func(*server.Config) {
	return func(c *server.Config) {
		servertest.WithClaudeLogin(fake)(c)
		c.ClaudeLogin.CheckInterval, c.ClaudeLogin.BlockedCheckInterval = time.Hour, time.Hour
	}
}

func waitLoginKnown(t *testing.T, h *servertest.Harness) {
	t.Helper()
	servertest.WaitState(t, detectWait, "a known Claude login", func() (bool, string) {
		s := h.Server.ClaudeLogin().Status()
		return s.Known, string(s.State)
	})
}

func testRequests(fake *claudefake.Fake) (n int) {
	for _, c := range fake.Calls() {
		if c.Program == "claude" && len(c.Args) > 0 && c.Args[0] == "-p" {
			n++
		}
	}
	return n
}

// assertNothingReported proves an absence without a quiet window: a report of
// our own starts the one test request there is.
func assertNothingReported(t *testing.T, h *servertest.Harness, fake *claudefake.Fake) {
	t.Helper()
	// A report made during the run may have finished its request already.
	if n := testRequests(fake); n != 0 {
		t.Fatalf("test requests = %d before the sentinel, want 0", n)
	}
	sentinel := claudeauth.NewAgentError("sentinel.jsonl", "sentinel", "authentication_failed", "", 401, time.Time{})
	if !h.Server.ClaudeLogin().ReportAgentError(sentinel) {
		t.Fatal("the sentinel error was not fresh")
	}
	servertest.WaitState(t, detectWait, "the test request's success", func() (bool, string) {
		n := h.Server.ClaudeLogin().Snapshot().Successes
		return n >= 1, fmt.Sprintf("%d successes", n)
	})
	if n := testRequests(fake); n != 1 {
		t.Fatalf("test requests = %d, want only the sentinel's", n)
	}
}

// endTurnWith makes lines the end of the turn's transcript, in the file under
// HOME that the run reads.
func endTurnWith(t *testing.T, h *servertest.Harness, p *servertest.Turn, lines ...string) {
	t.Helper()
	p.Transcript("working")
	files, err := filepath.Glob(filepath.Join(h.Env("HOME"), ".claude", "projects", transcript.Slugify(p.Cwd), "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Errorf("transcripts of %s = %v, %v; want one", p.Cwd, files, err)
		return
	}
	servertest.AppendLines(t, files[0], lines...)
}

func TestClaudeLogin403ReportsNothing(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
			servertest.CommitWork(t, p, id)
			endTurnWith(t, f.H, p, rigs.APIError403)
		}, watchLogin(fake))
	waitLoginKnown(t, f.H)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertNothingReported(t, f.H, fake)
}
