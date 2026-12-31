package closedchats_test

import (
	"context"
	"maps"
	"testing"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

func TestClosedChats_Dir(t *testing.T) {
	t.Parallel()
	h := newHistory(t)

	// saved writes a removed chat whose conversations ran in dirs, oldest first.
	saved := func(name string, dirs ...string) string {
		ids := make([]string, len(dirs))
		for i := range dirs {
			ids[i] = h.id()
		}
		h.chat(t, name, "claude", ids...)
		for i, id := range ids {
			r, err := conversations.Read(h.h.ConversationsDir, id)
			if err == nil {
				r.Dir = dirs[i]
				err = conversations.Save(h.h.ConversationsDir, r)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		return ids[0]
	}
	saved("moved", "/src/old", "/src/new")
	saved("last has none", "/src/old", "")
	// A stopped session holding a conversation with no record.
	held := saved("unrecorded", "/src/old")
	servertest.WriteMeta(t, h.h, "s1", map[string]any{
		"id": "s1", "harness": "claude", "project": "proj", "name": "unrecorded",
		"chat_id": held, "conversation_id": h.id(),
		"status": wire.SessionStatus{State: wire.SessionExited}, "status_changed_at": h.closedAt.AddDate(0, 0, 1),
	})

	list, err := h.h.Client.Sessions.Closed(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range list {
		got[c.Title] = c.Dir
	}
	want := map[string]string{"moved": "/src/new", "last has none": "", "unrecorded": ""}
	if !maps.Equal(got, want) {
		t.Errorf("dirs = %q, want %q", got, want)
	}
}
