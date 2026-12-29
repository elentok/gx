// Package loginflows tests the claude-login fixture: its shapes, controls and sign-in.
package loginflows

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

const signInPath = "/v1/web/claude-login/sign-in/"

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, nil))
}

// signInFlow drives the sign-in routes of one logged-out fixture.
type signInFlow struct {
	r       *fixturetest.Running
	web     *fixturetest.Web
	started int
}

func startSignInFlow(t *testing.T) *signInFlow {
	t.Helper()
	r := fixturetest.StartWith(t, "claude-login", nil, "--shape", "logged-out")
	return &signInFlow{r: r, web: r.Web(t)}
}

func (f *signInFlow) claude(t *testing.T, action, value string) {
	t.Helper()
	if err := fixturectl.ApplyClaude(f.r.Output, action, value); err != nil {
		t.Fatalf("claude %s %s: %v", action, value, err)
	}
}

func (f *signInFlow) post(t *testing.T, route string, body any) claudelogin.ClaudeSignIn {
	t.Helper()
	// ok is false for a refusal too; data is "<status>: <body>".
	data, ok := f.web.Try(t, signInPath+route, body)
	_, answer, _ := strings.Cut(data, " ")
	var res claudelogin.ClaudeSignInResult
	if err := json.Unmarshal([]byte(answer), &res); !ok || err != nil || res.SignIn == nil {
		t.Fatalf("POST %s = %s (ok = %v, err = %v), want a sign-in", route, data, ok, err)
	}
	return *res.SignIn
}

// start sets mode, starts a sign-in and returns it once its process has read
// the mode, so a later mode change cannot reach it.
func (f *signInFlow) start(t *testing.T, mode string) {
	t.Helper()
	f.claude(t, "sign-in", mode)
	f.post(t, "start", nil)
	f.started++
	if !testutil.Poll(f.r.BudgetLeft(), 100*time.Millisecond, func() bool { return f.signInCalls(t) == f.started }) {
		t.Fatalf("%s: auth login calls = %d, want %d", mode, f.signInCalls(t), f.started)
	}
}

func (f *signInFlow) signInCalls(t *testing.T) int {
	t.Helper()
	return len(f.signInPIDs(t))
}

// signInPIDs is the process of each `auth login` so far, oldest first.
func (f *signInFlow) signInPIDs(t *testing.T) (pids []int) {
	t.Helper()
	data, err := os.ReadFile(f.r.ClaudeLogin.CallsFile)
	if err != nil {
		t.Fatal(err)
	}
	for line := range bytes.Lines(data) {
		var c claudefake.Call
		if err := json.Unmarshal(line, &c); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		if c.Program == "claude" && len(c.Args) >= 2 && slices.Equal(c.Args[len(c.Args)-2:], []string{"auth", "login"}) {
			pids = append(pids, c.PID)
		}
	}
	return pids
}

func (f *signInFlow) read(t *testing.T) claudelogin.ClaudeSignIn {
	t.Helper()
	var res claudelogin.ClaudeSignInResult
	f.web.Get(t, signInPath, &res)
	if res.SignIn == nil {
		t.Fatalf("GET %s = %+v, want a sign-in", signInPath, res)
	}
	return *res.SignIn
}

func (f *signInFlow) wait(t *testing.T, state claudelogin.ClaudeSignInState) (got claudelogin.ClaudeSignIn) {
	t.Helper()
	if !testutil.Poll(f.r.BudgetLeft(), 100*time.Millisecond, func() bool {
		got = f.read(t)
		return got.State == state
	}) {
		t.Fatalf("sign-in = %+v, want state %s", got, state)
	}
	return got
}

func (f *signInFlow) sendCode(t *testing.T) {
	t.Helper()
	f.post(t, "code", claudelogin.ClaudeSignInCode{Code: "x"})
}

func (f *signInFlow) wantFailed(t *testing.T, reason string) {
	t.Helper()
	if got := f.wait(t, claudelogin.ClaudeSignInStateFailed); got.Reason != reason {
		t.Fatalf("reason = %q, want %q", got.Reason, reason)
	}
}

// ok goes last: it logs the fixture in.
// Large: a sign-in mode could end in the wrong web state; only a real server driving the fake `claude auth login` shows it.
func TestClaudeLoginFixtureSignInModes(t *testing.T) {
	t.Parallel()
	f := startSignInFlow(t)

	f.start(t, claudefake.SignInBadCode)
	if got := f.wait(t, claudelogin.ClaudeSignInStateLink); got.Link != claudefake.SignInURL {
		t.Fatalf("link = %q, want %q", got.Link, claudefake.SignInURL)
	}
	f.sendCode(t)
	if got := f.wait(t, claudelogin.ClaudeSignInStateBadCode); got.Problem != claudefake.SignInBadLine {
		t.Fatalf("problem = %q, want %q", got.Problem, claudefake.SignInBadLine)
	}
	f.post(t, "cancel", nil)

	f.start(t, claudefake.SignInRefusedCode)
	f.wait(t, claudelogin.ClaudeSignInStateLink)
	f.sendCode(t)
	f.wantFailed(t, claudefake.SignInRefusal)

	f.start(t, claudefake.SignInFail)
	f.wantFailed(t, claudefake.SignInFailure)

	f.start(t, claudefake.SignInHoldLink)
	f.wait(t, claudelogin.ClaudeSignInStateStarting)
	f.post(t, "cancel", nil)

	f.start(t, claudefake.SignInOK)
	f.wait(t, claudelogin.ClaudeSignInStateLink)
	f.sendCode(t)
	if got := f.wait(t, claudelogin.ClaudeSignInStateSuccess); got.Email != claudefake.SignInEmail {
		t.Fatalf("email = %q, want %q", got.Email, claudefake.SignInEmail)
	}
	if n := f.signInCalls(t); n != f.started {
		t.Fatalf("auth login calls = %d, want one per sign-in (%d)", n, f.started)
	}
}

// Large: a restart could orphan the auth login process or lose the fake state; only a real server restart shows it.
func TestClaudeLoginFixtureSignInRestart(t *testing.T) {
	t.Parallel()
	f := startSignInFlow(t)

	f.start(t, claudefake.SignInOK)
	f.wait(t, claudelogin.ClaudeSignInStateLink)
	old := f.signInPIDs(t)[0]
	if err := syscall.Kill(old, 0); err != nil {
		t.Fatalf("auth login %d before the restart: %v", old, err)
	}

	f.claude(t, "restart", "")

	if !testutil.Poll(f.r.BudgetLeft(), 100*time.Millisecond, func() bool {
		return errors.Is(syscall.Kill(old, 0), syscall.ESRCH)
	}) {
		t.Fatalf("auth login %d outlived the restart", old)
	}
	f.wantFailed(t, "gx restarted. Your login did not change.")
	// The new server has the same fake state and control files.
	f.start(t, claudefake.SignInFail)
	f.wantFailed(t, claudefake.SignInFailure)

	f.r.Stop(t)
	ctx, cancel := context.WithTimeout(context.Background(), f.r.BudgetLeft())
	defer cancel()
	if h, err := apiclient.New(f.r.Socket).Handshake(ctx); err == nil {
		t.Fatalf("server %d still answers after the fixture stopped", h.Pid)
	}
}

// `gx server restart` run from the printed env must start the new server under
// the fixture's server env, not the caller's: the fake claude and security stay.
// Large: `gx server restart` could drop the fakes from the new server's env; only the gx binary restarting a real server shows it.
func TestClaudeLoginFixtureCLIRestartKeepsTheFakes(t *testing.T) {
	t.Parallel()
	f := startSignInFlow(t)
	calls := f.r.ClaudeLogin.CallsFile
	securityBefore := countCalls(t, calls, "security")

	f.r.Gx(t, "server", "restart")

	f.start(t, claudefake.SignInFail)
	f.wantFailed(t, claudefake.SignInFailure)
	if !testutil.Poll(f.r.BudgetLeft(), 100*time.Millisecond, func() bool {
		return countCalls(t, calls, "security") > securityBefore
	}) {
		t.Fatalf("security calls = %d after the restart, want more than %d", countCalls(t, calls, "security"), securityBefore)
	}

	f.r.Stop(t)
	ctx, cancel := context.WithTimeout(context.Background(), f.r.BudgetLeft())
	defer cancel()
	if h, err := apiclient.New(f.r.Socket).Handshake(ctx); err == nil {
		t.Fatalf("server %d still answers after the fixture stopped", h.Pid)
	}
}

// Only the time limits tell no-link and hold-code from a mode that ends on its
// own.
// Large: a sign-in with no link or a stuck code could never fail or expire; only a real server on the fake clock fires the limits.
func TestClaudeLoginFixtureSignInTimeLimits(t *testing.T) {
	t.Parallel()
	f := startSignInFlow(t)

	f.start(t, claudefake.SignInNoLink)
	f.wait(t, claudelogin.ClaudeSignInStateStarting)
	f.claude(t, "advance", "60s")
	f.wantFailed(t, "Claude showed no sign-in link.")

	f.start(t, claudefake.SignInHoldCode)
	f.wait(t, claudelogin.ClaudeSignInStateLink)
	f.sendCode(t)
	f.wait(t, claudelogin.ClaudeSignInStateChecking)
	f.claude(t, "advance", "15m")
	f.wait(t, claudelogin.ClaudeSignInStateExpired)
}
