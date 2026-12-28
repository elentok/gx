package prstate

import (
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// Actions are the PR buttons of an unmerged loop epic in state. Create PR is
// only for the pr delivery's Awaiting PR; a merge project never has it. Attach
// PR is for the detail page only, in any state, as the PR is opened by hand.
func Actions(root queue.RootRef, e tickets.Epic, state wire.EpicListState, delivery string, info *wire.PRInfo, detail bool) []wire.CardAction {
	if !root.Mergeable() || !e.MergedAt.IsZero() {
		return nil
	}
	target := root.String()
	var out []wire.CardAction
	switch {
	case info == nil && delivery == DeliveryPR && state == wire.EpicListAwaitingPR:
		out = append(out, wire.CardAction{Kind: wire.CardActionCreatePR, Label: "Create PR", Target: target})
	case state == wire.EpicListCIFailing || state == wire.EpicListPRTextFailed:
		out = append(out, wire.CardAction{Kind: wire.CardActionTryAgain, Label: "Try again", Target: target})
	}
	neverPR := e.IsMap || e.IsBacklog || e.IsInitiative || e.Status == string(schema.StatusDraft)
	if detail && info == nil && delivery == DeliveryPR && !neverPR {
		out = append(out, wire.CardAction{Kind: wire.CardActionAttachPR, Label: "Attach PR", Target: target})
	}
	if info != nil {
		out = append(out, wire.CardAction{Kind: wire.CardActionMarkMerged, Label: "Mark as merged", Target: target})
		// The detail page has its own PR button in the PR card.
		if info.URL != "" && !detail {
			out = append(out, wire.CardAction{Kind: wire.CardActionOpenPR, Label: "Open on GitHub", Target: target, Link: info.URL})
		}
	}
	return out
}
