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
	if closed(e, false) != Allowed {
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

// Code is why an epic may not be rebased onto main.
type Code int

// The codes are in the order the rules are tried.
const (
	Allowed Code = iota
	Merged
	Failed
	NoBranch
	Rebasing
	MergingTrunk
	BaseUnmerged
)

// Refusal is the first rule that refuses a rebase, with no display text.
type Refusal struct {
	Code Code
	// Base names the unmerged base epic of BaseUnmerged.
	Base string
}

// Check is the rule that refuses rebasing in's epic; again is "Try again",
// which takes an epic whose last rebase failed.
func Check(in Input, again bool) Refusal {
	if code := closed(in.Epic, again); code != Allowed {
		return Refusal{Code: code}
	}
	switch base, unmerged := unmergedBase(in.Epic.Name, in.Epics, in.Base); {
	case !in.BranchExists:
		return Refusal{Code: NoBranch}
	case in.Epic.IsRebasing() && !again:
		return Refusal{Code: Rebasing}
	// The epic reads "Merging" from its pending merge ticket, before any trunk
	// merge runs.
	case in.Merging || epics.OnlyMergeTicketsRemain(in.Epic):
		return Refusal{Code: MergingTrunk}
	case unmerged:
		return Refusal{Code: BaseUnmerged, Base: base}
	}
	return Refusal{}
}

// closed is the part of Check that needs only the epic, so the epic list can
// skip reading the project and refs.
func closed(e tickets.Epic, again bool) Code {
	switch {
	case !e.MergedAt.IsZero():
		return Merged
	case e.RebaseFailed() && !again:
		return Failed
	}
	return Allowed
}

// Offer is nil when the action is not offered, has an empty reason when it is
// offered, and a reason when it is greyed.
func Offer(in Input) *rebaseprogress.RebaseOffer {
	switch r := Check(in, false); r.Code {
	case Allowed:
		return &rebaseprogress.RebaseOffer{}
	case Rebasing:
		return &rebaseprogress.RebaseOffer{Reason: "A rebase is already running"}
	case MergingTrunk:
		return &rebaseprogress.RebaseOffer{Reason: "This epic is merging into trunk"}
	case BaseUnmerged:
		return &rebaseprogress.RebaseOffer{Reason: fmt.Sprintf("This epic is based on epic %s. Merge %s first", r.Base, r.Base)}
	}
	// A failed rebase offers only its two exits.
	return nil
}

// unmergedBase names the unmerged epic whose branch is base, the branch the
// epic name starts from.
func unmergedBase(name string, epics []tickets.Epic, base string) (string, bool) {
	for _, o := range epics {
		if o.Name != name && o.MergedAt.IsZero() && base != "" && base == o.Branch() {
			return o.Name, true
		}
	}
	return "", false
}
