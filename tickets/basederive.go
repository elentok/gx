package tickets

import (
	"cmp"
	"slices"
	"strings"
)

// DeriveRootBase returns the branch the root epic's feature branch starts from;
// "" means trunk. t is the ticket being claimed, in epic.
//
// An explicit base: wins (the ticket's, else the epic's): a node ref gives its
// epic's feature branch while that node is unmerged and trunk once it merges,
// and anything that is not a node ref is a raw branch. Otherwise the base is
// the one commitful blocker's feature branch, or trunk when there is none. A
// whole-epic blocker of the epic is commitful when any of its tickets is.
// Two or more such blockers are ambiguous; see the leaf tickets for pausing
// on that. Under the on-merge release policy (onMerged) a blocker releases its
// dependents only once it has merged, so a derived base is always trunk; only
// an explicit base: can point elsewhere. Under on-done the blocker's branch is
// the base even once the blocker is done. A Slice of a split derives as under
// on-merge.
//
// A blocker epic with merged_at has merged whatever its branch says, so it is
// never the base: its branch may already be deleted. Branch ancestry (the
// server's retarget step) stays the fallback for an unstamped epic.
func DeriveRootBase(project string, epics []Epic, epic string, t Ticket, onMerged bool) (string, error) {
	g := newProjectGraph(project, epics, nil)
	var e Epic
	merged := map[string]bool{}
	for _, c := range epics {
		if c.Name == epic {
			e = c
		}
		merged[c.Name] = !c.MergedAt.IsZero()
	}
	if base := cmp.Or(t.Base, e.Base); base != "" {
		key, err := g.resolve(epic, base)
		if err != nil {
			return base, nil
		}
		if b := unmergedBranch(g, key); !merged[b] {
			return b, nil
		}
		return "", nil
	}
	if onMerged || g.slices.InSplit(epic) {
		return "", nil
	}
	var branches []string
	for _, ref := range qualifiedRefs(e.BlockedBy) {
		key, err := g.resolveBlocker(epic, ref)
		if err != nil || !slices.ContainsFunc(g.expand(key), func(k string) bool {
			return !g.tickets[k].Commitless && !g.tickets[k].IsCancelled()
		}) {
			continue
		}
		// on-done: a done blocker is released but its branch has not reached
		// trunk, so the dependent still bases on that branch.
		if b, _, _ := strings.Cut(key, "/"); !merged[b] && !slices.Contains(branches, b) {
			branches = append(branches, b)
		}
	}
	switch len(branches) {
	case 0:
		return "", nil
	case 1:
		return branches[0], nil
	}
	return "", &AmbiguousBaseError{Blockers: branches}
}

// HasExplicitBase reports whether t's base comes from a base: field (the
// ticket's or its epic's) rather than from its blockers.
func HasExplicitBase(epics []Epic, epic string, t Ticket) bool {
	if t.Base != "" {
		return true
	}
	for _, e := range epics {
		if e.Name == epic {
			return e.Base != ""
		}
	}
	return false
}

// AmbiguousBaseError means two or more unmerged commitful blockers could each
// be the base and the ticket names none with base:. Blockers are what the
// person has to choose between.
type AmbiguousBaseError struct{ Blockers []string }

func (e *AmbiguousBaseError) Error() string {
	return "ambiguous base: unmerged blockers " + strings.Join(e.Blockers, ", ")
}

// DeriveLeafBase returns the identifier of the sibling whose iteration branch
// the leaf t starts from; "" means the epic's feature branch tip, which is
// also where a commitless ticket reads. Only same-epic blockers count: an
// unmerged commitful one is the base, and two or more are ambiguous. An
// explicit base: on the ticket opts out of derivation.
func DeriveLeafBase(project string, epics []Epic, epic string, t Ticket) (string, error) {
	if t.Commitless || t.Base != "" {
		return "", nil
	}
	g := newProjectGraph(project, epics, nil)
	var siblings []string
	for _, ref := range t.BlockedBy {
		key, err := g.resolve(epic, ref)
		if err != nil || !strings.HasPrefix(key, epic+"/") || g.tickets[key].Commitless || !g.blocking(key) {
			continue
		}
		if id := g.tickets[key].Identifier; !slices.Contains(siblings, id) {
			siblings = append(siblings, id)
		}
	}
	switch len(siblings) {
	case 0:
		return "", nil
	case 1:
		return siblings[0], nil
	}
	return "", &AmbiguousBaseError{Blockers: siblings}
}

// unmergedBranch is the feature branch of the epic holding key, or "" once
// key (and its fork subtree) has merged.
func unmergedBranch(g *projectGraph, key string) string {
	if !g.blocking(key) {
		return ""
	}
	return key[:strings.Index(key, "/")]
}
