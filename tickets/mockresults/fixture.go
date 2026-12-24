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
	has, inRepo, err := TrunkHasFixture(*pf.Repo)
	return err == nil && inRepo && !has, err
}

// TrunkHasFixture reports whether the trunk tree of the repo that holds dir has
// testutil/gxfixture. inRepo is false when dir is in no repo.
func TrunkHasFixture(dir string) (has, inRepo bool, err error) {
	repo, err := git.FindRepo(dir)
	if err != nil {
		return false, false, nil
	}
	if _, err := git.RevParse(repo.Root, "HEAD:testutil/gxfixture"); err != nil {
		if errors.Is(err, git.ErrRefNotFound) {
			return false, true, nil
		}
		return false, true, err
	}
	return true, true, nil
}
