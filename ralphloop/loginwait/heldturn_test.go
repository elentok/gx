package loginwait

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/supervise"
)

// workAfterContinue releases r's hold into a turn that never ends by itself.
func (r *heldRig) workAfterContinue(t *testing.T) {
	t.Helper()
	r.runner.PromptState = agentrunner.StateWorking
	r.start()
	r.waitHeld(t)
	r.login.set(claudeauth.Snapshot{Releases: 1})
	r.waitContinued(t)
}

func TestTurnAfterLoginHoldIsStoppedByTheContextCap(t *testing.T) {
	t.Parallel()
	r := newHeldRig(t, "")
	r.one.Ticket.Type = "implement"
	r.one.SmartZone = 100_000
	r.d.ReadOccupancy = func(string, string) (int, bool, error) { return 90_000, true, nil }
	// The turn never ends, so the server stop is what ends the wait.
	stopServer := sync.OnceFunc(func() { close(r.login.done) })
	t.Cleanup(stopServer)
	r.workAfterContinue(t)

	capPrompted := func() bool {
		return slices.ContainsFunc(r.runner.Prompts("iter-01"), func(p string) bool {
			return strings.Contains(p, "gx stopped you because you passed")
		})
	}
	for deadline := time.After(holdWait); !capPrompted(); {
		select {
		case <-deadline:
			t.Fatalf("no fork stop, prompts %q", r.runner.Prompts("iter-01"))
		case <-time.After(time.Millisecond):
		}
	}
	if got := r.runner.Interrupts("iter-01"); got != 1 {
		t.Errorf("interrupts = %d, want 1", got)
	}

	stopServer()
	// A server stop leaves the hold standing, so no end report precedes it.
	if err := receive(t, r.result, "end of the wait"); !errors.Is(err, supervise.ErrServerStopping) {
		t.Errorf("err = %v, want ErrServerStopping", err)
	}
}

func TestTurnAfterLoginHoldIsTimedOutByTheFinishTimeout(t *testing.T) {
	t.Parallel()
	r := newHeldRig(t, "")
	p := supervise.LaunchParams{
		Label: "iter-01", Agent: agent.AgentClaude, Session: agentrunner.Session{Label: "iter-01", ID: "pane-1"},
		FinishTimeoutMs: 20,
		OnLoginHold:     r.report,
	}
	r.run = func() error { return supervise.WaitForFinish(r.d, p, "sess-1") }
	t.Cleanup(func() { close(r.login.done) })
	r.workAfterContinue(t)

	if h := receive(t, r.holds, "end of the hold"); h != nil {
		t.Fatalf("hold = %+v, want it ended", h)
	}
	err := receive(t, r.result, "end of the wait")
	if err == nil || !strings.Contains(err.Error(), "timed out after 20ms") {
		t.Errorf("err = %v, want the finish timeout", err)
	}
}
