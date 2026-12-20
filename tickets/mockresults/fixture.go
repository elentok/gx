package mockresults

import (
	"errors"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
)

// NoFixture reports whether the project is exempt from the mock check because
// its trunk tree holds no testutil/gxfixture. It reads HEAD of the project's repo,
// never a working copy, so an uncommitted delete in a worktree does not exempt a
// ticket. A project it cannot place in a repo is not exempt.
func NoFixture(projectDir string) (bool, error) {
	pf, err := config.ReadProjectFile(projectDir)
	if err != nil || pf.Repo == nil || *pf.Repo == "" {
		return false, nil
	}
	repo, err := git.FindRepo(*pf.Repo)
	if err != nil {
		return false, nil
	}
	if _, err := git.RevParse(repo.Root, "HEAD:testutil/gxfixture"); err != nil {
		if errors.Is(err, git.ErrRefNotFound) {
			return true, nil
		}
		return false, err
	}
	return false, nil
}
