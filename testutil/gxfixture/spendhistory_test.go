package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tokenledger"
)

func TestSpendHistory(t *testing.T) {
	t.Parallel()
	r := start(t, "spend-history")
	testutil.WaitFor(t, r.BudgetLeft(), "spend-history-done", func() bool {
		_, err := os.Stat(filepath.Join(r.StateDir, "spend-history-done"))
		return err == nil
	})
	st, err := spendstore.Open(filepath.Join(r.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	old := costDay(40)
	for _, want := range []struct {
		id, day, project, group, model string
		dollars                        float64
	}{
		{"history/oct-opus", "2026-10-10", "alpha", "", "", 1.00},
		{"history/oct-no-tokens", "2026-10-10", "beta", "", "", 1.00},
		{"history/oct-sonnet", "2026-10-10", "alpha", "", "", 0.33},
		{"history/nov-a/claude-opus-4-1", "2026-11-05", "beta", "", "claude-opus-4-1", 3},
		{"history/nov-a/claude-sonnet-4-5", "2026-11-05", "beta", "", "claude-sonnet-4-5", 1},
		{"history/nov-b/claude-opus-4-1", "2026-11-05", "beta", "", "claude-opus-4-1", 3},
		{"history/nov-b/claude-sonnet-4-5", "2026-11-05", "beta", "", "claude-sonnet-4-5", 1},
		{"history/recent", old, "alpha", "", "", 2.50},
		{"history/design-talk", "2026-10-26", "", tokenledger.GroupDesign, "", 0.50},
	} {
		got, ok, err := st.Get(want.id)
		if err != nil || !ok {
			t.Errorf("%s: no record (%v)", want.id, err)
			continue
		}
		if got.Day != want.day || got.Project != want.project || got.Model != want.model || math.Abs(got.Dollars-want.dollars) > 0.005 ||
			(want.group != "") != (got.Group == tokenledger.GroupDesign) {
			t.Errorf("%s = %s %q %q %q $%v, want %+v", want.id, got.Day, got.Project, got.Group, got.Model, got.Dollars, want)
		}
	}
	// The nine above and the stored session: nothing for Codex, it or the recent one.
	if n, err := st.Count(); err != nil || n != 10 {
		t.Errorf("records = %d (%v), want 10", n, err)
	}
	coverage, err := st.Coverages(spendstore.HarnessClaude, "2026-10-01", time.Now().Format(time.DateOnly))
	if err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2026-10-10", "2026-10-26", "2026-11-05", old} {
		if coverage[day] != spendstore.CoveragePartial {
			t.Errorf("coverage of %s = %q, want partial", day, coverage[day])
		}
	}
}
