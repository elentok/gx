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

	reg.settings.Store(&settings.Settings{FixBatch: config.FixBatchConfig{MaxFollowUps: 1, MaxWorkTokens: 2000}})
	want := config.FixBatchConfig{MaxFollowUps: 1, MaxWorkTokens: 2000}
	if got := reg.FixBatchConfig("proj"); got != want {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}

	pjson := filepath.Join(reg.cfg().TicketStore, "proj", config.ProjectFileName)
	if err := os.WriteFile(pjson, []byte(`{"fix-batch":{"max-follow-ups":3}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	want = config.FixBatchConfig{MaxFollowUps: 3, MaxWorkTokens: 2000}
	if got := reg.FixBatchConfig("proj"); got != want {
		t.Fatalf("project override = %+v, want %+v", got, want)
	}
}
