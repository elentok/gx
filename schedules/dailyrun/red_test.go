package dailyrun_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/schedules/dailyrun"
	"github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/ticketwrite"
)

// redRun is a red check with two failing go tests; rerunPasses is the fake
// rerun's answer and the returned slice records every rerun's args.
func redRun(rerunPasses bool) (dailyrun.RedRun, *[][]string) {
	var reruns [][]string
	run := dailyrun.FailedRun{
		Tool: brief.GoTest{}, Args: []string{"./..."}, Dir: "/tree",
		Failed: []string{"ex.com/b.TestB", "ex.com/a.TestA"},
		Units: []brief.Unit{
			{Location: "ex.com/a", Name: "TestA", Kind: brief.KindTest, FailLine: "a_test.go:7"},
			{Location: "ex.com/b", Name: "TestB", Kind: brief.KindTest, Text: "\n  boom\nmore"},
			{Location: "ex.com/c", Name: "TestC", Kind: brief.KindTest, FailLine: "c_test.go:1"},
		},
	}
	return dailyrun.RedRun{
		Schedule: "nightly", Commit: "abc1234", Output: "http://out/1", Exit: 1,
		Kinds: []dailyrun.RedKind{{Kind: "test", Runs: []dailyrun.FailedRun{run}}},
		Rerun: func(_ brief.Tool, args []string, _ string) bool {
			reruns = append(reruns, args)
			return rerunPasses
		},
	}, &reruns
}

func TestBuildRedTicket_RerunPassingIsAFlakeAndRerunFailingIsRealFailure(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		passes bool
		label  string
	}{{true, dailyrun.LabelFlake}, {false, dailyrun.LabelRealFailure}} {
		r, reruns := redRun(tc.passes)

		got := dailyrun.BuildRedTicket(r)

		if got.Label != tc.label {
			t.Errorf("rerun passes=%v: label = %q, want %q", tc.passes, got.Label, tc.label)
		}
		if len(*reruns) != 1 {
			t.Fatalf("reruns = %q, want exactly one", *reruns)
		}
		args := strings.Join((*reruns)[0], " ")
		if strings.Contains(args, "TestC") || !strings.Contains(args, "TestA") || !strings.Contains(args, "TestB") {
			t.Errorf("rerun args = %q, want only the failing tests", args)
		}
	}
}

func TestBuildRedTicket_NoNamesOrNoRerunIsNotRerun(t *testing.T) {
	t.Parallel()
	noNames, reruns := redRun(true)
	noNames.Kinds = []dailyrun.RedKind{{Kind: "lint"}, {Kind: "format"}}
	noRerunTool, reruns2 := redRun(true)
	noRerunTool.Kinds[0].Runs[0].Tool = brief.Tsc{}

	for name, r := range map[string]dailyrun.RedRun{"no names": noNames, "tool without rerun": noRerunTool} {
		got := dailyrun.BuildRedTicket(r)
		if got.Label != dailyrun.LabelNotRerun {
			t.Errorf("%s: label = %q, want %q", name, got.Label, dailyrun.LabelNotRerun)
		}
		if !strings.Contains(got.Problem, "does not name failing tests") {
			t.Errorf("%s: problem lacks the explanation:\n%s", name, got.Problem)
		}
		if !strings.HasPrefix(got.Key, "nightly|") || !strings.HasSuffix(got.Key, "|exit 1") {
			t.Errorf("%s: key = %q, want schedule, kind and exit code", name, got.Key)
		}
	}
	if len(*reruns)+len(*reruns2) != 0 {
		t.Errorf("reruns = %q %q, want none", *reruns, *reruns2)
	}
	if got := dailyrun.BuildRedTicket(noNames).Key; got != "nightly|format,lint|exit 1" {
		t.Errorf("key = %q", got)
	}
}

func TestBuildRedTicket_KeyIgnoresNameOrder(t *testing.T) {
	t.Parallel()
	a, _ := redRun(true)
	b, _ := redRun(true)
	slicesReverse(b.Kinds[0].Runs[0].Failed)
	other, _ := redRun(true)
	other.Kinds[0].Runs[0].Failed = []string{"ex.com/a.TestA"}

	if ka, kb := dailyrun.BuildRedTicket(a).Key, dailyrun.BuildRedTicket(b).Key; ka != kb {
		t.Errorf("keys differ for the same set: %q vs %q", ka, kb)
	}
	if dailyrun.BuildRedTicket(a).Key == dailyrun.BuildRedTicket(other).Key {
		t.Error("a different set must give another key")
	}
}

func slicesReverse(s []string) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

func TestBuildRedTicket_BodyHoldsTestsFailureLinesCommitAndLink(t *testing.T) {
	t.Parallel()
	r, _ := redRun(false)

	got := dailyrun.BuildRedTicket(r).Problem

	for _, want := range []string{"`ex.com/a.TestA`: a_test.go:7", "`ex.com/b.TestB`: boom", "abc1234", "http://out/1"} {
		if !strings.Contains(got, want) {
			t.Errorf("problem lacks %q:\n%s", want, got)
		}
	}
}

func TestBuildRedTicket_RepeatNotesTheTicketAndFilesNoSecondOne(t *testing.T) {
	t.Parallel()
	epic := filepath.Join(t.TempDir(), "proj", "test-health")
	file := func(passes bool, day string) {
		r, _ := redRun(passes)
		tk := dailyrun.BuildRedTicket(r)
		_, err := recovery.FileKeyed(epic, ticketwrite.FollowUp{Slug: tk.Slug, Title: tk.Title, Source: "S.", Problem: tk.Problem, SuggestedFix: "F.", Key: tk.Key}, tk.Note("def5678", day))
		if err != nil {
			t.Fatal(err)
		}
	}

	file(false, "2026-12-14")
	file(false, "2026-12-15")

	files, err := filepath.Glob(filepath.Join(epic, "issues", "*.md"))
	if err != nil || len(files) != 1 {
		t.Fatalf("tickets = %q, %v; want one", files, err)
	}
	raw, _ := os.ReadFile(files[0])
	if !strings.Contains(string(raw), "Seen again on 2026-12-15 at trunk commit def5678") {
		t.Errorf("no seen-again note:\n%s", raw)
	}
}
