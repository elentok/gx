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
