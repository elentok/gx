package check

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func checkLogNames(log string) []string {
	var names []string
	for _, u := range checkLogUnits(log) {
		names = append(names, u.String())
	}
	return names
}

func TestRender_FailingPlaywrightFlowsOfACheckLogAreNamedInTheSummary(t *testing.T) {
	t.Parallel()
	names := checkLogNames("../brief/testdata/check-test.log")
	out := Result{Exit: ExitFail, Kinds: []KindResult{{Kind: "test", Status: StatusFail, Log: "/tmp/log", Failures: names}}}.Render()
	for _, want := range []string{"e2e/codex.e2e.ts.117. Default harness setting", "e2e/united.e2e.ts.18. Joined card"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
}

func TestRender_PackageFailureOfACheckLogShowsItsUnfinishedTests(t *testing.T) {
	t.Parallel()
	units := checkLogUnits("../brief/testdata/check-package-failed.log")
	k := KindResult{Kind: "test", Status: StatusFail, Log: "/tmp/log", Unfinished: withUnfinished(nil, units)}
	for _, u := range units {
		k.Failures = append(k.Failures, u.String())
	}
	out := Result{Exit: ExitFail, Kinds: []KindResult{k}}.Render()
	want := "  example.com/archive package failed\n    started and never finished: TestSlow, TestSlow2/sub\n  example.com/boot package failed\n"
	if !strings.Contains(out, want) {
		t.Errorf("summary lacks %q:\n%s", want, out)
	}
}

func TestRender_PackageFailureOfACheckLogShowsThatTheRunWasCutOff(t *testing.T) {
	t.Parallel()
	const lines = "    cut off: the run was killed when p.TestHung ran longer than 1m0s\n" +
		"    started and never finished: TestOpen\n"
	dir := t.TempDir()
	log := filepath.Join(dir, "test.log")
	testutil.WriteFile(t, dir, "test.log", "FAIL go-test: 1 of 2 tests failed\nexample.com/archive\n  package failed\n"+lines)
	units := checkLogUnits(log)
	k := KindResult{Kind: "test", Status: StatusFail, Log: "/tmp/log", Unfinished: withUnfinished(nil, units)}
	for _, u := range units {
		k.Failures = append(k.Failures, u.String())
	}
	out := Result{Exit: ExitFail, Kinds: []KindResult{k}}.Render()
	if want := "  example.com/archive package failed\n" + lines; !strings.Contains(out, want) {
		t.Errorf("summary lacks %q:\n%s", want, out)
	}
}

func TestCheckLogFailures_ReadsAChangedModeLogWithoutHeadings(t *testing.T) {
	t.Parallel()
	got := checkLogNames("../brief/testdata/check-changed-test.log")
	want := []string{"example.com/a.TestAlpha", "example.com/c.TestStuck", "example.com/d.TestDelta"}
	if !slices.Equal(got, want) {
		t.Errorf("failures = %q, want %q", got, want)
	}
}

func TestRender_ManyFailuresNameTheDominantError(t *testing.T) {
	t.Parallel()
	k := KindResult{Kind: "test", Status: StatusFail, Log: "/tmp/log"}
	const cause = "fork/exec /bin/x: resource temporarily unavailable"
	for i := range 72 {
		k.Failures = append(k.Failures, "pkg.T"+strings.Repeat("x", i))
		k.Causes = append(k.Causes, cause)
	}
	k.Causes[0] = "other"
	out := Result{Exit: ExitFail, Kinds: []KindResult{k}}.Render()
	if want := "most common error (71 of 72 failures): " + cause + "\n"; !strings.Contains(out, want) {
		t.Errorf("summary lacks %q:\n%s", want, out)
	}
	if n := strings.Count(out, cause); n != 1 {
		t.Errorf("cause printed %d times, want once", n)
	}
}

func TestRender_FailedTestsHeadingAndLastLine(t *testing.T) {
	t.Parallel()
	test := func(k KindResult) KindResult {
		k.Kind, k.Status, k.Log = kindTest, StatusFail, "/tmp/log"
		return k
	}
	lint := KindResult{Kind: "lint", Status: StatusFail, Log: "/tmp/lint", Failures: []string{"a.ts lint"}}
	for _, tc := range []struct {
		name  string
		kinds []KindResult
		want  []string
		not   []string
	}{
		{"two failures", []KindResult{test(KindResult{Failures: []string{"p.TestA", "p.TestB"}})},
			[]string{"failed tests (2):\n  p.TestA\n  p.TestB\n", "\nFAIL (1 kind failed, 2 tests failed)\n"}, nil},
		{"one flaky cleared", []KindResult{test(KindResult{Failures: []string{"p.TestA"}, Flaky: []string{"p.TestF"}})},
			[]string{"failed tests (1; 1 more passed when re-run alone):\n  p.TestA\n", "\nFAIL (1 kind failed, 1 test failed)\n"}, []string{"  p.TestF"}},
		{"slow only, and failed and slow once", []KindResult{test(KindResult{
			Failures:  []string{"p.TestA a_test.go:3", "p.TestA a_test.go:3"},
			SlowTests: []string{"p.TestA", "p.TestS", "p.TestS"}})},
			[]string{"failed tests (2):\n  p.TestA a_test.go:3\n  p.TestS (over the slow limit)\n", "\nFAIL (1 kind failed, 2 tests failed)\n"}, []string{"TestA (over"}},
		{"cleared but slow is not counted as passed", []KindResult{test(KindResult{Flaky: []string{"p.TestS"}, SlowTests: []string{"p.TestS"}})},
			[]string{"failed tests (1):\n  p.TestS (over the slow limit)\n"}, nil},
		{"several kinds", []KindResult{lint, test(KindResult{Failures: []string{"p.TestA"}})},
			[]string{"\nFAIL (2 kinds failed, 1 test failed)\n"}, []string{"failed tests (2"}},
		{"lint only", []KindResult{lint}, []string{"\nFAIL (1 kind failed)\n"}, []string{"failed tests", "tests failed"}},
		{"test with only a tail", []KindResult{test(KindResult{Tail: []string{"boom"}})},
			[]string{"  boom\n", "\nFAIL (1 kind failed)\n"}, []string{"failed tests", "tests failed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := Result{Exit: ExitFail, Kinds: tc.kinds}.Render()
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("summary lacks %q:\n%s", want, out)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(out, not) {
					t.Errorf("summary holds %q:\n%s", not, out)
				}
			}
		})
	}
}

func TestRender_CheckLogNamesEveryFailureOfItsBriefLogs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	briefLog := filepath.Join(dir, "1-go-test.log")
	testutil.WriteFile(t, dir, "1-go-test.log", goTestLog("example.com/m", "TestA", "TestB"))
	testutil.WriteFile(t, dir, "test.log", "FAIL go-test: 2 failed in 1s\n2 tests failed with the same cause:\n  boom\n"+briefLog+"\n")

	got := checkLogNames(filepath.Join(dir, "test.log"))

	if want := []string{"example.com/m.TestA", "example.com/m.TestB"}; !slices.Equal(got, want) {
		t.Errorf("failures = %q, want %q", got, want)
	}
}

// goTestLog is the `go test -json` log of tests that all failed in pkg.
func goTestLog(pkg string, tests ...string) string {
	var b strings.Builder
	for _, test := range tests {
		fmt.Fprintf(&b, "{\"Action\":\"run\",\"Package\":%q,\"Test\":%q}\n", pkg, test)
		fmt.Fprintf(&b, "{\"Action\":\"output\",\"Package\":%q,\"Test\":%q,\"Output\":\"    a_test.go:1: boom\\n\"}\n", pkg, test)
		fmt.Fprintf(&b, "{\"Action\":\"fail\",\"Package\":%q,\"Test\":%q}\n", pkg, test)
	}
	fmt.Fprintf(&b, "{\"Action\":\"fail\",\"Package\":%q}\n", pkg)
	return b.String()
}

func TestRender_LongGuardLinePrintsInFull(t *testing.T) {
	t.Parallel()
	line := "sizeguard: " + strings.Repeat("g", 400)
	out := Result{Exit: ExitFail, Kinds: []KindResult{{Kind: "guards", Status: StatusFail, Log: "/tmp/log", Tail: []string{line}}}}.Render()
	if !strings.Contains(out, "  "+line+"\n") || strings.Contains(out, "cut") {
		t.Errorf("guard line cut:\n%s", out)
	}
}

func TestRender_TypecheckTailKeepsDiagnosticsOnlyAndRerunCommand(t *testing.T) {
	t.Parallel()
	tail := []string{"error[a]: first " + strings.Repeat("x", 500), "error[b]: second"}
	for range 25 {
		tail = append(tail, "info: Possible overloads "+strings.Repeat("o", 1000), "    indented continuation")
	}
	r := Result{Exit: ExitFail, Kinds: []KindResult{{Kind: "typecheck", Status: StatusFail, Log: "/tmp/log", Tail: tail}}}
	out := r.Render()
	if strings.Contains(out, "info:") || strings.Contains(out, "continuation") {
		t.Errorf("info or continuation lines kept:\n%s", out)
	}
	if !strings.Contains(out, "error[b]: second") || !strings.Contains(out, "rerun: gx check --kind typecheck") {
		t.Errorf("diagnostics or rerun command missing:\n%s", out)
	}
	for line := range strings.SplitSeq(out, "\n") {
		if len([]rune(line)) > 310 {
			t.Errorf("line over the cap: %d chars", len(line))
		}
	}
}

func TestRender_FailureTailDropsLogNoiseAndStartsAtTheAssertion(t *testing.T) {
	t.Parallel()
	r := Result{Exit: ExitFail, Kinds: []KindResult{{
		Kind: "test", Status: StatusFail, Log: "/tmp/log",
		Tail: []string{
			`{"level":"info","msg":"request"}`,
			`{"level":"info","msg":"request"}`,
			"a_test.go:9: got 1, want 2",
			"ctx 1", "ctx 2", "ctx 3", "ctx 4",
		},
	}}}
	out := r.Render()
	if strings.Contains(out, `{"level"`) || strings.Contains(out, "ctx 4") {
		t.Errorf("tail not trimmed:\n%s", out)
	}
	if !strings.Contains(out, "\n  a_test.go:9: got 1, want 2\n  ctx 1\n  ctx 2\n  ctx 3\n") {
		t.Errorf("tail lacks the assertion and its context:\n%s", out)
	}
}
