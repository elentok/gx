package spendstore_test

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/spendstore"
)

func planOf(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		must(t, rows.Scan(&id, &parent, &unused, &detail))
		plan = append(plan, detail)
	}
	must(t, rows.Err())
	return strings.Join(plan, "\n")
}

func TestCoveringIndexesAnswerTheGroupedReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	openAt(t, path)
	db, err := sql.Open("sqlite", "file:"+path)
	must(t, err)
	t.Cleanup(func() { db.Close() })

	queries := map[string]string{
		"SumDays": `SELECT day, project, grp, reason, step, COUNT(*), SUM(input), SUM(output), SUM(cache_read), SUM(cache_write), SUM(dollars)
			FROM record WHERE harness = ? AND day >= ? AND day <= ? GROUP BY day, project, grp, reason, step ORDER BY day, project, grp, reason, step`,
		"SpentWindow": `SELECT at, grp, dollars, step FROM record WHERE harness = ? AND at >= ? AND at < ? ORDER BY at`,
		"SumWindow": `SELECT grp, COUNT(*), SUM(input), SUM(output), SUM(cache_read), SUM(cache_write), SUM(dollars)
			FROM record WHERE harness = ? AND at >= ? AND at < ? GROUP BY grp ORDER BY grp`,
		"SumModelDays": `SELECT day, project, model, SUM(dollars)
			FROM record WHERE harness = ? AND day >= ? AND day <= ? GROUP BY day, project, model`,
	}
	args := map[string][]any{
		"SumModelDays": {"claude", "2026-01-01", "2026-12-31"},
		"SumDays":      {"claude", "2026-01-01", "2026-12-31"},
		"SpentWindow":  {"claude", 0, 1},
		"SumWindow":    {"claude", 0, 1},
	}
	for name, q := range queries {
		plan := planOf(t, db, q, args[name]...)
		if !strings.Contains(plan, "COVERING INDEX") || strings.Contains(plan, "USING PRIMARY KEY") {
			t.Errorf("%s plan is not a covering index scan:\n%s", name, plan)
		}
	}
}

func TestOpenReplacesTheOldCoveringIndexes(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	s, err := spendstore.Open(path)
	must(t, err)
	r := claude("a", base, 5)
	r.Step = "design"
	must(t, s.Upsert(r))
	want, err := s.SumDays(spendstore.HarnessClaude, "2026-12-01", "2026-12-01")
	must(t, err)
	must(t, s.Close())

	// Recreate the file as an older build left it: the two old indexes only.
	raw, err := sql.Open("sqlite", "file:"+path)
	must(t, err)
	defer raw.Close()
	names := func() map[string]bool {
		rows, err := raw.Query(`SELECT name FROM sqlite_master WHERE type = 'index' AND name LIKE 'record_sum%'`)
		must(t, err)
		defer rows.Close()
		out := map[string]bool{}
		for rows.Next() {
			var n string
			must(t, rows.Scan(&n))
			out[n] = true
		}
		must(t, rows.Err())
		return out
	}
	for n := range names() {
		_, err := raw.Exec("DROP INDEX " + n)
		must(t, err)
	}
	_, err = raw.Exec(`CREATE INDEX record_sum_day ON record(harness, day, project, grp, reason, input, output, cache_read, cache_write, dollars);
		CREATE INDEX record_sum_at ON record(harness, at, grp, input, output, cache_read, cache_write, dollars)`)
	must(t, err)

	for i := range 2 {
		s := openAt(t, path)
		got := names()
		if got["record_sum_day"] || got["record_sum_at"] || len(got) != 2 {
			t.Fatalf("open %d: indexes = %v, want only the two new ones", i, got)
		}
		sums, err := s.SumDays(spendstore.HarnessClaude, "2026-12-01", "2026-12-01")
		must(t, err)
		if len(sums) != 1 || sums[0] != want[0] {
			t.Fatalf("open %d: sums = %+v, want %+v", i, sums, want)
		}
	}
}
