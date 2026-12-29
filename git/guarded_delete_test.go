package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/git/internal/run"
	"github.com/elentok/gx/testutil"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, _, err := run.Exec(dir, args)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func emptyCommit(t *testing.T, dir, message string) string {
	t.Helper()
	gitOut(t, dir, "commit", "--allow-empty", "-m", message)
	return gitOut(t, dir, "rev-parse", "HEAD")
}

func hasBranch(t *testing.T, dir, name string) bool {
	t.Helper()
	return gitOut(t, dir, "for-each-ref", "refs/heads/"+name) != ""
}

func TestDeleteBranchAt_RemovesTheRefAndItsConfigSection(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	gitOut(t, dir, "branch", "topic/a.b")
	gitOut(t, dir, "config", "branch.topic/a.b.remote", "origin")
	tip := gitOut(t, dir, "rev-parse", "topic/a.b")

	if err := DeleteBranchAt(Repo{Root: dir}, "topic/a.b", tip); err != nil {
		t.Fatal(err)
	}
	if hasBranch(t, dir, "topic/a.b") {
		t.Error("the ref is still there")
	}
	if cfg := gitOut(t, dir, "config", "--local", "--list"); strings.Contains(cfg, "branch.topic/a.b.") {
		t.Errorf("config section left: %s", cfg)
	}
}

func TestDeleteBranchAt_RefusesAHeldOrMovedBranch(t *testing.T) {
	t.Parallel()
	// Each setup leaves "held" in the state under test and returns the tip to
	// delete it at. The repo's HEAD starts on the trunk.
	linked := func(t *testing.T, dir string) string {
		t.Helper()
		wt := filepath.Join(t.TempDir(), "wt")
		gitOut(t, dir, "worktree", "add", "-b", "held", wt)
		emptyCommit(t, wt, "one")
		emptyCommit(t, wt, "two")
		emptyCommit(t, wt, "three")
		return wt
	}
	tipOf := func(t *testing.T, dir string) string {
		t.Helper()
		return gitOut(t, dir, "rev-parse", "held")
	}
	cases := []struct {
		name  string
		setup func(t *testing.T, dir string) (tip string)
	}{
		{"moved since the check", func(t *testing.T, dir string) string {
			gitOut(t, dir, "branch", "held")
			tip := tipOf(t, dir)
			emptyCommit(t, dir, "later")
			gitOut(t, dir, "branch", "-f", "held", "HEAD")
			return tip
		}},
		{"checked out in the repo's own checkout", func(t *testing.T, dir string) string {
			gitOut(t, dir, "switch", "-c", "held")
			return tipOf(t, dir)
		}},
		{"checked out in a worktree", func(t *testing.T, dir string) string {
			linked(t, dir)
			return tipOf(t, dir)
		}},
		{"record whose folder is gone", func(t *testing.T, dir string) string {
			if err := os.RemoveAll(linked(t, dir)); err != nil {
				t.Fatal(err)
			}
			return tipOf(t, dir)
		}},
		{"record whose .git is gone", func(t *testing.T, dir string) string {
			if err := os.Remove(filepath.Join(linked(t, dir), ".git")); err != nil {
				t.Fatal(err)
			}
			return tipOf(t, dir)
		}},
		{"stopped rebase", func(t *testing.T, dir string) string {
			wt := linked(t, dir)
			// The failing exec stops the rebase, so its error is the setup.
			_, _, _ = run.Exec(wt, []string{"rebase", "--exec", "false", "HEAD~1"})
			return tipOf(t, dir)
		}},
		{"listed in a stopped rebase's update-refs", func(t *testing.T, dir string) string {
			wt := linked(t, dir)
			gitOut(t, wt, "switch", "-c", "top")
			emptyCommit(t, wt, "four")
			_, _, _ = run.Exec(wt, []string{"rebase", "--update-refs", "--exec", "false", "HEAD~2"})
			return tipOf(t, dir)
		}},
		{"bisect", func(t *testing.T, dir string) string {
			wt := linked(t, dir)
			gitOut(t, wt, "bisect", "start", "HEAD", "HEAD~3")
			return tipOf(t, dir)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := testutil.TempRepo(t)
			tip := tc.setup(t, dir)

			if err := DeleteBranchAt(Repo{Root: dir}, "held", tip); err == nil {
				t.Error("DeleteBranchAt = nil, want a refusal")
			}
			if !hasBranch(t, dir, "held") {
				t.Error("the ref is gone")
			}
		})
	}
}
