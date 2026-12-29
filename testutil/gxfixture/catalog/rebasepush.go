package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/ticketlog"
)

// The rebase-on-main epics for the pause, resume and push cases. Later tickets
// find an epic by these names.
const (
	pushMergeType      = "merge-type"
	pushCIFix          = "ci-fix"
	pushAnswered       = "answered-during-pause"
	pushRefused        = "push-refused"
	pushFetchMovedRef  = "fetch-moved-ref"
	pushBranchDeleted  = "remote-branch-deleted"
	pushRemoteAhead    = "remote-ahead"
	pushCIFixPRNumber  = 78
	pushCIFixPRHead    = "7800000000000000000000000000000000000078"
	pushMergeDirtyFile = "uncommitted.txt"
)

// pushShapes are the pause, resume and push shapes.
func pushShapes() shapeSet {
	url := "https://github.com/" + ghfake.Repo + "/pull/78"
	return shapeSet{
		epics:        pushShapeEpics(),
		epicMeta:     map[string]string{project + ":" + pushCIFix: fmt.Sprintf("status: open\npr_number: %d\npr_url: %s\n", pushCIFixPRNumber, url)},
		queue:        []string{project + ":" + pushMergeType, project + ":" + pushCIFix},
		prs:          []ghfake.PR{{Number: pushCIFixPRNumber, URL: url, Head: pushCIFix, Base: "main", State: "OPEN", HeadSHA: pushCIFixPRHead, Mergeable: "MERGEABLE"}},
		checks:       map[string][]ghfake.Check{pushCIFixPRHead: nil},
		refusePushes: []string{pushRefused},
		cutBranches:  pushShapesGitSetup,
		originSetup:  pushShapesOrigin,
		postStart:    pushShapesPostStart,
	}
}

func pushShapeEpics() []spec.Epic {
	done := servertest.TicketOpts{Status: "done"}
	first := spec.Ticket{ID: "01", Slug: "first", Opts: done}
	then := func(slug string, o servertest.TicketOpts) []spec.Ticket {
		o.BlockedBy = []string{"01"}
		return []spec.Ticket{first, {ID: "02", Slug: slug, Opts: o}}
	}
	one := []spec.Ticket{first}
	return []spec.Epic{
		{Project: project, Name: pushMergeType, Tickets: then("finish", servertest.TicketOpts{Type: "merge"})},
		{Project: project, Name: pushCIFix, Tickets: then("fix-ci", servertest.TicketOpts{Type: "ci-fix"})},
		{Project: project, Name: pushAnswered, Tickets: []spec.Ticket{{ID: "01", Slug: "asks", Opts: servertest.TicketOpts{}}}},
		{Project: project, Name: pushRefused, Tickets: one},
		{Project: project, Name: pushFetchMovedRef, Tickets: one},
		{Project: project, Name: pushBranchDeleted, Tickets: one},
		{Project: project, Name: pushRemoteAhead, Tickets: one},
	}
}

// pushShapesGitSetup cuts the feature branch of each shape off trunk.
func pushShapesGitSetup(git spec.Git, repo string) error {
	for _, b := range []string{pushMergeType, pushCIFix, pushRefused, pushFetchMovedRef, pushBranchDeleted, pushRemoteAhead} {
		if err := spec.CommitOnBranch(git, repo, b, b+".txt", b); err != nil {
			return err
		}
	}
	return nil
}

// advanceOrigin puts one commit on origin's branch that the local branch lacks.
func advanceOrigin(git spec.Git, repo, branch string) error {
	if err := git(repo, "checkout", "-q", "-b", "advance", branch); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(repo, "remote-only.txt"), []byte("remote"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", "remote-only.txt"}, {"commit", "-q", "-m", "remote only"}, {"push", "-q", "origin", "advance:" + branch}, {"checkout", "-q", "main"}, {"branch", "-q", "-D", "advance"}} {
		if err := git(repo, args...); err != nil {
			return err
		}
	}
	return nil
}

// pushShapesOrigin pushes each remote shape's branch, then puts origin in the
// state its name says. The local remote-tracking ref stays where the last fetch
// left it, so fetch-moved-ref has a ref a fetch moves and remote-branch-deleted
// a ref a fetch prunes.
func pushShapesOrigin(git spec.Git, repo string) error {
	for _, b := range []string{pushCIFix, pushRefused, pushFetchMovedRef, pushBranchDeleted, pushRemoteAhead} {
		if err := git(repo, "push", "-q", "origin", b); err != nil {
			return err
		}
	}
	if err := advanceOrigin(git, repo, pushRemoteAhead); err != nil {
		return err
	}
	if err := advanceOrigin(git, repo, pushFetchMovedRef); err != nil {
		return err
	}
	if err := git(repo, "update-ref", "refs/remotes/origin/"+pushFetchMovedRef, pushFetchMovedRef); err != nil {
		return err
	}
	if err := git(repo, "push", "-q", "origin", "--delete", pushBranchDeleted); err != nil {
		return err
	}
	return git(repo, "update-ref", "refs/remotes/origin/"+pushBranchDeleted, pushBranchDeleted)
}

// ticketPath is the file of the ticket at addr, from `gx tickets show`.
func ticketPath(env output.PostStartEnv, addr string) (string, error) {
	out, err := env.Gx(env.Repo, "tickets", "show", addr)
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if p, ok := strings.CutPrefix(line, "path: "); ok {
			return strings.TrimSpace(p), nil
		}
	}
	return "", fmt.Errorf("no path in the show output of %s", addr)
}

// answerQuestion logs a question on the ticket and the person's answer to it,
// as a person's answer to a paused ticket does.
func answerQuestion(env output.PostStartEnv, addr string) error {
	path, err := ticketPath(env, addr)
	if err != nil {
		return err
	}
	q, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", PauseKind: "self-reported", Summary: "Keep the generated file?", Text: "Keep the generated file?", Handoff: "Resume after the answer."})
	if err != nil {
		return err
	}
	_, err = ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: q.Seq, Source: "web", Note: "Keep it."})
	return err
}

// featureWorktree is the checked-out worktree of branch, made at fallback when
// the server has not made one.
func featureWorktree(env output.PostStartEnv, branch, fallback string) (string, error) {
	repo, err := git.FindRepo(env.Repo)
	if err != nil {
		return "", err
	}
	worktrees, err := git.ListWorktrees(*repo)
	if err != nil {
		return "", err
	}
	for _, wt := range worktrees {
		if wt.Branch == branch {
			return wt.Path, nil
		}
	}
	return fallback, env.Git(env.Repo, "worktree", "add", "-q", fallback, branch)
}

// pushShapesPostStart waits for the merge-type and ci-fix agents, leaves
// uncommitted edits in the merge-type feature worktree and answers the
// question of answered-during-pause. wtDir is where the server keeps worktrees.
func pushShapesPostStart(env output.PostStartEnv, wtDir string) error {
	for _, name := range []string{pushMergeType, pushCIFix} {
		if err := waitClaimed(env, project+":"+name+"/02"); err != nil {
			return err
		}
	}
	dir, err := featureWorktree(env, pushMergeType, filepath.Join(wtDir, pushMergeType))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, pushMergeDirtyFile), []byte("edited"), 0o644); err != nil {
		return err
	}
	return answerQuestion(env, project+":"+pushAnswered+"/01")
}
