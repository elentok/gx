package schedules

import (
	"cmp"
	"slices"
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/schedules/dailyrun"
)

// slotWait is the time one Schedule's current set time spent waiting for the
// Daily full check slot. It is not counted against the Late limit.
type slotWait struct {
	due       time.Time
	waited    time.Duration
	busySince time.Time
}

func isDaily(s schedrec.Schedule) bool { return s.Action.IsDaily() }

// dailyBusy reports whether a Daily full check run holds the slot. Only
// running Daily runs count, so a Shell or Cleanup run never holds it, and a
// run on an unchanged trunk takes the slot for no time.
func (sc *Scheduler) dailyBusy() bool {
	sc.limitMu.Lock()
	defer sc.limitMu.Unlock()
	for _, l := range sc.limits {
		if l.daily && !l.noSlot {
			return true
		}
	}
	return false
}

// slotWaited returns how long the Schedule's set time has waited for the slot,
// including the wait that is still going on.
func (sc *Scheduler) slotWaited(k Key, due, now time.Time, busy bool) time.Duration {
	w := sc.slotWaits[k]
	if w == nil || !w.due.Equal(due) {
		w = &slotWait{due: due}
		if sc.slotWaits == nil {
			sc.slotWaits = map[Key]*slotWait{}
		}
		sc.slotWaits[k] = w
	}
	switch {
	case busy && w.busySince.IsZero():
		w.busySince = now
	case !busy && !w.busySince.IsZero():
		w.waited += now.Sub(w.busySince)
		w.busySince = time.Time{}
	}
	if busy {
		return w.waited + now.Sub(w.busySince)
	}
	return w.waited
}

// sortDaily puts the Daily full check Schedules after the others, longest
// without a green run of their own first (none at all goes first), then by slug.
func (sc *Scheduler) sortDaily(items []schedrec.Item) {
	green := map[Key]time.Time{}
	for _, it := range items {
		if !isDaily(it.Schedule) {
			continue
		}
		k := Key{Project: it.Schedule.Project, Slug: it.Schedule.Slug}
		if rec, err := dailyrun.ReadRecord(sc.State.Dir(), k.Project, k.Slug); err == nil {
			green[k] = rec.LastGreenAt
		}
	}
	key := func(it schedrec.Item) Key { return Key{Project: it.Schedule.Project, Slug: it.Schedule.Slug} }
	slices.SortStableFunc(items, func(a, b schedrec.Item) int {
		da, db := isDaily(a.Schedule), isDaily(b.Schedule)
		if da != db {
			if da {
				return 1
			}
			return -1
		}
		if !da {
			return 0
		}
		return cmp.Or(green[key(a)].Compare(green[key(b)]), cmp.Compare(a.Schedule.Slug, b.Schedule.Slug))
	})
}

// countDaily counts the Daily full check Schedules of each project, to word
// the waiting row.
func (sc *Scheduler) countDaily(items []schedrec.Item) {
	sc.dailyCount = map[string]int{}
	for _, it := range items {
		if isDaily(it.Schedule) {
			sc.dailyCount[it.Schedule.Project]++
		}
	}
}

// waitingForSlot is the row text of a Daily run that waits for the slot.
func (sc *Scheduler) waitingForSlot(s schedrec.Schedule) string {
	text := "waiting for " + s.Project + "'s daily run"
	if sc.dailyCount[s.Project] > 1 {
		text += " (" + s.Name + ")"
	}
	return text
}

// trunkUnchanged reports whether the trunk tip is the Schedule's last green commit.
func (sc *Scheduler) trunkUnchanged(dir string, k Key) bool {
	if sc.TrunkUnchanged != nil {
		return sc.TrunkUnchanged(dir, k)
	}
	_, same, err := dailyrun.TrunkUnchanged(dir, sc.State.Dir(), k.Project, k.Slug)
	if err != nil {
		sc.Log.Warn("reading the trunk tip failed", "schedule", k.String(), "err", err)
		return false
	}
	return same
}
