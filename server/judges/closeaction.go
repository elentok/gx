package judges

import (
	"errors"
	"slices"
	"strings"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/followupclose"
	"github.com/elentok/gx/tickets/schema"
)

// personCloseReasons are the reasons the person closes a follow-up with.
var personCloseReasons = []string{"not-worth-it", "fixed", "obsolete", "duplicate"}

// checkPersonClose refuses a close reason the person cannot give, and a
// duplicate that names no ticket it can keep. skip drops candidates from the
// kept set. On success it returns the kept address, empty unless a duplicate.
func (f *FollowUps) checkPersonClose(loc tickets.Location, req wire.QueueRequest, skip func(candidates.Candidate) bool) (kept string, refusal *wire.QueueResult, err error) {
	if !slices.Contains(personCloseReasons, req.CloseReason) {
		r := retryRefusal("close reason " + req.CloseReason + "; want one of " + strings.Join(personCloseReasons, ", "))
		return "", &r, nil
	}
	if req.CloseReason != "duplicate" {
		return "", nil, nil
	}
	kept = strings.TrimSpace(req.Kept)
	set, err := f.keptSet(loc.Addr)
	if err != nil {
		return "", nil, err
	}
	if !slices.ContainsFunc(set, func(c candidates.Candidate) bool { return c.Address.String() == kept && (skip == nil || !skip(c)) }) {
		r := retryRefusal("a duplicate needs the address of a ticket it can keep; " + kept + " is not one")
		return "", &r, nil
	}
	return kept, nil, nil
}

// keptSet lists the tickets a Duplicate close of followUp can keep: every open
// follow-up, unbuilt ticket made from follow-ups and open Backlog ticket of its
// project, but not followUp itself or a ticket made from it.
func (f *FollowUps) keptSet(followUp tickets.Address) ([]candidates.Candidate, error) {
	rows, err := rowsOf(f.d.Projects, followUp.Project)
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
func (f *FollowUps) keptTickets(address string) (followuplist.KeptTickets, error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return followuplist.KeptTickets{}, err
	}
	rows, err := f.keptSet(addr)
	if err != nil {
		return followuplist.KeptTickets{}, err
	}
	out := followuplist.KeptTickets{Tickets: []followuplist.KeptTicket{}}
	for _, c := range rows {
		out.Tickets = append(out.Tickets, followuplist.KeptTicket{Address: c.Address.String(), Title: c.Ticket.Title})
	}
	return out, nil
}

// closeFollowUp closes the open follow-up at req.Address with the person's
// reason. A duplicate saves the kept ticket's address, then the typed note. The
// take-over cancels the follow-up's judge, whatever its state.
func (f *FollowUps) closeFollowUp(req wire.QueueRequest) (wire.QueueResult, error) {
	res, err := f.closeLocked(req)
	if err == nil && res.Closed != "" {
		f.takeOver()
	}
	return res, err
}

func (f *FollowUps) closeLocked(req wire.QueueRequest) (wire.QueueResult, error) {
	f.scanMu.Lock()
	defer f.scanMu.Unlock()
	address, bad := queue.Canonical(req.Address)
	if bad != nil {
		return *bad, nil
	}
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return wire.QueueResult{}, err
	}
	loc, err := locate(f.d.Projects, addr)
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
	kept, refusal, err := f.checkPersonClose(loc, req, nil)
	if err != nil || refusal != nil {
		if refusal != nil {
			return *refusal, nil
		}
		return wire.QueueResult{}, err
	}
	plan, err := followupclose.Close(followupclose.Request{
		Dirs: f.d.Dirs, Address: loc.Addr, Ticket: loc.Ticket, Refuse: f.d.RefuseActive,
		Reason: req.CloseReason, Note: strings.TrimSpace(req.Note), Kept: kept,
	})
	if refused, ok := errors.AsType[*tickets.AddressError](err); ok {
		return retryRefusal(refused.Msg), nil
	}
	if err != nil {
		return wire.QueueResult{}, err
	}
	return wire.QueueResult{Closed: plan.To.String()}, nil
}
