package loginflows_test

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
)

// readoptRig is a resume rig whose runner can fail its status calls like an
// unreachable holder. poll is the guard poll, and so the time between re-adopt
// probes: the cap case wants it short, the others want room below the cap.
func readoptRig(t *testing.T, poll time.Duration) (resumeRig, *atomic.Int32) {
	t.Helper()
	var failed atomic.Int32
	g := startResumeRig(t, "pty", func(f rigs.NamedFake) agentrunner.Runner {
		return unreachableFake{f, &failed}
	}, func(c *server.Config) {
		c.GuardPoll = poll
		// A successful test with no release is followed by "continue" at once.
		c.ClaudeLogin.RetryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	})
	return g, &failed
}

func (g resumeRig) failHolder(t *testing.T, failed *atomic.Int32, n int32) {
	t.Helper()
	g.r.SetCallErr(queueLabel, fmt.Errorf("status: %w", holder.ErrHolderUnreachable))
	servertest.WaitState(t, rigs.DetectWait, "failed status calls", func() (bool, string) {
		return failed.Load() >= n, fmt.Sprintf("failed %d", failed.Load())
	})
}

func (g resumeRig) waitContinues(t *testing.T, n int) {
	t.Helper()
	servertest.WaitState(t, rigs.DetectWait, "the continue", func() (bool, string) {
		got := strings.Join(g.r.Prompts(queueLabel), ",")
		return strings.Count(got, "continue") == n, got
	})
}

func (g resumeRig) hold() *claudeauth.LoginHold {
	run, _ := g.f.H.Server.Registry().Tracked(heldAddress)
	return run.LoginHold
}

func (g resumeRig) assertOneLoginHeld(t *testing.T) {
	t.Helper()
	if got, want := loginEvents(t, g.f.H, servertest.SchedEpic), []string{string(events.LoginHeld)}; !slices.Equal(got, want) {
		t.Fatalf("run log = %v, want %v", got, want)
	}
}

var readoptError = claudeauth.AgentError{Key: "e1", Name: "authentication_error", Status: 401}

// Large: an unreachable holder could use up the error, so the re-adopted agent gets no hold; only the real
// server re-adopts the session and waits again.
func TestClaudeLoginHoldStartsAfterAnUnreachableHolder(t *testing.T) {
	t.Parallel()
	g, failed := readoptRig(t, 200*time.Millisecond)

	g.r.SetTurnError(queueLabel, readoptError)
	g.failHolder(t, failed, 1)
	g.r.SetState(queueLabel, agentrunner.StateIdle, "")
	g.r.SetCallErr(queueLabel, nil)

	rigs.WaitHolds(t, g.f, events.LoginHeld, 1)
	succeedTest(g.ctx, t, g.f.H, g.fake)
	g.waitContinues(t, 1)
	servertest.CommitWork(t, g.turn(queueLabel), "01")
	rigs.ReportFinished(t, g.f, "01")
	g.completes(t, queueLabel)
}

func TestClaudeLoginOpenHoldSurvivesAReadopt(t *testing.T) {
	t.Parallel()
	g, failed := readoptRig(t, 200*time.Millisecond)

	g.r.SetTurnError(queueLabel, readoptError)
	g.r.SetState(queueLabel, agentrunner.StateIdle, "")
	rigs.WaitHolds(t, g.f, events.LoginHeld, 1)
	succeedTest(g.ctx, t, g.f.H, g.fake)
	g.waitContinues(t, 1)

	g.failHolder(t, failed, 1)
	if h := g.hold(); h == nil || !h.Working {
		t.Fatalf("hold while the holder is unreachable = %+v, want a working one", h)
	}
	g.r.SetCallErr(queueLabel, nil)
	if h := g.hold(); h == nil || !h.Working {
		t.Fatalf("hold after the re-adopt = %+v, want a working one", h)
	}

	t.Run("completes", func(t *testing.T) {
		g.assertOneLoginHeld(t)
		servertest.CommitWork(t, g.turn(queueLabel), "01")
		rigs.ReportFinished(t, g.f, "01")
		g.completes(t, queueLabel)
	})
}

// Large: a re-adopt could reset the spent tries, so a failing agent gets "continue" without limit; only the
// real server carries the hold into the new wait.
func TestClaudeLoginOpenHoldKeepsItsRetriesAcrossAReadopt(t *testing.T) {
	t.Parallel()
	g, failed := readoptRig(t, 200*time.Millisecond)

	g.r.SetTurnError(queueLabel, readoptError)
	g.r.SetState(queueLabel, agentrunner.StateIdle, "")
	rigs.WaitHolds(t, g.f, events.LoginHeld, 1)
	succeedTest(g.ctx, t, g.f.H, g.fake)
	g.waitContinues(t, 1)
	g.failHolder(t, failed, 1)
	g.r.SetCallErr(queueLabel, nil)

	g.r.SetTurnError(queueLabel, claudeauth.AgentError{Key: "e2", Name: "authentication_error", Status: 401})
	g.r.SetState(queueLabel, agentrunner.StateIdle, "")
	servertest.WaitState(t, rigs.DetectWait, "a new waiting hold", func() (bool, string) {
		h := g.hold()
		return h != nil && !h.Working, fmt.Sprintf("hold %+v", h)
	})
	if h := g.hold(); h.Tries != 1 {
		t.Fatalf("tries of the second hold = %d, want 1 carried over", h.Tries)
	}
}

func TestClaudeLoginOpenHoldEndsAtTheReadoptCap(t *testing.T) {
	t.Parallel()
	g, failed := readoptRig(t, 10*time.Millisecond)

	g.r.SetTurnError(queueLabel, readoptError)
	g.r.SetState(queueLabel, agentrunner.StateIdle, "")
	rigs.WaitHolds(t, g.f, events.LoginHeld, 1)
	succeedTest(g.ctx, t, g.f.H, g.fake)
	g.waitContinues(t, 1)

	g.failHolder(t, failed, 1)
	servertest.WaitState(t, rigs.DetectWait, "a paused ticket", func() (bool, string) {
		body := servertest.ReadFile(t, g.f.TicketFile(t, "01"))
		return strings.Contains(body, "status: paused"), body
	})
	if h := g.hold(); h != nil {
		t.Fatalf("hold after the cap = %+v, want none", h)
	}
}
