package judges

import (
	"errors"
	"slices"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/followupclose"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

// backlogChoices is the read behind the Move dialog: the project's Backlogs, or
// the default one gx would create when it has none.
func backlogChoices(j *Judges, address string) (wire.BacklogChoices, error) {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return wire.BacklogChoices{}, err
	}
	root, err := j.d.Projects.Dir(addr.Project)
	if err != nil {
		return wire.BacklogChoices{}, err
	}
	names, err := ticketmove.BacklogChoices(root)
	if err != nil {
		return wire.BacklogChoices{}, err
	}
	return wire.BacklogChoices{Backlogs: names}, nil
}

// readyClose closes the promoted follow-up at req.Address with the person's
// reason and takes it out of the open Ready epic. Not a judge take-over: the
// follow-up is archived already.
func readyClose(j *Judges, req wire.QueueRequest) (wire.QueueResult, error) {
	return readyAct(j, req, func(loc tickets.Location, note string) (readyStep, error) {
		if !slices.Contains(personCloseReasons, req.CloseReason) {
			return readyStep{refusal: retryRefusal("close reason " + req.CloseReason + "; want one of " + strings.Join(personCloseReasons, ", "))}, nil
		}
		if req.CloseReason == "duplicate" {
			kept := strings.TrimSpace(req.Kept)
			set, err := keptSet(j, loc.Addr)
			if err != nil {
				return readyStep{}, err
			}
			// The close removes every ready ticket made only from this follow-up,
			// so none of them can be the one kept.
			origins := tickets.NamedAddresses(loc.Ticket)
			if !slices.ContainsFunc(set, func(c candidates.Candidate) bool {
				return c.Address.String() == kept && !slices.ContainsFunc(origins, func(o string) bool { return c.Ticket.OriginalAddress.Has(o) })
			}) {
				return readyStep{refusal: retryRefusal("a duplicate needs the address of a ticket it can keep; " + kept + " is not one")}, nil
			}
			note = strings.TrimSpace(kept + " " + note)
		}
		return readyStep{
			finish: func() error {
				return schema.UpdateTicketWithBody(loc.Ticket.FilePath(), func(_ *schema.Ticket, body *string) {
					lines := []string{"- reason: " + req.CloseReason}
					if note != "" {
						lines = append(lines, "- note: "+note)
					}
					*body = schema.SetSection(*body, "Resolution", strings.Join(append(lines, resolutionKept(*body)...), "\n"))
				})
			},
			result: func() wire.QueueResult { return wire.QueueResult{Closed: loc.Addr.String()} },
		}, nil
	})
}

// resolutionKept is the Resolution lines other than the reason and the note: the
// "- original:" ones.
func resolutionKept(body string) []string {
	var keep []string
	for line := range strings.SplitSeq(schema.Section(body, "Resolution"), "\n") {
		if t := strings.TrimSpace(line); t != "" && !strings.HasPrefix(t, "- reason:") && !strings.HasPrefix(t, "- note:") {
			keep = append(keep, line)
		}
	}
	return keep
}

// readyStep is what an action does once the follow-up is located: finish
// updates the archived follow-up under the epic's lock, result is read after it.
type readyStep struct {
	finish  func() error
	result  func() wire.QueueResult
	refusal wire.QueueResult
}

// readyMove takes the promoted follow-up at req.Address out of the open Ready
// epic and moves it to a Backlog as an open grilling ticket holding the note.
func readyMove(j *Judges, req wire.QueueRequest) (wire.QueueResult, error) {
	return readyAct(j, req, func(loc tickets.Location, note string) (readyStep, error) {
		from := loc.Addr
		if err := j.d.RefuseActive(from); err != nil {
			return readyStep{}, err
		}
		root, err := j.d.Projects.Dir(from.Project)
		if err != nil {
			return readyStep{}, err
		}
		conversationsDir, err := conversations.DirIn(j.d.Dirs)
		if err != nil {
			return readyStep{}, err
		}
		var moved string
		finish := func() error {
			// Made here, so a refused removal creates no Backlog.
			backlog, err := ticketmove.EnsureBacklog(conversationsDir, root, req.Backlog)
			if err != nil {
				return err
			}
			edit := followupclose.Edit{Path: loc.Ticket.FilePath(), Apply: func(path string) error {
				return schema.UpdateTicketWithBody(path, func(tk *schema.Ticket, body *string) {
					tk.Type = schema.TypeGrilling
					tk.Status = schema.StatusOpen
					if len(tk.OriginalAddress) == 0 {
						tk.OriginalAddress = schema.OriginalAddresses{from.String()}
					}
					*body = schema.SetSection(*body, "Resolution", strings.Join(resolutionKept(*body), "\n"))
					if note != "" {
						*body = schema.AppendSection(*body, "Note", note)
					}
				})
			}}
			p, err := followupclose.Move(root, from, loc.Ticket, backlog, ticketmove.MoveOpts{Archive: true}, edit)
			moved = p.To.String()
			return err
		}
		return readyStep{finish: finish, result: func() wire.QueueResult { return wire.QueueResult{Moved: moved} }}, nil
	})
}

// archivedOriginal is the archived follow-up first filed at addr, if there is one.
func archivedOriginal(j *Judges, addr tickets.Address) (tickets.Location, bool, error) {
	dir, err := j.d.Projects.Dir(addr.Project)
	if err != nil {
		return tickets.Location{}, false, err
	}
	live, err := tickets.LoadResolved(addr.Project, dir)
	if err != nil {
		return tickets.Location{}, false, err
	}
	for _, e := range live {
		if e.Name != tickets.ArchivedFollowUpsEpic {
			continue
		}
		for _, t := range e.Tickets {
			if tickets.IsOriginal(t, addr) && tickets.IsPromoted(t) {
				return tickets.Location{
					Addr:   tickets.Address{Project: addr.Project, Epic: e.Name, ID: t.Identifier},
					Ticket: t, Epic: e,
				}, true, nil
			}
		}
	}
	return tickets.Location{}, false, nil
}

// readyAct runs the shared steps of the two actions: locate the promoted
// follow-up, remove it from the open Ready epic and let the action's finish
// update the follow-up under the epic's lock. prepare returns the finish step.
func readyAct(j *Judges, req wire.QueueRequest,
	prepare func(loc tickets.Location, note string) (readyStep, error),
) (wire.QueueResult, error) {
	j.scanMu.Lock()
	res, err := readyActLocked(j, req, prepare)
	j.scanMu.Unlock()
	// Dropping a blocker rescans, and the rescan runs Scan, which takes scanMu.
	if j.d.Rescan != nil {
		j.d.Rescan()
	}
	return res, err
}

func readyActLocked(j *Judges, req wire.QueueRequest,
	prepare func(loc tickets.Location, note string) (readyStep, error),
) (wire.QueueResult, error) {
	address, bad := queue.Canonical(req.Address)
	if bad != nil {
		return *bad, nil
	}
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return wire.QueueResult{}, err
	}
	loc, err := j.locate(addr)
	if addr.Epic == tickets.FollowUpsEpic {
		// The Ready epic names a follow-up by its original address, which the Ready ticket made from
		// it holds too, and locate picks that live ticket.
		if archived, ok, aerr := archivedOriginal(j, addr); aerr != nil {
			return wire.QueueResult{}, aerr
		} else if ok {
			loc, err = archived, nil
		}
	}
	if _, unresolved := errors.AsType[*tickets.AddressError](err); unresolved {
		return queue.Refusal(wire.ReasonUnknownTicket, "no ticket "+address), nil
	}
	if err != nil {
		return wire.QueueResult{}, err
	}
	if loc.Epic.Name != tickets.ArchivedFollowUpsEpic || !tickets.IsPromoted(loc.Ticket) {
		return retryRefusal(address + " is not a promoted follow-up"), nil
	}
	step, err := prepare(loc, strings.TrimSpace(req.Note))
	if err != nil {
		if refused, ok := errors.AsType[*tickets.AddressError](err); ok {
			return retryRefusal(refused.Msg), nil
		}
		return wire.QueueResult{}, err
	}
	if step.refusal.Refused {
		return step.refusal, nil
	}
	root, err := j.d.Projects.Dir(loc.Addr.Project)
	if err != nil {
		return wire.QueueResult{}, err
	}
	pf, _ := config.ReadProjectFile(root)
	err = readyepic.Remove(readyepic.RemoveRequest{
		Project: loc.Addr.Project, ProjectDir: root,
		Origins: append(tickets.NamedAddresses(loc.Ticket), loc.Addr.String()),
		NoGit:   noGit(pf), EpicBlocker: j.epicBlocker(loc.Addr.Project, true),
		Finish: step.finish,
	})
	switch {
	case errors.Is(err, readyepic.ErrNotOpen):
		return retryRefusal(address + " is in a Ready epic that was queued or is not open"), nil
	case errors.Is(err, readyepic.ErrNoFollowUp):
		return retryRefusal("no open Ready epic holds " + address), nil
	case err != nil:
		if refused, ok := errors.AsType[*tickets.AddressError](err); ok {
			return retryRefusal(refused.Msg), nil
		}
		return wire.QueueResult{}, err
	}
	return step.result(), nil
}
