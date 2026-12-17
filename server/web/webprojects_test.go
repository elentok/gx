package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
)

// The web mux login is the only gate: the project routes answer like any
// other web route without the cookie.
func TestWeb_ProjectRoutesNeedTheLogin(t *testing.T) {
	t.Parallel()
	h, base, _ := folderEnv(t)
	web := servertest.WebBase(base)
	wantCode, wantBody := servertest.WebDoCookie(t, http.MethodGet, web+"/v1/checks/status", nil)
	if wantCode != http.StatusUnauthorized {
		t.Fatalf("checks/status without login = %d, want 401", wantCode)
	}
	cookie := servertest.Login(t, h.StateDir, web)
	reads := []string{"/v1/projects", "/v1/projects/folders?" + url.Values{"path": {"~/"}}.Encode()}
	for _, path := range reads {
		if code, body := servertest.WebDoCookie(t, http.MethodGet, web+path, nil); code != wantCode || body != wantBody {
			t.Errorf("GET %s without login = %d %q, want %d %q", path, code, body, wantCode, wantBody)
		}
		if code, body := servertest.WebDoCookie(t, http.MethodGet, web+path, cookie); code != http.StatusOK {
			t.Errorf("GET %s with login = %d %s, want 200", path, code, body)
		}
	}
	headers := servertest.JSONPost(web)
	const add = "/v1/projects/add"
	if code, body := servertest.WebPostJSON(t, web+add, `{"path":"~/code/app"}`, nil, "", headers); code != wantCode || body != wantBody {
		t.Errorf("POST %s without login = %d %q, want %d %q", add, code, body, wantCode, wantBody)
	}
	if code, body := servertest.WebPostJSON(t, web+add, `{"path":"relative"}`, cookie, "", headers); code != http.StatusOK {
		t.Errorf("POST %s with login = %d %s, want 200", add, code, body)
	}
}

// remove and set-path are terminal-only: a web click cannot unregister a project.
func TestWeb_ProjectRemoveAndSetPathAre404(t *testing.T) {
	t.Parallel()
	h, base, _ := folderEnv(t)
	web := servertest.WebBase(base)
	cookie := servertest.Login(t, h.StateDir, web)
	for _, path := range []string{"/v1/projects/remove", "/v1/projects/set-path"} {
		if code, _ := servertest.WebPostJSON(t, web+path, `{}`, cookie, "", servertest.JSONPost(web)); code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", path, code)
		}
	}
}

func TestWeb_ProjectAddOverTheWeb(t *testing.T) {
	t.Parallel()
	h, base, _ := folderEnv(t)
	web := servertest.WebBase(base)
	cookie := servertest.Login(t, h.StateDir, web)
	add := func(path string) string {
		t.Helper()
		code, body := servertest.WebPostJSON(t, web+"/v1/projects/add", `{"path":"`+path+`","vcs":"none"}`, cookie, "", servertest.JSONPost(web))
		if code != http.StatusOK {
			t.Fatalf("add %q = %d %s", path, code, body)
		}
		return body
	}
	if got := servertest.ReasonOf(t, add("code/app")); got != ops.AddRefusedRelativePath {
		t.Errorf("relative path reason = %q, want %q", got, ops.AddRefusedRelativePath)
	}
	if got := servertest.ReasonOf(t, add("~/code/app")); got != "" {
		t.Fatalf("~/code/app refused: %q", got)
	}
	_, list := servertest.WebDoCookie(t, http.MethodGet, web+"/v1/projects", cookie)
	if !strings.Contains(list, `"app"`) {
		t.Errorf("project list %s does not list app", list)
	}
}
