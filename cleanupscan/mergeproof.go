package cleanupscan

import (
	"maps"
	"slices"

	"github.com/elentok/gx/git/history"
)

// comparison is one branch tip against one baseline.
type comparison struct {
	branch, tip, baseline string
}

// proveByPatches returns the branches that are already in one of their
// baselines, by ancestry of an epic branch or by patch ids.
func proveByPatches(dir string, facts *mergeFacts, pending []unmerged) (map[string]bool, error) {
	comparisons := []comparison{}
	pairs := []commitPair{}
	for _, u := range pending {
		for _, baseline := range u.baselines {
			comparisons = append(comparisons, comparison{u.branch, u.tip, baseline})
			pairs = append(pairs, commitPair{u.tip, baseline})
		}
	}
	bases := facts.mergeBases(dir, pairs)
	graph, err := readGraph(dir, comparisons, bases)
	if err != nil {
		return nil, err
	}
	patchIDs, err := facts.commitPatchIDs(dir, graph.plainCommits())
	if err != nil {
		return nil, err
	}
	graph.index(patchIDs)

	proven := map[string]bool{}
	squashes := []comparison{}
	held := []heldComparison{}
	for _, c := range comparisons {
		base := bases[commitPair{c.tip, c.baseline}]
		switch {
		case base == "": // No common history: nothing to compare against.
		case base == c.tip:
			proven[c.branch] = true
		default:
			switch graph.commitByCommit(c.tip, c.baseline) {
			case allApplied:
				switch merges := graph.merges(c.tip, c.baseline); {
				case len(merges) == 0:
					proven[c.branch] = true
				case slices.ContainsFunc(merges, isOctopus):
					squashes = append(squashes, c)
				default:
					held = append(held, heldComparison{c, merges})
				}
			case someMissing:
				squashes = append(squashes, c)
			case hasEmptyCommit:
			}
		}
	}

	blocked, err := blockedByMerges(dir, held, proven)
	if err != nil {
		return nil, err
	}
	squashes = append(squashes, blocked...)

	squashes = slices.DeleteFunc(squashes, func(c comparison) bool { return proven[c.branch] })
	squashPairs := []commitPair{}
	for _, c := range squashes {
		squashPairs = append(squashPairs, commitPair{bases[commitPair{c.tip, c.baseline}], c.tip})
	}
	squashIDs, err := facts.squashPatchIDs(dir, squashPairs)
	if err != nil {
		return nil, err
	}
	for i, c := range squashes {
		if graph.squashed(squashIDs[squashPairs[i]], squashPairs[i].a, c.baseline) {
			proven[c.branch] = true
		}
	}
	return proven, nil
}

// heldComparison has every commit applied, but merges whose own content is
// still unknown.
type heldComparison struct {
	comparison
	merges []history.GraphCommit
}

func isOctopus(c history.GraphCommit) bool { return len(c.Parents) > 2 }

// blockedByMerges asks git once about the merges of all held comparisons. It
// marks the clean ones as proven and returns the others. The answers are not
// cached: they depend on the repo's merge settings, not only on the commit.
func blockedByMerges(dir string, held []heldComparison, proven map[string]bool) ([]comparison, error) {
	held = slices.DeleteFunc(held, func(h heldComparison) bool { return proven[h.branch] })
	ids := map[string]bool{}
	for _, h := range held {
		for _, m := range h.merges {
			ids[m.ID] = true
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	own, err := history.MergesWithOwnChange(dir, slices.Collect(maps.Keys(ids)))
	if err != nil {
		return nil, err
	}
	blocked := []comparison{}
	for _, h := range held {
		if slices.ContainsFunc(h.merges, func(m history.GraphCommit) bool { return own[m.ID] }) {
			blocked = append(blocked, h.comparison)
		} else {
			proven[h.branch] = true
		}
	}
	return blocked, nil
}

// commitGraph holds the commits above the oldest merge base of a check.
type commitGraph struct {
	commits  []history.GraphCommit
	position map[string]int
	patchIDs map[string]string
	// byPatch maps a patch id to the positions of the commits that have it.
	byPatch map[string][]int
	reached map[string][]bool
}

func readGraph(dir string, comparisons []comparison, bases map[commitPair]string) (*commitGraph, error) {
	found := map[string]bool{}
	for _, base := range bases {
		if base != "" {
			found[base] = true
		}
	}
	oldest := ""
	if len(found) > 0 {
		var err error
		oldest, err = history.OctopusMergeBase(dir, slices.Collect(maps.Keys(found)))
		if err != nil {
			return nil, err
		}
	}
	tips := []string{}
	for _, c := range comparisons {
		tips = append(tips, c.tip, c.baseline)
	}
	commits, err := history.CommitGraph(dir, tips, oldest)
	if err != nil {
		return nil, err
	}
	g := &commitGraph{commits: commits, position: map[string]int{}, reached: map[string][]bool{}}
	for i, c := range commits {
		g.position[c.ID] = i
	}
	return g, nil
}

// plainCommits lists the commits that are not merges. Merge commits have no
// patch of their own to look for, as in `git cherry`.
func (g *commitGraph) plainCommits() []string {
	ids := []string{}
	for _, c := range g.commits {
		if len(c.Parents) < 2 {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

func (g *commitGraph) index(patchIDs map[string]string) {
	g.patchIDs = patchIDs
	g.byPatch = map[string][]int{}
	for i, c := range g.commits {
		if id := patchIDs[c.ID]; id != "" {
			g.byPatch[id] = append(g.byPatch[id], i)
		}
	}
}

// reach marks the commits of the graph that tip reaches. A tip below the graph
// reaches none of them.
func (g *commitGraph) reach(tip string) []bool {
	if seen, ok := g.reached[tip]; ok {
		return seen
	}
	seen := make([]bool, len(g.commits))
	stack := []string{tip}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if i, ok := g.position[id]; ok && !seen[i] {
			seen[i] = true
			stack = append(stack, g.commits[i].Parents...)
		}
	}
	g.reached[tip] = seen
	return seen
}

type applied int

const (
	allApplied applied = iota
	someMissing
	// hasEmptyCommit stops both patch-id proofs: an empty commit has no patch to
	// find on the baseline.
	hasEmptyCommit
)

// commitByCommit looks for every commit of tip that baseline lacks among the
// commits of baseline that tip lacks.
func (g *commitGraph) commitByCommit(tip, baseline string) applied {
	onTip, onBaseline := g.reach(tip), g.reach(baseline)
	result := allApplied
	for i, c := range g.commits {
		if !onTip[i] || onBaseline[i] || len(c.Parents) > 1 {
			continue
		}
		id := g.patchIDs[c.ID]
		if id == "" {
			return hasEmptyCommit
		}
		if !slices.ContainsFunc(g.byPatch[id], func(j int) bool { return onBaseline[j] && !onTip[j] }) {
			result = someMissing
		}
	}
	return result
}

// merges lists the merge commits of tip that baseline lacks.
func (g *commitGraph) merges(tip, baseline string) []history.GraphCommit {
	onTip, onBaseline := g.reach(tip), g.reach(baseline)
	found := []history.GraphCommit{}
	for i, c := range g.commits {
		if onTip[i] && !onBaseline[i] && len(c.Parents) > 1 {
			found = append(found, c)
		}
	}
	return found
}

// squashed reports whether one commit of base..baseline has the patch id of the
// whole branch.
func (g *commitGraph) squashed(patchID, base, baseline string) bool {
	beforeBase, onBaseline := g.reach(base), g.reach(baseline)
	return slices.ContainsFunc(g.byPatch[patchID], func(i int) bool { return onBaseline[i] && !beforeBase[i] })
}
