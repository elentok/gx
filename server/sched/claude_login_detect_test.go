package sched_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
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

// hangTests holds every test request open until failTests. The agents' turns
// still succeed: a fake that is already logged out fails the launch itself.
func hangTests(fake *claudefake.Fake) {
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIHang })
}

// failTests makes the held test request, and any later one, find the login gone.
func failTests(fake *claudefake.Fake) {
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APILoggedOut })
}

func testRequests(fake *claudefake.Fake) (n int) {
	for _, c := range fake.Calls() {
		if c.Program == "claude" && len(c.Args) > 0 && c.Args[0] == "-p" {
			n++
		}
	}
	return n
}

// assertLoggedOutByOneTest fails the held test request and waits for it to settle.
func assertLoggedOutByOneTest(t *testing.T, h *servertest.Harness, fake *claudefake.Fake) {
	t.Helper()
	failTests(fake)
	servertest.WaitState(t, detectWait, "logged out", func() (bool, string) {
		s := h.Server.ClaudeLogin().Status().State
		return s == claudelogin.StateLoggedOut, fmt.Sprintf("%s, %d test requests", s, testRequests(fake))
	})
	if n := testRequests(fake); n != 1 {
		t.Fatalf("test requests = %d, want 1", n)
	}
}

func waitSuccessfulTest(t *testing.T, h *servertest.Harness) {
	t.Helper()
	servertest.WaitState(t, detectWait, "the test request's success", func() (bool, string) {
		n := h.Server.ClaudeLogin().Snapshot().Successes
		return n >= 1, fmt.Sprintf("%d successes", n)
	})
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
	waitSuccessfulTest(t, h)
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

func commitAndEndWith(t *testing.T, line string) func(*servertest.SchedFixture, *servertest.Turn, string) {
	return func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
		servertest.CommitWork(t, p, id)
		endTurnWith(t, f.H, p, line)
	}
}

func waitFileHas(t *testing.T, path, want string) {
	t.Helper()
	servertest.WaitState(t, detectWait, path+" with "+want, func() (bool, string) {
		body, err := os.ReadFile(path)
		return strings.Contains(string(body), want), fmt.Sprintf("%v\n%s", err, body)
	})
}

func TestClaudeLoginQueueTicketLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		commitAndEndWith(t, rigs.APIError401), watchLogin(fake))
	waitLoginKnown(t, f.H)
	hangTests(fake)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertLoggedOutByOneTest(t, f.H, fake)
}

func TestClaudeLoginPausingRunReportsAndStillPauses(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, _ string) {
			endTurnWith(t, f.H, p, rigs.APIError401) // no commit: the run pauses
		}, watchLogin(fake))
	waitLoginKnown(t, f.H)
	hangTests(fake)

	f.RunEpic(t, wire.EventIterationPaused)

	waitFileHas(t, f.TicketFile(t, "01"), "status: paused")
	assertLoggedOutByOneTest(t, f.H, fake)
}

func TestClaudeLogin403ReportsNothing(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		commitAndEndWith(t, rigs.APIError403), watchLogin(fake))
	waitLoginKnown(t, f.H)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertNothingReported(t, f.H, fake)
}

func TestClaudeLoginMergeConflictAgentLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	resolved := make(chan struct{}, 1)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
			if strings.Contains(p.Text, "gx-resolving-merge-conflicts") {
				testutil.WriteFile(t, p.Cwd, "01.txt", "01")
				testutil.MustGitExported(t, p.Cwd, "add", "01.txt")
				testutil.MustGitExported(t, p.Cwd, "-c", "core.editor=true", "cherry-pick", "--continue")
				endTurnWith(t, f.H, p, rigs.APIError401)
				resolved <- struct{}{}
				return
			}
			servertest.CommitWork(t, p, "01")
			feature := f.FeatureWorktree(t)
			testutil.WriteFile(t, feature, "01.txt", "clash")
			testutil.CommitAll(t, feature, "clash")
		}, watchLogin(fake))
	waitLoginKnown(t, f.H)
	hangTests(fake)

	f.RunEpic(t, wire.EventRootCompleted)

	if len(resolved) != 1 {
		t.Fatalf("no merge-conflict agent ran; turns = %v", f.Turns())
	}
	f.AssertMerged(t, "01")
	assertLoggedOutByOneTest(t, f.H, fake)
}

func TestClaudeLoginRecoveryAgentLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, watchLogin(fake), func(c *server.Config) {
		c.PollInterval = 50 * time.Millisecond
		c.Recovery = recovery.Catalog{Enabled: true}
	})
	h.OnTurn(func(p *servertest.Turn) { endTurnWith(t, h, p, rigs.APIError401) })
	waitLoginKnown(t, h)
	hangTests(fake)

	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "broken"); err != nil {
		t.Fatalf("pause: %v", err)
	}

	servertest.WaitState(t, detectWait, "a test request", func() (bool, string) {
		n := testRequests(fake)
		return n > 0, fmt.Sprintf("%d test requests", n)
	})
	assertLoggedOutByOneTest(t, h, fake)
}
