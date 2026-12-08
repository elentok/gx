package gitops

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

func decodeMergeResult(t *testing.T, stdout *bytes.Buffer) MergeResult {
	t.Helper()
	var result MergeResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}
	return result
}

func TestRunMerge_CleanFastForward(t *testing.T) {
	t.Parallel()
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"feature": "feature"})
	cmdtest.CommitFile(t, filepath.Join(repoDir, "feature"), "feature.txt", "hi")

	var stdout bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "feature", true, &stdout); err != nil {
		t.Fatalf("runMerge: %v", err)
	}

	result := decodeMergeResult(t, &stdout)
	if result.Status != "merged" {
		t.Errorf("Status = %q, want merged", result.Status)
	}

	head, err := git.HeadCommit(mainDir, "main")
	if err != nil {
		t.Fatalf("HeadCommit: %v", err)
	}
	if head.Subject != "add feature.txt" {
		t.Errorf("main tip subject = %q, want %q", head.Subject, "add feature.txt")
	}
}

func TestRunMerge_Diverged(t *testing.T) {
	t.Parallel()
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"feature": "feature"})
	cmdtest.CommitFile(t, filepath.Join(repoDir, "feature"), "feature.txt", "hi")
	cmdtest.CommitFile(t, mainDir, "main-only.txt", "diverge")

	var stdout bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "feature", true, &stdout); err != nil {
		t.Fatalf("runMerge: %v", err)
	}

	result := decodeMergeResult(t, &stdout)
	if result.Status != "needs_rebase" {
		t.Fatalf("Status = %q, want needs_rebase", result.Status)
	}
	if result.Branch != "feature" {
		t.Errorf("Branch = %q, want feature", result.Branch)
	}
	if result.Target != "main" {
		t.Errorf("Target = %q, want main", result.Target)
	}
	if result.WorktreePath != filepath.Join(repoDir, "feature") {
		t.Errorf("WorktreePath = %q, want %q", result.WorktreePath, filepath.Join(repoDir, "feature"))
	}
}

func TestRunMerge_ResolvesWorktreeDirNameToRealBranch(t *testing.T) {
	t.Parallel()
	// A nested branch name checked out under a shorter worktree dir name,
	// mirroring ralph-loop's iteration branches.
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"item-01": "ralph-loop/epic-item-01"})
	cmdtest.CommitFile(t, filepath.Join(repoDir, "item-01"), "work.txt", "hi")

	var stdout bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "item-01", true, &stdout); err != nil {
		t.Fatalf("runMerge: %v", err)
	}

	result := decodeMergeResult(t, &stdout)
	if result.Status != "merged" {
		t.Fatalf("Status = %q, want merged", result.Status)
	}
}

func TestRunMerge_NoMatchingWorktreeTreatsArgAsLiteralBranch(t *testing.T) {
	t.Parallel()
	_, mainDir := cmdtest.MergeTestRepo(t, map[string]string{})
	// A branch that exists but has no linked worktree of its own.
	testutil.MustGitExported(t, mainDir, "branch", "literal-branch")

	var stdout bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "literal-branch", true, &stdout); err != nil {
		t.Fatalf("runMerge: %v", err)
	}

	result := decodeMergeResult(t, &stdout)
	// literal-branch points at the same commit as main, so it's trivially a
	// fast-forward (a no-op merge); the point of this test is that
	// resolution didn't error out or mis-resolve for lack of a worktree.
	if result.Status != "merged" {
		t.Fatalf("Status = %q, want merged", result.Status)
	}
}

func TestRunMerge_TextOutput(t *testing.T) {
	t.Parallel()
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"feature": "feature"})
	cmdtest.CommitFile(t, filepath.Join(repoDir, "feature"), "feature.txt", "hi")

	var stdout bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "feature", false, &stdout); err != nil {
		t.Fatalf("runMerge: %v", err)
	}
	if got, want := stdout.String(), "merged onto main\n"; got != want {
		t.Errorf("text output = %q, want %q", got, want)
	}
}

func revParse(t *testing.T, dir, ref string) string {
	t.Helper()
	sha, err := git.RevParse(dir, ref)
	if err != nil {
		t.Fatalf("rev-parse %s: %v", ref, err)
	}
	return sha
}

// mergeEpicSetup registers repoDir as a project holding epic e, whose
// ticket.md carries completedAt when non-empty. Not parallel-safe (sets env).
func mergeEpicSetup(t *testing.T, repoDir, completedAt string) (ticketMD string) {
	t.Helper()
	projectDir := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "p", repoDir)
	fm := "status: open\n"
	if completedAt != "" {
		fm += "completed_at: " + completedAt + "\n"
	}
	if err := os.MkdirAll(filepath.Join(projectDir, "e"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(projectDir, "e"), "ticket.md", "---\n"+fm+"---\n\n# E\n")
	return filepath.Join(projectDir, "e", "ticket.md")
}

func TestRunMerge_EpicBranchStampsMergedAtOnly(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"e": "e"})
	ticketMD := mergeEpicSetup(t, repoDir, "")
	cmdtest.CommitFile(t, filepath.Join(repoDir, "e"), "e.txt", "hi")

	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "e", true, &bytes.Buffer{}); err != nil {
		t.Fatalf("runMerge: %v", err)
	}

	epic := tickets.LoadEpicTicketMD(filepath.Dir(ticketMD))
	if epic.MergedAt.IsZero() {
		t.Error("merged_at not stamped")
	}
	if !epic.CompletedAt.IsZero() {
		t.Errorf("completed_at = %v, want unstamped", epic.CompletedAt)
	}
}

func TestRunMerge_EpicBranchKeepsExistingCompletedAt(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"e": "e"})
	ticketMD := mergeEpicSetup(t, repoDir, "2026-01-02T03:04:05Z")
	cmdtest.CommitFile(t, filepath.Join(repoDir, "e"), "e.txt", "hi")

	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "e", true, &bytes.Buffer{}); err != nil {
		t.Fatalf("runMerge: %v", err)
	}

	epic := tickets.LoadEpicTicketMD(filepath.Dir(ticketMD))
	if epic.MergedAt.IsZero() {
		t.Error("merged_at not stamped")
	}
	if want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC); !epic.CompletedAt.Equal(want) {
		t.Errorf("completed_at = %v, want %v", epic.CompletedAt, want)
	}
}

func TestRunMerge_NeedsRebaseLeavesEpicUnmerged(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"e": "e"})
	ticketMD := mergeEpicSetup(t, repoDir, "")
	cmdtest.CommitFile(t, filepath.Join(repoDir, "e"), "e.txt", "hi")
	cmdtest.CommitFile(t, mainDir, "main-only.txt", "diverge")

	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "e", true, &bytes.Buffer{}); err != nil {
		t.Fatalf("runMerge: %v", err)
	}

	if epic := tickets.LoadEpicTicketMD(filepath.Dir(ticketMD)); !epic.MergedAt.IsZero() {
		t.Errorf("merged_at = %v, want unstamped", epic.MergedAt)
	}
}

func TestRunMerge_NonEpicBranchStampsNothing(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"feature": "feature"})
	ticketMD := mergeEpicSetup(t, repoDir, "")
	before, _ := os.ReadFile(ticketMD)
	cmdtest.CommitFile(t, filepath.Join(repoDir, "feature"), "feature.txt", "hi")

	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "feature", true, &bytes.Buffer{}); err != nil {
		t.Fatalf("runMerge: %v", err)
	}

	if after, _ := os.ReadFile(ticketMD); string(after) != string(before) {
		t.Errorf("ticket.md changed:\n%s", after)
	}
}

// writeEpics registers repoDir as a project holding one epic per entry of
// frontmatter and returns the project directory. Not parallel-safe (sets env).
func writeEpics(t *testing.T, repoDir string, frontmatter map[string]string) string {
	t.Helper()
	projectDir := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "p", repoDir)
	for name, fm := range frontmatter {
		dir := filepath.Join(projectDir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		testutil.WriteFile(t, dir, "ticket.md", "---\nstatus: open\n"+fm+"---\n\n# E\n")
	}
	return projectDir
}

func TestRunMerge_FindsTheBranchsEpic(t *testing.T) {
	const pr = "pr_number: 7\npr_url: https://example.test/pull/7\n"
	const design = "kind: map\nslices:\n  - {epic: des-2-impl, branch: des-impl}\n"
	cases := []struct {
		name    string
		epics   map[string]string
		branch  string
		refused bool
		stamped string // the one epic that gets merged_at
	}{
		{name: "folder name with PR", epics: map[string]string{"e": pr}, branch: "e", refused: true},
		{name: "renamed epic with PR", epics: map[string]string{"new": "branch_name: old\n" + pr}, branch: "old", refused: true},
		{name: "listed branch with PR", epics: map[string]string{"des": design, "des-2-impl": pr}, branch: "des-impl", refused: true},
		{name: "folder name of a listed-branch epic with PR", epics: map[string]string{"des": design, "des-2-impl": pr}, branch: "des-2-impl", refused: true},
		{name: "renamed epic", epics: map[string]string{"new": "branch_name: old\n"}, branch: "old", stamped: "new"},
		{name: "listed branch", epics: map[string]string{"des": design, "des-2-impl": ""}, branch: "des-impl", stamped: "des-2-impl"},
		{name: "folder wins over branch_name", epics: map[string]string{"a": "branch_name: e\n" + pr, "e": ""}, branch: "e", stamped: "e"},
		{name: "map is not matched", epics: map[string]string{"e": "kind: map\n"}, branch: "e"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{tc.branch: tc.branch})
			projectDir := writeEpics(t, repoDir, tc.epics)
			cmdtest.CommitFile(t, filepath.Join(repoDir, tc.branch), "work.txt", "hi")
			mainBefore, branchBefore := revParse(t, mainDir, "main"), revParse(t, mainDir, tc.branch)

			var stdout bytes.Buffer
			err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, tc.branch, true, &stdout)

			wantMain := branchBefore
			if tc.refused {
				wantMain = mainBefore
				if err == nil || !strings.Contains(err.Error(), "#7") || !strings.Contains(err.Error(), "https://example.test/pull/7") || !strings.Contains(err.Error(), "GitHub") {
					t.Errorf("err = %v, want a refusal naming pull request #7 and its URL", err)
				}
				if stdout.Len() != 0 {
					t.Errorf("stdout = %q, want nothing", stdout.String())
				}
			} else if err != nil {
				t.Fatalf("runMerge: %v", err)
			}
			if got := revParse(t, mainDir, "main"); got != wantMain {
				t.Errorf("main = %s, want %s", got, wantMain)
			}
			if got := revParse(t, mainDir, tc.branch); got != branchBefore {
				t.Errorf("branch moved from %s to %s", branchBefore, got)
			}
			for name := range tc.epics {
				stamped := !tickets.LoadEpicTicketMD(filepath.Join(projectDir, name)).MergedAt.IsZero()
				if want := name == tc.stamped; stamped != want {
					t.Errorf("epic %s merged_at stamped = %v, want %v", name, stamped, want)
				}
			}
		})
	}
}

func TestRunMerge_UnreadableTicketStoreMovesNothing(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"feature": "feature"})
	projectDir := writeEpics(t, repoDir, nil)
	cmdtest.CommitFile(t, filepath.Join(repoDir, "feature"), "feature.txt", "hi")
	mainBefore := revParse(t, mainDir, "main")
	// Traversable but not listable: the project is still found, its epics are not.
	if err := os.Chmod(projectDir, 0o300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(projectDir, 0o755); err != nil {
			t.Error(err)
		}
	})

	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "feature", true, &bytes.Buffer{}); err == nil {
		t.Error("runMerge succeeded, want an error")
	}
	if got := revParse(t, mainDir, "main"); got != mainBefore {
		t.Errorf("main moved from %s to %s", mainBefore, got)
	}
}

func TestRunMerge_LandsOnConfiguredTrunk(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"feature": "feature"})
	testutil.MustGitExported(t, mainDir, "branch", "develop")
	cmdtest.RegisterWithTrunk(t, repoDir, "develop")
	cmdtest.CommitFile(t, filepath.Join(repoDir, "feature"), "feature.txt", "hi")
	mainBefore := revParse(t, mainDir, "main")

	var stdout bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "feature", true, &stdout); err != nil {
		t.Fatalf("runMerge: %v", err)
	}

	if got, want := decodeMergeResult(t, &stdout), (MergeResult{Status: "merged", Target: "develop"}); got != want {
		t.Errorf("result = %+v, want %+v", got, want)
	}
	if got, want := revParse(t, mainDir, "develop"),
		revParse(t, mainDir, "feature"); got != want {
		t.Errorf("develop = %s, want feature tip %s", got, want)
	}
	if got := revParse(t, mainDir, "main"); got != mainBefore {
		t.Errorf("main moved from %s to %s", mainBefore, got)
	}
}

func TestRunMerge_TextOutputNamesConfiguredTrunk(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"feature": "feature"})
	testutil.MustGitExported(t, mainDir, "branch", "develop")
	cmdtest.RegisterWithTrunk(t, repoDir, "develop")
	cmdtest.CommitFile(t, filepath.Join(repoDir, "feature"), "feature.txt", "hi")
	cmdtest.CommitFile(t, mainDir, "main-only.txt", "x")
	testutil.MustGitExported(t, mainDir, "branch", "-f", "develop", "main")

	var stdout bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "feature", false, &stdout); err != nil {
		t.Fatalf("runMerge: %v", err)
	}
	if got := stdout.String(); !strings.HasPrefix(got, "needs rebase: feature onto develop\n") {
		t.Errorf("text output = %q, want needs rebase onto develop", got)
	}
}

func TestRunMerge_UnregisteredRepoUsesDetectedDefault(t *testing.T) {
	cmdtest.IsolateTicketStore(t)
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"feature": "feature"})
	cmdtest.CommitFile(t, filepath.Join(repoDir, "feature"), "feature.txt", "hi")

	var stdout bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "feature", true, &stdout); err != nil {
		t.Fatalf("runMerge: %v", err)
	}
	if got, want := decodeMergeResult(t, &stdout), (MergeResult{Status: "merged", Target: "main"}); got != want {
		t.Errorf("result = %+v, want %+v", got, want)
	}
}

func TestRunMerge_MissingTrunkFailsWithSharedError(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"feature": "feature"})
	cmdtest.RegisterWithTrunk(t, repoDir, "develop")
	cmdtest.CommitFile(t, filepath.Join(repoDir, "feature"), "feature.txt", "hi")
	mainBefore := revParse(t, mainDir, "main")

	var stdout bytes.Buffer
	err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "feature", true, &stdout)
	var missing *ticketgit.ErrTrunkMissing
	if !errors.As(err, &missing) || missing.Trunk != "develop" {
		t.Fatalf("err = %v, want ErrTrunkMissing for develop", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing", stdout.String())
	}
	if got := revParse(t, mainDir, "main"); got != mainBefore {
		t.Errorf("main moved from %s to %s", mainBefore, got)
	}
}
