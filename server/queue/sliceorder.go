package queue

import (
	"maps"
	"slices"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/sliceorder"
	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// SliceOrder answers the queue order of the Slices of one project's split
// Designs: queued first to last, removed last to first.
type SliceOrder struct {
	ix       *sliceslist.Index
	live     map[string]tickets.Epic
	archived map[string]bool
}

// SliceOrderOf reads the project's Slices. Reads that fail leave the rule with
// nothing to enforce.
func (q *Queue) SliceOrderOf(project string) *SliceOrder {
	live, _ := q.projects.Epics(project)
	var archived []tickets.Epic
	if dir, err := q.projects.Dir(project); err == nil {
		archived, _ = tickets.LoadArchivedMeta(dir)
	}
	o := &SliceOrder{ix: tickets.SliceIndex(live, archived), live: map[string]tickets.Epic{}, archived: map[string]bool{}}
	for _, e := range live {
		o.live[e.Name] = e
	}
	for _, e := range archived {
		o.archived[e.Name] = true
	}
	return o
}

// queuedEpics is the epics of project that have an entry in items.
func queuedEpics(items []wire.QueueItem, project string) map[string]bool {
	set := map[string]bool{}
	for _, it := range items {
		if a, err := tickets.ParseQueuedAddress(it.Address); err == nil && a.Project == project {
			set[a.Epic] = true
		}
	}
	return set
}

// position is epic's place in its split Design's list, or ok=false when epic is
// not a Slice of a split.
func (o *SliceOrder) position(epic string) (list []sliceslist.Entry, i int, ok bool) {
	if !o.ix.InSplit(epic) {
		return nil, 0, false
	}
	c, _ := o.ix.DesignOf(epic)
	list = o.ix.All(c.Design)
	i = slices.IndexFunc(list, func(e sliceslist.Entry) bool { return e.Epic == epic })
	return list, i, i >= 0
}

// Previous is the Slice before epic and its listed branch, "" for the first
// Slice and for an epic that is not a Slice.
func (o *SliceOrder) Previous(epic string) (prev, branch string) {
	list, i, ok := o.position(epic)
	if !ok || i == 0 {
		return "", ""
	}
	prev, branch = list[i-1].Epic, list[i-1].Branch
	if branch == "" {
		branch = prev
		if e, live := o.live[prev]; live {
			branch = e.Branch()
		}
	}
	return prev, branch
}

// MustQueueFirst is the Slice that has to be queued before epic can be, or "".
// It is the Slice before epic, unless that one is queued in items, merged or
// finished. A Slice found nowhere blocks nothing.
func (o *SliceOrder) MustQueueFirst(items []wire.QueueItem, project, epic string) string {
	list, i, ok := o.position(epic)
	if !ok || i == 0 {
		return ""
	}
	prev := list[i-1].Epic
	if o.Settled(items, project, prev) {
		return ""
	}
	return prev
}

// Queued reports whether the epic, or any ticket of it, has an entry in items.
func (o *SliceOrder) Queued(items []wire.QueueItem, project, epic string) bool {
	return queuedEpics(items, project)[epic]
}

// Settled reports whether prev is queued in items, merged or finished: what a
// Slice that follows it needs. A Slice found nowhere counts as settled.
func (o *SliceOrder) Settled(items []wire.QueueItem, project, prev string) bool {
	if queuedEpics(items, project)[prev] || o.archived[prev] {
		return true
	}
	e, live := o.live[prev]
	return !live || !e.MergedAt.IsZero() || e.AllDone()
}

// MustRemoveFirst is the last queued Slice after epic, which has to leave the
// queue before epic can, or "".
func (o *SliceOrder) MustRemoveFirst(items []wire.QueueItem, project, epic string) string {
	list, i, ok := o.position(epic)
	if !ok {
		return ""
	}
	queued := queuedEpics(items, project)
	for j := len(list) - 1; j > i; j-- {
		if queued[list[j].Epic] {
			return list[j].Epic
		}
	}
	return ""
}

// sliceOrderRefusal judges the change from before to after: a Slice that gains
// its first entry must have its predecessor queued, merged or finished, and a
// Slice that loses its last entry must have no later Slice queued. Only a
// change is checked, so a queue that already has a gap still accepts moves.
func (q *Queue) sliceOrderRefusal(before, after []wire.QueueItem) *wire.QueueResult {
	roots := map[string]RootRef{}
	for _, items := range [][]wire.QueueItem{before, after} {
		for _, it := range items {
			if a, err := tickets.ParseQueuedAddress(it.Address); err == nil {
				roots[RootOf(a).String()] = RootOf(a)
			}
		}
	}
	orders := map[string]*SliceOrder{}
	for _, key := range slices.Sorted(maps.Keys(roots)) {
		root := roots[key]
		was, now := queuedEpics(before, root.Project)[root.Epic], queuedEpics(after, root.Project)[root.Epic]
		if was == now {
			continue
		}
		o := orders[root.Project]
		if o == nil {
			o = q.SliceOrderOf(root.Project)
			orders[root.Project] = o
		}
		if now {
			if prev := o.MustQueueFirst(after, root.Project, root.Epic); prev != "" {
				r := Refusal(sliceorder.ReasonSliceOrder, root.String()+" cannot be queued before "+root.Project+":"+prev+": queue that Slice first")
				return &r
			}
		} else if later := o.MustRemoveFirst(after, root.Project, root.Epic); later != "" {
			r := Refusal(sliceorder.ReasonSliceQueuedLater, root.String()+" cannot leave the queue while "+root.Project+":"+later+" is queued: remove that Slice first")
			return &r
		}
	}
	return nil
}
