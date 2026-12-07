package prompt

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
func (p *autoQueuer) AutoQueueDeadline(id string) time.Time { return p.autoQueues.Deadline(id) }

// ReleaseAutoQueue ends the session's running auto-queue countdown early, as
// if its timer fired, and reports whether one was running. For tests.
func (p *autoQueuer) ReleaseAutoQueue(id string) bool { return p.autoQueues.Release(id) }

// mapOf splits a Design session's ticket into its project and map name.
func mapOf(ticket string) (project, mapName string) {
	epic, _, _ := strings.Cut(ticket, "/")
	project, mapName, _ = strings.Cut(epic, ":")
	return project, mapName
}

// DesignReachedBranch starts the countdown on the map's newest Design session
// when that session's switch is on. A readiness failure starts nothing.
func (p *autoQueuer) DesignReachedBranch(project, mapName string) {
	info, found, err := p.NewestDesignSession(project, mapName)
	if err != nil || !found || !info.AutoQueue {
		return
	}
	if p.startAutoQueue(info.ID, info.Ticket) {
		p.events.Publish(wire.EventSessionChanged, info.ID)
	}
}

// startAutoQueue starts the session's countdown when its map is ready now. It
// starts nothing, and says nothing, when the delay is off, one already runs or
// the readiness check fails.
func (p *autoQueuer) startAutoQueue(id, ticket string) bool {
	delay := cmp.Or(p.cfg.AutoAdvanceDelay, DefaultAutoAdvanceDelay)
	if delay < 0 || !p.autoQueues.Deadline(id).IsZero() {
		return false
	}
	project, mapName := mapOf(ticket)
	if reason, err := p.AutoQueueNotReady(project, mapName); err != nil || reason != "" {
		return false
	}
	c := p.autoQueues.Begin(id, time.Now().Add(delay))
	p.sessions.Watches.Start(func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-c.Fire:
		case <-c.Cancel:
			return
		case <-p.sessions.Watches.Stop:
			return
		}
		if !p.autoQueues.Finish(id, c) {
			return
		}
		p.events.Publish(wire.EventSessionChanged, id)
		p.queueAtCountdownEnd(id, project, mapName)
	})
	return true
}

// queueAtCountdownEnd re-runs the readiness check, then queues the map's Slices
// in order. Any failure names itself in a banner; a refusal of one Slice stops
// there, so no later Slice queues.
func (p *autoQueuer) queueAtCountdownEnd(id, project, mapName string) {
	design := tickets.Epic{Name: mapName}
	if dir, err := p.projects.Dir(project); err == nil {
		design.Path = filepath.Join(dir, mapName)
	}
	if epics, err := p.projects.Epics(project); err == nil {
		if i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == mapName }); i >= 0 {
			design = epics[i]
		}
	}
	subject := strings.Join(slicesOf(design), ", ")
	fail := func(why string) {
		p.log.Info("auto-queue did not queue", "session", id, "epic", subject, "why", why)
		p.sessions.Banners.Trigger(id, sound.Attention, "Auto-queue did not queue "+subject+": "+why)
	}
	reason, order, err := p.autoQueuePlan(project, mapName)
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
		res, err := p.QueueEpic(project, slice)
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
func (p *autoQueuer) CancelAutoQueue(id, why string) bool {
	if !p.autoQueues.Stop(id) {
		return false
	}
	p.events.Publish(wire.EventSessionChanged, id)
	p.sessions.Banners.Trigger(id, sound.Attention, why)
	return true
}

// cancelAutoQueueRoute is the cancel route: it stops a running countdown and is
// a no-op with none. It leaves the auto-advance countdown alone.
func (p *autoQueuer) cancelAutoQueueRoute(req wire.SessionRequest) (wire.SessionResult, error) {
	_, meta, res, err := p.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	p.CancelAutoQueue(req.ID, "Auto-queue cancelled")
	info := meta.Info()
	if at := p.AutoQueueDeadline(req.ID); !at.IsZero() {
		info.AutoQueueAt = &at
	}
	return wire.SessionResult{Session: &info}, nil
}
