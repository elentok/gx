package designflows

import (
	"encoding/json"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/transcript"
)

func (r *running) sessionsOf(t *testing.T) []wire.SessionInfo {
	t.Helper()
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

// leanSessionCount is the sessions of agents-commands: seven and two design sessions.
const leanSessionCount = 9

// commandSessionCount is the sessions of agents-blocked but the Queue agent,
// whose place in the list depends on when the worker starts: the eight of
// agents, three, eight Blocked, three in other states, the question sessions,
// and two design sessions.
const commandSessionCount = 24 + spec.QuestionSessionCount

// seededSessions is the list without the Queue agent, in creation order.
func (r *running) seededSessions(t *testing.T) []wire.SessionInfo {
	t.Helper()
	return slices.DeleteFunc(r.sessionsOf(t), func(s wire.SessionInfo) bool { return s.Queue })
}

func (r *running) commandNames(t *testing.T, args ...string) (names []string, degraded bool) {
	t.Helper()
	var res wire.SessionCommandsResponse
	out := r.Gx(t, append([]string{"agents", "commands", "--json"}, args...)...)
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("commands output %s: %v", out, err)
	}
	for _, e := range res.Entries {
		names = append(names, e.Name)
	}
	return names, res.Degraded
}

// The agents-blocked scenario seeds two dozen sessions one by one, so the
// read-only TestBlockedScenario_* tests share one fixture, which TestMain
// starts and stops.
var blocked *running

func sharedBlocked(t *testing.T) *running {
	t.Helper()
	if blocked == nil {
		t.Fatal("the agents-blocked fixture did not start: its prestarts entry does not list this test")
	}
	blocked.AttachStderr(t)
	return blocked
}

func TestBlockedScenario_BlockedSessionsSettleBlocked(t *testing.T) {
	t.Parallel()
	r := sharedBlocked(t)
	list := r.seededSessions(t)
	if len(list) != commandSessionCount {
		t.Fatalf("%d sessions, want %d", len(list), commandSessionCount)
	}
	for i, want := range []string{"claude", "claude", "claude", "claude", "claude", "codex", "codex", "codex"} {
		si := list[11+i]
		harness := si.Harness
		if harness == "" {
			harness = "claude"
		}
		if harness != want || si.Status.State != wire.SessionBlocked || si.Failure == nil || si.Failure.Kind != wire.FailureKindBlocked {
			t.Errorf("session %d = %s/%s failure=%+v, want a Blocked %s session", 11+i, harness, si.Status.State, si.Failure, want)
		}
	}
}

func TestBlockedScenario_RemainingStatesExist(t *testing.T) {
	t.Parallel()
	r := sharedBlocked(t)
	list := r.seededSessions(t)
	if len(list) != commandSessionCount {
		t.Fatalf("%d sessions, want %d", len(list), commandSessionCount)
	}
	for i, want := range []struct{ state, label string }{
		{wire.SessionBlocked, "Agent hit an error"},
		{wire.SessionRateLimited, "Rate limited"},
		{wire.SessionWorking, ""},
	} {
		si := list[19+i]
		if si.Status.State != want.state || (want.label != "" && (si.Failure == nil || si.Failure.Label != want.label)) {
			t.Errorf("session %d = %s failure=%+v, want %s %q", 19+i, si.Status.State, si.Failure, want.state, want.label)
		}
	}
	if list[1].Status.State != wire.SessionWorking {
		t.Errorf("the first Working session = %s", list[7].Status.State)
	}
	var queue []wire.SessionInfo
	if !testutil.Poll(30*time.Second, 200*time.Millisecond, func() bool {
		queue = slices.DeleteFunc(r.sessionsOf(t), func(s wire.SessionInfo) bool { return !s.Queue })
		return len(queue) == 2
	}) {
		t.Fatalf("queue agents = %+v, want two", queue)
	}
	claudeDesign, codexDesign := list[22+spec.QuestionSessionCount], list[23+spec.QuestionSessionCount]
	if !claudeDesign.Design || claudeDesign.Harness == "codex" || !claudeDesign.AutoAdvance {
		t.Errorf("Claude design = harness %q design %v auto-advance %v", claudeDesign.Harness, claudeDesign.Design, claudeDesign.AutoAdvance)
	}
	if !codexDesign.Design || codexDesign.Harness != "codex" {
		t.Errorf("Codex design = harness %q design %v", codexDesign.Harness, codexDesign.Design)
	}
}

func TestBlockedScenario_ChatsHoldThePillsAndOutput(t *testing.T) {
	t.Parallel()
	r := sharedBlocked(t)
	list := r.seededSessions(t)
	var chat wire.SessionChatResponse
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "chat", list[8].ID, "--json")), &chat); err != nil {
		t.Fatal(err)
	}
	pills := map[string]bool{}
	outputs := 0
	for _, m := range chat.Messages {
		switch m.Kind {
		case transcript.ChatKindCommand:
			pills[m.Text] = true
		case transcript.ChatKindOutput:
			outputs++
			if lines := strings.Count(m.Text, "\n") + 1; lines != 14 {
				t.Errorf("output has %d lines, want 14", lines)
			}
		}
	}
	if outputs != 1 || !pills["/cost"] || !pills["/model"] {
		t.Errorf("chat has outputs=%d pills=%v, want one output and the /cost and /model pills", outputs, pills)
	}
	var codexChat wire.SessionChatResponse
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "chat", list[9].ID, "--json")), &codexChat); err != nil {
		t.Fatal(err)
	}
	if len(codexChat.Messages) != 1 || codexChat.Messages[0].Kind != transcript.ChatKindCommand || codexChat.Messages[0].Text != "/status" {
		t.Errorf("codex chat = %+v, want one /status pill", codexChat.Messages)
	}
}

// Large: the slow command list flag could be ignored or accepted when bad by the real fixture binary, which only running it shows.
func TestCommandsScenario_SlowStartsAndFlagIsChecked(t *testing.T) {
	t.Parallel()
	r := startWith(t, "agents-commands-slow", nil, "--command-list-age", "1s")
	if len(r.seededSessions(t)) != leanSessionCount {
		t.Error("slow scenario lacks the sessions")
	}
	r.Stop(t)
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "--command-list-age", "soon", "agents-commands").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "--command-list-age") {
		t.Errorf("bad age: err=%v out=%s", err, out)
	}
}
