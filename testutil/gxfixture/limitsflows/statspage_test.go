package limitsflows

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

func (r *running) stats(t *testing.T, args ...string) wire.Stats {
	t.Helper()
	var s wire.Stats
	out := r.Gx(t, append([]string{"server", "stats", "--json"}, args...)...)
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("stats %v: %v\n%s", args, err, out)
	}
	return s
}

func sum(v []int) (n int) {
	for _, x := range v {
		n += x
	}
	return n
}

func TestStatsPageFixture_EveryCardHasData(t *testing.T) {
	r := start(t, "stats-page")
	defer r.Stop(t)
	s := r.stats(t, "--range", "30")
	// The last 8 entries are 7 days ago to today; quiet is 4 days ago.
	first := len(s.Days) - 8
	quiet := len(s.Days) - 1 - 4

	tp := s.Throughput
	for name, c := range map[string]struct {
		series []int
		quiet  bool
	}{
		"tickets_merged":      {tp.TicketsMerged, true},
		"epics_merged":        {tp.EpicsMerged, true},
		"designs_completed":   {tp.DesignsCompleted, true},
		"lines_added":         {tp.LinesAdded, false},
		"lines_removed":       {tp.LinesRemoved, false},
		"follow_ups_created":  {tp.FollowUpsCreated, true},
		"follow_ups_finished": {tp.FollowUpsFinished, true},
		"waiting_for_design":  {tp.WaitingForDesign, false},
		"forks_code_review":   {tp.ForksCodeReview, true},
		"forks_verify":        {tp.ForksVerify, true},
		"forks_other":         {tp.ForksOther, true},
	} {
		if sum(c.series[first:]) == 0 {
			t.Errorf("%s is all zero in the last 8 days", name)
		}
		if c.quiet && c.series[quiet] != 0 {
			t.Errorf("%s = %d 4 days ago, want 0", name, c.series[quiet])
		}
	}
	if added, removed := sum(tp.LinesAdded[first:]), sum(tp.LinesRemoved[first:]); added < 1000 || removed < 1000 {
		t.Errorf("lines added/removed = %d/%d, want 1000 or more each", added, removed)
	}
	if w := tp.WaitingForDesign[first:]; slices.Min(w) == slices.Max(w) {
		t.Errorf("waiting_for_design is flat: %v", w)
	}

	for i := first; i < len(s.Days); i++ {
		want := "live"
		if i < first+2 {
			want = "rebuilt"
		}
		if got := s.Cost.Sources[i]; got != want {
			t.Errorf("cost source of %s = %q, want %q", s.Days[i], got, want)
		}
	}
	daySpend := make([]float64, len(s.Days))
	withTokens := map[string]bool{}
	for _, g := range s.Cost.Groups {
		for i := first; i < len(s.Days); i++ {
			daySpend[i] += g.Spend[i].Value
			if g.Tokens[i].Value > 0 {
				withTokens[g.Group] = true
			}
		}
		if g.Tokens[quiet] != (wire.StatsAmount{}) || g.Spend[quiet] != (wire.StatsAmount{}) {
			t.Errorf("%s 4 days ago = %+v / %+v, want zero with data", g.Group, g.Tokens[quiet], g.Spend[quiet])
		}
	}
	for _, g := range []string{"Queue", "Design", "Triage", "One-off", "Other"} {
		if !withTokens[g] {
			t.Errorf("group %s has no tokens", g)
		}
	}
	if top := slices.Max(daySpend); top < 1000 {
		t.Errorf("largest day spend = %v, want 1000 or more", top)
	}

	lb := s.LimitBurn
	for name, b := range map[string]wire.StatsLimitBurn{"claude_5h": lb.Claude5h, "claude_weekly": lb.ClaudeWeekly} {
		for _, d := range b.Days[first:] {
			if d.NoData {
				t.Errorf("%s %s has no data", name, d.Date)
			}
		}
	}
	for name, b := range map[string]wire.StatsLimitBurn{"codex_5h": lb.Codex5h, "codex_weekly": lb.CodexWeekly} {
		for i := first; i < len(b.Days); i++ {
			// Codex history starts 3 days ago.
			if want := i <= quiet; b.Days[i].NoData != want {
				t.Errorf("%s %s no_data = %v, want %v", name, b.Days[i].Date, b.Days[i].NoData, want)
			}
		}
	}

	for _, p := range []string{"demo", "docs-site"} {
		merged := r.stats(t, "--range", "30", "--project", p).Throughput.TicketsMerged
		if sum(merged[len(merged)-8:]) == 0 {
			t.Errorf("project %s has no merged tickets in the last 8 days", p)
		}
	}
}

func TestStatsPageFixture_DataSurvivesWebRestart(t *testing.T) {
	r := start(t, "stats-page")
	defer r.Stop(t)

	instance := func() string {
		var snap struct {
			Instance string `json:"instance"`
		}
		out, err := r.TryGx(t, "server", "snapshot", "--json")
		if err != nil || json.Unmarshal([]byte(out), &snap) != nil {
			return ""
		}
		return snap.Instance
	}
	old := instance()
	if old == "" {
		t.Fatal("the snapshot has no instance")
	}
	before := r.stats(t, "--range", "30")

	var report ops.RestartCheckReport
	out := r.Gx(t, "server", "restart-check", "--json")
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("restart-check: %v\n%s", err, out)
	}
	r.Web(t).Post(t, "/v1/restart", ops.NewRestartRequest(report))
	waitUntil(t, "a new server instance", func() bool {
		got := instance()
		return got != "" && got != old
	})

	after := r.stats(t, "--range", "30")
	if !reflect.DeepEqual(before.Cost, after.Cost) {
		t.Errorf("cost changed over the restart:\n%+v\n%+v", before.Cost, after.Cost)
	}
	// Only the days: a forecast moves with the clock.
	b, a := before.LimitBurn, after.LimitBurn
	for name, p := range map[string][2]wire.StatsLimitBurn{
		"claude_5h": {b.Claude5h, a.Claude5h}, "claude_weekly": {b.ClaudeWeekly, a.ClaudeWeekly},
		"codex_5h": {b.Codex5h, a.Codex5h}, "codex_weekly": {b.CodexWeekly, a.CodexWeekly},
	} {
		if !reflect.DeepEqual(p[0].Days, p[1].Days) {
			t.Errorf("%s changed over the restart:\n%+v\n%+v", name, p[0].Days, p[1].Days)
		}
	}

	merged := r.stats(t, "--range", "90").Throughput.TicketsMerged
	today := len(merged) - 1
	for _, span := range [][2]int{{14, 29}, {30, 89}} {
		if sum(merged[today-span[1]:today-span[0]+1]) == 0 {
			t.Errorf("no merged tickets %d to %d days ago", span[0], span[1])
		}
	}
}
