package infoflows_test

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/chat/livereads"
	sessprompt "github.com/elentok/gx/server/sessions/prompt"
)

func TestDesignSessions_ReturnsOnlyTheMapsDesignSessionsOldestFirst(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	// Dir names sort against creation order.
	for _, m := range []struct{ id, flow, ticket, day string }{
		{"aaa", "design", "p:map-a/02", "03"},
		{"bbb", "design", "p:map-a", "02"},
		{"ccc", "design", "p:map-b/01", "01"},
		{"ddd", "", "", "01"},
		{"eee", "triage", "p:map-a/01", "01"},
	} {
		dir := filepath.Join(root, m.id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		meta := fmt.Sprintf(`{"id":%q,"flow":%q,"ticket":%q,"created_at":"2026-01-%sT00:00:00Z"}`, m.id, m.flow, m.ticket, m.day)
		if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(meta), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	log := slog.New(slog.DiscardHandler)
	c := chat.New(chat.Deps{Log: log})
	mg := sessions.NewManager(sessions.ManagerDeps{
		Cfg: sessions.SessionsConfig{SessionsDir: root}, Log: log,
		Chat: c, Reads: livereads.New(livereads.Deps{Chat: c}),
		Prompter: sessprompt.New(sessprompt.Deps{Log: log}),
	})

	got, err := mg.DesignSessions("p:map-a")

	var ids []string
	for _, info := range got {
		ids = append(ids, info.ID)
	}
	if want := []string{"bbb", "aaa"}; err != nil || !slices.Equal(ids, want) {
		t.Errorf("design sessions = %v, err = %v, want %v", ids, err, want)
	}
}
