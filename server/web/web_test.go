package web_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/web"
)

// noRedirect lets a test see the redirect itself instead of its target.
var noRedirect = &http.Client{
	Transport:     servertest.WebClient().Transport,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// webHostPort returns the host:port of a web URL.
func webHostPort(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}
	return u.Host
}

var webSend = servertest.WebSend

func TestWeb_WriteRequestOriginAndJSONCheck(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	host := webHostPort(base)
	hostname, port, _ := net.SplitHostPort(host)
	otherPort := "http://" + hostname + ":1"
	if port == "1" {
		otherPort = "http://" + hostname + ":2"
	}
	js := "application/json"
	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"no origin", map[string]string{"Content-Type": js}, 403},
		{"other host", map[string]string{"Origin": "http://evil.example", "Content-Type": js}, 403},
		{"other port", map[string]string{"Origin": otherPort, "Content-Type": js}, 403},
		{"null origin", map[string]string{"Origin": "null", "Content-Type": js}, 403},
		{"text/plain", map[string]string{"Origin": base, "Content-Type": "text/plain"}, 403},
		{"no content type", map[string]string{"Origin": base}, 403},
		{"valid", map[string]string{"Origin": base, "Content-Type": js}, 404},
		{"scheme ignored", map[string]string{"Origin": "https://" + host, "Content-Type": js}, 404},
		{"charset param", map[string]string{"Origin": base, "Content-Type": js + "; charset=utf-8"}, 404},
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		for _, tc := range cases {
			for _, path := range []string{"/v1/snapshot", "/nope"} {
				if got := webSend(t, h, method, base+path, tc.headers); got != tc.want {
					t.Errorf("%s %s (%s) = %d, want %d", method, path, tc.name, got, tc.want)
				}
			}
		}
	}
}

func TestWeb_GetNeedsNoOrigin(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	if code, _ := servertest.WebDo(t, h, http.MethodGet, base+"/v1/snapshot"); code != http.StatusOK {
		t.Errorf("GET without Origin = %d, want 200", code)
	}
}

// The login check runs before the Origin check, so an unauthenticated write is
// 401 even with a bad Origin.
func TestWeb_WriteLoginCheckComesFirst(t *testing.T) {
	t.Parallel()
	_, base := servertest.StartWeb(t)
	if code, _ := servertest.WebDoCookie(t, http.MethodPost, base+"/nope", nil); code != http.StatusUnauthorized {
		t.Errorf("unauthenticated POST = %d, want 401", code)
	}
}

func TestWeb_OffByDefault(t *testing.T) {
	t.Parallel()
	hs, err := servertest.Start(t).Client.Handshake(context.Background())
	if err != nil || hs.WebURL != "" || hs.WebError != "" {
		t.Errorf("handshake web fields = %q %q (err %v), want empty", hs.WebURL, hs.WebError, err)
	}
}

// webGet sends an authenticated GET with extra headers and returns the response.
func webGet(t *testing.T, h *servertest.Harness, url string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(servertest.Login(t, h.StateDir, servertest.WebBase(url)))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := servertest.WebClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// The embed is the placeholder or a built dist, depending on whether make
// web-build ran, so this checks the root and the 404s; the asset rules run
// against a fake build in TestServeAsset_CacheHeaders.
func TestWeb_ServesIndexOnlyAtRoot(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	resp := webGet(t, h, base+"/", nil)
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/html") ||
		!strings.Contains(strings.ToLower(string(body)), "<!doctype html>") {
		t.Fatalf("GET / = %d %s %q", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-cache" {
		t.Errorf("GET / Cache-Control = %q, want no-cache", got)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("GET / has no ETag")
	}
	if got := webGet(t, h, base+"/", map[string]string{"If-None-Match": etag}).StatusCode; got != http.StatusNotModified {
		t.Errorf("GET / with matching If-None-Match = %d, want 304", got)
	}
	for _, path := range []string{"/assets/missing.js", "/stats", "/some/client/route", "/index.html"} {
		if code, _ := servertest.WebDo(t, h, http.MethodGet, base+path); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
}

func TestServeAsset_CacheHeaders(t *testing.T) {
	t.Parallel()
	handler := web.ServeAsset(fstest.MapFS{
		"index.html":              {Data: []byte("<!doctype html>")},
		"apple-touch-icon.png":    {Data: []byte("png")},
		"assets/index-AbC123.js":  {Data: []byte("js")},
		"assets/index-AbC123.css": {Data: []byte("css")},
	})
	cases := []struct{ path, cache string }{
		{"/", "no-cache"},
		{"/apple-touch-icon.png", "no-cache"},
		{"/assets/index-AbC123.js", "max-age=31536000, immutable"},
		{"/assets/index-AbC123.css", "max-age=31536000, immutable"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != tc.cache {
			t.Errorf("GET %s = %d Cache-Control %q, want 200 %q", tc.path, rec.Code, rec.Header().Get("Cache-Control"), tc.cache)
		}
	}
	for _, path := range []string{"/assets/missing.js", "/assets/", "/assets", "/stats"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
}

func TestServeAsset_ServiceWorker(t *testing.T) {
	t.Parallel()
	handler := web.ServeAsset(fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html>")},
		"sw.js":      {Data: []byte("self.skipWaiting()")},
	})
	// No login cookie: the handler is the whole path, so the worker is open.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache" ||
		!strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Errorf("GET /sw.js = %d Cache-Control %q Content-Type %q", rec.Code, rec.Header().Get("Cache-Control"), rec.Header().Get("Content-Type"))
	}
}

func TestServeAsset_ManifestContentType(t *testing.T) {
	t.Parallel()
	handler := web.ServeAsset(fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html>")},
		"manifest.webmanifest": {Data: []byte("{}")},
		"manifest.json":        {Data: []byte("{}")},
		"pwa-icon-192.png":     {Data: []byte("png")},
	})
	for _, path := range []string{"/manifest.webmanifest", "/manifest.json"} {
		// No login cookie: the handler is the whole path, so the manifest is open.
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/manifest+json" ||
			rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("GET %s = %d %q %q, want 200 application/manifest+json no-cache",
				path, rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"))
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/pwa-icon-192.png", nil))
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("icon Content-Type = %q, want image/png", got)
	}
}

func TestWeb_SessionReadsAreServed(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	if code, _ := servertest.WebDo(t, h, http.MethodGet, base+"/v1/sessions"); code != http.StatusOK {
		t.Errorf("GET /v1/sessions = %d", code)
	}
	// A bad id is the handler's 400; an unserved route would be a 404.
	if code, _ := servertest.WebDo(t, h, http.MethodGet, base+"/v1/sessions/chat?session=../x"); code != http.StatusBadRequest {
		t.Errorf("GET /v1/sessions/chat = %d, want 400", code)
	}
	if code, _ := servertest.WebDo(t, h, http.MethodGet, base+"/v1/sessions/screen?session=../x"); code != http.StatusBadRequest {
		t.Errorf("GET /v1/sessions/screen = %d, want 400", code)
	}
}

func TestWeb_HealthReadIsServed(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	if code, _ := servertest.WebDo(t, h, http.MethodGet, base+"/v1/health"); code != http.StatusOK {
		t.Errorf("GET /v1/health = %d", code)
	}
}

func TestUsageSummary_WebServesRead(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	if code, _ := servertest.WebDo(t, h, http.MethodGet, base+"/v1/usage/summary"); code != http.StatusOK {
		t.Errorf("GET /v1/usage/summary = %d", code)
	}
}

func TestWeb_EverythingElseIs404(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	validWrite := map[string]string{"Origin": base, "Content-Type": "application/json"}
	webAllowed := []string{
		"GET /v1/mock-review",
		"GET /v1/mock-review/picture",
		"POST /v1/mock-review/answer",
		"POST /v1/mock-review/mark",
		"POST /v1/mock-review/finish",
		"GET /v1/snapshot",
		"GET /v1/events",
		"GET /v1/tickets/detail",
		"GET /v1/epics/detail",
		"GET /v1/epics/archived",
		"GET /v1/epics/archived/detail",
		"GET /v1/epics",
		"GET /v1/backlog",
		"GET /v1/one-offs",
		"GET /v1/presentations",
		"GET /v1/presentations/show",
		"GET /v1/follow-ups",
		"GET /v1/find-text/",
		"GET /v1/initiatives",
		"GET /v1/initiatives/detail",
		"GET /v1/stats",
		"GET /v1/stats/pins",
		"GET /v1/stats/spend",
		"GET /v1/diff/files",
		"GET /v1/diff/patch",
		"GET /v1/diff/commits",
		"GET /v1/diff/blob",
		"GET /v1/diff/worktree",
		"GET /v1/diff/comments",
		"GET /v1/health",
		"GET /v1/usage/summary",
		"GET /v1/restart/check",
		"GET /v1/restart/blockers",
		"GET /v1/projects/worktrees",
		"GET /v1/projects/folders",
		"GET /v1/projects",
		"POST /v1/projects/add",
		"GET /v1/checks/status",
		"GET /v1/cleanup",
		"GET /v1/tips",
		"GET /v1/schedules",
		"GET /v1/schedules/show",
		"POST /v1/schedules/create",
		"POST /v1/schedules/edit",
		"POST /v1/schedules/switch",
		"POST /v1/schedules/delete",
		"POST /v1/schedules/run-now",
		"POST /v1/cleanup/scan",
		"POST /v1/cleanup/remove-worktree",
		"POST /v1/cleanup/remove-unmerged-worktree",
		"POST /v1/cleanup/archive-epic",
		"POST /v1/cleanup/agent",
		"POST /v1/cleanup/add-code-review",
		"POST /v1/cleanup/delete-branch",
		"GET /v1/settings",
		"POST /v1/settings",
		"GET /v1/settings/agents",
		"POST /v1/settings/agents",
		"GET /v1/sessions",
		"GET /v1/sessions/closed",
		"GET /v1/sessions/closed/transcript",
		"GET /v1/sessions/chat",
		"GET /v1/sessions/chat/archive",
		"GET /v1/sessions/screen",
		"GET /v1/sessions/commands",
		"GET /v1/sessions/models",
		"GET /v1/sessions/permission",
		"POST /v1/tickets/answer",
		"POST /v1/tickets/unpark",
		"POST /v1/tickets/resume",
		"POST /v1/agents/answer",
		"POST /v1/tickets/retry",
		"POST /v1/tickets/keep-waiting",
		"POST /v1/tickets/stop-task",
		"POST /v1/tickets/merge",
		"POST /v1/tickets/start-over",
		"POST /v1/tickets/cancel",
		"POST /v1/epics/mark-seen",
		"POST /v1/epics/blocker",
		"POST /v1/epics/slices-order",
		"POST /v1/sessions/stop",
		"POST /v1/sessions/remove",
		"POST /v1/sessions/resume",
		"POST /v1/designs/open",
		"POST /v1/designs/delete",
		"POST /v1/designs/promote-retry",
		"GET /v1/designs/drafts",
		"GET /v1/designs/drafts/read",
		"GET /v1/designs/drafts/slug-taken",
		"POST /v1/designs/drafts/save",
		"POST /v1/agents/drafts/create",
		"POST /v1/scratchpad/read",
		"POST /v1/scratchpad/save",
		"POST /v1/agents/drafts/delete",
		"POST /v1/designs/drafts/target",
		"POST /v1/designs/drafts/delete",
		"POST /v1/designs/drafts/remove-if-empty",
		"POST /v1/designs/drafts/lease",
		"POST /v1/designs/drafts/images",
		"POST /v1/designs/drafts/images/delete",
		"GET /v1/designs/drafts/images",
		"GET /v1/designs/images",
		"GET /v1/designs/images/read",
		"GET /v1/designs/drafts/last-project",
		"POST /v1/designs/drafts/last-project",
		"POST /v1/tickets/fix-agent",
		"POST /v1/backlog/start-design",
		"POST /v1/backlog/finish-move",
		"POST /v1/initiatives/start-session",
		"POST /v1/projects/retry-migration",
		"POST /v1/sessions/run-action",
		"POST /v1/sessions/prompt",
		"POST /v1/sessions/rename",
		"POST /v1/sessions/images",
		"POST /v1/sessions/images/delete",
		"GET /v1/sessions/images",
		"POST /v1/sessions/keys",
		"POST /v1/sessions/answer",
		"POST /v1/sessions/create",
		"POST /v1/sessions/interrupt",
		"POST /v1/sessions/switch",
		"POST /v1/sessions/auto-advance",
		"POST /v1/sessions/auto-advance/cancel",
		"POST /v1/sessions/auto-queue",
		"POST /v1/sessions/auto-queue/cancel",
		"POST /v1/sessions/focus",
		"POST /v1/sessions/subagent-watch",
		"POST /v1/sessions/start-check-scan",
		"POST /v1/sessions/dismiss",
		"POST /v1/sessions/progress/remove",
		"POST /v1/sessions/dismiss-notice",
		"POST /v1/sessions/next-prompt",
		"POST /v1/sessions/star-link",
		"POST /v1/sessions/unstar-link",
		"GET /v1/workspaces",
		"POST /v1/workspaces/create",
		"POST /v1/workspaces/rename",
		"POST /v1/workspaces/delete",
		"POST /v1/workspaces/reorder",
		"POST /v1/workspaces/move",
		"POST /v1/workspaces/remove",
		"POST /v1/workspaces/view",
		"POST /v1/workspaces/star",
		"POST /v1/workspaces/unstar",
		"POST /v1/workspaces/hold",
		"POST /v1/epics/archive",
		"POST /v1/epics/unarchive",
		"POST /v1/workspaces/unhold",
		"POST /v1/queue/add",
		"POST /v1/queue/remove",
		"POST /v1/epics/merge",
		"POST /v1/epics/create-pr",
		"POST /v1/epics/attach-pr",
		"POST /v1/epics/try-again",
		"POST /v1/epics/mark-merged",
		"POST /v1/epics/stop-opening-pr",
		"POST /v1/epics/stash-merge",
		"POST /v1/epics/rebase",
		"POST /v1/epics/rebase-preview",
		"POST /v1/epics/rebase-try-again",
		"POST /v1/epics/rebase-resume-without",
		"POST /v1/epics/rebase-push-preview",
		"POST /v1/epics/rebase-push-again",
		"POST /v1/afk",
		"POST /v1/rest/active",
		"POST /v1/rest/unlock",
		"POST /v1/usage/override",
		"POST /v1/usage/refresh",
		"POST /v1/checks/save",
		"POST /v1/disk/clean",
		"POST /v1/restart",
		"POST /v1/hosted-files/resolve",
		"GET /v1/hosted-files/roots",
		"POST /v1/hosted-files/roots/add",
		"POST /v1/hosted-files/roots/remove",
		"GET /v1/dev-build",
		"POST /v1/dev-build/start",
		"POST /v1/dev-build/cancel",
		"POST /v1/follow-ups/retry",
		"POST /v1/follow-ups/answer",
		"POST /v1/follow-ups/reopen",
		"POST /v1/follow-ups/close",
		"GET /v1/follow-ups/kept",
		"POST /v1/follow-ups/ready-close",
		"POST /v1/follow-ups/ready-move",
		"GET /v1/follow-ups/backlogs",
		"POST /v1/follow-ups/urgent",
	}
	for _, pattern := range server.RoutePatterns() {
		method, path, _ := strings.Cut(pattern, " ")
		if slices.Contains(webAllowed, pattern) {
			continue
		}
		if code := webSend(t, h, method, base+path, validWrite); code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", pattern, code)
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		for _, path := range []string{"/v1/snapshot", "/v1/events", "/"} {
			if code := webSend(t, h, method, base+path, validWrite); code != http.StatusNotFound {
				t.Errorf("%s %s = %d, want 404", method, path, code)
			}
		}
	}
}

// An old sign-in link or an old gx_web cookie is not a login: the page is served
// like for any visitor, nothing is set, and the API stays closed.
func TestWeb_OldTokenLinkAndCookieAreIgnored(t *testing.T) {
	t.Parallel()
	_, base := servertest.StartWeb(t)
	req, err := http.NewRequest(http.MethodGet, base+"/?gx_token=abc", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "gx_web", Value: "x"})
	resp, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(strings.ToLower(string(body)), "<!doctype html>") {
		t.Errorf("GET /?gx_token = %d %q, want the HTML page", resp.StatusCode, body)
	}
	if len(resp.Cookies()) != 0 {
		t.Errorf("old token link set cookies %v, want none", resp.Cookies())
	}
	if code, _ := servertest.WebDoCookie(t, http.MethodGet, base+"/v1/snapshot?gx_token=abc", &http.Cookie{Name: "gx_web", Value: "x"}); code != http.StatusUnauthorized {
		t.Errorf("snapshot with an old token and cookie = %d, want 401", code)
	}
}

func TestWeb_StartDeletesTheOldTokenFile(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	path := filepath.Join(h.StateDir, "web-token")
	if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.Restart(t)
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("web-token after start: %v, want it deleted", err)
	}
}

func TestWeb_CookieAuthenticatesEventStream(t *testing.T) {
	t.Parallel()
	h, base := servertest.StartWeb(t)
	req, err := http.NewRequest(http.MethodGet, base+"/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(servertest.Login(t, h.StateDir, base))
	resp, err := servertest.WebClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /v1/events = %d, want 200", resp.StatusCode)
	}
}

func TestWeb_BindFailureIsReportedAndServerKeepsRunning(t *testing.T) {
	t.Parallel()
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { taken.Close() })
	h := servertest.StartWithStore(t, t.TempDir(), func(c *server.Config) { c.WebAddr = taken.Addr().String() })

	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if hs.WebURL != "" || hs.WebError == "" {
		t.Errorf("handshake web fields = %q %q, want an error and no url", hs.WebURL, hs.WebError)
	}
}

// Browsers share cookies across ports on one host, so two servers must not
// overwrite each other's session.
func TestWeb_TwoServersKeepSeparateCookies(t *testing.T) {
	t.Parallel()
	h1, base1 := servertest.StartWeb(t)
	h2, base2 := servertest.StartWeb(t)
	c1, c2 := servertest.Login(t, h1.StateDir, base1), servertest.Login(t, h2.StateDir, base2)
	if c1.Name == c2.Name {
		t.Fatalf("both servers use cookie %q", c1.Name)
	}
	for _, tc := range []struct {
		base    string
		cookies []*http.Cookie
	}{{base1, []*http.Cookie{c1, c2}}, {base2, []*http.Cookie{c2, c1}}} {
		req, _ := http.NewRequest(http.MethodGet, tc.base+"/v1/snapshot", nil)
		for _, c := range tc.cookies {
			req.AddCookie(c)
		}
		resp, err := servertest.WebClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s with both cookies = %d, want 200", tc.base, resp.StatusCode)
		}
	}
}
