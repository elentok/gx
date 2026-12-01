package judges

import (
	"errors"
	"slices"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/followupclose"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

// takeOver cancels each live judge whose follow-up the person closed, moved or
// claimed, and drops what the judge left on it. The writes of the CLI go
// straight to the store, so this runs on every rescan. A judge's result that gx
// applied itself is not a take-over and stays.
func takeOver(j *Judges) {
	if j.d.Cancel == nil || !j.takeMu.TryLock() {
		return
	}
	defer j.takeMu.Unlock()
	for _, judge := range clearTakenOver(j) {
		// A done judge refuses: it needed only the cleared fields.
		if _, err := j.d.Cancel(wire.QueueRequest{Address: judge, Stop: true}); err != nil {
			j.d.Log.Warn("cancel judge of a taken over follow-up", "judge", judge, "err", err)
		}
	}
}

// clearTakenOver clears the judge fields of each taken over follow-up and lists
// the judges to cancel. Cancelling rescans, which takes scanMu, so the caller
// cancels after this returns.
func clearTakenOver(j *Judges) []string {
	j.scanMu.Lock()
	defer j.scanMu.Unlock()
	var cancel []string
	for dir, epics := range j.d.Loaded() {
		project := tickets.ProjectName(dir)
		held := followUpsOf(project, epics)
		for _, e := range epics {
			if e.Name != tickets.OneOffsEpic {
				continue
			}
			for _, t := range e.Tickets {
				if t.Type != string(schema.TypeJudge) {
					continue
				}
				judge := tickets.Address{Project: project, Epic: e.Name, ID: t.DisplayNumber()}.String()
				live := t.Status != string(schema.StatusCancelled) && t.Status != string(schema.StatusDone)
				if takenOverBy(j, judge, held, live) && live {
					cancel = append(cancel, judge)
				}
			}
		}
	}
	return cancel
}

// followUpsOf reads each follow-up of epics, by address.
func followUpsOf(project string, epics []tickets.Epic) map[string]heldFollowUp {
	out := map[string]heldFollowUp{}
	for _, e := range epics {
		if e.Name != tickets.FollowUpsEpic {
			continue
		}
		for _, t := range e.Tickets {
			if tk, err := schema.ParseTicket(t.FilePath()); err == nil {
				out[tickets.Address{Project: project, Epic: e.Name, ID: t.DisplayNumber()}.String()] = heldFollowUp{tk, t.FilePath()}
			}
		}
	}
	return out
}

type heldFollowUp struct {
	tk   schema.Ticket
	path string
}

// takenOverBy clears the judge fields of judge's follow-up when the person took
// it over, and reports whether the judge is to be cancelled: it is, too, when
// its follow-up is gone or has another current judge.
func takenOverBy(j *Judges, judge string, held map[string]heldFollowUp, live bool) bool {
	rec, ok, err := firstRecord(j, []string{judge})
	if err != nil || !ok {
		return false
	}
	f, inFollowUps := held[rec.FollowUp]
	if !inFollowUps {
		// A finished judge's follow-up is left alone: only a live one is looked for.
		if !live {
			return false
		}
		f, err = movedFollowUp(j, rec.FollowUp)
		if errors.Is(err, errGone) {
			return true
		}
		if err != nil {
			j.d.Log.Warn("find the follow-up of a judge", "judge", judge, "err", err)
			return false
		}
	}
	if f.tk.CurrentJudge != judge {
		return true
	}
	if inFollowUps && (f.tk.Status == schema.StatusDraft || f.tk.Status == schema.StatusOpen) {
		return false
	}
	if f.tk.JudgeState == schema.JudgeStateResult {
		return false
	}
	err = schema.UpdateTicket(f.path, func(tk *schema.Ticket) {
		if tk.CurrentJudge == judge {
			clearJudge(tk)
		}
	})
	if err != nil {
		j.d.Log.Warn("drop the result of a taken over follow-up", "judge", judge, "err", err)
	}
	return true
}

var errGone = errors.New("follow-up is gone")

// movedFollowUp finds the follow-up at address after the person closed or moved it.
func movedFollowUp(j *Judges, address string) (heldFollowUp, error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return heldFollowUp{}, err
	}
	loc, err := j.locate(addr)
	if _, unresolved := errors.AsType[*tickets.AddressError](err); unresolved {
		return heldFollowUp{}, errGone
	}
	if err != nil {
		return heldFollowUp{}, err
	}
	tk, err := schema.ParseTicket(loc.Ticket.FilePath())
	return heldFollowUp{tk, loc.Ticket.FilePath()}, err
}

func clearJudge(tk *schema.Ticket) {
	tk.CurrentJudge, tk.JudgeState, tk.JudgeResult, tk.JudgeCommit = "", "", "", ""
}

// reopenable is the results that a person may reopen.
var reopenable = map[schema.JudgeResult]bool{
	schema.JudgeResultClosedFixed:     true,
	schema.JudgeResultClosedDuplicate: true,
	schema.JudgeResultClosedObsolete:  true,
}

// closedReopenable reports whether the person closed a promoted follow-up in its
// Ready epic as fixed, duplicate or obsolete: its judge result stays ready, the
// Resolution holds the picked reason.
func closedReopenable(body string) bool {
	return slices.ContainsFunc([]string{"fixed", "duplicate", "obsolete"}, func(r string) bool {
		return schema.ResolutionHasLine(body, "- reason: "+r)
	})
}

// reopen returns the follow-up that a judge closed to follow-ups and starts a
// new judge that holds req.Note and may not close. It returns the new address.
func reopen(j *Judges, req wire.QueueRequest) (wire.QueueResult, error) {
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
	path := loc.Ticket.FilePath()
	tk, err := schema.ParseTicket(path)
	if err != nil {
		return wire.QueueResult{}, err
	}
	if loc.Epic.Name != tickets.ArchivedFollowUpsEpic || !(reopenable[tk.JudgeResult] || closedReopenable(loc.Ticket.Body)) {
		return retryRefusal(address + " was not closed as fixed, duplicate or obsolete"), nil
	}
	j.scanMu.Lock()
	defer j.scanMu.Unlock()
	root, err := j.d.Projects.Dir(loc.Addr.Project)
	if err != nil {
		return wire.QueueResult{}, err
	}
	plan, err := followupclose.Move(root, loc.Addr, loc.Ticket, tickets.FollowUpsEpic,
		ticketmove.MoveOpts{Archive: true}, followupclose.Edit{Path: path, Apply: func(p string) error {
			return schema.UpdateTicket(p, func(t *schema.Ticket) {
				t.Status = schema.StatusOpen
				clearJudge(t)
			})
		}})
	if err != nil {
		return wire.QueueResult{}, err
	}
	c := candidate{address: plan.To, path: plan.NewPath, project: plan.To.Project, noClose: true}
	if err := j.start(c, req.Note, ""); err != nil {
		return wire.QueueResult{}, err
	}
	return wire.QueueResult{Reopened: plan.To.String()}, nil
}
