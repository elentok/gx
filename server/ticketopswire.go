package server

import (
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/ticketops"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// newTicketOps needs s.writer, harness, registry, idx, events, detail, rec and
// judges set.
func newTicketOps(s *Server) *ticketops.Ops {
	return ticketops.New(ticketops.Deps{
		Writer: s.writer, Harness: s.harness, Registry: s.registry, Index: s.idx,
		Events: s.events, Detail: s.detail, Rec: s.rec, Landing: s.landing, Projects: s.projects,
		Log: s.log, TicketStore: s.cfg.TicketStore, Launch: ticketOpsLaunch{s},
		Queue: s.queue, BetweenArchives: betweenArchives(s), Judges: s.judges.FollowUps,
	})
}

// FreshTicket loads addr's ticket, and its epic, straight from disk.
func (s *Server) FreshTicket(addr tickets.Address) (tickets.Epic, tickets.Ticket, bool) {
	return s.writer.FreshTicket(addr)
}

// HostingDeps talks to the runner hosting addr's iteration, so start-over and
// merge see (and close) the agent where it actually runs.
func (s *Server) HostingDeps(addr tickets.Address) deps.Deps {
	if s.cfg.Runner == nil {
		return s.projects.DefaultDepsFor(addr)
	}
	// An unavailable runner is nil, which reports no session, as for an
	// unreachable host.
	runner, _ := s.harness.IterationRunner(addr)
	return s.projects.DepsWith(runner, addr)
}

// RecoveryDeps is HostingDeps for startup recovery, when the run registry is
// still empty and only the reclaimer knows which runner started addr. It is
// separate because the reclaim writes those runs while requests are served.
func (s *Server) RecoveryDeps(addr tickets.Address) deps.Deps {
	if saved, ok := s.reclaimer.SavedRun(addr.String()); ok && s.cfg.Runner != nil {
		return s.projects.DepsWith(s.harness.RunnerForRun(saved.Run), addr)
	}
	return s.HostingDeps(addr)
}

func (l ticketOpsLaunch) HostingDeps(addr tickets.Address) deps.Deps {
	return l.s.HostingDeps(addr)
}

// CompleteMergedRoot: a ticket of a queued root may be the one a merging
// paused, so once it merges the root completes as if its iteration had settled.
func (l ticketOpsLaunch) CompleteMergedRoot(addr tickets.Address) {
	s := l.s
	if !s.queue.RootQueued(queue.RootOf(addr)) {
		return
	}
	root := queue.RootOf(addr).String()
	if _, t, ok := s.FreshTicket(addr); ok && s.guards.Merges.Begin(root) {
		defer s.guards.Merges.End(root)
		s.merger.CompleteRootIfDone(queue.RootOf(addr), ralphloop.OneIteration{Epic: addr.Epic, Ticket: t})
	}
}

// ticketOpsLaunch is ticketops.Launch.
type ticketOpsLaunch struct{ s *Server }

func (l ticketOpsLaunch) BudgetRefusal() (wire.QueueResult, bool) { return budgetRefusal(l.s) }

func (l ticketOpsLaunch) ResettleWaiting(t runs.TrackedRun) error { return resettleWaiting(l.s, t) }

// resettleWaiting ends a run's wait for an answer and settles it as a normal
// run: the run context is rebuilt from the registry entry, as a restart does.
func resettleWaiting(s *Server, t runs.TrackedRun) error {
	runner, err := s.harness.RunnerOf(t.Run)
	if err != nil {
		return err
	}
	one, wt, mode, err := s.reclaimer.Resume(t)
	if err != nil {
		return err
	}
	root, err := queue.ParseRootRef(t.Root)
	if err != nil {
		return err
	}
	s.registry.ClearWaiting(t.Address)
	s.launcher.Continue(runner, t, root, mode, one, wt, false)
	return nil
}
