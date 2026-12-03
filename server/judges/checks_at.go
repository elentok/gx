package judges

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/git"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
)

// CheckPartsAt lists the misses of followUp's ticket parts at commit, with no
// live Judge. A project without git has no commits: its folder is checked as it
// is now.
func (j *Judges) CheckPartsAt(followUp tickets.Address, commit string, parts []wirejudges.Part) (misses []string, err error) {
	dir, err := j.d.Projects.Dir(followUp.Project)
	if err != nil {
		return nil, err
	}
	pf, err := j.d.Projects.ProjectFile(dir)
	if err != nil {
		return nil, err
	}
	// An empty root would check the server's own working folder.
	var repo string
	if pf.Repo != nil {
		repo = *pf.Repo
	}
	if info, err := os.Stat(repo); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%s has no folder to check the parts in: %q", followUp.Project, repo)
	}

	root := repo
	if !noGit(pf) {
		if !commitHash.MatchString(commit) {
			return nil, fmt.Errorf("%q is not a commit hash", commit)
		}
		tmp, err := os.MkdirTemp("", "gx-judge-parts-*")
		if err != nil {
			return nil, err
		}
		defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
		root = filepath.Join(tmp, "tree")
		if err := git.AddScratchWorktree(repo, root, commit); err != nil {
			return nil, fmt.Errorf("check out %s: %w", commit, err)
		}
		// Runs before the temp dir goes, so git forgets the worktree.
		defer func() { err = errors.Join(err, git.RemoveWorktree(git.Repo{Root: repo}, root, true)) }()
	}

	result := wirejudges.Result{Result: wirejudges.ResultReady, Parts: parts}
	s, err := j.pub.submissionOf(record{session: session{Checkout: root}}, followUp.Project, result)
	if err != nil {
		return nil, err
	}
	return checkParts(s, result), nil
}
