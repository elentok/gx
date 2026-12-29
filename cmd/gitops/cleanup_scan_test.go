package gitops

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/ticketgit"
)

// scanEnv builds the Env of a `cleanup scan` run in dir that writes stdout.
func scanEnv(t *testing.T, dir string, stdout *bytes.Buffer) cmdbase.Env {
	t.Helper()
	return cmdbase.Env{
		Stdout: stdout,
		Stderr: bytes.NewBuffer(nil),
		Getwd:  func() (string, error) { return dir, nil },
		Env:    cmdtest.EnvFor(t),
	}
}

func writeCleanupScanTicket(t *testing.T, projectDir, epic, filename, id, status, ticketType string) {
	t.Helper()
	path := filepath.Join(projectDir, epic, "issues", filename)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	cmdtest.EnsureIssueEpic(t, path)
	content := "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: " + ticketType + "\n---\nBody.\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestExecute_CleanupScan_EpicsJSON(t *testing.T) {
	dir := testutil.TempRepo(t)
	project := cmdtest.StoreProjectFor(t, dir)

	// epic-done-merged-review-done: all tickets done, branch merged (no
	// extra commits so it's trivially an ancestor of main), has a done
	// code-review ticket.
	writeCleanupScanTicket(t, project, "epic-done-merged-review-done", "01-work.md", "01", "done", "implement")
	writeCleanupScanTicket(t, project, "epic-done-merged-review-done", "02-review.md", "02", "done", "code-review")
	testutil.MustGitExported(t, dir, "branch", "epic-done-merged-review-done")

	// epic-done-unmerged-review-pending: all tickets done except the
	// code-review ticket; branch has an unmerged commit.
	writeCleanupScanTicket(t, project, "epic-done-unmerged-review-pending", "01-work.md", "01", "done", "implement")
	writeCleanupScanTicket(t, project, "epic-done-unmerged-review-pending", "02-review.md", "02", "open", "code-review")
	testutil.MustGitExported(t, dir, "checkout", "-b", "epic-done-unmerged-review-pending")
	testutil.WriteFile(t, dir, "unmerged.txt", "wip")
	testutil.MustGitExported(t, dir, "add", "unmerged.txt")
	testutil.MustGitExported(t, dir, "commit", "-m", "unmerged work")
	testutil.MustGitExported(t, dir, "checkout", "main")

	// epic-open-no-review: has an open ticket and no code-review ticket at all.
	writeCleanupScanTicket(t, project, "epic-open-no-review", "01-work.md", "01", "open", "implement")

	// epic-stamped-branch-deleted: merged_at stamped, branch already gone.
	writeCleanupScanTicket(t, project, "epic-stamped-branch-deleted", "01-work.md", "01", "done", "implement")
	if err := epicstamp.StampEpicMerged(filepath.Join(project, "epic-stamped-branch-deleted"), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)

	if err := cmdtest.Run(t, env, []string{"cleanup", "scan", "--json"}, NewCleanup(Deps{Env: env})); err != nil {
		t.Fatalf("execute cleanup scan --json: %v", err)
	}

	var result cleanupscan.Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal output: %v\noutput: %s", err, stdout.String())
	}

	byName := map[string]cleanupscan.EpicScan{}
	for _, e := range result.Epics {
		byName[e.Name] = e
	}

	if got, want := byName["epic-done-merged-review-done"], (cleanupscan.EpicScan{
		Name: "epic-done-merged-review-done", AllDone: true, MergedToTrunk: true,
		HasCodeReviewTicket: true, CodeReviewDone: true,
	}); got != want {
		t.Errorf("epic-done-merged-review-done = %+v, want %+v", got, want)
	}

	if got, want := byName["epic-done-unmerged-review-pending"], (cleanupscan.EpicScan{
		Name: "epic-done-unmerged-review-pending", AllDone: false, MergedToTrunk: false,
		HasCodeReviewTicket: true, CodeReviewDone: false,
	}); got != want {
		t.Errorf("epic-done-unmerged-review-pending = %+v, want %+v", got, want)
	}

	if got, want := byName["epic-open-no-review"], (cleanupscan.EpicScan{
		Name: "epic-open-no-review", AllDone: false, MergedToTrunk: false,
		HasCodeReviewTicket: false, CodeReviewDone: false,
	}); got != want {
		t.Errorf("epic-open-no-review = %+v, want %+v", got, want)
	}

	if got := byName["epic-stamped-branch-deleted"]; !got.AllDone || !got.MergedToTrunk {
		t.Errorf("epic-stamped-branch-deleted = %+v, want done and merged", got)
	}
}

func scanJSON(t *testing.T, dir string) cleanupscan.Result {
	t.Helper()
	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)
	if err := cmdtest.Run(t, env, []string{"cleanup", "scan", "--json"}, NewCleanup(Deps{Env: env})); err != nil {
		t.Fatalf("execute cleanup scan --json: %v", err)
	}
	var result cleanupscan.Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}
	return result
}

// Large: the scan could lose an epic's pull request, e.g. under a renamed branch, which needs real git branches.
func TestExecute_CleanupScan_ReportsAnEpicsPullRequest(t *testing.T) {
	dir := testutil.TempRepo(t)
	project := cmdtest.StoreProjectFor(t, dir)
	url := "https://github.com/o/r/pull/7"
	for epic, fields := range map[string]map[string]any{
		"with-pr":    {"pr_number": 7, "pr_url": url},
		"renamed-pr": {"pr_number": 8, "pr_url": url, "branch_name": "old-name"},
		"no-pr":      nil,
	} {
		writeCleanupScanTicket(t, project, epic, "01-work.md", "01", "done", "implement")
		if fields == nil {
			continue
		}
		if err := epicstamp.StampEpicFields(filepath.Join(project, epic), fields); err != nil {
			t.Fatal(err)
		}
	}
	for _, branch := range []string{"with-pr", "old-name", "no-pr"} {
		testutil.MustGitExported(t, dir, "checkout", "-b", branch, "main")
		testutil.WriteFile(t, dir, branch+".txt", "wip")
		testutil.MustGitExported(t, dir, "add", branch+".txt")
		testutil.MustGitExported(t, dir, "commit", "-m", "unmerged "+branch)
	}
	testutil.MustGitExported(t, dir, "checkout", "main")

	result := scanJSON(t, dir)

	gotEpics := map[string]string{}
	for _, e := range result.Epics {
		gotEpics[e.Name] = fmt.Sprintf("%d %s", e.PRNumber, e.PRURL)
	}
	wantEpics := map[string]string{"with-pr": "7 " + url, "renamed-pr": "8 " + url, "no-pr": "0 "}
	if !maps.Equal(gotEpics, wantEpics) {
		t.Errorf("epic pull requests = %v, want %v", gotEpics, wantEpics)
	}
	gotBranches := map[string]int{}
	for _, ws := range result.Worktrees {
		gotBranches[ws.Branch] = ws.PRNumber
	}
	wantBranches := map[string]int{"with-pr": 7, "old-name": 8, "no-pr": 0}
	if !maps.Equal(gotBranches, wantBranches) {
		t.Errorf("branch pull requests = %v, want %v", gotBranches, wantBranches)
	}

	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)
	if err := cmdtest.Run(t, env, []string{"cleanup", "scan"}, NewCleanup(Deps{Env: env})); err != nil {
		t.Fatalf("execute cleanup scan: %v", err)
	}
	for _, want := range []string{"with-pr: done=true merged=false no code-review ticket pr=#7", "feature epic=with-pr merged=false pr=#7"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("text output lacks %q:\n%s", want, stdout.String())
		}
	}
}

func TestExecute_CleanupScan_TextNamesABrokenRecord(t *testing.T) {
	dir, wt := testutil.TempRepoWithLinkedWorktree(t, "gone")
	cmdtest.StoreProjectFor(t, dir)
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)
	if err := cmdtest.Run(t, env, []string{"cleanup", "scan"}, NewCleanup(Deps{Env: env})); err != nil {
		t.Fatalf("execute cleanup scan: %v", err)
	}
	if want := `recommendation=- problem="broken record"`; !strings.Contains(stdout.String(), want) {
		t.Errorf("text output lacks %q:\n%s", want, stdout.String())
	}
}

func TestExecute_CleanupScan_ArchivedEpicIterationBranchIsDeletable(t *testing.T) {
	dir := testutil.TempRepo(t)
	project := cmdtest.StoreProjectFor(t, dir)
	writeCleanupScanTicket(t, filepath.Join(project, ".archive"), "old-epic", "01-work.md", "01", "done", "implement")

	old := time.Now().Add(-72 * time.Hour).Format(time.RFC3339)
	t.Setenv("GIT_AUTHOR_DATE", old)
	t.Setenv("GIT_COMMITTER_DATE", old)
	// The tip must be old: TempRepo's shared template commit is only as old as the template.
	testutil.MustGitExported(t, dir, "commit", "--allow-empty", "-m", "old work")
	testutil.MustGitExported(t, dir, "branch", "ralph-loop/old-epic-item-01")

	result := scanJSON(t, dir)
	for _, w := range result.Worktrees {
		if w.Branch == "ralph-loop/old-epic-item-01" {
			if w.Recommendation != "delete" || !w.TicketDone {
				t.Errorf("archived iteration branch = %+v, want ticket_done and delete", w)
			}
			return
		}
	}
	t.Fatalf("iteration branch missing from %+v", result.Worktrees)
}

func TestExecute_CleanupScan_OneOffsEpicNeverListed(t *testing.T) {
	dir := testutil.TempRepo(t)
	project := cmdtest.StoreProjectFor(t, dir)
	writeCleanupScanTicket(t, project, tickets.OneOffsEpic, "01-work.md", "01", "done", "implement")
	writeCleanupScanTicket(t, project, "real-epic", "01-work.md", "01", "done", "implement")

	result := scanJSON(t, dir)
	for _, e := range result.Epics {
		if oneoff.IsOneOffsEpicName(e.Name) {
			t.Errorf("epics include %q, want it never listed", e.Name)
		}
	}
}

func TestExecute_CleanupScan_SkipsOnDemandContainerEpics(t *testing.T) {
	dir := testutil.TempRepo(t)
	project := cmdtest.StoreProjectFor(t, dir)

	writeCleanupScanTicket(t, project, tickets.FollowUpsEpic, "01-work.md", "01", "done", "implement")
	writeCleanupScanTicket(t, project, tickets.ArchivedFollowUpsEpic, "01-work.md", "01", "done", "implement")
	writeCleanupScanTicket(t, project, "real-epic", "01-work.md", "01", "done", "implement")

	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)
	if err := cmdtest.Run(t, env, []string{"cleanup", "scan", "--json"}, NewCleanup(Deps{Env: env})); err != nil {
		t.Fatalf("execute cleanup scan --json: %v", err)
	}

	var result cleanupscan.Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	var names []string
	for _, e := range result.Epics {
		names = append(names, e.Name)
	}
	if !slices.Equal(names, []string{"real-epic"}) {
		t.Errorf("epics = %v, want only [real-epic]", names)
	}
}

func TestExecute_CleanupScan_ReportsAtticRefsAndKeepsThem(t *testing.T) {
	dir := testutil.TempRepo(t)
	cmdtest.StoreProjectFor(t, dir)
	testutil.MustGitExported(t, dir, "branch", "ralph-loop/attic/epic-a/03-1")
	testutil.MustGitExported(t, dir, "branch", "ralph-loop/attic/epic-a/03-2")
	testutil.MustGitExported(t, dir, "branch", "unrelated")

	run := func(args ...string) string {
		var stdout bytes.Buffer
		env := scanEnv(t, dir, &stdout)
		if err := cmdtest.Run(t, env, append([]string{"cleanup", "scan"}, args...), NewCleanup(Deps{Env: env})); err != nil {
			t.Fatalf("execute cleanup scan %v: %v", args, err)
		}
		return stdout.String()
	}

	var result cleanupscan.Result
	jsonOut := run("--json")
	if err := json.Unmarshal([]byte(jsonOut), &result); err != nil {
		t.Fatalf("unmarshal output: %v\noutput: %s", err, jsonOut)
	}
	want := []string{"ralph-loop/attic/epic-a/03-1", "ralph-loop/attic/epic-a/03-2"}
	if !slices.Equal(result.AtticRefs, want) {
		t.Errorf("AtticRefs = %v, want %v", result.AtticRefs, want)
	}

	text := run()
	for _, ref := range want {
		if !strings.Contains(text, ref) {
			t.Errorf("text output missing %s:\n%s", ref, text)
		}
	}

	out, err := exec.Command("git", "-C", dir, "branch", "--list", "ralph-loop/attic/*").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range want {
		if !strings.Contains(string(out), ref) {
			t.Errorf("scan removed %s; branches:\n%s", ref, out)
		}
	}
}

func TestExecute_CleanupScan_NoAtticRefsIsEmptyList(t *testing.T) {
	dir := testutil.TempRepo(t)
	cmdtest.StoreProjectFor(t, dir)
	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)
	if err := cmdtest.Run(t, env, []string{"cleanup", "scan", "--json"}, NewCleanup(Deps{Env: env})); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"attic_refs": []`) {
		t.Errorf("want empty attic_refs array, got:\n%s", stdout.String())
	}
}

func TestExecute_CleanupScan_HousekeepingReportsTrackedFilesAndMissingGitignore(t *testing.T) {
	dir := testutil.TempRepo(t)
	cmdtest.StoreProjectFor(t, dir)
	testutil.Mkdir(t, filepath.Join(dir, ".scratch", "stray-epic"))
	testutil.WriteFile(t, dir, ".scratch/stray-epic/leaked.txt", "oops, this got committed")
	testutil.CommitAll(t, dir, "accidentally commit .scratch")

	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)

	if err := cmdtest.Run(t, env, []string{"cleanup", "scan", "--json"}, NewCleanup(Deps{Env: env})); err != nil {
		t.Fatalf("execute cleanup scan --json: %v", err)
	}

	var result cleanupscan.Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal output: %v\noutput: %s", err, stdout.String())
	}

	hk := result.Housekeeping
	if hk.Skipped {
		t.Fatalf("expected housekeeping not to be skipped for a plain repo")
	}
	if len(hk.TrackedFiles) != 1 || hk.TrackedFiles[0] != ".scratch/stray-epic/leaked.txt" {
		t.Errorf("TrackedFiles = %v, want [.scratch/stray-epic/leaked.txt]", hk.TrackedFiles)
	}
	if hk.GitignoreHasScratch {
		t.Errorf("GitignoreHasScratch = true, want false (no .gitignore present)")
	}
}

func TestExecute_CleanupScan_HousekeepingSkippedAtBareRootWithNoWorktree(t *testing.T) {
	dir := testutil.TempBareRepo(t)
	cmdtest.StoreProjectFor(t, dir)

	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)

	if err := cmdtest.Run(t, env, []string{"cleanup", "scan", "--json"}, NewCleanup(Deps{Env: env})); err != nil {
		t.Fatalf("execute cleanup scan --json: %v", err)
	}

	var result cleanupscan.Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal output: %v\noutput: %s", err, stdout.String())
	}

	if !result.Housekeeping.Skipped {
		t.Errorf("expected housekeeping to be skipped when cwd is a bare repo root with no worktree")
	}
}

func TestExecute_CleanupScan_NotAGitRepo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	var stdout, stderr bytes.Buffer
	env := scanEnv(t, dir, &stdout)
	env.Stderr = &stderr

	err := cmdtest.Run(t, env, []string{"cleanup", "scan"}, NewCleanup(Deps{Env: env}))
	if err == nil {
		t.Fatal("expected error when cwd is outside a git repo, got nil")
	}
}

func TestExecute_CleanupScan_FollowsConfiguredTrunk(t *testing.T) {
	dir := testutil.TempRepo(t)
	cmdtest.RegisterWithTrunk(t, dir, "develop")
	testutil.MustGitExported(t, dir, "checkout", "-b", "develop")
	cmdtest.CommitFile(t, dir, "merged.txt", "x")
	testutil.MustGitExported(t, dir, "branch", "merged-on-develop")
	testutil.MustGitExported(t, dir, "checkout", "main")

	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)
	if err := cmdtest.Run(t, env, []string{"cleanup", "scan", "--json"}, NewCleanup(Deps{Env: env})); err != nil {
		t.Fatalf("cleanup scan: %v", err)
	}
	var result cleanupscan.Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}

	byBranch := map[string]cleanupscan.WorktreeScan{}
	for _, ws := range result.Worktrees {
		byBranch[ws.Branch] = ws
	}
	if _, ok := byBranch["develop"]; ok {
		t.Errorf("trunk develop listed in worktree scan: %+v", result.Worktrees)
	}
	if !byBranch["merged-on-develop"].MergedToTrunk {
		t.Errorf("merged-on-develop not merged to trunk: %+v", byBranch["merged-on-develop"])
	}
	if _, ok := byBranch["main"]; !ok {
		t.Errorf("main (not trunk) missing from worktree scan: %+v", result.Worktrees)
	}
}

func TestExecute_CleanupScan_MissingTrunkStopsBeforeReporting(t *testing.T) {
	dir := testutil.TempRepo(t)
	cmdtest.RegisterWithTrunk(t, dir, "develop")

	var stdout bytes.Buffer
	env := scanEnv(t, dir, &stdout)
	err := cmdtest.Run(t, env, []string{"cleanup", "scan", "--json"}, NewCleanup(Deps{Env: env}))
	var missing *ticketgit.ErrTrunkMissing
	if !errors.As(err, &missing) {
		t.Fatalf("err = %v, want ErrTrunkMissing", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want nothing a cleanup could act on", stdout.String())
	}
}
