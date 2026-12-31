package spendcollect_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
)

var t0 = time.Date(2026, 3, 6, 10, 0, 0, 0, time.UTC)

func stamp(d time.Duration) string { return t0.Add(d).Format(time.RFC3339Nano) }

func metaLine(id, parent string, spawnSource bool) string {
	extra := ""
	switch {
	case parent != "" && spawnSource:
		extra = fmt.Sprintf(`,"source":{"subagent":{"thread_spawn":{"parent_thread_id":%q}}}`, parent)
	case parent != "":
		extra = fmt.Sprintf(`,"parent_thread_id":%q`, parent)
	}
	return fmt.Sprintf(`{"timestamp":%q,"type":"session_meta","payload":{"id":%q,"cwd":"/work"%s}}`, stamp(0), id, extra)
}

func turn(model string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"turn_context","payload":{"model":%q}}`, stamp(0), model)
}

// tc is a token_count line: cumulative input/output and the last request's.
func tc(at time.Duration, input, output, lastIn, lastOut int64) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{`+
		`"total_token_usage":{"input_tokens":%d,"cached_input_tokens":0,"cache_write_input_tokens":0,"output_tokens":%d,"total_tokens":%d},`+
		`"last_token_usage":{"input_tokens":%d,"cached_input_tokens":0,"cache_write_input_tokens":0,"output_tokens":%d,"total_tokens":%d}}}}`,
		stamp(at), input, output, input+output, lastIn, lastOut, lastIn+lastOut)
}

type fixture struct {
	t    *testing.T
	home string
	st   *spendstore.Store
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(t.TempDir(), spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &fixture{t: t, home: t.TempDir(), st: st}
}

func (f *fixture) write(rel string, lines ...string) string {
	f.t.Helper()
	p := filepath.Join(f.home, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	body := []byte(strings.Join(lines, "\n") + "\n")
	if strings.HasSuffix(rel, ".zst") {
		enc, err := zstd.NewWriter(nil)
		if err != nil {
			f.t.Fatal(err)
		}
		body = enc.EncodeAll(body, nil)
	}
	if err := os.WriteFile(p, body, 0o644); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fixture) fill() { f.fillWith(nil) }

func (f *fixture) fillWith(groups map[string]string) {
	f.t.Helper()
	f.fillProjects(groups, spendcollect.ProjectEvidence{})
}

func (f *fixture) fillProjects(groups map[string]string, projects spendcollect.ProjectEvidence) {
	f.t.Helper()
	if err := spendcollect.FillCodex(f.home, f.st, time.UTC, groups, projects); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) count() int {
	f.t.Helper()
	n, err := f.st.Count()
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fixture) get(id string) spendstore.Record {
	f.t.Helper()
	r, ok, err := f.st.Get(id)
	if err != nil || !ok {
		f.t.Fatalf("record %q: found=%v err=%v", id, ok, err)
	}
	return r
}

func TestFillCodexOneRecordPerGrowingLine(t *testing.T) {
	f := newFixture(t)
	f.write("sessions/2026/03/06/rollout-a.jsonl",
		metaLine("a", "", false), turn("gpt-5.5"),
		tc(time.Second, 1000, 100, 1000, 100),
		tc(2*time.Second, 1000, 100, 0, 0), // nothing grew
		turn("codex-auto-review"),
		tc(3*time.Second, 1500, 120, 500, 20),
		tc(4*time.Second, 400, 50, 0, 0), // a drop clips to zero, nothing grew
	)
	f.fill()
	if got := f.count(); got != 2 {
		t.Fatalf("records = %d, want 2", got)
	}
	first := f.get("a#1100")
	want := metrics.CodexRequestCost(codexsession.Request{Model: "gpt-5.5", Prompt: 1000, Input: 1000, Output: 100})
	if first.Dollars != want || first.Model != "gpt-5.5" || first.Group != "Other" || first.Day != "2026-03-06" {
		t.Errorf("first = %+v, want dollars %v", first, want)
	}
	second := f.get("a#1620")
	sol := metrics.CodexRequestCost(codexsession.Request{Model: "gpt-6.2-sol", Prompt: 500, Input: 500, Output: 20})
	if second.Dollars != sol || second.Input != 500 {
		t.Errorf("auto-review = %+v, want sol dollars %v", second, sol)
	}
}

func TestFillCodexReplayRule(t *testing.T) {
	f := newFixture(t)
	f.write("sessions/p.jsonl",
		metaLine("p", "", false), turn("gpt-5.5"),
		tc(time.Second, 1000, 100, 1000, 100),
		tc(2*time.Second, 2000, 200, 1000, 100),
	)
	// The child's first two rows copy the parent's, stamped under 1 s after
	// its first line. Its third row equals a parent row but comes 1 s later.
	f.write("sessions/c.jsonl",
		metaLine("c", "p", false), turn("gpt-5.5"),
		tc(100*time.Millisecond, 1000, 100, 1000, 100),
		tc(200*time.Millisecond, 2000, 200, 1000, 100),
		tc(3*time.Second, 3000, 300, 1000, 100),
		tc(4*time.Second, 2000, 200, 1000, 100), // equal to a parent row, 4 s in: counted as a drop, no growth
	)
	// Parent named only under the spawn source.
	f.write("sessions/s.jsonl",
		metaLine("s", "p", true), turn("gpt-5.5"),
		tc(100*time.Millisecond, 1000, 100, 1000, 100),
		tc(time.Second, 2000, 200, 1000, 100),
	)
	f.fill()
	if got := f.count(); got != 2+1+1 {
		t.Fatalf("records = %d, want 4 (p:2, c:1, s:1)", got)
	}
	if c := f.get("c#3300"); c.Input != 1000 || c.Root != "p" {
		t.Errorf("c row = %+v, want input 1000 from the replay baseline and root p", c)
	}
	// s: the first row is a replay, the second (exactly 1 s) is real.
	if s := f.get("s#2200"); s.Input != 1000 {
		t.Errorf("s row = %+v, want input 1000", s)
	}
}

func TestFillCodexFiles(t *testing.T) {
	f := newFixture(t)
	lines := []string{metaLine("a", "", false), turn("gpt-5.5"), tc(time.Second, 1000, 100, 1000, 100)}
	f.write("sessions/a.jsonl", lines...)
	f.write("archived_sessions/a.jsonl.zst", lines...)
	f.write("archived_sessions/z.jsonl.zst", metaLine("z", "", false), turn("gpt-5.5"), tc(time.Second, 10, 1, 10, 1))
	f.fill()
	if got := f.count(); got != 2 {
		t.Fatalf("records = %d, want 2", got)
	}
	f.get("z#11")

	// The plain rollout moves to .jsonl.zst.
	moved := f.write("archived_sessions/m.jsonl", metaLine("m", "", false), turn("gpt-5.5"), tc(time.Second, 5, 5, 5, 5))
	f.fill()
	before := f.count()
	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	f.write("archived_sessions/m.jsonl.zst", metaLine("m", "", false), turn("gpt-5.5"), tc(time.Second, 5, 5, 5, 5))
	f.fill()
	if got := f.count(); got != before {
		t.Errorf("records after move = %d, want %d", got, before)
	}
}

func TestFillCodexIsIdempotentAndResumable(t *testing.T) {
	f := newFixture(t)
	a := f.write("sessions/a.jsonl", metaLine("a", "", false), turn("gpt-5.5"), tc(time.Second, 1000, 100, 1000, 100))
	f.write("sessions/b.jsonl", metaLine("b", "", false), turn("gpt-5.5"), tc(time.Second, 10, 1, 10, 1))
	f.fill()
	if f.count() != 2 {
		t.Fatalf("records = %d, want 2", f.count())
	}
	b := f.get("b#11")
	f.fill()
	if f.count() != 2 || f.get("b#11") != b {
		t.Fatal("a second run changed the store")
	}

	prog, ok, _ := f.st.Progress(a)
	if !ok || prog.Size == 0 {
		t.Fatalf("no progress for a: %+v", prog)
	}
	fh, err := os.OpenFile(a, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(fh, tc(5*time.Second, 1800, 150, 800, 50))
	fh.Close()
	f.fill()
	if f.count() != 3 {
		t.Fatalf("records = %d, want 3", f.count())
	}
	if got := f.get("a#1950"); got.Input != 800 {
		t.Errorf("new request = %+v, want input 800", got)
	}
}

func TestFillCodexMarksSubagentThreads(t *testing.T) {
	f := newFixture(t)
	f.write("sessions/r.jsonl", metaLine("r", "", false), turn("gpt-5.5"), tc(time.Second, 1000, 100, 1000, 100))
	f.write("sessions/k.jsonl", metaLine("k", "r", true), turn("gpt-5.5"), tc(2*time.Second, 500, 50, 500, 50))
	f.fill()
	if got := f.get("r#1100").Subagent; got != spendstore.SubagentNo {
		t.Errorf("root row = %q, want no", got)
	}
	if got := f.get("k#550").Subagent; got != spendstore.SubagentYes {
		t.Errorf("child row = %q, want yes", got)
	}
}
