package sched

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/supervise/startprompt"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// judgeMaxPartTokens is the part limit the Judge's prompt names.
const judgeMaxPartTokens = 60000

// judgeMinClaudeVersion is the oldest claude release that blocks a prompt on a
// failed hook (onFailure); an older one would run a Judge without its tools.
const judgeMinClaudeVersion = "2.1.328"

// judgeTurnStartTimeout covers the time claude may wait for the Judge's tools
// (see agent.JudgeEnv) before it starts the first turn.
const judgeTurnStartTimeout = 120 * time.Second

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
// a Judge that never became ready. A blocked prompt reads as a finished turn, so
// only the record tells. Any other end keeps waitErr.
func (l *Launcher) judgeStartFailure(rc runContext, addr tickets.Address, waitErr error) error {
	died := errors.Is(waitErr, agentrunner.ErrSessionDied) || errors.Is(waitErr, agentrunner.ErrHolderDead)
	if !isJudge(rc.one.Ticket) || (waitErr != nil && !died) {
		return waitErr
	}
	ready, err := l.Judges.IsReady(addr)
	if err != nil {
		return errors.Join(waitErr, err)
	}
	if ready {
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
	} else {
		why = errors.New("the judge's turn ended before gx_ready succeeded: its prompt was blocked or never ran")
	}
	return &startprompt.LaunchFailure{Kind: events.IterationError, Err: fmt.Errorf("launch failed: %w", why)}
}

// judgeSpec is a Judge's launch: locked-down arguments of its own and a fixed
// prompt. It takes no loop flags, extra dirs or launch note, and never resumes.
func (l *Launcher) judgeSpec(ticket tickets.Address, one ralphloop.OneIteration, tabEnv []string) (agentrunner.StartOptions, string, error) {
	var none agentrunner.StartOptions
	if one.Agent == agent.AgentCodex {
		return none, "", errors.New("a Codex judge is not supported yet")
	}
	exe, err := os.Executable()
	if err != nil {
		return none, "", fmt.Errorf("judge tools: %w", err)
	}
	followUp, err := l.Judges.FollowUp(ticket)
	if err != nil {
		return none, "", err
	}
	prompt, err := skills.JudgePrompt(judgeMaxPartTokens)
	if err != nil {
		return none, "", err
	}
	env := append(agentEnv(tabEnv, one.Ticket, ticket, one.Agent), agent.JudgeEnv()...)
	if err := l.checkJudgeClaude(harness.LaunchEnv(os.Environ(), env)); err != nil {
		return none, "", err
	}
	return agentrunner.StartOptions{
		Args: agent.JudgeArgs(agent.JudgeLaunch{
			Model: one.Model, Effort: one.Effort, Exe: exe,
			Judge: ticket.String(), FollowUp: followUp, Socket: l.Socket,
		}),
		Env: env,
		// A plugin would add tools to the locked-down session.
		UnsetEnv:         []string{"CLAUDE_CODE_PLUGIN_DIRS"},
		OwnArgs:          true,
		TurnStartTimeout: judgeTurnStartTimeout,
		PromptInArgs:     true,
	}, prompt, nil
}
