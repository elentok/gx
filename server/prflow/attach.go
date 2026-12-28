package prflow

import (
	"fmt"

	"github.com/elentok/gx/git/pr"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// AttachHost is what Attach PR needs beyond Create PR.
type AttachHost interface {
	CreateHost
	// CancelPRText cancels root's unfinished pr-text tickets and stops their agents.
	CancelPRText(root queue.RootRef)
}

// Attach links a PR a person opened by hand to an unmerged epic. A refusal
// writes nothing.
func Attach(h AttachHost, req wire.QueueRequest) (wire.QueueResult, error) {
	project, epic, ok := tickets.ParseEpicAddress(req.Address)
	if !ok {
		return queue.Refusal(wire.ReasonInvalidAddress, req.Address+" is not an epic address (want project:epic)"), nil
	}
	root := queue.RootRef{Project: project, Epic: epic}
	e, ok := h.Epic(project, epic)
	// A draft may hold no tickets, so this comes before the unknown epic.
	if ok && !e.IsInitiative && e.Status == string(schema.StatusDraft) {
		return queue.Refusal(wire.ReasonEpicDraft, root.String()+" is a draft"), nil
	}
	if refused := epicRefusal(root, e, ok); refused != nil {
		return *refused, nil
	}
	if !h.DeliveryIsPR(project) {
		return queue.Refusal(wire.ReasonMergeProject, "This project merges locally. Switch its delivery to open PRs to attach a PR."), nil
	}
	if shown := wire.EpicState(req.State); shown != "" {
		if now := h.EpicState(root, e); shown != now {
			return queue.Refusal(wire.ReasonStale, fmt.Sprintf("%s is %s now, the page showed %s", root, now, shown)), nil
		}
	}
	for _, t := range e.Tickets {
		if OpenOrClaimed(t, schema.TypeMerge) {
			return queue.Refusal(wire.ReasonMergeTicketOpen, "Wait for the merge to finish"), nil
		}
	}
	found, refused := findAttachable(h, root, e.Branch())
	if refused != nil {
		return *refused, nil
	}
	if found.State == "MERGED" {
		if !req.Confirm {
			return queue.Refusal(wire.ReasonConfirmNeeded, "This PR is already merged. Mark the epic merged?"), nil
		}
		setReason(h, root, "")
		// Before PRMerged, so the text agent never runs on a merged epic.
		h.CancelPRText(root)
		h.PRMerged(root, *found)
		return wire.QueueResult{State: string(OutcomeMerged)}, nil
	}
	if err := adopt(h, h.EpicDir(project, epic), root, *found); err != nil {
		return wire.QueueResult{}, err
	}
	h.CancelPRText(root)
	// Publish before answering; a failed re-read waits for the next event.
	_ = h.Changed(root)
	return wire.QueueResult{State: string(OutcomeAdopted)}, nil
}

// epicRefusal is why the epic itself cannot take a PR, whether created or
// attached; nil when it can.
func epicRefusal(root queue.RootRef, e tickets.Epic, found bool) *wire.QueueResult {
	refuse := func(reason, message string) *wire.QueueResult {
		r := queue.Refusal(reason, message)
		return &r
	}
	switch {
	// An Initiative may hold no tickets, so this comes before the unknown epic.
	case found && e.IsInitiative:
		return refuse(wire.ReasonInitiativeEpic, root.String()+" is an Initiative; it never opens a PR")
	case !found || len(e.Tickets) == 0:
		return refuse(wire.ReasonUnknownTicket, "no epic "+root.String())
	case e.IsMap:
		return refuse(wire.ReasonMapEpic, root.String()+" is a map epic; its tickets are resolved by hand")
	case e.IsBacklog:
		return refuse(wire.ReasonBacklogEpic, root.String()+" is a backlog; it never opens a PR")
	case !root.Mergeable():
		return refuse(wire.ReasonOneOffsEpic, root.String()+" is the one-offs inbox; it never opens a PR")
	case !e.MergedAt.IsZero():
		return refuse(wire.ReasonAlreadyMerged, root.String()+" is already merged")
	case e.PRNumber != 0:
		return refuse(wire.ReasonHasPR, fmt.Sprintf("%s already has PR #%d", root, e.PRNumber))
	}
	return nil
}

// findAttachable is the open or merged PR on branch whose base the epic accepts.
func findAttachable(h AttachHost, root queue.RootRef, branch string) (*pr.HeadPR, *wire.QueueResult) {
	refuse := func(reason, message string) (*pr.HeadPR, *wire.QueueResult) {
		r := queue.Refusal(reason, message)
		return nil, &r
	}
	repoDir, ok := h.RepoDir(root.Project)
	if !ok {
		return refuse(wire.ReasonPROpenFailed, "project "+root.Project+" has no repo")
	}
	r := pr.Runner{Env: h.Env(), Dir: repoDir}
	repo, err := r.Preflight()
	if err != nil {
		return refuse(wire.ReasonPROpenFailed, err.Error())
	}
	found, err := r.FindByHead(repo, branch)
	switch {
	case err != nil:
		return refuse(wire.ReasonPROpenFailed, err.Error())
	case found == nil:
		return refuse(wire.ReasonNoPR, "no PR found for branch "+branch+": push it and open the PR on GitHub, then try again")
	case found.State == "CLOSED":
		return refuse(wire.ReasonPRClosed, fmt.Sprintf("PR #%d is closed; reopen it on GitHub, then try again", found.Number))
	}
	trunk, err := h.Trunk(root.Project, repoDir)
	if err != nil {
		return refuse(wire.ReasonPROpenFailed, err.Error())
	}
	allowed := fmt.Sprintf("%q", trunk)
	_, prevBranch := h.Queue().SliceOrderOf(root.Project).Previous(root.Epic)
	if prevBranch != "" {
		allowed += fmt.Sprintf(" or %q", prevBranch)
	}
	if found.BaseRef != trunk && (prevBranch == "" || found.BaseRef != prevBranch) {
		return refuse(wire.ReasonWrongBase, fmt.Sprintf("PR #%d targets %q; attach needs a PR into %s", found.Number, found.BaseRef, allowed))
	}
	return found, nil
}
