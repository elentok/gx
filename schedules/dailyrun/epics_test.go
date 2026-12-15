package dailyrun_test

import (
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/check"
	"github.com/elentok/gx/schedules/dailyrun"
)

var green = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func affected(at time.Time, picked ...string) check.Record {
	return check.Record{Time: at.Format(time.RFC3339), Affected: &check.AffectedRecord{Picked: picked}}
}

func TestEpicsSince_ListsOnlyEpicsMergedAfterTheGreenCommit(t *testing.T) {
	t.Parallel()
	e := dailyrun.EpicsSince{Since: green, Epics: []dailyrun.MergedEpic{
		{Name: "before", MergedAt: green.Add(-time.Hour)},
		{Name: "at", MergedAt: green},
		{Name: "after", MergedAt: green.Add(time.Hour)},
		{Name: "never"},
	}}

	got := e.Section("Epics")

	if !strings.Contains(got, "`after`") {
		t.Errorf("section = %q, want the later epic", got)
	}
	for _, n := range []string{"`before`", "`at`", "`never`"} {
		if strings.Contains(got, n) {
			t.Errorf("section = %q, must not list %s", got, n)
		}
	}
}

func TestEpicsSince_SkippedNoteForGoPackageAndForVitestFolder(t *testing.T) {
	t.Parallel()
	mergedAt := green.Add(24 * time.Hour)
	for _, tc := range []struct {
		name    string
		pkg     string
		records []check.Record
		skipped bool
	}{
		{"go package left out", "ex.com/a", []check.Record{affected(mergedAt.Add(-time.Hour), "b")}, true},
		{"go package picked", "ex.com/a", []check.Record{affected(mergedAt.Add(-time.Hour), "a", "b")}, false},
		{"vitest folder left out", "webui/src/x", []check.Record{affected(mergedAt.Add(-time.Hour), "webui/src/y/y.test.ts")}, true},
		{"vitest folder picked", "webui/src/x", []check.Record{affected(mergedAt.Add(-time.Hour), "webui/src/x/x.test.ts")}, false},
		{"no record", "ex.com/a", nil, false},
	} {
		e := dailyrun.EpicsSince{Since: green, Packages: []string{tc.pkg}, Records: tc.records,
			Epics: []dailyrun.MergedEpic{{Name: "e1", MergedAt: mergedAt}}}

		got := strings.Contains(e.Section("Epics"), "skipped this package")

		if got != tc.skipped {
			t.Errorf("%s: skipped note = %v, want %v", tc.name, got, tc.skipped)
		}
	}
}

func TestEpicsSince_FallbackRecordGivesNoSkipNote(t *testing.T) {
	t.Parallel()
	mergedAt := green.Add(24 * time.Hour)
	fallback := check.Record{Time: mergedAt.Add(-time.Hour).Format(time.RFC3339),
		Affected: &check.AffectedRecord{Picked: []string{}, Fallback: &check.FallbackRecord{Reason: "no mapping"}}}
	e := dailyrun.EpicsSince{Since: green, Packages: []string{"ex.com/a"}, Records: []check.Record{fallback},
		Epics: []dailyrun.MergedEpic{{Name: "e1", MergedAt: mergedAt}}}

	if got := e.Section("Epics"); strings.Contains(got, "skipped this package") {
		t.Errorf("section = %q, a fallback run ran everything, so no skip note", got)
	}
}

func TestEpicsSince_NewestRecordBeforeMergeDecides(t *testing.T) {
	t.Parallel()
	mergedAt := green.Add(24 * time.Hour)
	e := dailyrun.EpicsSince{Since: green, Packages: []string{"ex.com/a"},
		Epics: []dailyrun.MergedEpic{{Name: "e1", MergedAt: mergedAt}},
		Records: []check.Record{
			affected(mergedAt.Add(-2*time.Hour), "a"),
			affected(mergedAt.Add(-time.Hour), "b"),
			affected(mergedAt.Add(time.Hour), "a"),
		}}

	if got := e.Section("Epics"); !strings.Contains(got, "skipped this package") {
		t.Errorf("section = %q, want the newer record before the merge (a left out) to decide", got)
	}
}

func TestGreenSince_LimitsGiveNoEpics(t *testing.T) {
	t.Parallel()
	now := green.Add(40 * 24 * time.Hour)

	_, missing := dailyrun.GreenSince(dailyrun.Record{LastGreenCommit: "abc", LastGreenAt: green}, green, now)
	if missing != "no record" {
		t.Errorf("old green: missing = %q, want no record", missing)
	}
	_, missing = dailyrun.GreenSince(dailyrun.Record{}, time.Time{}, now)
	if missing != "no earlier green run" {
		t.Errorf("no green: missing = %q, want no earlier green run", missing)
	}
	e := dailyrun.EpicsSince{Missing: missing, Epics: []dailyrun.MergedEpic{{Name: "e1", MergedAt: now}}}
	if got := e.Section("Epics"); strings.Contains(got, "e1") || !strings.Contains(got, "no earlier green run") {
		t.Errorf("section = %q, want the note and no epics", got)
	}
	since, missing := dailyrun.GreenSince(dailyrun.Record{LastGreenCommit: "abc", LastGreenAt: now.Add(-time.Hour)}, green, now)
	if missing != "" || !since.Equal(green) {
		t.Errorf("recent green: since=%v missing=%q, want the commit time", since, missing)
	}
}

func TestRedSince_RepeatStartsAtThePreviousRedRun(t *testing.T) {
	t.Parallel()
	redAt := green.Add(48 * time.Hour)
	since, missing := dailyrun.RedSince(dailyrun.Record{LastGreenCommit: "abc", LastGreenAt: green, LastRedAt: redAt})
	e := dailyrun.EpicsSince{Since: since, Missing: missing, Epics: []dailyrun.MergedEpic{
		{Name: "beforered", MergedAt: redAt.Add(-time.Hour)},
		{Name: "afterred", MergedAt: redAt.Add(time.Hour)},
	}}

	got := e.Section("Epics")

	if !strings.Contains(got, "`afterred`") || strings.Contains(got, "beforered") {
		t.Errorf("section = %q, want only the epic merged after the previous red run", got)
	}
}

func TestRedRunPackages_GoPackageAndTestFileFolder(t *testing.T) {
	t.Parallel()
	r := dailyrun.RedRun{Kinds: []dailyrun.RedKind{{Kind: "test", Runs: []dailyrun.FailedRun{
		{Tool: brief.GoTest{}, Failed: []string{"ex.com/a.TestA"}},
		{Tool: brief.Vitest{}, Failed: []string{"webui/src/x/x.test.ts.suite renders"}},
	}}}}

	got := strings.Join(r.Packages(), ",")

	if got != "ex.com/a,webui/src/x" {
		t.Errorf("packages = %q, want the Go package and the test file's folder", got)
	}
}
