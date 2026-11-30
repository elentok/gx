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
}

func newRunOrder(e Epic) *runOrder {
	n := len(e.Tickets)
	r := &runOrder{
		e:        e,
		byKey:    make(map[string]int, n),
		parent:   make([]int, n),
		children: make([][]int, n),
		status:   make([]RenderedStatus, n),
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
			if r.heldByDraft(i) {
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
	return !slices.ContainsFunc(r.e.effectiveBlockedBy(r.e.Tickets[i]), func(token string) bool {
		j, ok := r.resolve(token)
		if !ok {
			return false
		}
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

// heldByDraft follows everything start waits for, looking for a draft. It never
// follows the waits of a started ticket. Nothing is cached between calls: a
// partial answer from inside a blocked_by cycle would be wrong.
func (r *runOrder) heldByDraft(start int) bool {
	visited := map[int]bool{start: true}
	queue := []int{start}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		switch r.status[i] {
		case StatusDraft:
			return true
		case StatusOpen, StatusBlocked:
			for _, j := range r.waits(i) {
				if !visited[j] {
					visited[j] = true
					queue = append(queue, j)
				}
			}
		}
	}
	return false
}

// waits is every ticket i still waits for: each unresolved blocker with its
// whole fork family, and an unfinished fork parent.
func (r *runOrder) waits(i int) []int {
	t := r.e.Tickets[i]
	var waits []int
	for _, token := range r.e.UnresolvedBlockers(t) {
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
