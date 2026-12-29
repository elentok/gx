package webflows

import (
	"testing"

	"github.com/elentok/gx/transcript"
)

// Large: a seeded chat could lose its day boundary or its interrupt and compaction rows once the server parses it;
// only a started server shows the rows the verify tickets read.
func TestChatTimes_ScenarioHoldsTheRowsTheVerifyTicketsRead(t *testing.T) {
	t.Parallel()
	r := start(t, "agents-chat-times")
	defer r.Stop(t)
	list := r.sessionChats(t)
	if len(list) != 2 {
		t.Fatalf("sessions = %d, want 2", len(list))
	}
	for _, sc := range list {
		si, chat := sc.SessionInfo, sc.Chat
		tools, interrupted, compacted := 0, 0, 0
		for _, m := range chat.Messages {
			switch m.Kind {
			case transcript.ChatKindTools:
				tools++
			case transcript.ChatKindInterrupted:
				interrupted++
			case transcript.ChatKindCompacted:
				compacted++
			}
		}
		if si.Design {
			if tools != 2 {
				t.Errorf("design chat tool runs = %d, want 2", tools)
			}
			continue
		}
		if len(chat.Messages) <= 60 {
			t.Errorf("agents chat entries = %d, want more than 60", len(chat.Messages))
		}
		if tools < 1 || interrupted != 1 || compacted != 1 {
			t.Errorf("agents chat: tools=%d interrupted=%d compacted=%d, want a tool group, one of each other", tools, interrupted, compacted)
		}
		first, cut := chat.Messages[len(chat.Messages)-60], chat.Messages[len(chat.Messages)-61]
		if cut.At.Local().YearDay() == first.At.Local().YearDay() && cut.At.Local().Year() == first.At.Local().Year() {
			t.Errorf("cut entry and first shown entry are on the same day: %v, %v", cut.At, first.At)
		}
	}
}
