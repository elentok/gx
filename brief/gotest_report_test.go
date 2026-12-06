package brief

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// goOutput is the -json output event of one line of a test in package p.
func goOutput(t *testing.T, test, line string) string {
	t.Helper()
	data, err := json.Marshal(goTestEvent{Action: "output", Package: "p", Test: test, Output: line + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	return string(data) + "\n"
}

// goEvents is a -json stream of events written as "action test" pairs; a test
// of "" is the package.
func goEvents(events ...string) []byte {
	var out strings.Builder
	for _, e := range events {
		action, test, _ := strings.Cut(e, " ")
		fmt.Fprintf(&out, "{\"Action\":%q,\"Package\":\"p\",\"Test\":%q}\n", action, test)
	}
	return []byte(out.String())
}

func TestGoTestParse_PackageFailureNamesTheTestsThatNeverFinished(t *testing.T) {
	t.Parallel()
	got := GoTest{}.Parse(goEvents(
		"run TestA", "run TestB", "pause TestB", "run TestC", "pass TestC",
		"run TestP", "run TestP/sub", "run TestD", "pause TestD", "cont TestD", "fail ",
	), 1)
	if len(got.Failures) != 1 || got.Failures[0].Kind != KindPackageFailed {
		t.Fatalf("failures = %+v, want one package failure", got.Failures)
	}
	var w bytes.Buffer
	renderUnits(&w, got.Failures)
	want := "p\n  package failed\n    started and never finished: TestA, TestP/sub, TestD\n"
	if w.String() != want {
		t.Errorf("report:\n%s\nwant:\n%s", w.String(), want)
	}
}

func TestRenderUnits_UnfinishedLineStaysWhenTheUnitIsListedByNameOnly(t *testing.T) {
	t.Parallel()
	var w bytes.Buffer
	renderUnitsMax(&w, []Unit{{Location: "p", Name: "p", Kind: KindPackageFailed, Unfinished: "TestA, TestB"}}, 0)
	if want := "p\n  package failed\n    started and never finished: TestA, TestB\n"; !strings.HasPrefix(w.String(), want) {
		t.Errorf("report:\n%s", w.String())
	}
}

func TestGoTestParse_TimeoutKeepsTheTestsLastOutput(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	for i := range 8 {
		out.WriteString(goOutput(t, "TestStuck", fmt.Sprintf("    stuck_test.go:%d: step %d", i+1, i)))
	}
	out.WriteString(goOutput(t, "TestStuck", `{"level":"info","msg":"Refresh"}`))
	out.WriteString(goOutput(t, "TestStuck", `    log.go:9: {"level":"info","msg":"Refresh"}`))
	out.WriteString(goOutput(t, "TestStuck", "    wait.go:4: session never became ready"))
	for _, l := range []string{
		"panic: test timed out after 1s",
		"\trunning tests:",
		"\t\tTestStuck (1s)",
		"",
		"goroutine 7 [chan receive]:",
		"example.com/p.TestStuck(0xc000102000)",
		"\t/repo/p/stuck_test.go:20 +0x2c",
	} {
		out.WriteString(goOutput(t, "TestStuck", l))
	}
	out.WriteString(`{"Action":"fail","Package":"p"}` + "\n")

	got := GoTest{}.Parse([]byte(out.String()), 1)
	if len(got.Failures) != 1 {
		t.Fatalf("failures = %+v, want one", got.Failures)
	}
	var w bytes.Buffer
	renderUnits(&w, got.Failures)
	want := "p\n  TestStuck\n" +
		"    panic: test timed out after 1s\n" +
		"        stuck_test.go:5: step 4\n" +
		"        stuck_test.go:6: step 5\n" +
		"        stuck_test.go:7: step 6\n" +
		"        stuck_test.go:8: step 7\n" +
		"        wait.go:4: session never became ready\n" +
		"    /repo/p/stuck_test.go:20 example.com/p.TestStuck\n"
	if w.String() != want {
		t.Errorf("report = %q, want %q", w.String(), want)
	}
}

func TestRenderUnits_GoFailureShowsTheLastAssertionBlock(t *testing.T) {
	t.Parallel()
	text := "    a_test.go:10: starting the server\n" +
		"    a_test.go:20: first check\n" +
		`    a_test.go:42: {"level":"info","msg":"Refresh"}` + "\n" +
		"    a_test.go:50: got 1, want 2\n" +
		"        detail\n" +
		`    a_test.go:60: {"level":"info","msg":"shutdown"}`
	var w bytes.Buffer
	renderUnits(&w, []Unit{{Location: "pkg", Name: "TestA", Text: text}})
	want := "pkg\n  TestA a_test.go:50\n        a_test.go:50: got 1, want 2\n            detail\n"
	if w.String() != want {
		t.Errorf("renderUnits = %q, want %q", w.String(), want)
	}
	if got := FirstErrorLine(text); got != "a_test.go:50: got 1, want 2" {
		t.Errorf("FirstErrorLine = %q, want the last assertion", got)
	}
}

func TestRenderUnits_NamesOnlyUnitShowsTheLastAssertionLine(t *testing.T) {
	t.Parallel()
	var units []Unit
	for i := range maxFullUnits + 1 {
		units = append(units, Unit{Location: "pkg", Name: fmt.Sprintf("Test%d", i),
			Text: fmt.Sprintf("    a_test.go:1: setup\n    a_test.go:%d: boom", 40+i)})
	}
	var w bytes.Buffer
	renderUnits(&w, units)
	if want := "  Test5 a_test.go:45\n"; !strings.Contains(w.String(), want) {
		t.Errorf("want %q in:\n%s", want, w.String())
	}
}

func TestReport_FailedGoTestListsTheSlowestTestsAndAPassDoesNot(t *testing.T) {
	t.Parallel()
	outcome := Outcome{Units: 6, Summary: "6 tests in 1 packages",
		Failures:      []Unit{{Location: "p", Name: "TestF", Text: "a_test.go:1: " + strings.Repeat("x\n", 8) + strings.Repeat("y", 200)}},
		TestDurations: map[string]int64{"p.TestA": 6000, "p.TestB": 5000, "p.TestC": 4000, "p.TestD": 3000, "p.TestE": 2000, "p.TestF": 1000}}

	var fail bytes.Buffer
	report(GoTest{}, Options{Out: &fail}, outcome, nil, indexEntry{Exit: 1, Log: "/logs/a.log"})
	want := "slowest tests:\n6.0s  p.TestA\n5.0s  p.TestB\n4.0s  p.TestC\n3.0s  p.TestD\n2.0s  p.TestE\n/logs/a.log\n"
	if !strings.HasSuffix(fail.String(), want) {
		t.Errorf("fail report lacks the 5 slowest tests:\n%s", fail.String())
	}
	if want := "search the log: gx brief failures /logs/a.log p.TestF]"; !strings.Contains(fail.String(), want) {
		t.Errorf("cut notice lacks %q:\n%s", want, fail.String())
	}

	var pass bytes.Buffer
	outcome.Failures = nil
	report(GoTest{}, Options{Out: &pass}, outcome, nil, indexEntry{Log: "/logs/a.log"})
	if strings.Contains(pass.String(), "p.TestA") {
		t.Errorf("a passing go-test run lists slow tests:\n%s", pass.String())
	}
}

func TestReport_CutNoticeNamesTheCommandForThatFailure(t *testing.T) {
	t.Parallel()
	text := "boom\n" + strings.Repeat("x\n", maxUnitLines) + strings.Repeat("y", 200)
	outcome := Outcome{Failures: []Unit{
		{Location: "p", Name: "TestA", Text: text},
		{Location: "a.e2e.ts", Name: "files › opens Bob's file", Text: text + "!"},
	}}

	var w bytes.Buffer
	report(GoTest{}, Options{Out: &w}, outcome, nil, indexEntry{Exit: 1, Log: "/logs/a.log"})
	for _, want := range []string{
		"search the log: gx brief failures /logs/a.log p.TestA]",
		`search the log: gx brief failures /logs/a.log 'a.e2e.ts.files › opens Bob'\''s file']`,
	} {
		if !strings.Contains(w.String(), want) {
			t.Errorf("cut notice lacks %q:\n%s", want, w.String())
		}
	}

	w.Reset()
	report(GoTest{}, Options{Out: &w}, Outcome{}, []byte("error: "+text), indexEntry{Exit: 1, Log: "/logs/b.log"})
	if want := "search the log: gx brief log --grep <text> /logs/b.log]"; !strings.Contains(w.String(), want) {
		t.Errorf("unparsed output lacks %q:\n%s", want, w.String())
	}
}
