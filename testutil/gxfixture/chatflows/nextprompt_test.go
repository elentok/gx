package chatflows

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// nextPromptIDs waits for the scenario's three sessions and returns the ids of
// the Working chat, the Working Design and the idle chat with images.
func (r running) nextPromptIDs(t *testing.T) (chat, design, images string) {
	t.Helper()
	if !testutil.Poll(30*time.Second, 200*time.Millisecond, func() bool {
		chat, design, images = "", "", ""
		for _, s := range r.Sessions(t) {
			switch {
			case s.Design && s.Status.State == wire.SessionWorking:
				design = s.ID
			case !s.Design && s.Status.State == wire.SessionWorking:
				chat = s.ID
			case !s.Design && s.Status.State == wire.SessionIdle && !s.FirstPromptPending:
				images = s.ID
			}
		}
		return chat != "" && design != "" && images != ""
	}) {
		t.Fatalf("sessions = %+v, want a Working chat, a Working Design and an idle chat", r.Sessions(t))
	}
	return chat, design, images
}

func (r running) state(t *testing.T, id string) string {
	t.Helper()
	for _, s := range r.Sessions(t) {
		if s.ID == id {
			return s.Status.State
		}
	}
	t.Fatalf("session %s is gone", id)
	return ""
}

func (r running) cue(t *testing.T, id string, c agentfake.Control) {
	t.Helper()
	conv := r.waitChat(t, id, "a conversation", func(c wire.SessionChatResponse) bool { return c.ConversationID != "" }).ConversationID
	if err := agentfake.SendTUIControl(r.Home(), conv, c); err != nil {
		t.Fatal(err)
	}
}

func (r running) waitState(t *testing.T, id, want string) {
	t.Helper()
	if !testutil.Poll(30*time.Second, 200*time.Millisecond, func() bool { return r.state(t, id) == want }) {
		t.Fatalf("session %s is %s, want %s", id, r.state(t, id), want)
	}
}

func TestNextPrompt_TurnsStayWorkingUntilCued(t *testing.T) {
	t.Parallel()
	r := running{fixturetest.Start(t, "next-prompt")}
	chat, design, _ := r.nextPromptIDs(t)

	time.Sleep(2 * time.Second)
	for _, id := range []string{chat, design} {
		if got := r.state(t, id); got != wire.SessionWorking {
			t.Fatalf("session %s is %s after a wait with no cue, want Working", id, got)
		}
	}

	finish := agentfake.Control{Action: agentfake.ActionFinish}
	r.cue(t, chat, finish)
	r.waitState(t, chat, wire.SessionIdle)
	r.cue(t, design, finish)
	r.waitState(t, design, wire.SessionIdle)
	r.Stop(t)
}

func TestNextPrompt_ChatCrashesToExited(t *testing.T) {
	t.Parallel()
	r := running{fixturetest.Start(t, "next-prompt")}
	chat, _, _ := r.nextPromptIDs(t)

	r.cue(t, chat, agentfake.Control{Action: agentfake.ActionExit, Code: 1})
	r.waitState(t, chat, wire.SessionExited)
	r.Stop(t)
}
