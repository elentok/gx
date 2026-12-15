package agent

import (
	"context"
	"fmt"
	"io"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agenttier"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/tickets"
	"github.com/spf13/cobra"
)

func newAgentModelCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "model <light|worker|strongest>",
		Short: "print the model (and Codex effort) configured for the current agent's tier",
		Long: "Print the model configured for a tier (light, worker or strongest) of the current agent.\n" +
			"Claude prints the model alone, and a full id (claude-<family>-...) as its family\n" +
			"alias: opus, sonnet, haiku or fable. Codex prints \"model effort\" on one line, or the\n" +
			"model alone when its effort is empty.\n\n" +
			"The agent is found in this order:\n" +
			"  1. " + holder.AgentSessionEnv + ": the harness of that gx server session\n" +
			"  2. " + projects.AgentEnv + ": set by ralph-loop to the run's agent\n" +
			"  3. claude\n\n" +
			"The value comes from the config agents.* section with the current directory's project\n" +
			"overrides on top, and falls back to the built-in default. Any other value is printed\n" +
			"as written, without validation. An empty model prints nothing, even when an effort is\n" +
			"set.",
		Args:      cobra.ExactArgs(1),
		ValidArgs: tierNames(),
		RunE: func(c *cobra.Command, args []string) error {
			return runAgentModel(d, c.OutOrStdout(), args[0])
		},
	}
}

func tierNames() []string {
	names := make([]string, len(agent.AllTiers))
	for i, t := range agent.AllTiers {
		names[i] = string(t)
	}
	return names
}

func runAgentModel(d Deps, out io.Writer, tierName string) error {
	tier := agent.Tier(tierName)
	if !tier.Valid() {
		return fmt.Errorf("unknown tier %q (want light, worker or strongest)", tierName)
	}
	cfg, err := d.LoadConfig()
	if err != nil {
		return err
	}
	if cwd, err := d.Getwd(); err == nil {
		if projectDir, err := tickets.RootIn(cfg.TicketStore.Path, cwd); err == nil {
			if pf, err := config.ReadProjectFile(projectDir); err == nil {
				cfg = cfg.WithProject(pf)
			}
		}
	}
	agentKind := currentAgent(d)
	model, effort := agenttier.ResolveTier(cfg.Agents, agentKind, tier)
	if agentKind == agent.AgentClaude {
		model = agent.ClaudeAlias(model)
	}
	switch {
	case model == "":
	case effort == "" || agentKind != agent.AgentCodex:
		fmt.Fprintln(out, model)
	default:
		fmt.Fprintln(out, model, effort)
	}
	return nil
}

// currentAgent is the agent the caller runs under: its gx server session's
// harness, else GX_AGENT, else Claude. A session the server cannot tell us
// about falls through to the next source.
func currentAgent(d Deps) agent.AgentKind {
	if id := d.Getenv(holder.AgentSessionEnv); id != "" {
		if h, ok := sessionHarness(d, id); ok {
			return agent.AgentFor(h)
		}
	}
	return agent.AgentFor(d.Getenv(projects.AgentEnv))
}

func sessionHarness(d Deps, id string) (string, bool) {
	cl, err := d.Dial()()
	if err != nil {
		return "", false
	}
	sessions, err := cl.Sessions.List(context.Background())
	if err != nil {
		return "", false
	}
	for _, s := range sessions {
		if s.ID == id {
			return s.Harness, true
		}
	}
	return "", false
}
