package sched

import (
	"errors"
	"fmt"
	"os"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// judgeMaxPartTokens is the part limit the Judge's prompt names.
const judgeMaxPartTokens = 60000

func isJudge(t tickets.Ticket) bool { return t.Type == string(schema.TypeJudge) }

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
	return agentrunner.StartOptions{
		Args: agent.JudgeArgs(agent.JudgeLaunch{
			Model: one.Model, Effort: one.Effort, Exe: exe,
			Judge: ticket.String(), FollowUp: followUp, Socket: l.Socket,
		}),
		// A Judge is one short run, so the longer cache lifetime does not pay.
		Env: append(agentEnv(tabEnv, one.Ticket, ticket, one.Agent),
			"CLAUDE_CODE_PROMPT_CACHE_TTL=5m", "CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL=5m"),
		// A plugin would add tools to the locked-down session.
		UnsetEnv: []string{"CLAUDE_CODE_PLUGIN_DIRS"},
		OwnArgs:  true,
	}, prompt, nil
}
