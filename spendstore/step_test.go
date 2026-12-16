package spendstore_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/spendstore"
)

func getStep(t *testing.T, s *spendstore.Store, id string) spendstore.Record {
	t.Helper()
	got, ok, err := s.Get(id)
	must(t, err)
	if !ok {
		t.Fatalf("no record %q", id)
	}
	return got
}

func TestStoreUpgradeMarksExistingRowsOldAndKeepsNumbers(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	db, err := sql.Open("sqlite", "file:"+path)
	must(t, err)
	_, err = db.Exec(`CREATE TABLE record (
		id TEXT PRIMARY KEY, harness TEXT NOT NULL, at INTEGER, day TEXT NOT NULL, root TEXT NOT NULL,
		project TEXT NOT NULL, cwd TEXT NOT NULL DEFAULT '', grp TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL, input INTEGER NOT NULL, output INTEGER NOT NULL, cache_read INTEGER NOT NULL,
		cache_write INTEGER NOT NULL, prompt INTEGER NOT NULL, dollars REAL NOT NULL) WITHOUT ROWID;
	INSERT INTO record VALUES ('o1', 'claude', ` + "1764583200000000000" + `, '2026-12-01', 'r1', 'p1', '', 'Queue', '', '', 11, 22, 33, 44, 0, 1.5);
	INSERT INTO record VALUES ('o2', 'codex', NULL, '2026-12-02', 'r2', 'p2', '/w', 'Chat', '', 'm', 1, 2, 3, 4, 5, 2.5)`)
	must(t, err)
	must(t, db.Close())

	for range 2 { // the second open must not mark anything again or fail
		s := openAt(t, path)
		o1 := getStep(t, s, "o1")
		want := spendstore.Record{ID: "o1", Harness: "claude", Day: "2026-12-01", Root: "r1", Project: "p1",
			Group: "Queue", Input: 11, Output: 22, CacheRead: 33, CacheWrite: 44, Dollars: 1.5, Step: spendstore.StepOld}
		want.At = o1.At // the time is checked below
		if o1 != want || o1.At.UnixNano() != 1764583200000000000 {
			t.Fatalf("o1 = %+v, want %+v", o1, want)
		}
		o2 := getStep(t, s, "o2")
		if o2.Step != spendstore.StepOld || o2.Cwd != "/w" || o2.Model != "m" || o2.Prompt != 5 || o2.Dollars != 2.5 || !o2.At.IsZero() {
			t.Fatalf("o2 = %+v", o2)
		}
		must(t, s.Upsert(claude("new", base, 1)))
		if got := getStep(t, s, "new").Step; got != spendstore.StepNone {
			t.Fatalf("new row step = %q, want none", got)
		}
		must(t, s.Close())
	}
}

func TestStoreStepHasThreeDistinctStatesAndSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	s := openAt(t, path)
	keyed := claude("keyed", base, 1)
	keyed.Step = "queue-implement"
	must(t, s.Upsert(keyed))
	must(t, s.Upsert(claude("none", base, 1)))
	must(t, s.Close())

	re := openAt(t, path)
	if got := getStep(t, re, "keyed").Step; got != "queue-implement" {
		t.Errorf("keyed step = %q", got)
	}
	if got := getStep(t, re, "none").Step; got != spendstore.StepNone {
		t.Errorf("none step = %q", got)
	}
	if spendstore.StepNone == spendstore.StepOld {
		t.Error("none and old are the same value")
	}
}

func TestStoreUpsertKeepsStoredStep(t *testing.T) {
	s := newStore(t)
	first := claude("a", base, 1)
	first.Step = "k1"
	must(t, s.Upsert(first))
	later := claude("a", base, 2)
	later.Step = "k2"
	later.Root, later.Group = "root-b", "Other"
	must(t, s.Upsert(later))
	got := getStep(t, s, "a")
	if got.Step != "k1" || got.Root != "root-a" || got.Group != "Queue" || got.Output != 2 {
		t.Fatalf("got %+v", got)
	}
}

func TestStoreSetStepRewritesNoneKeepsOldAndIsIdempotent(t *testing.T) {
	s := newStore(t)
	must(t, s.Upsert(claude("a", base, 7)))
	before := getStep(t, s, "a")

	changed, err := s.SetStep("a", "k1")
	must(t, err)
	if !changed {
		t.Fatal("none row not changed")
	}
	after := getStep(t, s, "a")
	want := before
	want.Step = "k1"
	if after != want {
		t.Fatalf("after = %+v, want %+v", after, want)
	}
	if changed, err := s.SetStep("a", "k1"); err != nil || changed {
		t.Fatalf("second SetStep = %v, %v; want no change", changed, err)
	}
	if got := getStep(t, s, "a"); got != want {
		t.Fatalf("second call changed the row: %+v", got)
	}

	old := claude("old", base, 1)
	old.Step = spendstore.StepOld
	must(t, s.Upsert(old))
	if changed, err := s.SetStep("old", "k1"); err != nil || changed {
		t.Fatalf("SetStep on old = %v, %v; want no change", changed, err)
	}
	if got := getStep(t, s, "old").Step; got != spendstore.StepOld {
		t.Fatalf("old row step = %q", got)
	}
	if changed, err := s.SetStep("missing", "k1"); err != nil || changed {
		t.Fatalf("SetStep on missing = %v, %v", changed, err)
	}
}
