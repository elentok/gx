package brief

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/brief/hangwatch"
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

// hangKilled is stream followed by what the hang watcher appends when test of
// package pkg passes its limit, so the marker cannot drift from what Parse reads.
func hangKilled(t *testing.T, stream, pkg, test string) []byte {
	t.Helper()
	w := hangwatch.New(time.Millisecond)
	data, err := json.Marshal(goTestEvent{Action: "run", Package: pkg, Test: test})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(append(data, '\n')); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	defer close(done)
	go w.Watch(done)
	select {
	case <-w.Stop():
	case <-time.After(5 * time.Second):
		t.Fatal("the hang watcher never stopped")
	}
	return append([]byte(stream), w.KilledLines()...)
}

// goStream is a -json stream of events written as "action package test", the
// test empty for a package event; an "output" event's test is "-" for the
// package and the rest of the line is its text.
func goStream(events ...string) string {
	var out strings.Builder
	for _, e := range events {
		f := strings.SplitN(e+"  ", " ", 4)
		ev := goTestEvent{Action: f[0], Package: f[1], Test: strings.TrimSpace(f[2])}
		if f[0] == "output" {
			ev.Test, ev.Output = strings.TrimPrefix(ev.Test, "-"), strings.TrimSpace(f[3])+"\n"
		}
		data, _ := json.Marshal(ev)
		out.Write(append(data, '\n'))
	}
	return out.String()
}

const cutOffByHung = "cut off: the run was killed when hung.TestHung ran longer than 1ms"

func unitsReport(units []Unit) string {
	var w bytes.Buffer
	renderUnits(&w, units)
	return w.String()
}

func TestGoTestParse_HangKillNamesItselfOnEveryPackageItCutOff(t *testing.T) {
	t.Parallel()
	stream := goStream(
		"run hung TestHung",
		"run silent TestOpen",
		"run failed TestBad", "fail failed TestBad", "run failed TestOpen", "fail failed",
		"run reported TestOpen", "fail reported",
	)
	got := unitsReport(GoTest{}.Parse(hangKilled(t, stream, "hung", "TestHung"), 1).Failures)
	for _, pkg := range []string{"silent", "failed", "reported"} {
		block := pkg + "\n"
		if pkg == "failed" {
			block += "  TestBad\n"
		}
		block += "  package failed\n    " + cutOffByHung + "\n    started and never finished: TestOpen\n"
		if !strings.Contains(got, block) {
			t.Errorf("report lacks %q:\n%s", block, got)
		}
	}
	if strings.Contains(got, "hung\n  TestHung\n    HUNG: TestHung ran longer than 1ms and was killed\n  package failed") {
		t.Errorf("a hung package with nothing else running is not cut off:\n%s", got)
	}
}

func TestGoTestParse_HungPackageIsCutOffOnlyWhenOtherTestsStillRan(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, stream string
		want         string
	}{
		{"a sibling test", goStream("run hung TestOther", "run hung TestHung"), "  package failed\n    " + cutOffByHung + "\n    started and never finished: TestOther\n"},
		{"nothing else", goStream("run hung TestHung"), ""},
	} {
		got := unitsReport(GoTest{}.Parse(hangKilled(t, tc.stream, "hung", "TestHung"), 1).Failures)
		if has := strings.Contains(got, "package failed"); has != (tc.want != "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: report:\n%s", tc.name, got)
		}
	}
	// The hung subtest's parent runs only through it.
	stream := goStream("run hung TestTop", "run hung TestTop/sub")
	got := unitsReport(GoTest{}.Parse(hangKilled(t, stream, "hung", "TestTop/sub"), 1).Failures)
	if strings.Contains(got, "package failed") {
		t.Errorf("a hung subtest alone cuts its own package off:\n%s", got)
	}
}

func TestGoTestParse_HangKillListsTheHungTestsFramesAndNotTheDump(t *testing.T) {
	t.Parallel()
	stream := goOutput(t, "TestHung", "    wait.go:4: waiting for the session")
	// The stream can attribute a dump line to any test of the package.
	for _, l := range []string{
		"SIGQUIT: quit",
		"PC=0x1 m=0 sigcode=0",
		"goroutine 7 gp=0x1 m=nil [chan receive]:",
		"example.com/p.waitForever(...)",
		"\t/repo/p/wait.go:9",
		"example.com/p.TestHung.func1()",
		"\t/repo/p/hung_test.go:20 +0x2c",
		"goroutine 8 [select]:",
		"example.com/p.otherTest()",
		"\t/repo/p/other_test.go:5 +0x2c",
	} {
		stream += goOutput(t, "TestOther", l)
	}
	for i := range 12 {
		stream += goOutput(t, "TestOther", fmt.Sprintf("goroutine %d [select]:", 20+i))
		stream += goOutput(t, "TestOther", fmt.Sprintf("example.com/p.TestHung.func%d()", i+2))
		stream += goOutput(t, "TestOther", fmt.Sprintf("\t/repo/p/hung_test.go:%d +0x2c", 30+i))
	}
	stream = goStream("run p TestOther", "run p TestHung") + stream
	got := GoTest{}.Parse(hangKilled(t, stream, "p", "TestHung"), 1)
	report := unitsReport(got.Failures)
	for _, want := range []string{
		"HUNG: TestHung ran longer than 1ms and was killed\n    /repo/p/wait.go:9 example.com/p.waitForever\n    /repo/p/hung_test.go:20 example.com/p.TestHung.func1\n",
		"/repo/p/hung_test.go:41 example.com/p.TestHung.func13",
		"wait.go:4: waiting for the session",
		"started and never finished: TestOther",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}
	for _, dump := range []string{"goroutine ", "SIGQUIT", "PC=", "otherTest"} {
		if strings.Contains(report, dump) {
			t.Errorf("report prints %q:\n%s", dump, report)
		}
	}
}

func TestGoTestParse_PrintedQuitLineKeepsTheTextWithNoHangKill(t *testing.T) {
	t.Parallel()
	stream := goStream(
		"run p TestPrints",
		"output p TestPrints SIGQUIT: quit",
		"output p TestPrints got 1, want 2", "fail p TestPrints",
		"run p TestLater", "output p TestLater later failure text", "fail p TestLater",
		"fail p",
	)
	got := unitsReport(GoTest{}.Parse([]byte(stream), 1).Failures)
	for _, want := range []string{"got 1, want 2", "later failure text"} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
}

func TestGoTestParse_HangKillLeavesOutAnotherTestsCleanup(t *testing.T) {
	t.Parallel()
	stream := goStream("run p TestOther", "run p TestHung")
	for _, l := range []string{
		"SIGQUIT: quit",
		"goroutine 7 [chan receive]:",
		"example.com/p.TestOther.func1()",
		"\t/repo/p/other_test.go:9 +0x2c",
		"testing.(*common).runCleanup(0x1)",
		"goroutine 8 [chan receive]:",
		"example.com/p.helper.func1()",
		"\t/repo/p/helper_test.go:5 +0x2c",
		"testing.(*common).runCleanup(0x2)",
	} {
		stream += goOutput(t, "TestOther", l)
	}
	got := unitsReport(GoTest{}.Parse(hangKilled(t, stream, "p", "TestHung"), 1).Failures)
	if !strings.Contains(got, "/repo/p/helper_test.go:5") {
		t.Errorf("report lacks the unnamed cleanup:\n%s", got)
	}
	if strings.Contains(got, "other_test.go") {
		t.Errorf("report lists another test's cleanup:\n%s", got)
	}
}

func TestGoTestParse_HangKillCutsOffAPackageWithNoOpenTest(t *testing.T) {
	t.Parallel()
	signalled := goStream("start seeding", "output seeding - SIGQUIT: quit", "output seeding - exit status 2", "fail seeding")
	for _, tc := range []struct {
		name, stream string
		cutOff       bool
	}{
		{"SIGQUIT dump", signalled, true},
		{"no result", goStream("start seeding"), true},
		{"TestMain panic", goStream("start seeding", "output seeding - panic: boom", "output seeding - exit status 2", "fail seeding"), false},
		{"passed", goStream("start seeding", "pass seeding"), false},
		{"no test files", goStream("start seeding", "skip seeding"), false},
	} {
		got := unitsReport(GoTest{}.Parse(hangKilled(t, goStream("run hung TestHung")+tc.stream, "hung", "TestHung"), 1).Failures)
		if has := strings.Contains(got, "seeding\n  package failed\n    "+cutOffByHung+"\n"); has != tc.cutOff {
			t.Errorf("%s: cut off = %v, want %v:\n%s", tc.name, has, tc.cutOff, got)
		}
	}
	if got := unitsReport(GoTest{}.Parse([]byte(signalled), 1).Failures); strings.Contains(got, "cut off") {
		t.Errorf("a run with no hang kill names one:\n%s", got)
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
