package testutil

import (
	"strings"
	"testing"
)

// FeatureRebaseRepo is a repo checked out on branch "feat" holding a feature
// commit and, when wip is set, a Ralph-Loop-Wip commit on top. main moved ahead
// afterwards, on shared.txt when conflict is set. Branch ralph-loop/t1 sits at
// Trunk, as if a later step had moved it; Before is where a restore puts it.
type FeatureRebaseRepo struct {
	Dir, Base, Before, After, Trunk string
}

func NewFeatureRebaseRepo(t *testing.T, conflict, wip bool) FeatureRebaseRepo {
	t.Helper()
	dir := TempRepo(t)
	r := FeatureRebaseRepo{Dir: dir, Base: GitOutput(t, dir, "rev-parse", "HEAD")}
	mustGit(t, dir, "checkout", "-b", "feat")
	WriteFile(t, dir, "shared.txt", "feature\n")
	CommitAll(t, dir, "Add shared.txt on feature\n\nRalph-Loop-Ticket: 01")
	r.Before = GitOutput(t, dir, "rev-parse", "HEAD")
	r.After = r.Before
	if wip {
		WriteFile(t, dir, "wip.txt", "wip\n")
		mustGit(t, dir, "add", "-A")
		mustGit(t, dir, "commit", "-m", "WIP", "--trailer", "Ralph-Loop-Wip: 1")
		r.After = GitOutput(t, dir, "rev-parse", "HEAD")
	}
	mustGit(t, dir, "checkout", "main")
	file := "other.txt"
	if conflict {
		file = "shared.txt"
	}
	WriteFile(t, dir, file, "main\n")
	CommitAll(t, dir, "Advance main")
	r.Trunk = GitOutput(t, dir, "rev-parse", "HEAD")
	mustGit(t, dir, "checkout", "feat")
	mustGit(t, dir, "branch", "ralph-loop/t1", r.Trunk)
	return r
}

// ResolveRebaseConflict resolves shared.txt and continues the stopped rebase.
func ResolveRebaseConflict(t *testing.T, dir string) {
	t.Helper()
	WriteFile(t, dir, "shared.txt", "resolved\n")
	mustGit(t, dir, "add", "shared.txt")
	mustGit(t, dir, "-c", "core.editor=true", "rebase", "--continue")
}

// GitOutput runs a git command in dir and returns its trimmed output.
func GitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(runOutput(t, dir, "git", append([]string{"-c", "maintenance.auto=false"}, args...)...))
}
