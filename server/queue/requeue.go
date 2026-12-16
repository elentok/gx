package queue

import (
	"github.com/elentok/gx/server/wire"
)

// RequeueRefusal is the Slice order refusal a RequeueRemoved of root would get,
// or nil. A root that is not removed is never refused: RequeueRemoved does
// nothing for it. Callers check it before they change anything.
func RequeueRefusal(q *Queue, root RootRef) *wire.QueueResult {
	q.mu.Lock()
	removed := q.removed[root.String()]
	items := append([]wire.QueueItem{}, q.items...)
	q.mu.Unlock()
	if !removed {
		return nil
	}
	return q.sliceOrderRefusal(items, append(items, NewItem(root.String(), "")))
}

// RequeueAround runs act between the requeue refusal check and RequeueRemoved
// of root, for a Person's write that brings a removed epic back. A refusal
// skips act. A refused or failed act requeues nothing. When person is false or
// q is nil, act runs alone. The act result is returned as it came.
func RequeueAround(q *Queue, root RootRef, person bool, act func() (wire.QueueResult, error)) (wire.QueueResult, error) {
	if !person || q == nil {
		return act()
	}
	if r := RequeueRefusal(q, root); r != nil {
		return *r, nil
	}
	res, err := act()
	if err != nil || res.Refused {
		return res, err
	}
	if _, err := RequeueRemoved(q, root); err != nil {
		return wire.QueueResult{}, err
	}
	return res, nil
}

// RequeueRemoved gives a root a person removed an epic entry at the end of the
// queue, and un-holds it, as a queue add does. It skips the open-ticket refusal,
// because the epic may have only a paused ticket left. A root that is not
// removed is left alone. Never call it while holding LockClaims.
func RequeueRemoved(q *Queue, root RootRef) (wire.QueueResult, error) {
	unlockClaims := q.LockClaims()
	addr := root.String()
	res, err := q.Write(addr, func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
		if !q.removed[addr] {
			r := Refusal(wire.ReasonAlreadyQueued, addr+" is not removed")
			return nil, &r
		}
		next := append(items[:len(items):len(items)], NewItem(addr, ""))
		if r := q.sliceOrderRefusal(items, next); r != nil {
			return nil, r
		}
		return next, nil
	})
	unlockClaims()
	if err == nil && !res.Refused {
		q.clearHoldOf(addr)
	}
	return res, err
}
