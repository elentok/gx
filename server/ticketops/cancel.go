package ticketops

import (
	"errors"
	"fmt"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Cancel withdraws a ticket and every non-terminal ticket forked from it.
// A claimed ticket with a live pane, or one still launching, refuses
// ticket-live unless Stop ends it.
func (o *Ops) Cancel(req wire.QueueRequest) (wire.QueueResult, error) {
	return o.d.Writer.ResolvedWrite(req, func(ref queue.TicketRef) (wire.QueueResult, error) {
		if ref.Ticket.Status == string(schema.StatusDone) {
			return queue.Refusal(wire.ReasonTicketDone, ref.Addr.String()+" is done"), nil
		}
		// An archived one-off, found by its old address, is already over.
		if ref.Addr.Epic == queue.OneOffsArchivedEpic {
			return queue.Refusal(wire.ReasonTicketDone, ref.Addr.String()+" is archived"), nil
		}
		if oneoff.IsFinishedOneOff(ref.Ticket.FilePath(), ref.Ticket.Status) {
			return queue.Refusal(wire.ReasonTicketDone, ref.Addr.String()+" is finished"), nil
		}
		targets := cancelTargets(ref)
		addrs := make([]tickets.Address, len(targets))
		for i, t := range targets {
			addrs[i] = tickets.Address{Project: ref.Addr.Project, Epic: ref.Addr.Epic, ID: t.Identifier}
		}
		anyLive := func(agentrunner.Runner, agentrunner.Session) bool { return true }
		// A cancelled one-off is over, so its run can't be left alive behind it.
		stop := req.Stop || ref.Addr.Epic == queue.OneOffsEpic
		launching, isLaunching := launchingRun(o, addrs)
		if isLaunching && !stop {
			return queue.Refusal(wire.ReasonTicketLive, launching.String()+" is launching; use --stop"), nil
		}
		// The status goes first for a Judge, whose run reads a dead agent on a
		// claimed ticket as a failed attempt and reopens it, and for a launching
		// run, whose launch reads the status to drop the agent it starts. Without
		// stop, SettleLive may still refuse, so nothing is written yet.
		statusFirst := isLaunching || (stop && ref.Ticket.Type == string(schema.TypeJudge))
		if statusFirst {
			for _, t := range targets {
				if err := o.writeCancelled(ref, t, req.Source); err != nil {
					return wire.QueueResult{}, err
				}
			}
		}
		// Marked before SettleLive stops a live resolver, so its hold cannot resume
		// it; and only once SettleLive cannot refuse.
		if stop || !anyLiveSession(o, addrs) {
			stopLoginWaits(o, addrs)
		}
		if res, refused, err := o.SettleLive(addrs, stop, wire.ReasonTicketLive, anyLive); refused || err != nil {
			return res, err
		}
		for _, t := range targets {
			if !statusFirst {
				if err := o.writeCancelled(ref, t, req.Source); err != nil {
					return wire.QueueResult{}, err
				}
			}
			o.cleanupCancelled(ref, t)
		}
		if ref.Addr.Epic == queue.OneOffsEpic {
			o.d.Index.Rescan()
		} else {
			// The cancelled ticket may have been the last one not done.
			o.d.Launch.CompleteMergedRoot(ref.Addr)
		}
		// A cancelled older Ready ticket may free a newer epic of its gx blocker.
		o.d.Judges.ReleaseBlockers(ref.Addr.Project)
		return wire.QueueResult{}, nil
	})
}

// anyLiveSession reports whether any of addrs has a live session.
func anyLiveSession(o *Ops, addrs []tickets.Address) bool {
	for _, a := range addrs {
		if _, _, ok, err := o.d.Harness.LiveSession(a); err != nil || ok {
			return true
		}
	}
	return false
}

// launchingRun is the first of addrs whose run is still launching: it is live
// though its agent may have no session yet. A run in a Login hold has no agent
// to stop, and stopLoginWaits ends it.
func launchingRun(o *Ops, addrs []tickets.Address) (tickets.Address, bool) {
	if o.d.Registry == nil {
		return tickets.Address{}, false
	}
	for _, a := range addrs {
		if t, ok := o.d.Registry.Tracked(a.String()); ok && t.State == runs.Launching && !t.LoginWaiting() {
			return a, true
		}
	}
	return tickets.Address{}, false
}

// stopLoginWaits ends the Login hold wait of each tracked run in addrs: it marks
// the run stopped with its pause already claimed, so the wait ends with no start
// and nothing pauses the cancelled ticket. A run with a working agent is left alone.
func stopLoginWaits(o *Ops, addrs []tickets.Address) {
	if o.d.Registry == nil {
		return
	}
	for _, a := range addrs {
		if t, ok := o.d.Registry.Tracked(a.String()); ok && t.LoginWaiting() {
			o.d.Registry.MarkStop(a.String(), runs.Stop{Reason: "cancelled", CloseReason: "cancelled"})
			o.d.Registry.ClaimStop(a.String())
		}
	}
}

// CancelOneOffWeb is Cancel for the web, which ends One-offs only.
func (o *Ops) CancelOneOffWeb(req wire.QueueRequest) (wire.QueueResult, error) {
	ref, ok, err := o.d.Writer.FindTicket(req.Address)
	if err != nil {
		return wire.QueueResult{}, err
	}
	// A followed address falls through to Cancel, whose refusal names the new one.
	if ok && ref.WriteRefusal == "" && ref.Addr.Epic != queue.OneOffsEpic && ref.Addr.Epic != queue.OneOffsArchivedEpic {
		return queue.Refusal(wire.ReasonNotOneOff, ref.Addr.String()+" is not a one-off; cancel it from the CLI"), nil
	}
	return o.Cancel(req)
}

// writeCancelled closes t's pause round and settles it as cancelled. Its live
// agent is the caller's to stop, and cleanupCancelled follows.
func (o *Ops) writeCancelled(ref queue.TicketRef, t tickets.Ticket, source string) error {
	if err := ticketlog.EndOpenRound(t.Path, source, ticketlog.HowCancel, "cancelled"); err != nil {
		return fmt.Errorf("end pause round of %s: %w", ref.Address(t), err)
	}
	if err := o.d.BetweenArchives(func() error {
		if err := ticketops.SetStatus(t.Path, string(schema.StatusCancelled)); err != nil {
			return err
		}
		o.d.Writer.StampFinished(tickets.Address{Project: ref.Addr.Project, Epic: ref.Addr.Epic, ID: t.Identifier}, t.Path, true)
		return nil
	}); err != nil {
		return fmt.Errorf("cancel %s: %w", ref.Address(t), err)
	}
	return nil
}

// cleanupCancelled removes a cancelled ticket's worktree and tells the watchers.
func (o *Ops) cleanupCancelled(ref queue.TicketRef, t tickets.Ticket) {
	// The branch stays: it holds the commits.
	if ref.Repo != "" && o.awaitRunSettled(ref.Address(t)) {
		// The epic merge removes leftovers later, so a failed removal must not stop the cancel.
		if err := worktree.RemoveIterationWorktree(o.d.Projects.DefaultDeps(), ref.Repo, ref.Addr.Epic, t.Identifier); err != nil {
			o.d.Log.Warn("remove cancelled worktree", "ticket", ref.Address(t), "err", err)
		}
	}
	o.d.Events.Publish(wire.EventTicketCancelled, ref.Address(t))
}

// awaitRunSettled waits for a stopped run to leave the registry: its finish
// still reads the worktree, and a missing one would pause the cancelled ticket.
// False means the run never settled, so its worktree is left for the epic merge.
func (o *Ops) awaitRunSettled(addr string) bool {
	o.dropDeadWaitingRun(addr)
	return o.d.Registry.WaitGone(addr, 5*time.Second, 20*time.Millisecond)
}

// dropDeadWaitingRun settles a kept asked run whose agent exited: nothing
// else ends it, since its finish already ran when it asked.
func (o *Ops) dropDeadWaitingRun(addr string) {
	t, ok := o.d.Registry.Tracked(addr)
	if !ok || t.WaitingSince.IsZero() {
		return
	}
	a, err := tickets.ParseAddress(addr, tickets.AddressContext{})
	if err != nil {
		return
	}
	if _, _, live, err := o.d.Harness.LiveSession(a); err == nil && !live {
		o.d.Registry.Delete(addr)
	}
}

// settleWaitingRun ends the kept waiting run of a ticket about to reopen: the
// queue never claims a tracked ticket. Its agent, if still live, will not be
// prompted again, so it is stopped and confirmed gone first. A direct run has
// no registry.
func (o *Ops) settleWaitingRun(addr tickets.Address) error {
	if o.d.Registry == nil {
		return nil
	}
	if t, ok := o.d.Registry.Tracked(addr.String()); !ok || t.WaitingSince.IsZero() {
		return nil
	}
	anyLive := func(agentrunner.Runner, agentrunner.Session) bool { return true }
	if _, _, err := o.SettleLive([]tickets.Address{addr}, true, wire.ReasonTicketLive, anyLive); err != nil {
		return err
	}
	o.dropDeadWaitingRun(addr.String())
	return nil
}

// CancelInvestigateChild is a person's recovery verb withdrawing ref's
// unfinished investigate child and the epic's unfinished epic-level (parent-less)
// investigate tickets, stopping their live agents, so an old investigation
// does not act after the person and a paused epic-level one cannot deadlock the
// epic again. Investigate's own verbs never call it.
func (o *Ops) CancelInvestigateChild(ref queue.TicketRef, source string) error {
	forks := ref.Epic.ForkParents()
	for _, t := range ref.Epic.Tickets {
		if t.Type != string(schema.TypeInvestigate) || isTerminal(t.Status) {
			continue
		}
		// Skip self: a person answering or retrying an investigate ticket runs
		// this verb on that ticket, and cancelling it would kill the run the
		// verb is about to resume or relaunch (and drop its kept worktree).
		if t.Identifier == ref.Ticket.Identifier {
			continue
		}
		parent, isFork := forks.Of(t)
		ownedByOther := isFork && parent.Identifier != ref.Ticket.Identifier
		nonForkChild := !isFork && t.Parent != nil
		if ownedByOther || nonForkChild {
			continue
		}
		addr := tickets.Address{Project: ref.Addr.Project, Epic: ref.Addr.Epic, ID: t.Identifier}
		anyLive := func(agentrunner.Runner, agentrunner.Session) bool { return true }
		if _, _, err := o.SettleLive([]tickets.Address{addr}, true, wire.ReasonTicketLive, anyLive); err != nil {
			return err
		}
		if err := o.writeCancelled(ref, t, source); err != nil {
			return err
		}
		o.cleanupCancelled(ref, t)
	}
	return nil
}

// CancelInvestigateOf is CancelInvestigateChild for a ticket named by address.
func (o *Ops) CancelInvestigateOf(address, source string) error {
	ref, ok, err := o.d.Writer.FindTicket(address)
	if err != nil || !ok {
		return err
	}
	if ref.WriteRefusal != "" {
		return errors.New(ref.WriteRefusal)
	}
	return o.CancelInvestigateChild(ref, source)
}

// SettleLive is relaunch's and cancel's one view of live agents: liveSession,
// so a leftover pane outside the registry counts too. A live session that
// blocks refuses ticket-live unless stop, which stops every blocking session
// through its runner first.
func (o *Ops) SettleLive(addrs []tickets.Address, stop bool, reason string, blocks func(agentrunner.Runner, agentrunner.Session) bool) (wire.QueueResult, bool, error) {
	type live struct {
		addr   tickets.Address
		runner agentrunner.Runner
		sess   agentrunner.Session
	}
	var found []live
	for _, a := range addrs {
		r, sess, ok, err := o.d.Harness.LiveSession(a)
		if err != nil {
			return wire.QueueResult{}, false, fmt.Errorf("find the live session of %s: %w", a, err)
		}
		if ok && blocks(r, sess) {
			found = append(found, live{a, r, sess})
		}
	}
	if len(found) > 0 && !stop {
		return queue.Refusal(reason, found[0].addr.String()+" has a live pane; use --stop"), true, nil
	}
	for _, l := range found {
		if err := l.runner.Stop(l.sess); err != nil {
			return wire.QueueResult{}, false, fmt.Errorf("stop %s: %w", l.addr, err)
		}
		if !o.confirmGone(l.addr) {
			return wire.QueueResult{}, false, fmt.Errorf("%s is still alive after stop", l.addr)
		}
	}
	return wire.QueueResult{}, false, nil
}

// confirmGone waits for addr's session to leave its runner, so a launch right
// after a stop never meets the old agent.
func (o *Ops) confirmGone(addr tickets.Address) bool {
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, _, ok, err := o.d.Harness.LiveSession(addr); err == nil && !ok {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// cancelTargets is the ticket plus its fork descendants that are not terminal.
func cancelTargets(ref queue.TicketRef) []tickets.Ticket {
	forks := ref.Epic.ForkParents()
	targets := []tickets.Ticket{ref.Ticket}
	for i := 0; i < len(targets); i++ {
		for _, t := range ref.Epic.Tickets {
			if parent, ok := forks.Of(t); ok && parent.Identifier == targets[i].Identifier && !isTerminal(t.Status) {
				targets = append(targets, t)
			}
		}
	}
	return targets
}

func isTerminal(status string) bool {
	return status == string(schema.StatusDone) || status == string(schema.StatusCancelled)
}
