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
		"  spec: {seconds: 0, cost: 0.5, tokens: 10}\n  claim_check: {cost: 0.25, tokens: 5}\n" +
		"design_writer_stats:\n  - {writer: 1, tickets: 2, seconds: 0, cost: 0.5, peak_context: 10, tool_calls: 0}\n  - {writer: 2}\n" +
		"design_faults: {failed_writers: 0, wrong_claims: 3}\n---\n"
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
	cost := 0.5
	writers := schema.DesignWriterStats{
		{Writer: 1, Tickets: new(2), Seconds: &zero, Cost: &cost, PeakContext: new(10), ToolCalls: &zero},
		{Writer: 2},
	}
	if !reflect.DeepEqual(e.DesignWriterStats, writers) {
		t.Errorf("DesignWriterStats = %+v, want %+v", e.DesignWriterStats, writers)
	}
	faults := &schema.DesignFaults{FailedWriters: &zero, WrongClaims: new(3)}
	if !reflect.DeepEqual(e.DesignFaults, faults) {
		t.Errorf("DesignFaults = %+v, want %+v", e.DesignFaults, faults)
	}
}
