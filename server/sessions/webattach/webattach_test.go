package webattach_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

func post(t *testing.T, f rigs.PromptFixture, path string, req wire.SessionAttachRequest) wire.SessionResult {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	code, out := servertest.WebPostJSON(t, f.Base+path, string(body), f.Ck, "", servertest.JSONPost(f.Base))
	if code != http.StatusOK {
		t.Fatalf("POST %s = %d %s", path, code, out)
	}
	var res wire.SessionResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func typeKey(t *testing.T, f rigs.PromptFixture, client string, r rune) wire.SessionResult {
	t.Helper()
	return post(t, f, "/v1/sessions/attach/input", wire.SessionAttachRequest{
		ID: f.ID, Client: client, Key: &wire.AttachKey{Code: int(r), Text: string(r)},
	})
}

// getEvents requests a client's event stream; query is appended to the URL.
func getEvents(t *testing.T, f rigs.PromptFixture, client, query string) *http.Response {
	t.Helper()
	u := f.Base + "/v1/sessions/attach/events/?id=" + url.QueryEscape(f.ID) + "&client=" + url.QueryEscape(client) + query
	req, err := http.NewRequestWithContext(f.Ctx, http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(f.Ck)
	resp, err := servertest.WebHTTPClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// events opens a client's event stream and returns the lines it delivers.
func events(t *testing.T, f rigs.PromptFixture, client string, query ...string) <-chan string {
	t.Helper()
	resp := getEvents(t, f, client, strings.Join(query, ""))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("events = %d", resp.StatusCode)
	}
	lines := make(chan string, 16)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		// A read error is the stream ending, which waitLine reports.
		_ = sc.Err()
	}()
	return lines
}

// waitLine reads until want shows up and returns the lines before it.
func waitLine(t *testing.T, lines <-chan string, want string) []string {
	t.Helper()
	timeout := time.After(10 * time.Second)
	var seen []string
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				t.Fatalf("event stream ended before %q", want)
			}
			if l == want {
				return seen
			}
			seen = append(seen, l)
		case <-timeout:
			t.Fatalf("no %q on the event stream", want)
		}
	}
}

func TestWebAttach_DetachEndsTheClientsStream(t *testing.T) {
	t.Parallel()
	f := rigs.StartCodexPromptSession(t)
	lines := events(t, f, "tab-a")
	other := events(t, f, "tab-b")
	post(t, f, "/v1/sessions/attach/detach", wire.SessionAttachRequest{ID: f.ID, Client: "tab-a"})
	waitLine(t, lines, "event: closed")
	select {
	case l, ok := <-other:
		if !ok || l == "event: closed" {
			t.Errorf("detaching tab-a ended tab-b's stream: %q", l)
		}
	default:
	}
}

// A tab that only watches keeps its attach: an idle close would hand the input
// back to gx and let the tab return as a non-owner.
// Large: an idle timeout closing an attach whose stream is still open needs the real web server, holder and timers together.
func TestWebAttach_OpenStreamKeepsAttachAlive(t *testing.T) {
	t.Parallel()
	f := rigs.StartCodexPromptSessionWith(t, func(c *server.Config) { c.WebAttachIdle = 200 * time.Millisecond })
	lines := events(t, f, "tab-a")
	quiet := time.After(time.Second)
	for {
		select {
		case l, ok := <-lines:
			if !ok || l == "event: closed" {
				t.Fatalf("attach with an open stream was closed (%q)", l)
			}
		case <-quiet:
			return
		}
	}
}

// With no stream open, the attach goes after the idle timeout and releases the
// input it owned, which tab-b's open stream sees as gx owning it.
func TestWebAttach_IdleAttachWithoutStreamCloses(t *testing.T) {
	t.Parallel()
	f := rigs.StartCodexPromptSessionWith(t, func(c *server.Config) { c.WebAttachIdle = 200 * time.Millisecond })
	typeKey(t, f, "tab-a", 'z')
	b := events(t, f, "tab-b")
	waitLine(t, b, ownerOther)
	waitLine(t, b, ownerGX)
}

const (
	ownerSelf    = `data: {"type":"owner","self":true}`
	ownerOther   = `data: {"type":"owner"}`
	ownerGX      = `data: {"type":"owner","gx":true}`
	ownerGXHeld  = `data: {"type":"owner","gx":true,"held":true}`
	blockedEvent = "event: blocked"
)

// Large: keys from a tab that does not own the input could reach the child, or a gx batch never hand input back; only a real holder and pty show it.
func TestOwner_MovesForGXBatchTakeOverAndDetachAndOnlyOwnerKeysReachTheChildOthersHearBlocked(t *testing.T) {
	t.Parallel()
	f := rigs.StartCodexPromptSession(t)
	a := events(t, f, "tab-a")
	b := events(t, f, "tab-b")
	// The first attach owns a fresh session.
	waitLine(t, a, ownerSelf)
	waitLine(t, b, ownerOther)

	// A gx batch takes the input from the owner and hands it back.
	c, err := holder.DialHolder(filepath.Join(f.H.SessionsDir, f.ID))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.BatchBegin(); err != nil {
		t.Fatal(err)
	}
	waitLine(t, a, ownerGXHeld)
	waitLine(t, b, ownerGXHeld)
	if err := c.BatchEnd(); err != nil {
		t.Fatal(err)
	}
	waitLine(t, a, ownerSelf)
	waitLine(t, b, ownerOther)

	// tab-a types as the owner; its keys reach the child.
	for _, r := range "zq1" {
		if res := typeKey(t, f, "tab-a", r); res.Refused {
			t.Fatalf("tab-a key refused: %+v", res)
		}
	}
	servertest.WaitForScreen(t, c, "zq1")
	// tab-b is not the owner: only tab-b hears its key was dropped, and the keys
	// do not reach the child.
	for _, r := range "yw2" {
		if res := typeKey(t, f, "tab-b", r); res.Refused {
			t.Fatalf("tab-b key refused: %+v", res)
		}
	}
	waitLine(t, b, blockedEvent)
	typeKey(t, f, "tab-a", '!')
	servertest.WaitForScreen(t, c, "zq1!")
	if servertest.ScreenHas(t, c, "yw2") {
		t.Error("keys from a client that does not own the input reached the child")
	}

	post(t, f, "/v1/sessions/attach/takeover", wire.SessionAttachRequest{ID: f.ID, Client: "tab-b"})
	waitLine(t, b, ownerSelf)
	seenByA := waitLine(t, a, ownerOther)
	if slices.Contains(seenByA, blockedEvent) {
		t.Errorf("tab-a was told about tab-b's blocked key: %q", seenByA)
	}

	post(t, f, "/v1/sessions/attach/detach", wire.SessionAttachRequest{ID: f.ID, Client: "tab-b"})
	waitLine(t, a, ownerGX)
}

// startBlockedQueueAgent queues a ticket whose agent waits on a permission
// prompt that the digit 1 answers.
func startBlockedQueueAgent(t *testing.T) (rigs.PromptFixture, wire.SessionInfo) {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	h.OnTurn(func(turn *servertest.Turn) { turn.Block("rg foo") })
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	if res, err := h.Client.Queue.Add(ctx, rigs.QueueRowTicket, "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	var row wire.SessionInfo
	servertest.WaitFor(t, 30*time.Second, "a Blocked Queue row", func() bool {
		if rows := rigs.QueueRows(t, h); len(rows) == 1 {
			row = rows[0]
		}
		return row.Status.State == wire.SessionBlocked
	})
	dir, err := nativerunner.OpenDir(row.Holder)
	if err != nil {
		t.Fatal(err)
	}
	// The fake takes a digit as the answer only on a redrawn dialog.
	if err := agentfake.SendTUIControl(h.Env("HOME"), dir.Meta.SessionID, agentfake.Control{
		Action: agentfake.ActionRedraw, Dialog: agentfake.BashPermissionDialog("rg foo"),
	}); err != nil {
		t.Fatal(err)
	}
	hs, err := h.Client.Handshake(ctx)
	if err != nil {
		t.Fatal(err)
	}
	f := rigs.PromptFixture{ID: row.ID}
	f.H, f.Ctx, f.Base, f.Ck = h, ctx, hs.WebURL, servertest.Login(t, h.StateDir, hs.WebURL)
	return f, row
}

func TestWebAttach_QueueAgentTakesInputOnlyWhenEnabledAndBlocked(t *testing.T) {
	t.Parallel()
	f, row := startBlockedQueueAgent(t)
	c, err := holder.DialHolder(row.Holder)
	if err != nil {
		t.Fatal(err)
	}
	send := func(enabled bool) map[string]wire.SessionResult {
		req := wire.SessionAttachRequest{ID: f.ID, Client: "tab-a", EnableTyping: enabled}
		key, paste := req, req
		key.Key = &wire.AttachKey{Code: '1', Text: "1"}
		paste.Paste = "typed by hand"
		return map[string]wire.SessionResult{
			"takeover": post(t, f, "/v1/sessions/attach/takeover", req),
			"paste":    post(t, f, "/v1/sessions/attach/input", paste),
			"key":      post(t, f, "/v1/sessions/attach/input", key),
		}
	}
	wantReadOnly := func(when string, got map[string]wire.SessionResult) {
		for name, res := range got {
			if !res.Refused || res.Reason != wire.ReasonSessionReadOnly {
				t.Errorf("%s: %s = %+v, want refusal %s", when, name, res, wire.ReasonSessionReadOnly)
			}
		}
	}

	wantReadOnly("not enabled", send(false))
	if code := getEvents(t, f, "tab-a", "").StatusCode; code != http.StatusConflict {
		t.Errorf("events without the enable = %d, want %d", code, http.StatusConflict)
	}

	lines := events(t, f, "tab-a", "&enable_typing=true")
	req := wire.SessionAttachRequest{ID: f.ID, Client: "tab-a", EnableTyping: true}
	if res := post(t, f, "/v1/sessions/attach/takeover", req); res.Refused {
		t.Fatalf("takeover = %+v", res)
	}
	waitLine(t, lines, ownerSelf)
	paste, key := req, req
	paste.Paste = "pasted on the dialog"
	if res := post(t, f, "/v1/sessions/attach/input", paste); res.Refused {
		t.Fatalf("paste = %+v", res)
	}
	key.Key = &wire.AttachKey{Code: '1', Text: "1"}
	if res := post(t, f, "/v1/sessions/attach/input", key); res.Refused {
		t.Fatalf("key = %+v", res)
	}
	servertest.WaitFor(t, 30*time.Second, "the agent to leave Blocked", func() bool {
		rows := rigs.QueueRows(t, f.H)
		return len(rows) == 1 && rows[0].Status.State != wire.SessionBlocked
	})
	// The key's redraw follows anything the paste drew.
	servertest.WaitFor(t, 30*time.Second, "the dialog to leave the screen", func() bool {
		return !servertest.ScreenHas(t, c, "Do you want to proceed?")
	})
	if servertest.ScreenHas(t, c, "pasted on the dialog") {
		t.Error("the waiting dialog took the paste")
	}

	wantReadOnly("left Blocked, same attach", send(true))
}

func TestWebAttach_BangPasteRefusedAndNotTyped(t *testing.T) {
	t.Parallel()
	f := rigs.StartCodexPromptSession(t)
	c, err := holder.DialHolder(filepath.Join(f.H.SessionsDir, f.ID))
	if err != nil {
		t.Fatal(err)
	}
	res := post(t, f, "/v1/sessions/attach/input", wire.SessionAttachRequest{ID: f.ID, Client: "tab-a", Paste: "!x"})
	if !res.Refused || res.Reason != wire.ReasonPromptPrefixNotAllowed || res.Message != "text may not start with !" {
		t.Fatalf("refusal = %+v", res)
	}
	// A later key shows the screen took input again, so "!x" being absent is
	// not just the screen not having redrawn yet.
	typeKey(t, f, "tab-a", 'q')
	servertest.WaitForScreen(t, c, "q")
	if servertest.ScreenHas(t, c, "!x") {
		t.Error("the refused paste reached the session")
	}
}

func TestWebAttach_Refusals(t *testing.T) {
	t.Parallel()
	f := rigs.StartCodexPromptSession(t)
	cases := map[string]wire.SessionAttachRequest{
		"unknown session": {ID: "nope", Client: "tab-a", Key: &wire.AttachKey{Code: 'a', Text: "a"}},
		"no client":       {ID: f.ID, Key: &wire.AttachKey{Code: 'a', Text: "a"}},
		"no input":        {ID: f.ID, Client: "tab-a"},
		"two inputs":      {ID: f.ID, Client: "tab-a", Paste: "x", Key: &wire.AttachKey{Code: 'a'}},
		"long client":     {ID: f.ID, Client: strings.Repeat("c", 65), Paste: "x"},
		"bang prefix":     {ID: f.ID, Client: "tab-a", Paste: "!x"},
	}
	for name, req := range cases {
		if res := post(t, f, "/v1/sessions/attach/input", req); !res.Refused {
			t.Errorf("%s: not refused: %+v", name, res)
		}
	}
}
