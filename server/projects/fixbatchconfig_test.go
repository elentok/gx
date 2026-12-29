package projects

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/settings"
)

func TestFixBatchConfig_SettingsThenProjectOverride(t *testing.T) {
	reg, _, _ := projectFileFixture(t)
	def := config.DefaultFixBatchConfig()

	reg.settings.Store(&settings.Settings{})
	if got := reg.FixBatchConfig("proj"); got != def {
		t.Fatalf("empty settings = %+v, want defaults %+v", got, def)
	}

	if def.MaxEpicTickets != 40 {
		t.Fatalf("default tickets per Ready epic = %d, want 40", def.MaxEpicTickets)
	}

	reg.settings.Store(&settings.Settings{FixBatch: config.FixBatchConfig{MaxFollowUps: 1, MaxWorkTokens: 2000}})
	want := config.FixBatchConfig{MaxFollowUps: 1, MaxWorkTokens: 2000, MaxEpicTickets: 40}
	if got := reg.FixBatchConfig("proj"); got != want {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}

	reg.settings.Store(&settings.Settings{FixBatch: config.FixBatchConfig{MaxFollowUps: 1, MaxWorkTokens: 2000, MaxEpicTickets: 30}})
	want.MaxEpicTickets = 30
	if got := reg.FixBatchConfig("proj"); got != want {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}

	pjson := filepath.Join(reg.cfg().TicketStore, "proj", config.ProjectFileName)
	if err := os.WriteFile(pjson, []byte(`{"fix-batch":{"max-follow-ups":3,"max-epic-tickets":2}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	want = config.FixBatchConfig{MaxFollowUps: 3, MaxWorkTokens: 2000, MaxEpicTickets: 2}
	if got := reg.FixBatchConfig("proj"); got != want {
		t.Fatalf("project override = %+v, want %+v", got, want)
	}
}
