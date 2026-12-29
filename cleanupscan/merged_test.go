package cleanupscan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
)

// branchWithCommits creates branch from main with one commit per file, then
// returns to main.
func branchWithCommits(t *testing.T, dir, branch string, files ...string) {
	t.Helper()
	testutil.MustGitExported(t, dir, "checkout", "-b", branch, "main")
	for _, f := range files {
		testutil.WriteFile(t, dir, f, f+"\n")
		testutil.CommitAll(t, dir, "add "+f)
	}
	testutil.MustGitExported(t, dir, "checkout", "main")
}

func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	testutil.WriteFile(t, dir, name, content)
	testutil.CommitAll(t, dir, "write "+name)
}

func checkOne(t *testing.T, dir, branch, epic string) MergeCheck {
	t.Helper()
	got, err := CheckMerged(git.Repo{Root: dir, Trunk: "main"}, []MergeQuery{{Branch: branch, Epic: epic}})
	if err != nil {
		t.Fatalf("CheckMerged: %v", err)
	}
	return got[branch]
}

// ownChangeMerge leaves feat with a merge of main that adds a file of its own.
func ownChangeMerge(t *testing.T, dir string) {
	t.Helper()
	commitFile(t, dir, "trunk.txt", "t\n")
	testutil.Checkout(t, dir, "feat")
	testutil.MergeNoCommit(t, dir, "main")
	testutil.WriteFile(t, dir, "own.txt", "own\n")
	testutil.CommitAll(t, dir, "merge main")
	testutil.Checkout(t, dir, "main")
}

// cleanMerge leaves feat with one merge of main and nothing else ahead.
func cleanMerge(t *testing.T, dir string) {
	t.Helper()
	branchWithCommits(t, dir, "feat")
	commitFile(t, dir, "trunk.txt", "t\n")
	testutil.Checkout(t, dir, "feat")
	testutil.MergeCommit(t, dir, "main")
	testutil.Checkout(t, dir, "main")
}

// A merge commit has no patch id, so a change made only in it exists nowhere else.
func TestCheckMerged_MergeCommits(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		setup      func(t *testing.T, dir string)
		wantMerged bool
	}{
		{
			name: "own change alone",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat")
				ownChangeMerge(t, dir)
			},
		},
		{
			name: "own change after a picked commit",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt")
				ownChangeMerge(t, dir)
				// Picked after the merge, or the merge would bring the pick into feat.
				testutil.CherryPick(t, dir, "feat^")
			},
		},
		{
			name: "own change then squash merged",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt")
				ownChangeMerge(t, dir)
				testutil.MergeSquash(t, dir, "feat")
				testutil.CommitAll(t, dir, "squash")
			},
			wantMerged: true,
		},
		{
			name: "clean merge after a picked commit",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt")
				commitFile(t, dir, "other.txt", "o\n")
				testutil.Checkout(t, dir, "feat")
				testutil.MergeCommit(t, dir, "main")
				testutil.Checkout(t, dir, "main")
				testutil.CherryPick(t, dir, "feat^")
			},
			wantMerged: true,
		},
		{
			name: "octopus",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "one", "a.txt")
				branchWithCommits(t, dir, "two", "b.txt")
				commitFile(t, dir, "other.txt", "o\n")
				testutil.Checkout(t, dir, "-b", "feat")
				testutil.MergeNoCommit(t, dir, "one", "two")
				testutil.CommitAll(t, dir, "octopus")
				testutil.Checkout(t, dir, "main")
				testutil.CherryPick(t, dir, "one")
				testutil.CherryPick(t, dir, "two")
			},
		},
		{
			name: "custom merge driver",
			setup: func(t *testing.T, dir string) {
				cleanMerge(t, dir)
				testutil.SetConfig(t, dir, "merge.probe.driver", "true")
			},
		},
		{
			// git cannot make its temporary object folder, prints no record and
			// still exits 0.
			name: "git prints no record",
			setup: func(t *testing.T, dir string) {
				cleanMerge(t, dir)
				objects := filepath.Join(dir, ".git", "objects")
				if err := os.Chmod(objects, 0o555); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(objects, 0o755) })
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := testutil.TempRepo(t)
			tc.setup(t, dir)
			want := MergeCheck{}
			if tc.wantMerged {
				want = MergeCheck{Merged: true, DeleteMode: DeleteForce}
			}
			if got := checkOne(t, dir, "feat", ""); got != want {
				t.Fatalf("CheckMerged = %+v, want %+v", got, want)
			}
		})
	}
}

// A process-wide cache must not keep a verdict: trunk moves and is rewritten.
func TestCheckMerged_VerdictFollowsTrunk(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	branchWithCommits(t, dir, "feat", "a.txt")
	commitFile(t, dir, "other.txt", "o\n")

	if got := checkOne(t, dir, "feat", ""); got.Merged {
		t.Fatalf("before the merge: %+v, want not merged", got)
	}
	testutil.CherryPick(t, dir, "feat")
	if got := checkOne(t, dir, "feat", ""); got.DeleteMode != DeleteForce {
		t.Fatalf("after the pick: %+v, want mode %q", got, DeleteForce)
	}
	testutil.ResetHard(t, dir, "HEAD~1")
	if got := checkOne(t, dir, "feat", ""); got.Merged {
		t.Fatalf("after the rewrite: %+v, want not merged", got)
	}
}

func TestCheckMerged(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		setup      func(t *testing.T, dir string)
		branch     string
		epic       string
		wantMerged bool
		wantMode   string
	}{
		{
			name: "cherry-picked",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt", "b.txt")
				// Diverge main so the picks get fresh hashes.
				testutil.WriteFile(t, dir, "other.txt", "o\n")
				testutil.CommitAll(t, dir, "other")
				testutil.MustGitExported(t, dir, "cherry-pick", "main~1..feat")
			},
			wantMerged: true, wantMode: DeleteForce,
		},
		{
			name: "one extra unmatched commit",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt")
				testutil.MustGitExported(t, dir, "cherry-pick", "feat")
				testutil.MustGitExported(t, dir, "checkout", "feat")
				testutil.WriteFile(t, dir, "extra.txt", "x\n")
				testutil.CommitAll(t, dir, "extra")
				testutil.MustGitExported(t, dir, "checkout", "main")
			},
			wantMerged: false, wantMode: DeleteNone,
		},
		{
			name: "ancestry",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt")
				testutil.MustGitExported(t, dir, "merge", "--ff-only", "feat")
			},
			wantMerged: true, wantMode: DeleteSafe,
		},
		{
			name: "one-commit squash",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt")
				testutil.MustGitExported(t, dir, "merge", "--squash", "feat")
				testutil.CommitAll(t, dir, "squash")
			},
			wantMerged: true, wantMode: DeleteForce,
		},
		{
			name: "multi-commit squash",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt", "b.txt", "c.txt")
				testutil.MustGitExported(t, dir, "merge", "--squash", "feat")
				testutil.CommitAll(t, dir, "squash")
			},
			wantMerged: true, wantMode: DeleteForce,
		},
		{
			name: "not merged at all",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt")
			},
			wantMerged: false, wantMode: DeleteNone,
		},
		{
			name: "iteration merged by ancestry into epic not on trunk",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "ralph-loop/bugs-item-01", "a.txt")
				testutil.MustGitExported(t, dir, "branch", "bugs", "ralph-loop/bugs-item-01")
			},
			branch: "ralph-loop/bugs-item-01", epic: "bugs",
			wantMerged: true, wantMode: DeleteForce,
		},
		{
			name: "iteration picked onto epic not on trunk",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "ralph-loop/bugs-item-01", "a.txt")
				branchWithCommits(t, dir, "bugs", "other.txt")
				testutil.Checkout(t, dir, "bugs")
				testutil.CherryPick(t, dir, "ralph-loop/bugs-item-01")
				testutil.Checkout(t, dir, "main")
			},
			branch: "ralph-loop/bugs-item-01", epic: "bugs",
			wantMerged: true, wantMode: DeleteForce,
		},
		{
			name: "picked rename",
			setup: func(t *testing.T, dir string) {
				commitFile(t, dir, "old.txt", "one\ntwo\nthree\n")
				testutil.Checkout(t, dir, "-b", "feat")
				testutil.MoveFile(t, dir, "old.txt", "new.txt")
				testutil.CommitAll(t, dir, "rename")
				testutil.Checkout(t, dir, "main")
				commitFile(t, dir, "other.txt", "o\n")
				testutil.CherryPick(t, dir, "feat")
			},
			wantMerged: true, wantMode: DeleteForce,
		},
		{
			name: "picked binary",
			setup: func(t *testing.T, dir string) {
				testutil.Checkout(t, dir, "-b", "feat")
				commitFile(t, dir, "bin.dat", "a\x00branch\n")
				testutil.Checkout(t, dir, "main")
				commitFile(t, dir, "other.txt", "o\n")
				testutil.CherryPick(t, dir, "feat")
			},
			wantMerged: true, wantMode: DeleteForce,
		},
		{
			name: "picked mode-only change",
			setup: func(t *testing.T, dir string) {
				commitFile(t, dir, "run.sh", "echo\n")
				testutil.Checkout(t, dir, "-b", "feat")
				if err := os.Chmod(filepath.Join(dir, "run.sh"), 0o755); err != nil {
					t.Fatal(err)
				}
				testutil.CommitAll(t, dir, "mode")
				testutil.Checkout(t, dir, "main")
				commitFile(t, dir, "other.txt", "o\n")
				testutil.CherryPick(t, dir, "feat")
			},
			wantMerged: true, wantMode: DeleteForce,
		},
		{
			name: "only merge commits ahead",
			setup: func(t *testing.T, dir string) {
				testutil.Checkout(t, dir, "-b", "feat")
				testutil.Checkout(t, dir, "main")
				commitFile(t, dir, "other.txt", "o\n")
				testutil.Checkout(t, dir, "feat")
				testutil.MergeCommit(t, dir, "main")
				testutil.Checkout(t, dir, "main")
			},
			wantMerged: true, wantMode: DeleteForce,
		},
		{
			name: "whitespace-only difference",
			setup: func(t *testing.T, dir string) {
				testutil.Checkout(t, dir, "-b", "feat")
				commitFile(t, dir, "ws.txt", "x  =  1\n")
				testutil.Checkout(t, dir, "main")
				commitFile(t, dir, "ws.txt", "x = 1\n")
			},
			wantMerged: false, wantMode: DeleteNone,
		},
		{
			name: "only an empty commit while trunk has one too",
			setup: func(t *testing.T, dir string) {
				testutil.Checkout(t, dir, "-b", "feat")
				testutil.CommitEmpty(t, dir, "nothing on feat")
				testutil.Checkout(t, dir, "main")
				testutil.CommitEmpty(t, dir, "nothing on main")
			},
			wantMerged: false, wantMode: DeleteNone,
		},
		{
			name: "picked commit plus an empty one",
			setup: func(t *testing.T, dir string) {
				branchWithCommits(t, dir, "feat", "a.txt")
				commitFile(t, dir, "other.txt", "o\n")
				testutil.CherryPick(t, dir, "feat")
				testutil.CommitEmpty(t, dir, "nothing on main")
				testutil.Checkout(t, dir, "feat")
				testutil.CommitEmpty(t, dir, "nothing on feat")
				testutil.Checkout(t, dir, "main")
			},
			wantMerged: false, wantMode: DeleteNone,
		},
	}

	for _, tc := range cases {
		for _, withWorktree := range []bool{false, true} {
			name := tc.name
			if withWorktree {
				name += " with worktree"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				dir := testutil.TempRepo(t)
				tc.setup(t, dir)
				branch := tc.branch
				if branch == "" {
					branch = "feat"
				}
				if withWorktree {
					testutil.MustGitExported(t, dir, "worktree", "add", filepath.Join(t.TempDir(), "wt"), branch)
				}

				got := checkOne(t, dir, branch, tc.epic)
				if got.Merged != tc.wantMerged || got.DeleteMode != tc.wantMode {
					t.Fatalf("CheckMerged = %+v, want merged=%v mode=%q", got, tc.wantMerged, tc.wantMode)
				}
				if tc.wantMode == DeleteNone {
					return
				}
				if !withWorktree {
					testutil.MustGitExported(t, dir, "branch", got.DeleteMode, branch)
				}
			})
		}
	}
}
