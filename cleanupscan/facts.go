package cleanupscan

import (
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
)

// branchFacts is what one pass over a repo's branches reads once. Every
// "contained" answer comes from the refs as last fetched.
type branchFacts struct {
	commonDir string
	tips      map[string]string // by branch
	offOrigin map[string]bool   // commits of the branches that no origin ref holds
}

func readBranchFacts(repo git.Repo, names []string, tips map[string]string) (branchFacts, error) {
	facts := branchFacts{tips: tips, offOrigin: map[string]bool{}}
	var err error
	if _, facts.commonDir, err = git.GitDirs(repo.Root); err != nil {
		return facts, err
	}
	revs := []string{}
	for _, name := range names {
		if tip := facts.tips[name]; tip != "" {
			revs = append(revs, tip)
		}
	}
	// With no tips rev-list has nothing to start from and fails.
	if len(revs) == 0 {
		return facts, nil
	}
	missing, err := history.RevList(repo.Root, append(revs, "--not", "--remotes=origin")...)
	if err != nil {
		return facts, err
	}
	for _, id := range missing {
		facts.offOrigin[id] = true
	}
	return facts, nil
}

func (f branchFacts) onOrigin(branch string) bool {
	tip := f.tips[branch]
	return tip != "" && !f.offOrigin[tip]
}

// onlyHere counts the commits of scan's branch that neither origin nor the
// trunk holds. It asks git only about a branch that can have any. Origin never
// counts for an attic branch: git.OriginProof proves none, so a removal must
// name its commits.
func onlyHere(repo git.Repo, f branchFacts, scan WorktreeScan) (int, error) {
	attic := strings.HasPrefix(scan.Branch, atticRefPrefix)
	if scan.OnOrigin && !attic || scan.DeleteMode != DeleteNone || f.tips[scan.Branch] == "" {
		return 0, nil
	}
	not := []string{f.tips[scan.Branch], "--not", repo.Trunk}
	if !attic {
		not = append(not, "--remotes=origin")
	}
	ids, err := history.RevList(repo.Root, not...)
	return len(ids), err
}

// headKept reports whether a local or origin branch holds commit. A commit git
// cannot read is held by none.
func headKept(repo git.Repo, commit string) bool {
	for _, prefix := range []string{"refs/heads", "refs/remotes/origin"} {
		refs, err := history.RefsContaining(repo.Root, prefix, []string{commit})
		if err == nil && len(refs) > 0 {
			return true
		}
	}
	return false
}

// fill sets the facts a row takes from its worktree's state.
func (s worktreeState) fill(scan *WorktreeScan) {
	scan.Dirty, scan.Problem, scan.Folder, scan.Locked = s.dirty, s.problem, s.folder, s.locked
	scan.InProgress, scan.InProgressBranch = s.inProgress, s.inProgressBranch
	scan.Main, scan.DirtyFiles, scan.ProblemDetail = s.main, s.dirtyFiles, s.problemDetail
	scan.FilesToken = s.filesToken
}
