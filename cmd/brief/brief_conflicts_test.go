package brief

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	// A conflicting merge exits 1; the test only needs the resulting state.
	_ = c.Run()
}

// divergedRepo has main and side changing the same line of a.txt, with main
// checked out.
func divergedRepo(t *testing.T) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "a.txt", "one\ntwo\nthree\n")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-m", "base")
	gitIn(t, repo, "checkout", "-b", "side")
	testutil.WriteFile(t, repo, "a.txt", "one\nside\nthree\n")
	gitIn(t, repo, "commit", "-am", "side")
	gitIn(t, repo, "checkout", "main")
	testutil.WriteFile(t, repo, "a.txt", "one\nmain\nthree\n")
	gitIn(t, repo, "commit", "-am", "main")
	return repo
}

func TestBrief_ConflictsShowsHunkSizesAndTheStoppedCommit(t *testing.T) {
	repo := divergedRepo(t)
	gitIn(t, repo, "checkout", "side")
	gitIn(t, repo, "-c", "merge.conflictstyle=diff3", "rebase", "main")

	out, code := runBriefCmd(t, repo, "conflicts")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	log := exec.Command("git", "log", "-1", "--format=%h %s", "side")
	log.Dir = repo
	stopped, err := log.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"(rebase, stopped on " + strings.TrimSpace(string(stopped)) + ")", "a.txt (1 hunk(s))", "2:<<<<<<< (ours 1, base 1, theirs 1)"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	// An unmerged path has several index entries; each marker still counts once.
	out, code = runBriefCmd(t, repo, "conflicts", "--check")
	if code != 1 || !strings.Contains(out, "4 leftover marker line(s) in 1 file(s)") {
		t.Fatalf("--check mid-conflict: exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_ConflictsCheckFindsCommittedLeftoverMarkers(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "a b.txt", "one\n<<<<<<< HEAD\nours\n||||||| base\n=======\n>>>>>>> side\n")
	testutil.WriteFile(t, repo, "ok.md", "==========\n  <<<<<<< indented\n")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-m", "bad resolution")

	out, code := runBriefCmd(t, repo, "conflicts", "--check")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	for _, want := range []string{"4 leftover marker line(s) in 1 file(s)", "a b.txt (4): 2:<<<<<<< 4:||||||| 5:======= 6:>>>>>>>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "ok.md") {
		t.Errorf("ok.md has no markers:\n%s", out)
	}
}

func TestBrief_ConflictsCheckCleanTreeExitsZero(t *testing.T) {
	repo := divergedRepo(t)

	out, code := runBriefCmd(t, repo, "conflicts", "--check")
	if code != 0 || !strings.Contains(out, "no conflict markers") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_ConflictsRejectsUnknownArgs(t *testing.T) {
	repo := testutil.TempRepo(t)

	out, code := runBriefCmd(t, repo, "conflicts", "--chek")
	if code != 2 || !strings.Contains(out, "conflicts takes only --check") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_ConflictsListsUnmergedFilesWithMarkerLines(t *testing.T) {
	repo := divergedRepo(t)
	// Pinned: a user's merge.conflictstyle=diff3 adds a base section and shifts the lines.
	gitIn(t, repo, "-c", "merge.conflictstyle=merge", "merge", "side")

	out, code := runBriefCmd(t, repo, "conflicts")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	for _, want := range []string{"a.txt", "merge", "2:<<<<<<<", "3| main", "4:=======", "5| side", "6:>>>>>>>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestBrief_ConflictsCleanTreeExitsZero(t *testing.T) {
	repo := testutil.TempRepo(t)
	out, code := runBriefCmd(t, repo, "conflicts")
	if code != 0 || !strings.Contains(out, "no conflicts") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}
