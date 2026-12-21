package claudelogin_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/claudefake"
)

const signInCode = "the-code#the-state"

// startSignInServer is a server over a fake whose `auth login` goes as mode,
// with the first check done.
func startSignInServer(t *testing.T, fake *claudefake.Fake, mode string, opts ...func(*server.Config)) *claudelogin.Login {
	t.Helper()
	fake.Update(func(s *claudefake.State) { s.SignIn = mode })
	h := start(t, fake, opts...)
	waitStatus(t, h, "the first check", func(s claudelogin.Status) bool { return s.Known })
	login := h.Server.ClaudeLogin()
	cancelAtEnd(t, login)
	return login
}

// cancelAtEnd keeps a fake `auth login` from outliving its test.
func cancelAtEnd(t *testing.T, login *claudelogin.Login) {
	t.Cleanup(func() { _ = login.SignIns().Cancel() })
}

func startSignIn(t *testing.T, login *claudelogin.Login) claudelogin.SignIn {
	t.Helper()
	got, err := login.SignIns().Start()
	if err != nil || got.ID == "" {
		t.Fatalf("Start() = %+v, %v; want a sign-in with an id", got, err)
	}
	return got
}

func waitSignIn(t *testing.T, login *claudelogin.Login, want claudelogin.SignInState) claudelogin.SignIn {
	t.Helper()
	var got claudelogin.SignIn
	servertest.WaitState(t, wait, "sign-in "+string(want), func() (bool, string) {
		got, _ = login.SignIns().Read()
		return got.State == want, string(got.State) + " " + got.Reason
	})
	return got
}

// submitAtLink starts a sign-in and sends it a code once it has its link.
func submitAtLink(t *testing.T, login *claudelogin.Login) {
	t.Helper()
	startSignIn(t, login)
	waitSignIn(t, login, claudelogin.SignInLink)
	if err := login.SignIns().SubmitCode(signInCode); err != nil {
		t.Fatal(err)
	}
}

func signInCalls(fake *claudefake.Fake) []claudefake.Call {
	return slices.DeleteFunc(fake.Calls(), func(c claudefake.Call) bool {
		return c.Program != "claude" || !slices.Contains(c.Args, "login")
	})
}

func TestClaudeLoginSignInRunsOneQuietAuthLogin(t *testing.T) {
	fake := claudefake.New(t)
	opened := filepath.Join(t.TempDir(), "opened")
	opener := filepath.Join(t.TempDir(), "opener")
	if err := os.WriteFile(opener, []byte("#!/bin/sh\n: > '"+opened+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	login := startSignInServer(t, fake, claudefake.SignInHoldCode,
		func(c *server.Config) { c.Env = append(c.Env, "BROWSER="+opener) })

	first := startSignIn(t, login)
	linked := waitSignIn(t, login, claudelogin.SignInLink)
	second := startSignIn(t, login)

	if linked.Link != claudefake.SignInURL || !login.SignIns().IsOpen() {
		t.Fatalf("link = %q, open = %t", linked.Link, login.SignIns().IsOpen())
	}
	if second != linked || second.ID != first.ID {
		t.Fatalf("second Start = %+v, want the open %+v", second, linked)
	}
	calls := signInCalls(fake)
	if len(calls) != 1 {
		t.Fatalf("auth login calls = %+v, want one", calls)
	}
	want := []string{"--settings", `{"env":{"BROWSER":"/usr/bin/true"}}`, "auth", "login"}
	if got := calls[0]; !slices.Equal(got.Args, want) || got.Browser != "/usr/bin/true" || got.FullSignInLink != "1" {
		t.Fatalf("call = %+v", got)
	}
	if _, err := os.Stat(opened); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("an opener ran: %v", err)
	}
}

func TestClaudeLoginSignInStaysStartingWithNoLink(t *testing.T) {
	for _, mode := range []string{claudefake.SignInHoldLink, claudefake.SignInNoLink} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			fake := claudefake.New(t)
			login := startSignInServer(t, fake, mode)

			startSignIn(t, login)
			servertest.WaitFor(t, wait, "the auth login call", func() bool { return len(signInCalls(fake)) == 1 })

			moved := servertest.Poll(quiet, func() bool {
				got, _ := login.SignIns().Read()
				return got.State != claudelogin.SignInStarting
			})
			if got, ok := login.SignIns().Read(); moved || !ok || got.Link != "" || !login.SignIns().IsOpen() {
				t.Fatalf("sign-in = %+v, %t; want an open one still starting", got, ok)
			}
			if err := login.SignIns().SubmitCode(signInCode); !errors.Is(err, claudelogin.ErrNoSignIn) {
				t.Fatalf("SubmitCode with no link = %v", err)
			}
		})
	}
}

func TestClaudeLoginSignInRefusesWithNoSignIn(t *testing.T) {
	fake := claudefake.New(t)
	login := startSignInServer(t, fake, claudefake.SignInOK)

	if got, ok := login.SignIns().Read(); ok || login.SignIns().IsOpen() {
		t.Fatalf("before any sign-in: %+v, %t", got, ok)
	}
	if err := login.SignIns().SubmitCode(signInCode); !errors.Is(err, claudelogin.ErrNoSignIn) {
		t.Errorf("SubmitCode = %v, want ErrNoSignIn", err)
	}
	if err := login.SignIns().Cancel(); !errors.Is(err, claudelogin.ErrNoSignIn) {
		t.Errorf("Cancel = %v, want ErrNoSignIn", err)
	}
}

func TestClaudeLoginSignInRefusesASecondCode(t *testing.T) {
	fake := claudefake.New(t)
	login := startSignInServer(t, fake, claudefake.SignInHoldCode)
	submitAtLink(t, login)

	if err := login.SignIns().SubmitCode(signInCode); !errors.Is(err, claudelogin.ErrSignInChecking) {
		t.Fatalf("second SubmitCode = %v, want ErrSignInChecking", err)
	}
	if got := waitSignIn(t, login, claudelogin.SignInChecking); got.Link != claudefake.SignInURL {
		t.Fatalf("sign-in = %+v", got)
	}
}

func TestClaudeLoginSignInShowsABadCodeAndTakesAnother(t *testing.T) {
	fake := claudefake.New(t)
	login := startSignInServer(t, fake, claudefake.SignInBadCode)
	var mu sync.Mutex
	var states []claudelogin.SignInState
	login.SignIns().OnChange(func() {
		got, _ := login.SignIns().Read()
		mu.Lock()
		defer mu.Unlock()
		states = append(states, got.State)
	})
	seen := func() []claudelogin.SignInState {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(states)
	}
	submitAtLink(t, login)

	got := waitSignIn(t, login, claudelogin.SignInBadCode)
	if got.Problem != claudefake.SignInBadLine || got.Link != claudefake.SignInURL || !login.SignIns().IsOpen() {
		t.Fatalf("sign-in = %+v", got)
	}
	if err := login.SignIns().SubmitCode(signInCode); err != nil {
		t.Fatalf("second code = %v", err)
	}
	want := []claudelogin.SignInState{
		claudelogin.SignInStarting, claudelogin.SignInLink,
		claudelogin.SignInChecking, claudelogin.SignInBadCode,
		claudelogin.SignInChecking, claudelogin.SignInBadCode,
	}
	servertest.WaitState(t, wait, "every change told", func() (bool, string) {
		now := seen()
		return slices.Equal(now, want), slicesText(now)
	})
}

func slicesText(states []claudelogin.SignInState) string {
	var b bytes.Buffer
	for _, s := range states {
		b.WriteString(string(s) + " ")
	}
	return b.String()
}

func TestClaudeLoginSignInFailsWithClaudesReason(t *testing.T) {
	t.Run("a refused code, said before the exit", func(t *testing.T) {
		fake := claudefake.New(t)
		fake.Update(func(s *claudefake.State) { s.SignInExitDelay = quiet })
		login := startSignInServer(t, fake, claudefake.SignInRefusedCode)
		var mu sync.Mutex
		bad := false
		login.SignIns().OnChange(func() {
			got, _ := login.SignIns().Read()
			mu.Lock()
			defer mu.Unlock()
			bad = bad || got.State == claudelogin.SignInBadCode
		})
		submitAtLink(t, login)

		got := waitSignIn(t, login, claudelogin.SignInFailed)
		mu.Lock()
		defer mu.Unlock()
		if got.Reason != claudefake.SignInRefusal || bad || login.SignIns().IsOpen() {
			t.Fatalf("sign-in = %+v, reported bad-code %t", got, bad)
		}
	})
	t.Run("a failure with no link, then a new sign-in", func(t *testing.T) {
		fake := claudefake.New(t)
		login := startSignInServer(t, fake, claudefake.SignInFail)
		first := startSignIn(t, login)

		got := waitSignIn(t, login, claudelogin.SignInFailed)
		if got.Reason != claudefake.SignInFailure || got.Link != "" || got.ID != first.ID {
			t.Fatalf("sign-in = %+v", got)
		}
		if next := startSignIn(t, login); next.ID == first.ID {
			t.Fatalf("the next sign-in kept the id %q", next.ID)
		}
		waitSignIn(t, login, claudelogin.SignInFailed)
	})
}

func TestClaudeLoginSignInCancelKillsTheProcessGroup(t *testing.T) {
	fake := claudefake.New(t)
	login := startSignInServer(t, fake, claudefake.SignInHoldCode)
	before := login.Status()
	startSignIn(t, login)
	waitSignIn(t, login, claudelogin.SignInLink)
	pid := signInCalls(fake)[0].PID
	if group, err := syscall.Getpgid(pid); err != nil || group != pid {
		t.Fatalf("group of %d = %d, %v; want its own", pid, group, err)
	}

	if err := login.SignIns().Cancel(); err != nil {
		t.Fatal(err)
	}

	if err := syscall.Kill(-pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("the process group is still there: %v", err)
	}
	if got, _ := login.SignIns().Read(); got.State != claudelogin.SignInCancelled || login.SignIns().IsOpen() {
		t.Errorf("sign-in = %+v", got)
	}
	if got := login.Status(); got.State != before.State || got.Email != before.Email {
		t.Errorf("status = %+v, want unchanged %+v", got, before)
	}
	if err := login.SignIns().Cancel(); !errors.Is(err, claudelogin.ErrNoSignIn) {
		t.Errorf("second Cancel = %v, want ErrNoSignIn", err)
	}
}

func TestClaudeLoginSignInCancelAfterTheLoginIsSavedIsTooLate(t *testing.T) {
	fake := claudefake.New(t)
	login := startSignInServer(t, fake, claudefake.SignInOK)
	fake.Update(func(s *claudefake.State) { s.StatusHang = true })
	before := len(statusCalls(fake))
	submitAtLink(t, login)
	// The check of the new login only starts once the process has exited and the login is saved.
	servertest.WaitFor(t, wait, "the held check", func() bool { return len(statusCalls(fake)) > before })

	if err := login.SignIns().Cancel(); !errors.Is(err, claudelogin.ErrSignInSaved) {
		t.Errorf("Cancel = %v, want ErrSignInSaved", err)
	}
	if got, _ := login.SignIns().Read(); got.State != claudelogin.SignInChecking {
		t.Errorf("state after Cancel = %q, want checking", got.State)
	}
	fake.Update(func(s *claudefake.State) { s.StatusHang = false })
	waitSignIn(t, login, claudelogin.SignInSuccess)
}

func statusCalls(fake *claudefake.Fake) []claudefake.Call {
	var calls []claudefake.Call
	for _, c := range fake.Calls() {
		if c.Program == "claude" && len(c.Args) >= 2 && c.Args[0] == "auth" && c.Args[1] == "status" {
			calls = append(calls, c)
		}
	}
	return calls
}

func TestClaudeLoginSignInSuccessSendsOneTestRequest(t *testing.T) {
	fake := claudefake.New(t)
	login := startSignInServer(t, fake, claudefake.SignInOK)
	submitAtLink(t, login)

	got := waitSignIn(t, login, claudelogin.SignInSuccess)
	if got.Email != claudefake.SignInEmail || got.Plan != claudefake.SignInPlan || got.TicketWaiting || login.SignIns().IsOpen() {
		t.Fatalf("sign-in = %+v", got)
	}
	servertest.WaitFor(t, wait, "the test request", func() bool { return len(testRequests(fake)) == 1 })
	if servertest.Poll(quiet, func() bool { return len(testRequests(fake)) > 1 }) {
		t.Fatalf("test requests = %d, want one", len(testRequests(fake)))
	}
}

func TestClaudeLoginSignInStaysSuccessWhileTheTestFails(t *testing.T) {
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.LoggedIn, s.API = false, claudefake.APIRefresh401 })
	login := startSignInServer(t, fake, claudefake.SignInOK)
	servertest.WaitFor(t, wait, "the logout", func() bool { return login.Status().State == claudelogin.StateLoggedOut })
	sent := len(testRequests(fake))
	submitAtLink(t, login)

	waitSignIn(t, login, claudelogin.SignInSuccess)
	servertest.WaitFor(t, wait, "another test request", func() bool { return len(testRequests(fake)) > sent })
	if _, err := login.CheckAgain(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := login.SignIns().Read(); got.State != claudelogin.SignInSuccess || !login.Snapshot().Blocking {
		t.Fatalf("sign-in = %+v, login = %+v; want success and still blocking", got, login.Snapshot())
	}
}

// A Login of its own, so the test holds TicketsWaiting, the log and the state
// folder.
func TestClaudeLoginSignInAsksForWaitingTicketsAndKeepsSecrets(t *testing.T) {
	fake := claudefake.New(t)
	stateDir := t.TempDir()
	var logged bytes.Buffer
	sentWhenAsked := -1
	login := claudelogin.New(claudelogin.Deps{
		Env: append(fake.Env(), "HOME="+t.TempDir()), LookPath: fake.LookPath, StateDir: stateDir,
		Log:            slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Options:        claudelogin.Options{GOOS: "darwin"},
		TicketsWaiting: func() bool { sentWhenAsked = len(testRequests(fake)); return true },
	})
	ctx, stop := context.WithCancel(context.Background())
	ran := make(chan struct{})
	go func() { defer close(ran); login.Run(ctx) }()
	stopped := func() { stop(); <-ran }
	t.Cleanup(stopped)
	cancelAtEnd(t, login)
	servertest.WaitFor(t, wait, "the first check", func() bool { return login.Status().Known })
	submitAtLink(t, login)

	got := waitSignIn(t, login, claudelogin.SignInSuccess)
	servertest.WaitFor(t, wait, "the test request", func() bool { return len(testRequests(fake)) == 1 })
	stopped()

	if !got.TicketWaiting || sentWhenAsked != 0 {
		t.Errorf("ticket waiting = %t, test requests when asked = %d", got.TicketWaiting, sentWhenAsked)
	}
	secrets := [][]byte{[]byte(claudefake.SignInURL), []byte(signInCode), []byte("Login successful.")}
	written := map[string][]byte{"the log": logged.Bytes()}
	err := filepath.WalkDir(stateDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		written[path], err = os.ReadFile(path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for where, data := range written {
		for _, secret := range secrets {
			if bytes.Contains(data, secret) {
				t.Errorf("%s holds %q", where, secret)
			}
		}
	}
}
