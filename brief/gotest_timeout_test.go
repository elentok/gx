package brief

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoTestParse_TimeoutNamesTheStuckTestWithProjectFrames(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "gotest-timeout.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	got := GoTest{}.Parse(data, 1)
	if len(got.Failures) != 1 {
		t.Fatalf("failures = %+v, want one", got.Failures)
	}
	u := got.Failures[0]
	if u.Kind != KindTest || u.Name != "TestStuck" || u.Location != "github.com/elentok/gx/server" {
		t.Errorf("unit = %+v, want the stuck test", u)
	}
	for _, want := range []string{
		"panic: test timed out after 1s",
		"/repo/server/stuck_test.go:20 github.com/elentok/gx/server.TestStuck",
		"/repo/server/wait.go:12 github.com/elentok/gx/server.waitForever",
	} {
		if !strings.Contains(u.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, u.Text)
		}
	}
	for _, drop := range []string{"testing.go", "runtime", "proc.go"} {
		if strings.Contains(u.Text, drop) {
			t.Errorf("text keeps non-project frame %q:\n%s", drop, u.Text)
		}
	}
}

func TestGoTestParse_TimeoutSaysWhenTheNamedTestRanShort(t *testing.T) {
	t.Parallel()
	note := func(ran string) string {
		return "this test had run only " + ran + ": the package as a whole exceeded -timeout (5m0s), so the test is likely not hung"
	}
	for _, c := range []struct {
		name    string
		running []string
		notes   []string // per listed test, "" for none
	}{
		{"short", []string{"TestA (1s)"}, []string{note("1s")}},
		{"long", []string{"TestA (4m0s)"}, []string{""}},
		{"half", []string{"TestA (2m30s)"}, []string{""}},
		{"unreadable", []string{"TestA (soon)"}, []string{""}},
		{"two tests", []string{"TestA (4m0s)", "TestB (2m3s)"}, []string{"", note("2m3s")}},
	} {
		out := goOutput(t, "TestA", "one") + goOutput(t, "TestA", "two") + goOutput(t, "TestA", "three") +
			goOutput(t, "", "panic: test timed out after 5m0s") + goOutput(t, "", "\trunning tests:")
		for _, r := range c.running {
			out += goOutput(t, "", "\t\t"+r)
		}
		out += goOutput(t, "", "") + goOutput(t, "", "goroutine 1 [running]:") +
			goOutput(t, "", "p.TestA(0x1)") + goOutput(t, "", "\t/repo/a_test.go:3 +0x1") +
			goOutput(t, "", "p.TestB(0x1)") + goOutput(t, "", "\t/repo/b_test.go:4 +0x1") +
			`{"Action":"fail","Package":"p"}` + "\n"

		got := GoTest{}.Parse([]byte(out), 1).Failures

		if len(got) != len(c.notes) {
			t.Fatalf("%s: failures = %+v, want %d", c.name, got, len(c.notes))
		}
		for i, want := range c.notes {
			var w bytes.Buffer
			renderUnits(&w, got[i:i+1])
			lines := strings.Split(got[i].Text, "\n")
			if lines[0] != "panic: test timed out after 5m0s" {
				t.Errorf("%s: first line = %q, want the panic", c.name, lines[0])
			}
			if want == "" && strings.Contains(got[i].Text, "had run only") {
				t.Errorf("%s: unwanted note:\n%s", c.name, got[i].Text)
			}
			if want != "" && (lines[1] != want || !strings.Contains(w.String(), want)) {
				t.Errorf("%s: want %q as the second line, shown in the report:\n%s", c.name, want, w.String())
			}
		}
	}
}

func TestReport_GoTimeoutNamesThePackageAndCountsOtherFailures(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "gotest-timeout.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	otherFailure := `{"Action":"fail","Package":"p","Test":"TestBroken"}` + "\n" +
		`{"Action":"fail","Package":"p"}` + "\n"
	// A package can time out outside any test, so the panic lists none.
	noStuckTest := goOutput(t, "", "panic: test timed out after 2s") + `{"Action":"fail","Package":"p"}` + "\n"

	for _, c := range []struct{ name, out, want string }{
		{"stuck test", string(data), "FAIL go-test: github.com/elentok/gx/server timed out after 1s in 0s\n"},
		{"and another failure", string(data) + otherFailure, "FAIL go-test: github.com/elentok/gx/server timed out after 1s, 1 other failed in 0s\n"},
		{"no stuck test", noStuckTest, "FAIL go-test: p timed out after 2s in 0s\n"},
	} {
		var w bytes.Buffer
		report(GoTest{}, Options{Out: &w}, GoTest{}.Parse([]byte(c.out), 1), nil, indexEntry{Exit: 1})
		if !strings.HasPrefix(w.String(), c.want) {
			t.Errorf("%s: want first line %q, got:\n%s", c.name, c.want, w.String())
		}
	}
}
