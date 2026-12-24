package chatflows

import (
	"fmt"
	"slices"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/transcript"
)

func TestLongChat_OnePromptThenFortyNumberedReplies(t *testing.T) {
	t.Parallel()
	r := running{fixturetest.Start(t, "long-chat")}
	s := r.oneSession(t)
	if s.Project != "demo" {
		t.Errorf("project = %q, want demo", s.Project)
	}
	wantStatus(t, s, wire.SessionIdle, false)

	want := []string{transcript.ChatRolePerson + ": hello"}
	for i := 1; i <= 40; i++ {
		want = append(want, fmt.Sprintf("%s: Reply %02d", transcript.ChatRoleAgent, i))
	}
	// No wait: the chat is complete once the fixture is ready.
	chat := r.waitChat(t, s.ID, "a response", func(wire.SessionChatResponse) bool { return true })
	var got []string
	for _, m := range chat.Messages {
		got = append(got, m.Role+": "+m.Text)
	}
	if !slices.Equal(got, want) {
		t.Errorf("messages = %q, want %q", got, want)
	}
	r.Stop(t)
}
