package spendstore_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
)

func TestStoreLastStepReportIsAtOrBeforeAndPerSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	s := openAt(t, path)
	add := func(session, conv string, at time.Time, step string) {
		must(t, s.AddStepReport(spendstore.StepReport{Session: session, Conversation: conv, At: at, Step: step}))
	}
	add("a", "", base, "spec")
	add("a", "conv-a", base.Add(time.Hour), "resolve-tickets")
	add("b", "conv-b", base.Add(30*time.Minute), "grill")

	for range 2 { // the second round runs on a reopened file
		for _, tc := range []struct {
			id   string
			at   time.Time
			want string // "" means no report
		}{
			{"a", base.Add(-time.Second), ""},
			{"a", base, "spec"},
			{"a", base.Add(59 * time.Minute), "spec"},
			{"a", base.Add(time.Hour), "resolve-tickets"},
			{"conv-a", base.Add(2 * time.Hour), "resolve-tickets"},
			{"conv-a", base.Add(30 * time.Minute), ""},
			{"b", base.Add(2 * time.Hour), "grill"},
			{"c", base.Add(2 * time.Hour), ""},
		} {
			got, ok, err := s.LastStepReport(tc.id, tc.at)
			must(t, err)
			if got.Step != tc.want || ok != (tc.want != "") {
				t.Errorf("last(%s, +%v) = %+v ok=%v, want step %q", tc.id, tc.at.Sub(base), got, ok, tc.want)
			}
		}
		must(t, s.Close())
		s = openAt(t, path)
	}
	must(t, s.Close())
}

func TestStoreOpensFileMadeBeforeStepReportTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	s := openAt(t, path)
	must(t, s.Upsert(claude("r", base, 1)))
	must(t, s.Close())
	db, err := sql.Open("sqlite", "file:"+path)
	must(t, err)
	_, err = db.Exec(`DROP TABLE step_report`)
	must(t, err)
	must(t, db.Close())

	s = openAt(t, path)
	must(t, s.AddStepReport(spendstore.StepReport{Session: "a", At: base, Step: "spec"}))
	got, ok, err := s.LastStepReport("a", base)
	must(t, err)
	if !ok || got.Step != "spec" {
		t.Fatalf("last = %+v ok=%v, want spec", got, ok)
	}
}
