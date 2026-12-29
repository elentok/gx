package loginflows_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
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
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
)

// failTests makes the held test request, and any later one, find the login gone.
func failTests(fake *claudefake.Fake) {
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APILoggedOut })
}

// assertLoggedOutByOneTest fails the held test request and waits for it to settle.
func assertLoggedOutByOneTest(t *testing.T, h *servertest.Harness, fake *claudefake.Fake) {
	t.Helper()
	failTests(fake)
	servertest.WaitState(t, rigs.DetectWait, "logged out", func() (bool, string) {
		s := h.Server.ClaudeLogin().Status().State
		return s == claudelogin.StateLoggedOut, fmt.Sprintf("%s, %d test requests", s, rigs.TestRequests(fake))
	})
	if n := rigs.TestRequests(fake); n != 1 {
		t.Fatalf("test requests = %d, want 1", n)
	}
}

func waitSuccessfulTest(t *testing.T, h *servertest.Harness) {
	t.Helper()
	servertest.WaitState(t, rigs.DetectWait, "the test request's success", func() (bool, string) {
		n := h.Server.ClaudeLogin().Snapshot().Successes
		return n >= 1, fmt.Sprintf("%d successes", n)
	})
}

// assertNothingReported proves an absence without a quiet window: a report of
// our own starts the one test request there is.
func assertNothingReported(t *testing.T, h *servertest.Harness, fake *claudefake.Fake) {
	t.Helper()
	// A report made during the run may have finished its request already.
	if n := rigs.TestRequests(fake); n != 0 {
		t.Fatalf("test requests = %d before the sentinel, want 0", n)
	}
	sentinel := claudeauth.NewAgentError("sentinel.jsonl", "sentinel", "authentication_failed", "", 401, time.Time{})
	if !h.Server.ClaudeLogin().ReportAgentError(sentinel) {
		t.Fatal("the sentinel error was not fresh")
	}
	waitSuccessfulTest(t, h)
	if n := rigs.TestRequests(fake); n != 1 {
		t.Fatalf("test requests = %d, want only the sentinel's", n)
	}
}

// Large: a login error in a finished turn could start no test request; only the real scheduler's wait reading a
// real transcript hands it to the server's login.
func TestClaudeLoginQueueTicketLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		rigs.CommitAndEndWith(t, rigs.APIError401), rigs.WatchLogin(fake))
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertLoggedOutByOneTest(t, f.H, fake)
}

// Large: a run that pauses could lose its login error, or the report could stop the pause; only the real
// scheduler runs both on one turn.
func TestClaudeLoginPausingRunReportsAndStillPauses(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
			rigs.ReportFinished(t, f, id)
			rigs.EndTurnWith(t, f.H, p, rigs.APIError401) // no commit: the run pauses
		}, rigs.WatchLogin(fake))
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)

	f.RunEpic(t, wire.EventIterationPaused)

	rigs.WaitFileHas(t, f.TicketFile(t, "01"), "status: paused")
	assertLoggedOutByOneTest(t, f.H, fake)
}

// quickRetry shortens the delayed "continue": no blocking state comes before the
// successful test, so nothing releases the hold at once.
func quickRetry(c *server.Config) {
	c.ClaudeLogin.RetryDelays = []time.Duration{time.Millisecond}
}

// succeedAfterRestart ends the hold of a restarted server. The first test request
// never ends: a finished one saves the login state, which would keep the error's
// key even if the report itself did not.
func succeedAfterRestart(ctx context.Context, t *testing.T, h *servertest.Harness, fake *claudefake.Fake) {
	t.Helper()
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIOK })
	if out, err := h.Server.ClaudeLogin().CheckAgain(ctx); err != nil || out != claudelogin.OutcomeOK {
		t.Fatalf("successful test = %q, %v", out, err)
	}
}

// Large: a one-off's login error could start no test request; only a real server runs its commitless launch,
// which shares the queue ticket's reporter.
func TestClaudeLoginOneOffLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	h, repo := rigs.StartOneOffHarness(t, rigs.WatchLogin(fake))
	ticket := filepath.Join(h.TicketStore, "proj", "one-offs", "issues", "01-*.md")
	h.OnTurn(func(p *servertest.Turn) {
		rigs.EndTurnWith(t, h, p, rigs.APIError401)
		matches, err := filepath.Glob(ticket)
		if err != nil || len(matches) != 1 {
			t.Errorf("one-off tickets = %v, %v; want one", matches, err)
			return
		}
		servertest.ReportIteration(t, matches[0], "finished\ncommitless: true")
	})
	rigs.WaitLoginKnown(t, h)
	rigs.HangTests(fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	res, err := h.Client.Queue.OneOff(ctx, wire.OneOffRequest{Prompt: "fix it", Cwd: repo})
	if err != nil || res.Refused {
		t.Fatalf("one-off: %+v, %v", res, err)
	}
	if _, err := h.Client.Queue.Resume(ctx); err != nil {
		t.Fatal(err)
	}

	rigs.WaitFileHas(t, ticket, "status: done")
	assertLoggedOutByOneTest(t, h, fake)
}

// Large: a 403 refusal could lose its status between the real transcript and the login, and count as a login
// error; the unit tests check the reading and the classing apart.
func TestClaudeLogin403ReportsNothing(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		rigs.CommitAndEndWith(t, rigs.APIError403), rigs.WatchLogin(fake))
	rigs.WaitLoginKnown(t, f.H)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertNothingReported(t, f.H, fake)
}

// Large: the server could run a Codex ticket's wait as a Claude one, so its 401 blocks the Claude login; only a
// real queued Codex launch sets the agent kind.
func TestClaudeLoginCodexAgentReportsNothing(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	// Without the fake on PATH the launch finds the machine's own codex.
	codexOnPath := servertest.WithEnv("PATH=" + servertest.FakeCodexDir(t) + string(os.PathListSeparator) + os.Getenv("PATH"))
	turned := make(chan string, 1)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
			servertest.CommitWork(t, p, id)
			turned <- p.Cwd
		}, rigs.WatchLogin(fake), codexOnPath)
	rigs.WaitLoginKnown(t, f.H)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	evs := f.Subscribe(ctx, t)
	if res, err := f.H.Client.Queue.Add(ctx, "proj:epic/01", "codex"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	select {
	case cwd := <-turned:
		rigs.EndCodexTurnWith(t, f.H, cwd, rigs.APIError401)
	case <-ctx.Done():
		t.Fatal("the ticket never took its turn")
	}

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")

	f.AssertMerged(t, "01")
	assertNothingReported(t, f.H, fake)
}

// Large: a resolver's login error could be missed, so the ticket never lands; only a real git conflict runs the
// merge path's own wait and hold.
func TestClaudeLoginMergeConflictAgentLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, _ string) {
			switch {
			case p.Text == "continue":
				p.Transcript("done")
			case rigs.IsResolver(p):
				rigs.ResolveClash(t, p)
				rigs.EndTurnWith(t, f.H, p, rigs.APIError401)
			default:
				rigs.CommitAndClash(t, f, p)
			}
		}, rigs.WatchLogin(fake))
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)

	assertResolverHeldByOneTest(t, f, fake)
}

// assertResolverHeldByOneTest queues ticket 01, whose merge-conflict agent ends
// on a login error: one test request runs, and the ticket lands once the login
// works again.
func assertResolverHeldByOneTest(t *testing.T, f *servertest.SchedFixture, fake *claudefake.Fake) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)
	assertLoggedOutByOneTest(t, f.H, fake)

	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIOK })
	if out, err := f.H.Server.ClaudeLogin().CheckAgain(ctx); err != nil || out != claudelogin.OutcomeOK {
		t.Fatalf("successful test = %q, %v", out, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	f.AssertMerged(t, "01")
}

// startRecoverable is a server with one ticket and the recovery agent on.
func startRecoverable(t *testing.T, opts ...func(*server.Config)) *servertest.Harness {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	return servertest.StartWithStore(t, store, append(opts, func(c *server.Config) {
		c.PollInterval = 50 * time.Millisecond
		c.Recovery = recovery.Catalog{Enabled: true}
	})...)
}

// pauseForRecovery pauses the ticket and waits for its agent's error to start a
// test request.
func pauseForRecovery(t *testing.T, h *servertest.Harness, fake *claudefake.Fake) {
	t.Helper()
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "broken"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	servertest.WaitState(t, rigs.DetectWait, "a test request", func() (bool, string) {
		n := rigs.TestRequests(fake)
		return n > 0, fmt.Sprintf("%d test requests", n)
	})
}

// Large: the investigation that recovery queues could end on a login error that reaches no test request; only a
// real server queues and runs it.
func TestClaudeLoginRecoveryAgentLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	h := startRecoverable(t, rigs.WatchLogin(fake))
	h.OnTurn(func(p *servertest.Turn) { rigs.EndTurnWith(t, h, p, rigs.APIError401) })
	rigs.WaitLoginKnown(t, h)
	rigs.HangTests(fake)

	pauseForRecovery(t, h, fake)

	assertLoggedOutByOneTest(t, h, fake)
}

var (
	headlessLoginError = agentfake.Control{Action: agentfake.ActionAPIError, Error: "authentication_failed", Status: 401}
	headlessFinish     = agentfake.Control{Action: agentfake.ActionFinish}
)

// onHeadless is watchLogin with every agent on the headless runner.
func onHeadless(fake *claudefake.Fake, runner *rigs.HeadlessClaude) func(*server.Config) {
	return func(c *server.Config) {
		rigs.WatchLogin(fake)(c)
		servertest.WithRunner(runner)(c)
	}
}

// headlessAlways is a runner whose every turn does nothing but end with end.
func headlessAlways(t *testing.T, fake *claudefake.Fake, end agentfake.Control) *rigs.HeadlessClaude {
	return rigs.NewHeadlessClaude(t, fake.Env(), func(*servertest.Turn, string) agentfake.Control { return end })
}

// headlessCommit commits ticket 01's work and ends the turn with end.
func headlessCommit(t *testing.T, fake *claudefake.Fake, end agentfake.Control) *servertest.SchedFixture {
	t.Helper()
	var f *servertest.SchedFixture
	runner := rigs.NewHeadlessClaude(t, fake.Env(), func(p *servertest.Turn, _ string) agentfake.Control {
		servertest.CommitWork(t, p, "01")
		rigs.ReportFinished(t, f, "01")
		return end
	})
	f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, nil, onHeadless(fake, runner))
	rigs.WaitLoginKnown(t, f.H)
	return f
}

// Large: a headless agent's login error could never leave its stream; only the real scheduler with the real
// headless runner connects the stream to the login.
func TestClaudeLoginHeadlessQueueTicketLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := headlessCommit(t, fake, headlessLoginError)
	rigs.HangTests(fake)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertLoggedOutByOneTest(t, f.H, fake)
}

// Large: the headless runner could drop a 403's status, so the refusal counts as a login error; the unit tests
// parse the stream without the runner.
func TestClaudeLoginHeadless403ReportsNothing(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	forbidden := headlessLoginError
	forbidden.Status = 403
	f := headlessCommit(t, fake, forbidden)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertNothingReported(t, f.H, fake)
}

// Large: a headless one-off's login error could start no test request; only a real server runs its commitless
// launch, which shares the queue ticket's reporter.
func TestClaudeLoginHeadlessOneOffLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	var ticket string
	runner := rigs.NewHeadlessClaude(t, fake.Env(), func(*servertest.Turn, string) agentfake.Control {
		matches, err := filepath.Glob(ticket)
		if err != nil || len(matches) != 1 {
			t.Errorf("one-off tickets = %v, %v; want one", matches, err)
			return headlessFinish
		}
		servertest.ReportIteration(t, matches[0], "finished\ncommitless: true")
		return headlessLoginError
	})
	h, repo := rigs.StartOneOffHarness(t, onHeadless(fake, runner))
	ticket = filepath.Join(h.TicketStore, "proj", "one-offs", "issues", "01-*.md")
	rigs.WaitLoginKnown(t, h)
	rigs.HangTests(fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	res, err := h.Client.Queue.OneOff(ctx, wire.OneOffRequest{Prompt: "fix it", Cwd: repo})
	if err != nil || res.Refused {
		t.Fatalf("one-off: %+v, %v", res, err)
	}
	if _, err := h.Client.Queue.Resume(ctx); err != nil {
		t.Fatal(err)
	}

	rigs.WaitFileHas(t, ticket, "status: done")
	assertLoggedOutByOneTest(t, h, fake)
}

// Large: a headless resolver's login error could be missed, so the ticket never lands; only a real git conflict
// runs the merge path's wait on the real stream.
func TestClaudeLoginHeadlessMergeConflictAgentLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	var f *servertest.SchedFixture
	runner := rigs.NewHeadlessClaude(t, fake.Env(), func(p *servertest.Turn, _ string) agentfake.Control {
		switch {
		case p.Text == "continue":
			return headlessFinish
		case rigs.IsResolver(p):
			rigs.ResolveClash(t, p)
			return headlessLoginError
		}
		rigs.CommitAndClash(t, f, p)
		return headlessFinish
	})
	f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, nil, onHeadless(fake, runner))
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)

	assertResolverHeldByOneTest(t, f, fake)
}

// Large: a headless investigation queued by recovery could end on a login error that reaches no test request;
// only a real server queues and runs it.
func TestClaudeLoginHeadlessRecoveryAgentLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	h := startRecoverable(t, onHeadless(fake, headlessAlways(t, fake, headlessLoginError)))
	rigs.WaitLoginKnown(t, h)
	rigs.HangTests(fake)

	pauseForRecovery(t, h, fake)

	assertLoggedOutByOneTest(t, h, fake)
}

// Large: the headless runner could drop the subagent mark, so a subagent's error blocks the login; the unit
// tests parse the stream without the runner.
func TestClaudeLoginHeadlessSubagentErrorReportsNothing(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	subagent := headlessLoginError
	subagent.Subagent = true
	f := headlessCommit(t, fake, subagent)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertNothingReported(t, f.H, fake)
}

// Large: a restart could lose the hold, or the replayed headless stream could start a second one; only a real
// restart reads the saved hold beside the old error.
func TestClaudeLoginHeadlessRestartKeepsTheHold(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	var f *servertest.SchedFixture
	var turns atomic.Int32
	runner := rigs.NewHeadlessClaude(t, fake.Env(), func(p *servertest.Turn, _ string) agentfake.Control {
		if turns.Add(1) == 1 {
			servertest.CommitWork(t, p, "01")
			return headlessLoginError
		}
		rigs.ReportFinished(t, f, "01")
		return headlessFinish
	})
	f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, nil, onHeadless(fake, runner), quickRetry)
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	f.QueueEpic(ctx, t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)
	servertest.WaitState(t, rigs.DetectWait, "the first test request", func() (bool, string) {
		return rigs.TestRequests(fake) == 1, ""
	})

	runner.Restart(t, f.H)
	rigs.WaitLoginKnown(t, f.H)
	evs := f.Subscribe(ctx, t)
	succeedAfterRestart(ctx, t, f.H, fake)

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	f.AssertMerged(t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)
}

// Large: a restart could lose a live agent's hold, or its old transcript line could start a second one; only a
// real restart reads the saved hold beside that line.
func TestClaudeLoginRestartKeepsTheHoldOfALiveAgent(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}, "02": {BlockedBy: []string{"01"}}},
		func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
			// Only ticket 01 is held, and a "continue" turn names no ticket.
			if p.Text == "continue" {
				p.Transcript("done")
				rigs.ReportFinished(t, f, "01")
				return
			}
			servertest.CommitWork(t, p, id)
			if id == "01" {
				rigs.EndTurnWith(t, f.H, p, rigs.APIError401)
				return
			}
			rigs.ReportFinished(t, f, id)
			rigs.EndTurnWith(t, f.H, p, rigs.APIError401)
		}, rigs.WatchLogin(fake), quickRetry)
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	f.QueueEpic(ctx, t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)
	servertest.WaitState(t, rigs.DetectWait, "the first test request", func() (bool, string) {
		n := rigs.TestRequests(fake)
		return n == 1, fmt.Sprintf("%d test requests", n)
	})

	f.H.Restart(t)
	rigs.WaitLoginKnown(t, f.H)
	evs := f.Subscribe(ctx, t)
	succeedAfterRestart(ctx, t, f.H, fake)

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	f.AssertMerged(t, "01", "02")
	// The saved hold went on: the old error line started no second one.
	rigs.WaitHolds(t, f, events.LoginHeld, 1)
}
