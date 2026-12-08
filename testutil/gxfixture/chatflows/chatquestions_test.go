// Package chatflows tests the fixture scenarios of the chat screens.
package chatflows

import (
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func TestMain(m *testing.M) {
	os.Exit(fixturetest.Run(m, nil))
}

type running struct{ *fixturetest.Running }

func startShape(t *testing.T, shape string) running {
	t.Helper()
	return running{fixturetest.StartWith(t, "chat-questions", nil, "--shape", shape)}
}

// oneSession is the scenario's only session, which must be a plain chat.
func (r running) oneSession(t *testing.T) wire.SessionInfo {
	t.Helper()
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil || len(list) != 1 {
		t.Fatalf("sessions = %d, %v, want 1", len(list), err)
	}
	s := list[0]
	if s.Harness != "claude" || s.Flow != "" || s.Ticket != "" || s.Queue {
		t.Errorf("session = %+v, want a plain Claude chat", s)
	}
	return s
}

func (r running) waitChat(t *testing.T, id, what string, ok func(wire.SessionChatResponse) bool) (got wire.SessionChatResponse) {
	t.Helper()
	if !testutil.Poll(30*time.Second, 200*time.Millisecond, func() bool {
		got = wire.SessionChatResponse{}
		return json.Unmarshal([]byte(r.Gx(t, "agents", "chat", id, "--json")), &got) == nil && ok(got)
	}) {
		t.Fatalf("chat never showed %s: %+v", what, got)
	}
	return got
}

func wantStatus(t *testing.T, s wire.SessionInfo, state string, background bool, notices ...string) {
	t.Helper()
	if s.Status.State != state || s.Status.Background != background {
		t.Errorf("status = %+v, want %s with background %v", s.Status, state, background)
	}
	if !slices.Equal(s.Notices, notices) {
		t.Errorf("notices = %v, want %v", s.Notices, notices)
	}
}

// roundChat is the chat once it shows the round card and the running task.
func (r running) roundChat(t *testing.T, id string) wire.SessionChatResponse {
	t.Helper()
	chat := r.waitChat(t, id, "the round and the task", func(c wire.SessionChatResponse) bool {
		return len(c.Questions) > 0 && len(c.Tasks) > 0
	})
	if len(chat.Questions) != 1 || chat.Questions[0].Source != wire.CardSourceRound || len(chat.Questions[0].Questions) != 2 {
		t.Fatalf("cards = %+v, want one round card with two questions", chat.Questions)
	}
	q1, q2 := chat.Questions[0].Questions[0], chat.Questions[0].Questions[1]
	if q1.Kind != "options" || len(q1.Options) < 2 || q1.Recommended == "" {
		t.Errorf("question 1 = %+v, want options with a recommended one", q1)
	}
	if q2.Kind != "yes-no" {
		t.Errorf("question 2 = %+v, want yes-no", q2)
	}
	if len(chat.Tasks) != 1 || chat.Tasks[0].Finished {
		t.Errorf("tasks = %+v, want one running task", chat.Tasks)
	}
	return chat
}

func TestChatQuestions_RoundIsTheDefaultAndWaitsInTheBackground(t *testing.T) {
	t.Parallel()
	r := running{fixturetest.Start(t, "chat-questions")}
	s := r.oneSession(t)
	wantStatus(t, s, wire.SessionWorking, true)
	r.roundChat(t, s.ID)
	r.Stop(t)
}

func TestChatQuestions_NoticeShapeAddsOnlyTheResizeNotice(t *testing.T) {
	t.Parallel()
	r := startShape(t, "notice")
	s := r.oneSession(t)
	wantStatus(t, s, wire.SessionWorking, true, wire.SessionNoticeUntrustedRead)
	r.roundChat(t, s.ID)
	r.Stop(t)
}

func TestChatQuestions_BusyTurnEndsIntoBackgroundWorkWithTheSameCard(t *testing.T) {
	t.Parallel()
	r := startShape(t, "busy")
	s := r.oneSession(t)
	wantStatus(t, s, wire.SessionWorking, false)
	before := r.roundChat(t, s.ID)

	if err := agentfake.SendTUIControl(r.Home(), before.ConversationID, agentfake.Control{Action: agentfake.ActionShell}); err != nil {
		t.Fatal(err)
	}
	if !testutil.Poll(30*time.Second, 200*time.Millisecond, func() bool {
		s = r.oneSession(t)
		return s.Status.Background
	}) {
		t.Fatalf("status = %+v, want Working in the background", s.Status)
	}
	wantStatus(t, s, wire.SessionWorking, true)
	if after := r.roundChat(t, s.ID); !reflect.DeepEqual(after.Questions, before.Questions) {
		t.Errorf("card = %+v, want it unchanged from %+v", after.Questions, before.Questions)
	}
	r.Stop(t)
}

func TestChatQuestions_StartingHoldsTheFirstPrompt(t *testing.T) {
	t.Parallel()
	r := startShape(t, "starting")
	s := r.oneSession(t)
	wantStatus(t, s, wire.SessionIdle, false)
	if !s.FirstPromptPending {
		t.Errorf("first prompt is not pending: %+v", s)
	}
	chat := r.waitChat(t, s.ID, "the first message", func(c wire.SessionChatResponse) bool { return len(c.Messages) > 0 })
	if len(chat.Messages) != 1 || chat.Messages[0].Role != "person" || len(chat.Questions) != 0 || len(chat.Tasks) != 0 {
		t.Errorf("chat = %+v, want only the Person's message", chat)
	}
	r.Stop(t)
}

func TestChatQuestions_UnknownShapeListsTheKnownOnes(t *testing.T) {
	t.Parallel()
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "--shape", "nope", "chat-questions").CombinedOutput()
	if err == nil || !strings.Contains(string(out), `unknown shape "nope"; known: round, notice, busy, starting`) {
		t.Errorf("err = %v, output:\n%s", err, out)
	}
}
