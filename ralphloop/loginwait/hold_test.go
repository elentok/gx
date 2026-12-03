package loginwait

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/testutil/runnerfake"
)

const holdWait = 10 * time.Second

// fakeLogin is a Claude login a test moves by hand.
type fakeLogin struct {
	mu            sync.Mutex
	snap          claudeauth.Snapshot
	changed, done chan struct{}
	seen          map[string]bool
	// waits gets one value per Changed call: the hold has looked at the state.
	waits chan struct{}
	// delays gets each wait the hold starts on the login clock.
	delays chan fakeDelay
}

// fakeDelay is one wait on the manual login clock: closing due ends it, and
// dropped is closed when the hold gives it up.
type fakeDelay struct {
	d            time.Duration
	due, dropped chan struct{}
}

// loginNow is the manual login clock's time, which never moves.
var loginNow = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

func (f *fakeLogin) Now() time.Time { return loginNow }

func (f *fakeLogin) After(d time.Duration) (<-chan struct{}, func()) {
	delay := fakeDelay{d: d, due: make(chan struct{}), dropped: make(chan struct{})}
	f.delays <- delay
	return delay.due, sync.OnceFunc(func() { close(delay.dropped) })
}

func (f *fakeLogin) RetryDelays() []time.Duration {
	return []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}
}

func (f *fakeLogin) ReportAgentError(e claudeauth.AgentError) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	fresh := !f.seen[e.Key]
	f.seen[e.Key] = true
	return fresh
}

func (f *fakeLogin) Snapshot() claudeauth.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap
}

func (f *fakeLogin) Changed() <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	select {
	case f.waits <- struct{}{}:
	default:
	}
	return f.changed
}

func (f *fakeLogin) Done() <-chan struct{} { return f.done }

func (f *fakeLogin) set(s claudeauth.Snapshot) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snap = s
	close(f.changed)
	f.changed = make(chan struct{})
}

// heldRig is an idle agent whose turn ended on a login error, logged out.
type heldRig struct {
	d      deps.Deps
	runner *runnerfake.Runner
	login  *fakeLogin
	holds  chan *claudeauth.LoginHold
	result chan error
	dir    string
	one    ralphloop.OneIteration
	run    func() error
	// onHold, if set, runs inside the wait on each hold report.
	onHold func(*claudeauth.LoginHold)
}

func (r *heldRig) report(h *claudeauth.LoginHold) {
	if r.onHold != nil {
		r.onHold(h)
	}
	r.holds <- h
}

func newHeldRig(t *testing.T, front string) *heldRig {
	t.Helper()
	d, r, one, _ := idleIteration(t, front)
	login := &fakeLogin{
		snap:    claudeauth.Snapshot{State: claudeauth.StateLoggedOut, Blocking: true},
		changed: make(chan struct{}), done: make(chan struct{}),
		seen: map[string]bool{}, waits: make(chan struct{}, 1), delays: make(chan fakeDelay, 8),
	}
	d.ClaudeLogin, d.GuardPoll, d.Now = login, time.Millisecond, time.Now
	r.SetTurnError("iter-01", authFailed(401))
	r.PromptState = agentrunner.StateDone // each prompted turn ends at once
	rig := &heldRig{runner: r, login: login, holds: make(chan *claudeauth.LoginHold, 8), result: make(chan error, 1), dir: one.ScratchDir}
	one.StallNudgeDelay = time.Millisecond
	one.OnLoginHold = rig.report
	rig.d, rig.one = d, one
	rig.run = func() error { return wait(rig.d, rig.one, "") }
	return rig
}

func (r *heldRig) start() { go func() { r.result <- r.run() }() }

func receive[T any](t *testing.T, c <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(holdWait):
		t.Fatalf("no %s", what)
		panic("unreachable")
	}
}

func (r *heldRig) waitHeld(t *testing.T) {
	t.Helper()
	select {
	case h := <-r.holds:
		if h == nil || h.Error != "authentication_failed" || h.Status != 401 {
			t.Fatalf("hold = %+v, want the 401", h)
		}
	case err := <-r.result:
		t.Fatalf("wait ended without a hold: %v, prompts %q", err, r.runner.Prompts("iter-01"))
	case <-time.After(holdWait):
		t.Fatal("no hold")
	}
}

// waitContinued takes the hold's report that comes before a "continue".
func (r *heldRig) waitContinued(t *testing.T) {
	t.Helper()
	if h := receive(t, r.holds, "report before continue"); h == nil || !h.Working {
		t.Fatalf("hold = %+v, want a working one", h)
	}
}

// setAndLookAt moves the login and waits for the hold to read it again.
func (r *heldRig) setAndLookAt(t *testing.T, s claudeauth.Snapshot) {
	t.Helper()
	r.login.set(s)
	for range 2 {
		receive(t, r.login.waits, "look at the login")
	}
}

func (r *heldRig) assertPrompts(t *testing.T, want ...string) {
	t.Helper()
	if got := r.runner.Prompts("iter-01"); !slices.Equal(got, want) {
		t.Errorf("prompts = %q, want %q", got, want)
	}
}

func TestClaudeLoginHoldWaitsThenContinuesOnce(t *testing.T) {
	t.Parallel()
	r := newHeldRig(t, "")
	r.d.ClaudeLogin = r.login
	r.start()
	r.waitHeld(t)
	r.setAndLookAt(t, claudeauth.Snapshot{State: claudeauth.StateLoggedOut, Blocking: true})
	r.setAndLookAt(t, claudeauth.Snapshot{State: claudeauth.StateUnclear})
	r.assertPrompts(t)

	// The turn that "continue" starts ends on a new error line: held again.
	next := claudeauth.NewAgentError("t.jsonl", "line-2", "authentication_failed", "", 401, time.Time{})
	r.runner.SetTurnError("iter-01", next)
	r.login.set(claudeauth.Snapshot{Releases: 1})
	r.waitContinued(t)
	r.waitHeld(t) // the first hold's second report
	r.assertPrompts(t, "continue")

	// The old line starts no further hold; with no report the stall nudge follows.
	r.login.set(claudeauth.Snapshot{Releases: 2})
	r.waitContinued(t)
	if h := receive(t, r.holds, "end of the hold"); h != nil {
		t.Fatalf("hold = %+v, want it ended", h)
	}
	if err := receive(t, r.result, "end of the wait"); err != nil {
		t.Fatalf("WaitIterationFinished: %v", err)
	}
	got := r.runner.Prompts("iter-01")
	if len(got) < 2 || got[0] != "continue" || got[1] != "continue" || slices.Contains(got[2:], "continue") {
		t.Errorf("prompts = %q, want exactly two continues first", got)
	}
	if len(r.holds) != 0 {
		t.Errorf("%d more hold changes", len(r.holds))
	}
	log, _, err := runlog.ReadEvents(r.dir, "epic")
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, e := range log {
		if e.Type == "login-held" || e.Type == "resumed" {
			types = append(types, e.Type)
		}
	}
	if want := []string{"login-held", "login-held", "resumed"}; !slices.Equal(types, want) {
		t.Errorf("run log = %q, want %q", types, want)
	}
}

func TestClaudeLoginHoldSkippedByAFinishedReport(t *testing.T) {
	t.Parallel()
	r := newHeldRig(t, finished)
	if err := r.run(); err != nil {
		t.Fatalf("WaitIterationFinished: %v", err)
	}
	r.assertPrompts(t)
	if len(r.holds) != 0 {
		t.Errorf("held %d times, want none", len(r.holds))
	}
}

func TestClaudeLoginHoldEndsWithAStoppedSessionAndNoNudge(t *testing.T) {
	t.Parallel()
	r := newHeldRig(t, "")
	r.start()
	r.waitHeld(t)
	if err := r.runner.Stop(agentrunner.Session{Label: "iter-01", ID: "pane-1"}); err != nil {
		t.Fatal(err)
	}
	if err := receive(t, r.result, "end of the wait"); err == nil {
		t.Error("err = nil, want the gone session's error")
	}
	r.assertPrompts(t)
}

// The conflict resolver's finish timeout is the caller of this: a hold that
// outlasts it must not time the agent out.
func TestClaudeLoginHoldTimeDoesNotUseUpTheFinishTimeout(t *testing.T) {
	t.Parallel()
	r := newHeldRig(t, "")
	const timeoutMs = 20
	p := supervise.LaunchParams{
		Label: "iter-01", Agent: agent.AgentClaude, Session: agentrunner.Session{Label: "iter-01", ID: "pane-1"},
		FinishTimeoutMs: timeoutMs,
		OnLoginHold:     func(h *claudeauth.LoginHold) { r.holds <- h },
	}
	r.run = func() error { return supervise.WaitForFinish(r.d, p, "sess-1") }
	r.start()
	r.waitHeld(t)
	// Each look comes at least one GuardPoll after the last, so these outlast
	// the timeout.
	for range 2 * timeoutMs {
		receive(t, r.login.waits, "look at the login")
	}
	r.login.set(claudeauth.Snapshot{Releases: 1})
	r.waitContinued(t)
	if h := receive(t, r.holds, "end of the hold"); h != nil {
		t.Fatalf("hold = %+v, want it ended", h)
	}
	if err := receive(t, r.result, "end of the wait"); err != nil {
		t.Fatalf("WaitForFinish: %v", err)
	}
	r.assertPrompts(t, "continue")
}

func TestClaudeLoginHoldEndsWhenTheServerStops(t *testing.T) {
	t.Parallel()
	for _, loop := range []string{"WaitIterationFinished", "WaitForFinish"} {
		t.Run(loop, func(t *testing.T) {
			t.Parallel()
			r := newHeldRig(t, "")
			if loop == "WaitForFinish" {
				p := supervise.LaunchParams{
					Label: "iter-01", Agent: agent.AgentClaude, Session: agentrunner.Session{Label: "iter-01", ID: "pane-1"},
					OnLoginHold: func(h *claudeauth.LoginHold) { r.holds <- h },
				}
				r.run = func() error { return supervise.WaitForFinish(r.d, p, "sess-1") }
			}
			r.start()
			r.waitHeld(t)
			close(r.login.done)
			if err := receive(t, r.result, "end of the wait"); !errors.Is(err, supervise.ErrServerStopping) {
				t.Errorf("err = %v, want ErrServerStopping", err)
			}
			r.assertPrompts(t)
		})
	}
}
