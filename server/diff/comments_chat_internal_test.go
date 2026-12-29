package diff

import (
	"testing"

	"github.com/elentok/gx/server/diffcomments"
)

func TestParseCommentTarget_RefsLabelHasThreeDots(t *testing.T) {
	t.Parallel()
	got, ok := parseCommentTarget("proj", "refs", "main", "feature")
	if !ok || got.id != "main...feature" {
		t.Errorf("refs id = %q, want %q", got.id, "main...feature")
	}
	if want := diffcomments.RefsKey("proj", "main", "feature"); got.key != want {
		t.Errorf("refs key = %q, want %q", got.key, want)
	}
}

func TestParseCommentTarget_QueueChatUsesItsTicketKey(t *testing.T) {
	t.Parallel()
	d := New(Deps{Session: func(id string) (SessionRef, bool) {
		switch id {
		case "queue":
			return SessionRef{RunTicket: "proj:epic/01"}, true
		case "plain":
			return SessionRef{}, true
		}
		return SessionRef{}, false
	}})
	got, ok := d.parseCommentTarget("proj", "chat:queue", "", "")
	if want := diffcomments.TicketKey("proj", "proj:epic/01"); !ok || got.key != want {
		t.Errorf("queue chat key = %q, want %q", got.key, want)
	}
	got, ok = d.parseCommentTarget("proj", "chat:plain", "", "")
	if want := diffcomments.ChatKey("proj", "plain"); !ok || got.key != want {
		t.Errorf("plain chat key = %q, want %q", got.key, want)
	}
}
