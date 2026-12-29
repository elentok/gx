package finishrefusal

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/testutil"
)

const log = "/logs/check-test.log"

// failing is a failed run of n tests, pkg.TestN0 and up.
func failing(n int) (check.Record, []string) {
	var names []string
	for i := range n {
		names = append(names, fmt.Sprintf("pkg.TestN%d", i))
	}
	return check.Record{Kinds: []check.KindRecord{{Kind: "test", Status: check.StatusFail, Failed: names, Log: log}}}, names
}

// epicWith files one open follow-up per problem, and returns an epic folder of
// the same project.
func epicWith(t *testing.T, problems ...string) string {
	t.Helper()
	project := filepath.Join(t.TempDir(), "p")
	testutil.WriteFile(t, project, "follow-ups/ticket.md", "---\nstatus: open\n---\n\n# Follow-ups\n")
	for i, problem := range problems {
		id := fmt.Sprint(10 + i)
		testutil.WriteFile(t, project, "follow-ups/issues/"+id+"-x.md", "---\nid: \""+id+"\"\nstatus: open\ntype: research\n---\n\n# Flake\n\n## Problem\n"+problem+"\n")
	}
	return filepath.Join(project, "e")
}

func TestTooFew_ManyFailuresNamesTheLogAndKnownFailuresFirst(t *testing.T) {
	t.Parallel()
	run, names := failing(70)

	msg := fmt.Sprint(TooFew("p:e/01", epicWith(t), run, names, names, 70, 0))

	for _, want := range []string{"70 test(s)", log, "--known-failures", "at least 70 follow-up address(es), got 0"} {
		if !strings.Contains(msg, want) {
			t.Errorf("err = %s, want %q", msg, want)
		}
	}
	if strings.Index(msg, "--known-failures") > strings.Index(msg, "--check-failures") {
		t.Errorf("err = %s, want --known-failures before --check-failures", msg)
	}
}

func TestTooFew_OneFailureNamesOnlyCheckFailures(t *testing.T) {
	t.Parallel()
	run, names := failing(1)

	msg := fmt.Sprint(TooFew("p:e/01", epicWith(t), run, names, names, 1, 0))

	if !strings.Contains(msg, log) || !strings.Contains(msg, "--check-failures") || strings.Contains(msg, "--known-failures") {
		t.Errorf("err = %s, want the log, --check-failures and no --known-failures", msg)
	}
}

func TestUncovered_ListsAtMostFiveNames(t *testing.T) {
	t.Parallel()
	run, names := failing(70)

	msg := fmt.Sprint(Uncovered("p:e/01", epicWith(t), run, names))

	for _, want := range []string{"do not name these failing tests", "70 uncovered", "pkg.TestN4 and 65 more", log} {
		if !strings.Contains(msg, want) {
			t.Errorf("err = %s, want %q", msg, want)
		}
	}
	if strings.Contains(msg, "pkg.TestN5") {
		t.Errorf("err = %s, want no sixth name", msg)
	}
}

func TestFlakeHint_OneLinePerFollowUp(t *testing.T) {
	t.Parallel()
	_, names := failing(70)

	hint := flakeHint(epicWith(t, "pkg.TestN0 pkg.TestN1 pkg.TestN2 fail."), names)

	want := `known flake: p:follow-ups/10 (pkg.TestN0) matched "pkg.TestN0" and 2 more test(s)`
	if !strings.Contains(hint, want) || strings.Count(hint, "known flake:") != 1 {
		t.Errorf("hint = %s, want only the line %s", hint, want)
	}
}

func TestFlakeHint_ListsAtMostTenFollowUps(t *testing.T) {
	t.Parallel()
	_, names := failing(12)
	problems := make([]string, len(names))
	for i, name := range names {
		problems[i] = name + " fails."
	}

	hint := flakeHint(epicWith(t, problems...), names)

	if strings.Count(hint, "known flake:") != 10 || !strings.Contains(hint, "and 2 more follow-up(s) matched") {
		t.Errorf("hint = %s, want 10 lines and a count of 2 more", hint)
	}
}
