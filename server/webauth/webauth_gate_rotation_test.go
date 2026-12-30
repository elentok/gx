package webauth

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

type closedLogins struct {
	Host
	ids []string
}

func (c *closedLogins) CloseLogins(ids ...string) { c.ids = append(c.ids, ids...) }

type gateFixture struct {
	g     *Gate
	w     *WebAuth
	clock *storeClock
	dir   string
	log   bytes.Buffer
	host  closedLogins
	// cookie is the device's first value, already sent once.
	cookie, id string
}

func startGate(t *testing.T, rotationOn func() bool) *gateFixture {
	t.Helper()
	f := &gateFixture{}
	f.w, f.clock, f.dir = newStoreForTest(t)
	f.cookie, _ = finishStoreSetup(t, f.w, f.clock)
	f.id = f.w.List()[0].ID
	f.g = NewGate(Config{
		Store: f.w, Cookie: "c", Now: f.clock.Now, Host: &f.host,
		Log: slog.New(slog.NewTextHandler(&f.log, nil)), RotationOn: rotationOn,
	})
	f.request(f.cookie)
	return f
}

// request sends one gated request and returns its status and the value it set.
func (f *gateFixture) request(value string) (status int, set string) {
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	refused := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { unauthorized(w) })
	req := httptest.NewRequest(http.MethodGet, "/v1/snapshot", nil)
	req.AddCookie(&http.Cookie{Name: "c", Value: value})
	rec := httptest.NewRecorder()
	f.g.RequireLogin(ok, refused).ServeHTTP(rec, req)
	if cookies := rec.Result().Cookies(); len(cookies) == 1 {
		set = cookies[0].Value
	}
	return rec.Code, set
}

// replace swaps the first value and ends its grace.
func (f *gateFixture) replace(t *testing.T) (current string) {
	t.Helper()
	f.clock.t = f.clock.t.Add(webValueRotationAge)
	current = mustRotate(t, f.w, f.id, f.cookie)
	f.request(current)
	f.clock.t = f.clock.t.Add(webValueGrace)
	return current
}

func TestWebGateRotation_LoginWithoutAnAgeSwapsOnItsFirstRequest(t *testing.T) {
	t.Parallel()
	f := startGate(t, nil)
	f.w.file.Logins[0].ValueMade = time.Time{}
	if _, set := f.request(f.cookie); set == "" || set == f.cookie {
		t.Fatalf("set %q, want a new value", set)
	}
}

func TestWebGateRotation_PreviousValueGetsTheCurrentOneAfterARestart(t *testing.T) {
	t.Parallel()
	f := startGate(t, nil)
	f.clock.t = f.clock.t.Add(webValueRotationAge)
	_, current := f.request(f.cookie)
	f.g.WebAuth = openStoreForTest(t, f.dir, f.clock)
	if _, set := f.request(f.cookie); current == "" || set != current {
		t.Fatalf("set %q after the restart, want the current value %q", set, current)
	}
}

func TestWebGateRotation_FailedSwapKeepsTheValueAndWarnsOnceAMinute(t *testing.T) {
	t.Parallel()
	f := startGate(t, nil)
	f.clock.t = f.clock.t.Add(webValueRotationAge)
	if err := os.Chmod(f.dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.dir, 0o700) })

	status, set := f.request(f.cookie)
	if status != http.StatusOK || set != f.cookie {
		t.Errorf("status %d set %q, want 200 and the same value", status, set)
	}
	if status, set := f.request(f.cookie); status != http.StatusOK || set != "" {
		t.Errorf("status %d set %q, want 200 and no cookie", status, set)
	}
	log := f.log.String()
	if n := strings.Count(log, "level=WARN"); n != 1 {
		t.Fatalf("%d warn lines, want 1: %q", n, log)
	}
	if strings.Contains(log, f.cookie) || strings.Contains(log, valueHash(f.cookie)) {
		t.Errorf("log holds the cookie value or its hash: %q", log)
	}
	f.clock.t = f.clock.t.Add(webLoginCookieRenewEvery)
	f.request(f.cookie)
	if n := strings.Count(f.log.String(), "level=WARN"); n != 2 {
		t.Errorf("%d warn lines a minute later, want 2", n)
	}

	if err := os.Chmod(f.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, set := f.request(f.cookie); set == "" || set == f.cookie {
		t.Errorf("set %q once the dir is writable, want a new value", set)
	}
}

func TestWebGateRotation_PushSubscriptionSurvivesASwapAndGoesWithAReplacedValue(t *testing.T) {
	t.Parallel()
	f := startGate(t, nil)
	if err := f.w.SetPushSubscription(f.id, pushSub(pushEndpoint)); err != nil {
		t.Fatal(err)
	}
	f.clock.t = f.clock.t.Add(webValueRotationAge)
	_, current := f.request(f.cookie)
	if current == f.cookie || f.w.file.Logins[0].Push == nil {
		t.Fatalf("set %q, want a swap that keeps the subscription", current)
	}
	f.request(current)
	f.clock.t = f.clock.t.Add(webValueGrace)
	if status, _ := f.request(f.cookie); status != http.StatusUnauthorized {
		t.Errorf("replaced value: status %d, want 401", status)
	}
	// The subscription lives on the login's record, so it goes with the login.
	if len(f.w.file.Logins) != 0 || !slices.Equal(f.host.ids, []string{f.id}) {
		t.Errorf("%d logins, closed %v, want the login gone", len(f.w.file.Logins), f.host.ids)
	}
}

func TestWebGateRotation_FailedSaveOfTheSignOutIsTriedAgain(t *testing.T) {
	t.Parallel()
	f := startGate(t, nil)
	f.replace(t)
	if err := os.Chmod(f.dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.dir, 0o700) })
	if status, _ := f.request(f.cookie); status != http.StatusUnauthorized {
		t.Errorf("status %d, want 401", status)
	}
	if n := len(openStoreForTest(t, f.dir, f.clock).List()); n != 1 || len(f.w.List()) != 1 {
		t.Errorf("%d logins on disk, %d in memory, want the login kept", n, len(f.w.List()))
	}
	if strings.Contains(f.log.String(), "replaced value") || len(f.host.ids) != 0 {
		t.Errorf("closed %v, log %q, want neither", f.host.ids, f.log.String())
	}
	if err := os.Chmod(f.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f.request(f.cookie)
	if n := len(openStoreForTest(t, f.dir, f.clock).List()); n != 0 || strings.Count(f.log.String(), "replaced value") != 1 {
		t.Errorf("%d logins after the retry, log %q, want a sign out", n, f.log.String())
	}
}

func TestWebGateRotation_OffMakesNoSwapAndStillSignsOut(t *testing.T) {
	t.Parallel()
	on := true
	f := startGate(t, func() bool { return on })
	current := f.replace(t)
	on = false
	f.clock.t = f.clock.t.Add(48 * time.Hour)
	if status, set := f.request(current); status != http.StatusOK || set != current {
		t.Errorf("status %d set %q, want 200 and no swap", status, set)
	}
	if status, _ := f.request(f.cookie); status != http.StatusUnauthorized || len(f.w.List()) != 0 {
		t.Errorf("replaced value: status %d, %d logins, want 401 and a sign out", status, len(f.w.List()))
	}
}
