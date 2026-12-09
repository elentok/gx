package evolve

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/lspcalls"
)

var lspBase = time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

func lspRecord(i int, tool, sub, status string, ms int64) lspcalls.Record {
	return lspcalls.Record{
		Time: lspBase.Add(time.Duration(i) * time.Minute), Tool: tool, Subcommand: sub,
		Position: fmt.Sprintf("a.go:%d:1", i), DurationMS: ms, Status: status,
		FallbackRg: status != lspcalls.StatusOK, Cwd: "/repo", Commit: "abc", Epic: "proj:epic",
	}
}

func TestBuildLSPDigest_CountsTimingsAndAnomalies(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	// Another epic's call, and an old record with no epic: never counted.
	other := lspRecord(-10, "gopls", "references", lspcalls.StatusTimeout, 99_000)
	other.Epic = "proj:other"
	lspcalls.Append(state, other)
	old := lspRecord(-9, "gopls", "references", lspcalls.StatusTimeout, 99_000)
	old.Epic = ""
	lspcalls.Append(state, old)
	// gopls: 6 calls, 1 timeout, 2 empty, 1 error with a long message.
	for i, s := range []string{"ok", "ok", "timeout", "empty", "empty", "error"} {
		r := lspRecord(i, "gopls", "references", s, int64(1000*(i+1)))
		if s == "error" {
			r.Error = strings.Repeat("x", 200)
		}
		lspcalls.Append(state, r)
	}
	// tsc-lsp: one empty answer, under the minimum call count, so no rate anomaly.
	lspcalls.Append(state, lspRecord(10, "tsc-lsp", "textDocument/references", lspcalls.StatusEmpty, 200))

	d := buildLSPDigest(state, []string{"proj:epic"})
	if d.NotRead != "" || len(d.Rows) != 2 || d.Checkouts != 1 || d.Commits != 1 || d.NoEpic != 1 {
		t.Fatalf("digest = %+v", d)
	}
	g := d.Rows[0]
	if g.Tool != "gopls" || g.Calls != 6 || g.OK != 2 || g.Timeout != 1 || g.Empty != 2 || g.Error != 1 || g.FallbackRg != 4 ||
		g.P50MS != 3000 || g.P95MS != 6000 || g.MaxMS != 6000 {
		t.Errorf("gopls row = %+v", g)
	}
	if len(g.Slowest) != lspMaxSlowest || !strings.HasPrefix(g.Slowest[0], "a.go:5:1 6000ms error") {
		t.Errorf("slowest = %q", g.Slowest)
	}
	if len(g.Errors) != 1 || !strings.HasSuffix(g.Errors[0], " ...") || len(g.Errors[0]) > lspMaxErrorChars+20 {
		t.Errorf("errors = %q", g.Errors)
	}
	want := []string{
		"gopls references: 1 of 6 calls timed out",
		"gopls references: 2 of 6 calls returned nothing (over 20%)",
		"gopls references: 4 of 6 calls fell back to rg (over 20%)",
	}
	if strings.Join(d.Anomalies, "\n") != strings.Join(want, "\n") {
		t.Errorf("anomalies:\n%s\nwant:\n%s", strings.Join(d.Anomalies, "\n"), strings.Join(want, "\n"))
	}
}

func TestBuildLSPDigest_SlowP95IsAnAnomaly(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	lspcalls.Append(state, lspRecord(1, "tsc-lsp", "initialize", lspcalls.StatusOK, lspP95LimitMS+1))
	d := buildLSPDigest(state, []string{"proj:epic"})
	if len(d.Anomalies) != 1 || !strings.Contains(d.Anomalies[0], "tsc-lsp initialize: p95 10001ms is over 10000ms") {
		t.Errorf("anomalies = %q", d.Anomalies)
	}
}

func TestBuildLSPDigest_NotRead(t *testing.T) {
	t.Parallel()
	if d := buildLSPDigest("", []string{"proj:epic"}); d != nil {
		t.Errorf("no state dir: %+v", d)
	}
	if d := buildLSPDigest(t.TempDir(), []string{"proj:epic"}); !strings.HasPrefix(d.NotRead, "no log at ") {
		t.Errorf("missing log: %+v", d)
	}
	var out bytes.Buffer
	if err := printLSPDigest(&out, &LSPDigest{NotRead: "no log at /x"}); err != nil || out.String() != "\n### LSP calls\nNot read: lsp log (no log at /x)\n" {
		t.Errorf("print = %q, %v", out.String(), err)
	}
}

func TestEvolveInputs_PrintsTheLSPDigest(t *testing.T) {
	t.Parallel()
	f := inputsFixture(t)
	f.env.stateDir = t.TempDir()
	lspcalls.Append(f.env.stateDir, lspRecord(1, "gopls", "references", lspcalls.StatusTimeout, 8000))

	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\n### LSP calls\nlsp epics: proj:epic; 1 calls, 1 checkouts, 1 commits\n",
		"lsp: gopls references: 1 calls, ok 0, error 0, timeout 1, empty 0, fallback_rg 1, p50 8000ms, p95 8000ms, max 8000ms\n",
		"lsp anomaly: gopls references: 1 of 1 calls timed out\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}

	out.Reset()
	if err := runEvolveInputs(f.env, &out, "proj:epic", true); err != nil {
		t.Fatal(err)
	}
	var table InputsTable
	if err := json.Unmarshal(out.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	if table.LSP == nil || len(table.LSP.Rows) != 1 || len(table.LSP.Anomalies) != 1 {
		t.Errorf("json lsp = %+v", table.LSP)
	}
}

func TestLSPEpics_ASliceAddsItsDesign(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	for path, content := range map[string]string{
		"proj/project.json":       "{}",
		"proj/des/ticket.md":      "---\nkind: map\nstatus: open\n---\n\n# des\n",
		"proj/des-impl/ticket.md": "---\nstatus: open\n---\n\n# des-impl\n",
		"proj/plain/ticket.md":    "---\nstatus: open\n---\n\n# plain\n",
	} {
		full := filepath.Join(store, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := evolveEnv{storePath: store}
	for name, want := range map[string]string{
		"des-impl": "proj:des-impl,proj:des",
		"des":      "proj:des",
		"plain":    "proj:plain",
	} {
		if got := strings.Join(lspEpics(env, evolveTarget{project: "proj", name: name}), ","); got != want {
			t.Errorf("lspEpics(%s) = %s, want %s", name, got, want)
		}
	}
}
