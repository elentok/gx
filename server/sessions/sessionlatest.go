package sessions

import (
	"github.com/elentok/gx/modelrules"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agenttier"
	"github.com/elentok/gx/server/sessions/modelrows"
	"github.com/elentok/gx/server/wire"
)

// setLatestModel fills the latest-model fields of info from the cached model
// list. Tiers come from the project's agents config, so a project.json override
// applies, as it does for the hand-switch flag.
func (mg *Manager) setLatestModel(info *wire.SessionInfo, harnessName string) {
	list, ok := mg.Models.Entries(harnessName)
	if !ok {
		return
	}
	latest, ok := modelrules.Latest(info.Model, list)
	if !ok {
		return
	}
	info.LatestModel = latest
	info.LatestFamily = modelrows.LatestFamily(list, latest)
	info.LatestEffort = modelrows.LatestEffort(mg.Models, harnessName, latest, info.Effort)
	if mg.projects == nil {
		return
	}
	agents := mg.projects.AgentsConfig(info.Project)
	for _, tier := range agent.AllTiers {
		if configured, _ := agenttier.ResolveTier(agents, agent.AgentFor(harnessName), tier); modelrows.SameModel(list, configured, info.Model) {
			info.LatestTiers = append(info.LatestTiers, string(tier))
		}
	}
}
