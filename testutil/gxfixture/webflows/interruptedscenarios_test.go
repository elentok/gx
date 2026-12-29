package webflows

import (
	"encoding/json"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript"
)

// sessionChat is one listed session and its chat read.
type sessionChat struct {
	wire.SessionInfo
	Chat wire.SessionChatResponse
}

// sessionChats reads every listed session's chat.
func (r *running) sessionChats(t *testing.T) []sessionChat {
	t.Helper()
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	out := make([]sessionChat, len(list))
	for i, si := range list {
		out[i].SessionInfo = si
		if err := json.Unmarshal([]byte(r.Gx(t, "agents", "chat", si.ID, "--json")), &out[i].Chat); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// Large: a claude or codex, chat or design session could show no interrupt separator or two;
// only real transcripts read by the server show it, and no flow covers all four.
func TestAgentsInterrupted_EachChatHoldsOneSeparator(t *testing.T) {
	t.Parallel()
	r := start(t, "agents-interrupted")
	defer r.Stop(t)
	list := r.sessionChats(t)
	if len(list) != 4 {
		t.Fatalf("sessions = %d, want 4", len(list))
	}
	designs := 0
	harnesses := map[string]int{}
	kinds := map[string]int{}
	for _, sc := range list {
		si, chat := sc.SessionInfo, sc.Chat
		if si.Design {
			designs++
		}
		harnesses[si.Harness]++
		kind := si.Harness + " chat"
		if si.Design {
			kind = si.Harness + " design"
		}
		kinds[kind]++
		interrupted := 0
		for _, m := range chat.Messages {
			if m.Kind == transcript.ChatKindInterrupted {
				interrupted++
			}
			if m.Role == "person" && m.Text == "[Request interrupted by user]" {
				t.Errorf("session %s: the marker shows as a person message", si.ID)
			}
		}
		if interrupted != 1 {
			t.Errorf("session %s (%s): interrupted messages = %d, want 1", si.ID, si.Harness, interrupted)
		}
	}
	for _, want := range []string{"claude chat", "codex chat", "claude design", "codex design"} {
		if kinds[want] != 1 {
			t.Errorf("session kinds = %v, want one %q", kinds, want)
		}
	}
	if designs != 2 {
		t.Errorf("linked design sessions = %d, want 2", designs)
	}
	if harnesses["codex"] != 2 {
		t.Errorf("sessions by harness = %v, want two codex", harnesses)
	}
}
