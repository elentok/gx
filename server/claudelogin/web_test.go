package claudelogin_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil/claudefake"
)

const checkPath = "/v1/web/claude-login/check"

func block(t *testing.T, h *servertest.Harness) *loginwire.ClaudeLogin {
	t.Helper()
	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return snap.ClaudeLogin
}

func waitBlock(t *testing.T, h *servertest.Harness, what string, ok func(*loginwire.ClaudeLogin) bool) {
	t.Helper()
	servertest.WaitState(t, wait, what, func() (bool, string) {
		b := block(t, h)
		read, _ := json.Marshal(b)
		return ok(b), string(read)
	})
}

func inState(state loginwire.ClaudeLoginState) func(*loginwire.ClaudeLogin) bool {
	return func(b *loginwire.ClaudeLogin) bool { return b != nil && b.State == state }
}

func events(ctx context.Context, t *testing.T, h *servertest.Harness) <-chan wire.Event {
	t.Helper()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

// socketPost POSTs over the unix socket and returns the status.
func socketPost(t *testing.T, h *servertest.Harness, path string) int {
	t.Helper()
	hc := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", server.SocketPath(h.StateDir))
		},
	}}
	resp, err := hc.Post("http://gx"+path, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestClaudeLoginSnapshotIsAbsentForAnAPIKey(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.AuthMethod = "apiKey" })
	h := start(t, fake)
	waitStatus(t, h, "a known login", func(s claudelogin.Status) bool { return s.Known })
	if b := block(t, h); b != nil {
		t.Errorf("claude_login = %+v, want none", b)
	}
}

// Large: a state change could publish no event or a stale web snapshot, which needs a real server and event stream.
func TestClaudeLoginSnapshotAndEvents(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	fake := claudefake.New(t)
	expires := time.Now().Add(20*24*time.Hour + 12*time.Hour).Truncate(time.Second)
	fake.Update(func(s *claudefake.State) {
		s.LoginExpiresAt, s.StatusFails = &expires, true
		s.Email, s.SubscriptionType = "dev@example.com", "max"
	})
	zone := time.FixedZone("far", 14*60*60)
	clock := filepath.Join(t.TempDir(), "clock")
	setClock := func(offset string) {
		t.Helper()
		if err := os.WriteFile(clock, []byte(offset), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := start(t, fake, func(c *server.Config) { c.ClaudeLogin.ClockFile, c.ClaudeLogin.Location = clock, zone })
	waitChecks(t, fake, 2)
	if b := block(t, h); b != nil {
		t.Fatalf("claude_login before the first read = %+v, want none", b)
	}

	evs := events(ctx, t, h)
	// next waits for the published change that leads to the wanted block.
	next := func(what string, ok func(*loginwire.ClaudeLogin) bool) *loginwire.ClaudeLogin {
		t.Helper()
		for {
			servertest.WaitForEvent(ctx, t, evs, loginwire.EventClaudeLoginChanged, "")
			if b := block(t, h); ok(b) {
				return b
			}
			t.Logf("waiting for %s", what)
		}
	}
	phase := func(p loginwire.ClaudeWarningPhase) func(*loginwire.ClaudeLogin) bool {
		return func(b *loginwire.ClaudeLogin) bool { return b != nil && b.Warning != nil && b.Warning.Phase == p }
	}

	fake.Update(func(s *claudefake.State) { s.StatusFails = false })
	b := next("logged in", inState(loginwire.ClaudeLoginStateLoggedIn))
	if b.Email != "dev@example.com" || b.Plan != "max" || b.ExpiresAt == nil || !b.ExpiresAt.Equal(expires) || b.Warning != nil {
		t.Errorf("logged-in block = %+v, want the account, expiry %s and no warning", b, expires)
	}

	setClock("276h")
	b = next("the warning", phase(loginwire.ClaudeWarningPhaseBefore))
	shown := expires.Add(-72 * time.Hour).In(zone).Format(time.DateOnly)
	if b.Warning.DaysLeft != 6 || b.Warning.ShownDate != shown {
		t.Errorf("warning = %+v, want 6 days left until %s", b.Warning, shown)
	}
	// Past the whole warning day at any time of day: half a day past it can
	// still be that day.
	setClock("456h")
	next("the passed phase", phase(loginwire.ClaudeWarningPhasePassed))

	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	if b = next("locked", inState(loginwire.ClaudeLoginStateKeychainLocked)); b.Warning != nil {
		t.Errorf("locked block has a warning: %+v", b.Warning)
	}
	fake.Update(func(s *claudefake.State) {
		s.KeychainExit, s.LoggedIn, s.API = 0, false, claudefake.APILoggedOut
	})
	if b = next("logged out", inState(loginwire.ClaudeLoginStateLoggedOut)); b.Warning != nil {
		t.Errorf("logged-out block has a warning: %+v", b.Warning)
	}
	fake.Update(func(s *claudefake.State) { s.LoggedIn, s.API = true, claudefake.APIOK })
	next("logged in again", inState(loginwire.ClaudeLoginStateLoggedIn))
	revoke(fake)
	next("unclear", inState(loginwire.ClaudeLoginStateUnclear))
}

func TestClaudeLoginCheckAgainRoute(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	fake.Update(func(s *claudefake.State) { s.Email, s.SubscriptionType = "dev@example.com", "max" })
	h := start(t, fake, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	waitBlock(t, h, "logged in", inState(loginwire.ClaudeLoginStateLoggedIn))
	ok := loginwire.ClaudeCheckResult{Result: loginwire.ClaudeCheckOutcomeOK, Email: "dev@example.com", Plan: "max"}
	okWaiting := ok
	okWaiting.TicketsWaiting = true
	hold := func(*claudefake.State) {
		const address = "proj:e/02"
		h.Server.Registry().Put(runs.TrackedRun{Address: address})
		if !runs.MarkLoginHold(h.Server.Registry(), address, &claudeauth.LoginHold{Since: time.Now()}) {
			t.Fatalf("no Login hold set on %s", address)
		}
	}
	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	base := servertest.WebBase(hs.WebURL)

	if code, body := servertest.WebPostJSON(t, base+checkPath, "{}", nil, "", servertest.JSONPost(base)); code != http.StatusUnauthorized {
		t.Errorf("without the web login = %d %q, want 401", code, body)
	}
	if code := socketPost(t, h, checkPath); code != http.StatusNotFound {
		t.Errorf("on the socket = %d, want 404", code)
	}

	cookie := servertest.Login(t, h.StateDir, base)
	for _, tc := range []struct {
		change func(*claudefake.State)
		want   loginwire.ClaudeCheckResult
	}{
		{func(*claudefake.State) {}, ok},
		{hold, okWaiting},
		{
			func(s *claudefake.State) { s.KeychainExit = 36 },
			loginwire.ClaudeCheckResult{Result: loginwire.ClaudeCheckOutcomeStillLocked, Message: "Still locked."},
		},
		{
			func(s *claudefake.State) { s.KeychainExit, s.API = 0, claudefake.APIUnreach },
			loginwire.ClaudeCheckResult{Result: loginwire.ClaudeCheckOutcomeUnknown, Message: "Could not check the login. gx tries again."},
		},
		{
			func(s *claudefake.State) { s.LoggedIn, s.API = false, claudefake.APILoggedOut },
			loginwire.ClaudeCheckResult{Result: loginwire.ClaudeCheckOutcomeLoggedOut},
		},
	} {
		fake.Update(tc.change)
		code, body := servertest.WebPostJSON(t, base+checkPath, "{}", cookie, "", servertest.JSONPost(base))
		var got loginwire.ClaudeCheckResult
		if err := json.Unmarshal([]byte(body), &got); code != http.StatusOK || err != nil || got != tc.want {
			t.Errorf("check = %d %q, want %+v", code, body, tc.want)
		}
	}
}
