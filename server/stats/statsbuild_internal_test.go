package stats

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/statspage"
)

func TestBuildStats_TwoWeeksNamesTheComingDays(t *testing.T) {
	t.Parallel()
	// A Tuesday: ten data days, four coming ones.
	win := limits.NewStatsWindow(statspage.StatsRangeTwoWeeks, time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local))

	out := buildStats(statsInput{Window: win, IsDesign: func(string) bool { return false }})

	if out.Range != 14 {
		t.Errorf("range = %d, want 14", out.Range)
	}
	if len(out.Days) != 10 || out.Days[0] != "2026-11-22" || out.Days[9] != "2026-12-01" {
		t.Errorf("days = %v, want 2026-11-22 to 2026-12-01", out.Days)
	}
	want := []string{"2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05"}
	if !slices.Equal(out.ComingDays, want) {
		t.Errorf("coming_days = %v, want %v", out.ComingDays, want)
	}
	if n := len(out.Throughput.TicketsMerged); n != 10 {
		t.Errorf("tickets_merged has %d entries, want 10", n)
	}
}

func TestBuildStats_SeriesHaveOneEntryPerWindowDay(t *testing.T) {
	t.Parallel()
	win := limits.NewStatsWindow(30, time.Date(2026, 10, 7, 12, 0, 0, 0, time.Local))
	// An asked range that differs from the day count, so a series sized by the
	// range fails.
	win.Range = 14

	out := buildStats(statsInput{Window: win, IsDesign: func(string) bool { return false }})

	if out.Range != 14 {
		t.Errorf("range = %d, want the asked 14", out.Range)
	}
	if !slices.Equal(out.Days, win.Labels()) {
		t.Errorf("days = %v, want %v", out.Days, win.Labels())
	}
	tp, fr := out.Throughput, out.Friction
	lengths := map[string]int{
		"cost_sources":        len(out.Cost.Sources),
		"grilling_words":      len(out.Grilling.Words),
		"grilling_questions":  len(out.Grilling.Questions),
		"grilling_epic_avg":   len(out.Grilling.EpicAvg),
		"grilling_epic_max":   len(out.Grilling.EpicMax),
		"tickets_merged":      len(tp.TicketsMerged),
		"epics_merged":        len(tp.EpicsMerged),
		"designs_completed":   len(tp.DesignsCompleted),
		"lines_added":         len(tp.LinesAdded),
		"lines_removed":       len(tp.LinesRemoved),
		"follow_ups_created":  len(tp.FollowUpsCreated),
		"follow_ups_finished": len(tp.FollowUpsFinished),
		"waiting_for_design":  len(tp.WaitingForDesign),
		"forks_code_review":   len(tp.ForksCodeReview),
		"forks_verify":        len(tp.ForksVerify),
		"forks_other":         len(tp.ForksOther),
		"pauses_by_reason":    len(fr.PausesByReason),
		"run_events":          len(fr.RunEvents),
		"pause_endings":       len(fr.PauseEndings),
		"launch_days":         len(out.Launch.Days),
	}
	if len(out.Cost.Groups) == 0 {
		t.Error("no cost groups")
	}
	for _, g := range out.Cost.Groups {
		lengths[g.Group+" tokens"] = len(g.Tokens)
		lengths[g.Group+" spend"] = len(g.Spend)
		lengths[g.Group+" harness"] = len(g.Harness)
	}
	for name, got := range lengths {
		if got != len(win.Days) {
			t.Errorf("%s has %d entries, want %d", name, got, len(win.Days))
		}
	}
}
