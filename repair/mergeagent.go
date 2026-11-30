package repair

import (
	"fmt"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets/ticketlog"
)

// checkMergeSession accepts an agent a merge may close: one start-over may
// close that is not waiting for an answer to an open question.
func checkMergeSession(r agentrunner.Runner, s agentrunner.Session, id string, asked bool) error {
	dead, err := checkIdleSession(r, s, id)
	if err != nil {
		return err
	}
	if asked && !dead {
		return &RefusalError{Reason: ReasonLiveAgentOnTab, Message: fmt.Sprintf("the agent of ticket %s is waiting for an answer; answer its question first", id)}
	}
	return nil
}

func hasOpenQuestion(ticketPath string) (bool, error) {
	events, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		return false, fmt.Errorf("reading the log of %s: %w", ticketPath, err)
	}
	return ticketlog.OpenQuestion(events) != nil, nil
}

// closeLandedAgent closes the leftover agent of a ticket that just landed,
// reading its state again. The landing stands whatever happens here, so it
// returns why the agent is still there instead of an error. asked is from
// before the landing, which ends the open question.
func closeLandedAgent(in MergeInput, d deps.Deps, epic, identifier string, asked bool) string {
	if in.IgnoreLiveTab {
		return ""
	}
	sess, live := worktree.FindIterationSession(d, epic, identifier)
	if !live {
		return ""
	}
	err := checkMergeSession(d.Runner, sess, in.ID, asked)
	if err == nil {
		err = closeSession(d.Runner, sess, in.ID)
	}
	if err != nil {
		return fmt.Sprintf("merged, but the agent was left running: %v", err)
	}
	return ""
}

// landedResult is a landing's result and summary line, with the warning in both.
func landedResult(out MergeResult, summary, warning string) (MergeResult, string, error) {
	if warning != "" {
		out.Warning = warning
		summary += "; " + warning
	}
	return out, summary, nil
}
