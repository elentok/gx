package limitsflows

import (
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/tickets/schema"
)

func byStepRunning(t *testing.T) *running {
	t.Helper()
	r := startWith(t, "spend-page", nil, "--shape", "by-step")
	r.waitMigrated(t)
	return r
}

func entryKeys(s statsspend.Spend) map[string]string {
	m := map[string]string{}
	for _, e := range s.Entries {
		m[e.Key] = e.Label
	}
	return m
}

func TestSpendPageByStep_SplitCoversEveryKind(t *testing.T) {
	r := byStepRunning(t)
	defer r.Stop(t)
	got := entryKeys(r.spend(t, "--split", "step"))

	keys := append(append([]string{schema.KeyRetro}, schema.DesignStepKeys...), schema.SliceStepKeys...)
	for _, k := range keys {
		if got[k] != schema.StepLabel(k) {
			t.Errorf("entry %q = %q, want %q (entries %v)", k, got[k], schema.StepLabel(k), got)
		}
	}
	if got["group:Merge"] != "Merge, no step" || got["group:Code review"] != "Code review, no step" {
		t.Errorf("no-step Merge and Code review entries missing: %v", got)
	}
	if got[schema.KeyMerge] == got["group:Merge"] {
		t.Errorf("Merge and Merge, no step share a label: %v", got)
	}
	for _, k := range []string{"group:Chat", "group:Judge", "group:One-off", "group:Queue PR text", "outside", "old-queue", "old-design", "old:Chat"} {
		if got[k] == "" {
			t.Errorf("no %q entry: %v", k, got)
		}
	}
}

func TestSpendPageByStep_StepTotalsEqualGroupTotals(t *testing.T) {
	r := byStepRunning(t)
	defer r.Stop(t)
	byStep, byGroup := r.spend(t, "--split", "step"), r.spend(t, "--split", "group")
	for _, id := range []string{wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, wire.LimitIDCodexWeekly} {
		a, b := window(t, byStep, id).Total, window(t, byGroup, id).Total
		if a == 0 || !closeTo(a, b) {
			t.Errorf("%s: step total %v, group total %v; want equal and not 0", id, a, b)
		}
	}
}
