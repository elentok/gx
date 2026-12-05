package server

import (
	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/sched"
	"github.com/elentok/gx/server/wire/claudelogin"
)

func newExplainer(s *Server) *sched.Explainer {
	return sched.NewExplainer(sched.ExplainerDeps{
		Scheduler: s.scheduler, StateDir: s.cfg.StateDir, Settings: &s.settings,
		Registry: s.registry, Guards: s.guards, Projects: s.projects, Harness: s.harness,
		Limits: s.limits, Rec: s.rec, Disks: s.disks, Queue: s.queue, Events: s.events,
		ClaudeLogin: s.claudeLogin,
		Pace:        judgepace.Open(s.cfg.StateDir, &s.settings, s.limits.NewestUsage, s.cfg.JudgePaceNow),
	})
}

// CheckWaitingLabel is queue.Host's.
func (h queueHost) CheckWaitingLabel(address string) string {
	return h.explain.CheckWaitingLabel(address)
}

// LoginHold is queue.Host's.
func (h queueHost) LoginHold(address string) claudelogin.LoginHold {
	return h.explain.LoginHold(address)
}
