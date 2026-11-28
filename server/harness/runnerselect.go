package harness

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/tickets"
)

// RunnerFor is the configured runner for project: the one new launches use.
func (h *Harness) RunnerFor(project string) agentrunner.Runner {
	return h.RunnerNamed(h.cfg.Runner.Name(), project)
}

// LaunchRunner is the runner a new launch of agent in project uses. The
// headless runner hosts only Claude, so Codex always runs on pty.
func (h *Harness) LaunchRunner(project string, agentKind agent.AgentKind) agentrunner.Runner {
	if agentKind == agent.AgentCodex {
		return h.RunnerNamed(string(agentrunner.ChoicePTY), project)
	}
	return h.RunnerFor(project)
}

// RunnerForRun is the runner that started run, whatever the configured one is.
// It is nil when that runner cannot be built.
func (h *Harness) RunnerForRun(run runs.Run) agentrunner.Runner {
	project := ""
	if addr, err := tickets.ParseAddress(run.Address, tickets.AddressContext{}); err == nil {
		project = addr.Project
	}
	return h.RunnerNamed(run.Runner, project)
}

// RunnerOf is RunnerForRun, failing when the run's runner cannot be built. The
// error is a gone agent (agentrunner.ErrNotFound): nothing can host it.
func (h *Harness) RunnerOf(run runs.Run) (agentrunner.Runner, error) {
	if r := h.RunnerForRun(run); r != nil {
		return r, nil
	}
	return nil, fmt.Errorf("started by %s; that runner is unavailable: %w", runs.RunnerLabel(run.Runner), agentrunner.ErrNotFound)
}

// LiveSession is the session of address's live iteration and the runner
// hosting it: a tracked run's own runner, else the configured one (a paused
// ticket's agent can outlive its run). A run whose runner cannot be built has
// no live session.
func (h *Harness) LiveSession(addr tickets.Address) (agentrunner.Runner, agentrunner.Session, bool, error) {
	runner, err := h.IterationRunner(addr)
	if errors.Is(err, agentrunner.ErrNotFound) {
		return nil, agentrunner.Session{}, false, nil
	}
	if err != nil {
		return nil, agentrunner.Session{}, false, err
	}
	label, _, _ := worktree.IterationIdentity(addr.Epic, addr.ID, "")
	sess, ok, err := runner.Find(label)
	return runner, sess, ok, err
}

// IterationRunner is the runner hosting address's iteration: a tracked run's
// own runner, else the configured one.
func (h *Harness) IterationRunner(addr tickets.Address) (agentrunner.Runner, error) {
	if run, ok := h.registry.RunOf(addr.String()); ok {
		return h.RunnerOf(run)
	}
	return h.LaunchRunner(addr.Project, h.untrackedAgent(addr)), nil
}

// AgentOf is the harness of address's iteration: a tracked run's own, else the
// one the ticket resolves to, which keeps an earlier run's.
func (h *Harness) AgentOf(addr tickets.Address) agent.AgentKind {
	if run, ok := h.registry.RunOf(addr.String()); ok {
		return agent.AgentKind(run.Agent)
	}
	return h.untrackedAgent(addr)
}

func (h *Harness) untrackedAgent(addr tickets.Address) agent.AgentKind {
	if t, ok := h.host.OwnEpicTicket(addr); ok {
		return h.ResolveTicket(addr, t).Harness
	}
	return h.DefaultHarness(addr.Project)
}

// GiveLog hands the server logger to a runner that logs the vim probe's
// decisions. Runners are built before the logger exists, and a built runner is
// shared, so the first handover must finish before any caller uses it.
func (h *Harness) GiveLog(r agentrunner.Runner) {
	h.logGiven.Lock()
	defer h.logGiven.Unlock()
	if l, ok := r.(interface{ SetLog(*slog.Logger) }); ok {
		l.SetLog(h.log)
	}
}

// RunnerNamed is the runner called name for project, nil when it cannot be built.
func (h *Harness) RunnerNamed(name, project string) agentrunner.Runner {
	if h.cfg.RunnerFor != nil {
		if r := h.cfg.RunnerFor(name, project); r != nil {
			h.GiveLog(r)
			return r
		}
	}
	if name == h.cfg.Runner.Name() {
		return h.cfg.Runner
	}
	return nil
}
