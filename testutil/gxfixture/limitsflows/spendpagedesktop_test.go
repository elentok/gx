package limitsflows

import (
	"testing"

	"github.com/elentok/gx/server/wire"
)

// The desktop shape holds the edge readings (see limitseed.desktopEdges).
func TestSpendPageDesktop_EdgeReadings(t *testing.T) {
	r := startWith(t, "spend-page", nil, "--shape", "desktop")
	defer r.Stop(t)
	s := r.spend(t)

	five := window(t, s, wire.LimitIDClaude5h)
	if len(five.ResetEarly) != 1 {
		t.Errorf("claude 5h ResetEarly = %v, want one (percent dropped, reset time unchanged)", five.ResetEarly)
	}
	if len(five.Segments) != 2 {
		t.Errorf("claude 5h segments = %d, want 2 (the drop breaks the line)", len(five.Segments))
	}
	if five.Percent != 0 || five.ShowDollars {
		t.Errorf("claude 5h percent = %v, show dollars = %v, want a 0%% window with no dollars per point", five.Percent, five.ShowDollars)
	}

	weekly := window(t, s, wire.LimitIDClaudeWeekly)
	if len(weekly.Outages) != 1 {
		t.Errorf("claude weekly outages = %v, want one (26 hours without a reading)", weekly.Outages)
	}
	if !weekly.GapMark {
		t.Error("claude weekly has no gap mark, first reading is above the threshold")
	}

	codex := window(t, s, wire.LimitIDCodexWeekly)
	if len(codex.ResetEarly) != 0 {
		t.Errorf("codex weekly ResetEarly = %v, want none: the moved reset time starts a new window", codex.ResetEarly)
	}
	if len(codex.Segments) == 0 || codex.Segments[0].Points[0].Percent != 8 {
		t.Errorf("codex weekly segments = %+v, want the current window to start at 8%%", codex.Segments)
	}
}
