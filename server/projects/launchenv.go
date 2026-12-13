package projects

import (
	"slices"

	"github.com/elentok/gx/config/agentenv"
)

// LaunchVariables is the agent environment variables for a launch in project:
// the global list and the project's list, built over the server env. The
// caller appends the result after the server env, so a variable wins over it.
// It logs nothing, so probes can call it freely; a skipped entry is skipped.
func (p *Registry) LaunchVariables(project string) []string {
	vars, _ := p.launchVariables(project)
	return vars
}

// LaunchVariablesLogged is LaunchVariables for a real launch: each skipped
// entry is logged once, and the launch goes on.
func (p *Registry) LaunchVariablesLogged(project string) []string {
	vars, skipped := p.launchVariables(project)
	if p.log != nil {
		for _, s := range skipped {
			p.log.Warn("agent env entry skipped", "project", project, "entry", s.Entry, "reason", s.Reason, "project-list", s.Project)
		}
	}
	return vars
}

func (p *Registry) launchVariables(project string) ([]string, []agentenv.Skipped) {
	cfg := p.AgentsConfig(project)
	return agentenv.Build(p.cfg().Env, cfg.Env, cfg.ProjectEnv)
}

// LaunchEnv is the whole env of a launch in project: the server env, then the
// agent variables. A nil registry gives no env.
func (p *Registry) LaunchEnv(project string) []string {
	if p == nil {
		return nil
	}
	return slices.Concat(p.cfg().Env, p.LaunchVariables(project))
}

// ServerEnv is the env the server runs with, before any launch adds to it.
func (p *Registry) ServerEnv() []string {
	return p.cfg().Env
}
