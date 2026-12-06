package promoter

import (
	"fmt"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/promotecopy"
)

// GuardRelaunch is the sessions.RelaunchGuard of the Resumer: no design session
// of a map starts a new agent while a promote of that map is unfinished.
func (p *Promoter) GuardRelaunch(meta sessions.Meta) (wire.SessionResult, func()) {
	noop := func() {}
	if !meta.IsDesign() {
		return wire.SessionResult{}, noop
	}
	addr, copied := p.unfinishedOf(oneoff.EpicAddress(meta.Ticket))
	if addr == "" {
		return wire.SessionResult{}, noop
	}
	if copied() {
		return refusedUnfinished(addr), noop
	}
	// Held over the relaunch: a promote lists the sessions under this lock, so it
	// stops the one started here.
	unlock := p.host.LockOpen(addr)
	if copied() {
		unlock()
		return refusedUnfinished(addr), noop
	}
	return wire.SessionResult{}, unlock
}

func refusedUnfinished(addr string) wire.SessionResult {
	return sessions.Refusal(ops.ReasonPromoteUnfinished, fmt.Sprintf("a promote of %s is unfinished", addr))
}

// unfinishedOf gives addr back, and a check for a saved copy of that map. addr is
// "" when it names no map. The check needs no map folder, as the copy can outlive
// it.
func (p *Promoter) unfinishedOf(addr string) (string, func() bool) {
	project, epic, refused := SplitEpicAddr(addr)
	if refused != nil {
		return "", nil
	}
	dir, err := p.projects.Dir(project)
	if err != nil {
		return "", nil
	}
	return addr, func() bool {
		exists, err := promotecopy.Exists(dir, epic)
		if err != nil {
			p.log.Warn("check for an unfinished promote", "design", addr, "err", err)
		}
		return exists || err != nil
	}
}
