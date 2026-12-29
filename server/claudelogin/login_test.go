package claudelogin_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/claudefake"
)

const wait = 10 * time.Second

// quiet is how long a test watches for a check that must not come: several
// reads of the clock file, and several of the short check intervals.
const quiet = 600 * time.Millisecond

func start(t *testing.T, fake *claudefake.Fake, opts ...func(*server.Config)) *servertest.Harness {
	t.Helper()
	return servertest.Start(t, append([]func(*server.Config){servertest.WithClaudeLogin(fake)}, opts...)...)
}

// calls counts the runs of program so far.
func calls(fake *claudefake.Fake, program string) int {
	n := 0
	for _, c := range fake.Calls() {
		if c.Program == program {
			n++
		}
	}
	return n
}

func waitStatus(t *testing.T, h *servertest.Harness, what string, ok func(claudelogin.Status) bool) {
	t.Helper()
	servertest.WaitState(t, wait, what, func() (bool, string) {
		s := h.Server.ClaudeLogin().Status()
		return ok(s), string(s.State) + " " + s.AuthMethod
	})
}

func waitState(t *testing.T, h *servertest.Harness, want claudelogin.State) {
	t.Helper()
	waitStatus(t, h, "state "+string(want), func(s claudelogin.Status) bool { return s.Known && s.State == want })
}

// waitChecks waits until n more status reads have been made.
func waitChecks(t *testing.T, fake *claudefake.Fake, n int) {
	t.Helper()
	want := calls(fake, "claude") + n
	servertest.WaitFor(t, wait, "another login check", func() bool { return calls(fake, "claude") >= want })
}

func assertNoMoreCalls(t *testing.T, fake *claudefake.Fake) {
	t.Helper()
	before := len(fake.Calls())
	if servertest.Poll(quiet, func() bool { return len(fake.Calls()) > before }) {
		t.Fatalf("a program ran that should not have: %+v", fake.Calls()[before:])
	}
}

func TestClaudeLoginReportsAFakeSubscription(t *testing.T) {
	fake := claudefake.New(t)
	expires := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	fake.Update(func(s *claudefake.State) { s.LoginExpiresAt = &expires })

	h := start(t, fake)

	waitState(t, h, claudelogin.StateLoggedIn)
	got := h.Server.ClaudeLogin().Status()
	if !got.LoggedIn || got.AuthMethod != "claude.ai" || got.Email != "dev@example.com" || got.Plan != "max" || !got.ExpiresAt.Equal(expires) {
		t.Fatalf("status = %+v", got)
	}
	// The programs logged their calls, so they got the server's env.
	keychain := filepath.Join(h.Env("HOME"), "Library", "Keychains", "login.keychain-db")
	want := map[string][]string{"security": {"show-keychain-info", keychain}, "claude": {"auth", "status", "--json"}}
	first := fake.Calls()[:2]
	if first[0].Program != "security" || first[1].Program != "claude" {
		t.Fatalf("check order = %+v", first)
	}
	for _, c := range first {
		if !slices.Equal(c.Args, want[c.Program]) {
			t.Fatalf("%s args = %q, want %q", c.Program, c.Args, want[c.Program])
		}
	}
}

func TestClaudeLoginIsUnknownBeforeTheFirstRead(t *testing.T) {
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.StatusFails = true })

	h := start(t, fake)
	waitChecks(t, fake, 2)

	if got := h.Server.ClaudeLogin().Status(); got.Known || got.State != claudelogin.StateNotApplicable {
		t.Fatalf("status = %+v", got)
	}
}

func TestClaudeLoginUnknownWithALockedKeychainBlocksNothing(t *testing.T) {
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.KeychainExit, s.StatusFails = 36, true })

	h := start(t, fake, onChannels)
	waitChecks(t, fake, 2)

	if h.Server.ClaudeLogin().Snapshot().Blocking {
		t.Fatalf("an unknown login blocks: %+v", h.Server.ClaudeLogin().Status())
	}
	if got := loginNotices(h); len(got) != 0 {
		t.Fatalf("notices = %+v, want none", got)
	}
}

// The first read that makes a locked login known starts the block.
func TestClaudeLoginBlocksOnceALockedLoginIsKnown(t *testing.T) {
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.KeychainExit, s.StatusFails = 36, true })
	h := start(t, fake, onChannels)
	waitChecks(t, fake, 2)

	fake.Update(func(s *claudefake.State) { s.StatusFails = false })

	waitNotices(t, h, lockedNotice)
	if got := h.Server.ClaudeLogin().Snapshot(); !got.Blocking || got.Blocks != 1 {
		t.Fatalf("snapshot = %+v, want blocking after one block", got)
	}
}

func TestClaudeLoginKeepsTheStateOnAFailedRead(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake)
	waitState(t, h, claudelogin.StateLoggedIn)

	fake.Update(func(s *claudefake.State) { s.StatusFails = true })
	// The second one started after the update, and a third proves it was applied.
	waitChecks(t, fake, 3)

	got := h.Server.ClaudeLogin().Status()
	if !got.Known || got.State != claudelogin.StateLoggedIn || got.Email != "dev@example.com" {
		t.Fatalf("status = %+v", got)
	}
}

func TestClaudeLoginOnlyRecordsALoggedOutRead(t *testing.T) {
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.LoggedIn = false })

	h := start(t, fake)

	waitStatus(t, h, "a logged-out read", func(s claudelogin.Status) bool { return s.Known && s.AuthMethod == "none" })
	if got := h.Server.ClaudeLogin().Status(); got.LoggedIn || got.State != claudelogin.StateLoggedIn {
		t.Fatalf("status = %+v", got)
	}
}

func TestClaudeLoginKeychainExitCodes(t *testing.T) {
	for name, exit := range map[string]int{"36": 36, "152": 152} {
		t.Run(name, func(t *testing.T) {
			fake := claudefake.New(t)
			// Locked wins over a logged-out status.
			fake.Update(func(s *claudefake.State) { s.KeychainExit, s.LoggedIn = exit, false })
			h := start(t, fake)
			waitState(t, h, claudelogin.StateLocked)

			fake.Update(func(s *claudefake.State) { s.KeychainExit = 1 })
			waitChecks(t, fake, 3)
			if got := h.Server.ClaudeLogin().Status().State; got != claudelogin.StateLocked {
				t.Fatalf("state after exit 1 = %s", got)
			}

			fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
			waitState(t, h, claudelogin.StateLoggedIn)

			fake.Update(func(s *claudefake.State) { s.KeychainExit = 1 })
			waitChecks(t, fake, 3)
			if got := h.Server.ClaudeLogin().Status().State; got != claudelogin.StateLoggedIn {
				t.Fatalf("state after exit 1 = %s", got)
			}
		})
	}
}

func TestClaudeLoginOnLinuxNeverCallsSecurity(t *testing.T) {
	fake := claudefake.New(t)
	end := time.Now().Add(5 * 24 * time.Hour)
	fake.Update(func(s *claudefake.State) { s.KeychainExit, s.LoginExpiresAt = 36, &end })

	h := start(t, fake, func(c *server.Config) { c.ClaudeLogin.GOOS = "linux" })
	waitState(t, h, claudelogin.StateLoggedIn)
	waitChecks(t, fake, 2)

	if _, ok := h.Server.ClaudeLogin().Warning(); !ok {
		t.Fatal("no early warning on Linux")
	}

	if n := calls(fake, "security"); n != 0 {
		t.Fatalf("security ran %d times", n)
	}
}

// specSchedule keeps the spec's intervals and moves the login clock by the
// returned func.
func specSchedule(t *testing.T) (opt func(*server.Config), advance func(string)) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "login-clock")
	opt = func(c *server.Config) {
		c.ClaudeLogin.CheckInterval, c.ClaudeLogin.BlockedCheckInterval = 0, 0
		c.ClaudeLogin.ClockFile = file
	}
	return opt, func(offset string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(offset), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Large: the loop could keep the wrong check interval after blocking or unblocking, which needs the live timer and status processes.
func TestClaudeLoginSchedule(t *testing.T) {
	fake := claudefake.New(t)
	opt, advance := specSchedule(t)
	h := start(t, fake, opt)
	waitState(t, h, claudelogin.StateLoggedIn)
	assertNoMoreCalls(t, fake)

	// Every 5 minutes while not blocking.
	advance("4m")
	assertNoMoreCalls(t, fake)
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	advance("5m")
	waitState(t, h, claudelogin.StateLocked)
	// The state shows before the check records its time, which the next advance
	// must not move. This joins that check.
	h.Server.ClaudeLogin().Check(context.Background())

	// Every 30 seconds while blocking.
	advance("5m10s")
	assertNoMoreCalls(t, fake)
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
	advance("5m31s")
	waitState(t, h, claudelogin.StateLoggedIn)

	// Back to every 5 minutes.
	advance("6m31s")
	assertNoMoreCalls(t, fake)
}

// A blocked-interval timer that is due after the login unblocks, before the
// loop is woken, starts no check: none is due on the 5-minute interval.
// Large: a stale blocked timer could run a check after the block cleared, which needs the live loop and its timer.
func TestClaudeLoginStaleBlockedTimerRunsNoCheck(t *testing.T) {
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	file := filepath.Join(t.TempDir(), "login-clock")
	write := func(offset string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(offset), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("0s")
	// The test request is held, so the loop arms its 30-second timer first.
	login := claudelogin.New(claudelogin.Deps{
		Env: append(fake.Env(), "HOME="+t.TempDir()),
		LookPath: func(name string) (string, error) {
			if name == "claude" {
				servertest.Poll(150*time.Millisecond, func() bool { return false })
			}
			return fake.LookPath(name)
		},
		StateDir: t.TempDir(),
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Options:  claudelogin.Options{GOOS: "darwin", ClockFile: file},
	})
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	t.Cleanup(free)
	login.OnChange(func(prev, next claudelogin.Status) {
		if prev.State == claudelogin.StateLocked && next.State == claudelogin.StateLoggedIn {
			close(entered)
			<-release
		}
	})
	ctx, stop := context.WithCancel(context.Background())
	ran := make(chan struct{})
	go func() { defer close(ran); login.Run(ctx) }()
	t.Cleanup(func() { free(); stop(); <-ran })

	servertest.WaitFor(t, wait, "locked", func() bool { return login.Status().State == claudelogin.StateLocked })
	login.Check(ctx) // joins the check, so its time is recorded
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
	write("31s")
	select {
	case <-entered:
	case <-time.After(wait):
		t.Fatal("the login never unblocked")
	}
	// The state shows and the loop is not woken. The old timer is due now.
	write("1m5s")
	servertest.Poll(quiet, func() bool { return false })
	before := len(fake.Calls())
	free()
	if servertest.Poll(quiet, func() bool { return len(fake.Calls()) > before }) {
		t.Fatalf("a check ran on the stale timer: %+v", fake.Calls()[before:])
	}
}

func TestClaudeLoginNotApplicable(t *testing.T) {
	noClaude := func(c *server.Config) {
		look := c.LookPath
		c.LookPath = func(file string) (string, error) {
			if file == "claude" {
				return "", &exec.Error{Name: file, Err: exec.ErrNotFound}
			}
			return look(file)
		}
	}
	tests := []struct {
		name      string
		state     func(*claudefake.State)
		opt       func(*server.Config)
		wantCalls int
	}{
		{name: "no claude", state: func(*claudefake.State) {}, opt: noClaude},
		{name: "api key", state: func(s *claudefake.State) { s.AuthMethod = "api_key" }, wantCalls: 2},
		{name: "api key, keychain locked", state: func(s *claudefake.State) { s.AuthMethod, s.KeychainExit = "api_key", 36 }, wantCalls: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := claudefake.New(t)
			fake.Update(tt.state)
			clock, advance := specSchedule(t)
			opts := []func(*server.Config){clock}
			if tt.opt != nil {
				opts = append(opts, tt.opt)
			}
			h := start(t, fake, opts...)
			login := h.Server.ClaudeLogin()
			// Joins the start check, or runs nothing when it already ended.
			login.Check(context.Background())

			advance("1h")
			login.Check(context.Background())
			if _, err := login.CheckKeychain(context.Background()); err != nil {
				t.Fatal(err)
			}
			assertNoMoreCalls(t, fake)
			if got := login.Status().State; got != claudelogin.StateNotApplicable {
				t.Fatalf("state = %s", got)
			}
			if n := len(fake.Calls()); n != tt.wantCalls {
				t.Fatalf("calls = %+v, want %d", fake.Calls(), tt.wantCalls)
			}

			// A restart checks again, whatever was saved.
			fake.Update(func(s *claudefake.State) { s.AuthMethod, s.KeychainExit = "claude.ai", 0 })
			h.Restart(t)
			if tt.wantCalls > 0 {
				waitState(t, h, claudelogin.StateLoggedIn)
			}
		})
	}
}

func TestClaudeLoginRestartLoadsTheSavedState(t *testing.T) {
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	// Once held, a check stops at the lookup of security until release.
	var held atomic.Bool
	release := make(chan struct{})
	h := start(t, fake, func(c *server.Config) {
		look := c.LookPath
		c.LookPath = func(file string) (string, error) {
			if file == "security" && held.Load() {
				<-release
			}
			return look(file)
		}
	})
	waitState(t, h, claudelogin.StateLocked)

	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	held.Store(true)
	h.Restart(t)
	// Registered after the restart, so it runs before that server's stop, which
	// waits for the held check.
	t.Cleanup(func() { close(release) })

	got := h.Server.ClaudeLogin().Status()
	if !got.Known || got.State != claudelogin.StateLocked || got.Email != "dev@example.com" {
		t.Fatalf("status right after the restart = %+v", got)
	}
}

// direct is a Login with no server and no schedule.
func direct(t *testing.T, fake *claudefake.Fake, lookPath func(string) (string, error)) *claudelogin.Login {
	t.Helper()
	return claudelogin.New(claudelogin.Deps{
		Env:      append(fake.Env(), "HOME="+t.TempDir()),
		LookPath: lookPath,
		StateDir: t.TempDir(),
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Options:  claudelogin.Options{GOOS: "darwin"},
	})
}

func TestClaudeLoginReportsChanges(t *testing.T) {
	fake := claudefake.New(t)
	login := direct(t, fake, fake.LookPath)
	var changes []claudelogin.State
	login.OnChange(func(_, next claudelogin.Status) { changes = append(changes, next.State) })
	ctx := context.Background()

	login.Check(ctx)
	login.Check(ctx) // no change, no report
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	if locked, err := login.CheckKeychain(ctx); err != nil || !locked {
		t.Fatalf("locked keychain: %v, %v", locked, err)
	}
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 1 })
	if _, err := login.CheckKeychain(ctx); err == nil {
		t.Fatal("exit 1 reported no error")
	}
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
	if locked, err := login.CheckKeychain(ctx); err != nil || locked {
		t.Fatalf("unlocked keychain: %v, %v", locked, err)
	}
	// The unlock ends the locked state only through a test request.
	if got := login.Status().State; got != claudelogin.StateLocked {
		t.Fatalf("state after the unlock = %s", got)
	}
	if got, err := login.CheckAgain(ctx); err != nil || got != claudelogin.OutcomeOK {
		t.Fatalf("check again: %q, %v", got, err)
	}

	want := []claudelogin.State{claudelogin.StateLoggedIn, claudelogin.StateLocked, claudelogin.StateLoggedIn}
	if !slices.Equal(changes, want) {
		t.Fatalf("changes = %v, want %v", changes, want)
	}
}

func TestClaudeLoginDoneClosesAtStop(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	login := direct(t, fake, fake.LookPath)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ran := make(chan struct{})
	go func() { defer close(ran); login.Run(ctx) }()

	select {
	case <-login.Done():
		t.Fatal("Done is closed while the login runs")
	default:
	}
	stop()
	select {
	case <-login.Done():
	case <-time.After(wait):
		t.Error("Done is still open after the stop")
	}
	<-ran
}

func TestClaudeLoginSecondCallerJoinsTheCheck(t *testing.T) {
	fake := claudefake.New(t)
	var lookups atomic.Int32
	entered, release := make(chan struct{}, 2), make(chan struct{})
	login := direct(t, fake, func(file string) (string, error) {
		if file == "claude" {
			lookups.Add(1)
			entered <- struct{}{}
			<-release
		}
		return fake.LookPath(file)
	})
	first := make(chan claudelogin.Status)
	go func() { first <- login.Check(context.Background()) }()
	<-entered

	gone, cancel := context.WithCancel(context.Background())
	cancel()
	login.Check(gone)
	close(release)

	if got := <-first; got.State != claudelogin.StateLoggedIn {
		t.Fatalf("state = %s", got.State)
	}
	if n, c := lookups.Load(), calls(fake, "claude"); n != 1 || c != 1 {
		t.Fatalf("checks = %d, status reads = %d, want 1 of each", n, c)
	}
}
