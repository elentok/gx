package migrations

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tokenledger"
	"github.com/elentok/gx/transcript"
)

func appendTurn(t *testing.T, path, turn string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(turn); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func rootGroupOf(t *testing.T, s *spendstore.Store, root string) string {
	t.Helper()
	g, _, ok, err := s.RootGroup(root)
	if err != nil || !ok {
		t.Fatalf("root group of %s = %v, %v", root, ok, err)
	}
	return g
}

func TestWithCaches_FillsBothAndSharesThem(t *testing.T) {
	c := ClaudeCollect{}.withCaches()
	if c.run == nil || c.run.cache == nil {
		t.Fatalf("run = %+v, want one with a cache", c.run)
	}
	if d := c.withCaches(); d.run != c.run {
		t.Error("a second call replaced the run")
	}
}

func TestClaudeCollect_LateEvidenceRewritesGroup(t *testing.T) {
	env, _ := ledgerFixture(t)
	collectOnce(t, env, false)
	s := openSpend(t, env)
	want := rootGroupOf(t, s, "q1")
	if want == tokenledger.GroupOther {
		t.Fatalf("fixture launch group is Other")
	}
	if got := rootGroupOf(t, s, "loose"); got != tokenledger.GroupOther {
		t.Fatalf("loose group = %q, want Other before evidence", got)
	}
	testutil.WriteFile(t, env.Root, "queued/issues/02-b.md", "---\nid: \"02\"\nstatus: done\ntype: implement\nsession_ids: [loose]\n---\nBody.\n")
	path := claudeTranscriptPath(t, env, "loose")
	appendTurn(t, path, ledgerTurn("2026-01-02T18:00:00Z", 700, 7))
	collectOnce(t, env, false)
	if got := rootGroupOf(t, s, "loose"); got != want {
		t.Fatalf("loose group = %q, want %q", got, want)
	}
	if r, ok, err := s.Get("req_2026-01-01T12:00:00Z_500/msg_2026-01-01T12:00:00Z_500"); err != nil || !ok || r.Group != want || r.Reason != "" {
		t.Fatalf("old record = %+v, %v, %v; want group %q and no reason", r, ok, err, want)
	}
	if n, err := s.RewriteGroup("loose", want); err != nil || n != 0 {
		t.Fatalf("rewrite = %d, %v; want every record of loose in %q", n, err, want)
	}
	appendTurn(t, path, ledgerTurn("2026-01-02T19:00:00Z", 800, 8))
	collectOnce(t, env, false)
	if got := rootGroupOf(t, s, "loose"); got != want {
		t.Fatalf("loose group after repeat = %q, want %q", got, want)
	}
	if n, err := s.RewriteGroup("loose", want); err != nil || n != 0 {
		t.Fatalf("repeat rewrite = %d, %v; want 0", n, err)
	}
}

func TestClaudeCollect_LateEvidenceKeepsOtherGroups(t *testing.T) {
	env, _ := ledgerFixture(t)
	collectOnce(t, env, false)
	s := openSpend(t, env)
	if _, err := s.RewriteGroup("q1", "Moved"); err != nil {
		t.Fatal(err)
	}
	appendTurn(t, claudeTranscriptPath(t, env, "q1"), ledgerTurn("2026-01-02T18:00:00Z", 3000, 30))
	// An opening names a group, but only a launch rewrites a stored Other.
	loose := claudeTranscriptPath(t, env, "loose")
	opening := `{"type":"user",` + userLine(skills.JudgeSignature+"\nsubmit_result tool.") + "}\n"
	appendTurn(t, loose, opening+ledgerTurn("2026-01-02T18:00:00Z", 700, 7))
	collectOnce(t, env, false)
	if got := rootGroupOf(t, s, "q1"); got != "Moved" {
		t.Fatalf("q1 group = %q, want Moved", got)
	}
	if got := rootGroupOf(t, s, "loose"); got != tokenledger.GroupOther {
		t.Fatalf("loose group = %q, want Other: an opening is not launch evidence", got)
	}
}

func collectOnce(t *testing.T, env Env, full bool) ClaudeCollectResult {
	t.Helper()
	if err := os.MkdirAll(env.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := CollectClaude(ClaudeCollect{
		Dirs: env.Dirs, Roots: []string{env.Root}, StateDir: env.StateDir,
		Now: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), Interval: time.Hour, Full: full,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func openSpend(t *testing.T, env Env) *spendstore.Store {
	t.Helper()
	s, err := spendstore.Open(filepath.Join(env.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func windowRecords(t *testing.T, s *spendstore.Store, from, to string) int64 {
	t.Helper()
	f, _ := time.Parse(time.RFC3339, from)
	e, _ := time.Parse(time.RFC3339, to)
	sums, err := s.SumWindow(spendstore.HarnessClaude, f, e)
	if err != nil {
		t.Fatal(err)
	}
	var n int64
	for _, g := range sums {
		n += g.Records
	}
	return n
}

func claudeTranscriptPath(t *testing.T, env Env, session string) string {
	t.Helper()
	home, err := env.Dirs.Home()
	if err != nil {
		t.Fatal(err)
	}
	return transcript.PathIn(home, "/work/"+session, session)
}

func TestClaudeCollect_StoresEachResponseOnceAtItsTime(t *testing.T) {
	env, _ := ledgerFixture(t)
	collectOnce(t, env, false)
	collectOnce(t, env, true)
	s := openSpend(t, env)
	// q1 has one response on each day, "loose" one on the first day.
	if n := windowRecords(t, s, "2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z"); n != 2 {
		t.Fatalf("first day records = %d, want 2", n)
	}
	if n := windowRecords(t, s, "2026-01-02T00:00:00Z", "2026-01-03T00:00:00Z"); n != 1 {
		t.Fatalf("second day records = %d, want 1", n)
	}
}

func TestClaudeCollect_ReadsOnlyChangedFiles(t *testing.T) {
	env, _ := ledgerFixture(t)
	if res := collectOnce(t, env, false); res.FilesRead != 2 {
		t.Fatalf("first tick read %d files, want 2", res.FilesRead)
	}
	if res := collectOnce(t, env, false); res.FilesRead != 0 {
		t.Fatalf("idle tick read %d files, want 0", res.FilesRead)
	}
	path := claudeTranscriptPath(t, env, "q1")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(ledgerTurn("2026-01-02T18:00:00Z", 3000, 30)); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if res := collectOnce(t, env, false); res.FilesRead != 1 {
		t.Fatalf("changed tick read %d files, want 1", res.FilesRead)
	}
	s := openSpend(t, env)
	if n, _ := s.Count(); n != 4 {
		t.Fatalf("records = %d, want 4", n)
	}
	if n := windowRecords(t, s, "2026-01-02T12:00:01Z", "2026-01-03T00:00:00Z"); n != 1 {
		t.Fatalf("new response in window = %d, want 1", n)
	}
}

func TestCollectClaude_ReadsOnlyAppendedLines(t *testing.T) {
	env, _ := ledgerFixture(t)
	if err := os.MkdirAll(env.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := claudeTranscriptPath(t, env, "loose")
	read := map[string]int64{}
	now := time.Date(2026, 1, 1, 23, 0, 0, 0, time.Local)
	// tick collects at now+after and returns where the read of loose started,
	// -1 when it was not read.
	tick := func(after time.Duration) int64 {
		t.Helper()
		now = now.Add(after)
		clear(read)
		_, err := CollectClaude(ClaudeCollect{
			Dirs: env.Dirs, Roots: []string{env.Root}, StateDir: env.StateDir,
			Now: now, Interval: 24 * time.Hour,
			OnRead: func(p string, from int64) { read[p] = from },
		})
		if err != nil {
			t.Fatal(err)
		}
		if from, ok := read[path]; ok {
			return from
		}
		return -1
	}
	size := func() int64 {
		t.Helper()
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Size()
	}
	wantFrom := func(step string, got, want int64) {
		t.Helper()
		if got != want {
			t.Errorf("%s: read from %d, want %d", step, got, want)
		}
	}
	line := func(ts, id string, out int) string {
		return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req_%s","message":{"id":"msg_%s","model":"claude-sonnet-4-5","usage":{"input_tokens":10,"output_tokens":%d}}}`+"\n", ts, id, id, out)
	}

	appendTurn(t, path, line("2026-01-01T13:00:00Z", "a", 5))
	wantFrom("first read", tick(0), 0)

	// A later copy of response a, and b still without its newline.
	offset := size()
	b := line("2026-01-01T14:00:00Z", "b", 7)
	appendTurn(t, path, line("2026-01-01T13:00:01Z", "a", 50)+strings.TrimSuffix(b, "\n"))
	wantFrom("after an append", tick(time.Minute), offset)

	// c is torn in the middle.
	offset = size() - int64(len(b)-1)
	c := line("2026-01-01T15:00:00Z", "c", 9)
	appendTurn(t, path, "\n"+c[:40])
	wantFrom("after an unterminated line", tick(time.Minute), offset)
	offset = size() - 40
	appendTurn(t, path, c[40:])
	wantFrom("after a torn line", tick(time.Minute), offset)

	full := env
	full.StateDir = filepath.Join(t.TempDir(), "full")
	collectOnce(t, full, true)
	got, want := openSpend(t, env), openSpend(t, full)
	for _, id := range []string{"a", "b", "c"} {
		key := "req_" + id + "/msg_" + id
		g, _, err := got.Get(key)
		if err != nil {
			t.Fatal(err)
		}
		if w, ok, err := want.Get(key); err != nil || !ok || g != w {
			t.Errorf("record %s = %+v, want the full read's %+v (%v, %v)", id, g, w, ok, err)
		}
	}
	gotN, err := got.Count()
	if err != nil {
		t.Fatal(err)
	}
	if wantN, err := want.Count(); err != nil || gotN != wantN {
		t.Errorf("records = %d, want %d (%v)", gotN, wantN, err)
	}

	// A response without ids makes its day incomplete, and is read once. The
	// last tick observes the rest of that day.
	appendTurn(t, path, `{"type":"assistant","timestamp":"2026-01-02T12:00:00Z","message":{"usage":{"input_tokens":1,"output_tokens":1}}}`+"\n")
	tick(time.Hour)
	offset = size()
	appendTurn(t, path, line("2026-01-02T13:00:00Z", "d", 3))
	wantFrom("after a response without ids", tick(24*time.Hour), offset)
	if state, _, err := got.Coverage(spendstore.HarnessClaude, "2026-01-02"); err != nil || state != spendstore.CoveragePartial {
		t.Errorf("coverage = %q, %v; want partial", state, err)
	}

	// A launch recorded late moves the session, even when no response follows.
	testutil.WriteFile(t, env.Root, "queued/issues/02-b.md", "---\nid: \"02\"\nstatus: done\ntype: implement\nsession_ids: [loose]\n---\nBody.\n")
	offset = size()
	appendTurn(t, path, `{"type":"user",`+userLine("thanks")+"}\n")
	wantFrom("after a line without usage", tick(time.Minute), offset)
	if g := rootGroupOf(t, got, "loose"); g == tokenledger.GroupOther {
		t.Errorf("loose group = %q, want the launch's", g)
	}

	// A row an older build wrote has no offset.
	if err := got.SetProgress(path, spendstore.FileProgress{Size: 1}); err != nil {
		t.Fatal(err)
	}
	wantFrom("without a stored offset", tick(time.Minute), 0)

	// Longer than before, with no line ending before the stored offset.
	long := strings.Repeat("x", int(size())) + "x\n"
	if err := os.WriteFile(path, []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	wantFrom("a rewritten file", tick(time.Minute), 0)

	if err := os.WriteFile(path, []byte(line("2026-01-02T14:00:00Z", "e", 4)), 0o644); err != nil {
		t.Fatal(err)
	}
	wantFrom("a truncated file", tick(time.Minute), 0)
	if _, ok, err := got.Get("req_e/msg_e"); err != nil || !ok {
		t.Errorf("record e = %v, %v; want it stored", ok, err)
	}
}

func TestClaudeCollect_RecoveryIsIdempotentAndKeepsPrunedRecords(t *testing.T) {
	env, _ := ledgerFixture(t)
	collectOnce(t, env, true)
	collectOnce(t, env, true)
	s := openSpend(t, env)
	if n, _ := s.Count(); n != 3 {
		t.Fatalf("records after two recoveries = %d, want 3", n)
	}
	if err := os.Remove(claudeTranscriptPath(t, env, "loose")); err != nil {
		t.Fatal(err)
	}
	collectOnce(t, env, true)
	if n, _ := s.Count(); n != 3 {
		t.Fatalf("records after pruning = %d, want 3", n)
	}
}

func TestClaudeCollect_GroupPersistsAcrossRestart(t *testing.T) {
	env, _ := ledgerFixture(t)
	collectOnce(t, env, false)
	s := openSpend(t, env)
	if n, err := s.RewriteGroup("q1", "Moved"); err != nil || n != 2 {
		t.Fatalf("rewrite = %d, %v", n, err)
	}
	path := claudeTranscriptPath(t, env, "q1")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(ledgerTurn("2026-01-02T18:00:00Z", 3000, 30)); err != nil {
		t.Fatal(err)
	}
	f.Close()
	collectOnce(t, env, false)
	sums, err := s.SumWindow(spendstore.HarnessClaude, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range sums {
		if g.Group == "Moved" && g.Records == 3 {
			return
		}
	}
	t.Fatalf("sums = %+v, want 3 records in Moved", sums)
}

func TestClaudeCollect_TwoCopiesKeepEarlierTimeAndLargerOutput(t *testing.T) {
	env, _ := ledgerFixture(t)
	early := `{"type":"assistant","timestamp":"2026-01-01T09:00:00Z","requestId":"req_x","message":{"id":"msg_x","model":"claude-sonnet-4-5","usage":{"input_tokens":10,"output_tokens":5}}}` + "\n"
	late := `{"type":"assistant","timestamp":"2026-01-01T10:00:00Z","requestId":"req_x","message":{"id":"msg_x","model":"claude-sonnet-4-5","usage":{"input_tokens":10,"output_tokens":50}}}` + "\n"
	for session, line := range map[string]string{"copy-a": early, "copy-b": late} {
		path := claudeTranscriptPath(t, env, session)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	collectOnce(t, env, false)
	r, ok, err := openSpend(t, env).Get("req_x/msg_x")
	if err != nil || !ok {
		t.Fatalf("get = %v, %v", ok, err)
	}
	if !r.At.Equal(time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)) || r.Output != 50 {
		t.Fatalf("record = at %v output %d, want 09:00 and 50", r.At, r.Output)
	}
	if r.Model != "claude-sonnet-4-5" {
		t.Errorf("model = %q, want claude-sonnet-4-5", r.Model)
	}
}

func TestChangedClaudeFiles_SinceSkipsOldTranscripts(t *testing.T) {
	env, _ := ledgerFixture(t)
	old := time.Now().AddDate(0, 0, -200)
	if err := os.Chtimes(claudeTranscriptPath(t, env, "loose"), old, old); err != nil {
		t.Fatal(err)
	}
	home, err := env.Dirs.Home()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(env.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spend := openSpend(t, env)
	c := ClaudeCollect{Dirs: env.Dirs, Roots: []string{env.Root}, StateDir: env.StateDir}
	all, err := changedClaudeFiles(c, home, spend)
	if err != nil || len(all) != 2 {
		t.Fatalf("without Since: %d files, err %v, want 2", len(all), err)
	}
	c.Since = time.Now().AddDate(0, 0, -spendBackfillDays)
	recent, err := changedClaudeFiles(c, home, spend)
	if err != nil || len(recent) != 1 {
		t.Fatalf("with Since: %d files, err %v, want 1", len(recent), err)
	}
}

func TestAttributionCache_BuildsOnce(t *testing.T) {
	env, _ := ledgerFixture(t)
	c := ClaudeCollect{Dirs: env.Dirs, Roots: []string{env.Root}}
	run := newEvidenceRun(nil)
	first := run.attributions(c)
	if len(first) != 1 {
		t.Fatalf("attributions = %d, want 1", len(first))
	}
	// A second call must not rebuild: with no roots it would return nothing.
	c.Roots = nil
	if again := run.attributions(c); len(again) != 1 {
		t.Fatalf("second call rebuilt: %d attributions, want the cached 1", len(again))
	}
}

func TestCollectClaude_ReusesEvidenceUntilAnInputChanges(t *testing.T) {
	env, _ := ledgerFixture(t)
	if err := os.MkdirAll(env.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	builds := map[string]int{}
	cache := &EvidenceCache{OnBuild: func(kind string) { builds[kind]++ }}
	collect := func() {
		t.Helper()
		_, err := CollectClaude(ClaudeCollect{
			Dirs: env.Dirs, Roots: []string{env.Root}, StateDir: env.StateDir, Cache: cache,
			Now: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), Interval: time.Hour,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	collect()
	loose := claudeTranscriptPath(t, env, "loose")
	appendTurn(t, loose, ledgerTurn("2026-01-02T18:00:00Z", 700, 7))
	collect()
	if builds["attribution"] != 1 || builds["slices"] != 1 {
		t.Fatalf("builds after a grown Other transcript = %v, want one of each", builds)
	}

	testutil.WriteFile(t, env.Root, "queued/issues/02-b.md", "---\nid: \"02\"\nstatus: done\ntype: implement\nsession_ids: [loose]\n---\nBody.\n")
	appendTurn(t, loose, ledgerTurn("2026-01-02T19:00:00Z", 800, 8))
	collect()
	s := openSpend(t, env)
	if builds["attribution"] != 2 || rootGroupOf(t, s, "loose") == tokenledger.GroupOther {
		t.Fatalf("builds = %v, loose group = %q, want a rebuild that moves it", builds, rootGroupOf(t, s, "loose"))
	}

	opening := `{"type":"user",` + userLine(skills.JudgeSignature+"\nsubmit_result tool.") + "}\n"
	fresh := filepath.Join(filepath.Dir(loose), "fresh.jsonl")
	if err := os.WriteFile(fresh, []byte(opening+ledgerTurn("2026-01-02T20:00:00Z", 900, 9)), 0o644); err != nil {
		t.Fatal(err)
	}
	collect()
	if got := rootGroupOf(t, s, "fresh"); builds["attribution"] != 2 || got != tokenledger.GroupJudge {
		t.Fatalf("builds = %v, fresh group = %q, want the cache kept and %q", builds, got, tokenledger.GroupJudge)
	}
}

// writeResponse appends one response named id to the main transcript of
// session, or to a subagent transcript under it.
func writeResponse(t *testing.T, env Env, session, id string, child bool) {
	t.Helper()
	path := claudeTranscriptPath(t, env, session)
	if child {
		path = filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents", "agent-a.jsonl")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	line := `{"type":"assistant","timestamp":"2026-01-01T09:00:00Z","requestId":"req_` + id + `","message":{"id":"msg_` + id + `","model":"claude-sonnet-4-5","usage":{"input_tokens":10,"output_tokens":5}}}`
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

func subagentMark(t *testing.T, s *spendstore.Store, id string) string {
	t.Helper()
	r, ok, err := s.Get("req_" + id + "/msg_" + id)
	if err != nil || !ok {
		t.Fatalf("get %s = %v, %v", id, ok, err)
	}
	return r.Subagent
}

func TestClaudeCollect_MarksSubagentResponses(t *testing.T) {
	env, _ := ledgerFixture(t)
	writeResponse(t, env, "s", "childonly", true)
	writeResponse(t, env, "s", "both", true)
	writeResponse(t, env, "s", "both", false)
	writeResponse(t, env, "s", "childfirst", true)
	writeResponse(t, env, "s", "mainfirst", false)
	collectOnce(t, env, false)
	writeResponse(t, env, "s", "childfirst", false)
	writeResponse(t, env, "s", "mainfirst", true)
	collectOnce(t, env, false)

	s := openSpend(t, env)
	for id, want := range map[string]string{
		"childonly":  spendstore.SubagentYes,
		"both":       spendstore.SubagentNo,
		"childfirst": spendstore.SubagentNo,
		"mainfirst":  spendstore.SubagentNo,
	} {
		if got := subagentMark(t, s, id); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}

func TestClaudeCollect_FullReadMarksUnknownRecords(t *testing.T) {
	env, _ := ledgerFixture(t)
	writeResponse(t, env, "s", "kept", true)
	collectOnce(t, env, false)
	s := openSpend(t, env)
	for _, id := range []string{"late", "pruned"} {
		err := s.Upsert(spendstore.Record{ID: "req_" + id + "/msg_" + id, Harness: spendstore.HarnessClaude, Day: "2026-01-01"})
		if err != nil {
			t.Fatal(err)
		}
	}
	writeResponse(t, env, "s", "late", true)
	collectOnce(t, env, true)

	if got := subagentMark(t, s, "late"); got != spendstore.SubagentYes {
		t.Errorf("late = %q, want yes", got)
	}
	if got := subagentMark(t, s, "pruned"); got != spendstore.SubagentUnknown {
		t.Errorf("pruned = %q, want unknown", got)
	}
}
