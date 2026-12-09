package evolve

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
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
		FallbackRg: status != lspcalls.StatusOK, Cwd: "/repo", Commit: "abc",
	}
}

func TestBuildLSPDigest_CountsTimingsAndAnomalies(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	// Outside the window: never counted.
	lspcalls.Append(state, lspRecord(-10, "gopls", "references", lspcalls.StatusTimeout, 99_000))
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

	d := buildLSPDigest(state, lspBase, lspBase.Add(time.Hour), time.Time{})
	if d.NotRead != "" || len(d.Rows) != 2 || d.Checkouts != 1 || d.Commits != 1 {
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
	d := buildLSPDigest(state, lspBase, time.Time{}, lspBase.Add(time.Hour))
	if len(d.Anomalies) != 1 || !strings.Contains(d.Anomalies[0], "tsc-lsp initialize: p95 10001ms is over 10000ms") {
		t.Errorf("anomalies = %q", d.Anomalies)
	}
	if !d.To.Equal(lspBase.Add(time.Hour)) {
		t.Errorf("an open epic's window ends now, got %v", d.To)
	}
}

func TestBuildLSPDigest_NotRead(t *testing.T) {
	t.Parallel()
	if d := buildLSPDigest("", lspBase, time.Time{}, lspBase); d != nil {
		t.Errorf("no state dir: %+v", d)
	}
	state := t.TempDir()
	if d := buildLSPDigest(state, lspBase, time.Time{}, lspBase); !strings.HasPrefix(d.NotRead, "no log at ") {
		t.Errorf("missing log: %+v", d)
	}
	if d := buildLSPDigest(state, time.Time{}, time.Time{}, lspBase); !strings.Contains(d.NotRead, "no created_at") {
		t.Errorf("no window: %+v", d)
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
	ticket := f.epic + "/ticket.md"
	body, err := os.ReadFile(ticket)
	if err != nil {
		t.Fatal(err)
	}
	withWindow := strings.Replace(string(body), "status: open\n", "status: open\ncreated_at: 2026-03-01T08:00:00Z\n", 1)
	if err := os.WriteFile(ticket, []byte(withWindow), 0o644); err != nil {
		t.Fatal(err)
	}
	lspcalls.Append(f.env.stateDir, lspRecord(1, "gopls", "references", lspcalls.StatusTimeout, 8000))

	var out bytes.Buffer
	if err := runEvolveInputs(f.env, &out, "proj:epic", false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\n### LSP calls\nlsp window: 2026-03-01T08:00:00Z to 2026-03-04T05:06:00Z, 1 calls, 1 checkouts, 1 commits\n",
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
