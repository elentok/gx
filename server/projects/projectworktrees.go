package projects

import (
	"path/filepath"
	"sort"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agenttier"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

// tierModels resolves each tier's model for the harness a web-created session
// launches.
func (p *Registry) TierModels(project string) map[string]string {
	models, _ := p.tierLaunchSettings(project, p.LaunchHarness(project))
	return models
}

func (p *Registry) tierLaunchSettings(project, harness string) (models, efforts map[string]string) {
	agents := p.AgentsConfig(project)
	agentKind := agent.AgentFor(harness)
	models, efforts = map[string]string{}, map[string]string{}
	for _, t := range agent.AllTiers {
		models[string(t)], efforts[string(t)] = agenttier.ResolveTier(agents, agentKind, t)
	}
	return models, efforts
}

// listProjectWorktrees lists each project that has a repo in project.json.
func (p *Registry) ListWorktrees() ([]wire.ProjectWorktrees, error) {
	dirs, err := tickets.ProjectDirs(p.cfg().TicketStore)
	if err != nil {
		return nil, err
	}
	list := []wire.ProjectWorktrees{}
	for _, dir := range dirs {
		pf, err := config.ReadProjectFile(dir)
		if err != nil || pf.Repo == nil {
			continue
		}
		var repo *git.Repo
		root := ticketgit.PlainFolder(pf)
		if root == "" {
			if repo, err = git.FindRepo(*pf.Repo); err != nil {
				continue
			}
			root = repo.Root
		}
		name := tickets.ProjectName(dir)
		tierModels, tierEfforts := map[string]map[string]string{}, map[string]map[string]string{}
		for _, harness := range []string{"claude", "codex"} {
			tierModels[harness], tierEfforts[harness] = p.tierLaunchSettings(name, harness)
		}
		models := tierModels[p.LaunchHarness(name)]
		if models == nil {
			models = tierModels["claude"]
		}
		p := wire.ProjectWorktrees{
			Project: name, Root: root, Worktrees: []string{}, Tiers: models,
			TierModels: tierModels, TierEfforts: tierEfforts,
		}
		if repo != nil {
			wts, _ := git.ListWorktrees(*repo)
			for _, wt := range wts {
				if filepath.Clean(wt.Path) != filepath.Clean(root) {
					p.Worktrees = append(p.Worktrees, wt.Path)
				}
			}
		}
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Project < list[j].Project })
	return list, nil
}
