package brief

import (
	"fmt"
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
