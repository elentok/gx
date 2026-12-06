package spendlimit_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
)

var (
	t0     = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	reset1 = time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	reset2 = time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
)

func lim(used, limit float64, reset time.Time) *spendlimit.Limit {
	return &spendlimit.Limit{Used: used, Limit: limit, Symbol: "$", Percent: 1, ResetsAt: reset}
}

func apply(t *testing.T, s *spendlimit.Store, l *spendlimit.Limit) {
	t.Helper()
	if _, err := s.Apply(l, t0.Unix()); err != nil {
		t.Fatal(err)
	}
}

func key(t *testing.T, s *spendlimit.Store) int {
	t.Helper()
	b := s.Block(t0, 0)
	if b == nil {
		t.Fatal("no block")
	}
	return b.PeriodKey
}

func TestBlockMarks(t *testing.T) {
	tests := []struct {
		name             string
		used             float64
		reset            time.Time
		now              time.Time
		reached, waiting bool
	}{
		{"under", 99, reset1, t0, false, false},
		{"at", 100, reset1, t0, true, false},
		{"over", 120, reset1, t0, true, false},
		{"before the reset", 100, reset1, reset1.Add(-time.Second), true, false},
		{"after the reset", 100, reset1, reset1.Add(time.Second), false, true},
		{"no reset is never waiting", 100, time.Time{}, reset2.AddDate(5, 0, 0), true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := spendlimit.OpenStore(t.TempDir())
			apply(t, s, lim(tc.used, 100, tc.reset))
			b := s.Block(tc.now, 0)
			if b.Reached != tc.reached || b.Waiting != tc.waiting {
				t.Errorf("reached %v waiting %v, want %v %v", b.Reached, b.Waiting, tc.reached, tc.waiting)
			}
		})
	}
}

func TestPeriodKey(t *testing.T) {
	tests := []struct {
		name    string
		steps   []*spendlimit.Limit // nil clears
		changes []bool              // per step after the first: key changed
	}{
		{"rise", []*spendlimit.Limit{lim(10, 100, reset1), lim(20, 100, reset1)}, []bool{false}},
		{"changed limit amount", []*spendlimit.Limit{lim(10, 100, reset1), lim(10, 200, reset1)}, []bool{false}},
		{"equal reading", []*spendlimit.Limit{lim(10, 100, reset1), lim(10, 100, reset1)}, []bool{false}},
		{"reset changes", []*spendlimit.Limit{lim(10, 100, reset1), lim(20, 100, reset2)}, []bool{true}},
		{"reset wobbles 30 seconds later", []*spendlimit.Limit{lim(10, 100, reset1), lim(20, 100, reset1.Add(30*time.Second))}, []bool{false}},
		{"reset wobbles 30 seconds earlier", []*spendlimit.Limit{lim(10, 100, reset1), lim(20, 100, reset1.Add(-30*time.Second))}, []bool{false}},
		{"reset moves 2 minutes", []*spendlimit.Limit{lim(10, 100, reset1), lim(20, 100, reset1.Add(2*time.Minute))}, []bool{true}},
		{"used goes down", []*spendlimit.Limit{lim(10, 100, reset1), lim(5, 100, reset1)}, []bool{true}},
		{"no reset keeps the key", []*spendlimit.Limit{lim(10, 100, reset1), lim(20, 100, time.Time{})}, []bool{false}},
		{"no reset, used down", []*spendlimit.Limit{lim(10, 100, reset1), lim(5, 100, time.Time{})}, []bool{true}},
		{"same reset around a missing one", []*spendlimit.Limit{
			lim(10, 100, reset1), lim(20, 100, time.Time{}), lim(30, 100, reset1)}, []bool{false, false}},
		{"different reset after a missing one", []*spendlimit.Limit{
			lim(10, 100, reset1), lim(20, 100, time.Time{}), lim(30, 100, reset2)}, []bool{false, true}},
		{"clear then same", []*spendlimit.Limit{lim(10, 100, reset1), nil, lim(10, 100, reset1)}, []bool{false, false}},
		{"clear then lower used", []*spendlimit.Limit{lim(10, 100, reset1), nil, lim(5, 100, reset1)}, []bool{false, true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := spendlimit.OpenStore(t.TempDir())
			apply(t, s, tc.steps[0])
			prev := key(t, s)
			for i, step := range tc.steps[1:] {
				apply(t, s, step)
				if step == nil {
					if s.Block(t0, 0) != nil {
						t.Fatal("block after a clear")
					}
					continue
				}
				got := key(t, s)
				if (got != prev) != tc.changes[i] {
					t.Errorf("step %d: key %d after %d, changed want %v", i+1, got, prev, tc.changes[i])
				}
				prev = got
			}
		})
	}
}

func TestMissingResetHasNoResetInBlock(t *testing.T) {
	s := spendlimit.OpenStore(t.TempDir())
	apply(t, s, lim(10, 100, reset1))
	apply(t, s, lim(20, 100, time.Time{}))
	if b := s.Block(t0, 0); b.ResetsAt != 0 {
		t.Errorf("resets_at = %d, want none", b.ResetsAt)
	}
}

func TestKeyAndKeptResetSurviveReopening(t *testing.T) {
	dir := t.TempDir()
	s := spendlimit.OpenStore(dir)
	apply(t, s, lim(10, 100, reset1))
	apply(t, s, lim(20, 100, reset2))
	want := key(t, s)

	s = spendlimit.OpenStore(dir)
	if got := key(t, s); got != want {
		t.Errorf("key after reopening = %d, want %d", got, want)
	}
	apply(t, s, lim(30, 100, reset2))
	if got := key(t, s); got != want {
		t.Errorf("same reset after reopening: key = %d, want %d", got, want)
	}
	apply(t, s, nil)
	s = spendlimit.OpenStore(dir)
	apply(t, s, lim(40, 100, reset1))
	if got := key(t, s); got == want {
		t.Errorf("a different reset after a clear and reopening kept key %d", got)
	}
}
