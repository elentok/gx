package ticketops

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Block records an agent's report that a sibling ticket blocks its own: an
// iteration.blocked log event and iteration_status blocked. Status, blocked_by,
// the worktree and the session stay as they are, and any refusal writes nothing.
func (o *Ops) Block(req wire.QueueRequest) (wire.QueueResult, error) {
	return o.d.Writer.ResolvedWrite(req, func(ref queue.TicketRef) (wire.QueueResult, error) {
		t, err := schema.ParseTicket(ref.Ticket.Path)
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("block %s: %w", ref.Addr, err)
		}
		if t.Status != schema.StatusClaimed {
			return queue.Refusal(wire.ReasonNotClaimed, fmt.Sprintf("%s is %s, not claimed", ref.Addr, t.Status)), nil
		}
		if !o.commits(ref, t) {
			return queue.Refusal(wire.ReasonNotCommitting, ref.Addr.String()+" is not a committing iteration ticket"), nil
		}
		run, ok := o.d.Registry.Tracked(ref.Addr.String())
		if !ok || run.Watched {
			return queue.Refusal(wire.ReasonIterationNotLive, "no live iteration for "+ref.Addr.String()), nil
		}
		blocker, res := checkBlocker(ref, t, req.On)
		if res.Refused {
			return res, nil
		}
		res, err = o.checkNothingBuilt(ref, run)
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("block %s: %w", ref.Addr, err)
		}
		if res.Refused {
			return res, nil
		}

		ev := ticketlog.LogEvent{Type: ticketlog.EventIterationBlocked, Blocker: blocker.String()}
		_, err = ticketlog.AppendLogIf(ref.Ticket.Path, ev, func(events []ticketlog.LogEvent) error {
			if ticketlog.OpenQuestion(events) != nil {
				return errQuestionOpen
			}
			// An event without the status is a report whose second write failed:
			// the retry logs again, so its blocker is the one released on.
			if t.IterationStatus == schema.IterationStatusBlocked && slices.ContainsFunc(events, func(e ticketlog.LogEvent) bool {
				return e.Type == ticketlog.EventIterationBlocked && !e.TS.Before(run.StartedAt)
			}) {
				return errBlockReported
			}
			return nil
		})
		switch {
		case errors.Is(err, errQuestionOpen):
			return queue.Refusal(wire.ReasonQuestionOpen, ref.Addr.String()+" has an open question"), nil
		case errors.Is(err, errBlockReported):
			return queue.Refusal(wire.ReasonBlockReported, ref.Addr.String()+" already has a block report; end your turn"), nil
		case err != nil:
			return wire.QueueResult{}, fmt.Errorf("block %s: %w", ref.Addr, err)
		}
		err = schema.UpdateTicket(ref.Ticket.Path, func(t *schema.Ticket) {
			t.IterationStatus = schema.IterationStatusBlocked
		})
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("block %s: setting iteration_status: %w", ref.Addr, err)
		}
		o.d.Index.Rescan()
		return wire.QueueResult{}, nil
	})
}

var errBlockReported = errors.New("block already reported")

// commits reports whether the ticket's iteration is one that lands commits: it
// runs on its own iteration branch and is expected to leave some there.
func (o *Ops) commits(ref queue.TicketRef, t schema.Ticket) bool {
	if t.IsCommitless() || ref.Addr.Epic == queue.OneOffsEpic {
		return false
	}
	mode := o.d.Landing.IterationModeFor(ref.Addr, ref.Ticket)
	return !mode.Commitless && !mode.Feature
}

// checkBlocker resolves on to a ticket that may be added to ref's blocked_by.
func checkBlocker(ref queue.TicketRef, t schema.Ticket, on string) (tickets.Address, wire.QueueResult) {
	refuse := func(reason, message string) (tickets.Address, wire.QueueResult) {
		return tickets.Address{}, queue.Refusal(reason, message)
	}
	if on == "" {
		return refuse(wire.ReasonBlockerRequired, "--on is required: the address of the blocking ticket")
	}
	addr, err := tickets.ParseAddress(on, tickets.AddressContext{Project: ref.Addr.Project, Epic: ref.Addr.Epic})
	if err != nil {
		return refuse(wire.ReasonInvalidAddress, err.Error())
	}
	if addr == ref.Addr {
		return refuse(wire.ReasonBlockerSelf, "a ticket cannot be blocked by itself")
	}
	if addr.Project != ref.Addr.Project || addr.Epic != ref.Addr.Epic {
		return refuse(wire.ReasonBlockerOtherEpic, fmt.Sprintf("%s is in another epic; blocked_by names only tickets of its own epic", addr))
	}
	i := slices.IndexFunc(ref.Epic.Tickets, func(s tickets.Ticket) bool { return s.Identifier == addr.ID })
	if i < 0 {
		return refuse(wire.ReasonBlockerUnknown, "no ticket "+addr.String())
	}
	switch schema.Status(ref.Epic.Tickets[i].Status) {
	case schema.StatusDone:
		return refuse(wire.ReasonBlockerDone, addr.String()+" has landed: update your branch and carry on")
	case schema.StatusCancelled:
		return refuse(wire.ReasonBlockerCancelled, addr.String()+" is cancelled, so it cannot block")
	}
	if slices.ContainsFunc(t.BlockedBy, func(id schema.TicketID) bool { return tickets.PadID(string(id)) == addr.ID }) {
		return refuse(wire.ReasonAlreadyBlockedBy, addr.String()+" is already in blocked_by")
	}
	t.BlockedBy = append(slices.Clone(t.BlockedBy), schema.TicketID(addr.ID))
	if err := tickets.CheckBlockedByWrite(ref.Ticket.Path, t); err != nil {
		return refuse(wire.ReasonBlockedByCycle, err.Error())
	}
	return addr, wire.QueueResult{}
}

// checkNothingBuilt refuses an iteration holding work, since releasing the claim
// removes its worktree. HEAD is counted as well as the branch, for commits made
// on a detached HEAD, without moving the branch as a finish does.
func (o *Ops) checkNothingBuilt(ref queue.TicketRef, run runs.TrackedRun) (wire.QueueResult, error) {
	d := o.d.Launch.HostingDeps(ref.Addr)
	wt, err := ralphloop.ResumeIteration(d, ralphloop.OneIteration{RepoDir: run.Repo, Epic: ref.Addr.Epic, Ticket: ref.Ticket}, run.Base)
	if err != nil {
		return wire.QueueResult{}, err
	}
	for _, tip := range []string{"HEAD", wt.Branch} {
		ahead, err := d.CommitsAhead(wt.Path, wt.Base(), tip)
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("counting commits on %s: %w", tip, err)
		}
		if ahead > 0 {
			return queue.Refusal(wire.ReasonIterationHasCommits,
				fmt.Sprintf("the iteration has %d commit(s); finish, fork or ask instead", ahead)), nil
		}
	}
	dirty, err := d.UncommittedChanges(wt.Path)
	if err != nil {
		return wire.QueueResult{}, fmt.Errorf("reading uncommitted changes: %w", err)
	}
	if len(dirty) == 0 {
		return wire.QueueResult{}, nil
	}
	files := make([]string, len(dirty))
	for i, c := range dirty {
		files[i] = c.Path
	}
	return queue.Refusal(wire.ReasonWorktreeDirty,
		"the iteration worktree has uncommitted changes: "+strings.Join(files, ", ")), nil
}
