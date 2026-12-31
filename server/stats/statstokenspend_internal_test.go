package stats

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/spendstore"
)

func tokenSpendRig(t *testing.T, rng int) (*Stats, limits.StatsWindow) {
	t.Helper()
	dir := t.TempDir()
	st, err := spendstore.Open(filepath.Join(dir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 10, 15, 20, 0, 0, time.Local)
	for _, r := range []spendstore.Record{
		{ID: "a", Harness: spendstore.HarnessClaude, Day: "2026-03-10", Project: "p", Group: "Chat", Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4, Dollars: 1.5, Model: "opus"},
		{ID: "b", Harness: spendstore.HarnessCodex, Model: "gpt", Day: "2026-03-10", Project: "p", Group: "Chat", Input: 10, Dollars: 2},
		{ID: "c", Harness: spendstore.HarnessCodex, Day: "2026-03-10", Project: "", Group: "Queue", Input: 100, Dollars: 4},
		{ID: "d", Harness: spendstore.HarnessClaude, Day: "2026-03-10", Project: "q", Group: "Design", Input: 1000, Dollars: 8},
		{ID: "e", Harness: spendstore.HarnessClaude, Day: "2026-03-09", Project: "p", Group: "Queue", Input: 5, Dollars: 1},
		{ID: "f", Harness: spendstore.HarnessClaude, Day: "2026-02-20", Project: "p", Group: "Judge", Input: 7, Dollars: 1},
	} {
		if err := st.Upsert(r); err != nil {
			t.Fatal(err)
		}
	}
	observed := st.SetCoverage(spendstore.HarnessCodex, "2026-03-10", spendstore.CoverageObserved)
	partial := st.SetCoverage(spendstore.HarnessCodex, "2026-03-09", spendstore.CoveragePartial)
	if err := errors.Join(observed, partial, st.Close()); err != nil {
		t.Fatal(err)
	}
	return &Stats{Deps: Deps{StateDir: dir}}, limits.NewStatsWindow(rng, now)
}

func groupNamed(ts statspage.StatsTokenSpend, name string) (statspage.StatsCostGroup, bool) {
	for _, g := range ts.Groups {
		if g.Group == name {
			return g, true
		}
	}
	return statspage.StatsCostGroup{}, false
}

func TestTokenSpend_AllProjectsSumsBothHarnessesByStoredGroup(t *testing.T) {
	s, win := tokenSpendRig(t, 14)
	ts, _, err := s.readTokenSpend(win, "")
	if err != nil {
		t.Fatal(err)
	}
	last := slices.Index(win.Labels(), "2026-03-10")
	chat, ok := groupNamed(ts, "Chat")
	if !ok {
		t.Fatalf("no Chat group in %+v", ts.Groups)
	}
	if got := chat.Tokens[last].Value; got != 20 {
		t.Errorf("Chat tokens = %v, want 20 (1+2+3+4 Claude + 10 Codex)", got)
	}
	if got := chat.Spend[last].Value; got != 3.5 {
		t.Errorf("Chat spend = %v, want 3.5", got)
	}
	if h := chat.Harness[last]; h[spendstore.HarnessClaude].Dollars != 1.5 || h[spendstore.HarnessCodex].Dollars != 2 {
		t.Errorf("Chat harness split = %+v", h)
	}
	if got := fmt.Sprint(ts.Days[last].Models); got != "map[claude:map[:8 opus:1.5] codex:map[:4 gpt:2]]" {
		t.Errorf("models = %v", got)
	}
	if _, ok := groupNamed(ts, "Interactive"); ok {
		t.Error("Interactive group present")
	}
	if _, ok := groupNamed(ts, "Other"); ok {
		t.Error("Other has no spend in range and must be absent")
	}
	if ts.Unassigned != nil {
		t.Errorf("All projects has Unassigned %+v", ts.Unassigned)
	}
}

func TestTokenSpend_ProjectPickGivesProjectTotalAndUnassigned(t *testing.T) {
	s, win := tokenSpendRig(t, 14)
	ts, _, err := s.readTokenSpend(win, "p")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := groupNamed(ts, "Design"); ok {
		t.Error("project q's Design leaked into p")
	}
	if _, ok := groupNamed(ts, "Queue"); !ok {
		t.Error("p's Queue (03-09) missing")
	}
	if u := ts.Unassigned; u == nil || u.Tokens != 100 || u.Dollars != 4 {
		t.Errorf("Unassigned = %+v, want 100 tokens, $4", u)
	}
	if got := fmt.Sprint(ts.Days[len(ts.Days)-1].Models); got != "map[claude:map[opus:1.5] codex:map[gpt:2]]" {
		t.Errorf("project p models = %v", got)
	}
}

func TestTokenSpend_CoverageMarksDays(t *testing.T) {
	s, win := tokenSpendRig(t, 14)
	ts, _, err := s.readTokenSpend(win, "")
	if err != nil {
		t.Fatal(err)
	}
	day := func(l string) statspage.StatsTokenSpendDay { return ts.Days[slices.Index(win.Labels(), l)] }
	if d := day("2026-03-10"); d.NoBar || len(d.Incomplete) != 0 {
		t.Errorf("both observed: %+v", d)
	}
	if d := day("2026-03-09"); d.NoBar || !slices.Equal(d.Incomplete, []string{"codex"}) {
		t.Errorf("codex partial: %+v", d)
	}
	if d := day("2026-03-05"); !d.NoBar || len(d.Incomplete) != 0 {
		t.Errorf("both unavailable: %+v", d)
	}
}

func TestTokenSpend_RangeChangesTheDays(t *testing.T) {
	s, win14 := tokenSpendRig(t, 14)
	_, win30 := tokenSpendRig(t, 30)
	a, _, _ := s.readTokenSpend(win14, "")
	b, _, _ := s.readTokenSpend(win30, "")
	if len(a.Days) != len(win14.Labels()) || len(b.Days) != 30 {
		t.Fatalf("days = %d, %d", len(a.Days), len(b.Days))
	}
	if _, ok := groupNamed(a, "Judge"); ok {
		t.Error("02-20 is outside 14 days")
	}
	if _, ok := groupNamed(b, "Judge"); !ok {
		t.Error("02-20 is inside 30 days")
	}
}
