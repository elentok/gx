package ralphloop

import (
	"errors"
	"fmt"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/supervise/startprompt"
	"github.com/elentok/gx/ralphloop/worktree"
)

// rebaseConflictLabel starts the name of a rebase's conflict agent. The epic
// completes it: two epics of one project can rebase at the same time.
const rebaseConflictLabel = "rebase"

// ResolveRebaseConflict runs the conflict agent in dir, a worktree where a
// rebase stopped, and returns when it finishes. o names the epic, agent and
// model it runs under; its Ticket is the one the agent reports against.
func ResolveRebaseConflict(d deps.Deps, o OneIteration, dir string) error {
	return resolveRebaseConflict(d, iterationParams{
		WritableDirectories: o.WritableDirectories,
		CodexPassEnv:        o.CodexPassEnv,
		WorkspaceID:         o.WorkspaceID,
		RepoDir:             o.RepoDir,
		FeatureWorktree:     dir,
		FeatureBranch:       o.Epic,
		Agent:               o.Agent,
		Runner:              runnerName(d),
		Model:               o.Model,
		Effort:              o.Effort,
		Skill:               agent.DefaultWorkerSkill,
		Ticket:              o.Ticket,
		ScratchDir:          o.ScratchDir,
		SmartZone:           o.smartZone(),
		Gate:                supervise.NewGate(),
		Sink:                o.sink(),
		contextCap:          o.ContextCap,
	})
}

// resolveRebaseConflict runs the conflict agent in p.FeatureWorktree, where the
// rebase stopped.
func resolveRebaseConflict(d deps.Deps, p iterationParams) (resultErr error) {
	label := worktree.ConflictLabel(rebaseConflictLabel + "-" + p.FeatureBranch)
	prompt := conflictPrompt(p)
	if err := supervise.WaitClaudeLogin(d, p.launchAndPromptParams(label, "", "", p.FeatureWorktree), claudeauth.LoginHold{ToStart: claudeauth.ToStartConflict}); err != nil {
		return fmt.Errorf("waiting for the Claude login to start conflict-resolution agent %s: %w", label, err)
	}
	launchedAt := supervise.ClockOf(d)
	l, err := startConflictResolver(d, p, label, "", prompt)
	if launchFail := (*startprompt.LaunchFailure)(nil); errors.As(err, &launchFail) {
		return fmt.Errorf("starting conflict-resolution agent %s: %w", label, err)
	}
	defer stopConflictResolver(d, &l.Session, &resultErr)

	lp := p.launchAndPromptParams(label, l.ID, prompt, p.FeatureWorktree)
	lp.Session = l.Session
	lp.FinishTimeoutMs = conflictResolutionTimeoutMs
	lp.Resume = resumeConflictResolver(d, p, &l.Session)
	if err != nil {
		return fmt.Errorf("sending initial prompt: %w", err)
	}
	lp.LaunchedAt = launchedAt
	if _, err := startprompt.PromptedLaunch(d, lp, l.Baseline); err != nil {
		return fmt.Errorf("conflict-resolution agent %s did not finish (possibly stuck): %w", label, err)
	}
	return nil
}
