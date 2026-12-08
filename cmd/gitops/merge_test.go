package gitops

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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

// ticketCommit commits a new file with a Ralph-Loop-Ticket line.
func ticketCommit(t *testing.T, dir, subject, ticket string) {
	t.Helper()
	testutil.WriteFile(t, dir, subject+".txt", subject)
	testutil.MustGitExported(t, dir, "add", ".")
	testutil.MustGitExported(t, dir, "commit", "-m", subject, "-m", "Ralph-Loop-Ticket: "+ticket)
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, stderr, err := git.Run(dir, nil, args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, stderr)
	}
	return strings.TrimSpace(out)
}

func TestRunMerge_SquashesTicketCommits(t *testing.T) {
	cases := []struct {
		name    string
		epics   map[string]string // nil: the repo has no project
		branch  string
		subject string
		refs    []string // saved tips, under refs/gx/squashed/
		stamped string   // the epic that gets merged_at
		diverge bool
	}{
		{name: "epic", epics: map[string]string{"e": ""}, branch: "e", subject: "e: E", refs: []string{"e"}, stamped: "e"},
		{name: "trunk ahead", epics: map[string]string{"e": ""}, branch: "e", subject: "e: E", refs: []string{"e"}, diverge: true},
		{name: "renamed epic", epics: map[string]string{"new": "branch_name: old\n"}, branch: "old", subject: "new: E", refs: []string{"new", "old"}, stamped: "new"},
		{name: "listed branch", epics: map[string]string{"des": "kind: map\nslices:\n  - {epic: des-2-impl, branch: des-impl}\n", "des-2-impl": ""}, branch: "des-impl", subject: "des-2-impl: E", refs: []string{"des-2-impl", "des-impl"}, stamped: "des-2-impl"},
		{name: "no epic", branch: "feature", subject: "feature: squashed commits", refs: []string{"feature"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{tc.branch: tc.branch})
			projectDir := ""
			if tc.epics != nil {
				projectDir = writeEpics(t, repoDir, tc.epics)
			} else {
				cmdtest.IsolateTicketStore(t)
			}
			branchDir := filepath.Join(repoDir, tc.branch)
			base := revParse(t, mainDir, "main")
			ticketCommit(t, branchDir, "first", "x/01")
			cmdtest.CommitFile(t, branchDir, "fixup.txt", "no ticket line")
			ticketCommit(t, branchDir, "second", "x/02")
			oldTip := revParse(t, mainDir, tc.branch)
			if tc.diverge {
				cmdtest.CommitFile(t, mainDir, "main-only.txt", "diverge")
			}
			mainBefore := revParse(t, mainDir, "main")
			testutil.WriteFile(t, branchDir, "first.txt", "uncommitted")
			testutil.WriteFile(t, branchDir, "untracked.txt", "new")
			statusBefore := gitOut(t, branchDir, "status", "--porcelain")

			var stdout bytes.Buffer
			if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, tc.branch, true, &stdout); err != nil {
				t.Fatalf("runMerge: %v", err)
			}

			wantStatus, wantMain := "merged", revParse(t, mainDir, tc.branch)
			if tc.diverge {
				wantStatus, wantMain = "needs_rebase", mainBefore
			}
			if got := decodeMergeResult(t, &stdout).Status; got != wantStatus {
				t.Errorf("status = %q, want %q", got, wantStatus)
			}
			if got := revParse(t, mainDir, "main"); got != wantMain {
				t.Errorf("main = %s, want %s", got, wantMain)
			}
			if got := revParse(t, mainDir, tc.branch+"^"); got != base {
				t.Errorf("squash parent = %s, want %s", got, base)
			}
			wantMessage := tc.subject + "\n\nSquashed commits:\n- first\n- second\n\nRalph-Loop-Ticket: x/01\nRalph-Loop-Ticket: x/02"
			if got := gitOut(t, mainDir, "log", "-1", "--format=%B", tc.branch); got != wantMessage {
				t.Errorf("message = %q, want %q", got, wantMessage)
			}
			if got := gitOut(t, mainDir, "log", "-1", "--format=%(trailers:key=Ralph-Loop-Ticket,valueonly)", tc.branch); got != "x/01\nx/02" {
				t.Errorf("trailers = %q, want x/01 and x/02", got)
			}
			for _, ref := range tc.refs {
				if got := gitOut(t, mainDir, "for-each-ref", "--format=%(objectname)", "refs/gx/squashed/"+ref); got != oldTip {
					t.Errorf("saved tip %s = %q, want %s", ref, got, oldTip)
				}
			}
			if got := gitOut(t, branchDir, "status", "--porcelain"); got != statusBefore {
				t.Errorf("status = %q, want %q", got, statusBefore)
			}
			if got, err := os.ReadFile(filepath.Join(branchDir, "first.txt")); err != nil || string(got) != "uncommitted" {
				t.Errorf("first.txt = %q, %v; want the uncommitted content", got, err)
			}
			if tc.stamped != "" && tickets.LoadEpicTicketMD(filepath.Join(projectDir, tc.stamped)).MergedAt.IsZero() {
				t.Errorf("epic %s merged_at not stamped", tc.stamped)
			}
		})
	}
}

func TestRunMerge_SquashAgainKeepsSubjectsAndSavedTips(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"old": "old"})
	writeEpics(t, repoDir, map[string]string{"new": "branch_name: old\n"})
	branchDir := filepath.Join(repoDir, "old")
	var oldTips []string
	squash := func() {
		t.Helper()
		oldTips = append(oldTips, revParse(t, mainDir, "old"))
		cmdtest.CommitFile(t, mainDir, fmt.Sprintf("main-%d.txt", len(oldTips)), "diverge")
		var stdout bytes.Buffer
		if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "old", true, &stdout); err != nil {
			t.Fatalf("runMerge: %v", err)
		}
		if got := decodeMergeResult(t, &stdout).Status; got != "needs_rebase" {
			t.Fatalf("status = %q, want needs_rebase", got)
		}
	}

	ticketCommit(t, branchDir, "first", "x/01")
	ticketCommit(t, branchDir, "second", "x/02")
	squash()
	ticketCommit(t, branchDir, "third", "x/03")
	squash()
	// The rebased copy of the squash commit must give the same subjects.
	testutil.MustGitExported(t, branchDir, "rebase", "main")
	ticketCommit(t, branchDir, "fourth", "x/04")
	squash()

	wantMessage := "new: E\n\nSquashed commits:\n- first\n- second\n- third\n- fourth\n\n" +
		"Ralph-Loop-Ticket: x/01\nRalph-Loop-Ticket: x/02\nRalph-Loop-Ticket: x/03\nRalph-Loop-Ticket: x/04"
	if got := gitOut(t, mainDir, "log", "-1", "--format=%B", "old"); got != wantMessage {
		t.Errorf("message = %q, want %q", got, wantMessage)
	}
	if got := gitOut(t, mainDir, "log", "-1", "--format=%(trailers:key=Ralph-Loop-Ticket,valueonly)", "old"); got != "x/01\nx/02\nx/03\nx/04" {
		t.Errorf("trailers = %q, want x/01 to x/04", got)
	}
	saved := gitOut(t, mainDir, "for-each-ref", "--format=%(refname)", "refs/gx/squashed/")
	for i, tip := range oldTips {
		if got := gitOut(t, mainDir, "for-each-ref", "--contains", tip, "refs/gx/squashed/"); got == "" {
			t.Errorf("old tip %d (%s) is not reachable from %q", i, tip, saved)
		}
	}
}

func TestRunMerge_KeepsCommitsOfOtherBranches(t *testing.T) {
	cases := []struct {
		name    string
		epic    string // frontmatter of epic "e"
		commits func(t *testing.T, dir string)
		refused bool
	}{
		{name: "no ticket line", commits: func(t *testing.T, dir string) {
			cmdtest.CommitFile(t, dir, "a.txt", "a")
			cmdtest.CommitFile(t, dir, "b.txt", "b")
		}},
		{name: "one ticket commit", commits: func(t *testing.T, dir string) {
			ticketCommit(t, dir, "only", "e/01")
		}},
		{name: "pull request epic", epic: "pr_number: 7\n", refused: true, commits: func(t *testing.T, dir string) {
			ticketCommit(t, dir, "first", "e/01")
			ticketCommit(t, dir, "second", "e/02")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"e": "e"})
			writeEpics(t, repoDir, map[string]string{"e": tc.epic})
			tc.commits(t, filepath.Join(repoDir, "e"))
			tip := revParse(t, mainDir, "e")

			err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "e", true, &bytes.Buffer{})
			if (err != nil) != tc.refused {
				t.Fatalf("err = %v, want refused = %v", err, tc.refused)
			}

			if got := revParse(t, mainDir, "e"); got != tip {
				t.Errorf("branch = %s, want %s", got, tip)
			}
			if !tc.refused && revParse(t, mainDir, "main") != tip {
				t.Errorf("main did not fast-forward to %s", tip)
			}
			if got := gitOut(t, mainDir, "for-each-ref", "refs/gx/squashed"); got != "" {
				t.Errorf("saved tips = %q, want none", got)
			}
		})
	}
}

func mergeJSON(t *testing.T, mainDir, branch string) MergeResult {
	t.Helper()
	var stdout bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, branch, true, &stdout); err != nil {
		t.Fatalf("runMerge %s: %v", branch, err)
	}
	return decodeMergeResult(t, &stdout)
}

// assertRebaseReplaysOwnCommit runs the rebase a stacked result asks for.
func assertRebaseReplaysOwnCommit(t *testing.T, branchDir, point, subject string) {
	t.Helper()
	testutil.MustGitExported(t, branchDir, "rebase", "--onto", "main", point)
	if got := gitOut(t, branchDir, "log", "--format=%s", "main..HEAD"); got != subject {
		t.Errorf("replayed commits = %q, want %q", got, subject)
	}
}

func TestRunMerge_StackedBranchAfterTheFirstMerged(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"a": "a", "b": "b"})
	writeEpics(t, repoDir, map[string]string{"a": "", "b": ""})
	aDir, bDir := filepath.Join(repoDir, "a"), filepath.Join(repoDir, "b")
	ticketCommit(t, aDir, "a1", "a/01")
	ticketCommit(t, aDir, "a2", "a/02")
	aTip := revParse(t, mainDir, "a")
	testutil.MustGitExported(t, bDir, "reset", "--hard", "a")
	ticketCommit(t, bDir, "b1", "b/01")
	ticketCommit(t, bDir, "b2", "b/02")
	bTip := revParse(t, mainDir, "b")
	if got := mergeJSON(t, mainDir, "a").Status; got != "merged" {
		t.Fatalf("a status = %q, want merged", got)
	}

	result := mergeJSON(t, mainDir, "b")

	if result.Status != "needs_rebase" || result.StartingPoint != aTip {
		t.Errorf("result = %+v, want needs_rebase with starting point %s", result, aTip)
	}
	if got := revParse(t, mainDir, "b^"); got != aTip {
		t.Errorf("squash parent = %s, want %s", got, aTip)
	}
	wantMessage := "b: E\n\nSquashed commits:\n- b1\n- b2\n\nRalph-Loop-Ticket: b/01\nRalph-Loop-Ticket: b/02"
	if got := gitOut(t, mainDir, "log", "-1", "--format=%B", "b"); got != wantMessage {
		t.Errorf("message = %q, want %q", got, wantMessage)
	}
	if got := gitOut(t, mainDir, "for-each-ref", "--format=%(objectname)", "refs/gx/squashed/b"); got != bTip {
		t.Errorf("saved tip = %q, want %s", got, bTip)
	}
	var text bytes.Buffer
	if err := runMerge(config.DirsFrom(cmdtest.EnvFor(t)), mainDir, "b", false, &text); err != nil {
		t.Fatalf("runMerge: %v", err)
	}
	if want := "starting point: " + aTip + "\n"; !strings.Contains(text.String(), want) {
		t.Errorf("text output = %q, want it to hold %q", text.String(), want)
	}
	assertRebaseReplaysOwnCommit(t, bDir, aTip, "b: E")
}

func TestRunMerge_StackedOnASquashThatWasRebasedLater(t *testing.T) {
	cases := []struct {
		name, folder, frontmatter string // the first epic, on branch "a"
	}{
		{name: "branch is the folder name", folder: "a"},
		{name: "branch is not the folder name", folder: "first", frontmatter: "branch_name: a\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"a": "a", "b": "b"})
			writeEpics(t, repoDir, map[string]string{tc.folder: tc.frontmatter, "b": ""})
			aDir, bDir := filepath.Join(repoDir, "a"), filepath.Join(repoDir, "b")
			ticketCommit(t, aDir, "a1", tc.folder+"/01")
			ticketCommit(t, aDir, "a2", tc.folder+"/02")
			cmdtest.CommitFile(t, mainDir, "main-only.txt", "diverge")
			mergeJSON(t, mainDir, "a")
			squash := revParse(t, mainDir, "a")
			testutil.MustGitExported(t, bDir, "reset", "--hard", "a")
			ticketCommit(t, bDir, "b1", "b/01")
			ticketCommit(t, bDir, "b2", "b/02")
			testutil.MustGitExported(t, aDir, "rebase", "main")
			testutil.WriteFile(t, aDir, "a1.txt", "resolved differently")
			testutil.MustGitExported(t, aDir, "commit", "-a", "--amend", "--no-edit")
			if got := mergeJSON(t, mainDir, "a").Status; got != "merged" {
				t.Fatalf("a status = %q, want merged", got)
			}

			result := mergeJSON(t, mainDir, "b")

			if result.Status != "needs_rebase" || result.StartingPoint != squash {
				t.Errorf("result = %+v, want needs_rebase with starting point %s", result, squash)
			}
			assertRebaseReplaysOwnCommit(t, bDir, squash, "b: E")
		})
	}
}

func TestRunMerge_OwnTicketLinesAndSavedTipsAreNoStartingPoint(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"old": "old"})
	writeEpics(t, repoDir, map[string]string{"new": "branch_name: old\n"})
	branchDir := filepath.Join(repoDir, "old")
	ticketCommit(t, branchDir, "first", "old/01")
	ticketCommit(t, branchDir, "second", "old/02")
	firstTip := revParse(t, mainDir, "old")
	cmdtest.CommitFile(t, mainDir, "main-only.txt", "diverge")
	base := revParse(t, mainDir, "old~2")
	mergeJSON(t, mainDir, "old")
	ticketCommit(t, branchDir, "third", "new/03")

	assertSquashedWhole := func(files string) {
		t.Helper()
		if got := mergeJSON(t, mainDir, "old").StartingPoint; got != "" {
			t.Errorf("starting point = %s, want none", got)
		}
		if got := revParse(t, mainDir, "old^"); got != base {
			t.Errorf("squash parent = %s, want %s", got, base)
		}
		if got := gitOut(t, mainDir, "diff", "--name-only", base, "old"); got != files {
			t.Errorf("files = %q, want %q", got, files)
		}
	}
	assertSquashedWhole("first.txt\nsecond.txt\nthird.txt")

	// firstTip is now also saved under "-earlier/", by commit id only.
	testutil.MustGitExported(t, branchDir, "reset", "--hard", firstTip)
	assertSquashedWhole("first.txt\nsecond.txt")
}

func TestRunMerge_StackedOnAnUnsquashedEpic(t *testing.T) {
	repoDir, mainDir := cmdtest.MergeTestRepo(t, map[string]string{"a": "a", "b": "b"})
	writeEpics(t, repoDir, map[string]string{"a": "", "b": ""})
	aDir, bDir := filepath.Join(repoDir, "a"), filepath.Join(repoDir, "b")
	ticketCommit(t, aDir, "a1", "a/01")
	ticketCommit(t, aDir, "a2", "a/02")
	testutil.MustGitExported(t, bDir, "reset", "--hard", "a")
	ticketCommit(t, bDir, "b1", "b/01")
	base := revParse(t, mainDir, "main")
	cmdtest.CommitFile(t, mainDir, "main-only.txt", "diverge")

	if got := mergeJSON(t, mainDir, "b").StartingPoint; got != "" {
		t.Errorf("b starting point = %s, want none", got)
	}
	// b's saved tip now holds a's commits too.
	if got := mergeJSON(t, mainDir, "a").StartingPoint; got != "" {
		t.Errorf("a starting point = %s, want none", got)
	}
	if got := revParse(t, mainDir, "a^"); got != base {
		t.Errorf("a squash parent = %s, want %s", got, base)
	}
	if got := gitOut(t, mainDir, "diff", "--name-only", base, "a"); got != "a1.txt\na2.txt" {
		t.Errorf("a files = %q, want a1.txt and a2.txt", got)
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
