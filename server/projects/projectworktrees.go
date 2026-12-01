package projects

import (
	"path/filepath"
	"sort"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

// tierModels resolves each tier's model for the harness a web-created session
// launches.
func (p *Registry) TierModels(project string) map[string]string {
	return p.tierModelsFor(project, p.LaunchHarness(project))
}

func (p *Registry) tierModelsFor(project, harness string) map[string]string {
	agents := p.AgentsConfig(project)
	agentKind := agent.AgentFor(harness)
	out := map[string]string{}
	for _, t := range agent.AllTiers {
		out[string(t)], _ = agent.ResolveTier(agents, agentKind, t)
	}
	return out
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
		p := wire.ProjectWorktrees{Project: name, Root: root, Worktrees: []string{}, Tiers: p.TierModels(name),
			TierModels: map[string]map[string]string{
				"claude": p.tierModelsFor(name, "claude"),
				"codex":  p.tierModelsFor(name, "codex"),
			},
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
