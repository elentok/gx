package brief

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// skippedTest is the -json events of a test that prints lines and then skips.
func skippedTest(t *testing.T, test string, lines ...string) string {
	t.Helper()
	var out strings.Builder
	out.Write(goEvents("run " + test))
	for _, l := range lines {
		out.WriteString(goOutput(t, test, l))
	}
	out.WriteString(goOutput(t, test, "--- SKIP: "+test+" (0.00s)"))
	out.Write(goEvents("skip " + test))
	return out.String()
}

func TestReport_SkippedTestsAreListedByPackageAndMessage(t *testing.T) {
	t.Parallel()
	gate := "    a_test.go:9: select with -run Gate"
	stream := skippedTest(t, "TestA", gate) +
		skippedTest(t, "TestB", gate) +
		skippedTest(t, "TestC", "    a_test.go:2: looking", "    a_test.go:3: no browser", "        second line") +
		skippedTest(t, "TestD") +
		skippedTest(t, "TestE/sub", `    a_test.go:4: {"level":"info","msg":"x"}`, "    a_test.go:5: "+strings.Repeat("z", 400))
	got := GoTest{}.Parse([]byte(stream), 0)

	var w bytes.Buffer
	report(GoTest{}, Options{Out: &w}, got, nil, indexEntry{Log: "/logs/a.log"})

	want := "skipped: p: TestA, TestB: select with -run Gate\n" +
		"skipped: p: TestC: no browser\n" +
		"skipped: p: TestD\n" +
		"skipped: p: TestE/sub: zzz"
	if !strings.Contains(w.String(), want) || !strings.Contains(w.String(), "chars cut") {
		t.Errorf("want %q and a cut long line in:\n%s", want, w.String())
	}
}

func TestReport_SkippedTestsPastTheCapAreCounted(t *testing.T) {
	t.Parallel()
	var stream strings.Builder
	for i := range maxNamedOnly + 3 {
		stream.WriteString(skippedTest(t, fmt.Sprintf("Test%02d", i), "    a_test.go:1: off"))
	}
	got := GoTest{}.Parse([]byte(stream.String()), 0)

	for name, e := range map[string]indexEntry{"pass": {Log: "/logs/a.log"}, "fail": {Exit: 1, Log: "/logs/a.log"}} {
		var w bytes.Buffer
		report(GoTest{}, Options{Out: &w}, got, nil, e)
		want := "Test19: off\n[3 more skipped tests cut, search the log: gx brief log --grep <text> /logs/a.log]\n"
		if !strings.Contains(w.String(), want) || strings.Contains(w.String(), "Test20") {
			t.Errorf("%s: want %q and no Test20 in:\n%s", name, want, w.String())
		}
	}
}

func TestParseCheckLog_SkipLinesAreNotFailures(t *testing.T) {
	t.Parallel()
	got := GoTest{}.Parse([]byte(skippedTest(t, "TestS", "    a_test.go:1: off")), 0)
	got.Failures = []Unit{{Location: "p", Name: "TestF", Text: "boom"}}
	var w bytes.Buffer
	report(GoTest{}, Options{Out: &w}, got, nil, indexEntry{Exit: 1, Log: "/logs/a.log"})

	units := ParseCheckLog(w.Bytes())

	if !strings.Contains(w.String(), "skipped: p: TestS: off") || len(units) != 1 || units[0].Name != "TestF" {
		t.Errorf("want the skip line and only TestF, got %+v from:\n%s", units, w.String())
	}
}
