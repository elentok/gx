package brief

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func renderGo(t *testing.T, out string) string {
	t.Helper()
	outcome := GoTest{}.Parse([]byte(out), 1)
	var w bytes.Buffer
	report(GoTest{}, Options{Out: &w}, outcome, nil, indexEntry{Exit: 1, Log: "/logs/a.log"})
	return w.String()
}

func TestReport_GoSilentSubtestShowsTheParentOutput(t *testing.T) {
	t.Parallel()
	out := goErrorOutput(t, "TestX", "error", "    x_test.go:5: parent message") +
		goOutput(t, "TestX", "    x_test.go:6: parent log") +
		goResult("fail", "TestX/silent") +
		goOutput(t, "TestX/own", "    x_test.go:9: own message") +
		goResult("fail", "TestX/own") +
		goResult("fail", "TestX/deep/silent") +
		goResult("fail", "TestX/deep") +
		goResult("fail", "TestX")
	got := renderGo(t, out)
	for _, want := range []string{
		"  TestX/silent x_test.go:5\n    (output of parent TestX)\n        x_test.go:5: parent message\n",
		"  TestX/deep/silent x_test.go:5\n    (output of parent TestX)\n",
		"  TestX/own x_test.go:9\n        x_test.go:9: own message\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "(output of parent"); n != 2 {
		t.Errorf("%d parent labels, want 2:\n%s", n, got)
	}
}

func TestReport_GoSilentSubtestWithNoOutputingAncestorIsUnchanged(t *testing.T) {
	t.Parallel()
	got := renderGo(t, goResult("fail", "TestX/silent")+goResult("fail", "TestX"))
	if strings.Contains(got, "output of parent") {
		t.Errorf("unexpected parent label:\n%s", got)
	}
}

func TestRenderUnits_ACutLongerThanItsHiddenTextIsNotMade(t *testing.T) {
	t.Parallel()
	render := func(text string) string {
		var w bytes.Buffer
		renderUnitsWith(&w, []Unit{{Location: "pkg", Name: "TestA", Text: text}}, maxFullUnits, func(Unit) string { return "/logs/a.log" }, nil)
		return w.String()
	}
	lines := func(n int) string {
		var l []string
		for i := range n {
			l = append(l, fmt.Sprintf("line %d", i))
		}
		return strings.Join(l, "\n")
	}
	// maxUnitLines shown; the one hidden line is shorter than its notice.
	if got := render(lines(maxUnitLines + 1)); strings.Contains(got, "cut") || !strings.Contains(got, fmt.Sprintf("line %d", maxUnitLines)) {
		t.Errorf("a short hidden line was cut:\n%s", got)
	}
	long := lines(maxUnitLines) + "\n" + strings.Repeat("y", 200)
	if got := render(long); !strings.Contains(got, "[1 more lines cut") {
		t.Errorf("a long hidden line was kept:\n%s", got)
	}
	if got := render(strings.Repeat("a", maxLineChars+3)); strings.Contains(got, "cut") {
		t.Errorf("3 hidden chars were cut:\n%s", got)
	}
	if got := render("first\n" + strings.Repeat("a", maxLineChars+100)); !strings.Contains(got, "[100 more chars cut") {
		t.Errorf("100 hidden chars were kept:\n%s", got)
	}
}

func TestRenderUnits_NameOnlyListNamesTheFailuresCommand(t *testing.T) {
	t.Parallel()
	var units []Unit
	for i := range maxFullUnits + 2 {
		units = append(units, Unit{Location: "p", Name: fmt.Sprintf("Test%02d", i)})
	}
	var w bytes.Buffer
	renderUnitsWith(&w, units, maxFullUnits, failureHint("/logs/a.log"), nil)
	if want := "2 more failures are listed by name only; run `gx brief failures /logs/a.log` for their text"; !strings.Contains(w.String(), want) {
		t.Errorf("want %q in:\n%s", want, w.String())
	}
}

func TestReport_SlowestHeadingNeedsDurations(t *testing.T) {
	t.Parallel()
	var w bytes.Buffer
	renderSlowest(GoTest{}, &w, Outcome{}, nil, true)
	if w.Len() != 0 {
		t.Errorf("heading without durations:\n%s", w.String())
	}
}
