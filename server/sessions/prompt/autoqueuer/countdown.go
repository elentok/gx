package autoqueuer

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/sound"
	"github.com/elentok/gx/tickets"
)

// AutoQueueDeadline is when the session's auto-queue countdown ends; zero with
// none running. The countdowns are separate state from auto-advance's.
func (q *AutoQueuer) AutoQueueDeadline(id string) time.Time { return q.countdowns.Deadline(id) }

// ReleaseAutoQueue ends the session's running auto-queue countdown early, as
// if its timer fired, and reports whether one was running. For tests.
func (q *AutoQueuer) ReleaseAutoQueue(id string) bool { return q.countdowns.Release(id) }

// mapOf splits a Design session's ticket into its project and map name.
func mapOf(ticket string) (project, mapName string) {
	epic, _, _ := strings.Cut(ticket, "/")
	project, mapName, _ = strings.Cut(epic, ":")
	return project, mapName
}

// DesignReachedBranch starts the countdown on the map's newest Design session
// when that session's switch is on. A readiness failure starts nothing.
func (q *AutoQueuer) DesignReachedBranch(project, mapName string) {
	info, found, err := q.NewestDesignSession(project, mapName)
	if err != nil || !found || !info.AutoQueue {
		return
	}
	if q.startAutoQueue(info.ID, info.Ticket) {
		q.events.Publish(wire.EventSessionChanged, info.ID)
	}
}

// startAutoQueue starts the session's countdown when its map is ready now. It
// starts nothing, and says nothing, when the delay is off, one already runs or
// the readiness check fails.
func (q *AutoQueuer) startAutoQueue(id, ticket string) bool {
	if q.delay < 0 || !q.countdowns.Deadline(id).IsZero() {
		return false
	}
	project, mapName := mapOf(ticket)
	if reason, err := q.AutoQueueNotReady(project, mapName); err != nil || reason != "" {
		return false
	}
	c := q.countdowns.Begin(id, time.Now().Add(q.delay))
	q.sessions.Watches.Start(func() {
		timer := time.NewTimer(q.delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-c.Fire:
		case <-c.Cancel:
			return
		case <-q.sessions.Watches.Stop:
			return
		}
		if !q.countdowns.Finish(id, c) {
			return
		}
		q.events.Publish(wire.EventSessionChanged, id)
		q.queueAtCountdownEnd(id, project, mapName)
	})
	return true
}

// queueAtCountdownEnd re-runs the readiness check, then queues the map's Slices
// in order. Any failure names itself in a banner; a refusal of one Slice stops
// there, so no later Slice queues.
func (q *AutoQueuer) queueAtCountdownEnd(id, project, mapName string) {
	design := tickets.Epic{Name: mapName}
	if dir, err := q.projects.Dir(project); err == nil {
		design.Path = filepath.Join(dir, mapName)
	}
	if epics, err := q.projects.Epics(project); err == nil {
		if i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == mapName }); i >= 0 {
			design = epics[i]
		}
	}
	subject := strings.Join(slicesOf(design), ", ")
	fail := func(why string) {
		q.log.Info("auto-queue did not queue", "session", id, "epic", subject, "why", why)
		q.sessions.Banners.Trigger(id, sound.Attention, "Auto-queue did not queue "+subject+": "+why)
	}
	reason, order, err := q.autoQueuePlan(project, mapName)
	switch {
	case err != nil:
		fail(err.Error())
		return
	case reason != "":
		fail(reason)
		return
	}
	subject = strings.Join(order, ", ")
	for _, slice := range order {
		res, err := q.QueueEpic(project, slice)
		switch {
		case err != nil:
			subject = slice
			fail(err.Error())
			return
		case res.Refused:
			subject = slice
			fail(cmp.Or(res.Message, res.Reason))
			return
		}
	}
}

// CancelAutoQueue stops the session's countdown and tells the person why. It
// reports whether one was running.
func (q *AutoQueuer) CancelAutoQueue(id, why string) bool {
	if !q.countdowns.Stop(id) {
		return false
	}
	q.events.Publish(wire.EventSessionChanged, id)
	q.sessions.Banners.Trigger(id, sound.Attention, why)
	return true
}
