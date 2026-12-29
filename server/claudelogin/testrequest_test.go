package claudelogin_test

import (
	"context"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/claudefake"
)

// testRequests are the `claude -p` runs so far.
func testRequests(fake *claudefake.Fake) []claudefake.Call {
	var tests []claudefake.Call
	for _, c := range fake.Calls() {
		if c.Program == "claude" && c.Args[0] == "-p" {
			tests = append(tests, c)
		}
	}
	return tests
}

func waitTests(t *testing.T, fake *claudefake.Fake, n int) {
	t.Helper()
	servertest.WaitState(t, wait, "test requests", func() (bool, string) {
		got := len(testRequests(fake))
		return got >= n, "ran fewer than wanted"
	})
}

func assertTests(t *testing.T, fake *claudefake.Fake, want int) {
	t.Helper()
	if servertest.Poll(quiet, func() bool { return len(testRequests(fake)) > want }) {
		t.Fatalf("more than %d test requests: %+v", want, testRequests(fake))
	}
	if n := len(testRequests(fake)); n != want {
		t.Fatalf("test requests = %d, want %d", n, want)
	}
}

func state(h *servertest.Harness) claudelogin.State { return h.Server.ClaudeLogin().Status().State }

// logOut makes the status say logged out and the test request answer api.
func logOut(fake *claudefake.Fake, api string) {
	fake.Update(func(s *claudefake.State) { s.LoggedIn, s.API = false, api })
}

// revoke makes the test request fail with a 401 while the status still says
// logged in, and changes the expiry so that the next check tests.
func revoke(fake *claudefake.Fake) {
	expires := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	fake.Update(func(s *claudefake.State) { s.API, s.LoginExpiresAt = claudefake.APIRefresh401, &expires })
}

func checkAgain(t *testing.T, login *claudelogin.Login) claudelogin.Outcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	got, err := login.CheckAgain(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Large: a clear logout signal could be read as unclear and wait out the window, which needs the real test process output.
func TestClaudeLoginDeclaresALogoutAtOnce(t *testing.T) {
	tests := map[string]string{
		"no status":                claudefake.APILoggedOut,
		"401 with logged out read": claudefake.APIRefresh401,
		"save refused":             claudefake.APISaveRefuse,
	}
	for name, api := range tests {
		t.Run(name, func(t *testing.T) {
			fake := claudefake.New(t)
			h := start(t, fake)
			waitState(t, h, claudelogin.StateLoggedIn)
			assertTests(t, fake, 0)

			logOut(fake, api)

			waitState(t, h, claudelogin.StateLoggedOut)
			// The status says logged out, so nothing tests again.
			assertTests(t, fake, 1)
		})
	}
}

func TestClaudeLoginTestRequestCommand(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake)
	waitState(t, h, claudelogin.StateLoggedIn)

	if got := checkAgain(t, h.Server.ClaudeLogin()); got != claudelogin.OutcomeOK {
		t.Fatalf("outcome = %q", got)
	}

	want := []string{"-p", "Reply ok", "--model", "haiku", "--no-session-persistence", "--tools", "",
		"--setting-sources", "", "--strict-mcp-config", "--system-prompt", "Reply ok",
		"--output-format", "stream-json", "--verbose"}
	if got := testRequests(fake); len(got) != 1 || !slices.Equal(got[0].Args, want) {
		t.Fatalf("test requests = %+v", got)
	}
}

// Large: an unreachable, limited or hung test request could declare a logout, which needs a real process and time limit.
func TestClaudeLoginUnclearResultsDeclareNothing(t *testing.T) {
	for _, api := range []string{claudefake.APIUnreach, claudefake.APIRateLimit, claudefake.APIEdge403, claudefake.APIHang} {
		t.Run(api, func(t *testing.T) {
			fake := claudefake.New(t)
			h := start(t, fake, func(c *server.Config) { c.ClaudeLogin.TestTimeout = time.Second })
			waitState(t, h, claudelogin.StateLoggedIn)

			logOut(fake, api)

			// A second test proves the first one ended, and was tried again.
			waitTests(t, fake, 2)
			if got := h.Server.ClaudeLogin().Snapshot(); got.State != claudelogin.StateLoggedIn || got.Blocks != 0 {
				t.Fatalf("snapshot = %+v", got)
			}
		})
	}
}

// Large: a hung test process could outlive the time limit, or each trigger could start its own, which needs a real process.
func TestClaudeLoginKillsAHungTestAtTheLimit(t *testing.T) {
	fake := claudefake.New(t)
	// Long intervals: nothing but the three triggers asks for a test.
	h := start(t, fake, func(c *server.Config) {
		c.ClaudeLogin.TestTimeout = time.Second
		c.ClaudeLogin.CheckInterval = time.Hour
	})
	waitState(t, h, claudelogin.StateLoggedIn)
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIHang })
	login := h.Server.ClaudeLogin()

	login.Trigger("first")
	login.Trigger("second")
	if got := checkAgain(t, login); got != claudelogin.OutcomeUnknown {
		t.Fatalf("outcome = %q", got)
	}

	got := testRequests(fake)
	if len(got) != 1 {
		t.Fatalf("test requests = %+v, want one for three triggers", got)
	}
	if err := syscall.Kill(got[0].PID, 0); err != syscall.ESRCH {
		t.Fatalf("the hung process is still there: %v", err)
	}
}

// Large: a restart or a second unclear result could move the window start and delay the logout, which needs real restarts.
func TestClaudeLoginUnclearStateDeclaresAfterTheWindow(t *testing.T) {
	fake := claudefake.New(t)
	opt, advance := specSchedule(t)
	h := start(t, fake, opt)
	waitState(t, h, claudelogin.StateLoggedIn)
	login := h.Server.ClaudeLogin()

	revoke(fake)
	advance("5m")
	waitState(t, h, claudelogin.StateUnclear)
	since := login.Status().UnclearSince
	if since.IsZero() {
		t.Fatal("no unclear start")
	}
	assertTests(t, fake, 1)

	// The start survives a restart, which sends nothing.
	h.Restart(t)
	login = h.Server.ClaudeLogin()
	if got := login.Status(); got.State != claudelogin.StateUnclear || !got.UnclearSince.Equal(since) {
		t.Fatalf("status after the restart = %+v, want since %v", got, since)
	}
	assertTests(t, fake, 1)

	// The start is at offset 5m. Tests about 5 and 10 minutes after it keep the
	// state; an unclear result at 10 keeps the start too. The offsets leave room
	// for the real time the restart takes.
	advance("10m30s")
	waitTests(t, fake, 2)
	assertTests(t, fake, 2)
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIUnreach })
	advance("16m")
	waitTests(t, fake, 3)
	assertTests(t, fake, 3)
	if got := login.Status(); got.State != claudelogin.StateUnclear || !got.UnclearSince.Equal(since) {
		t.Fatalf("status = %+v, want since %v", got, since)
	}

	// The first 401 at or after 15 minutes from the start declares.
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIRefresh401 })
	advance("21m30s")
	waitState(t, h, claudelogin.StateLoggedOut)
	assertTests(t, fake, 4)
	if got := login.Status(); !got.UnclearSince.IsZero() {
		t.Fatalf("unclear start kept after the logout: %+v", got)
	}
	before := login.Snapshot()
	if before.Blocks != 1 || before.Releases != 0 || before.Successes != 0 || !before.Blocking {
		t.Fatalf("snapshot = %+v", before)
	}

	// The logged-out state survives a restart, and tests every 5 minutes while
	// the status says logged in.
	h.Restart(t)
	login = h.Server.ClaudeLogin()
	if got := login.Snapshot(); got != before {
		t.Fatalf("snapshot after the restart = %+v, want %+v", got, before)
	}
	assertTests(t, fake, 4)
	changed := login.Changed()
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIOK })
	advance("28m")
	waitState(t, h, claudelogin.StateLoggedIn)
	select {
	case <-changed:
	case <-time.After(wait):
		t.Fatal("Changed was not closed")
	}
	want := claudeauth.Snapshot{State: claudelogin.StateLoggedIn, Releases: 1, Successes: 1, Blocks: 1}
	if got := login.Snapshot(); got != want {
		t.Fatalf("snapshot = %+v, want %+v", got, want)
	}
}

func TestClaudeLoginSuccessEndsTheUnclearState(t *testing.T) {
	fake := claudefake.New(t)
	opt, advance := specSchedule(t)
	h := start(t, fake, opt)
	waitState(t, h, claudelogin.StateLoggedIn)
	revoke(fake)
	advance("5m")
	waitState(t, h, claudelogin.StateUnclear)

	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIOK })
	advance("10m30s")
	waitState(t, h, claudelogin.StateLoggedIn)

	want := claudeauth.Snapshot{State: claudelogin.StateLoggedIn, Releases: 1, Successes: 1}
	if got := h.Server.ClaudeLogin().Snapshot(); got != want {
		t.Fatalf("snapshot = %+v, want %+v", got, want)
	}
}

// Large: a changed expiry could start no test or several, which needs the live loop and real processes.
func TestClaudeLoginAChangedExpiryStartsOneTest(t *testing.T) {
	fake := claudefake.New(t)
	first := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	fake.Update(func(s *claudefake.State) { s.LoginExpiresAt = &first })
	h := start(t, fake)
	waitState(t, h, claudelogin.StateLoggedIn)
	// The very first read is no change.
	assertTests(t, fake, 0)

	later := first.AddDate(1, 0, 0)
	fake.Update(func(s *claudefake.State) { s.LoginExpiresAt = &later })

	waitTests(t, fake, 1)
	assertTests(t, fake, 1)
}

// Large: a locked keychain could queue a retry or let a late success unblock, which needs a real running test process.
func TestClaudeLoginALockSkipsAndDropsTheTest(t *testing.T) {
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	h := start(t, fake)
	waitState(t, h, claudelogin.StateLocked)
	login := h.Server.ClaudeLogin()

	login.Trigger("while locked")
	if got := checkAgain(t, login); got != claudelogin.OutcomeLocked {
		t.Fatalf("outcome = %q", got)
	}
	assertTests(t, fake, 0)

	// A test that is running when a check finds the keychain locked.
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
	waitState(t, h, claudelogin.StateLoggedIn)
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIHang })
	got := make(chan claudelogin.Outcome, 1)
	before := len(testRequests(fake))
	successes := login.Snapshot().Successes
	go func() {
		o, _ := login.CheckAgain(context.Background())
		got <- o
	}()
	waitTests(t, fake, before+1)
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	waitState(t, h, claudelogin.StateLocked)
	// The success arrives after the lock was found.
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIOK })
	if o := <-got; o != claudelogin.OutcomeLocked {
		t.Fatalf("outcome of the dropped test = %q", o)
	}
	if s := login.Snapshot(); s.State != claudelogin.StateLocked || s.Successes != successes {
		t.Fatalf("snapshot = %+v", s)
	}
}

func TestClaudeLoginCheckAgainOutcomes(t *testing.T) {
	fake := claudefake.New(t)
	// Long intervals: only CheckAgain checks.
	h := start(t, fake, func(c *server.Config) {
		c.ClaudeLogin.CheckInterval, c.ClaudeLogin.BlockedCheckInterval = time.Hour, time.Hour
	})
	waitState(t, h, claudelogin.StateLoggedIn)
	login := h.Server.ClaudeLogin()

	steps := []struct {
		name      string
		edit      func(*claudefake.State)
		want      claudelogin.Outcome
		wantState claudelogin.State
	}{
		{"locked", func(s *claudefake.State) { s.KeychainExit = 36 }, claudelogin.OutcomeLocked, claudelogin.StateLocked},
		{"unlocked, unclear", func(s *claudefake.State) { s.KeychainExit, s.API = 0, claudefake.APIUnreach }, claudelogin.OutcomeUnknown, claudelogin.StateLocked},
		{"logged out", func(s *claudefake.State) { s.LoggedIn, s.API = false, claudefake.APILoggedOut }, claudelogin.OutcomeLoggedOut, claudelogin.StateLoggedOut},
		{"logged out, unclear", func(s *claudefake.State) { s.API = claudefake.APIUnreach }, claudelogin.OutcomeUnknown, claudelogin.StateLoggedOut},
		{"ok", func(s *claudefake.State) { s.LoggedIn, s.API = true, claudefake.APIOK }, claudelogin.OutcomeOK, claudelogin.StateLoggedIn},
	}
	for _, step := range steps {
		fake.Update(step.edit)
		if got := checkAgain(t, login); got != step.want {
			t.Fatalf("%s: outcome = %q, want %q", step.name, got, step.want)
		}
		if got := state(h); got != step.wantState {
			t.Fatalf("%s: state = %s, want %s", step.name, got, step.wantState)
		}
	}
	// The lock, then the logout: two blocks, and one release.
	got := login.Snapshot()
	if got.Blocks != 2 || got.Releases != 1 || got.Successes != 1 {
		t.Fatalf("snapshot = %+v", got)
	}
}
