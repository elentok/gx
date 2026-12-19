package limitsflows

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// spend runs the Spend read the page shows.
func (r *running) spend(t *testing.T, args ...string) statsspend.Spend {
	t.Helper()
	var s statsspend.Spend
	out := r.Gx(t, append([]string{"server", "stats", "spend", "--json"}, args...)...)
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("spend %v: %v\n%s", args, err, out)
	}
	return s
}

func windowIDs(s statsspend.Spend) []string {
	var ids []string
	for _, w := range s.Windows {
		ids = append(ids, w.LimitID)
	}
	slices.Sort(ids)
	return ids
}

func TestSpendPage_ShapesReturnTheirWindows(t *testing.T) {
	for _, tc := range []struct {
		shape string
		want  []string
	}{
		{"desktop", []string{wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, wire.LimitIDCodexWeekly}},
		{"codex-5h", []string{wire.LimitIDCodex5h, wire.LimitIDCodexWeekly}},
		{"lost-limit", []string{wire.LimitIDCodexWeekly}},
		{"fresh-machine", nil},
		{"fill", []string{wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, wire.LimitIDCodexWeekly}},
		{"not-open", []string{wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, wire.LimitIDCodex5h, wire.LimitIDCodexWeekly}},
		{"gaps", []string{wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, wire.LimitIDCodex5h, wire.LimitIDCodexWeekly}},
	} {
		t.Run(tc.shape, func(t *testing.T) {
			r := startWith(t, "spend-page", nil, "--shape", tc.shape)
			defer r.Stop(t)
			got := windowIDs(r.spend(t))
			want := slices.Sorted(slices.Values(tc.want))
			if !slices.Equal(got, want) {
				t.Errorf("windows = %v, want %v", got, want)
			}
		})
	}
}

func TestSpendPage_SeededSessions(t *testing.T) {
	r := startWith(t, "spend-page", nil, "--shape", "desktop")
	defer r.Stop(t)
	r.waitMigrated(t)
	week := window(t, r.spend(t), wire.LimitIDClaudeWeekly)
	var filled, spikes int
	groups := map[string]bool{}
	for _, b := range week.Bars {
		if b.Dollars > 0 {
			filled++
		}
		if b.Spike {
			spikes++
		}
		for g := range b.Groups {
			groups[g] = true
		}
	}
	if filled < 6 {
		t.Errorf("non-empty weekly bars = %d, want at least 6", filled)
	}
	if spikes != 1 || week.UsualBar <= 0 {
		t.Errorf("spike bars = %d, usual bar = %v, want 1 spike and a usual bar", spikes, week.UsualBar)
	}
	for _, g := range []string{"Design", "Judge", "Chat"} {
		if !groups[g] {
			t.Errorf("no %q spend in the weekly bars: %v", g, groups)
		}
	}
}

func TestSpendPage_UnknownShapeIsRefused(t *testing.T) {
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "--shape", "bogus", "spend-page").CombinedOutput()
	if err == nil {
		t.Fatal("unknown shape started")
	}
	for _, name := range []string{"desktop", "codex-5h", "lost-limit", "fresh-machine", "fill", "not-open", "gaps"} {
		if !strings.Contains(string(out), name) {
			t.Errorf("error does not list %q:\n%s", name, out)
		}
	}
}
