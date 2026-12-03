package sessions

import (
	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/sessions/codexv1"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// codexV1Refusal is why meta's session must not run on its models. Only a Codex
// Design is checked, and a Codex home that cannot be found allows it.
func (l *Launcher) codexV1Refusal(meta Meta) wire.SessionResult {
	if agentrunner.Kind(meta.Harness) != harness.Codex || !meta.IsDesign() {
		return wire.SessionResult{}
	}
	mg := l.mg
	home, err := mg.projects.CodexHome()
	if err != nil {
		return wire.SessionResult{}
	}
	writer, _ := agent.ResolveTier(mg.projects.AgentsConfig(meta.Project), agent.AgentFor(meta.Harness), agent.TierWorker)
	return codexv1.Refusal(home, writer, meta.Model)
}

// DesignLaunchRefusal is codexV1Refusal for a design launch on ticket that has
// no session yet, so a caller can ask before it stops the live one. model is
// the person's pick, empty for the tier's.
func (l *Launcher) DesignLaunchRefusal(project, ticket, model string) wire.SessionResult {
	meta := Meta{Harness: l.mg.projects.LaunchHarness(project), Project: project, Flow: tickets.FlowDesign}
	l.applyTier(&meta, l.mg.Maps.DesignLaunchTier(ticket))
	applyChosenModel(&meta, model, "")
	return l.codexV1Refusal(meta)
}
