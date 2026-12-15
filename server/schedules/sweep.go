package schedules

import (
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/server/wire"
)

// InterruptActive marks every shell run record left at waiting or running as
// interrupted. The server calls it once at start, before any run begins, so a
// crash never leaves a stale Waiting row or a taken daily run slot.
func (r *ShellRuns) InterruptActive(now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.commit(func(f *shellRunsFile) error {
		for name, sr := range f.Schedules {
			for i := range sr.Runs {
				if sr.Runs[i].Status.Active() {
					sr.Runs[i].Status, sr.Runs[i].Finished = RunInterrupted, now
				}
			}
			f.Schedules[name] = sr
		}
		return nil
	})
}

// sweepDeleted tidies this machine's side of every Schedule that has state but
// no file. items comes from a successful list, so a failed read never gets here.
func (sc *Scheduler) sweepDeleted(items []schedrec.Item) {
	present := make(map[Key]bool, len(items))
	for _, it := range items {
		present[Key{Project: it.Schedule.Project, Slug: it.Schedule.Slug}] = true
	}
	for _, k := range sc.State.Keys() {
		if present[k] {
			continue
		}
		if !sc.cancelQueued(k) {
			continue
		}
		sc.record(sc.State.Delete(k), k)
	}
}

// cancelQueued cancels this machine's queued never-started runs of the Schedule.
// false means a cancel failed and the state entries must stay for the next check.
func (sc *Scheduler) cancelQueued(k Key) bool {
	runs, err := sc.oneOffsOf(k)
	if err != nil {
		sc.Log.Warn("finding a deleted schedule's runs failed", "schedule", k.String(), "err", err)
		return false
	}
	ok := true
	for _, r := range runs {
		if r.Ticket.Status != "open" || !r.Ticket.ClaimedAt.IsZero() {
			continue
		}
		res, err := sc.Cancel(wire.QueueRequest{Address: r.Address, Stop: true})
		if err != nil || res.Refused {
			sc.Log.Warn("cancelling a deleted schedule's run failed", "schedule", k.String(), "address", r.Address, "err", err)
			ok = false
		}
	}
	return ok
}
