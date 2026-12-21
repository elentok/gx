package limits

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/wire"
)

func lw(pct float64, reset, received int64) *wire.LimitWindow {
	return &wire.LimitWindow{UsedPercentage: pct, ResetsAt: reset, ReceivedAt: received}
}

func win(pct float64, reset, received int64) wire.LimitWindow {
	return *lw(pct, reset, received)
}

func TestLimitsStoreApplyTimed(t *testing.T) {
	const now = 1000
	tests := []struct {
		name    string
		stored  *wire.LimitWindow
		in      *wire.LimitWindow
		outcome wire.LimitOutcome
		prev    int64
	}{
		{"no stored", nil, lw(10, 2000, 0), wire.LimitNew, 0},
		{"same reset lower", lw(97, 2000, 500), lw(5, 2000, 0), wire.LimitChanged, 500},
		{"earlier reset", lw(30, 2000, 500), lw(90, 1500, 0), wire.LimitChanged, 500},
		{"later reset", lw(30, 2000, 500), lw(30, 3000, 0), wire.LimitChanged, 500},
		{"same whole number", lw(10.2, 2000, 500), lw(10.4, 2000, 0), wire.LimitConfirmed, 500},
		{"unchanged", lw(10, 2000, 500), lw(10, 2000, 0), wire.LimitConfirmed, 500},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := openLimitsStore(dir)
			s.state.FiveHour = tc.stored

			res, err := s.applyTimed(wire.LimitsReport{FiveHour: tc.in}, now)
			if err != nil {
				t.Fatal(err)
			}
			want := wire.LimitResult{Outcome: tc.outcome, PrevReceivedAt: tc.prev}
			if res.FiveHour == nil || *res.FiveHour != want {
				t.Errorf("result = %+v, want %+v", res.FiveHour, want)
			}
			if res.SevenDay != nil {
				t.Errorf("seven day result = %+v, want nil", res.SevenDay)
			}
			stored := win(tc.in.UsedPercentage, tc.in.ResetsAt, now)
			if got := openLimitsStore(dir).read().FiveHour; got == nil || *got != stored {
				t.Errorf("reopened window = %+v, want %+v", got, stored)
			}
		})
	}

	for _, tc := range []struct {
		name                string
		report              wire.LimitsReport
		wantSevenDayCleared bool
		wantFiveHourCleared bool
	}{
		{"a missing window is cleared", five(10, 2000), true, false},
		{"an empty report clears both", wire.LimitsReport{}, true, true},
		{"a weekly-only report drops the 5h window", wire.LimitsReport{SevenDay: lw(50, 9000, 0)}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := openLimitsStore(dir)
			seed := wire.LimitsReport{FiveHour: lw(10, 2000, 0), SevenDay: lw(20, 9000, 0)}
			if _, err := s.applyTimed(seed, 500); err != nil {
				t.Fatal(err)
			}

			res, err := s.applyTimed(tc.report, now)
			if err != nil {
				t.Fatal(err)
			}
			cleared := wire.LimitResult{Outcome: wire.LimitChanged, PrevReceivedAt: 500}
			got := openLimitsStore(dir).read()
			if tc.wantSevenDayCleared {
				if res.SevenDay == nil || *res.SevenDay != cleared || got.SevenDay != nil {
					t.Errorf("seven day = %+v / %+v, want cleared", res.SevenDay, got.SevenDay)
				}
			} else if got.SevenDay == nil {
				t.Errorf("seven day dropped, want kept")
			}
			if fiveGone := got.FiveHour == nil; fiveGone != tc.wantFiveHourCleared {
				t.Errorf("five hour = %+v, want cleared = %v", got.FiveHour, tc.wantFiveHourCleared)
			}
		})
	}
}

func TestSeedStateIsLoadedByTheStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := SeedState(dir, wire.LimitsReport{SevenDay: lw(60, 9000, 1000)}); err != nil {
		t.Fatal(err)
	}
	got := openLimitsStore(dir).read()
	if got.FiveHour != nil || got.SevenDay == nil || *got.SevenDay != *lw(60, 9000, 1000) {
		t.Fatalf("loaded = %+v", got)
	}
}

func TestLimitsStoreCorruptFileLoadsEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, limitsFile), []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := openLimitsStore(dir).read(); got.FiveHour != nil || got.SevenDay != nil {
		t.Fatalf("state = %+v", got)
	}
}
