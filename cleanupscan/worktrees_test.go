package cleanupscan

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

// scanGit runs git in dir with the commit dates pinned to when, so a test can
// age a branch's tip past worktreeActiveWindow.
func scanGit(t *testing.T, dir string, when time.Time, args ...string) string {
	t.Helper()
	out, err := scanGitResult(dir, when, args...)
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return out
}

// scanGitResult is scanGit for a command that may fail.
func scanGitResult(dir string, when time.Time, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	stamp := when.Format(time.RFC3339)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// scanCommitOnBranch creates branch from main with one commit made at when,
// then returns to main. It returns the new commit's hash.
func scanCommitOnBranch(t *testing.T, dir, branch string, when time.Time) string {
	t.Helper()
	scanGit(t, dir, when, "checkout", "-b", branch, "main")
	testutil.WriteFile(t, dir, strings.ReplaceAll(branch, "/", "_")+".txt", branch)
	scanGit(t, dir, when, "add", ".")
	scanGit(t, dir, when, "commit", "-m", "work on "+branch)
	hash := scanGit(t, dir, when, "rev-parse", "HEAD")
	scanGit(t, dir, when, "checkout", "main")
	return hash
}

func scanByBranch(t *testing.T, repo git.Repo, epics []tickets.Epic) map[string]WorktreeScan {
	t.Helper()
	scans, err := scanWorktrees(repo, epics)
	if err != nil {
		t.Fatalf("scanWorktrees: %v", err)
	}
	byBranch := map[string]WorktreeScan{}
	for _, s := range scans {
		byBranch[s.Branch] = s
	}
	return byBranch
}

func testEpic(name, ticketID, status string) tickets.Epic {
	return tickets.Epic{
		Name:    name,
		Tickets: []tickets.Ticket{{Identifier: ticketID, Status: status}},
	}
}

func TestScanWorktrees_CurrentPatternIterationBranch_MergedAndDone(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	old := time.Now().Add(-10 * 24 * time.Hour)
	hash := scanCommitOnBranch(t, dir, "ralph-loop/bugs-item-04", old)
	// Cherry-picked, so the epic branch holds a fresh commit that is not
	// reachable from the iteration branch.
	scanGit(t, dir, old, "checkout", "-b", "bugs", "main")
	scanGit(t, dir, old, "cherry-pick", hash)
	scanGit(t, dir, old, "checkout", "main")

	repo := git.Repo{Root: dir, Trunk: "main"}
	scan := scanByBranch(t, repo, []tickets.Epic{testEpic("bugs", "04", "done")})["ralph-loop/bugs-item-04"]

	if scan.Kind != "iteration" {
		t.Fatalf("Kind = %q, want iteration", scan.Kind)
	}
	if scan.Epic != "bugs" || scan.TicketID != "04" {
		t.Errorf("Epic/TicketID = %q/%q, want bugs/04", scan.Epic, scan.TicketID)
	}
	if !scan.TicketDone {
		t.Errorf("TicketDone = false, want true")
	}
	if !scan.Merged {
		t.Errorf("Merged = false, want true (cherry-picked onto bugs)")
	}
	if scan.Recommendation != "delete" {
		t.Errorf("Recommendation = %q, want delete", scan.Recommendation)
	}
}

func TestScanWorktrees_LegacyPatternIterationBranch_MergedAndDone(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	old := time.Now().Add(-10 * 24 * time.Hour)
	scanCommitOnBranch(t, dir, "ralph-loop/retrofit/iter-01", old)
	scanGit(t, dir, old, "branch", "retrofit", "ralph-loop/retrofit/iter-01")

	repo := git.Repo{Root: dir, Trunk: "main"}
	scan := scanByBranch(t, repo, []tickets.Epic{testEpic("retrofit", "01", "done")})["ralph-loop/retrofit/iter-01"]

	if scan.Kind != "iteration" {
		t.Fatalf("Kind = %q, want iteration", scan.Kind)
	}
	if scan.Epic != "retrofit" || scan.TicketID != "01" {
		t.Errorf("Epic/TicketID = %q/%q, want retrofit/01", scan.Epic, scan.TicketID)
	}
	if !scan.TicketDone {
		t.Errorf("TicketDone = false, want true")
	}
	if !scan.Merged {
		t.Errorf("Merged = false, want true (branch tip is an ancestor of retrofit)")
	}
	if scan.Recommendation != "delete" {
		t.Errorf("Recommendation = %q, want delete", scan.Recommendation)
	}
}

func TestScanWorktrees_FeatureBranch(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	scanCommitOnBranch(t, dir, "cleanup", time.Now().Add(-10*24*time.Hour))

	repo := git.Repo{Root: dir, Trunk: "main"}
	scan := scanByBranch(t, repo, []tickets.Epic{testEpic("cleanup", "01", "open")})["cleanup"]

	if scan.Kind != "feature" {
		t.Fatalf("Kind = %q, want feature", scan.Kind)
	}
	if scan.Epic != "cleanup" {
		t.Errorf("Epic = %q, want cleanup", scan.Epic)
	}
}

func TestScanWorktrees_OtherBranch(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	scanCommitOnBranch(t, dir, "wip", time.Now().Add(-10*24*time.Hour))

	repo := git.Repo{Root: dir, Trunk: "main"}
	scan := scanByBranch(t, repo, nil)["wip"]

	if scan.Kind != "other" {
		t.Fatalf("Kind = %q, want other", scan.Kind)
	}
}

func TestScanWorktrees_DetachedWorktreeListedAndDirtyReported(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	old := time.Now().Add(-72 * time.Hour)
	wtDir := filepath.Join(t.TempDir(), "detached")
	scanGit(t, dir, old, "worktree", "add", "--detach", wtDir, "main")
	testutil.WriteFile(t, wtDir, "dirty.txt", "x")

	repo := git.Repo{Root: dir, Trunk: "main"}
	scans, err := scanWorktrees(repo, nil)
	if err != nil {
		t.Fatalf("scanWorktrees: %v", err)
	}
	var found *WorktreeScan
	for i := range scans {
		if scans[i].Branch == "" {
			found = &scans[i]
		}
	}
	if found == nil {
		t.Fatalf("detached worktree not listed in %+v", scans)
	}
	if found.Kind != "detached" || found.Head == "" || !found.Dirty || found.Recommendation != "" {
		t.Errorf("detached scan = %+v, want kind detached, head set, dirty, no recommendation", *found)
	}
	if filepath.Base(found.Path) != "detached" {
		t.Errorf("Path = %q, want the detached worktree", found.Path)
	}
}

func TestScanEpic_RenamedEpicReadsItsBranchName(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	branchWithCommits(t, dir, "foo", "foo.txt")
	testutil.MustGitExported(t, dir, "merge", "--ff-only", "foo")
	repo := git.Repo{Root: dir, Trunk: "main"}

	epic := testEpic("foo-2", "01", "done")
	epic.BranchName = "foo"
	scan, err := scanEpic(repo, epic)
	if err != nil {
		t.Fatalf("scanEpic: %v", err)
	}
	if !scan.MergedToTrunk {
		t.Errorf("MergedToTrunk = false, want true (branch foo is on trunk)")
	}
}

func TestScanEpic_SliceReadsItsListedBranch(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	branchWithCommits(t, dir, "agent-launch-and-recovery-2-impl", "foo.txt")
	testutil.MustGitExported(t, dir, "merge", "--ff-only", "agent-launch-and-recovery-2-impl")
	repo := git.Repo{Root: dir, Trunk: "main"}

	epic := testEpic("agent-launch-and-recovery-2-2-impl", "01", "done")
	epic.ListedBranch = "agent-launch-and-recovery-2-impl"
	scan, err := scanEpic(repo, epic)
	if err != nil {
		t.Fatalf("scanEpic: %v", err)
	}
	if !scan.MergedToTrunk {
		t.Error("MergedToTrunk = false, want true (the listed branch is on trunk)")
	}
}

func TestLoadScannableEpics_StampsTheListedBranchOnEachSlice(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for name, body := range map[string]string{
		"des":        "kind: map\nslices:\n  - {epic: des-2-impl, branch: des-impl}\n",
		"des-2-impl": "",
		"plain":      "branch_name: old\n",
	} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "ticket.md"), []byte("---\nstatus: open\n"+body+"---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	epics, err := loadScannableEpics(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range epics {
		got[e.Name] = e.SliceBranch()
	}
	want := map[string]string{"des": "des", "des-2-impl": "des-impl", "plain": "old"}
	if !maps.Equal(got, want) {
		t.Errorf("SliceBranch by epic = %v, want %v", got, want)
	}
}

func TestEpicIndex_SliceIsFoundByItsListedBranch(t *testing.T) {
	t.Parallel()
	slice := testEpic("agent-launch-and-recovery-2-2-impl", "01", "done")
	slice.ListedBranch = "agent-launch-and-recovery-2-impl"
	idx := epicIndex([]tickets.Epic{slice})
	if got := idx["agent-launch-and-recovery-2-impl"].Name; got != slice.Name {
		t.Errorf("idx[listed branch] = %q, want %q", got, slice.Name)
	}
}

func TestEpicIndex_ActiveEpicOwnsItsNameOverArchivedBranchName(t *testing.T) {
	t.Parallel()
	active := testEpic("foo", "04", "open")
	archived := testEpic("foo-2", "04", "done")
	archived.BranchName = "foo"
	archived.ArchivedAt = time.Now()
	renamed := testEpic("bar-2", "01", "open")
	renamed.BranchName = "bar"

	idx := epicIndex([]tickets.Epic{active, renamed, archived})

	if got := idx["foo"].Name; got != "foo" {
		t.Errorf("idx[foo] = %q, want the active foo", got)
	}
	if got := idx["bar"].Name; got != "bar-2" {
		t.Errorf("idx[bar] = %q, want the renamed bar-2 (found by its branch_name)", got)
	}
	if got := idx["foo-2"].Name; got != "foo-2" {
		t.Errorf("idx[foo-2] = %q, want foo-2", got)
	}
}

func TestScanWorktrees_ArchivedEpicOfSameBranchGivesNoRecommendation(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	old := time.Now().Add(-10 * 24 * time.Hour)
	scanCommitOnBranch(t, dir, "ralph-loop/foo-item-04", old)
	scanGit(t, dir, old, "merge", "--ff-only", "ralph-loop/foo-item-04")

	active := testEpic("foo", "04", "open")
	archived := testEpic("foo-2", "04", "done")
	archived.BranchName = "foo"
	archived.ArchivedAt = time.Now()

	repo := git.Repo{Root: dir, Trunk: "main"}
	scan := scanByBranch(t, repo, []tickets.Epic{active, archived})["ralph-loop/foo-item-04"]

	if scan.TicketDone {
		t.Errorf("TicketDone = true, want false (the active foo's ticket 04 is open)")
	}
	if scan.Recommendation == "delete" {
		t.Errorf("Recommendation = delete, want none: the archived foo-2 must not judge foo's branches")
	}
}

func TestScanWorktrees_KeptDesignBranchesOfAnArchivedDesignAreListedUnrecommended(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	old := time.Now().Add(-10 * 24 * time.Hour)
	scanCommitOnBranch(t, dir, "foo-design", old)
	scanCommitOnBranch(t, dir, "foo-impl", old)

	// The Design was unarchived as foo-2 around a new active foo; its branches
	// are still named after the branch_name.
	design := testEpic("foo-2", "01", "done")
	design.BranchName = "foo"
	repo := git.Repo{Root: dir, Trunk: "main"}
	scans := scanByBranch(t, repo, []tickets.Epic{testEpic("foo", "01", "open"), design})

	for _, branch := range []string{"foo-design", "foo-impl"} {
		scan, ok := scans[branch]
		if !ok {
			t.Fatalf("%s not listed in %+v", branch, scans)
		}
		if scan.MergedToTrunk || scan.Recommendation != "" {
			t.Errorf("%s = %+v, want listed as unmerged with no recommendation", branch, scan)
		}
	}
}

func TestScanWorktrees_ActiveWorkNeverRecommended(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	// Merged into trunk and done, so only the recent tip suppresses "delete".
	scanCommitOnBranch(t, dir, "ralph-loop/bugs-item-05", time.Now())
	scanGit(t, dir, time.Now(), "merge", "--ff-only", "ralph-loop/bugs-item-05")

	repo := git.Repo{Root: dir, Trunk: "main"}
	scan := scanByBranch(t, repo, []tickets.Epic{testEpic("bugs", "05", "done")})["ralph-loop/bugs-item-05"]

	if !scan.Active {
		t.Fatalf("Active = false, want true (branch has a very recent commit)")
	}
	if !scan.TicketDone || !scan.Merged {
		t.Fatalf("TicketDone/Merged = %v/%v, want both true", scan.TicketDone, scan.Merged)
	}
	if scan.Recommendation != "" {
		t.Errorf("Recommendation = %q, want empty when Active is true", scan.Recommendation)
	}
}

func TestScanWorktrees_BrokenRecordHasAProblemAndNoRecommendation(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	old := time.Now().Add(-10 * 24 * time.Hour)
	// Both branches sit on main, so a healthy row would be recommended "delete".
	gone := filepath.Join(t.TempDir(), "gone")
	detached := filepath.Join(t.TempDir(), "detached")
	scanGit(t, dir, old, "worktree", "add", "-b", "gone", gone, "main")
	scanGit(t, dir, old, "worktree", "add", "--detach", detached, "main")
	for _, p := range []string{gone, detached} {
		if err := os.RemoveAll(p); err != nil {
			t.Fatal(err)
		}
	}

	scans := scanByBranch(t, git.Repo{Root: dir, Trunk: "main"}, nil)

	for _, branch := range []string{"gone", ""} {
		scan, ok := scans[branch]
		if !ok {
			t.Fatalf("%q not listed in %+v", branch, scans)
		}
		if scan.Problem != ProblemBroken || scan.Recommendation != "" {
			t.Errorf("%q = %+v, want problem %q and no recommendation", branch, scan, ProblemBroken)
		}
	}
}

func TestClassifyBranches_SkipsVanishedBranch(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	scanCommitOnBranch(t, dir, "wip", time.Now().Add(-10*24*time.Hour))

	repo := git.Repo{Root: dir, Trunk: "main"}
	scans, err := classifyBranches(repo, []string{"wip", "gone"}, nil, nil, nil)
	if err != nil {
		t.Fatalf("classifyBranches: %v", err)
	}
	if len(scans) != 1 || scans[0].Branch != "wip" {
		t.Errorf("scans = %+v, want only wip", scans)
	}
}
