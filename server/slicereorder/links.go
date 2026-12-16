package slicereorder

import (
	"errors"
	"slices"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
)

// judgeLinks refuses an order that breaks a needs link, the queue order, a
// ticket's base: or the epic blocker graph. The first that applies wins.
func (r *Reorderer) judgeLinks(st *state, next []string) *wire.QueueResult {
	pos := map[string]int{}
	for i, e := range next {
		pos[e] = i
	}
	for _, entry := range st.list {
		for _, need := range entry.Needs {
			if j, ok := pos[need]; ok && j > pos[entry.Epic] {
				res := refuse(ops.ReasonSliceReorderNeeds, entry.Epic+" needs "+need+", which would come after it")
				return &res
			}
		}
	}
	if res := r.judgeQueue(st, next); res != nil {
		return res
	}
	if res := st.judgeBases(next, pos); res != nil {
		return res
	}
	return st.judgeCycle(next)
}

// judgeQueue refuses an order in which a queued Slice follows one that is not
// queued, merged or finished. Settled is the rule the queue verbs use.
func (r *Reorderer) judgeQueue(st *state, next []string) *wire.QueueResult {
	items := r.Queue.List()
	o := r.Queue.SliceOrderOf(st.project)
	for i := 1; i < len(next); i++ {
		if o.Queued(items, st.project, next[i]) && !o.Settled(items, st.project, next[i-1]) {
			res := refuse(ops.ReasonSliceReorderQueue, st.project+":"+next[i]+" is queued and would follow "+next[i-1]+", which is not queued, merged or finished")
			return &res
		}
	}
	return nil
}

// judgeBases refuses an order after which a ticket's base: names a ticket of a
// later Slice.
func (st *state) judgeBases(next []string, pos map[string]int) *wire.QueueResult {
	for _, name := range next {
		for _, t := range st.live[name].Tickets {
			if t.Base == "" {
				continue
			}
			target, err := tickets.DeriveRootBase(st.project, st.all, name, t, false)
			if j, ok := pos[target]; err == nil && ok && j > pos[name] {
				res := refuse(ops.ReasonSliceReorderBase, name+"/"+t.Identifier+" has base "+t.Base+", a ticket of "+target+", which would come after "+name)
				return &res
			}
		}
	}
	return nil
}

// judgeCycle sets every new blocked_by list in memory at once and refuses a
// blocker cycle that the stored lists do not already have.
func (st *state) judgeCycle(next []string) *wire.QueueResult {
	listed := map[string]bool{}
	for _, e := range next {
		listed[e] = true
	}
	want := map[string][]string{}
	for i, epic := range next {
		if e, live := st.live[epic]; live {
			want[epic] = chain(st.project, e.BlockedBy, listed, prev(next, i))
		}
	}
	moved := slices.Clone(st.all)
	for i := range moved {
		if w, ok := want[moved[i].Name]; ok {
			moved[i].BlockedBy = w
		}
	}
	old := cycles(tickets.ValidateRefs(st.project, st.all, st.archived))
	for _, c := range cycles(tickets.ValidateRefs(st.project, moved, st.archived)) {
		if !slices.ContainsFunc(old, func(o *tickets.BlockedByCycleError) bool { return o.Error() == c.Error() }) {
			res := refuse(wire.ReasonBlockedByCycle, c.Error())
			return &res
		}
	}
	return nil
}

func cycles(errs []error) []*tickets.BlockedByCycleError {
	var out []*tickets.BlockedByCycleError
	for _, err := range errs {
		var c *tickets.BlockedByCycleError
		if errors.As(err, &c) {
			out = append(out, c)
		}
	}
	return out
}
