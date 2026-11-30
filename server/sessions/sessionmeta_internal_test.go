package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/commandlist"
	"github.com/elentok/gx/server/health"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

func TestUpdateSessionMeta_UnreadableMetaIsAnError(t *testing.T) {
	t.Parallel()
	mg := &Manager{Watches: NewSessionWatches()}
	err := mg.UpdateSessionMeta(t.TempDir(), "abcdef", func(*Meta) bool {
		t.Error("change ran on an unreadable meta")
		return false
	})
	if err == nil {
		t.Error("update of an unreadable meta = nil, want an error")
	}
}

func TestSessionMetas_FollowsTheFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	metas := NewSessionMetas()
	write := func(meta Meta) {
		t.Helper()
		if err := WriteMeta(dir, meta); err != nil {
			t.Fatal(err)
		}
	}
	read := func(want health.SessionMeta) {
		t.Helper()
		got, err := metas.Meta(dir)
		if err != nil || got != want {
			t.Errorf("Meta = %+v, %v, want %+v", got, err, want)
		}
	}

	write(Meta{Run: 1, Name: "one"})
	read(health.SessionMeta{Run: 1, Name: "one"})
	// Same size, written right after the read.
	write(Meta{Run: 2, Name: "two"})
	read(health.SessionMeta{Run: 2, Name: "two"})
	write(Meta{Run: 2, Name: "two", Status: wire.SessionStatus{State: wire.SessionExited}})
	read(health.SessionMeta{Run: 2, Name: "two", Exited: true})

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if got, err := metas.Meta(dir); err == nil {
		t.Errorf("Meta of a removed dir = %+v, want an error", got)
	}
}

func TestSessionMetas_DoesNotReReadAnUnchangedOldFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	metas := NewSessionMetas()
	old := time.Now().Add(-time.Hour)
	// The rewrite keeps size and mtime, so only a re-read could see it.
	for _, name := range []string{"one", "two"} {
		if err := WriteMeta(dir, Meta{Name: name}); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(dir, sessionMetaFile), old, old); err != nil {
			t.Fatal(err)
		}
		if got, err := metas.Meta(dir); err != nil || got.Name != "one" {
			t.Errorf("after writing %q: Meta = %+v, %v, want name %q", name, got, err, "one")
		}
	}
}

func TestMeta_FlowReadsAndInfo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		json       string
		flow       tickets.Flow
		design     bool
		stepped    bool
		wantKey    string
		wantReSave string
	}{
		{"old design meta", `{"id":"a","design":true,"ticket":"p:e/01"}`, tickets.FlowDesign, true, true, "p:e/01", "design"},
		{"triage", `{"id":"a","flow":"triage","flow_key":"proj"}`, tickets.FlowTriage, false, true, "proj", "triage"},
		{"plain", `{"id":"a"}`, "", false, false, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var m Meta
			if err := json.Unmarshal([]byte(tc.json), &m); err != nil {
				t.Fatal(err)
			}
			if m.Flow != tc.flow || m.IsDesign() != tc.design || m.IsStepped() != tc.stepped {
				t.Errorf("flow=%q design=%v stepped=%v, want %q %v %v", m.Flow, m.IsDesign(), m.IsStepped(), tc.flow, tc.design, tc.stepped)
			}
			info := m.Info()
			if info.Flow != string(tc.flow) || info.FlowKey != tc.wantKey || info.Design != tc.design {
				t.Errorf("info flow=%q key=%q design=%v, want %q %q %v", info.Flow, info.FlowKey, info.Design, tc.flow, tc.wantKey, tc.design)
			}
			b, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			var raw map[string]any
			if err := json.Unmarshal(b, &raw); err != nil {
				t.Fatal(err)
			}
			if _, has := raw["design"]; has {
				t.Error("saved meta still carries the legacy design bool")
			}
			if got, _ := raw["flow"].(string); got != tc.wantReSave {
				t.Errorf("saved flow = %q, want %q", got, tc.wantReSave)
			}
		})
	}
}

func TestDefaultModel(t *testing.T) {
	t.Parallel()
	claude := []commandlist.Model{{Value: "opus", ID: "claude-opus-4-5"}, {Value: "default", ID: "claude-sonnet-4-5"}}
	if id, eff := defaultModel(claude, false); id != "claude-sonnet-4-5" || eff != "" {
		t.Fatalf("claude = %q, %q", id, eff)
	}
	codex := []commandlist.Model{{Value: "a", ID: "gpt-a"}, {Value: "b", ID: "gpt-b", IsDefault: true, DefaultEffort: "medium"}}
	if id, eff := defaultModel(codex, true); id != "gpt-b" || eff != "medium" {
		t.Fatalf("codex = %q, %q", id, eff)
	}
	if id, eff := defaultModel(nil, false); id != "" || eff != "" {
		t.Fatalf("none = %q, %q", id, eff)
	}
}

func TestInfo_OffersHistoryForDesignAndPlainChatOnly(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		meta Meta
		want bool
	}{
		"plain chat": {Meta{}, true},
		"design":     {Meta{Flow: tickets.FlowDesign, Ticket: "proj:map"}, true},
		"triage":     {Meta{Flow: "triage", FlowKey: "proj"}, false},
		"ticket":     {Meta{Ticket: "proj:epic/01"}, false},
		"fix-of":     {Meta{FixOf: "proj"}, false},
	} {
		if got := tc.meta.Info().OffersHistory; got != tc.want {
			t.Errorf("%s: offers_history = %v, want %v", name, got, tc.want)
		}
	}
}
