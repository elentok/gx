package sessions_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
)

// webFocus is a banner session served on a web mux with a recording chat hook.
type webFocus struct {
	h       *servertest.Harness
	base    string
	cookie  *http.Cookie
	chat    *slackHook
	started int
	id      string
	step    func(agentfake.Control, string)
}

func startWebFocus(t *testing.T) *webFocus {
	t.Helper()
	chat := newSlackHook(t)
	gate := filepath.Join(t.TempDir(), "gate.json")
	h, ctx, evs, id, conv := startBannerSession(t, func(c *server.Config) {
		c.WebAddr = "127.0.0.1:0"
		c.Chat = notify.ServerChatConfig{SlackWebhookURL: chat.URL, GateStatePath: gate, FlushInterval: testFlushInterval}
	})
	started := chat.WaitStarted(t)
	afk := true
	if _, err := h.Client.Sessions.SetAFK(ctx, &afk); err != nil {
		t.Fatal(err)
	}
	hs, err := h.Client.Handshake(ctx)
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake web_url = %q (err %v)", hs.WebURL, err)
	}
	return &webFocus{h: h, base: hs.WebURL, cookie: servertest.Login(t, h.StateDir, hs.WebURL), chat: chat, started: started, id: id,
		step: func(c agentfake.Control, state string) { reach(ctx, t, h, evs, id, conv, c, state) }}
}

// openTab opens the web tab's event stream and returns its close.
func (f *webFocus) openTab(t *testing.T, client string) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.base+"/v1/events?client="+client, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(f.cookie)
	resp, err := servertest.WebClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
	}()
	return cancel
}

func (f *webFocus) report(t *testing.T, client string, focused bool, session string) string {
	t.Helper()
	return f.send(t, wire.FocusReport{Client: client, Focused: focused, Session: session})
}

func (f *webFocus) send(t *testing.T, r wire.FocusReport) string {
	t.Helper()
	body, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	code, res := servertest.WebPostJSON(t, f.base+"/v1/sessions/focus", string(body), f.cookie, "", servertest.JSONPost(f.base))
	if code != http.StatusOK {
		t.Fatalf("web focus = %d %s", code, res)
	}
	return res
}

func (f *webFocus) reportOnceConnected(t *testing.T, client string, focused bool, session string) {
	t.Helper()
	waitFor(t, func() bool {
		return !strings.Contains(f.report(t, client, focused, session), wire.ReasonFocusNotConnected)
	})
}

// Large: a visible tab could leave the banner or chat on, which needs the live session and focus reports.
func TestWebFocus_VisibleTabSilencesBannerAndAFKChat(t *testing.T) {
	t.Parallel()
	f := startWebFocus(t)
	f.openTab(t, "web-1")
	f.reportOnceConnected(t, "web-1", true, f.id)
	f.step(agentfake.Control{State: "done"}, wire.SessionIdle)
	if posts := f.chat.PostsAfterAlert(f.h, f.started); len(posts) != 0 {
		t.Errorf("chat posts = %q, want none", posts)
	}
	if banners, sounds := f.h.Banners.Sent(), f.h.Sounds.Played(); len(banners) != 0 || len(sounds) != 0 {
		t.Errorf("banners = %+v, sounds = %v; want none", banners, sounds)
	}
}

// Large: a hidden tab could silence alerts, which needs the live session and focus reports.
func TestWebFocus_HiddenTabSilencesNothing(t *testing.T) {
	t.Parallel()
	f := startWebFocus(t)
	f.openTab(t, "web-1")
	f.reportOnceConnected(t, "web-1", false, f.id)
	f.step(agentfake.Control{State: "done"}, wire.SessionIdle)
	if posts := f.chat.PostsAfterAlert(f.h, f.started); len(posts) != 1 {
		t.Errorf("chat posts = %q, want one", posts)
	}
	if banners := f.h.Banners.Sent(); len(banners) != 1 {
		t.Errorf("banners = %+v, want one", banners)
	}
}

// Large: the TUI could silence more than the banner, which needs the live session and focus reports.
func TestWebFocus_TUIStillSilencesBannerOnly(t *testing.T) {
	t.Parallel()
	f := startWebFocus(t)
	ctx := t.Context()
	openTUI(ctx, t, f.h, "tui-1")
	reportFocus(ctx, t, f.h, wire.FocusReport{Client: "tui-1", Focused: true, Session: f.id})
	f.step(agentfake.Control{State: "done"}, wire.SessionIdle)
	if posts := f.chat.PostsAfterAlert(f.h, f.started); len(posts) != 1 {
		t.Errorf("chat posts = %q, want one", posts)
	}
	if banners := f.h.Banners.Sent(); len(banners) != 0 {
		t.Errorf("banners = %+v, want none", banners)
	}
}

func TestWebFocus_ClickTargetStaysOnLastFocusedTUI(t *testing.T) {
	t.Parallel()
	f := startWebFocus(t)
	ctx := t.Context()
	openTUI(ctx, t, f.h, "tui-1")
	reportFocus(ctx, t, f.h, wire.FocusReport{Client: "tui-1", Focused: true})
	f.openTab(t, "web-1")
	f.reportOnceConnected(t, "web-1", true, "")

	res, err := f.h.Client.Sessions.Focus(ctx, f.id)
	if err != nil || res.Refused || res.Client != "tui-1" {
		t.Fatalf("focus = %+v, %v; want target tui-1", res, err)
	}
	f.step(agentfake.Control{State: "done"}, wire.SessionIdle)
	banners, _ := waitAlerts(f.h, 1)
	if len(banners) != 1 || banners[0].Execute != "gx agents focus "+f.id {
		t.Errorf("banners = %+v, want click to focus the TUI", banners)
	}
}

func TestWebFocus_RefusedWithoutAnOpenStream(t *testing.T) {
	t.Parallel()
	f := startWebFocus(t)
	if res := f.report(t, "web-1", true, f.id); !strings.Contains(res, wire.ReasonFocusNotConnected) {
		t.Errorf("result = %s, want %s", res, wire.ReasonFocusNotConnected)
	}
}

func TestWebFocus_FocusedReportMarksSessionRead(t *testing.T) {
	t.Parallel()
	f := startWebFocus(t)
	ctx := t.Context()
	f.step(agentfake.Control{State: "done"}, wire.SessionIdle)
	if !sessionUnread(ctx, t, f.h, f.id) {
		t.Fatal("session not unread after done")
	}
	f.openTab(t, "web-1")
	f.reportOnceConnected(t, "web-1", true, f.id)
	if sessionUnread(ctx, t, f.h, f.id) {
		t.Error("session still unread after a focused web report")
	}
}

// Large: an older report could override a newer one, which needs the live session and focus reports.
func TestWebFocus_OlderReportIsIgnored(t *testing.T) {
	t.Parallel()
	f := startWebFocus(t)
	ctx := t.Context()
	closeTab := f.openTab(t, "web-1")
	// The newer report has no session on screen, so applying the older one
	// would silence the banner and read the session.
	newer := wire.FocusReport{Client: "web-1", Focused: true, Seq: 2}
	older := wire.FocusReport{Client: "web-1", Focused: true, Session: f.id, Seq: 1}
	waitFor(t, func() bool { return !strings.Contains(f.send(t, newer), wire.ReasonFocusNotConnected) })
	if res := f.send(t, older); strings.TrimSpace(res) != "{}" {
		t.Errorf("older report = %s, want an empty result", res)
	}
	f.step(agentfake.Control{State: "done"}, wire.SessionIdle)
	f.chat.PostsAfterAlert(f.h, f.started)
	if banners := f.h.Banners.Sent(); len(banners) != 1 {
		t.Errorf("banners = %+v, want one: the stored report changed", banners)
	}
	f.send(t, older)
	if !sessionUnread(ctx, t, f.h, f.id) {
		t.Fatal("older report read the session")
	}

	closeTab()
	waitFor(t, func() bool { return strings.Contains(f.send(t, older), wire.ReasonFocusNotConnected) })
	f.openTab(t, "web-1")
	waitFor(t, func() bool { return !strings.Contains(f.send(t, older), wire.ReasonFocusNotConnected) })
	if !sessionUnread(ctx, t, f.h, f.id) {
		t.Fatal("older report read the session after a reconnect")
	}

	older.Seq = 3
	f.send(t, older)
	if sessionUnread(ctx, t, f.h, f.id) {
		t.Error("session still unread after a newer report")
	}
}

func sessionUnread(ctx context.Context, t *testing.T, h *servertest.Harness, id string) bool {
	t.Helper()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range snap.Sessions {
		if s.ID == id {
			return s.Unread.Unread
		}
	}
	t.Fatalf("no session %s", id)
	return false
}
