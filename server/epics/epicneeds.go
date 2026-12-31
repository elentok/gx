package epics

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/elentok/gx/server/epics/removal"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// The state pill words of a Needs-you loop card.
const (
	PillQuestion      = "Question"
	PillPermission    = "Permission"
	PillPaused        = "Paused"
	PillDeadlocked    = "Deadlocked"
	PillMergeBlocked  = "Merge blocked"
	PillAwaitingMerge = "Awaiting merge"
	PillAwaitingPR    = "Awaiting PR"
	PillCIFailing     = "CI failing"
	PillPRTextFailed  = "PR text failed"
)

// needsYou is why a loop epic waits on the person: the pill word, the reason line,
// the button and when the wait began.
type needsYou struct {
	Pill   string
	Reason string
	Since  time.Time
	Action wire.CardAction
	// More are the buttons after Action.
	More []wire.CardAction
}

// ticketWait is one paused or asking ticket of an epic.
type ticketWait struct {
	needsYou
	ticket tickets.Ticket
}

// loopNeedsYou says whether the loop epic e waits on the person, and why. A
// waiting ticket comes first, oldest wait first, since it can hold a running epic
// too. An epic without one waits on its deadlock, its blocked merge, or an
// unmerged finish in a project with auto-merge off.
func (s *Epics) loopNeedsYou(root queue.RootRef, e tickets.Epic, state wire.EpicListState, removed removal.Info) (needsYou, bool) {
	if !e.HoldsLoopWork() || !e.MergedAt.IsZero() {
		return needsYou{}, false
	}
	fallback := cmp.Or(e.CompletedAt, lastActivity(e))
	if n, ok := s.ticketNeedsYou(root, e, fallback); ok {
		return n, true
	}
	switch {
	case state == wire.EpicListMergeBlocked:
		n := needsYou{
			Pill: PillMergeBlocked, Reason: e.MergeBlockReason, Since: fallback,
			Action: wire.CardAction{Kind: wire.CardActionMerge, Label: "Merge", Target: root.String()},
		}
		k := schema.PauseReason(e.MergeBlockKind)
		if k.RetriesRebase(e.PRNumber) {
			n.Action.Label = k.EpicVerbInfo(schema.VerbMergeAgain, e.PRNumber).Label
		}
		if k == schema.PauseDirtyTrunk || k == schema.PausePRDirtyTrunk {
			n.Reason = k.Label()
			n.Action = wire.CardAction{Kind: wire.CardActionStashMerge, Label: schema.VerbStashMerge.Label(), Target: root.String()}
			n.More = []wire.CardAction{{Kind: wire.CardActionMerge, Label: schema.VerbMergeAgain.Label(), Target: root.String()}}
		}
		return n, true
	case state == wire.EpicListAwaitingPR && removed.Removed:
		return needsYou{
			Since:  fallback,
			Action: wire.CardAction{Kind: wire.CardActionOpenEpic, Label: "Open epic", Target: root.String()},
		}, true
	case state == wire.EpicListAwaitingPR:
		return needsYou{
			Pill: PillAwaitingPR, Reason: "Ready for a pull request", Since: fallback,
			Action: wire.CardAction{Kind: wire.CardActionOpenEpic, Label: "Open epic", Target: root.String()},
		}, true
	case state == wire.EpicListCIFailing || state == wire.EpicListPRTextFailed:
		pill := PillCIFailing
		if state == wire.EpicListPRTextFailed {
			pill = PillPRTextFailed
		}
		return needsYou{
			Pill: pill, Reason: e.MergeBlockReason, Since: fallback,
			Action: wire.CardAction{Kind: wire.CardActionOpenEpic, Label: "Open epic", Target: root.String()},
		}, true
	case state == wire.EpicListPaused && StateOf(e) == StateCycle:
		return needsYou{
			Pill: PillDeadlocked, Reason: CycleReason(root, e), Since: fallback,
			Action: wire.CardAction{Kind: wire.CardActionOpenEpic, Label: "Open epic", Target: root.String()},
		}, true
	case state == wire.EpicListAwaitingMerge && removed.Removed:
		return needsYou{
			Since:  fallback,
			Action: wire.CardAction{Kind: wire.CardActionMerge, Label: "Merge", Target: root.String()},
		}, true
	case state == wire.EpicListAwaitingMerge && !s.AutoFFMerge(root.Project, e):
		off := root.Project
		if e.AutoMerge != nil {
			off = "this epic"
		}
		return needsYou{
			Pill: PillAwaitingMerge, Reason: "Auto-merge is off for " + off, Since: fallback,
			Action: wire.CardAction{Kind: wire.CardActionMerge, Label: "Merge", Target: root.String()},
		}, true
	}
	return needsYou{}, false
}

// ticketNeedsYou picks the oldest wait among e's asking, permission-blocked and
// paused tickets. A wait with no time of its own starts at fallback.
func (s *Epics) ticketNeedsYou(root queue.RootRef, e tickets.Epic, fallback time.Time) (needsYou, bool) {
	var waits []ticketWait
	for _, t := range e.Tickets {
		if n, ok := s.ticketWaitOf(root, e, t); ok {
			waits = append(waits, ticketWait{n, t})
		}
	}
	if len(waits) == 0 {
		return needsYou{}, false
	}
	for i := range waits {
		if waits[i].Since.IsZero() {
			waits[i].Since = fallback
		}
	}
	slices.SortStableFunc(waits, func(a, b ticketWait) int { return a.Since.Compare(b.Since) })
	n := waits[0].needsYou
	if more := len(waits) - 1; more > 0 {
		n.Reason += fmt.Sprintf(" (+%d more)", more)
	}
	return n, true
}

// ticketWaitOf says whether t is paused, asking or blocked on a permission. The
// wait's Since is zero when the log holds no time for it.
func (s *Epics) ticketWaitOf(root queue.RootRef, e tickets.Epic, t tickets.Ticket) (needsYou, bool) {
	addr := tickets.Address{Project: root.Project, Epic: root.Epic, ID: t.DisplayNumber()}
	status := e.RenderedStatus(t)
	label := t.DisplayNumber() + " " + t.Title
	switch {
	case IsPaused(e, t) && status != tickets.StatusDraft:
		evs := queue.ReadLogLenient(t)
		n := needsYou{
			Pill: PillPaused, Reason: label + ": " + ticketlog.PauseDetail(e, t),
			Action: wire.CardAction{Kind: wire.CardActionOpenTicket, Label: "Open ticket", Target: addr.String()},
		}
		if rounds := ticketlog.AllRounds(evs); len(rounds) > 0 {
			n.Since = rounds[len(rounds)-1].Question.TS
		}
		if open := ticketlog.OpenQuestion(evs); status == tickets.StatusPausedAnswer && open != nil {
			n.Pill, n.Reason = PillQuestion, label+": "+open.Summary
			n.Action = wire.CardAction{Kind: wire.CardActionAnswer, Label: "Answer", Target: addr.String()}
		} else if t.PauseReason == schema.PauseMockReview {
			n.Pill = t.PauseReason.Label()
			n.Action = wire.CardAction{Kind: wire.CardActionOpen, Label: "Review mocks", Target: root.String(), Link: mockReviewLink(root)}
		}
		return n, true
	case status == tickets.StatusClaimed:
		card, err := s.PermissionCard(addr)
		if err != nil || card == nil {
			return needsYou{}, false
		}
		return needsYou{
			Pill: PillPermission, Reason: label + " wants to run: " + cmp.Or(card.Description, card.Tool),
			Since:  permissionSince(queue.ReadLogLenient(t)),
			Action: wire.CardAction{Kind: wire.CardActionAnswer, Label: "Answer", Target: addr.String()},
		}, true
	}
	return needsYou{}, false
}

// mockReviewLink is the web app's hash link to an epic's mock review page.
func mockReviewLink(root queue.RootRef) string { return "#/e/" + root.String() + "/mock-review" }

// permissionSince is the time of the newest permission request in a ticket's log.
func permissionSince(evs []ticketlog.LogEvent) time.Time {
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Type == ticketlog.EventPausePermission {
			return evs[i].TS
		}
	}
	return time.Time{}
}
