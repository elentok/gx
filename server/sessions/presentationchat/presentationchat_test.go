package presentationchat_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/presentationlist"
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	os.Exit(m.Run())
}

func TestChanged_RecordsOnlyOnAPlainChat(t *testing.T) {
	t.Parallel()
	h, ctx, _, chat, _ := servertest.StartFakeSession(t, servertest.WithEnv("XDG_DATA_HOME="+t.TempDir()))
	others := map[string]string{
		"design":                  `,"flow":"design"`,
		"fix":                     `,"fix_of":"proj:epic/01"`,
		"ticket":                  `,"ticket":"proj:epic/01"`,
		queue.AgentIDPrefix + "x": "",
	}
	for id, fields := range others {
		dir := filepath.Join(h.SessionsDir, id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		meta := fmt.Sprintf(`{"id":%q%s}`, id, fields)
		if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(meta), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	changed := func(id string) {
		t.Helper()
		req := presentationlist.ChangedRequest{Address: "web:deck", SessionID: id}
		if err := h.Client.Presentations.Changed(ctx, req); err != nil {
			t.Fatalf("Changed(%q) = %v", id, err)
		}
	}
	// recorded is the time the chat's record holds for web:deck.
	recorded := func() time.Time {
		t.Helper()
		m, _ := servertest.ReadMeta(t, h, chat)["presentations"].(map[string]any)
		s, _ := m["web:deck"].(string)
		at, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatalf("presentations = %v: %v", m, err)
		}
		return at
	}

	// The route answers 500 until the server's docs commit loop is up.
	if !servertest.Poll(5*time.Second, func() bool {
		return h.Client.Presentations.Changed(ctx, presentationlist.ChangedRequest{}) == nil
	}) {
		t.Fatal("waited for the docs commit loop")
	}

	changed(chat)
	first := recorded()
	changed(chat)
	if second := recorded(); !second.After(first) {
		t.Errorf("second write at %v, want after %v", second, first)
	}

	for id := range others {
		changed(id)
		if got := servertest.ReadMeta(t, h, id)["presentations"]; got != nil {
			t.Errorf("%s: presentations = %v, want none", id, got)
		}
	}
	changed("unknown")
	changed("../refused")
	changed("")
	if _, err := os.Stat(filepath.Join(h.SessionsDir, "unknown")); !os.IsNotExist(err) {
		t.Errorf("unknown id left a record: %v", err)
	}
}
