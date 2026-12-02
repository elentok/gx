package webflows

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/gxfixture/chatcapture"
)

func TestClaudeLogin_OkShapeSeedsALoggedInFixture(t *testing.T) {
	t.Parallel()
	r := start(t, "claude-login")
	if r.ClaudeLogin == nil || r.ChatCapture == "" {
		t.Fatalf("output = %+v, want claude_login and chat_capture", r.Output)
	}

	wantSessions := map[string]string{
		"login-chat":         "claude idle",
		"codex-chat":         "codex idle",
		"ended-chat":         "claude exited",
		"login-design":       "claude idle",
		"login-epic-iter-01": "claude working",
		"codex-epic-iter-01": "codex working",
	}
	wantPending := []string{"demo:codex-epic/02 concurrency cap", "demo:login-epic/02 concurrency cap"}

	client := r.Web(t)
	var snap wire.Snapshot
	var sessions map[string]string
	var pending []string
	if !testutil.Poll(r.BudgetLeft(), 100*time.Millisecond, func() bool {
		snap = wire.Snapshot{}
		client.Get(t, "/v1/snapshot", &snap)
		sessions = map[string]string{}
		for _, s := range snap.Sessions {
			sessions[s.Name] = s.Harness + " " + s.Status.State
		}
		pending = nil
		for _, p := range snap.Pending {
			pending = append(pending, p.Address+" "+p.Verdict)
		}
		slices.Sort(pending)
		return maps.Equal(sessions, wantSessions) && slices.Equal(pending, wantPending)
	}) {
		t.Fatalf("sessions = %v, want %v; pending = %v, want %v", sessions, wantSessions, pending, wantPending)
	}

	login := snap.ClaudeLogin
	if login == nil || login.State != claudelogin.ClaudeLoginStateLoggedIn ||
		login.Email != "dev@example.com" || login.Plan != "max" || login.Warning != nil {
		t.Fatalf("claude_login = %+v, want logged in as dev@example.com on max, no warning", login)
	}
	month := time.Now().AddDate(0, 0, 30)
	if login.ExpiresAt == nil || login.ExpiresAt.Sub(month).Abs() > time.Hour {
		t.Fatalf("expires_at = %v, want about %v", login.ExpiresAt, month)
	}

	assertClaudeLoginCalls(t, r.ClaudeLogin.CallsFile)
	assertDesignQuestionCaptured(t, r)
}

// assertClaudeLoginCalls checks the call log names both programs with their args.
func assertClaudeLoginCalls(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for line := range bytes.Lines(data) {
		var c claudefake.Call
		if err := json.Unmarshal(line, &c); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		if len(c.Args) > 0 {
			seen[c.Program+" "+c.Args[0]] = true
		}
	}
	for _, want := range []string{"claude auth", "claude --session-id", "security show-keychain-info"} {
		if !seen[want] {
			t.Errorf("no %q call in %s: %v", want, path, slices.Sorted(maps.Keys(seen)))
		}
	}
}

// assertDesignQuestionCaptured waits for the seeded design's question to reach
// the capture file.
func assertDesignQuestionCaptured(t *testing.T, r *running) {
	t.Helper()
	var captured []byte
	if !testutil.Poll(r.BudgetLeft(), 100*time.Millisecond, func() bool {
		captured, _ = os.ReadFile(r.ChatCapture)
		for line := range bytes.Lines(captured) {
			var l chatcapture.Line
			if json.Unmarshal(line, &l) == nil && l.Transport == "slack" && strings.Contains(l.Text, "Question login-design") {
				return true
			}
		}
		return false
	}) {
		t.Fatalf("no login-design question in the capture file:\n%s", captured)
	}
}
