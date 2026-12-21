package claudelogin_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/webauth"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil/claudefake"
)

const signInPath = "/v1/web/claude-login/sign-in/"

type signInWeb struct {
	h    *servertest.Harness
	base string
	// offset moves the server clock, so a second login gets a new TOTP code.
	offset *atomic.Int64
}

func (w signInWeb) now() time.Time { return time.Now().Add(time.Duration(w.offset.Load())) }

// twoLogins signs in two browsers.
func (w signInWeb) twoLogins(t *testing.T) (one, two *http.Cookie) {
	t.Helper()
	one, secret := servertest.SignIn(t, w.h, w.base, w.now)
	w.offset.Add(int64(31 * time.Second))
	code, err := webauth.TOTPCode(secret, w.now().Unix()/30)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, w.base+"/v1/web/auth/login",
		strings.NewReader(fmt.Sprintf(`{"password":%q,"totp_code":%q}`, servertest.LoginPassword, code)))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range servertest.JSONPost(w.base) {
		req.Header.Set(k, v)
	}
	resp, err := servertest.WebClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if len(resp.Cookies()) != 1 {
		t.Fatalf("second login: %d cookies", len(resp.Cookies()))
	}
	return one, resp.Cookies()[0]
}

func startSignInWeb(t *testing.T, fake *claudefake.Fake, mode string, opts ...func(*server.Config)) signInWeb {
	t.Helper()
	fake.Update(func(s *claudefake.State) { s.SignIn = mode })
	offset := &atomic.Int64{}
	h := start(t, fake, append([]func(*server.Config){func(c *server.Config) {
		c.WebAddr = "127.0.0.1:0"
		c.Clock = signInWeb{offset: offset}.now
	}}, opts...)...)
	waitBlock(t, h, "logged in", inState(loginwire.ClaudeLoginStateLoggedIn))
	cancelAtEnd(t, h.Server.ClaudeLogin())
	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return signInWeb{h: h, base: servertest.WebBase(hs.WebURL), offset: offset}
}

// call sends a GET for an empty body, else a browser write of body.
func (w signInWeb) call(t *testing.T, cookie *http.Cookie, path, body string) loginwire.ClaudeSignInResult {
	t.Helper()
	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	req, err := http.NewRequest(method, w.base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	if body != "" {
		for k, v := range servertest.JSONPost(w.base) {
			req.Header.Set(k, v)
		}
	}
	resp, err := servertest.WebClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var got loginwire.ClaudeSignInResult
	if err := json.Unmarshal(raw, &got); resp.StatusCode != http.StatusOK || err != nil {
		t.Fatalf("%s %s = %d %q, want a sign-in result", method, path, resp.StatusCode, raw)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("%s %s: Cache-Control = %q, want no-store", method, path, cc)
	}
	return got
}

func (w signInWeb) waitSignIn(t *testing.T, cookie *http.Cookie, want loginwire.ClaudeSignInState) loginwire.ClaudeSignIn {
	t.Helper()
	var got loginwire.ClaudeSignInResult
	servertest.WaitState(t, wait, "sign-in "+string(want), func() (bool, string) {
		got = w.call(t, cookie, signInPath, "")
		if got.SignIn == nil {
			return false, "no sign-in"
		}
		return got.SignIn.State == want, string(got.SignIn.State) + " " + got.SignIn.Reason
	})
	return *got.SignIn
}

func refused(t *testing.T, got loginwire.ClaudeSignInResult, reason string) {
	t.Helper()
	if !got.Refused || got.Reason != reason {
		t.Errorf("result = %+v, want refusal %s", got, reason)
	}
}

func TestClaudeLoginRoutesRunOneSignIn(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	w := startSignInWeb(t, fake, "ok")
	one, two := w.twoLogins(t)

	if got := w.call(t, one, signInPath, ""); got.Refused || got.SignIn != nil {
		t.Errorf("read before the first sign-in = %+v, want no sign-in", got)
	}
	refused(t, w.call(t, one, signInPath+"code", `{"code":"x"}`), loginwire.ReasonSignInNone)
	refused(t, w.call(t, one, signInPath+"cancel", "{}"), loginwire.ReasonSignInNone)

	started := w.call(t, one, signInPath+"start", "{}")
	if started.Refused || started.SignIn == nil || started.SignIn.ID == "" {
		t.Fatalf("start = %+v, want a sign-in with an id", started)
	}
	link := w.waitSignIn(t, one, loginwire.ClaudeSignInStateLink)
	if link.Link == "" {
		t.Fatalf("read = %+v, want a link", link)
	}
	again := w.call(t, two, signInPath+"start", "{}")
	if again.SignIn == nil || *again.SignIn != link {
		t.Errorf("start from a second login = %+v, want %+v", again.SignIn, link)
	}

	sent := w.call(t, two, signInPath+"code", `{"code":"`+signInCode+`"}`)
	if sent.Refused || sent.SignIn == nil || sent.SignIn.ID != link.ID {
		t.Fatalf("code = %+v, want the sign-in %s", sent, link.ID)
	}
	done := w.waitSignIn(t, one, loginwire.ClaudeSignInStateSuccess)
	if done.Email == "" || done.Plan == "" {
		t.Errorf("success = %+v, want the email and plan", done)
	}
}

func TestClaudeLoginRoutesRefuseAndCancel(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	w := startSignInWeb(t, fake, "hold-code")
	cookie := servertest.Login(t, w.h.StateDir, w.base)

	w.call(t, cookie, signInPath+"start", "{}")
	w.waitSignIn(t, cookie, loginwire.ClaudeSignInStateLink)
	w.call(t, cookie, signInPath+"code", `{"code":"`+signInCode+`"}`)
	refused(t, w.call(t, cookie, signInPath+"code", `{"code":"`+signInCode+`"}`), loginwire.ReasonSignInChecking)

	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })
	// One check can join an older one that read the keychain before the lock.
	servertest.WaitState(t, wait, "the keychain lock", func() (bool, string) {
		_, body := servertest.WebPostJSON(t, w.base+checkPath, "{}", cookie, "", servertest.JSONPost(w.base))
		return w.h.Server.ClaudeLogin().Status().State == claudelogin.StateLocked, body
	})
	refused(t, w.call(t, cookie, signInPath+"code", `{"code":"x"}`), loginwire.ReasonClaudeKeychainLocked)
}

func TestClaudeLoginRoutesCancel(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	w := startSignInWeb(t, fake, "ok")
	cookie := servertest.Login(t, w.h.StateDir, w.base)

	started := w.call(t, cookie, signInPath+"start", "{}")
	got := w.call(t, cookie, signInPath+"cancel", "{}")
	if got.Refused || got.SignIn == nil || got.SignIn.ID != started.SignIn.ID || got.SignIn.State != loginwire.ClaudeSignInStateCancelled {
		t.Errorf("cancel = %+v, want %s cancelled", got, started.SignIn.ID)
	}
}

func TestClaudeLoginRoutesCancelAfterTheLoginIsSaved(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	w := startSignInWeb(t, fake, "ok")
	cookie := servertest.Login(t, w.h.StateDir, w.base)
	fake.Update(func(s *claudefake.State) { s.StatusHang = true })
	before := len(statusCalls(fake))

	w.call(t, cookie, signInPath+"start", "{}")
	w.waitSignIn(t, cookie, loginwire.ClaudeSignInStateLink)
	w.call(t, cookie, signInPath+"code", `{"code":"`+signInCode+`"}`)
	servertest.WaitFor(t, wait, "the held check", func() bool { return len(statusCalls(fake)) > before })

	got := w.call(t, cookie, signInPath+"cancel", "{}")
	refused(t, got, loginwire.ReasonSignInSaved)
	if got.SignIn == nil || got.SignIn.State != loginwire.ClaudeSignInStateChecking {
		t.Errorf("cancel = %+v, want the sign-in still checking", got)
	}
	fake.Update(func(s *claudefake.State) { s.StatusHang = false })
	w.waitSignIn(t, cookie, loginwire.ClaudeSignInStateSuccess)
}

func TestClaudeLoginRoutesNeedTheWebLogin(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	w := startSignInWeb(t, fake, "ok")
	cookie := servertest.Login(t, w.h.StateDir, w.base)

	if code, body := servertest.WebDoCookie(t, http.MethodGet, w.base+signInPath, nil); code != http.StatusUnauthorized {
		t.Errorf("read without the web login = %d %q, want 401", code, body)
	}
	if code, body := servertest.WebDoCookie(t, http.MethodGet, w.base+signInPath+"other", cookie); code != http.StatusNotFound {
		t.Errorf("read below the route = %d %q, want 404", code, body)
	}
	for _, name := range []string{"start", "code", "cancel"} {
		path := signInPath + name
		if code, body := servertest.WebPostJSON(t, w.base+path, "{}", nil, "", servertest.JSONPost(w.base)); code != http.StatusUnauthorized {
			t.Errorf("%s without the web login = %d %q, want 401", name, code, body)
		}
		if code, body := servertest.WebPostJSON(t, w.base+path, "{}", cookie, "", nil); code < 400 || code >= 500 || code == http.StatusNotFound {
			t.Errorf("%s with no Origin or content type = %d %q, want a rejected write", name, code, body)
		}
		if code := socketPost(t, w.h, path); code != http.StatusNotFound {
			t.Errorf("%s on the socket = %d, want 404", name, code)
		}
	}
	if _, open := w.h.Server.ClaudeLogin().SignIns().Read(); open {
		t.Error("a rejected write started a sign-in")
	}
}
