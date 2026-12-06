package claudelogin

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/nativerunner/turnerror"
	"github.com/elentok/gx/server/procgroup"
)

// testDirName is the empty folder under the state folder the test request runs
// in, so no project's files or settings reach it.
const testDirName = "claude-login-test"

// testArgs make the smallest call that still proves the login works.
var testArgs = []string{
	"-p", "Reply ok", "--model", "haiku", "--no-session-persistence", "--tools", "",
	"--setting-sources", "", "--strict-mcp-config", "--system-prompt", "Reply ok",
	"--output-format", "stream-json", "--verbose",
}

// Outcome is what CheckAgain learned.
type Outcome string

const (
	OutcomeLocked    Outcome = "still-locked"
	OutcomeLoggedOut Outcome = "logged-out"
	OutcomeOK        Outcome = "ok"
	// OutcomeUnknown says the test could not tell; the state is kept.
	OutcomeUnknown Outcome = "unknown"
)

// testRun is one test request and what was made of it.
type testRun struct {
	done    chan struct{} // closed once outcome is set and applied
	outcome Outcome
	// locks is the count of locked keychain readings when the run began; a later
	// one drops the result.
	locks uint64
	// periodic is set while only the schedule asked for the run. Anything else is
	// a trigger, which is tried again after an unclear result.
	periodic bool
}

// testResult is what one `claude -p` run said; the zero value is unclear.
type testResult struct {
	ok         bool
	loginError bool
	status     int // the HTTP status of a login error, zero when none
}

// Trigger checks and then tests the login, without waiting for either.
func (l *Login) Trigger(reason string) {
	l.log.Debug("Claude login test", "reason", reason)
	l.join(true)
}

// CheckAgain checks and tests the login and waits for the answer. The error is
// ctx's, or the server's end.
func (l *Login) CheckAgain(ctx context.Context) (Outcome, error) {
	p := l.join(true)
	if p == nil {
		return OutcomeUnknown, l.ctx.Err()
	}
	if err := wait(ctx, p.done); err != nil {
		return OutcomeUnknown, err
	}
	if p.run == nil {
		if l.Status().State == StateLocked {
			return OutcomeLocked, nil
		}
		return OutcomeUnknown, l.ctx.Err()
	}
	if err := wait(ctx, p.run.done); err != nil {
		return OutcomeUnknown, err
	}
	return p.run.outcome, l.ctx.Err()
}

func wait(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// testDue starts the test the check that just ended calls for, if any. forced
// means a caller asked for one. The caller holds probing and mu.
func (l *Login) testDue(prev Status, kc keychain, forced bool) *testRun {
	s := l.status
	// A locked keychain skips the test, and only a pass that found it unlocked
	// may test a locked state.
	if l.stopped || s.State == StateNotApplicable || kc == keychainShut || (s.State == StateLocked && kc != keychainOpen) {
		return nil
	}
	unlocked := prev.State == StateLocked && kc == keychainOpen
	loggedBackIn := prev.Known && !prev.LoggedIn && s.LoggedIn
	newExpiry := prev.Known && !prev.ExpiresAt.Equal(s.ExpiresAt)
	undeclared := s.Known && !s.LoggedIn && !s.State.Blocking()
	switch {
	case forced || l.retry || unlocked || loggedBackIn || newExpiry || undeclared:
		return l.startTest(false)
	case periodic(s) && l.clock.Now().Sub(l.lastTest) >= l.opts.TestInterval:
		return l.startTest(true)
	}
	return nil
}

// periodic reports whether s is tested on a schedule, to learn that it ended.
func periodic(s Status) bool {
	return s.State == StateUnclear || (s.State == StateLoggedOut && s.LoggedIn)
}

// startTest starts a test request, or joins the one running. The caller holds mu.
func (l *Login) startTest(isPeriodic bool) *testRun {
	if l.test != nil {
		l.test.periodic = l.test.periodic && isPeriodic
		return l.test
	}
	if l.ctx.Err() != nil {
		return nil
	}
	run := &testRun{done: make(chan struct{}), outcome: OutcomeUnknown, locks: l.locks, periodic: isPeriodic}
	l.test, l.retry, l.lastTest = run, false, l.clock.Now()
	l.checks.Add(1)
	go l.runTest(run)
	return run
}

func (l *Login) runTest(run *testRun) {
	defer l.checks.Done()
	result, err := l.request()
	if err != nil && l.ctx.Err() == nil {
		l.log.Warn("Claude login test", "err", err)
	}
	l.probing.Lock()
	defer l.probing.Unlock()
	l.settle(run, result)
	l.mu.Lock()
	l.test = nil
	l.mu.Unlock()
	close(run.done)
	l.wake()
}

// request runs `claude -p` once. An error means the result is unclear.
func (l *Login) request() (testResult, error) {
	claude, err := l.lookPath("claude")
	if err != nil {
		return testResult{}, err
	}
	dir := filepath.Join(filepath.Dir(l.path), testDirName)
	if err := os.RemoveAll(dir); err != nil {
		return testResult{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return testResult{}, err
	}
	// A real timer: the limit is on the process, not on the login clock.
	ctx, cancel := context.WithTimeout(l.ctx, l.opts.TestTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, claude, testArgs...)
	cmd.Env, cmd.Dir, cmd.WaitDelay = l.env, dir, outputDelay
	procgroup.Configure(cmd)
	cmd.Cancel = func() error {
		procgroup.Stop(cmd.Process.Pid, outputDelay)
		return nil
	}
	// A failed request exits 1 and says why on stdout, so that is read first.
	out, runErr := cmd.Output()
	if ctx.Err() != nil {
		return testResult{}, fmt.Errorf("claude -p was stopped: %w", ctx.Err())
	}
	result, ok := parseTestOutput(out)
	if !ok {
		return testResult{}, fmt.Errorf("claude -p gave no result: %w", runErr)
	}
	return result, nil
}

// parseTestOutput reads the stream-json of one run; ok is false with no final
// result line. Other lines, `api_retry` ones included, say nothing.
func parseTestOutput(out []byte) (result testResult, ok bool) {
	type line struct {
		turnerror.Line
		Type string `json:"type"`
		// IsErr shadows Line.IsError, to tell a result with no is_error from one
		// that says false.
		IsErr *bool `json:"is_error"`
	}
	var tracker turnerror.Tracker
	var final line
	for raw := range bytes.Lines(out) {
		var l line
		if json.Unmarshal(raw, &l) != nil {
			continue
		}
		switch l.Type {
		case "assistant":
			tracker.Reply("", l.Line)
		case "result":
			if l.IsErr == nil {
				continue
			}
			final = l
			final.IsError = *l.IsErr
			tracker.Result("", final.Line)
		}
	}
	if final.IsErr == nil {
		return testResult{}, false
	}
	if !final.IsError {
		return testResult{ok: true}, true
	}
	// The tracker keeps the reply's code and status when a reply failed; the
	// result's own, when it has them, win here as they always did.
	e, _ := tracker.TurnError()
	code := cmp.Or(final.APIError, final.APIErrorCamel, e.Code)
	status := cmp.Or(final.APIErrorStatus, e.Status)
	return testResult{loginError: claudeauth.IsLoginError(e.Name, code, status), status: status}, true
}

// firstOf is the first value that is not zero.
func firstOf[T comparable](values ...T) T {
	var zero T
	for _, v := range values {
		if v != zero {
			return v
		}
	}
	return zero
}

// settle moves the state by one result. The caller holds probing, so no check
// runs in between.
func (l *Login) settle(run *testRun, result testResult) {
	l.mu.Lock()
	next, locked, over := l.status, l.locks != run.locks, l.stopped || l.status.State == StateNotApplicable
	l.mu.Unlock()
	switch {
	case l.ctx.Err() != nil || over:
	case locked:
		run.outcome = OutcomeLocked
	case result.ok:
		next.State, run.outcome = StateLoggedIn, OutcomeOK
		l.apply(next, false, true)
	case result.loginError:
		l.settleLoginError(run, next, result.status)
	default:
		l.retryTrigger(run)
	}
}

// settleLoginError classifies a login error by a status read made after it.
func (l *Login) settleLoginError(run *testRun, prev Status, status int) {
	claude, err := l.lookPath("claude")
	var read *authStatus
	if err == nil {
		read, err = l.readStatus(l.ctx, claude)
	}
	if l.ctx.Err() != nil {
		return
	}
	if err != nil {
		l.log.Warn("Claude login", "err", err)
	}
	next := prev
	if read != nil {
		var applies bool
		if next, applies = derive(prev, keychainUnknown, read); !applies {
			l.apply(next, true, false)
			return
		}
	}
	switch {
	case status == 0 || (read != nil && !read.LoggedIn):
		next.State = StateLoggedOut
	case read == nil:
		// A status that cannot be read leaves a 401 unclassified.
		l.retryTrigger(run)
		return
	case prev.State == StateLoggedOut:
		next.State = StateLoggedOut
	case prev.State != StateUnclear:
		next.State, next.UnclearSince = StateUnclear, l.clock.Now()
	case l.clock.Now().Sub(prev.UnclearSince) >= l.opts.UnclearWindow:
		next.State = StateLoggedOut
	}
	if next.State == StateLoggedOut {
		run.outcome = OutcomeLoggedOut
	}
	l.apply(next, false, false)
}

// retryTrigger makes the next check test again, unless only the schedule asked.
func (l *Login) retryTrigger(run *testRun) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.retry = l.retry || !run.periodic
}
