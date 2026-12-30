package spendstore_test

import (
	"database/sql"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
)

func TestSessionsByStart(t *testing.T) {
	s := openAt(t, filepath.Join(t.TempDir(), spendstore.FileName))
	rec := func(i int, root, group, day string, dollars float64) spendstore.Record {
		at, err := time.Parse(time.DateOnly, day)
		must(t, err)
		return spendstore.Record{ID: "r" + strconv.Itoa(i), Harness: spendstore.HarnessClaude, At: at.Add(time.Hour), Day: day, Root: root, Group: group, Dollars: dollars}
	}
	untimed := rec(0, "timed", "Design", "2026-12-02", 64)
	untimed.At = time.Time{}
	recs := []spendstore.Record{
		// A subagent's record carries its root's id.
		rec(1, "sub", "Design", "2026-12-02", 1),
		rec(2, "sub", "Design", "2026-12-02", 2),
		rec(3, "two", "Design", "2026-12-02", 1),
		rec(4, "two", "Queue", "2026-12-03", 2),
		rec(5, "midnight", "Design", "2026-12-02", 1),
		rec(6, "midnight", "Design", "2026-12-03", 2),
		rec(7, "early", "Design", "2026-12-01", 1),
		rec(8, "early", "Design", "2026-12-02", 2),
		rec(9, "late", "Design", "2026-12-03", 1),
		rec(10, "late", "Design", "2026-12-09", 2),
		rec(11, "", "Design", "2026-12-02", 32),
		rec(12, "timed", "Design", "2026-12-02", 4),
		untimed,
		rec(13, "after", "Design", "2026-12-04", 1),
	}
	must(t, s.InsertAll(recs))

	got, err := s.SessionsByStart(spendstore.HarnessClaude, "2026-12-02", "2026-12-03")
	must(t, err)
	want := []spendstore.SessionStart{
		{Root: "late", Group: "Design", Day: "2026-12-03", Dollars: 3},
		{Root: "midnight", Group: "Design", Day: "2026-12-02", Dollars: 3},
		{Root: "sub", Group: "Design", Day: "2026-12-02", Dollars: 3},
		{Root: "timed", Group: "Design", Day: "2026-12-02", Dollars: 4},
		{Root: "two", Group: "Design", Day: "2026-12-02", Dollars: 1},
		{Root: "two", Group: "Queue", Day: "2026-12-03", Dollars: 2},
	}
	if !slices.Equal(got, want) {
		t.Errorf("sessions =\n%+v\nwant\n%+v", got, want)
	}
	codex, err := s.SessionsByStart(spendstore.HarnessCodex, "2026-12-02", "2026-12-03")
	must(t, err)
	if len(codex) != 0 {
		t.Errorf("codex sessions = %+v, want none", codex)
	}
}

// The read must visit the range's sessions only, never the whole table.
func TestSessionsByStartSearchesByDayAndRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	openAt(t, path)
	db, err := sql.Open("sqlite", "file:"+path)
	must(t, err)
	t.Cleanup(func() { db.Close() })

	plan := planOf(t, db, spendstore.SessionsByStartQuery, "claude", "2026-01-01", "2026-12-31", "claude", "2026-01-01", "2026-12-31")
	if strings.Contains(plan, "SCAN record") || !strings.Contains(plan, "record_root (root=?)") || !strings.Contains(plan, "day>?") {
		t.Errorf("plan does not search by day and then by root:\n%s", plan)
	}
}
