package brief

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/cmd/cmdtest"
)

// goLog writes a go-test -json log and an index that names it as the latest
// failed go-test run, behind a newer failed run of another tool.
func goLog(t *testing.T, events ...map[string]any) (repo, log string) {
	t.Helper()
	log = filepath.Join(t.TempDir(), "run-go-test.log")
	var lines []any
	for _, e := range events {
		lines = append(lines, e)
	}
	writeLines(t, log, lines...)
	repo = indexOf(t)
	data := filepath.Join(cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME"), "gx")
	writeLines(t, filepath.Join(data, "brief", "index.jsonl"),
		brief.IndexEntry{Tool: "go-test", Exit: 1, Log: log},
		brief.IndexEntry{Tool: "biome", Exit: 1, Log: "/nope"})
	return repo, log
}

func output(test, text string) map[string]any {
	return map[string]any{"Action": "output", "Package": "p", "Test": test, "Output": text}
}

func TestBrief_LogGrepPrintsDecodedLinesWithTheirTest(t *testing.T) {
	t.Parallel()
	repo, log := goLog(t,
		output("TestA", "    a_test.go:1: got \"x\"\n    a_test.go:2: other\n"),
		output("TestB", "half a "),
		output("TestA", "    a_test.go:3: got y\n"),
		output("TestB", "line, got z\n"),
	)

	out, code := runBriefCmd(t, repo, "log", "--grep", "got")
	want := "p.TestA:     a_test.go:1: got \"x\"\n" +
		"p.TestA:     a_test.go:3: got y\n" +
		"p.TestB: half a line, got z\n" + log
	if code != 0 || strings.TrimRight(out, "\n") != want {
		t.Errorf("exit = %d, out:\n%q\nwant:\n%q", code, out, want)
	}

	out, code = runBriefCmd(t, repo, "log", "--grep", "absent", log)
	if code != 1 || !strings.Contains(out, "no matches") || lastLine(out) != log {
		t.Errorf("no match: exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_LogGrepRegexpFlag(t *testing.T) {
	t.Parallel()
	repo, log := goLog(t, output("TestA", "    a_test.go:1: got xx\n"))

	if out, code := runBriefCmd(t, repo, "log", "--grep", "got.*x", "-E", log); code != 0 || !strings.Contains(out, "got xx") {
		t.Errorf("-E: exit = %d, out:\n%s", code, out)
	}
	if out, code := runBriefCmd(t, repo, "log", "--grep", "got.*x", log); code != 1 {
		t.Errorf("literal: exit = %d, out:\n%s", code, out)
	}
	if out, code := runBriefCmd(t, repo, "log", "--grep", "(", "-E", log); code != 2 || !strings.Contains(out, `"("`) {
		t.Errorf("invalid: exit = %d, out:\n%s", code, out)
	}
	if out, _ := runBriefCmd(t, repo, "log", "--help"); !strings.Contains(out, "literal") {
		t.Errorf("help lacks %q:\n%s", "literal", out)
	}
}

func TestBrief_LogGrepCapsMatchesAndLongLines(t *testing.T) {
	t.Parallel()
	events := []map[string]any{output("TestA", "hit "+strings.Repeat("x", 400)+"\n")}
	for i := range 60 {
		events = append(events, output("TestA", fmt.Sprintf("hit %d\n", i)))
	}
	repo, _ := goLog(t, events...)

	out, code := runBriefCmd(t, repo, "log", "--grep", "hit")
	if code != 0 || strings.Count(out, "p.TestA: hit") != 50 || !strings.Contains(out, "[11 more matches cut]") {
		t.Errorf("exit = %d, want 50 matches and 11 cut:\n%s", code, out)
	}
	if strings.Contains(out, strings.Repeat("x", 301)) {
		t.Errorf("long line not cut:\n%s", out)
	}
}

// vitestLog writes output around a one-line vitest JSON report.
func vitestLog(t *testing.T, report string) (repo, log string) {
	t.Helper()
	log = filepath.Join(t.TempDir(), "run-vitest.log")
	if err := os.WriteFile(log, []byte("stderr before\n"+report+"\nstderr after\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return indexOf(t), log
}

func TestBrief_LogGrepVitestPrintsFailureLinesWithTheirTest(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 500) + "needle-far" + strings.Repeat("y", 500)
	repo, log := vitestLog(t, `{"numTotalTestSuites":2,"numTotalTests":3,"testResults":[`+
		`{"name":"/w/a.test.ts","status":"failed","assertionResults":[`+
		`{"fullName":"passes needle","status":"passed","failureMessages":[]},`+
		`{"fullName":"adds","status":"failed","failureMessages":["Error: \u001b[31mneedle\u001b[0m one\n  other\n`+long+`\n    at needle (a.ts:1:1)"]}]},`+
		`{"name":"/w/b.test.ts","status":"failed","message":"Error: needle import","assertionResults":[]}]}`)

	out, code := runBriefCmd(t, repo, "log", "--grep", "needle", log)
	for _, want := range []string{
		"/w/a.test.ts.adds: Error: needle one\n",
		"/w/b.test.ts file failed: Error: needle import\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("exit = %d, missing %q:\n%s", code, want, out)
		}
	}
	for _, unwanted := range []string{"passes", "numTotalTestSuites", "a.ts:1:1"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("out holds %q:\n%s", unwanted, out)
		}
	}

	out, code = runBriefCmd(t, repo, "log", "--grep", "needle-far", log)
	line, _, _ := strings.Cut(out, "\n")
	if code != 0 || !strings.HasPrefix(line, "/w/a.test.ts.adds: …x") || !strings.Contains(line, "needle-far") ||
		!strings.HasSuffix(line, "y…") || len([]rune(line)) > 330 {
		t.Errorf("long match: exit = %d, out:\n%s", code, out)
	}

	out, code = runBriefCmd(t, repo, "log", "--grep", "stderr", log)
	if code != 0 || !strings.HasPrefix(out, "stderr before\nstderr after\n") {
		t.Errorf("output outside the report: exit = %d, out:\n%s", code, out)
	}

	out, code = runBriefCmd(t, repo, "log", "--grep", "passes", log)
	if code != 1 || !strings.Contains(out, "no matches") {
		t.Errorf("no match: exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_LogGrepUndecodableVitestReportStaysRaw(t *testing.T) {
	t.Parallel()
	repo, log := vitestLog(t, `{"numTotalTestSuites":1,"testResults":[{"name":"needle`)

	out, code := runBriefCmd(t, repo, "log", "--grep", "needle", log)
	if code != 0 || !strings.HasPrefix(out, `{"numTotalTestSuites":1`) {
		t.Errorf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_LogGrepCannotRun(t *testing.T) {
	t.Parallel()
	repo := indexOf(t, brief.IndexEntry{Tool: "biome", Exit: 1, Log: "biome-byfile.txt"})
	for want, args := range map[string][]string{
		"no failed go-test run": {"log", "--grep", "x"},
		"no such file":          {"log", "--grep", "x", filepath.Join(repo, "missing.log")},
		"--grep":                {"log"},
	} {
		out, code := runBriefCmd(t, repo, args...)
		if code != 2 || !strings.Contains(out, want) {
			t.Errorf("%v: exit = %d, want 2 and %q, got:\n%s", args, code, want, out)
		}
	}
}
