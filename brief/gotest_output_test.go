package brief

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// goErrorOutput is goOutput for a line of a t.Error or t.Fatal message.
func goErrorOutput(t *testing.T, test, outputType, line string) string {
	t.Helper()
	data, err := json.Marshal(map[string]string{"Action": "output", "Package": "p", "Test": test,
		"Output": line + "\n", "OutputType": outputType})
	if err != nil {
		t.Fatal(err)
	}
	return string(data) + "\n"
}

func goResult(action, test string) string {
	return fmt.Sprintf(`{"Action":%q,"Package":"p","Test":%q}`+"\n", action, test)
}

func TestReport_GoFailureLeadsWithTheErrorLines(t *testing.T) {
	t.Parallel()
	out := goOutput(t, "TestA", "    a_test.go:10: starting") +
		goErrorOutput(t, "TestA", "error", "    a_test.go:20: \x1b[31mfirst\x1b[0m check") +
		goErrorOutput(t, "TestA", "error-continue", "        same") +
		goErrorOutput(t, "TestA", "error-continue", "        same") +
		goErrorOutput(t, "TestA", "error-continue", "        same") +
		goOutput(t, "TestA", "    a_test.go:30: a later log, long enough that cutting it with a notice saves space: "+strings.Repeat("x", 80)) +
		goResult("fail", "TestA") +
		goOutput(t, "TestB", "    b_test.go:1: setup") +
		goOutput(t, "TestB", "    b_test.go:2: boom") +
		goOutput(t, "TestB", "    b_test.go:2: boom") +
		goResult("fail", "TestB")
	outcome := GoTest{}.Parse([]byte(out), 1)
	stripANSI(&outcome)

	var w bytes.Buffer
	report(GoTest{}, Options{Out: &w}, outcome, nil, indexEntry{Exit: 1, Log: "/logs/a.log"})
	want := "p\n  TestA a_test.go:20\n" +
		"        a_test.go:20: first check\n" +
		"            same (x3)\n" +
		"    [2 more lines cut, search the log: gx brief failures /logs/a.log p.TestA]\n" +
		"  TestB b_test.go:2\n" +
		"        b_test.go:2: boom (x2)\n"
	if !strings.Contains(w.String(), want) {
		t.Errorf("want %q in:\n%s", want, w.String())
	}
	if got, want := signatureOf(1, outcome, nil), "a_test.go:20: first check"; got != want {
		t.Errorf("signature = %q, want %q", got, want)
	}
	w.Reset()
	renderUnitsText(&w, outcome.Failures[:1], renderOpts{maxFull: 1, text: fullText})
	if want := "a_test.go:30: a later log"; !strings.Contains(w.String(), want) {
		t.Errorf("the untrimmed text lacks %q:\n%s", want, w.String())
	}
}

func TestReport_CapsTheNameOnlyFailureList(t *testing.T) {
	t.Parallel()
	var units []Unit
	for i := range maxFullUnits + 25 {
		units = append(units, Unit{Location: "p", Name: fmt.Sprintf("Test%02d", i)})
	}
	var w bytes.Buffer
	renderUnits(&w, units)
	got := w.String()
	if !strings.Contains(got, "Test24\n") || strings.Contains(got, "Test25\n") {
		t.Errorf("want 20 names after the first %d:\n%s", maxFullUnits, got)
	}
	if want := "25 more failures: 20 listed by name only, 5 not listed; see the log"; !strings.Contains(got, want) {
		t.Errorf("want %q in:\n%s", want, got)
	}
}

func TestReport_VerboseGoTestPrintsLogsAndTheSlowestTests(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	for range 3 {
		out.WriteString(goOutput(t, "TestA", "    a_test.go:1: \x1b[31mretry\x1b[0m"))
	}
	out.WriteString(goResult("pass", "TestA"))
	for i := range 80 {
		out.WriteString(goOutput(t, "TestLoud", fmt.Sprintf("    l_test.go:1: line %02d", i)))
	}
	out.WriteString(goResult("pass", "TestLoud"))
	for i := range 8 {
		name := fmt.Sprintf("TestMany%d", i)
		for j := range 10 {
			out.WriteString(goOutput(t, name, fmt.Sprintf("    m_test.go:%d: x", j)))
		}
		out.WriteString(goResult("pass", name))
	}
	outcome := GoTest{}.Parse([]byte(out.String()), 0)
	stripANSI(&outcome)
	outcome.TestDurations = map[string]int64{"p.TestA": 6000, "p.TestB": 5000, "p.TestC": 4000, "p.TestD": 3000, "p.TestE": 2000, "p.TestF": 1000}

	var pass bytes.Buffer
	report(GoTest{}, Options{Out: &pass, Args: []string{"-v", "./p"}}, outcome, nil, indexEntry{Log: "/logs/a.log"})
	got := pass.String()
	for _, want := range []string{
		"p.TestA\n      a_test.go:1: retry (x3)\n",
		"l_test.go:1: line 09\n  [70 more lines cut, search the log: gx brief log --grep <text> /logs/a.log]\n",
		"[3 more tests with logs cut, search the log: gx brief log --grep <text> /logs/a.log]\n",
		"slowest tests:\n6.0s  p.TestA\n5.0s  p.TestB\n4.0s  p.TestC\n3.0s  p.TestD\n2.0s  p.TestE\n/logs/a.log\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}

	var quiet bytes.Buffer
	report(GoTest{}, Options{Out: &quiet, Args: []string{"./p", "-args", "-v"}}, outcome, nil, indexEntry{Log: "/logs/a.log"})
	if strings.Contains(quiet.String(), "p.TestA") {
		t.Errorf("without -v a pass lists tests:\n%s", quiet.String())
	}

	var fail bytes.Buffer
	outcome.Failures = []Unit{{Location: "p", Name: "TestB"}}
	report(GoTest{}, Options{Out: &fail}, outcome, nil, indexEntry{Exit: 1, Log: "/logs/a.log", Failed: []string{"p.TestB"}})
	if want := "slowest tests:\n6.0s  p.TestA\n5.0s  p.TestB  FAIL\n"; !strings.Contains(fail.String(), want) {
		t.Errorf("want %q in:\n%s", want, fail.String())
	}
}
