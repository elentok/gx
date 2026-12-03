package sessions_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/chat/livereads"
	sessprompt "github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/tickets"
)

func TestListSessions_StoredTriageSessionIsListed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "abcdef")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := `{"id":"abcdef","flow":"triage","flow_key":"proj"}`
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	c := chat.New(chat.Deps{Log: log})
	mg := sessions.NewManager(sessions.ManagerDeps{
		Cfg: sessions.SessionsConfig{SessionsDir: root}, Log: log,
		Chat: c, Reads: livereads.New(livereads.Deps{Chat: c}),
		Prompter: sessprompt.New(sessprompt.Deps{Log: log}),
	})

	got, err := mg.ListSessions()

	if err != nil || len(got) != 1 || got[0].ID != "abcdef" || got[0].Flow != string(tickets.FlowTriage) || got[0].FlowKey != "proj" {
		t.Errorf("sessions = %+v, err = %v, want the triage session of proj", got, err)
	}
}
