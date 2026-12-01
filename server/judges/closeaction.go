package judges

import (
	"errors"
	"slices"
	"strings"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/followupclose"
	"github.com/elentok/gx/tickets/schema"
)

// personCloseReasons are the reasons the person closes a follow-up with.
var personCloseReasons = []string{"not-worth-it", "fixed", "obsolete", "duplicate"}

// keptSet lists the tickets a Duplicate close of followUp can keep: every open
// follow-up, unbuilt ticket made from follow-ups and open Backlog ticket of its
// project, but not followUp itself or a ticket made from it.
func keptSet(j *Judges, followUp tickets.Address) ([]candidates.Candidate, error) {
	rows, err := rowsOf(j, followUp.Project)
	if err != nil {
		return nil, err
	}
	seen := map[tickets.Address]bool{}
	return slices.DeleteFunc(slices.Clone(rows.all), func(c candidates.Candidate) bool {
		// Each batch that holds a follow-up adds a row for it: one address, one row.
		if c.Address == followUp || seen[c.Address] {
			return true
		}
		// A follow-up of the same batch has its own row, which stays.
		if c.Address.Epic != tickets.FollowUpsEpic && tickets.IsOriginal(c.Ticket, followUp) {
			return true
		}
		seen[c.Address] = true
		return false
	}), nil
}

// keptTickets is the read behind the Close dialogs' kept-ticket choice.
func keptTickets(j *Judges, address string) (wire.KeptTickets, error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return wire.KeptTickets{}, err
	}
	rows, err := keptSet(j, addr)
	if err != nil {
		return wire.KeptTickets{}, err
	}
	out := wire.KeptTickets{Tickets: []wire.KeptTicket{}}
	for _, c := range rows {
		out.Tickets = append(out.Tickets, wire.KeptTicket{Address: c.Address.String(), Title: c.Ticket.Title})
	}
	return out, nil
}

// closeFollowUp closes the open follow-up at req.Address with the person's
// reason. A duplicate saves the kept ticket's address, then the typed note. The
// take-over cancels the follow-up's judge, whatever its state.
func closeFollowUp(j *Judges, req wire.QueueRequest) (wire.QueueResult, error) {
	res, err := closeLocked(j, req)
	if err == nil && res.Closed != "" {
		takeOver(j)
	}
	return res, err
}

func closeLocked(j *Judges, req wire.QueueRequest) (wire.QueueResult, error) {
	j.scanMu.Lock()
	defer j.scanMu.Unlock()
	address, bad := queue.Canonical(req.Address)
	if bad != nil {
		return *bad, nil
	}
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return wire.QueueResult{}, err
	}
	loc, err := j.locate(addr)
	if _, unresolved := errors.AsType[*tickets.AddressError](err); unresolved {
		return queue.Refusal(wire.ReasonUnknownTicket, "no ticket "+address), nil
	}
	if err != nil {
		return wire.QueueResult{}, err
	}
	tk, err := schema.ParseTicket(loc.Ticket.FilePath())
	if err != nil {
		return wire.QueueResult{}, err
	}
	if loc.Epic.Name != tickets.FollowUpsEpic || (tk.Status != schema.StatusDraft && tk.Status != schema.StatusOpen) {
		return retryRefusal(address + " is not an open follow-up"), nil
	}
	if !slices.Contains(personCloseReasons, req.CloseReason) {
		return retryRefusal("close reason " + req.CloseReason + "; want one of " + strings.Join(personCloseReasons, ", ")), nil
	}
	note := strings.TrimSpace(req.Note)
	if req.CloseReason == "duplicate" {
		kept := strings.TrimSpace(req.Kept)
		set, err := keptSet(j, loc.Addr)
		if err != nil {
			return wire.QueueResult{}, err
		}
		if !slices.ContainsFunc(set, func(c candidates.Candidate) bool { return c.Address.String() == kept }) {
			return retryRefusal("a duplicate needs the address of a ticket it can keep; " + kept + " is not one"), nil
		}
		note = strings.TrimSpace(kept + " " + note)
	}
	plan, err := followupclose.Close(followupclose.Request{
		Dirs: j.d.Dirs, Address: loc.Addr, Ticket: loc.Ticket, Refuse: j.d.RefuseActive,
		Reason: req.CloseReason, Note: note,
	})
	if refused, ok := errors.AsType[*tickets.AddressError](err); ok {
		return retryRefusal(refused.Msg), nil
	}
	if err != nil {
		return wire.QueueResult{}, err
	}
	return wire.QueueResult{Closed: plan.To.String()}, nil
}
