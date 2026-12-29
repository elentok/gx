package modelrows

import (
	"github.com/elentok/gx/commandlist"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/modelrules"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agenttier"
	"github.com/elentok/gx/server/wire"
)

// SetLatest fills the latest-model fields of info from the cached model list.
// Tiers come from the project's agents config, so a project.json override
// applies, as it does for the hand-switch flag. agentsOf is nil without a
// project registry.
func SetLatest(info *wire.SessionInfo, harnessName string, models *commandlist.ModelCache, agentsOf func(project string) config.AgentsConfig) {
	list, ok := models.Entries(harnessName)
	if !ok {
		return
	}
	latest, ok := modelrules.Latest(info.Model, list)
	if !ok {
		return
	}
	info.LatestModel = latest
	info.LatestFamily = latestFamily(list, latest)
	info.LatestEffort = latestEffort(models, harnessName, latest, info.Effort)
	if agentsOf == nil {
		return
	}
	agents := agentsOf(info.Project)
	for _, tier := range agent.AllTiers {
		if configured, _ := agenttier.ResolveTier(agents, agent.AgentFor(harnessName), tier); SameModel(list, configured, info.Model) {
			info.LatestTiers = append(info.LatestTiers, string(tier))
		}
	}
}
