package catalog

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// The rebase-on-main shapes that need git conflicts or a branch chain.
const (
	shapeRebasing            = "rebasing"
	shapeFailed              = "failed"
	shapeConflictFeature     = "conflict-feature"
	shapeConflictTicket      = "conflict-ticket"
	shapeConflictTicketFixed = "conflict-ticket-fixed"
	shapeLeafChain           = "leaf-chain"
	shapeFinishedBase        = "finished-base"
	shapeOldBaseThenFixed    = "old-base-then-fixed"
)

// clashFile is the file trunk and a branch both add, so a rebase of the branch
// stops on it.
const clashFile = "clash.txt"

// shapeFeatureConflicts and shapeTicketConflicts are the epics whose feature
// branch, or ticket 01's branch, clashes with the new trunk.
var (
	shapeFeatureConflicts = []string{shapeFailed, shapeConflictFeature}
	shapeTicketConflicts  = []string{shapeConflictTicket, shapeConflictTicketFixed, shapeOldBaseThenFixed}
	// shapeFailingBranches are the branches whose conflict the fake conflict
	// agent leaves in place; it fixes every other one.
	shapeFailingBranches = []string{shapeFailed, worktree.IterationBranch(shapeConflictTicket, "01"), worktree.IterationBranch(shapeOldBaseThenFixed, "01")}
)

// conflictShapes are the conflict and branch-chain shapes. Their branches clash
// with trunk once it holds clashFile (trunkAddsClash).
func conflictShapes() shapeSet {
	return shapeSet{
		epics:       shapeEpics(),
		behaviour:   shapeBehaviour(),
		cutBranches: shapesGitSetup,
		postStart:   shapesPostStart,
	}
}

func shapeEpics() []spec.Epic {
	done := servertest.TicketOpts{Status: "done"}
	one := func(slug string) []spec.Ticket { return []spec.Ticket{{ID: "01", Slug: slug, Opts: done}} }
	two := []spec.Ticket{
		{ID: "01", Slug: "first", Opts: done},
		{ID: "02", Slug: "second", Opts: servertest.TicketOpts{Status: "done", BlockedBy: []string{"01"}}},
	}
	return []spec.Epic{
		{Project: project, Name: shapeRebasing, Tickets: one("first")},
		{Project: project, Name: shapeFailed, Tickets: one("first")},
		{Project: project, Name: shapeConflictFeature, Tickets: one("first")},
		{Project: project, Name: shapeConflictTicket, Tickets: one("first")},
		{Project: project, Name: shapeConflictTicketFixed, Tickets: one("first")},
		{Project: project, Name: shapeLeafChain, Tickets: two},
		{Project: project, Name: shapeFinishedBase, Tickets: []spec.Ticket{
			{ID: "01", Slug: "first", Opts: done},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}},
		{Project: project, Name: shapeOldBaseThenFixed, Tickets: one("first")},
	}
}

// shapeBehaviour sets the fake conflict agent to fail on the branches that
// must stay conflicted, and to wait on those whose rebase must stay running.
// Keys are branch names alone, so a held name is held in every repo.
func shapeBehaviour() map[string]string {
	b := map[string]string{}
	for _, branch := range shapeFailingBranches {
		b[agentfake.ResolveKey(branch)] = agentfake.BehaviourResolveFail
	}
	b[agentfake.ResolveKey(shapeConflictFeature)] = agentfake.BehaviourResolveHold
	return b
}

// branchFrom commits file on a new branch cut from base, then returns to main.
func branchFrom(git spec.Git, repo, branch, base, file, content string) error {
	if err := git(repo, "checkout", "-q", "-b", branch, base); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(repo, file), []byte(content), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", file}, {"commit", "-q", "-m", branch}, {"checkout", "-q", "main"}} {
		if err := git(repo, args...); err != nil {
			return err
		}
	}
	return nil
}

// shapesGitSetup cuts the shape branches off trunk.
func shapesGitSetup(git spec.Git, repo string) error {
	featureOnly := []string{shapeRebasing, shapeLeafChain, shapeFinishedBase}
	for _, name := range append(append([]string{}, shapeTicketConflicts...), featureOnly...) {
		if err := spec.CommitOnBranch(git, repo, name, name+".txt", name); err != nil {
			return err
		}
	}
	for _, name := range shapeFeatureConflicts {
		if err := spec.CommitOnBranch(git, repo, name, clashFile, "feature"); err != nil {
			return err
		}
	}
	for _, name := range shapeTicketConflicts {
		if err := branchFrom(git, repo, worktree.IterationBranch(name, "01"), name, clashFile, "ticket"); err != nil {
			return err
		}
	}
	item := func(name, id string) string { return worktree.IterationBranch(name, id) }
	if err := branchFrom(git, repo, item(shapeLeafChain, "01"), shapeLeafChain, "chain-01.txt", "01"); err != nil {
		return err
	}
	if err := branchFrom(git, repo, item(shapeLeafChain, "02"), item(shapeLeafChain, "01"), "chain-02.txt", "02"); err != nil {
		return err
	}
	if err := branchFrom(git, repo, item(shapeFinishedBase, "01"), shapeFinishedBase, "base.txt", "01"); err != nil {
		return err
	}
	return branchFrom(git, repo, item(shapeFinishedBase, "02"), item(shapeFinishedBase, "01"), "running.txt", "02")
}

// trunkAddsClash commits clashFile on trunk, so every conflict shape has work
// that stops on it.
func trunkAddsClash(git spec.Git, repo string) error {
	if err := os.WriteFile(filepath.Join(repo, clashFile), []byte("trunk"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", clashFile}, {"commit", "-q", "-m", "trunk adds the clash file"}} {
		if err := git(repo, args...); err != nil {
			return err
		}
	}
	return nil
}

// shapesPostStart gives the shape epics the worktrees a rebase needs: the
// feature worktree of each, and the worktree of every ticket branch cut in
// shapesGitSetup. wtDir is where the server keeps worktrees.
func shapesPostStart(env output.PostStartEnv, wtDir string) error {
	add := func(path, branch string) error { return env.Git(env.Repo, "worktree", "add", "-q", path, branch) }
	for _, e := range shapeEpics() {
		if err := add(filepath.Join(wtDir, e.Name), e.Name); err != nil {
			return err
		}
		for _, t := range e.Tickets {
			branch := worktree.IterationBranch(e.Name, t.ID)
			if err := env.Git(env.Repo, "rev-parse", "-q", "--verify", "refs/heads/"+branch); err != nil {
				continue
			}
			if err := add(worktree.IterationWorktreePath(wtDir, e.Name, t.ID), branch); err != nil {
				return err
			}
		}
	}
	return nil
}
