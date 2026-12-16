package judges

import (
	"errors"
	"io/fs"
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
func (f *FollowUps) takeOver() {
	if f.d.Cancel == nil || !f.takeMu.TryLock() {
		return
	}
	defer f.takeMu.Unlock()
	for _, judge := range f.clearTakenOver() {
		// A done judge refuses: it needed only the cleared fields.
		if _, err := f.d.Cancel(wire.QueueRequest{Address: judge, Stop: true}); err != nil {
			f.d.Log.Warn("cancel judge of a taken over follow-up", "judge", judge, "err", err)
		}
	}
}

// clearTakenOver clears the judge fields of each taken over follow-up and lists
// the judges to cancel. Cancelling rescans, which takes scanMu, so the caller
// cancels after this returns.
func (f *FollowUps) clearTakenOver() []string {
	f.scanMu.Lock()
	defer f.scanMu.Unlock()
	var cancel []string
	moved := newLookup(f.d.Projects)
	for dir, epics := range f.d.Loaded() {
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
				if f.takenOverBy(judge, held, live, moved) && live {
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
				out[tickets.Address{Project: project, Epic: e.Name, ID: t.DisplayNumber()}.String()] = heldFollowUp{tk: tk, path: t.FilePath()}
			}
		}
	}
	return out
}

type heldFollowUp struct {
	tk   schema.Ticket
	path string
	// filed is set on a moved follow-up that is in follow-ups after all: the
	// held epics are older than the disk.
	filed bool
}

// takenOverBy clears the judge fields of judge's follow-up when the person took
// it over, and reports whether the judge is to be cancelled: it is, too, when
// its follow-up is gone or has another current judge. A follow-up outside held
// is looked up in moved, once for a finished judge.
func (f *FollowUps) takenOverBy(judge string, held map[string]heldFollowUp, live bool, moved *lookup) bool {
	rec := f.records.takeOver(judge)
	if rec.err != nil || !rec.exists {
		return false
	}
	// gx's own result closed or moved the follow-up. Its address may now name
	// another ticket, so a live judge is not looked up by it.
	if live && rec.movedOrClosed() {
		return false
	}
	if followUp, inFollowUps := held[rec.FollowUp]; inFollowUps {
		cancel, _, err := f.dropJudge(judge, followUp, true)
		if !errors.Is(err, fs.ErrNotExist) {
			return cancel
		}
		// The follow-up moved after the pass read it. A fresh lookup, since the
		// pass's own may have loaded the project before the move.
		moved := newLookup(f.d.Projects)
		movedTo, err := movedFollowUp(moved, rec.FollowUp)
		if err != nil {
			if !errors.Is(err, errGone) {
				f.d.Log.Warn("find the follow-up of a judge", "judge", judge, "err", err)
			}
			return cancel
		}
		cancel, _, _ = f.dropJudge(judge, movedTo, false)
		return cancel
	}
	if rec.Settled && !live {
		return false
	}
	followUp, err := movedFollowUp(moved, rec.FollowUp)
	cancel, handled := live, true
	switch {
	case errors.Is(err, errGone):
	case err != nil:
		f.d.Log.Warn("find the follow-up of a judge", "judge", judge, "err", err)
		return false
	default:
		cancel, handled, _ = f.dropJudge(judge, followUp, false)
	}
	if handled && !live && !followUp.filed {
		if err := f.records.settle(judge); err != nil {
			f.d.Log.Warn("settle a judge", "judge", judge, "err", err)
		}
	}
	return cancel
}

// dropJudge is takenOverBy for a follow-up that was found. handled is false when
// the follow-up is still the judge's, or clearing it failed, which err holds.
func (f *FollowUps) dropJudge(judge string, followUp heldFollowUp, inFollowUps bool) (cancel, handled bool, err error) {
	if followUp.tk.CurrentJudge != judge {
		return true, true, nil
	}
	if inFollowUps && (followUp.tk.Status == schema.StatusDraft || followUp.tk.Status == schema.StatusOpen) {
		return false, false, nil
	}
	if followUp.tk.JudgeState == schema.JudgeStateResult {
		return false, true, nil
	}
	err = schema.UpdateTicket(followUp.path, func(tk *schema.Ticket) {
		if tk.CurrentJudge == judge {
			clearJudge(tk)
		}
	})
	if err != nil && !(inFollowUps && errors.Is(err, fs.ErrNotExist)) {
		f.d.Log.Warn("drop the result of a taken over follow-up", "judge", judge, "err", err)
	}
	return true, err == nil, err
}

var errGone = errors.New("follow-up is gone")

// movedFollowUp finds the follow-up at address after the person closed or moved it.
func movedFollowUp(moved *lookup, address string) (heldFollowUp, error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return heldFollowUp{}, err
	}
	loc, err := moved.locate(addr)
	if _, unresolved := errors.AsType[*tickets.AddressError](err); unresolved {
		return heldFollowUp{}, errGone
	}
	if err != nil {
		return heldFollowUp{}, err
	}
	tk, err := schema.ParseTicket(loc.Ticket.FilePath())
	return heldFollowUp{tk: tk, path: loc.Ticket.FilePath(), filed: loc.Addr.Epic == tickets.FollowUpsEpic}, err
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
func (f *FollowUps) reopen(req wire.QueueRequest) (wire.QueueResult, error) {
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
	path := loc.Ticket.FilePath()
	tk, err := schema.ParseTicket(path)
	if err != nil {
		return wire.QueueResult{}, err
	}
	if loc.Epic.Name != tickets.ArchivedFollowUpsEpic || !(reopenable[tk.JudgeResult] || closedReopenable(loc.Ticket.Body)) {
		return retryRefusal(address + " was not closed as fixed, duplicate or obsolete"), nil
	}
	f.scanMu.Lock()
	defer f.scanMu.Unlock()
	root, err := f.d.Projects.Dir(loc.Addr.Project)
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
	c := candidate{address: plan.To, path: plan.NewPath, project: plan.To.Project, noClose: true, skipPace: true}
	if err := f.start(c, req.Note, ""); err != nil {
		return wire.QueueResult{}, err
	}
	return wire.QueueResult{Reopened: plan.To.String()}, nil
}
