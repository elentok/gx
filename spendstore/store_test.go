package spendstore_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

func openAt(t *testing.T, path string) *spendstore.Store {
	t.Helper()
	s, err := spendstore.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func newStore(t *testing.T) *spendstore.Store {
	t.Helper()
	return openAt(t, filepath.Join(t.TempDir(), spendstore.FileName))
}

var base = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func claude(id string, at time.Time, output int64) spendstore.Record {
	return spendstore.Record{
		ID: id, Harness: spendstore.HarnessClaude, At: at, Day: "2026-12-01",
		Root: "root-a", Project: "gx", Group: "Queue", Input: 1, Output: output, Dollars: 0.5,
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sumFor(t *testing.T, sums []spendstore.GroupSum, group string) spendstore.GroupSum {
	t.Helper()
	for _, g := range sums {
		if g.Group == group {
			return g
		}
	}
	t.Fatalf("no sum for group %q in %+v", group, sums)
	return spendstore.GroupSum{}
}

func TestStoreUpsertKeepsOneRecordAndEarlierAt(t *testing.T) {
	s := newStore(t)
	must(t, s.Upsert(claude("req/msg", base, 10)))
	must(t, s.Upsert(claude("req/msg", base.Add(time.Minute), 50)))

	n, err := s.Count()
	must(t, err)
	if n != 1 {
		t.Fatalf("records = %d, want 1", n)
	}
	got, ok, err := s.Get("req/msg")
	must(t, err)
	if !ok || !got.At.Equal(base) || got.Output != 50 {
		t.Fatalf("got %+v ok=%v, want at=%v output=50", got, ok, base)
	}

	must(t, s.Upsert(claude("req/msg", base.Add(2*time.Minute), 20)))
	got, _, err = s.Get("req/msg")
	must(t, err)
	if got.Output != 50 || !got.At.Equal(base) {
		t.Fatalf("smaller copy replaced: %+v", got)
	}
}

func TestStoreUpsertNeverClearsTheModel(t *testing.T) {
	s := newStore(t)
	r := claude("id", base, 1)
	r.Model = "claude-opus-5-6"
	must(t, s.Upsert(r))
	r.Model, r.Output = "", 2
	must(t, s.Upsert(r))
	got, _, err := s.Get("id")
	must(t, err)
	if got.Model != "claude-opus-5-6" || got.Output != 2 {
		t.Fatalf("model = %q output = %d, want claude-opus-5-6 and 2", got.Model, got.Output)
	}
}

func TestStoreNewestAtIsPerHarness(t *testing.T) {
	s := newStore(t)
	if _, ok, err := s.NewestAt(spendstore.HarnessClaude); err != nil || ok {
		t.Fatalf("empty store: ok=%v err=%v, want none", ok, err)
	}
	must(t, s.Upsert(claude("a/1", base, 1)))
	must(t, s.Upsert(claude("a/2", base.Add(time.Hour), 1)))
	got, ok, err := s.NewestAt(spendstore.HarnessClaude)
	must(t, err)
	if !ok || !got.Equal(base.Add(time.Hour)) {
		t.Errorf("newest = %v (ok %v), want %v", got, ok, base.Add(time.Hour))
	}
	if _, ok, _ := s.NewestAt(spendstore.HarnessCodex); ok {
		t.Error("codex has no records, want none")
	}
}

func TestStoreUpsertKeepsGroupAndProjectFromFirstSight(t *testing.T) {
	s := newStore(t)
	must(t, s.Upsert(claude("a", base, 1)))
	later := claude("a", base, 2)
	later.Group, later.Project = "Other", "elsewhere"
	must(t, s.Upsert(later))
	got, _, err := s.Get("a")
	must(t, err)
	if got.Group != "Queue" || got.Project != "gx" || got.Output != 2 {
		t.Fatalf("got %+v", got)
	}

	first := claude("c", base, 1)
	first.Harness, first.Cwd = spendstore.HarnessCodex, "/work/a"
	must(t, s.Upsert(first))
	again := first
	again.Cwd, again.Output = "/work/b", 2
	must(t, s.Upsert(again))
	got, _, err = s.Get("c")
	must(t, err)
	if got.Cwd != "/work/a" || got.Output != 2 {
		t.Fatalf("cwd = %q output = %d, want /work/a kept and output 2", got.Cwd, got.Output)
	}
	if n, err := s.RewriteProject("root-a", "gx2"); err != nil || n != 1 {
		t.Fatalf("RewriteProject = %d, %v; want 1 (codex only)", n, err)
	}
	if n, _ := s.RewriteProject("root-a", "gx2"); n != 0 {
		t.Fatalf("second RewriteProject = %d, want 0", n)
	}
}

func TestStoreOpensFileMadeBeforeCwdColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	db, err := sql.Open("sqlite", "file:"+path)
	must(t, err)
	_, err = db.Exec(`CREATE TABLE record (
		id TEXT PRIMARY KEY, harness TEXT NOT NULL, at INTEGER, day TEXT NOT NULL, root TEXT NOT NULL,
		project TEXT NOT NULL, grp TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '', model TEXT NOT NULL,
		input INTEGER NOT NULL, output INTEGER NOT NULL, cache_read INTEGER NOT NULL, cache_write INTEGER NOT NULL,
		prompt INTEGER NOT NULL, dollars REAL NOT NULL) WITHOUT ROWID;
		INSERT INTO record VALUES ('old', 'codex', NULL, '2026-12-01', 'r', 'p', 'g', '', 'm', 1, 2, 0, 0, 0, 0)`)
	must(t, err)
	must(t, db.Close())

	for range 2 {
		s := openAt(t, path)
		old, ok, err := s.Get("old")
		must(t, err)
		if !ok || old.Project != "p" || old.Cwd != "" || old.Output != 2 {
			t.Fatalf("old record = %+v ok=%v", old, ok)
		}
		next := claude("new", base, 1)
		next.Cwd = "/work"
		must(t, s.Upsert(next))
		got, _, err := s.Get("new")
		must(t, err)
		if got.Cwd != "/work" {
			t.Fatalf("cwd = %q, want /work", got.Cwd)
		}
		must(t, s.Close())
	}
}

func TestStoreWindowSumIsHalfOpenAndGrouped(t *testing.T) {
	s := newStore(t)
	from, to := base, base.Add(time.Hour)
	for _, r := range []spendstore.Record{
		claude("before", from.Add(-time.Nanosecond), 1),
		claude("at-from", from, 2),
		claude("inside", from.Add(30*time.Minute), 4),
		claude("at-to", to, 8),
	} {
		must(t, s.Upsert(r))
	}
	other := claude("other", from.Add(time.Minute), 16)
	other.Group = "Design"
	must(t, s.Upsert(other))

	sums, err := s.SumWindow(spendstore.HarnessClaude, from, to)
	must(t, err)
	q := sumFor(t, sums, "Queue")
	if q.Output != 6 || q.Records != 2 || q.Input != 2 || q.Dollars != 1.0 {
		t.Fatalf("Queue sum = %+v", q)
	}
	if d := sumFor(t, sums, "Design"); d.Output != 16 {
		t.Fatalf("Design sum = %+v", d)
	}
}

func TestStoreRecordWithoutTimeIsOutOfWindowsInDayTotals(t *testing.T) {
	s := newStore(t)
	must(t, s.Upsert(claude("timed", base, 1)))
	must(t, s.Upsert(claude("untimed", time.Time{}, 100)))

	sums, err := s.SumWindow(spendstore.HarnessClaude, base.Add(-24*time.Hour), base.Add(24*time.Hour))
	must(t, err)
	if q := sumFor(t, sums, "Queue"); q.Output != 1 {
		t.Fatalf("window sum counted the untimed record: %+v", q)
	}
	day, err := s.SumDay("2026-12-01")
	must(t, err)
	if q := sumFor(t, day, "Queue"); q.Output != 101 {
		t.Fatalf("day total = %+v, want output 101", q)
	}
	days, err := s.UntimedDays()
	must(t, err)
	if len(days) != 1 || days[0] != "2026-12-01" {
		t.Fatalf("untimed days = %v", days)
	}
}

func TestStoreRewriteGroupChangesOneRootAndIsIdempotent(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"a1", "a2"} {
		r := claude(id, base, 1)
		r.Group = "Other"
		must(t, s.Upsert(r))
	}
	b := claude("b1", base, 1)
	b.Root, b.Group = "root-b", "Other"
	must(t, s.Upsert(b))

	n, err := s.RewriteGroup("root-a", "Design")
	must(t, err)
	if n != 2 {
		t.Fatalf("changed = %d, want 2", n)
	}
	for _, id := range []string{"a1", "a2"} {
		if got, _, _ := s.Get(id); got.Group != "Design" {
			t.Fatalf("%s group = %q", id, got.Group)
		}
	}
	if got, _, _ := s.Get("b1"); got.Group != "Other" {
		t.Fatalf("other root changed: %q", got.Group)
	}
	n, err = s.RewriteGroup("root-a", "Design")
	must(t, err)
	if n != 0 {
		t.Fatalf("second rewrite changed %d records", n)
	}
}

func TestStoreRewriteGroupKeepsTheReasonOnlyForOther(t *testing.T) {
	s := newStore(t)
	leaving := claude("leaving", base, 1)
	leaving.Group, leaving.Reason = tokenledger.GroupOther, "no evidence"
	must(t, s.Upsert(leaving))
	entering := claude("entering", base, 1)
	entering.Root, entering.Reason = "root-b", "no evidence"
	must(t, s.Upsert(entering))

	for _, c := range []struct{ id, root, group, reason string }{
		{"leaving", "root-a", "Design", ""},
		{"entering", "root-b", tokenledger.GroupOther, "no evidence"},
	} {
		_, err := s.RewriteGroup(c.root, c.group)
		must(t, err)
		got, _, err := s.Get(c.id)
		must(t, err)
		if got.Group != c.group || got.Reason != c.reason {
			t.Errorf("%s = group %q reason %q, want %q %q", c.id, got.Group, got.Reason, c.group, c.reason)
		}
	}
}

func TestStoreSurvivesReopenAndTwoHandlesWork(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	s := openAt(t, path)
	mtime := base.Add(-time.Hour)
	must(t, s.Upsert(claude("a", base, 3)))
	must(t, s.SetProgress("/x/t.jsonl", spendstore.FileProgress{Size: 10, ModTime: mtime, Offset: 7}))
	must(t, s.SetCoverage(spendstore.HarnessClaude, "2026-12-01", spendstore.CoveragePartial))

	set, err := s.Settings()
	must(t, err)
	if set.JournalMode != "wal" || set.Synchronous != "NORMAL" || set.BusyTimeout <= 0 {
		t.Fatalf("settings = %+v", set)
	}

	second := openAt(t, path)
	must(t, second.Upsert(claude("b", base, 4)))
	if n, err := s.Count(); err != nil || n != 2 {
		t.Fatalf("first handle sees %d records, err %v", n, err)
	}
	must(t, s.Close())

	re := openAt(t, path)
	if got, ok, _ := re.Get("a"); !ok || got.Output != 3 {
		t.Fatalf("record lost: %+v", got)
	}
	p, ok, err := re.Progress("/x/t.jsonl")
	must(t, err)
	if !ok || p.Size != 10 || p.Offset != 7 || !p.ModTime.Equal(mtime) {
		t.Fatalf("progress = %+v ok=%v", p, ok)
	}
	state, ok, err := re.Coverage(spendstore.HarnessClaude, "2026-12-01")
	must(t, err)
	if !ok || state != spendstore.CoveragePartial {
		t.Fatalf("coverage = %q ok=%v", state, ok)
	}
	if _, ok, _ := re.Coverage(spendstore.HarnessClaude, "2026-12-02"); ok {
		t.Fatal("coverage for an unset day")
	}
}

func TestStoreFillClaudeRootsChunksAndSkipsMissing(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		r := claude(id, base, 1)
		r.Root = ""
		must(t, s.Upsert(r))
	}
	cx := claude("x", base, 1)
	cx.Harness, cx.Root = spendstore.HarnessCodex, ""
	must(t, s.Upsert(cx))
	must(t, s.FillClaudeRoots(map[string]string{"a": "s1", "b": "s1", "c": "s2", "d": "s2", "x": "s3"}, 2))
	want := map[string]string{"a": "s1", "b": "s1", "c": "s2", "d": "s2", "e": "", "x": ""}
	for id, root := range want {
		got, ok, err := s.Get(id)
		must(t, err)
		if !ok || got.Root != root {
			t.Errorf("%s root = %q ok=%v, want %q", id, got.Root, ok, root)
		}
	}
}

func TestStoreCodexIDsAreStoredAsGiven(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"thread-1#100", "thread-1#250"} {
		must(t, s.Upsert(spendstore.Record{
			ID: id, Harness: spendstore.HarnessCodex, At: base, Day: "2026-12-01",
			Root: "thread-1", Group: "One-off", Model: "gpt-5", Output: 5,
		}))
	}
	n, err := s.Count()
	must(t, err)
	if n != 2 {
		t.Fatalf("records = %d, want 2", n)
	}
	got, ok, err := s.Get("thread-1#250")
	must(t, err)
	if !ok || got.Model != "gpt-5" {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
}

func TestStoreUpsertMergesSubagentMark(t *testing.T) {
	const unknown, yes, no = spendstore.SubagentUnknown, spendstore.SubagentYes, spendstore.SubagentNo
	for _, c := range []struct {
		harness, first, second, want string
	}{
		{spendstore.HarnessClaude, unknown, yes, yes},
		{spendstore.HarnessClaude, yes, unknown, yes},
		{spendstore.HarnessClaude, yes, no, no},
		{spendstore.HarnessClaude, no, yes, no},
		{spendstore.HarnessClaude, no, unknown, no},
		{spendstore.HarnessCodex, unknown, no, no},
		{spendstore.HarnessCodex, yes, unknown, yes},
		{spendstore.HarnessCodex, no, yes, yes},
	} {
		s := newStore(t)
		r := claude("id", base, 1)
		r.Harness, r.Subagent = c.harness, c.first
		must(t, s.Upsert(r))
		r.Subagent = c.second // the mark is the only change
		must(t, s.Upsert(r))
		got, _, err := s.Get("id")
		must(t, err)
		if got.Subagent != c.want {
			t.Errorf("%s %q then %q = %q, want %q", c.harness, c.first, c.second, got.Subagent, c.want)
		}
	}
}

func TestStoreFillsCodexSubagentOnOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	db, err := sql.Open("sqlite", "file:"+path)
	must(t, err)
	_, err = db.Exec(`CREATE TABLE record (
		id TEXT PRIMARY KEY, harness TEXT NOT NULL, at INTEGER, day TEXT NOT NULL, root TEXT NOT NULL,
		project TEXT NOT NULL, grp TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '', model TEXT NOT NULL,
		input INTEGER NOT NULL, output INTEGER NOT NULL, cache_read INTEGER NOT NULL, cache_write INTEGER NOT NULL,
		prompt INTEGER NOT NULL, dollars REAL NOT NULL) WITHOUT ROWID;
		INSERT INTO record VALUES
		('th#100', 'codex', NULL, '2026-12-01', 'th', 'p', 'g', '', 'm', 1, 2, 0, 0, 0, 0),
		('kid#5', 'codex', NULL, '2026-12-01', 'th', 'p', 'g', '', 'm', 1, 2, 0, 0, 0, 0),
		('imported', 'codex', NULL, '2026-12-01', 'th', 'p', 'g', '', 'm', 1, 2, 0, 0, 0, 0),
		('req#1/msg', 'claude', NULL, '2026-12-01', 'th', 'p', 'g', '', '', 1, 2, 0, 0, 0, 0)`)
	must(t, err)
	must(t, db.Close())

	s := openAt(t, path)
	for id, want := range map[string]string{
		"th#100":    spendstore.SubagentNo,
		"kid#5":     spendstore.SubagentYes,
		"imported":  spendstore.SubagentUnknown,
		"req#1/msg": spendstore.SubagentUnknown,
	} {
		got, _, err := s.Get(id)
		must(t, err)
		if got.Subagent != want {
			t.Errorf("%s subagent = %q, want %q", id, got.Subagent, want)
		}
	}
}
