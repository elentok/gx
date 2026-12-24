package mockreviewrun

import (
	"path/filepath"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Reopen gives back every claimed mock review at the server's start whose agent
// is not running: its check died with the previous server, so the next claim
// pass runs it again. It reads the tickets and not the saved runs, which may be
// lost. owe records a ticket whose epic has no queue entry.
func (r *Runner) Reopen(owe func(address string) error, registry *runs.Registry) {
	reopened := false
	for projectDir, epics := range r.Index.Loaded() {
		for _, e := range epics {
			for _, t := range e.Tickets {
				if !t.IsMockReview() || t.Status != string(schema.StatusClaimed) {
					continue
				}
				address := tickets.Address{Project: filepath.Base(projectDir), Epic: filepath.Base(e.Path), ID: t.Identifier}
				// The reclaimer took over its agent.
				if _, running := registry.Tracked(address.String()); running {
					continue
				}
				if err := r.reopen(address, t, owe); err != nil {
					r.Log.Warn("reopen mock review", "ticket", address.String(), "err", err)
					continue
				}
				reopened = true
			}
		}
	}
	if !reopened {
		return
	}
	if err := r.Index.Refresh(); err != nil {
		r.Log.Warn("refresh after mock review reopen", "err", err)
	}
}

func (r *Runner) reopen(address tickets.Address, t tickets.Ticket, owe func(string) error) error {
	dir, repo, err := r.Projects.Of(address.Project)
	if err != nil {
		return err
	}
	// Written before the reopen, so a second restart still finds the debt.
	if err := owe(address.String()); err != nil {
		return err
	}
	// The leftover worktree would make the next check's one fail. A failed
	// removal still reopens: the next check then pauses with the cause.
	one := ralphloop.OneIteration{RepoDir: repo, Epic: address.Epic, ScratchDir: dir, Ticket: t}
	mode := r.Landing.IterationModeFor(address, t)
	deps := r.Projects.DepsWith(nil, address)
	wt, err := mode.Resume(deps, one, "")
	if err == nil {
		err = mode.Discard(deps, one, wt)
	}
	if err != nil {
		r.Log.Warn("discard mock review worktree", "ticket", address.String(), "err", err)
	}
	const reason = "server restarted during the mock check"
	if err := ticketlog.StartOver(t.Path, time.Now(), reason, ""); err != nil {
		return err
	}
	if err := runlog.AppendEvent(dir, address.Epic, runlog.Event{
		Type: string(events.ClaimReopened), Ticket: address.ID, Address: address.String(), Reason: reason,
	}); err != nil {
		r.Log.Warn("log claim-reopened", "ticket", address.String(), "err", err)
	}
	r.Events.Publish(wire.EventTicketChanged, address.String())
	return nil
}
