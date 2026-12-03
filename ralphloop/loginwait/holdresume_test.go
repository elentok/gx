package loginwait

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/supervise"
)

var waitLoops = []string{"WaitIterationFinished", "WaitForFinish"}

// resumes records a held agent's restarts. Each stops the dead session, starts
// a new one under the same label and leaves it as the matching turn says.
type resumes struct {
	mu    sync.Mutex
	from  []string
	turns []func(agentrunner.Session)
}

func (s *resumes) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.from)
}

// useResume makes r's wait, in the loop named, restart a dead agent through the
// returned recorder.
func (r *heldRig) useResume(t *testing.T, loop string, turns ...func(agentrunner.Session)) *resumes {
	t.Helper()
	rec := &resumes{turns: turns}
	// IdleRunner repeats its ids: a resumed session needs ids of its own.
	started := 1
	r.runner.IDs = func(string) (string, string) {
		started++
		return fmt.Sprintf("pane-%d", started), fmt.Sprintf("sess-%d", started)
	}
	session := agentrunner.Session{Label: "iter-01", ID: "pane-1"}
	resume := func(sessionID string) (agentrunner.Session, error) {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		n := len(rec.from)
		rec.from = append(rec.from, sessionID)
		if err := r.runner.Stop(session); err != nil {
			return agentrunner.Session{}, err
		}
		s, err := r.runner.Start(agentrunner.StartOptions{Label: "iter-01"})
		if err != nil {
			return agentrunner.Session{}, err
		}
		session = s
		if n < len(rec.turns) {
			rec.turns[n](s)
		}
		return s, nil
	}
	if loop == "WaitForFinish" {
		p := supervise.LaunchParams{
			Label: "iter-01", Agent: agent.AgentClaude, Session: session, Resume: resume,
			OnLoginHold: r.report,
		}
		r.run = func() error { return supervise.WaitForFinish(r.d, p, "sess-1") }
		return rec
	}
	r.one.Resume, r.one.StallNudgeDelay = resume, 0
	return rec
}

func (r *heldRig) endTurn(agentrunner.Session) {
	r.runner.SetState("iter-01", agentrunner.StateDone, "")
}

func (r *heldRig) die() {
	r.runner.SetCallErr("iter-01", agentrunner.SessionDied("claude exited"))
}

// waitFollowed takes the report that saves a resumed agent's session id, which
// a gx restart needs to resume it again.
func (r *heldRig) waitFollowed(t *testing.T, sessionID string) {
	t.Helper()
	if h := receive(t, r.holds, "report of the new session"); h == nil || !h.Working || h.Session != sessionID {
		t.Fatalf("hold = %+v, want a working one on %s", h, sessionID)
	}
}

// waitRecovered takes the end of the hold and of the wait.
func (r *heldRig) waitRecovered(t *testing.T) {
	t.Helper()
	// Every hold ends with a report before the wait returns.
	if h := receive(t, r.holds, "end of the hold"); h != nil {
		t.Fatalf("hold = %+v, want it ended", h)
	}
	if err := receive(t, r.result, "end of the wait"); err != nil {
		t.Fatalf("wait: %v", err)
	}
}

func TestClaudeLoginHoldResumesADeadAgentOnceTheLoginWorks(t *testing.T) {
	t.Parallel()
	for _, loop := range waitLoops {
		t.Run(loop, func(t *testing.T) {
			t.Parallel()
			r := newHeldRig(t, "")
			rec := r.useResume(t, loop, r.endTurn)
			r.start()
			r.waitHeld(t)
			r.die()
			r.setAndLookAt(t, claudeauth.Snapshot{State: claudeauth.StateLoggedOut, Blocking: true})
			r.setAndLookAt(t, claudeauth.Snapshot{State: claudeauth.StateUnclear})
			if got := rec.calls(); len(got) != 0 {
				t.Fatalf("resumed %q while the login was out", got)
			}

			r.login.set(claudeauth.Snapshot{Releases: 1})
			r.waitContinued(t)
			r.waitFollowed(t, "sess-2")
			r.waitRecovered(t)
			if got, want := rec.calls(), []string{"sess-1"}; !slices.Equal(got, want) {
				t.Errorf("resumed %q, want %q", got, want)
			}
			// The resume carries its own "continue".
			r.assertPrompts(t)
		})
	}
}

// readTurnErrorsByID makes r's runner like a PTY one, with no TurnErrorReader:
// the session id picks the transcript, so a resumed agent's error is found only
// under its new id. The returned func gives a session a new error line.
func (r *heldRig) readTurnErrorsByID() func(sessionID string) {
	var mu sync.Mutex
	errs := map[string]claudeauth.AgentError{"sess-1": authFailed(401)}
	r.d.Runner = struct{ agentrunner.Runner }{r.runner}
	r.d.ReadTurnError = func(_, sessionID string) (claudeauth.AgentError, bool, error) {
		mu.Lock()
		defer mu.Unlock()
		e, ok := errs[sessionID]
		return e, ok, nil
	}
	return func(sessionID string) {
		mu.Lock()
		defer mu.Unlock()
		errs[sessionID] = claudeauth.NewAgentError("t2.jsonl", "line-2", "authentication_failed", "", 401, time.Time{})
	}
}

func TestClaudeLoginHoldsAgainWhenAResumedTurnDiesLoggedOut(t *testing.T) {
	t.Parallel()
	for _, loop := range waitLoops {
		t.Run(loop, func(t *testing.T) {
			t.Parallel()
			r := newHeldRig(t, "")
			fail := r.readTurnErrorsByID()
			var second string
			rec := r.useResume(t, loop, func(s agentrunner.Session) {
				second = s.SessionID
				fail(second)
				r.die()
			}, r.endTurn)
			r.start()
			r.waitHeld(t)
			r.die()
			r.login.set(claudeauth.Snapshot{Releases: 1})
			r.waitContinued(t)
			r.waitFollowed(t, "sess-2")
			r.waitHeld(t) // held again

			r.login.set(claudeauth.Snapshot{Releases: 2})
			r.waitContinued(t)
			r.waitFollowed(t, "sess-3")
			r.waitRecovered(t)
			if got, want := rec.calls(), []string{"sess-1", second}; !slices.Equal(got, want) {
				t.Errorf("resumed %q, want %q", got, want)
			}
		})
	}
}

// The loop needs the resumed agent's id too: the agent can die between the end
// of its hold and the loop's next look at it.
func TestClaudeLoginHoldsAResumedAgentThatDiesRightAfterItsHold(t *testing.T) {
	t.Parallel()
	for _, loop := range waitLoops {
		t.Run(loop, func(t *testing.T) {
			t.Parallel()
			r := newHeldRig(t, "")
			fail := r.readTurnErrorsByID()
			var second string
			rec := r.useResume(t, loop, func(s agentrunner.Session) {
				second = s.SessionID
				r.endTurn(s)
			}, r.endTurn)
			died := false
			r.onHold = func(h *claudeauth.LoginHold) {
				if h == nil && !died {
					died = true
					fail(second)
					r.die()
				}
			}
			r.start()
			r.waitHeld(t)
			r.die()
			r.login.set(claudeauth.Snapshot{Releases: 1})
			r.waitContinued(t)
			r.waitFollowed(t, "sess-2")
			if h := receive(t, r.holds, "end of the first hold"); h != nil {
				t.Fatalf("hold = %+v, want it ended", h)
			}
			r.waitHeld(t)

			r.login.set(claudeauth.Snapshot{Releases: 2})
			r.waitContinued(t)
			r.waitFollowed(t, "sess-3")
			r.waitRecovered(t)
			if got, want := rec.calls(), []string{"sess-1", second}; !slices.Equal(got, want) {
				t.Errorf("resumed %q, want %q", got, want)
			}
		})
	}
}
