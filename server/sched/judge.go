package sched

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/judgeargs"
	"github.com/elentok/gx/ralphloop/supervise/startprompt"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// judgeMinClaudeVersion is the oldest claude release that blocks a prompt on a
// failed hook (onFailure); an older one would run a Judge without its tools.
const judgeMinClaudeVersion = "2.1.328"

// judgeTurnStartTimeout covers the time an agent may wait for the Judge's tools
// (for claude, see agent.JudgeEnv) before it starts the first turn. It must stay
// above the timeout of the hook that holds the prompt (see judgeargs.JudgeArgs).
const judgeTurnStartTimeout = 140 * time.Second

func isJudge(t tickets.Ticket) bool { return t.Type == string(schema.TypeJudge) }

// checkJudgeClaude refuses a claude under env that is too old for a Judge, or
// whose release cannot be read.
func (l *Launcher) checkJudgeClaude(env []string) error {
	read := l.ClaudeVersion
	if read == nil {
		read = harness.ClaudeVersion
	}
	// `claude --version` prints the number and then the product name.
	found, _, _ := strings.Cut(read(env), " ")
	if nativerunner.CompareVersions(found, judgeMinClaudeVersion) < 0 {
		return fmt.Errorf("a judge needs Claude Code %s or later, found %s", judgeMinClaudeVersion, found)
	}
	return nil
}

// judgeStartFailure turns the end of a wait into a failed launch when the run is
// a Judge that never started. A blocked prompt reads as a finished turn, so only
// the Judge's record (claude) or rollout (Codex) tells. Any other end keeps
// waitErr.
func (l *Launcher) judgeStartFailure(rc runContext, addr tickets.Address, waitErr error) error {
	// A session that is already gone when the wait looks for it reads as not found.
	died := errors.Is(waitErr, agentrunner.ErrSessionDied) || errors.Is(waitErr, agentrunner.ErrHolderDead) ||
		errors.Is(waitErr, agentrunner.ErrNotFound)
	if !isJudge(rc.one.Ticket) || (waitErr != nil && !died) {
		return waitErr
	}
	// Codex has no hook that calls gx_ready: its rollout tells instead.
	codex := rc.one.Agent == agent.AgentCodex
	var started bool
	var err error
	if codex {
		started, err = l.codexJudgeAnswered(rc, addr)
	} else {
		started, err = l.Judges.Records.IsReady(addr)
	}
	if err != nil {
		return errors.Join(waitErr, err)
	}
	if started {
		return waitErr
	}
	const exited = "the judge agent exited before its first model request"
	var why error
	if waitErr != nil {
		why = fmt.Errorf(exited+": %w", waitErr)
	} else if st, serr := rc.deps.Runner.Status(rc.run.Session); serr != nil {
		why = fmt.Errorf(exited+": %w", serr)
	} else if st.State == agentrunner.StateDone {
		why = errors.New(exited)
	} else if codex {
		why = errors.New("the judge's turn ended before the model answered: its prompt was blocked or never ran")
	} else {
		why = errors.New("the judge's turn ended before gx_ready succeeded: its prompt was blocked or never ran")
	}
	return &startprompt.LaunchFailure{Kind: events.IterationError, Err: fmt.Errorf("launch failed: %w", why)}
}

// codexJudgeAnswered reports whether the model answered this session of a Codex
// Judge. The Judge's home outlives a session, so an older rollout does not count.
func (l *Launcher) codexJudgeAnswered(rc runContext, addr tickets.Address) (bool, error) {
	path, ok, err := codexsession.LocateRollout(l.Judges.Records.CodexHome(addr), rc.wt.Path, rc.run.LaunchedAt)
	if err != nil || !ok {
		return false, err
	}
	usage, err := codexsession.ReadContextUsage(path)
	return usage.First > 0, err
}

// judgeSpec is a Judge's launch in cwd: locked-down arguments of its own and a
// fixed prompt. It takes no loop flags, extra dirs or launch note, and never resumes.
func (l *Launcher) judgeSpec(ticket tickets.Address, one ralphloop.OneIteration, cwd string, vars []string) (agentrunner.StartOptions, string, error) {
	var none agentrunner.StartOptions
	exe, err := os.Executable()
	if err != nil {
		return none, "", fmt.Errorf("judge tools: %w", err)
	}
	followUp, err := l.Judges.Records.FollowUp(ticket)
	if err != nil {
		return none, "", err
	}
	maxPart, err := l.Judges.Records.MaxPart(ticket)
	if err != nil {
		return none, "", err
	}
	prompt, err := skills.JudgePrompt(maxPart)
	if err != nil {
		return none, "", err
	}
	launch := agent.JudgeLaunch{
		Model: one.Model, Effort: one.Effort, Exe: exe,
		Judge: ticket.String(), FollowUp: followUp, Socket: l.Socket,
	}
	env := agentEnv(vars, one.Ticket, ticket, one.Agent)
	var spec agentrunner.StartOptions
	if one.Agent == agent.AgentCodex {
		spec, err = l.codexJudgeSpec(ticket, launch, cwd, env)
	} else {
		spec, err = l.claudeJudgeSpec(launch, env)
	}
	if err != nil {
		return none, "", err
	}
	spec.OwnArgs, spec.PromptInArgs = true, true
	spec.OpenRestricted = one.Agent == agent.AgentCodex
	spec.TurnStartTimeout = judgeTurnStartTimeout
	return spec, prompt, nil
}

// claudeJudgeSpec is the part of a Judge's launch that is claude's own.
func (l *Launcher) claudeJudgeSpec(launch agent.JudgeLaunch, env []string) (agentrunner.StartOptions, error) {
	env = append(env, agent.JudgeEnv()...)
	if err := l.checkJudgeClaude(harness.LaunchEnv(os.Environ(), env)); err != nil {
		return agentrunner.StartOptions{}, err
	}
	return agentrunner.StartOptions{
		Args: judgeargs.JudgeArgs(launch),
		Env:  env,
		// A plugin would add tools to the locked-down session.
		UnsetEnv: []string{"CLAUDE_CODE_PLUGIN_DIRS"},
	}, nil
}

// codexJudgeSpec is the part of a Judge's launch that is Codex's own. Its Codex
// home puts the person's hooks, MCP servers and threads out of reach.
func (l *Launcher) codexJudgeSpec(ticket tickets.Address, launch agent.JudgeLaunch, cwd string, env []string) (agentrunner.StartOptions, error) {
	var none agentrunner.StartOptions
	personHome, err := l.Projects.CodexHome()
	if err != nil {
		return none, err
	}
	home, err := l.Judges.Records.PrepareCodexHome(ticket, personHome)
	if err != nil {
		return none, err
	}
	env = append(env, "CODEX_HOME="+home)
	launch.Checkout, launch.Env = cwd, harness.LaunchEnv(os.Environ(), env)
	args, err := judgeargs.CodexJudgeArgs(launch)
	if err != nil {
		return none, err
	}
	// An inherited sqlite home would lead back to the person's threads.
	return agentrunner.StartOptions{Args: args, Env: env, UnsetEnv: []string{"CODEX_SQLITE_HOME"}}, nil
}
