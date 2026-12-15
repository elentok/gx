// Package agenttier turns an agent and a tier into the model and effort to
// pass. It is split from ralphloop/agent so that package stays free of config.
package agenttier

import (
	"cmp"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ralphloop/agent"
)

// ResolveTier is the one place that turns (agent, tier) into the model and
// effort to pass. An empty result means "pass no flag".
func ResolveTier(agents config.AgentsConfig, kind agent.AgentKind, tier agent.Tier) (model, effort string) {
	ac := agents.Claude
	if kind == agent.AgentCodex {
		ac = agents.Codex
	}
	switch tier {
	case agent.TierLight:
		return ac.Light.Model, ac.Light.Effort
	case agent.TierStrongest:
		return ac.Strongest.Model, ac.Strongest.Effort
	}
	return ac.Model, ac.Effort
}

// ResolveJudge is ResolveTier for the judge. An unset judge model follows the
// worker model, while the effort never follows the worker effort.
func ResolveJudge(agents config.AgentsConfig, kind agent.AgentKind) (model, effort string) {
	ac := agents.Claude
	if kind == agent.AgentCodex {
		ac = agents.Codex
	}
	return cmp.Or(ac.Judge.Model, ac.Model), ac.Judge.Effort
}
