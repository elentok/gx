//go:build signinwip

// Not built until the sign-in limits exist; the build tag goes with them.

package claudelogin_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/procgroup"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil/claudefake"
)

const (
	restartReason = "gx restarted. Your login did not change."
	// signInRecord is the file that names a running sign-in, in the state folder.
	signInRecord = "claude-signin.json"
)

// startLimitServer is startSignInServer that also gives the harness.
func startLimitServer(t *testing.T, fake *claudefake.Fake, mode string, opts ...func(*server.Config)) (*servertest.Harness, *claudelogin.Login) {
	t.Helper()
	fake.Update(func(s *claudefake.State) { s.SignIn = mode })
	h := start(t, fake, opts...)
	waitStatus(t, h, "the first check", func(s claudelogin.Status) bool { return s.Known })
	login := h.Server.ClaudeLogin()
	cancelAtEnd(t, login)
	return h, login
}

// signInPID waits for the one `auth login` and returns its process id.
func signInPID(t *testing.T, fake *claudefake.Fake) int {
	t.Helper()
	servertest.WaitFor(t, wait, "the auth login call", func() bool { return len(signInCalls(fake)) == 1 })
	return signInCalls(fake)[0].PID
}

func waitGroupGone(t *testing.T, pid int) {
	t.Helper()
	servertest.WaitState(t, wait, "the process group to end", func() (bool, string) {
		err := syscall.Kill(-pid, 0)
		return errors.Is(err, syscall.ESRCH), errText(err)
	})
}

func errText(err error) string {
	if err == nil {
		return "still there"
	}
	return err.Error()
}

func assertStaysOpen(t *testing.T, login *claudelogin.Login) {
	t.Helper()
	if servertest.Poll(quiet, func() bool { return !login.SignInOpen() }) {
		got, _ := login.Read()
		t.Fatalf("the sign-in ended early: %+v", got)
	}
}

func TestClaudeLoginSignInLimitNoLink(t *testing.T) {
	cases := []struct {
		name          string
		timeout       time.Duration
		before, after string
	}{
		{"the default", 0, "50s", "61s"},
		{"the option", 2 * time.Minute, "110s", "121s"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fake := claudefake.New(t)
			opt, advance := specSchedule(t)
			_, login := startLimitServer(t, fake, claudefake.SignInNoLink, opt,
				func(cfg *server.Config) { cfg.ClaudeLogin.SignInLinkTimeout = c.timeout })
			startSignIn(t, login)
			pid := signInPID(t, fake)

			advance(c.before)
			assertStaysOpen(t, login)
			advance(c.after)

			got := waitSignIn(t, login, claudelogin.SignInFailed)
			if got.Reason != "Claude showed no sign-in link." {
				t.Errorf("reason = %q", got.Reason)
			}
			waitGroupGone(t, pid)
		})
	}
}

func TestClaudeLoginSignInLimitExpiresFromTheStart(t *testing.T) {
	fake := claudefake.New(t)
	opt, advance := specSchedule(t)
	_, login := startLimitServer(t, fake, claudefake.SignInBadCode, opt)
	startSignIn(t, login)
	waitSignIn(t, login, claudelogin.SignInLink)
	pid := signInPID(t, fake)

	// Past the link limit, a sign-in with a link goes on.
	advance("14m")
	assertStaysOpen(t, login)
	if err := login.SubmitCode(signInCode); err != nil {
		t.Fatal(err)
	}
	waitSignIn(t, login, claudelogin.SignInBadCode)
	advance("15m1s")

	waitSignIn(t, login, claudelogin.SignInExpired)
	waitGroupGone(t, pid)
}

func assertLockedSignIn(t *testing.T, login *claudelogin.Login) {
	t.Helper()
	got, _ := login.Read()
	if got.ID == "" || got.State != claudelogin.SignInLocked || got.Link != "" || login.SignInOpen() {
		t.Errorf("sign-in = %+v, open %t; want a locked one with no link", got, login.SignInOpen())
	}
	if s := login.Status().State; s != claudelogin.StateLocked {
		t.Errorf("login state = %s, want locked", s)
	}
	if err := login.SubmitCode(signInCode); !errors.Is(err, claudelogin.ErrSignInKeychainLocked) {
		t.Errorf("SubmitCode while locked = %v", err)
	}
}

func lock(s *claudefake.State) { s.KeychainExit = 36 }

func TestClaudeLoginSignInLimitLockedBeforeTheStart(t *testing.T) {
	fake := claudefake.New(t)
	// No scheduled check, so only the start's own can set the shared state.
	opt, _ := specSchedule(t)
	_, login := startLimitServer(t, fake, claudefake.SignInOK, opt)
	fake.Update(lock)

	got := startSignIn(t, login)

	if got.State != claudelogin.SignInLocked {
		t.Fatalf("Start() = %+v, want locked", got)
	}
	assertLockedSignIn(t, login)
	if calls := signInCalls(fake); len(calls) != 0 {
		t.Errorf("auth login calls = %+v, want none", calls)
	}
}

func TestClaudeLoginSignInLimitLockedDuringTheSignIn(t *testing.T) {
	alone := func(t *testing.T, login *claudelogin.Login) {
		t.Helper()
		if locked, err := login.CheckKeychain(t.Context()); err != nil || !locked {
			t.Fatalf("CheckKeychain = %t, %v", locked, err)
		}
	}
	cases := []struct {
		name      string
		scheduled bool
	}{
		{"a keychain check alone", false},
		{"a scheduled check", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fake := claudefake.New(t)
			var opts []func(*server.Config)
			if !c.scheduled {
				opt, _ := specSchedule(t)
				opts = append(opts, opt)
			}
			_, login := startLimitServer(t, fake, claudefake.SignInHoldCode, opts...)
			startSignIn(t, login)
			waitSignIn(t, login, claudelogin.SignInLink)
			pid := signInPID(t, fake)

			fake.Update(lock)
			if !c.scheduled {
				alone(t, login)
			}

			waitSignIn(t, login, claudelogin.SignInLocked)
			waitGroupGone(t, pid)
			assertLockedSignIn(t, login)
		})
	}
}

func TestClaudeLoginSignInLimitLinuxHasNoKeychain(t *testing.T) {
	fake := claudefake.New(t)
	fake.Update(lock)
	_, login := startLimitServer(t, fake, claudefake.SignInHoldCode,
		func(c *server.Config) { c.ClaudeLogin.GOOS = "linux" })

	startSignIn(t, login)
	waitSignIn(t, login, claudelogin.SignInLink)

	if n := calls(fake, "security"); n != 0 {
		t.Errorf("security ran %d times", n)
	}
}

func TestClaudeLoginSignInLimitShutdownKillsAndRestartSaysSo(t *testing.T) {
	fake := claudefake.New(t)
	h, login := startLimitServer(t, fake, claudefake.SignInHoldCode)
	first := startSignIn(t, login)
	waitSignIn(t, login, claudelogin.SignInLink)
	pid := signInPID(t, fake)

	h.RestartAfter(t, func() {
		if err := syscall.Kill(-pid, 0); !errors.Is(err, syscall.ESRCH) {
			t.Errorf("after the shutdown the process group is %s", errText(err))
		}
	})

	after := h.Server.ClaudeLogin()
	got := waitSignIn(t, after, claudelogin.SignInFailed)
	if got.ID != first.ID || got.Reason != restartReason || got.Link != "" || after.SignInOpen() {
		t.Errorf("sign-in after the restart = %+v, want %s failed", got, first.ID)
	}
	if _, err := os.Stat(filepath.Join(h.StateDir, signInRecord)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the record is still there: %v", err)
	}
}

// leftover is a process that a server which died left behind.
func leftover(t *testing.T) (pid int, started int64, exited <-chan struct{}) {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	procgroup.Configure(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	// The exit status says only that it was killed.
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-done
	})
	started, err := syshealth.ProcessStart(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid, started, done
}

func TestClaudeLoginSignInLimitLeftoverAtStart(t *testing.T) {
	cases := []struct {
		name   string
		skew   int64
		killed bool
	}{
		{"the recorded process is killed", 0, true},
		{"another start time signals nothing", 1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fake := claudefake.New(t)
			h := start(t, fake)
			pid, started, exited := leftover(t)

			h.RestartAfter(t, func() {
				data, err := json.Marshal(map[string]any{"id": "old", "pid": pid, "start": started + c.skew})
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(h.StateDir, signInRecord), data, 0o600); err != nil {
					t.Fatal(err)
				}
			})

			got := waitSignIn(t, h.Server.ClaudeLogin(), claudelogin.SignInFailed)
			if got.ID != "old" || got.Reason != restartReason {
				t.Errorf("sign-in = %+v", got)
			}
			limit := quiet
			if c.killed {
				limit = wait
			}
			gone := servertest.Poll(limit, func() bool {
				select {
				case <-exited:
					return true
				default:
					return false
				}
			})
			if gone != c.killed {
				t.Errorf("leftover gone = %t, want %t", gone, c.killed)
			}
		})
	}
}

// assertNoSecrets reads every file under dir, the server log among them.
func assertNoSecrets(t *testing.T, dir string) {
	t.Helper()
	secrets := [][]byte{[]byte(claudefake.SignInURL), []byte(signInCode)}
	read := 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !d.Type().IsRegular()) {
			return nil
		}
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil // an atomic write's temp file
		}
		read++
		for _, secret := range secrets {
			if bytes.Contains(data, secret) {
				t.Errorf("%s holds %q", path, secret)
			}
		}
		return err
	})
	if err != nil || read == 0 {
		t.Fatalf("read %d files under %s: %v", read, dir, err)
	}
}

func TestClaudeLoginSignInLimitKeepsNoSecretOnDisk(t *testing.T) {
	cases := []struct {
		name, mode string
		code       bool
		end        claudelogin.SignInState
	}{
		{"a bad code", claudefake.SignInBadCode, true, claudelogin.SignInBadCode},
		{"a refused code", claudefake.SignInRefusedCode, true, claudelogin.SignInFailed},
		{"a success", claudefake.SignInOK, true, claudelogin.SignInSuccess},
		{"a failure", claudefake.SignInFail, false, claudelogin.SignInFailed},
		{"a cancel", claudefake.SignInHoldCode, true, claudelogin.SignInCancelled},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fake := claudefake.New(t)
			h, login := startLimitServer(t, fake, c.mode)
			record := filepath.Join(h.StateDir, signInRecord)
			startSignIn(t, login)
			if c.code {
				waitSignIn(t, login, claudelogin.SignInLink)
				// An open sign-in has a record, with no secret in it.
				if _, err := os.Stat(record); err != nil {
					t.Errorf("no record of the open sign-in: %v", err)
				}
				if err := login.SubmitCode(signInCode); err != nil {
					t.Fatal(err)
				}
			}
			if c.end == claudelogin.SignInCancelled {
				if err := login.Cancel(); err != nil {
					t.Fatal(err)
				}
			}
			waitSignIn(t, login, c.end)
			assertNoSecrets(t, h.StateDir)

			if login.SignInOpen() {
				return // a bad code leaves it open
			}
			if _, err := os.Stat(record); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the record outlived the sign-in: %v", err)
			}
		})
	}
}
