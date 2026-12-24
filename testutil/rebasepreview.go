package testutil

import "testing"

// RebasePreviewRepo is a repo whose epic branch is on origin.
type RebasePreviewRepo struct {
	Repo, Origin string
	epic         string
}

func NewRebasePreviewRepo(t *testing.T, epic string) RebasePreviewRepo {
	t.Helper()
	r := RebasePreviewRepo{Repo: TempRepo(t), Origin: TempBareRepo(t), epic: epic}
	MustGitExported(t, r.Repo, "branch", epic)
	MustGitExported(t, r.Repo, "remote", "add", "origin", r.Origin)
	MustGitExported(t, r.Repo, "push", "-q", "origin", epic)
	return r
}

// AddWorktree cuts branch off the epic branch into the worktree dir.
func (r RebasePreviewRepo) AddWorktree(t *testing.T, branch, dir string) {
	t.Helper()
	MustGitExported(t, r.Repo, "worktree", "add", "-q", "-b", branch, dir, r.epic)
}

// DeleteOnOrigin deletes the epic branch on origin and leaves the local
// tracking ref behind, stale.
func (r RebasePreviewRepo) DeleteOnOrigin(t *testing.T) {
	t.Helper()
	MustGitExported(t, r.Origin, "update-ref", "-d", "refs/heads/"+r.epic)
	MustGitExported(t, r.Repo, "rev-parse", "--verify", "refs/remotes/origin/"+r.epic)
}

func (r RebasePreviewRepo) RemoveOrigin(t *testing.T) {
	t.Helper()
	MustGitExported(t, r.Repo, "remote", "remove", "origin")
}
