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

func TestLimitsStoreMergeBranches(t *testing.T) {
	const now = 1000
	tests := []struct {
		name     string
		stored   *wire.LimitWindow
		in       *wire.LimitWindow
		outcome  wire.LimitOutcome
		want     wire.LimitWindow
		prev     int64
		wantFile bool
	}{
		{"no stored", nil, lw(10, 2000, 0), wire.LimitNew, win(10, 2000, now), 0, true},
		{"same reset higher", lw(10, 2000, 500), lw(30, 2000, 0), wire.LimitChanged, win(30, 2000, now), 500, true},
		{"same reset higher same rounded", lw(10.2, 2000, 500), lw(10.4, 2000, 0), wire.LimitConfirmed, win(10.4, 2000, now), 500, true},
		{"same reset equal", lw(10, 2000, 500), lw(10, 2000, 0), wire.LimitConfirmed, win(10, 2000, now), 500, true},
		{"same reset lower", lw(30, 2000, 500), lw(10, 2000, 0), wire.LimitDropped, win(30, 2000, 500), 500, false},
		{"earlier reset stored future", lw(30, 2000, 500), lw(90, 1500, 0), wire.LimitDropped, win(30, 2000, 500), 500, false},
		{"earlier reset stored past", lw(30, 900, 500), lw(5, 800, 0), wire.LimitChanged, win(5, 800, now), 500, true},
		{"later reset lower pct", lw(30, 2000, 500), lw(5, 3000, 0), wire.LimitChanged, win(5, 3000, now), 500, true},
		{"stored at reset", lw(30, 1000, 500), lw(5, 1500, 0), wire.LimitChanged, win(5, 1500, now), 500, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := openLimitsStore(dir)
			s.state.FiveHour = tc.stored
			res, err := s.apply(wire.LimitsReport{FiveHour: tc.in}, now)
			if err != nil {
				t.Fatal(err)
			}
			if res.FiveHour == nil || res.FiveHour.Outcome != tc.outcome || res.FiveHour.PrevReceivedAt != tc.prev {
				t.Fatalf("result = %+v, want %s prev %d", res.FiveHour, tc.outcome, tc.prev)
			}
			if got := s.read().FiveHour; *got != tc.want {
				t.Fatalf("window = %+v, want %+v", *got, tc.want)
			}
			if res.SevenDay != nil || s.read().SevenDay != nil {
				t.Fatal("seven_day touched by a report without it")
			}
			_, err = os.Stat(filepath.Join(dir, limitsFile))
			if (err == nil) != tc.wantFile {
				t.Fatalf("file present = %v, want %v", err == nil, tc.wantFile)
			}
		})
	}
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
		name   string
		report wire.LimitsReport
	}{
		{"a missing window is cleared", five(10, 2000)},
		{"an empty report clears both", wire.LimitsReport{}},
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
			if res.SevenDay == nil || *res.SevenDay != cleared {
				t.Errorf("seven day result = %+v, want %+v", res.SevenDay, cleared)
			}
			got := openLimitsStore(dir).read()
			if got.SevenDay != nil {
				t.Errorf("seven day = %+v, want cleared", got.SevenDay)
			}
			if (got.FiveHour == nil) != (tc.report.FiveHour == nil) {
				t.Errorf("five hour = %+v, report %+v", got.FiveHour, tc.report.FiveHour)
			}
		})
	}
}

func TestLimitsStoreWindowsMergeIndependently(t *testing.T) {
	s := openLimitsStore(t.TempDir())
	s.state = wire.LimitsReport{FiveHour: lw(50, 2000, 500), SevenDay: lw(10, 9000, 500)}
	res, err := s.apply(wire.LimitsReport{FiveHour: lw(20, 2000, 0), SevenDay: lw(20, 9000, 0)}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if res.FiveHour.Outcome != wire.LimitDropped || res.SevenDay.Outcome != wire.LimitChanged {
		t.Fatalf("result = %+v %+v", res.FiveHour, res.SevenDay)
	}
	got := s.read()
	if *got.FiveHour != *lw(50, 2000, 500) || *got.SevenDay != *lw(20, 9000, 1000) {
		t.Fatalf("state = %+v %+v", got.FiveHour, got.SevenDay)
	}
}

func TestLimitsStoreEmptyReportWritesNothing(t *testing.T) {
	dir := t.TempDir()
	s := openLimitsStore(dir)
	res, err := s.apply(wire.LimitsReport{}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if res.FiveHour != nil || res.SevenDay != nil {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, limitsFile)); !os.IsNotExist(err) {
		t.Fatalf("file written: %v", err)
	}
}

func TestLimitsStorePersistsAcrossOpen(t *testing.T) {
	dir := t.TempDir()
	s := openLimitsStore(dir)
	if _, err := s.apply(wire.LimitsReport{FiveHour: lw(34, 2000, 0), SevenDay: lw(60, 9000, 0)}, 1000); err != nil {
		t.Fatal(err)
	}
	got := openLimitsStore(dir).read()
	if *got.FiveHour != *lw(34, 2000, 1000) || *got.SevenDay != *lw(60, 9000, 1000) {
		t.Fatalf("reloaded = %+v %+v", got.FiveHour, got.SevenDay)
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
