package sessions

import (
	"cmp"
	"strings"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/modelrows"
	"github.com/elentok/gx/server/wire"
)

// agentRows is the Queue's live agents, which the chat and screen reads show
// as sessions.
type agentRows interface {
	AgentRows() []wire.SessionInfo
	AgentPrompter(id string) (wire.SessionInfo, func(text string) error, bool)
}

// QueueAgentPrompter is the row of the live Queue agent id and a send into it;
// false when none is live. A person's prompt reaches a Queue agent through
// this, not through a sessions-dir session.
func (mg *Manager) QueueAgentPrompter(id string) (wire.SessionInfo, func(text string) error, bool) {
	return mg.queue.AgentPrompter(id)
}

// SessionInfo is m.Info() plus transcript failure, reported model, countdown, cost limits.
func (mg *Manager) SessionInfo(m Meta) wire.SessionInfo {
	cm := m.ChatMeta()
	info := m.Info()
	var tokens int
	var turn codexsession.TurnModel
	isCodex := m.Harness == string(harness.Codex)
	if isCodex {
		turn, tokens = mg.chat.ReportedCodex(cm)
		info.Model, info.Effort = turn.Model, turn.Effort
	} else {
		turn, tokens = mg.chat.ReportedClaudeTurn(cm)
		info.Model = turn.Model
	}
	if !m.SwitchedAt.IsZero() {
		shown := chat.ShownModel(cm.SavedTurn(), turn, m.SwitchedAt, isCodex)
		info.Model, info.Effort = shown.Model, shown.Effort
	}
	if tokens > 0 {
		info.ContextTokens, info.ContextLevel = &tokens, agent.LevelForTokens(tokens)
		info.ContextCeiling = agent.SmartZoneCeiling
		info.Usage = mg.reads.ConversationUsage(cm)
	}
	info.HasHistory = tokens > 0
	info.CostOrangeLimit, info.CostRedLimit = mg.settings.CostLimits()
	if sw, ok := mg.switches.Get(m.ID); ok {
		info.SwitchingModel, info.SwitchingEffort, info.SwitchingBack = sw.Model, sw.Effort, sw.Back
	}
	if f, ok := mg.switches.Failure(m.ID); ok {
		info.SwitchFailedModel, info.SwitchFailedOld = f.Attempted, f.Old
	}
	var agentsOf func(string) config.AgentsConfig
	if mg.projects != nil {
		agentsOf = mg.projects.AgentsConfig
	}
	modelrows.SetLatest(&info, m.Harness, mg.Models, agentsOf)
	info.ModelSwitched = m.SwitchedByHand || chat.ModelSwitched(m.Model, info.Model)
	if at := mg.prompter.AutoAdvanceDeadline(m.ID); !at.IsZero() {
		info.AutoAdvanceAt = &at
	}
	if at := mg.prompter.AutoQueueDeadline(m.ID); !at.IsZero() {
		info.AutoQueueAt = &at
	}
	info.Failure = mg.chat.Failure(cm)
	if !m.HasNoShowDiff() {
		info.ShowDiffDir = mg.diffDirs.Qualifies(m.Project, m.Dir)
	}
	return info
}

// ReadableSession resolves a session read's id: a sessions-dir session, else a
// live Queue agent. Only the chat and screen reads use it; the write routes
// call SessionDir and so refuse a Queue agent id as an unknown session.
func (mg *Manager) ReadableSession(id string) (string, Meta, wire.SessionResult, error) {
	dir, meta, res, err := mg.SessionDir(id)
	if !res.Refused || res.Reason != wire.ReasonSessionUnknown || !strings.HasPrefix(id, queue.AgentIDPrefix) {
		return dir, meta, res, err
	}
	for _, row := range mg.queue.AgentRows() {
		if row.ID != id {
			continue
		}
		d, err := nativerunner.OpenDir(row.Holder)
		if err != nil {
			break
		}
		// No Ticket: it would make the chat read the agent as a design step.
		return row.Holder, Meta{
			ID:      id,
			Harness: row.Harness,
			Project: row.Project,
			Dir:     cmp.Or(d.Meta.Cwd, row.Dir),
			// The meta holds gx's start id; Codex names its rollout by the id
			// its hook saved.
			ConversationID: cmp.Or(harness.ReadCodexSessionID(row.Holder), d.Meta.SessionID),
			Status:         row.Status,
			RunTicket:      row.Ticket,
		}, wire.SessionResult{}, nil
	}
	return dir, meta, res, nil
}
