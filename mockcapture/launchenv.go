package mockcapture

import (
	"slices"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/agentenv"
	"github.com/elentok/gx/tickets"
)

// LaunchEnv is the env the Agents of dir's project get: base plus the global
// and project agents.env rows. Outside a project only the global rows apply.
func LaunchEnv(base []string, cfg config.Config, dir string) []string {
	if projectDir, err := tickets.RootIn(cfg.TicketStore.Path, dir); err == nil {
		if pf, err := config.ReadProjectFile(projectDir); err == nil {
			cfg = cfg.WithProject(pf)
		}
	}
	vars, _ := agentenv.Build(base, cfg.Agents.Env, cfg.Agents.ProjectEnv)
	return slices.Concat(base, vars)
}
