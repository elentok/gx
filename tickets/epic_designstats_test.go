package tickets

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

func TestLoadEpicTicketMD_DesignStats(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	md := "---\nkind: map\ndesign_gx_version: v1.2.3\ndesign_step_stats:\n" +
		"  spec: {seconds: 0, cost: 0.5, tokens: 10}\n  claim_check: {cost: 0.25, tokens: 5}\n---\n"
	if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	e := LoadEpicTicketMD(dir)
	if e.DesignGxVersion != "v1.2.3" {
		t.Errorf("DesignGxVersion = %q, want v1.2.3", e.DesignGxVersion)
	}
	zero := 0
	want := &schema.DesignStepStats{
		Spec:       &schema.DesignStepStat{Seconds: &zero, Cost: 0.5, Tokens: 10},
		ClaimCheck: &schema.DesignStepStat{Cost: 0.25, Tokens: 5},
	}
	if !reflect.DeepEqual(e.DesignStepStats, want) {
		t.Errorf("DesignStepStats = %+v, want %+v", e.DesignStepStats, want)
	}
}
