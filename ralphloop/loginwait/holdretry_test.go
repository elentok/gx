package loginwait

import (
	"cmp"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/supervise"
)

// retryRig is a heldRig that runs the Login hold alone and keeps the login
// state the test last set, so each step changes only its own counter.
type retryRig struct {
	*heldRig
	snap  claudeauth.Snapshot
	lines int
	p     *supervise.LaunchParams
}

func newRetryRig(t *testing.T, snap claudeauth.Snapshot) *retryRig {
	t.Helper()
	r := &retryRig{heldRig: newHeldRig(t, ""), snap: snap}
	r.login.set(snap)
	p := &supervise.LaunchParams{
		Label: "iter-01", Agent: agent.AgentClaude, Session: agentrunner.Session{Label: "iter-01", ID: "pane-1"},
		// The report that only saves a started delay's due time is not a step
		// these tests follow.
		OnLoginHold: func(h *claudeauth.LoginHold) {
			if h == nil || h.Due.IsZero() {
				r.holds <- h
			}
		},
	}
	r.p = p
	// As a caller's wait loop does: look again after each turn that ends.
	r.run = func() error {
		sessionID := "sess-1"
		until := []agentrunner.State{agentrunner.StateDone, agentrunner.StateIdle}
		var died error
		for {
			held, err := supervise.HoldClaudeLogin(r.d, p, &sessionID, died)
			if err != nil || !held {
				supervise.CloseLoginHold(p, cmp.Or(err, died))
				return cmp.Or(err, died)
			}
			for died = agentrunner.ErrTimeout; errors.Is(died, agentrunner.ErrTimeout); {
				_, died = r.d.Runner.Wait(p.SessionOrDefault(), until, time.Millisecond)
			}
		}
	}
	return r
}

func (r *retryRig) set(t *testing.T, change func(*claudeauth.Snapshot)) {
	t.Helper()
	change(&r.snap)
	r.setAndLookAt(t, r.snap)
}

// succeed is a successful test request while the login works.
func (r *retryRig) succeed(t *testing.T) {
	t.Helper()
	r.snap.Successes++
	r.login.set(r.snap)
}

func (r *retryRig) delay(t *testing.T, want time.Duration) fakeDelay {
	t.Helper()
	got := receive(t, r.login.delays, "delay")
	if got.d != want {
		t.Fatalf("delay = %v, want %v", got.d, want)
	}
	return got
}

// nextTurnFails makes the turn the next "continue" starts end on a new error.
func (r *retryRig) nextTurnFails() {
	r.lines++
	r.runner.SetTurnError("iter-01", claudeauth.NewAgentError("t.jsonl", fmt.Sprint("retry-", r.lines), "authentication_failed", "", 401, time.Time{}))
}

// failedTry lets a successful test start the delay, ends it and waits for the
// hold that the failed turn brings.
func (r *retryRig) failedTry(t *testing.T, want time.Duration) {
	t.Helper()
	r.succeed(t)
	d := r.delay(t, want)
	r.nextTurnFails()
	close(d.due)
	r.waitContinued(t)
	r.waitHeld(t)
}

// release ends a blocking state, which sends "continue" at once.
func (r *retryRig) release(t *testing.T) {
	t.Helper()
	r.nextTurnFails()
	r.snap.State, r.snap.Blocking = claudeauth.StateLoggedIn, false
	r.snap.Releases++
	r.login.set(r.snap)
	r.waitContinued(t)
	r.waitHeld(t)
}

// The delay a restart interrupted runs for what is left of it, not in full.
func TestClaudeLoginResumedHoldWaitsOnlyForTheSavedDueTime(t *testing.T) {
	t.Parallel()
	r := newRetryRig(t, claudeauth.Snapshot{State: claudeauth.StateLoggedIn, Successes: 1})
	r.runner.SetTurnError("iter-01", claudeauth.AgentError{})
	p := supervise.LaunchParams{
		Label: "iter-01", Agent: agent.AgentClaude, Session: agentrunner.Session{Label: "iter-01", ID: "pane-1"},
		OnLoginHold: func(h *claudeauth.LoginHold) { r.holds <- h },
	}
	saved := claudeauth.LoginHold{Error: "authentication_failed", Status: 401, Tries: 1, Due: loginNow.Add(30 * time.Second)}
	r.run = func() error {
		sessionID := "sess-1"
		_, err := supervise.ResumeLoginHold(r.d, &p, &sessionID, saved, false)
		return err
	}
	r.start()

	d := r.delay(t, 30*time.Second)
	// The saved hold is reported again before the wait goes on.
	if h := receive(t, r.holds, "report of the saved hold"); h == nil || h.Working || !h.Due.Equal(saved.Due) {
		t.Fatalf("hold = %+v, want the saved one", h)
	}
	r.assertPrompts(t)
	close(d.due)

	r.waitContinued(t)
	if err := receive(t, r.result, "end of the wait"); err != nil {
		t.Fatalf("ResumeLoginHold: %v", err)
	}
	r.assertPrompts(t, "continue")
}

func continues(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "continue"
	}
	return out
}

func TestClaudeLoginHoldGivesUpAfterThreeDelayedTries(t *testing.T) {
	t.Parallel()
	r := newRetryRig(t, claudeauth.Snapshot{State: claudeauth.StateLoggedOut, Blocking: true})
	r.start()
	r.waitHeld(t)
	r.release(t)

	r.set(t, func(*claudeauth.Snapshot) {})
	if len(r.login.delays) != 0 {
		t.Fatal("a delay started before a successful test")
	}
	r.succeed(t)
	first := r.delay(t, time.Minute)
	r.set(t, func(*claudeauth.Snapshot) {})
	r.assertPrompts(t, continues(1)...)
	r.nextTurnFails()
	close(first.due)
	r.waitContinued(t)
	r.waitHeld(t)

	r.failedTry(t, 2*time.Minute)
	r.failedTry(t, 4*time.Minute)
	r.set(t, func(*claudeauth.Snapshot) {})
	select {
	case err := <-r.result:
		t.Fatalf("the hold ended before a successful test: %v", err)
	default:
	}
	// A success that also releases must not send one more "continue".
	r.snap.Releases++
	r.succeed(t)

	err := receive(t, r.result, "end of the hold")
	// A failed hold is over, so the run is not left reading as held.
	if h := receive(t, r.holds, "end of the failed hold"); h != nil {
		t.Errorf("hold = %+v, want it ended", h)
	}
	var retries *supervise.LoginRetriesError
	if !errors.As(err, &retries) {
		t.Fatalf("err = %v, want a LoginRetriesError", err)
	}
	want := "Claude login error: the agent still fails after 3 tries. Retry to start it again. Error: authentication_failed (status 401)."
	if err.Error() != want {
		t.Errorf("reason = %q, want %q", err.Error(), want)
	}
	r.assertPrompts(t, continues(4)...)
}

func TestClaudeLoginRetriesReasonNamesCodeAndStatusWhenSet(t *testing.T) {
	t.Parallel()
	const prefix = "Claude login error: the agent still fails after 3 tries. Retry to start it again. Error: "
	for _, tc := range []struct {
		code   string
		status int
		want   string
	}{
		{"", 401, "authentication_failed (status 401)."},
		{"token_expired", 403, "token_expired (status 403)."},
		{"", 0, "authentication_failed."},
	} {
		e := claudeauth.NewAgentError("t.jsonl", "line", "authentication_failed", tc.code, tc.status, time.Time{})
		if got := (&supervise.LoginRetriesError{Agent: e}).Error(); got != prefix+tc.want {
			t.Errorf("reason = %q, want %q", got, prefix+tc.want)
		}
	}
}

func TestClaudeLoginRetryCountResetsAfterACleanTurn(t *testing.T) {
	t.Parallel()
	r := newRetryRig(t, claudeauth.Snapshot{State: claudeauth.StateLoggedIn})
	r.start()
	r.waitHeld(t)
	r.failedTry(t, time.Minute)
	r.succeed(t)
	// No new error line: the turn this "continue" starts is clean.
	close(r.delay(t, 2*time.Minute).due)
	r.waitContinued(t)
	if h := receive(t, r.holds, "end of the hold"); h != nil {
		t.Fatalf("hold = %+v, want it ended", h)
	}
	if err := receive(t, r.result, "end of the first hold"); err != nil {
		t.Fatal(err)
	}

	r.nextTurnFails()
	r.start()
	r.waitHeld(t)
	r.succeed(t)
	r.delay(t, time.Minute)
	close(r.login.done)
	receive(t, r.result, "end of the second hold")
}

func TestClaudeLoginRetryCountResetsOnABlockingState(t *testing.T) {
	t.Parallel()
	r := newRetryRig(t, claudeauth.Snapshot{State: claudeauth.StateLoggedIn})
	r.start()
	r.waitHeld(t)
	r.failedTry(t, time.Minute)
	r.succeed(t)
	second := r.delay(t, 2*time.Minute)

	r.set(t, func(s *claudeauth.Snapshot) {
		s.State, s.Blocking = claudeauth.StateLoggedOut, true
		s.Blocks++
	})
	receive(t, second.dropped, "dropped delay")
	r.assertPrompts(t, continues(1)...)
	r.release(t)
	r.assertPrompts(t, continues(2)...)

	r.succeed(t)
	r.delay(t, time.Minute)
	close(r.login.done)
	receive(t, r.result, "end of the hold")
}

func TestClaudeLoginRetryStaysHeldWhileUnclear(t *testing.T) {
	t.Parallel()
	r := newRetryRig(t, claudeauth.Snapshot{State: claudeauth.StateLoggedIn})
	r.start()
	r.waitHeld(t)
	r.succeed(t)
	first := r.delay(t, time.Minute)
	r.set(t, func(s *claudeauth.Snapshot) { s.State = claudeauth.StateUnclear })
	close(first.due)
	r.set(t, func(*claudeauth.Snapshot) {})
	r.assertPrompts(t)

	// The success that ends the unclear state sends "continue" at once.
	r.snap.Successes++
	r.release(t)
	r.assertPrompts(t, continues(1)...)
	r.succeed(t)
	r.delay(t, time.Minute)
	close(r.login.done)
	receive(t, r.result, "end of the hold")
}
