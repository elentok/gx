package checkseed_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/testutil/gxfixture/checkseed"
)

const days = 14

var now = time.Date(2026, 3, 4, 15, 0, 0, 0, time.UTC)

type run struct {
	check.Record
	// day counts from the first seeded day, so today is days-1.
	day   int
	group string
}

func seed(t *testing.T, shape string) []run {
	t.Helper()
	dir := t.TempDir()
	if err := checkseed.Seed(dir, "demo", shape, now); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(check.RecordPath(dir, "demo"))
	if err != nil {
		t.Fatal(err)
	}
	first := now.Truncate(24*time.Hour).AddDate(0, 0, 1-days)
	var out []run
	for line := range bytes.Lines(data) {
		r := run{group: "full"}
		if err := json.Unmarshal(line, &r.Record); err != nil {
			t.Fatal(err)
		}
		at, err := time.Parse(time.RFC3339, r.Time)
		if err != nil {
			t.Fatal(err)
		}
		r.day = int(at.Sub(first) / (24 * time.Hour))
		if r.day < 0 || r.day >= days {
			t.Fatalf("run %s at %s is outside the %d days", r.Run, r.Time, days)
		}
		switch {
		case r.Auto:
			r.group = "auto"
		case r.Scope == "changed":
			r.group = "changed"
		case r.Scope != "full":
			t.Fatalf("run %s: scope %q is in no group", r.Run, r.Scope)
		}
		// The values check.Mode.scope returns.
		if !slices.Contains([]string{"changed", "staged", "since", "full"}, r.Scope) {
			t.Fatalf("run %s: scope %q is never written by gx check", r.Run, r.Scope)
		}
		out = append(out, r)
	}
	return out
}

// wantGroups fails unless exactly the days not in empty have all three groups,
// and the days in empty have no record.
func wantGroups(t *testing.T, runs []run, empty ...int) {
	t.Helper()
	got := map[int]map[string]bool{}
	for _, r := range runs {
		if got[r.day] == nil {
			got[r.day] = map[string]bool{}
		}
		got[r.day][r.group] = true
	}
	for day := range days {
		want := 3
		if slices.Contains(empty, day) {
			want = 0
		}
		if len(got[day]) != want {
			t.Errorf("day %d has groups %v, want %d", day, got[day], want)
		}
	}
}

func TestSeed_Normal(t *testing.T) {
	t.Parallel()
	runs := seed(t, checkseed.Normal)
	wantGroups(t, runs)
	named := false
	for _, r := range runs {
		if r.RunMS <= 0 || (r.group != "changed" && r.TestsRun <= 0) {
			t.Fatalf("run %s: run_ms %d, tests_run %d", r.Run, r.RunMS, r.TestsRun)
		}
		if r.Exit == check.ExitFail && len(r.Kinds) == 1 && len(r.Kinds[0].Failed) > 0 {
			named = true
		}
	}
	if !named {
		t.Error("no failed run names a failed test")
	}
}

func TestSeed_Gaps(t *testing.T) {
	t.Parallel()
	wantGroups(t, seed(t, checkseed.Gaps), 5, 6, 12, 13)
}

func TestSeed_New(t *testing.T) {
	t.Parallel()
	runs := seed(t, checkseed.New)
	wantGroups(t, runs)
	for _, r := range runs {
		recent := r.day >= days-3
		if (r.RunMS > 0) != recent || (r.TestsRun > 0) != (recent && r.group != "changed") {
			t.Fatalf("day %d %s: run_ms %d, tests_run %d", r.day, r.group, r.RunMS, r.TestsRun)
		}
	}
}

func TestSeed_NoTests(t *testing.T) {
	t.Parallel()
	runs := seed(t, checkseed.NoTests)
	wantGroups(t, runs)
	for _, r := range runs {
		if r.RunMS <= 0 || r.TestsRun != 0 {
			t.Fatalf("run %s: run_ms %d, tests_run %d", r.Run, r.RunMS, r.TestsRun)
		}
	}
}

func TestSeed_Empty(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := checkseed.Seed(dir, "demo", checkseed.Empty, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(check.RecordPath(dir, "demo")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stat record file: %v, want not exist", err)
	}
}
