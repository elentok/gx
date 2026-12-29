package catalog

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/merge/rebasepanel"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// The screen epics of rebase-on-main: every one is named slow-tests and lives
// in its own project, one per look of the stored mock. They hold the tickets
// the screens show.
const (
	screenEpic     = "slow-tests"
	screenPlain    = "gx"
	screenIdle     = "gx-idle"
	screenRebasing = "gx-rebasing"
	screenConflict = "gx-conflict"
	screenFailed   = "gx-failed"
	screenOldBase  = "gx-old-base"
	screenRefused  = "gx-refused"
)

// screenTickets is 01-03 done, then 04 to 07. soak is 06's state: paused while
// a rebase has not finished, claimed after it.
func screenTickets(soakPaused bool) []spec.Ticket {
	done := func(id, slug, title string, cost float64) spec.Ticket {
		return spec.Ticket{ID: id, Slug: slug, Opts: servertest.TicketOpts{
			Title: title, Status: "done", ElapsedTime: 240, TotalTokens: 1000, ActualCost: cost,
		}}
	}
	claimed := servertest.TicketOpts{Status: "claimed"}
	with := func(o servertest.TicketOpts, title string) servertest.TicketOpts {
		o.Title = title
		return o
	}
	soak := claimed
	if soakPaused {
		soak = servertest.TicketOpts{PauseReason: "manual"}
	}
	return []spec.Ticket{
		done("01", "profile", "Profile the suite", 0.47),
		done("02", "split", "Split the slow package", 0.47),
		done("03", "cache", "Cache the build", 0.48),
		{ID: "04", Slug: "speed-up-fixtures", Opts: with(claimed, "Speed up fixtures")},
		{ID: "05", Slug: "prune-slow-tests", Opts: with(claimed, "Prune slow tests")},
		{ID: "06", Slug: "add-soak-run", Opts: with(soak, "Add soak run")},
		{ID: "07", Slug: "report-timings", Opts: with(servertest.TicketOpts{BlockedBy: []string{"06"}}, "Report timings")},
	}
}

// screenAgents are the tickets the queue runs on the plain screen, so its confirm
// has agents to stop, and on the refused screen, so it reads Running.
var screenAgents = []string{"04", "05"}

const screenPRHead = "7900000000000000000000000000000000000079"

func screenPR() ghfake.PR {
	return ghfake.PR{Number: 79, URL: "https://github.com/" + ghfake.Repo + "/pull/79", Head: screenEpic, Base: "main", State: "OPEN", HeadSHA: screenPRHead, Mergeable: "MERGEABLE"}
}

// screenShapes are the screens of the stored mock. The plain screen shares the
// project repo; the others have repos of their own.
func screenShapes() shapeSet {
	pr := screenPR()
	var claimed []string
	for _, id := range screenAgents {
		for _, p := range []string{screenPlain, screenRefused} {
			claimed = append(claimed, p+":"+screenEpic+"/"+id)
		}
	}
	return shapeSet{
		epics: screenEpics(),
		epicMeta: map[string]string{
			screenPlain + ":" + screenEpic:   fmt.Sprintf("status: open\npr_number: %d\npr_url: %s\n", pr.Number, pr.URL),
			screenRefused + ":" + screenEpic: "status: open\nrebase_push: refused\n",
		},
		runLog: screenRefusedRunLog(),
		queue:  []string{screenPlain + ":" + screenEpic, screenRefused + ":" + screenEpic},
		behaviour: map[string]string{
			agentfake.ResolveKey(screenEpic):                                 agentfake.BehaviourResolveHold,
			agentfake.ResolveKey(worktree.IterationBranch(screenEpic, "05")): agentfake.BehaviourResolveHold,
		},
		prs:        []ghfake.PR{pr},
		checks:     map[string][]ghfake.Check{screenPRHead: nil},
		ownRepos:   []string{screenIdle, screenRebasing, screenConflict, screenFailed, screenOldBase, screenRefused},
		agentRepos: []string{screenRefused},
		ownGitSetup: map[string]func(spec.Git, string) error{
			screenIdle:     screenIdleGitSetup,
			screenRebasing: screenRebasingGitSetup,
			screenConflict: screenConflictGitSetup,
			// The same clash on the feature branch; its conflict agent gives up.
			screenFailed:  screenConflictGitSetup,
			screenOldBase: screenOldBaseGitSetup,
			screenRefused: screenRefusedGitSetup,
		},
		// No commit of its own: the mock's menu has no Show diff.
		cutBranches: func(git spec.Git, repo string) error { return git(repo, "branch", screenEpic) },
		originSetup: func(git spec.Git, repo string) error { return git(repo, "push", "-q", "origin", screenEpic) },
		claimed:     claimed,
		postStart: func(env output.PostStartEnv, wtDir string) error {
			if err := addScreenTicketWorktree(env.Git, env.Repo, wtDir); err != nil {
				return err
			}
			return screenWorkerConfigs(env.Root, env.Repo)
		},
	}
}

// screenRefusedRunLog is a finished rebase of three ticket branches whose push
// was refused.
func screenRefusedRunLog() map[string][]spec.RunLogLine {
	line := func(t events.Type, ticket string) spec.RunLogLine {
		return spec.RunLogLine{Type: string(t), Ticket: ticket}
	}
	return map[string][]spec.RunLogLine{screenRefused + ":" + screenEpic: {
		line(events.RebaseStarted, ""),
		{Type: string(events.RebaseStep), Reason: rebasepanel.AgentsStopped + "2"},
		line(events.RebaseStep, "04"),
		line(events.RebaseStep, "05"),
		line(events.RebaseStep, "06"),
		line(events.RebaseFinished, ""),
		line(events.RebasePushRefused, ""),
	}}
}

// screenRemoteCommits adds Dana's commits to origin's feature branch and leaves
// the local branch behind, so a push again has commits to overwrite.
func screenRemoteCommits(run spec.Git, repo string) error {
	tmp, err := os.MkdirTemp("", "gxfixture-dana-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := run(repo, "worktree", "add", "-q", "--detach", tmp, screenEpic); err != nil {
		return err
	}
	for _, subject := range []string{"Fix flaky timeout", "Bump retry count"} {
		if err := run(tmp, "commit", "-q", "--allow-empty", "--author", "Dana <dana@example.com>", "-m", subject); err != nil {
			return err
		}
	}
	if err := run(tmp, "push", "-q", "origin", "HEAD:refs/heads/"+screenEpic); err != nil {
		return err
	}
	return run(repo, "worktree", "remove", "--force", tmp)
}

// screenRefusedGitSetup gives the refused screen an origin of its own: the fake
// origin belongs to the shared repo only.
func screenRefusedGitSetup(run spec.Git, repo string) error {
	if _, err := screenHeldRepo(run, repo); err != nil {
		return err
	}
	origin := repo + "-origin.git"
	for _, args := range [][]string{
		{"init", "-q", "--bare", "-b", "main", origin},
		{"remote", "add", "origin", origin},
		{"push", "-q", "origin", "main", screenEpic},
	} {
		if err := run(repo, args...); err != nil {
			return err
		}
	}
	return screenRemoteCommits(run, repo)
}

// screenIdleGitSetup gives the idle screen one ticket branch with its worktree.
// It has a repo of its own, so it does not see the plain screen's branches.
func screenIdleGitSetup(run spec.Git, repo string) error {
	if err := run(repo, "branch", screenEpic); err != nil {
		return err
	}
	found, err := git.FindRepo(repo)
	if err != nil {
		return err
	}
	return addScreenTicketWorktree(run, repo, found.LinkedWorktreeDir())
}

// screenHeldRepo is a screen's own repo with a feature worktree, and the worker
// config excluded from git so the fake conflict agent's copy survives a rebase.
func screenHeldRepo(run spec.Git, repo string) (wtDir string, err error) {
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	if err := os.WriteFile(exclude, []byte(agentfake.WorkerConfigFile+"\n"), 0o644); err != nil {
		return "", err
	}
	if err := run(repo, "branch", screenEpic); err != nil {
		return "", err
	}
	found, err := git.FindRepo(repo)
	if err != nil {
		return "", err
	}
	wtDir = found.LinkedWorktreeDir()
	return wtDir, run(repo, "worktree", "add", "-q", filepath.Join(wtDir, screenEpic), screenEpic)
}

// commitFile commits a new file in the worktree at dir.
func commitFile(run spec.Git, dir, file, content string) error {
	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
		return err
	}
	if err := run(dir, "add", file); err != nil {
		return err
	}
	return run(dir, "commit", "-q", "-m", "add "+file)
}

// screenRebasingGitSetup gives tickets 04 and 05 a branch each; trunk clashes
// with 05's file, so the rebase stops on the second ticket.
func screenRebasingGitSetup(run spec.Git, repo string) error {
	wtDir, err := screenHeldRepo(run, repo)
	if err != nil {
		return err
	}
	for id, file := range map[string]string{"04": "fixtures.txt", "05": clashFile} {
		dir := worktree.IterationWorktreePath(wtDir, screenEpic, id)
		if err := run(repo, "worktree", "add", "-q", "-b", worktree.IterationBranch(screenEpic, id), dir, screenEpic); err != nil {
			return err
		}
		if err := commitFile(run, dir, file, "ticket"); err != nil {
			return err
		}
	}
	return commitFile(run, repo, clashFile, "trunk")
}

// screenConflictGitSetup makes the feature branch itself clash with trunk.
func screenConflictGitSetup(run spec.Git, repo string) error {
	wtDir, err := screenHeldRepo(run, repo)
	if err != nil {
		return err
	}
	if err := commitFile(run, filepath.Join(wtDir, screenEpic), clashFile, "feature"); err != nil {
		return err
	}
	return commitFile(run, repo, clashFile, "trunk")
}

// screenOldBaseGitSetup gives tickets 04 to 06 a branch each; only 06 clashes
// with trunk, so the rebase finishes with 06 left on the old base.
func screenOldBaseGitSetup(run spec.Git, repo string) error {
	wtDir, err := screenHeldRepo(run, repo)
	if err != nil {
		return err
	}
	for id, file := range map[string]string{"04": "fixtures.txt", "05": "prune.txt", "06": clashFile} {
		dir := worktree.IterationWorktreePath(wtDir, screenEpic, id)
		if err := run(repo, "worktree", "add", "-q", "-b", worktree.IterationBranch(screenEpic, id), dir, screenEpic); err != nil {
			return err
		}
		if err := commitFile(run, dir, file, "ticket"); err != nil {
			return err
		}
	}
	return commitFile(run, repo, clashFile, "trunk")
}

// screenWorkerConfigs copies the shared repo's worker config into the worktrees
// the screens' conflict agents run in. A failing screen needs its own copy:
// behaviour keys are branch names, and the shared config holds the feature
// branch for the conflict screen.
func screenWorkerConfigs(root, sharedRepo string) error {
	raw, err := os.ReadFile(filepath.Join(sharedRepo, agentfake.WorkerConfigFile))
	if err != nil {
		return err
	}
	var shared agentfake.WorkerConfig
	if err := json.Unmarshal(raw, &shared); err != nil {
		return err
	}
	feature := func(wtDir string) string { return filepath.Join(wtDir, screenEpic) }
	ticket := func(id string) func(string) string {
		return func(wtDir string) string { return worktree.IterationWorktreePath(wtDir, screenEpic, id) }
	}
	for _, c := range []struct {
		project string
		dir     func(wtDir string) string
		fails   string
	}{
		{project: screenRebasing, dir: ticket("05")},
		{project: screenConflict, dir: feature},
		{project: screenFailed, dir: feature, fails: screenEpic},
		{project: screenOldBase, dir: ticket("06"), fails: worktree.IterationBranch(screenEpic, "06")},
	} {
		cfg := shared
		if c.fails != "" {
			cfg.Behaviour = maps.Clone(shared.Behaviour)
			cfg.Behaviour[agentfake.ResolveKey(c.fails)] = agentfake.BehaviourResolveFail
		}
		out, err := json.Marshal(cfg)
		if err != nil {
			return err
		}
		found, err := git.FindRepo(filepath.Join(root, c.project+"-repo"))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(c.dir(found.LinkedWorktreeDir()), agentfake.WorkerConfigFile), out, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// addScreenTicketWorktree makes the branch and worktree of the paused ticket 06.
func addScreenTicketWorktree(run spec.Git, repo, wtDir string) error {
	return run(repo, "worktree", "add", "-q", "-b", worktree.IterationBranch(screenEpic, "06"),
		worktree.IterationWorktreePath(wtDir, screenEpic, "06"), screenEpic)
}

func screenEpics() []spec.Epic {
	epic := func(p string, soakPaused bool) spec.Epic {
		return spec.Epic{Project: p, Name: screenEpic, Tickets: screenTickets(soakPaused)}
	}
	// The queue claims these; only a server claim makes an epic read Running.
	unclaimed := func(e spec.Epic) spec.Epic {
		for i, t := range e.Tickets {
			if slices.Contains(screenAgents, t.ID) {
				e.Tickets[i].Opts.Status = ""
			}
		}
		return e
	}
	return []spec.Epic{
		unclaimed(epic(screenPlain, true)),
		epic(screenIdle, true),
		epic(screenRebasing, true),
		epic(screenConflict, true),
		epic(screenFailed, true),
		epic(screenOldBase, false),
		unclaimed(epic(screenRefused, false)),
	}
}
