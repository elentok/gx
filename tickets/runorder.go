package tickets

import (
	"cmp"
	"slices"
	"time"
)

// RunOrder returns every ticket of e in the order an epic page lists them (see
// "Run order" in GLOSSARY.md): the fork tree walked parent first, with each set
// of siblings ordered among itself.
func (e Epic) RunOrder() []Ticket {
	r := newRunOrder(e)
	order := make([]Ticket, 0, len(e.Tickets))
	var walk func(level []int)
	walk = func(level []int) {
		for _, i := range r.sortLevel(level) {
			order = append(order, e.Tickets[i])
			walk(r.children[i])
		}
	}
	walk(r.roots)
	return order
}

// runOrder works on indexes into e.Tickets, because two files can carry the
// same ticket id.
type runOrder struct {
	e Epic
	// byKey resolves a ticket token the way byNumberAndSuffix does.
	byKey map[string]int
	// parent holds -1 for a ticket whose parent is not in the epic.
	parent   []int
	children [][]int
	roots    []int
	status   []RenderedStatus
	// reviewOpen says whether verify tickets rank after the ordinary ones.
	reviewOpen bool
	// blockers holds each ticket's effective blockers that exist in the epic, done
	// or not; waits only the unresolved ones, as families; held says a draft
	// holds it.
	blockers [][]int
	waits    [][]int
	held     []bool
}

func newRunOrder(e Epic) *runOrder {
	n := len(e.Tickets)
	// A cacheless epic would rebuild the lookups on every call below.
	if e.cache == nil {
		e.cache = &epicCache{}
	}
	r := &runOrder{
		e:        e,
		byKey:    make(map[string]int, n),
		parent:   make([]int, n),
		children: make([][]int, n),
		status:   make([]RenderedStatus, n),
		blockers: make([][]int, n),
		waits:    make([][]int, n),
		held:     make([]bool, n),
	}
	for i, t := range e.Tickets {
		r.byKey[ticketKey(t)] = i
		r.status[i] = e.RenderedStatus(t)
		r.reviewOpen = r.reviewOpen || t.IsCodeReview() && !t.IsTerminal()
	}
	parents := e.ForkParents()
	for i, t := range e.Tickets {
		p, ok := parents.Of(t)
		if !ok {
			r.parent[i] = -1
			r.roots = append(r.roots, i)
			continue
		}
		j := r.byKey[ticketKey(p)]
		r.parent[i] = j
		r.children[j] = append(r.children[j], i)
	}
	for i, t := range e.Tickets {
		effective := e.effectiveBlockedBy(t)
		for _, token := range effective {
			if j, ok := r.resolve(token); ok {
				r.blockers[i] = append(r.blockers[i], j)
			}
		}
		r.waits[i] = r.waitsOf(i, effective)
	}
	r.markHeld()
	return r
}

// sortLevel orders one set of siblings: started, then not started, then held by
// a draft.
func (r *runOrder) sortLevel(level []int) []int {
	var started, unstarted, held []int
	members := make(map[int]bool, len(level))
	for _, i := range level {
		members[i] = true
		switch r.status[i] {
		case StatusOpen, StatusBlocked, StatusDraft:
			if r.held[i] {
				held = append(held, i)
			} else {
				unstarted = append(unstarted, i)
			}
		default:
			started = append(started, i)
		}
	}
	slices.SortStableFunc(started, func(a, b int) int {
		x, y := r.e.Tickets[a], r.e.Tickets[b]
		return cmp.Or(lastStart(x).Compare(lastStart(y)), CompareIDs(x, y))
	})
	return slices.Concat(started, r.byBlockers(unstarted, members), r.byBlockers(held, members))
}

// lastStart is the zero time for a ticket that never started nor ended, which
// sorts it first.
func lastStart(t Ticket) time.Time {
	if t.ClaimedAt.IsZero() {
		return t.FinishedAt()
	}
	return t.ClaimedAt
}

// byBlockers orders one group of siblings so that each follows the siblings of
// its group it is blocked by.
func (r *runOrder) byBlockers(group []int, level map[int]bool) []int {
	slices.SortStableFunc(group, func(a, b int) int {
		return cmp.Or(cmp.Compare(r.class(a), r.class(b)), CompareIDs(r.e.Tickets[a], r.e.Tickets[b]))
	})
	unlisted := make(map[int]bool, len(group))
	for _, i := range group {
		unlisted[i] = true
	}
	listed := make([]int, 0, len(group))
	for len(group) > 0 {
		// Nesting can close a cycle between siblings; then the first one goes.
		next := max(0, slices.IndexFunc(group, func(i int) bool { return r.free(i, level, unlisted) }))
		listed = append(listed, group[next])
		delete(unlisted, group[next])
		group = slices.Delete(group, next, next+1)
	}
	return listed
}

// free reports whether no unlisted sibling blocks i. A blocker inside a
// sibling's forks counts as that sibling.
func (r *runOrder) free(i int, level, unlisted map[int]bool) bool {
	return !slices.ContainsFunc(r.blockers[i], func(j int) bool {
		for j >= 0 && !level[j] {
			j = r.parent[j]
		}
		return j != i && unlisted[j]
	})
}

// class ranks free siblings the way the scheduler claims them.
func (r *runOrder) class(i int) int {
	switch t := r.e.Tickets[i]; {
	case t.IsCodeReview():
		return 1
	case t.IsVerify() && r.reviewOpen:
		return 2
	}
	return 0
}

// markHeld sets held for every draft and every open or blocked ticket that waits
// on a held one, by passes until nothing changes. A started ticket is never held
// and its waits are not followed. Passes, not a graph walk, stay right inside a
// blocked_by cycle.
func (r *runOrder) markHeld() {
	for i, s := range r.status {
		r.held[i] = s == StatusDraft
	}
	for changed := true; changed; {
		changed = false
		for i, s := range r.status {
			if r.held[i] || s != StatusOpen && s != StatusBlocked {
				continue
			}
			if slices.ContainsFunc(r.waits[i], func(j int) bool { return r.held[j] }) {
				r.held[i] = true
				changed = true
			}
		}
	}
}

// waitsOf is every ticket i still waits for: each unresolved blocker with its
// whole fork family, and an unfinished fork parent.
func (r *runOrder) waitsOf(i int, effective []string) []int {
	t := r.e.Tickets[i]
	var waits []int
	for _, token := range r.e.unresolvedAmong(effective) {
		if j, ok := r.resolve(token); ok {
			waits = r.appendFamily(waits, j)
		}
	}
	if p := r.parent[i]; p >= 0 && !r.e.ParentDone(t) {
		waits = append(waits, p)
	}
	return waits
}

func (r *runOrder) appendFamily(family []int, i int) []int {
	family = append(family, i)
	for _, child := range r.children[i] {
		family = r.appendFamily(family, child)
	}
	return family
}

func (r *runOrder) resolve(token string) (int, bool) {
	i, ok := r.byKey[siblingKey(splitBlockedByToken(token))]
	return i, ok
}
