package migrations

import (
	"os"
	"path/filepath"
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
	cache := &attributionCache{}
	first := cache.get(c)
	if len(first) != 1 {
		t.Fatalf("attributions = %d, want 1", len(first))
	}
	// A second call must not rebuild: with no roots it would return nothing.
	c.Roots = nil
	if again := cache.get(c); len(again) != 1 {
		t.Fatalf("second call rebuilt: %d attributions, want the cached 1", len(again))
	}
}
