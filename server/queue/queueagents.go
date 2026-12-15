package queue

import (
	"path/filepath"

	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/tickets"
)

// AgentIDPrefix keeps a Queue agent row's id apart from sessions-dir ids.
const AgentIDPrefix = "queue-"

// AgentID is the session id of the Queue agent that runs the ticket at address.
// Unlike the agent label it names the project, because every project numbers
// its own tickets.
func AgentID(address string) string {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return AgentIDPrefix + address
	}
	return AgentIDPrefix + addr.Project + "~" + addr.Epic + "~" + addr.ID
}

// listSessionsWithQueue is listSessions plus a row per PTY Queue agent. Only
// the snapshot and the sessions route show Queue rows; every other caller
// (worktree removal, design lookup, resume) reads sessions-dir sessions only.
func (q *Queue) ListSessionsWithQueue() ([]wire.SessionInfo, error) {
	list, err := q.host.ListSessions()
	return append(list, q.AgentRows()...), err
}

// AgentRows lists the tracked runs hosted on the PTY runner. A row lives
// as long as its run's registry entry, which a finish or a stop drops with the
// session; a paused ticket's live agent keeps its run.
func (q *Queue) AgentRows() []wire.SessionInfo {
	var rows []wire.SessionInfo
	for _, t := range q.registry.List() {
		if t.Runner != string(agentrunner.ChoicePTY) || t.Watched {
			continue
		}
		if row, ok := q.queueAgentRow(t); ok {
			rows = append(rows, row)
		}
	}
	return rows
}

// AgentPrompter finds the live PTY Queue agent id and returns its row and a
// send that types text into it through its own runner, as ralph-loop does. It
// reports false for an id no live agent has. The send leaves the run's state
// to ralph-loop: the caller only checks the row's status first.
func (q *Queue) AgentPrompter(id string) (wire.SessionInfo, func(text string) error, bool) {
	for _, t := range q.registry.List() {
		if t.Runner != string(agentrunner.ChoicePTY) || t.Watched || AgentID(t.Address) != id {
			continue
		}
		row, ok := q.queueAgentRow(t)
		if !ok {
			continue
		}
		runner := q.host.RunnerForRun(t.Run)
		return row, func(text string) error { return runner.Prompt(t.Session, text) }, true
	}
	return wire.SessionInfo{}, nil, false
}

func (q *Queue) queueAgentRow(t runs.TrackedRun) (wire.SessionInfo, bool) {
	addr, err := tickets.ParseAddress(t.Address, tickets.AddressContext{})
	if err != nil {
		return wire.SessionInfo{}, false
	}
	runner := q.host.RunnerForRun(t.Run)
	if runner == nil {
		return wire.SessionInfo{}, false
	}
	st, err := runner.Status(t.Session)
	if err != nil {
		return wire.SessionInfo{}, false
	}
	label := runs.IterationLabel(t.Address)
	held := t.RateLimited
	// The block report can run before the loop marks its hold, so ask the
	// runner too. An error means not limited.
	if !held && st.State == agentrunner.StateBlocked {
		_, limited, err := runner.RateLimit(t.Session)
		held = err == nil && limited
	}
	info := wire.SessionInfo{
		ID:              AgentID(t.Address),
		Name:            label,
		Project:         addr.Project,
		Dir:             t.Cwd,
		Harness:         t.Agent,
		Ticket:          t.Address,
		Queue:           true,
		Holder:          filepath.Join(nativerunner.AgentsRoot(q.stateDir, addr.Project), label),
		WaitingLabel:    q.host.CheckWaitingLabel(t.Address),
		Status:          wire.SessionStatus{State: queueAgentState(st.State, held)},
		StatusChangedAt: t.StartedAt,
		RunStartedAt:    t.StartedAt,
		Model:           t.Model,
		Effort:          t.Effort,
	}
	// A rate limit wins, as in the ticket's verdict.
	if !t.RateLimited {
		info.LoginHold = q.host.LoginHold(t.Address)
	}
	if q.diffDirs != nil {
		info.ShowDiffDir = q.diffDirs.Qualifies(addr.Project, t.Cwd)
	}
	// A rate limit wins over the block: no message, kind or failure.
	if info.Status.State == wire.SessionBlocked {
		info.Status.Message = st.BlockedReason
		info.Status.Kind = st.BlockedKind
		info.Failure = BlockedFailure(info.Status)
	}
	if tokens := q.host.ContextTokens(t.Agent, t.Cwd, t.Session.SessionID, info.Status.State); tokens > 0 {
		info.ContextTokens, info.ContextLevel = &tokens, agent.LevelForTokens(tokens)
		info.ContextCeiling = agent.SmartZoneCeiling
	}
	return info, true
}

// BlockedFailure is the failure of a session in the Blocked state.
func BlockedFailure(status wire.SessionStatus) *wire.SessionFailure {
	f := &wire.SessionFailure{Kind: wire.FailureKindBlocked, Why: status.Kind, Label: "Waiting at a prompt in the terminal"}
	if status.Kind == string(harness.BlockedError) {
		f.Label, f.Text = "Agent hit an error", status.Message
	}
	return f
}

// queueAgentState maps a run's live state to a session state. The hold lives
// in the run, so it wins over whatever the session shows.
func queueAgentState(state agentrunner.State, held bool) string {
	switch {
	case held:
		return wire.SessionRateLimited
	case state == agentrunner.StateWorking:
		return wire.SessionWorking
	case state == agentrunner.StateIdle:
		return wire.SessionIdle
	case state == agentrunner.StateBlocked:
		return wire.SessionBlocked
	default:
		return wire.SessionExited
	}
}
