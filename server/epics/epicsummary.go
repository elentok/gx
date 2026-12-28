package epics

import (
	"slices"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/epics/prstate"
	"github.com/elentok/gx/server/epics/stoplist"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// EpicSummaries summarizes every epic with a queue item, in queue order, then
// the stopping epics the queue no longer holds. A Merged epic and a map epic
// have no card.
func (s *Epics) EpicSummaries(all []wire.TicketInfo) []wire.EpicSummary {
	out := []wire.EpicSummary{}
	seen := map[queue.RootRef]bool{}
	recoveryOf := func(addr string) string { return ticketwrite.RecoveryState(s.Pauses.State(addr), addr, all) }
	var roots []queue.RootRef
	queued := map[queue.RootRef]bool{}
	for _, item := range s.Queue.List() {
		if addr, err := tickets.ParseQueuedAddress(item.Address); err == nil {
			roots = append(roots, queue.RootOf(addr))
			queued[queue.RootOf(addr)] = true
		}
	}
	roots = append(roots, s.Queue.RemovedRoots()...)
	for _, root := range roots {
		if seen[root] {
			continue
		}
		seen[root] = true
		projEpics, err := s.Projects.Epics(root.Project)
		if err != nil {
			continue
		}
		i := slices.IndexFunc(projEpics, func(e tickets.Epic) bool { return e.Name == root.Epic })
		if i < 0 || !projEpics[i].HoldsLoopWork() || !projEpics[i].MergedAt.IsZero() {
			continue
		}
		e := projEpics[i]
		stopping := stoplist.Tickets(s.Queue, s.Runs, root, e)
		if len(stopping) == 0 && !queued[root] {
			continue
		}
		sum := summarizeEpic(root, e, s.Delivery(root.Project), s.Runs.StartedAtOf, recoveryOf, queue.ReadLogLenient)
		for j := range sum.Active {
			sum.Active[j].NeedsApproval = s.needsApproval(sum.Active[j].Address)
			sum.Active[j].LaunchStep = LaunchStep(s.Runs, sum.Active[j].Address)
		}
		sum.Blockers = s.blockersOf(root.Project, e, epicsByName(projEpics))
		sum.Stopping = stopping
		if s.RebaseOffer != nil {
			sum.RebaseOffer = s.RebaseOffer(root, e)
		}
		// Only a running or failed rebase has a status; skip the log otherwise.
		if s.RebasePanel != nil && e.RebaseState != "" {
			if p := s.RebasePanel(root, e); p != nil {
				sum.RebaseStatus = p.Status
			}
		}
		// A stopping epic shows no cap line, as no new ticket of it will start.
		sum.Verdict, sum.VerdictReason = capLine(s.CapHeld, root, e, len(stopping) == 0 && (sum.State == wire.EpicStateWaiting || sum.State == wire.EpicStateRunning))
		out = append(out, sum)
	}
	return out
}

// LaunchStep is the wire form of the step the run at address is launching in.
func LaunchStep(runs Runs, address string) wire.LaunchStep {
	label, position, total := runs.LaunchStepOf(address)
	return wire.LaunchStep{Label: label, Position: position, Total: total}
}

// capLine is the verdict word and reason of the epic's next ready ticket while
// a cap holds it back; empty when active is false or no cap holds it.
func capLine(capHeld func(root queue.RootRef, e tickets.Epic) (wire.Explanation, bool), root queue.RootRef, e tickets.Epic, active bool) (verdict, reason string) {
	if !active || capHeld == nil {
		return "", ""
	}
	if ex, held := capHeld(root, e); held {
		return ex.Verdict, ex.Reason
	}
	return "", ""
}

// needsApproval reports whether the live agent of address waits on a
// permission prompt. It reads the runner's status, so it runs only when a
// snapshot or a detail is built.
func (s *Epics) needsApproval(address string) bool {
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return false
	}
	card, err := s.PermissionCard(addr)
	return err == nil && card != nil
}

const permissionHint = "gx cannot approve this prompt."

// PermissionCard is the pending prompt of addr's live agent, or nil. It reads
// the runner's status, so it runs only when a detail or a snapshot is built.
// A prompt the web cannot approve (an unnamed dialog, a tool that needs a
// real answer) gets a card with a hint and no request ID. A Codex prompt gets
// neither: the web offers only the screen, where the person answers it.
func (s *Epics) PermissionCard(addr tickets.Address) (*wire.PermissionCard, error) {
	runner, sess, ok, err := s.Harness.LiveSession(addr)
	if err != nil || !ok {
		return nil, err
	}
	st, err := runner.Status(sess)
	if err != nil || st.State != agentrunner.StateBlocked {
		return nil, nil
	}
	p := st.Pending
	card := &wire.PermissionCard{Description: st.BlockedReason}
	if p != nil {
		card = &wire.PermissionCard{RequestID: p.ID, Tool: p.Tool, Input: string(p.Input), Description: p.Description}
	}
	switch {
	case s.Harness.AgentOf(addr) == agent.AgentCodex:
		card.RequestID = ""
	case p == nil || p.NotApprovable:
		card.RequestID, card.Hint = "", permissionHint
	}
	return card, nil
}

// summarizeEpic applies the state rules, first match wins. A claimed ticket
// counts as runnable, but only one with a server claim time counts as running.
func summarizeEpic(root queue.RootRef, e tickets.Epic, delivery string, claimedAt func(string) (time.Time, bool), recoveryOf func(string) string, logOf func(tickets.Ticket) []ticketlog.LogEvent) wire.EpicSummary {
	sum := wire.EpicSummary{
		Address: root.String(), Name: e.Name, Project: root.Project, Done: e.DoneCount(), Total: e.TotalCount(),
		Active: []wire.SummaryTicket{}, Paused: []wire.SummaryTicket{},
	}
	for _, t := range e.Tickets {
		status := e.RenderedStatus(t)
		addr := tickets.Address{Project: root.Project, Epic: root.Epic, ID: t.DisplayNumber()}.String()
		info := wire.SummaryTicket{Address: addr, Title: t.Title, Status: status.Word()}
		switch {
		case IsPaused(e, t):
			info.Recovery, info.Reason = recoveryOf(addr), ticketlog.PauseDetail(e, t)
			info.ReasonLabel = t.PauseReason.Label()
			open := ticketlog.OpenQuestion(logOf(t))
			info.Summary = info.Reason
			if open != nil {
				info.Summary = open.Summary
			}
			info.Answerable = status == tickets.StatusPausedAnswer && open != nil
			sum.Paused = append(sum.Paused, info)
			sum.HasRepair = sum.HasRepair || status == tickets.StatusPausedRepair || status == tickets.StatusError
		case status == tickets.StatusOpen && ticketlog.AnsweredLatest(logOf(t)):
			// An answered gone-agent ticket is open again until gx claims it, yet a
			// person still wants to see it was answered.
			info.Answered = true
			sum.Paused = append(sum.Paused, info)
		case status == tickets.StatusClaimed:
			if at, ok := claimedAt(addr); ok {
				info.ClaimedAt = at
				sum.Active = append(sum.Active, info)
			}
		}
	}
	// The one-offs root has no end to merge and no total to count towards.
	oneOffs := root.Epic == queue.OneOffsEpic
	if oneOffs {
		sum.Done, sum.Total = 0, 0
	}
	sum.State = EpicStateFor(root, e, delivery, claimedAt)
	if sum.State == wire.EpicStatePaused {
		sum.Reason, sum.More = pausedEpicReason(e)
		switch {
		case e.RebaseState != "":
			sum.Reason = rebaseReason(e)
		case root.Mergeable() && EpicMergeBlocked(e):
			sum.Reason, sum.Detail = wire.EpicReasonMergeBlocked, e.MergeBlockReason
			sum.MergeBlocked, sum.MergeBlockKind = true, e.MergeBlockKind
			sum.Actions = mergeBlockActions(e.MergeBlockKind)
		case root.Mergeable() && prstate.Blocked(e):
			sum.Reason, sum.Detail = prBlockedReason(e.MergeBlockKind), e.MergeBlockReason
			sum.MergeBlockKind = e.MergeBlockKind
			sum.Actions = mergeBlockActions(e.MergeBlockKind)
		case StateOf(e) == StateCycle:
			sum.Reason, sum.Detail = wire.EpicReasonDeadlock, CycleReason(root, e)
		}
	}
	if !showsActive(sum.State) {
		sum.Active = []wire.SummaryTicket{}
	}
	return sum
}

// rebaseReason is the reason text of e's rebase state; empty when no rebase is set.
func rebaseReason(e tickets.Epic) string {
	switch e.RebaseState {
	case "":
		return ""
	case tickets.RebaseStateRebasing:
		return tickets.RebaseReasonRebasing
	}
	return tickets.RebaseReasonFailed
}

// showsActive reports whether an epic in state lists its claimed tickets.
func showsActive(state wire.EpicState) bool {
	switch state {
	case wire.EpicStateRunning, wire.EpicStateMerging, wire.EpicStateWritingPRText, wire.EpicStateFixingCI:
		return true
	}
	return false
}

// prBlockedReason is the Paused reason of a stored PR-flow block kind.
func prBlockedReason(kind string) string {
	if kind == string(schema.PauseCIFailing) {
		return wire.EpicReasonCIFailing
	}
	return wire.EpicReasonPRTextFailed
}

// pausedEpicReason is the reason of the first paused ticket in e's ticket
// order and the count of the others. A draft is not paused, so a drafts-only
// epic has neither.
func pausedEpicReason(e tickets.Epic) (reason string, more int) {
	n := 0
	for _, t := range e.Tickets {
		if !IsPaused(e, t) || e.RenderedStatus(t) == tickets.StatusDraft {
			continue
		}
		if n == 0 {
			reason = ticketlog.PauseDetail(e, t)
		}
		n++
	}
	return reason, max(n-1, 0)
}

// EpicMergeBlocked reports whether e is done and unmerged, with its last merge blocked.
// A dirty-trunk block stops counting once e has a pull request: the person
// merges that on GitHub, so the local merge the block offers must not run.
func EpicMergeBlocked(e tickets.Epic) bool {
	return e.RebaseState == "" && StateOf(e) == StateDone && e.MergedAt.IsZero() && e.MergeBlockReason != "" && !prstate.IsBlockKind(e.MergeBlockKind) && !e.DirtyTrunkSuperseded()
}

// OnlyMergeTicketsRemain reports whether every ticket is done or cancelled
// except merge tickets that are open or claimed. A paused merge ticket does not
// count, so the epic falls through to Paused.
func OnlyMergeTicketsRemain(e tickets.Epic) bool {
	merging := false
	for _, t := range e.Tickets {
		switch e.RenderedStatus(t) {
		case tickets.StatusDone, tickets.StatusCancelled:
		case tickets.StatusOpen, tickets.StatusClaimed:
			if t.Type != string(schema.TypeMerge) || IsPaused(e, t) {
				return false
			}
			merging = true
		default:
			return false
		}
	}
	return merging
}

// NoClaims is a claimedAt func for callers with no live claims.
func NoClaims(string) (time.Time, bool) { return time.Time{}, false }

// EpicStateFor is the one place that decides an epic's state. Running needs a
// claimed, non-paused ticket that has a server claim time.
func EpicStateFor(root queue.RootRef, e tickets.Epic, delivery string, claimedAt func(string) (time.Time, bool)) wire.EpicState {
	if e.RebaseState != "" {
		return wire.EpicStatePaused
	}
	if root.Mergeable() && !EpicMergeBlocked(e) {
		if st := prstate.Of(e, delivery, prflow.HasText); st != "" {
			return st
		}
	}
	switch StateOf(e) {
	case StateDone:
		if !root.Mergeable() {
			return wire.EpicStateWaiting
		}
		if e.MergedAt.IsZero() {
			if EpicMergeBlocked(e) || prstate.Blocked(e) {
				return wire.EpicStatePaused
			}
			return wire.EpicStateAwaitingMerge
		}
		return wire.EpicStateFinished
	case StateRunnable:
		if root.Mergeable() && OnlyMergeTicketsRemain(e) {
			return wire.EpicStateMerging
		}
		for _, t := range e.Tickets {
			if IsPaused(e, t) || e.RenderedStatus(t) != tickets.StatusClaimed {
				continue
			}
			addr := tickets.Address{Project: root.Project, Epic: root.Epic, ID: t.DisplayNumber()}.String()
			if _, ok := claimedAt(addr); ok {
				return wire.EpicStateRunning
			}
		}
		return wire.EpicStateWaiting
	case StateWaiting:
		return wire.EpicStateWaitingOnEpic
	default:
		return wire.EpicStatePaused
	}
}
