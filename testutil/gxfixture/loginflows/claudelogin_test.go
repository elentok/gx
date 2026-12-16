package loginflows

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/gxfixture/chatcapture"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
	"github.com/elentok/gx/transcript"
)

// Large: only a real server shows the seeded sessions, pending tickets, login and fake calls agree end to end.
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

// The ticket of the claude-login scenario's login-turns agent, and one no agent
// works on.
const (
	loginTurnsTicket = "demo:login-epic/01"
	noSuchTicket     = "demo:login-epic/99"
)

// Large: only a running ticket agent shows a fake Claude turn finishes the ticket through the real server.
func TestClaudeLogin_TurnUnderAPIOKFinishesTheTicket(t *testing.T) {
	t.Parallel()
	r := start(t, "claude-login")
	r.waitTicketAgent(t, r.Web(t))

	r.claude(t, "turn", loginTurnsTicket)

	r.waitTicketDone(t)
}

// Large: only a real server and agent show the login error turn, the logged-out state and the automatic continue after recovery.
func TestClaudeLogin_TurnUnderALogoutEndsOnALoginError(t *testing.T) {
	t.Parallel()
	r := start(t, "claude-login")
	web := r.Web(t)
	meta := r.waitTicketAgent(t, web)

	r.claude(t, "api", claudefake.APILoggedOut)
	r.claude(t, "login", "logged-out")
	r.claude(t, "turn", loginTurnsTicket)

	r.assertLoginErrorLine(t, meta)
	r.WaitSnapshot(t, web, "the logged-out state", func(s wire.Snapshot) bool {
		return s.ClaudeLogin != nil && s.ClaudeLogin.State == claudelogin.ClaudeLoginStateLoggedOut
	})
	if n := r.testRequests(t); n != 1 {
		t.Fatalf("test requests after the error turn = %d, want 1", n)
	}

	// gx sends the continue itself once the login works.
	r.claude(t, "api", claudefake.APIOK)
	r.claude(t, "login", "ok")
	r.claude(t, "advance", "30s")

	r.waitTicketDone(t)
}

// Large: only a real server shows an agent-only failure keeps the login healthy and gx still sends the continue after the retry delay.
func TestClaudeLogin_AgentFailFailsOnlyTheAgentsTurns(t *testing.T) {
	t.Parallel()
	r := start(t, "claude-login")
	web := r.Web(t)
	meta := r.waitTicketAgent(t, web)

	r.claude(t, "agent-fail", loginTurnsTicket+" on")
	r.claude(t, "turn", loginTurnsTicket)

	r.assertLoginErrorLine(t, meta)
	if !testutil.Poll(r.BudgetLeft(), 100*time.Millisecond, func() bool { return r.testRequests(t) > 0 }) {
		t.Fatal("no test request after the error turn")
	}
	var snap wire.Snapshot
	web.Get(t, "/v1/snapshot", &snap)
	if snap.ClaudeLogin == nil || snap.ClaudeLogin.State != claudelogin.ClaudeLoginStateLoggedIn {
		t.Fatalf("claude_login = %+v, want logged in: the test request succeeds", snap.ClaudeLogin)
	}
	if n := r.testRequests(t); n != 1 {
		t.Fatalf("test requests after the error turn = %d, want 1", n)
	}

	// gx sends the continue itself, a retry delay after the successful test
	// request.
	r.claude(t, "agent-fail", loginTurnsTicket+" off")
	// The hold arms that delay with no sign a test can see, and a single advance
	// made before it would never make it due.
	var status string
	if !testutil.Poll(r.BudgetLeft(), time.Second, func() bool {
		r.claude(t, "advance", "1m")
		status = r.TicketStatus(t, loginTurnsTicket)
		return status == "done"
	}) {
		history := fmt.Sprintf("%+v", r.History(t, loginTurnsTicket).Events)
		shown, _ := r.TryGx(t, "tickets", "show", loginTurnsTicket)
		t.Fatal(agentFailFailureMessage(status, r.testRequests(t), pauseReasonLine(shown), history))
	}
}

// pauseReasonLine picks the pause or wait reason out of `gx tickets show` output.
func pauseReasonLine(shown string) string {
	for line := range strings.Lines(shown) {
		if l := strings.ToLower(line); strings.Contains(l, "pause_reason") || strings.Contains(l, "wait") {
			return strings.TrimSpace(line)
		}
	}
	return "none shown"
}

// agentFailFailureMessage is the failure text of the continue-to-done step. It
// is a function so a plain test can check the lines a red run prints.
func agentFailFailureMessage(status string, requests int, pauseReason, history string) string {
	continued := "no"
	if strings.Contains(history, "continue") {
		continued = "yes"
	}
	return fmt.Sprintf("%s status = %q, want done; test requests = %d\npause/wait reason: %s\ncontinue delivered: %s\nhistory:\n%s",
		loginTurnsTicket, status, requests, pauseReason, continued, history)
}

func TestAgentFailFailureMessage(t *testing.T) {
	t.Parallel()
	got := agentFailFailureMessage("claimed", 1, "pause_reason: login", "[a continue b]")
	for _, want := range []string{"pause/wait reason: pause_reason: login", "continue delivered: yes"} {
		if !strings.Contains(got, want) {
			t.Errorf("message = %q, want %q", got, want)
		}
	}
	if !strings.Contains(agentFailFailureMessage("claimed", 1, "none shown", "[a]"), "continue delivered: no") {
		t.Error("a history with no continue must say not delivered")
	}
}

// Large: only a running agent process shows that die really kills it.
func TestClaudeLogin_DieKillsTheTicketAgent(t *testing.T) {
	t.Parallel()
	r := start(t, "claude-login")
	meta := r.waitTicketAgent(t, r.Web(t))

	for action, value := range map[string]string{
		"turn": noSuchTicket, "die": noSuchTicket, "agent-fail": noSuchTicket + " on",
	} {
		err := fixturectl.ApplyClaude(r.Output, action, value)
		if err == nil || !strings.Contains(err.Error(), "no agent for "+noSuchTicket) {
			t.Errorf("%s %s = %v, want an unknown-target error", action, value, err)
		}
	}

	r.claude(t, "die", loginTurnsTicket)

	if err := syscall.Kill(meta.PID, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("kill -0 %d = %v, want no such process", meta.PID, err)
	}
}

// Large: only a real chat session shows a fake turn adds an agent message and a logged-out turn ends on a login error.
func TestClaudeLogin_TurnOnAChatSession(t *testing.T) {
	t.Parallel()
	r := start(t, "claude-login")
	id := r.sessionID(t, "login-chat")
	replies := len(agentMessages(r.chat(t, id)))

	r.claude(t, "turn", "login-chat")

	if got := len(agentMessages(r.chat(t, id))); got != replies+1 {
		t.Fatalf("agent messages after the turn = %d, want %d", got, replies+1)
	}

	r.claude(t, "api", claudefake.APILoggedOut)
	r.claude(t, "turn", "login-chat")

	r.assertLoginErrorLine(t, nativerunner.Meta{SessionID: r.chat(t, id).ConversationID})
}

// Large: only a real design session shows a fake turn raises the run-end Continue in the chat.
func TestClaudeLogin_TurnOnADesignSessionRaisesContinue(t *testing.T) {
	t.Parallel()
	r := start(t, "claude-login")
	id := r.sessionID(t, "login-design")

	r.claude(t, "turn", "login-design")

	var chat wire.SessionChatResponse
	if !testutil.Poll(r.BudgetLeft(), 100*time.Millisecond, func() bool {
		chat = r.chat(t, id)
		return chat.Next != nil
	}) {
		t.Fatalf("chat has no run-end Continue: %+v", chat)
	}
}

// Large: only the seeded fixture knows its session names and which one is a Codex session.
func TestClaudeLogin_TurnRefusesABadSessionTarget(t *testing.T) {
	t.Parallel()
	r := start(t, "claude-login")

	for target, want := range map[string]string{
		"no-such-chat": `no session "no-such-chat"`,
		"codex-chat":   "not a Claude session",
	} {
		err := fixturectl.ApplyClaude(r.Output, "turn", target)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("turn %s = %v, want %q", target, err, want)
		}
	}
}

func (r *running) sessionID(t *testing.T, name string) string {
	t.Helper()
	list, err := apiclient.New(r.Socket).Sessions.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(s wire.SessionInfo) bool { return s.Name == name })
	if i < 0 {
		t.Fatalf("no session %s in %+v", name, list)
	}
	return list[i].ID
}

func (r *running) chat(t *testing.T, id string) wire.SessionChatResponse {
	t.Helper()
	chat, err := apiclient.New(r.Socket).Sessions.Chat(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return chat
}

func agentMessages(chat wire.SessionChatResponse) []wire.SessionChatMessage {
	return slices.DeleteFunc(chat.Messages, func(m wire.SessionChatMessage) bool { return m.Role != transcript.ChatRoleAgent })
}

// waitTicketAgent waits for the login-turns agent to run and returns its launch
// record.
func (r *running) waitTicketAgent(t *testing.T, web *web) nativerunner.Meta {
	t.Helper()
	r.WaitSnapshot(t, web, "the Claude ticket agent working", func(s wire.Snapshot) bool {
		return slices.ContainsFunc(s.Sessions, func(i wire.SessionInfo) bool {
			return i.Name == "login-epic-iter-01" && i.Status.State == "working"
		})
	})
	path := filepath.Join(nativerunner.AgentsRoot(r.StateDir, "demo"), "login-epic-iter-01", nativerunner.MetaFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var meta nativerunner.Meta
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return meta
}

func (r *running) waitTicketDone(t *testing.T) {
	t.Helper()
	var status string
	if !testutil.Poll(r.BudgetLeft(), 100*time.Millisecond, func() bool {
		status = r.TicketStatus(t, loginTurnsTicket)
		return status == "done"
	}) {
		t.Fatalf("%s status = %q, want done", loginTurnsTicket, status)
	}
}

func (r *running) testRequests(t *testing.T) int {
	t.Helper()
	return countCalls(t, r.ClaudeLogin.CallsFile, "claude", "-p", "Reply ok")
}

// assertLoginErrorLine checks the agent's transcript ends on an API error.
func (r *running) assertLoginErrorLine(t *testing.T, meta nativerunner.Meta) {
	t.Helper()
	projects, err := harness.ClaudeProjectsDirIn(r.Env)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(projects, "*", meta.SessionID+".jsonl"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("transcripts of %s = %v, %v; want one", meta.SessionID, paths, err)
	}
	if _, ok, err := transcript.LastAPIError(paths[0]); !ok || err != nil {
		t.Fatalf("LastAPIError = %v, %v; want an error line", ok, err)
	}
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
