package webauth_test

import (
	"bufio"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/webauth"
)

// cookieLike is cookie with another value.
func cookieLike(cookie *http.Cookie, value string) *http.Cookie {
	return &http.Cookie{Name: cookie.Name, Value: value}
}

// sentValue gets the snapshot with cookie and returns the value the response
// set, or "" when it set none.
func (l *loginWeb) sentValue(t *testing.T, cookie *http.Cookie) string {
	t.Helper()
	resp, body := l.get(t, "/v1/snapshot", cookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("snapshot: status %d body %q, want 200", resp.StatusCode, body)
	}
	if set := resp.Cookies(); len(set) == 1 {
		return set[0].Value
	}
	return ""
}

// swap makes the value due and returns the cookie that replaces it.
func (l *loginWeb) swap(t *testing.T, cookie *http.Cookie) *http.Cookie {
	t.Helper()
	l.advance(24 * time.Hour)
	value := l.sentValue(t, cookie)
	if value == "" || value == cookie.Value {
		t.Fatalf("after 24h the response set %q, want a new value", value)
	}
	return cookieLike(cookie, value)
}

func (l *loginWeb) loginCount(t *testing.T) int {
	t.Helper()
	auth, err := webauth.OpenWebAuth(l.h.StateDir, l.now)
	if err != nil {
		t.Fatal(err)
	}
	return len(auth.List())
}

// eventStream opens /v1/events and returns a signal per line read; it is closed
// when the stream ends.
func (l *loginWeb) eventStream(t *testing.T, cookie *http.Cookie) <-chan struct{} {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, l.base+"/v1/events", nil)
	req.AddCookie(cookie)
	stream, err := servertest.WebClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Body.Close() })
	lines := make(chan struct{}, 1)
	go func() {
		defer close(lines)
		for sc := bufio.NewScanner(stream.Body); sc.Scan(); {
			select {
			case lines <- struct{}{}:
			default:
			}
		}
	}()
	return lines
}

func waitStreamEnd(t *testing.T, lines <-chan struct{}) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, open := <-lines:
			if !open {
				return
			}
		case <-deadline:
			t.Fatal("the event stream stayed open")
		}
	}
}

func TestWebLogin_ValueIsSwappedAfter24Hours(t *testing.T) {
	t.Parallel()
	l := startLoginWeb(t)
	cookie, _ := l.signIn(t)
	l.advance(23 * time.Hour)
	if got := l.sentValue(t, cookie); got != cookie.Value {
		t.Fatalf("at 23h the response set %q, want the same value", got)
	}
	l.advance(time.Hour)
	resp, _ := l.get(t, "/v1/snapshot", cookie)
	set := resp.Cookies()
	if len(set) != 1 || set[0].Value == cookie.Value || set[0].MaxAge != 30*24*60*60 {
		t.Fatalf("at 24h cookies %+v, want a new value for 30 days", set)
	}
	log := l.h.LogTail(50)
	var lines []string
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "web login value swapped") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "INFO") || !strings.Contains(lines[0], "127.0.0.1") || !strings.Contains(lines[0], "name") {
		t.Errorf("swap lines %q, want one info line with name and IP", lines)
	}
	if strings.Contains(log, cookie.Value) || strings.Contains(log, set[0].Value) {
		t.Error("the log holds a cookie value")
	}
}

func TestWebLogin_PreviousValueGetsTheCurrentOneUntilGraceEnds(t *testing.T) {
	t.Parallel()
	l := startLoginWeb(t)
	old, _ := l.signIn(t)
	cur := l.swap(t, old)
	for range 2 {
		if got := l.sentValue(t, old); got != cur.Value {
			t.Fatalf("previous value got %q, want the current value", got)
		}
	}
	l.sentValue(t, cur) // the device first sends the current value
	l.advance(4 * time.Minute)
	for range 2 {
		if got := l.sentValue(t, old); got != cur.Value {
			t.Fatalf("previous value in grace got %q, want the current value", got)
		}
	}
}

func TestWebLogin_SwapWaitsForTheGraceToEnd(t *testing.T) {
	t.Parallel()
	l := startLoginWeb(t)
	old, _ := l.signIn(t)
	cur := l.swap(t, old)
	// The response was lost: the device keeps the old value for two days.
	l.advance(48 * time.Hour)
	if got := l.sentValue(t, old); got != cur.Value {
		t.Fatalf("previous value got %q, want no third value", got)
	}
	if got := l.sentValue(t, cur); got != "" && got != cur.Value {
		t.Fatalf("first send of the current value got %q, want no swap", got)
	}
	if got := l.sentValue(t, old); got != cur.Value {
		t.Fatalf("previous value got %q, want it accepted in grace", got)
	}
	l.advance(5 * time.Minute)
	if got := l.sentValue(t, cur); got == "" || got == cur.Value || got == old.Value {
		t.Fatalf("after the grace the response set %q, want the next value", got)
	}
}

// replacedValue returns a login whose first value has been replaced and is past
// its grace.
func replacedValue(t *testing.T, l *loginWeb, old *http.Cookie) *http.Cookie {
	t.Helper()
	cur := l.swap(t, old)
	l.sentValue(t, cur)
	l.advance(6 * time.Minute)
	return cur
}

func TestWebLogin_ReplacedValueSignsTheLoginOut(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		path       string
		wantStatus int
		wantBody   string
	}{
		"api":   {path: "/v1/snapshot", wantStatus: http.StatusUnauthorized},
		"page":  {path: "/", wantStatus: http.StatusOK},
		"state": {path: "/v1/web/auth", wantStatus: http.StatusOK, wantBody: `"signed-out"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := startLoginWeb(t)
			old, _ := l.signIn(t)
			stream := l.eventStream(t, old)
			cur := replacedValue(t, l, old)
			resp, body := l.get(t, tc.path, old)
			if resp.StatusCode != tc.wantStatus || !strings.Contains(body, tc.wantBody) || len(resp.Cookies()) != 0 {
				t.Errorf("status %d cookies %v, want %d %s and no cookie", resp.StatusCode, resp.Cookies(), tc.wantStatus, tc.wantBody)
			}
			waitStreamEnd(t, stream)
			if n := l.loginCount(t); n != 0 {
				t.Errorf("%d web logins stored, want 0", n)
			}
			if resp, _ := l.get(t, "/v1/snapshot", cur); resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("current value after the sign out: status %d, want 401", resp.StatusCode)
			}
			l.get(t, "/v1/snapshot", old)
			log := l.h.LogTail(100)
			if strings.Count(log, "replaced value") != 1 || strings.Contains(log, "web login revoked") {
				t.Errorf("want one replaced value line and no revoke line:\n%s", log)
			}
			for _, line := range strings.Split(log, "\n") {
				if strings.Contains(line, "replaced value") && (!strings.Contains(line, "WARN") || !strings.Contains(line, "127.0.0.1") || !strings.Contains(line, "name")) {
					t.Errorf("line %q, want a warn with name and IP", line)
				}
			}
			if strings.Contains(log, old.Value) || strings.Contains(log, cur.Value) {
				t.Error("the log holds a cookie value")
			}
		})
	}
}

func TestWebLogin_UnknownValueSignsNothingOut(t *testing.T) {
	t.Parallel()
	l := startLoginWeb(t)
	cookie, _ := l.signIn(t)
	if resp, _ := l.get(t, "/v1/snapshot", cookieLike(cookie, "never-seen")); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unknown value: status %d, want 401", resp.StatusCode)
	}
	if n := l.loginCount(t); n != 1 {
		t.Errorf("%d web logins, want 1", n)
	}
}

func TestWebLogin_SwapKeepsStreamsAndHostedFiles(t *testing.T) {
	t.Parallel()
	f := startTokenFixture(t, func(c *server.Config) { c.SSEHeartbeat = 20 * time.Millisecond })
	token := f.mint(t)
	stream := f.l.eventStream(t, f.cookie)
	f.l.swap(t, f.cookie)
	// A line already buffered may predate the swap, so wait for two.
	for range 2 {
		select {
		case _, open := <-stream:
			if !open {
				t.Fatal("the swap ended the event stream")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no event stream line after the swap")
		}
	}
	// The token itself lives one hour, so mint it before the clock moves back.
	f.l.advance(-24 * time.Hour)
	if resp, _ := f.l.get(t, token, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("hosted-file token after the swap: status %d, want 200", resp.StatusCode)
	}
}

func TestWebLogin_RevokeByHandKeepsItsLogLine(t *testing.T) {
	t.Parallel()
	l := startLoginWeb(t)
	cookie, _ := l.signIn(t)
	_, state := l.get(t, "/v1/web/auth", cookie)
	_, id, _ := strings.Cut(state, `"login_id":"`)
	id, _, _ = strings.Cut(id, `"`)
	l.post(t, "/v1/web/logins/revoke", `{"id":"`+id+`"}`, cookie)
	if log := l.h.LogTail(20); strings.Count(log, "web login revoked") != 1 || strings.Contains(log, "replaced value") {
		t.Errorf("want one revoke line:\n%s", log)
	}
}
