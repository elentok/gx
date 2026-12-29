package catalog

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// shapeSet is everything one group of rebase-on-main shapes owns. A set leaves a
// field empty when it needs nothing for it.
type shapeSet struct {
	epics        []spec.Epic
	epicMeta     map[string]string
	runLog       map[string][]spec.RunLogLine
	queue        []string
	behaviour    map[string]string
	prs          []ghfake.PR
	checks       map[string][]ghfake.Check
	refusePushes []string
	ownRepos     []string
	agentRepos   []string
	ownGitSetup  map[string]func(spec.Git, string) error
	// cutBranches runs in the shared repo, before trunk moves.
	cutBranches func(git spec.Git, repo string) error
	originSetup func(git spec.Git, repo string) error
	// claimed are the tickets whose agents must have claimed them before any
	// set's postStart runs.
	claimed []string
	// postStart gets the directory where the server keeps worktrees.
	postStart func(env output.PostStartEnv, wtDir string) error
}

// The rebase-on-main epics, one per shape and named by it. Later tickets find
// an epic by these names.
const (
	rebaseIdle        = "idle"
	rebaseRunning     = "running"
	rebasePR          = "pr"
	rebasePushedNoPR  = "pushed-no-pr"
	rebaseMerging     = "merging"
	rebaseStacked     = "stacked"
	rebaseNoBranch    = "no-branch"
	rebaseStackedBase = "stacked-base"
	rebasePRNumber    = 77
	rebasePRHead      = "7700000000000000000000000000000000000077"
)

// trunkMovesOn commits file on trunk, which is checked out in repo.
func trunkMovesOn(git spec.Git, repo, file string) error {
	if err := os.WriteFile(filepath.Join(repo, file), []byte("moved on"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", file}, {"commit", "-q", "-m", "trunk moves on: " + file}} {
		if err := git(repo, args...); err != nil {
			return err
		}
	}
	return nil
}

// waitClaimed polls until the ticket's agent has claimed it.
func waitClaimed(env output.PostStartEnv, addr string) error {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		out, err := env.Gx(env.Repo, "tickets", "show", addr)
		if err == nil && strings.Contains(string(out), "status: claimed") {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("%s was not claimed in time", addr)
}

// basicShapes are the shapes that differ only in their epic's state.
func basicShapes() shapeSet {
	step := func(id, slug string, o servertest.TicketOpts) spec.Ticket {
		return spec.Ticket{ID: id, Slug: slug, Opts: o}
	}
	paused := servertest.TicketOpts{PauseReason: "manual"}
	live := func() []spec.Ticket {
		return []spec.Ticket{step("01", "first", servertest.TicketOpts{}), step("02", "second", servertest.TicketOpts{}), step("03", "set-aside", paused)}
	}
	addr := func(name string) string { return project + ":" + name }
	prURL := "https://github.com/" + ghfake.Repo + "/pull/77"
	return shapeSet{
		epics: []spec.Epic{
			{Project: project, Name: rebaseIdle, Tickets: []spec.Ticket{step("01", "first", paused), step("02", "second", paused)}},
			{Project: project, Name: rebaseRunning, Tickets: live()},
			{Project: project, Name: rebasePR, Tickets: live()},
			{Project: project, Name: rebasePushedNoPR, Tickets: []spec.Ticket{step("01", "first", servertest.TicketOpts{Status: "done"})}},
			{Project: project, Name: rebaseMerging, Tickets: []spec.Ticket{step("01", "first", servertest.TicketOpts{Status: "done"}), step("02", "finish", servertest.TicketOpts{Type: "merge"})}},
			{Project: project, Name: rebaseStackedBase, Tickets: []spec.Ticket{step("01", "first", servertest.TicketOpts{Status: "done"})}},
			{Project: project, Name: rebaseStacked, Tickets: []spec.Ticket{step("01", "first", servertest.TicketOpts{Status: "done"})}},
			{Project: project, Name: rebaseNoBranch, Tickets: []spec.Ticket{step("01", "first", paused)}},
		},
		epicMeta: map[string]string{
			addr(rebasePR):      "status: open\npr_number: 77\npr_url: " + prURL + "\n",
			addr(rebaseStacked): "status: open\nbase: " + rebaseStackedBase + "\nblocked_by: [" + rebaseStackedBase + "]\n",
		},
		queue:     []string{addr(rebaseRunning), addr(rebasePR)},
		behaviour: map[string]string{agentfake.ResolveKey(worktree.IterationBranch(rebaseRunning, "02")): agentfake.BehaviourResolveHold},
		prs:       []ghfake.PR{{Number: rebasePRNumber, URL: prURL, Head: rebasePR, Base: "main", State: "OPEN", HeadSHA: rebasePRHead, Mergeable: "MERGEABLE"}},
		checks:    map[string][]ghfake.Check{rebasePRHead: nil},
		cutBranches: func(git spec.Git, repo string) error {
			for _, b := range []string{rebaseIdle, rebaseRunning, rebasePR, rebasePushedNoPR, rebaseMerging, rebaseStacked, rebaseStackedBase} {
				if err := spec.CommitOnBranch(git, repo, b, b+".txt", b); err != nil {
					return err
				}
			}
			return nil
		},
		originSetup: func(git spec.Git, repo string) error {
			for _, b := range []string{rebasePR, rebasePushedNoPR} {
				if err := git(repo, "push", "-q", "origin", b); err != nil {
					return err
				}
			}
			return nil
		},
		claimed: []string{addr(rebaseRunning) + "/01", addr(rebaseRunning) + "/02", addr(rebasePR) + "/01", addr(rebasePR) + "/02"},
		postStart: func(env output.PostStartEnv, wtDir string) error {
			// The paused ticket of running has a branch too, so its confirm lists it.
			if err := env.Git(env.Repo, "worktree", "add", "-q", "-b", worktree.IterationBranch(rebaseRunning, "03"),
				worktree.IterationWorktreePath(wtDir, rebaseRunning, "03"), rebaseRunning); err != nil {
				return err
			}
			// Uncommitted here and committed by the late trunk move: the stop step
			// saves it, so 02's rebase stops on it and stays at step 3.
			dirty := filepath.Join(worktree.IterationWorktreePath(wtDir, rebaseRunning, "02"), "trunk-late.txt")
			return os.WriteFile(dirty, []byte("ticket"), 0o644)
		},
	}
}

// rebaseOnMain is one epic per Rebase on main shape. Every epic that has a
// feature branch is cut from trunk before trunk moves on, so a rebase has work.
func rebaseOnMain() spec.Scenario {
	basic, push, conflict, screen := basicShapes(), pushShapes(), conflictShapes(), screenShapes()
	// The queue, its claims and the branches go in one order, the epics and the
	// post-start steps in another.
	queued := []shapeSet{basic, push, conflict, screen}
	seeded := []shapeSet{conflict, push, screen, basic}

	s := spec.Scenario{
		EpicMeta:     map[string]string{},
		RunLog:       map[string][]spec.RunLogLine{},
		ProjectExtra: map[string]string{project: `,"delivery":"pr"`},
		Config:       []string{"execution-queue.max-agents=12"},
		Behaviour:    map[string]string{},
		Hold:         true,
		OwnGitSetup:  map[string]func(spec.Git, string) error{},
	}
	gh := &spec.FakeGH{State: ghfake.State{Checks: map[string][]ghfake.Check{}}}
	for _, set := range queued {
		s.Queue = append(s.Queue, set.queue...)
		maps.Copy(s.EpicMeta, set.epicMeta)
		maps.Copy(s.RunLog, set.runLog)
		maps.Copy(s.Behaviour, set.behaviour)
		s.OwnRepos = append(s.OwnRepos, set.ownRepos...)
		s.AgentRepos = append(s.AgentRepos, set.agentRepos...)
		maps.Copy(s.OwnGitSetup, set.ownGitSetup)
		gh.State.PRs = append(gh.State.PRs, set.prs...)
		maps.Copy(gh.State.Checks, set.checks)
		gh.RefusePushes = append(gh.RefusePushes, set.refusePushes...)
	}
	for _, set := range seeded {
		s.Epics = append(s.Epics, set.epics...)
	}
	s.GitSetup = func(git spec.Git, repo string) error {
		for _, set := range queued {
			if set.cutBranches == nil {
				continue
			}
			if err := set.cutBranches(git, repo); err != nil {
				return err
			}
		}
		// Trunk moves only now: a branch cut after the clash file would not clash.
		if err := trunkAddsClash(git, repo); err != nil {
			return err
		}
		return trunkMovesOn(git, repo, "trunk.txt")
	}
	gh.OriginSetup = func(git spec.Git, repo string) error {
		for _, set := range queued {
			if set.originSetup == nil {
				continue
			}
			if err := set.originSetup(git, repo); err != nil {
				return err
			}
		}
		return nil
	}
	s.FakeGH = gh
	s.PostStart = func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		for _, set := range queued {
			for _, ticket := range set.claimed {
				if err := waitClaimed(env, ticket); err != nil {
					return nil, err
				}
			}
		}
		wtDir, err := serverWorktreeDir(env, project+":"+rebaseRunning)
		if err != nil {
			return nil, err
		}
		for _, set := range seeded {
			if set.postStart == nil {
				continue
			}
			if err := set.postStart(env, wtDir); err != nil {
				return nil, err
			}
		}
		// A claim brings trunk into the epic branch, so trunk moves again once every agent is claimed.
		return nil, trunkMovesOn(env.Git, env.Repo, "trunk-late.txt")
	}
	return s
}

// serverWorktreeDir is where the server keeps worktrees, read from a session of
// one of the epic's tickets.
func serverWorktreeDir(env output.PostStartEnv, epic string) (string, error) {
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		sessions, err := env.Sessions()
		if err != nil {
			return "", err
		}
		i := slices.IndexFunc(sessions, func(si wire.SessionInfo) bool {
			return strings.HasPrefix(si.Ticket, epic+"/") && si.Dir != ""
		})
		if i >= 0 {
			return filepath.Dir(sessions[i].Dir), nil
		}
	}
	return "", fmt.Errorf("no session for a %s ticket", epic)
}
