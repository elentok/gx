package limitsflows

import (
	"fmt"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
)

func stepArg(id string, start int64) string { return fmt.Sprintf("%s@%d", id, start) }

// stepBack walks Previous from the current window until it is disabled and
// returns the windows, newest first (the current one first).
func stepBack(t *testing.T, r *running, id string) []statsspend.Window {
	t.Helper()
	w := window(t, r.spend(t), id)
	out := []statsspend.Window{w}
	for w.PreviousStart != 0 && len(out) < 200 {
		w = window(t, r.spend(t, "--step", stepArg(id, w.PreviousStart)), id)
		out = append(out, w)
	}
	return out
}

// Large: stepping back past a cut 5h window could skip or overlap a window, or not return;
// only the windows built from seeded readings on a running server show the chain.
func TestSpendPageHistory_Claude5hStepsBackThroughTheCutWindow(t *testing.T) {
	r := startWith(t, "spend-page", nil, "--shape", "history")
	defer r.Stop(t)
	r.waitMigrated(t)
	id := wire.LimitIDClaude5h
	ws := stepBack(t, r, id)
	if len(ws) < 4 {
		t.Fatalf("got %d windows stepping back, want the current one, B, A and older ones", len(ws))
	}
	if ws[0].NextStart != 0 || ws[0].PreviousStart == 0 {
		t.Errorf("current window next_start=%d previous_start=%d, want 0 and non-zero", ws[0].NextStart, ws[0].PreviousStart)
	}

	var cut *statsspend.Window
	for i := range ws {
		if i > 0 && len(ws[i].ResetEarly) > 0 {
			cut = &ws[i]
			break
		}
	}
	if cut == nil {
		t.Fatalf("no past window with a Reset early in %d windows", len(ws))
	}
	// A is cut at B's start: the window after the cut one starts where it ends.
	var next *statsspend.Window
	for i := range ws {
		if ws[i].PreviousStart == cut.Start.Unix() {
			next = &ws[i]
		}
	}
	if next == nil || !cut.End.Equal(next.Start) {
		t.Errorf("cut window ends %v, want it to end at the start of the window after it", cut.End)
	}

	// Next from the cut window comes back to the one it was reached from.
	back := window(t, r.spend(t, "--step", stepArg(id, cut.Start.Unix())), id)
	if !back.Start.Equal(cut.Start) || back.NextStart == 0 {
		t.Errorf("step to %v gave start %v next_start=%d", cut.Start, back.Start, back.NextStart)
	}
	if w := window(t, r.spend(t, "--step", stepArg(id, cut.NextStart)), id); w.Start.Unix() != cut.NextStart {
		t.Errorf("next_start %d reached start %v", cut.NextStart, w.Start)
	}

	// The oldest windows are back-to-back with no reading.
	last := ws[len(ws)-1]
	if !last.NoReading || last.PreviousStart != 0 {
		t.Errorf("oldest window no_reading=%v previous_start=%d, want true and 0", last.NoReading, last.PreviousStart)
	}
	for _, w := range ws {
		if w.NoReading && w.ShowDollars {
			t.Errorf("window %v with no reading shows dollars per point", w.Start)
		}
	}

	// Claude weekly steps back too. The older real window (reset 2 days ago) is
	// the first step back; it holds the gaps shape's days. The oldest window is
	// the first spend day.
	wk := stepBack(t, r, wire.LimitIDClaudeWeekly)
	if len(wk) < 2 {
		t.Fatalf("got %d claude weekly windows, want the current one and older ones", len(wk))
	}
	if first := wk[1]; first.Total <= 0 || first.NextStart == 0 {
		t.Errorf("older weekly window total=%v next_start=%d, want the spend of its days and a Next", first.Total, first.NextStart)
	}
	if oldest := wk[len(wk)-1]; oldest.PreviousStart != 0 || !oldest.NoReading {
		t.Errorf("oldest weekly window previous_start=%d no_reading=%v, want 0 and true", oldest.PreviousStart, oldest.NoReading)
	}
}

// Large: the Codex weekly limit could gain the extra cut window other limits get; only two seeded servers compared show it.
func TestSpendPageHistory_CodexWeeklyGetsNoExtraWindow(t *testing.T) {
	r := startWith(t, "spend-page", nil, "--shape", "history")
	defer r.Stop(t)
	r.waitMigrated(t)
	id := wire.LimitIDCodexWeekly
	ws := stepBack(t, r, id)
	for _, w := range ws[1:] {
		if !w.NoReading {
			t.Errorf("codex weekly window %v has a reading: the unstarted and no-reset readings made a window", w.Start)
		}
	}
	base := startWith(t, "spend-page", nil, "--shape", "gaps")
	defer base.Stop(t)
	base.waitMigrated(t)
	if want := len(stepBack(t, base, id)); len(ws) != want {
		t.Errorf("history has %d codex weekly windows, gaps has %d: want the same", len(ws), want)
	}
}
