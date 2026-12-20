package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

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

// rebaseOnMain is one epic per Rebase on main shape. Every epic that has a
// feature branch is cut from trunk before trunk moves on, so a rebase has work.
func rebaseOnMain() spec.Scenario {
	step := func(id, slug string, o servertest.TicketOpts) spec.Ticket {
		return spec.Ticket{ID: id, Slug: slug, Opts: o}
	}
	paused := servertest.TicketOpts{PauseReason: "manual"}
	live := func() []spec.Ticket {
		return []spec.Ticket{step("01", "first", servertest.TicketOpts{}), step("02", "second", servertest.TicketOpts{}), step("03", "set-aside", paused)}
	}
	addr := func(name string) string { return project + ":" + name }
	prURL := "https://github.com/" + ghfake.Repo + "/pull/77"
	branches := []string{rebaseIdle, rebaseRunning, rebasePR, rebasePushedNoPR, rebaseMerging, rebaseStacked, rebaseStackedBase}
	return spec.Scenario{
		Epics: append(append(shapeEpics(), pushShapeEpics()...), []spec.Epic{
			{Project: project, Name: rebaseIdle, Tickets: []spec.Ticket{step("01", "first", paused), step("02", "second", paused)}},
			{Project: project, Name: rebaseRunning, Tickets: live()},
			{Project: project, Name: rebasePR, Tickets: live()},
			{Project: project, Name: rebasePushedNoPR, Tickets: []spec.Ticket{step("01", "first", servertest.TicketOpts{Status: "done"})}},
			{Project: project, Name: rebaseMerging, Tickets: []spec.Ticket{step("01", "first", servertest.TicketOpts{Status: "done"}), step("02", "finish", servertest.TicketOpts{Type: "merge"})}},
			{Project: project, Name: rebaseStackedBase, Tickets: []spec.Ticket{step("01", "first", servertest.TicketOpts{Status: "done"})}},
			{Project: project, Name: rebaseStacked, Tickets: []spec.Ticket{step("01", "first", servertest.TicketOpts{Status: "done"})}},
			{Project: project, Name: rebaseNoBranch, Tickets: []spec.Ticket{step("01", "first", paused)}},
		}...),
		EpicMeta: pushShapeEpicMeta(map[string]string{
			addr(rebasePR):      "status: open\npr_number: 77\npr_url: " + prURL + "\n",
			addr(rebaseStacked): "status: open\nbase: " + rebaseStackedBase + "\nblocked_by: [" + rebaseStackedBase + "]\n",
		}),
		ProjectExtra: map[string]string{project: `,"delivery":"pr"`},
		Queue:        []string{addr(rebaseRunning), addr(rebasePR), addr(pushMergeType), addr(pushCIFix)},
		Config:       []string{"execution-queue.max-agents=6"},
		Behaviour:    shapeBehaviour(),
		Hold:         true,
		GitSetup: func(git spec.Git, repo string) error {
			for _, b := range branches {
				if err := spec.CommitOnBranch(git, repo, b, b+".txt", b); err != nil {
					return err
				}
			}
			if err := pushShapesGitSetup(git, repo); err != nil {
				return err
			}
			if err := shapesGitSetup(git, repo); err != nil {
				return err
			}
			return trunkMovesOn(git, repo, "trunk.txt")
		},
		// A claim brings trunk into the epic branch, so trunk moves again once every agent is claimed.
		PostStart: func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
			for _, a := range []string{addr(rebaseRunning), addr(rebasePR)} {
				for _, id := range []string{"01", "02"} {
					if err := waitClaimed(env, a+"/"+id); err != nil {
						return nil, err
					}
				}
			}
			for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
				sessions, err := env.Sessions()
				if err != nil {
					return nil, err
				}
				for _, si := range sessions {
					if strings.HasPrefix(si.Ticket, addr(rebaseRunning)+"/") && si.Dir != "" {
						if err := shapesPostStart(env, filepath.Dir(si.Dir)); err != nil {
							return nil, err
						}
						if err := pushShapesPostStart(env, filepath.Dir(si.Dir)); err != nil {
							return nil, err
						}
						return nil, trunkMovesOn(env.Git, env.Repo, "trunk-late.txt")
					}
				}
			}
			return nil, fmt.Errorf("no session for a %s ticket", addr(rebaseRunning))
		},
		FakeGH: &spec.FakeGH{
			State: ghfake.State{
				PRs:    append([]ghfake.PR{{Number: rebasePRNumber, URL: prURL, Head: rebasePR, Base: "main", State: "OPEN", HeadSHA: rebasePRHead, Mergeable: "MERGEABLE"}}, pushShapePRs()...),
				Checks: map[string][]ghfake.Check{rebasePRHead: nil, pushCIFixPRHead: nil},
			},
			RefusePushes: []string{pushRefused},
			OriginSetup: func(git spec.Git, repo string) error {
				for _, b := range []string{rebasePR, rebasePushedNoPR} {
					if err := git(repo, "push", "-q", "origin", b); err != nil {
						return err
					}
				}
				return pushShapesOrigin(git, repo)
			},
		},
	}
}
