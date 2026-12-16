package brief

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repeatBlock is a line-reporter failure block; an empty rel omits `Error Context:`.
func repeatBlock(n int, errLine, rel string, line int) string {
	s := fmt.Sprintf("  %d) [chromium] › a.e2e.ts:3:1 › 1. T ──────────\n\n    Error: %s\n\n    Call log:\n      - waiting\n\n    > %d |   await x\n        at /w/a.e2e.ts:%d:40\n\n", n, errLine, line, line)
	if rel != "" {
		s += "    Error Context: " + rel + "\n\n"
	}
	return s + "\n"
}

// repeatReport writes a context file and a JSON result per name for "1. T".
func repeatReport(t *testing.T, names ...string) (string, []string) {
	dir := t.TempDir()
	var results, paths []string
	for _, n := range names {
		md := filepath.Join(dir, "test-results", n, "error-context.md")
		if err := os.MkdirAll(filepath.Dir(md), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(md, []byte("- alert: "+n), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, md)
		results = append(results, fmt.Sprintf(`{"duration":1,"attachments":[{"name":"error-context","path":%q}]}`, md))
	}
	path := filepath.Join(dir, "report.json")
	if err := os.WriteFile(path, []byte(`{"suites":[{"specs":[{"title":"1. T","file":"a.e2e.ts","line":3,"tests":[{"results":[`+strings.Join(results, ",")+`]}]}]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, paths
}

func repeatOutcome(out, report string) string {
	o := Playwright{}.Parse([]byte(out), 1)
	o.Contexts, o.PathContexts = Playwright{}.ReadContexts(report)
	o.Refs = Playwright{}.ReadRefs(report)
	return runReport(o, 1, "--snapshot")
}

func TestPlaywrightRepeat_EachBlockShowsItsOwnContext(t *testing.T) {
	t.Parallel()
	report, paths := repeatReport(t, "T-chromium-repeat10", "T-chromium-repeat14")
	got := repeatOutcome("Running 2 tests using 2 workers\n"+
		repeatBlock(1, "first failure", "test-results/T-chromium-repeat14/error-context.md", 5)+
		repeatBlock(2, "second failure", "test-results/T-chromium-repeat10/error-context.md", 9)+
		"  2 failed\n", report)
	for _, w := range []string{
		"first failure", "  error-context: " + paths[1] + "\n  snapshot for 1. T:\n    - alert: T-chromium-repeat14\n",
		"second failure", "  error-context: " + paths[0] + "\n  snapshot for 1. T:\n    - alert: T-chromium-repeat10\n",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("report lacks %q:\n%s", w, got)
		}
	}
}

func TestPlaywrightRepeat_IdenticalFailuresStayOneBlockWithTheFirstContext(t *testing.T) {
	t.Parallel()
	report, paths := repeatReport(t, "T-chromium", "T-chromium-repeat1")
	got := repeatOutcome("Running 2 tests using 2 workers\n"+
		repeatBlock(1, "same", "test-results/T-chromium-repeat1/error-context.md", 5)+
		repeatBlock(2, "same", "test-results/T-chromium/error-context.md", 5)+"  2 failed\n", report)
	if strings.Count(got, "1. T (x2)") != 1 || strings.Count(got, "error-context:") != 1 ||
		!strings.Contains(got, "  error-context: "+paths[1]+"\n  snapshot for 1. T:\n    - alert: T-chromium-repeat1\n") {
		t.Errorf("want one (x2) block with the first block's context:\n%s", got)
	}
}

func TestPlaywrightRepeat_ABlockWithNoPathAmongSeveralContextsShowsNone(t *testing.T) {
	t.Parallel()
	report, _ := repeatReport(t, "T-chromium", "T-chromium-repeat1")
	got := repeatOutcome("Running 2 tests using 2 workers\n"+repeatBlock(1, "no path", "", 5)+"  1 failed\n", report)
	if strings.Contains(got, "error-context:") || strings.Contains(got, "snapshot for") || !strings.Contains(got, "  failed at: a.e2e.ts:5\n") {
		t.Errorf("an unpaired failure must print the failed at line and no context:\n%s", got)
	}
}
