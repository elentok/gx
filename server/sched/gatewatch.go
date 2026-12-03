package sched

import (
	"context"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/tickets"
)

const (
	// gateWatchInterval is slow on purpose: each pass reads every live run's
	// log, and the server must stay cheap while idle.
	gateWatchInterval = time.Minute
	// gateHeldQuietPeriod is how long a hold stands before it counts as stuck.
	// Well under the loop's hold cap, so the raise comes first.
	gateHeldQuietPeriod = 15 * time.Minute
)

// gateHold is one held-gate event, raised at most once per server lifetime.
// The per-kind guard rail stops a restart from recovering it twice.
type gateHold struct {
	address string
	at      time.Time
}

// KeepGatesWatched raises held background-task gates and runs the other timed
// run checks until ctx ends. The loop only logs a hold and keeps polling;
// nothing else turns it into a failure.
func (s *Scheduler) KeepGatesWatched(ctx context.Context) {
	ticker := time.NewTicker(gateWatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now()
			s.WatchGates(now)
			s.PauseStuckFinishedClaims(now)
			s.StopOverdueJudges(now)
		}
	}
}

// WatchGates raises each live run whose latest iteration holds a background
// task gate past the quiet period while its agent is idle, for R10. It runs
// one pass as of now; tests call it directly.
func (s *Scheduler) WatchGates(now time.Time) {
	if s.gatesRaised == nil {
		s.gatesRaised = map[gateHold]bool{}
	}
	for _, run := range s.Registry.List() {
		addr, err := tickets.ParseAddress(run.Address, tickets.AddressContext{})
		if err != nil {
			continue
		}
		held, ok := s.heldGate(addr)
		if !ok || now.Sub(held.Time) < gateHeldQuietPeriod {
			continue
		}
		hold := gateHold{address: run.Address, at: held.Time}
		if s.gatesRaised[hold] {
			continue
		}
		if _, idle, err := s.Recovery.AgentState(addr); err != nil || !idle {
			continue
		}
		s.gatesRaised[hold] = true
		s.Recovery.RecoverAsync(recovery.Failure{Address: run.Address, Type: events.BackgroundTaskGateHeld, Kind: events.BackgroundTaskGate, Reason: held.Reason})
	}
}

// heldGate is the newest gate-held event of the ticket's latest iteration
// whose task is still held.
func (s *Scheduler) heldGate(addr tickets.Address) (runlog.Event, bool) {
	dir, _, err := s.Projects.Of(addr.Project)
	if err != nil {
		return runlog.Event{}, false
	}
	log, _, err := runlog.ReadEvents(dir, addr.Epic)
	if err != nil {
		s.Log.Warn("gate watch cannot read the run log", "ticket", addr, "err", err)
		return runlog.Event{}, false
	}
	held := map[string]runlog.Event{}
	for _, ev := range log {
		if ev.Ticket != addr.ID {
			continue
		}
		switch events.Type(ev.Type) {
		case events.IterationStarted:
			clear(held)
		case events.BackgroundTaskGateHeld:
			held[ev.TaskID] = ev
		case events.BackgroundTaskGateReleased, events.BackgroundTaskGateExpired:
			delete(held, ev.TaskID)
		}
	}
	var newest runlog.Event
	for _, ev := range held {
		if ev.Time.After(newest.Time) {
			newest = ev
		}
	}
	return newest, len(held) > 0
}
