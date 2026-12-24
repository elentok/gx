// Package rebaseoffer decides whether an epic offers "Rebase on main". The
// wire and the action's refusal share it, so the two cannot diverge.
package rebaseoffer

import (
	"fmt"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

// Sources is where For reads an epic's surroundings.
type Sources struct {
	Projects *projects.Registry
	// Refs is merge.Merger.EpicRefs.
	Refs func(project string, epics []tickets.Epic, epic, repo string) (root tickets.Ticket, base, target string, err error)
	// Merging says whether root is merging into trunk now.
	Merging func(root string) bool
}

// For is Offer for root's epic e. The epic list calls it for every epic, so the
// refs are read only once a branch exists.
func For(src Sources) func(queue.RootRef, tickets.Epic) *rebaseprogress.RebaseOffer {
	return func(root queue.RootRef, e tickets.Epic) *rebaseprogress.RebaseOffer { return read(src, root, e) }
}

func read(src Sources, root queue.RootRef, e tickets.Epic) *rebaseprogress.RebaseOffer {
	if !e.MergedAt.IsZero() || e.RebaseState == tickets.RebaseStateFailed {
		return nil
	}
	_, repo, err := src.Projects.Of(root.Project)
	if err != nil || repo == "" || !git.RefExists(repo, "refs/heads/"+e.Branch()) {
		return nil
	}
	epics, err := src.Projects.Epics(root.Project)
	if err != nil {
		return nil
	}
	_, base, _, err := src.Refs(root.Project, epics, root.Epic, repo)
	if err != nil {
		return nil
	}
	return Offer(Input{Epic: e, Epics: epics, BranchExists: true, Base: base, Merging: src.Merging(root.String())})
}

// Input is what the decision reads about one epic.
type Input struct {
	Epic  tickets.Epic
	Epics []tickets.Epic
	// BranchExists says whether the epic has a feature branch.
	BranchExists bool
	// Base is the branch the epic starts from, "" when unknown.
	Base string
	// Merging says whether the epic is merging into trunk now.
	Merging bool
}

// Offer is nil when the action is not offered, has an empty reason when it is
// offered, and a reason when it is greyed.
func Offer(in Input) *rebaseprogress.RebaseOffer {
	// A failed rebase offers only its two exits.
	if !in.Epic.MergedAt.IsZero() || in.Epic.RebaseState == tickets.RebaseStateFailed || !in.BranchExists {
		return nil
	}
	switch base, unmerged := UnmergedBase(in.Epic.Name, in.Epics, in.Base); {
	case in.Epic.RebaseState != "":
		return &rebaseprogress.RebaseOffer{Reason: "A rebase is already running"}
	// The epic reads "Merging" from its pending merge ticket, before any trunk
	// merge runs.
	case in.Merging || epics.OnlyMergeTicketsRemain(in.Epic):
		return &rebaseprogress.RebaseOffer{Reason: "This epic is merging into trunk"}
	case unmerged:
		return &rebaseprogress.RebaseOffer{Reason: fmt.Sprintf("This epic is based on epic %s. Merge %s first", base, base)}
	}
	return &rebaseprogress.RebaseOffer{}
}

// UnmergedBase names the unmerged epic whose branch is base, the branch the
// epic name starts from.
func UnmergedBase(name string, epics []tickets.Epic, base string) (string, bool) {
	for _, o := range epics {
		if o.Name != name && o.MergedAt.IsZero() && base != "" && base == o.Branch() {
			return o.Name, true
		}
	}
	return "", false
}
