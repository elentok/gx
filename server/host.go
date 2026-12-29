package server

import (
	"time"

	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/merge/rebase"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/ticketops"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// mergeParts is Server's merge code, embedded to keep server.go within its
// size limit.
type mergeParts struct {
	// rec repairs merge state at startup and on each rescan.
	rec *merge.Reconciler
	// landing lands over a dirty trunk and handles trunk conflicts.
	landing *merge.Landing
	// merger merges epics and recovers merges a crash cut short.
	merger *merge.Merger
	// rebaser rebases epics onto main.
	rebaser *rebase.Rebaser
}

func buildMerge(s *Server) {
	d := s.mergeDeps()
	s.rec, s.landing, s.merger = merge.New(d)
	s.rebaser = rebase.New(d, s.merger)
}

// mergeDeps reads the fields the merge types copy; call it once they are set.
func (s *Server) mergeDeps() merge.Deps {
	return merge.Deps{
		Host: s, Log: s.log, Dirs: merge.Dirs{StateDir: s.cfg.StateDir, TicketStore: s.cfg.TicketStore},
		Idx: s.idx, Projects: s.projects, Queue: s.queue, OneOffs: s.oneOffs, Events: s.events,
		Writer: s.writer, Chat: s.chat, Registry: s.registry, Guards: s.guards, Settings: &s.settings,
		Harness: s.harness, Sessions: s.sessions, BetweenArchives: betweenArchives(s),
		SavedLoginHold: savedLoginHold(s),
		StopForRebase:  func(t runs.TrackedRun) error { return s.budget.Stopper().StopForRebase(t) },
		RecoverRebase:  func(projectDir, epicPath string) (bool, error) { return s.rebaser.Recover(projectDir, epicPath) },
		// s.prWatch is built after the merge types, so read it on each call.
		KickPRWatch: func() { s.prWatch.Kick() },
	}
}

// savedLoginHold reads s.reclaimer on each call: it is built after the merge
// types. A run that also waits for an answer is not held, as in the reclaim.
func savedLoginHold(s *Server) func(tickets.Address) bool {
	return func(addr tickets.Address) bool {
		saved, ok := s.reclaimer.SavedRun(addr.String())
		return ok && saved.LoginHold != nil && saved.WaitingSince.IsZero()
	}
}

// betweenArchives reads s.archive on each call: the types that take it are
// built before it is.
func betweenArchives(s *Server) func(func() error) error {
	return func(fn func() error) error { return s.archive.BetweenArchives(fn) }
}

// Merger and Reconciler give tests the merge seams (SetMergeInto,
// HoldTrunkLock, SetMergedProbe, ...).
func (s *Server) Merger() *merge.Merger { return s.merger }

func (s *Server) Reconciler() *merge.Reconciler { return s.rec }

// RebaserOf gives tests the rebase actions; a function, as Server is at its
// method limit.
func RebaserOf(s *Server) *rebase.Rebaser { return s.rebaser }

// TicketOps gives tests the ticket operations (ResumeAs, ResumeAsWeb, ...).
func (s *Server) TicketOps() *ticketops.Ops { return s.ops }

// Queue gives tests the execution queue.
func (s *Server) Queue() *queue.Queue { return s.queue }

// OneOffs gives tests the one-off submit seam (SubmitScheduled).
func (s *Server) OneOffs() *queue.OneOffs { return s.oneOffs }

// Schedules gives tests the per-machine Schedule state the scheduler uses.
func (s *Server) Schedules() *schedules.State { return s.schedState }

func (s *Server) RecoverAsync(f recovery.Failure) { s.recovery.RecoverAsync(f) }

func (s *Server) EpicState(root queue.RootRef, e tickets.Epic) wire.EpicState {
	return epics.EpicStateFor(root, e, s.merger.Delivery(root.Project), s.registry.StartedAtOf)
}

func (s *Server) EpicMergeBlocked(e tickets.Epic) bool { return epics.EpicMergeBlocked(e) }

// WaitSettled waits for every settle goroutine; see runs.Guards.WaitSettled.
func (s *Server) WaitSettled(timeout time.Duration) bool {
	return s.guards.WaitSettled(timeout)
}
