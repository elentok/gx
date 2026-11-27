package holder

import "time"

// inputOwner is who owns a session's input, guarded by frameHub.mu.
type inputOwner struct {
	// owner is the attach whose keys and size count; nil means gx owns.
	owner *attachClient
	// batch is set while a gx batch is open; launchHold from a launch with
	// HoldInput until the first batch ends.
	batch, launchHold bool
	// handBack is the attach that owns when the hold ends: the owner a batch
	// took the input from, or a lone attach that came during the hold.
	handBack *attachClient
	// batchTimer releases a batch gx never ended; batchGen tells a stale timer
	// from the current one.
	batchTimer *time.Timer
	batchGen   int
}

// held reports whether gx holds the input. Take-overs are then ignored and a
// lone attach does not become the owner.
func (o *inputOwner) held() bool {
	return o.batch || o.launchHold
}

// batchTimeout is how long a batch holds the input after gx's last key in it
// before the holder releases it, for a gx that died mid-batch.
var batchTimeout = 15 * time.Second

// holdLaunch makes gx own the input from launch until the first batch ends.
func (f *frameHub) holdLaunch() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.launchHold = true
}

// beginBatch makes gx the owner until endBatch, remembering the owner to hand
// back to. A second begin only restarts the safety timer.
func (f *frameHub) beginBatch() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.batch {
		f.batch = true
		if f.owner != nil {
			f.handBack = f.owner
		}
		f.setOwnerLocked(nil)
	}
	f.armBatchLocked()
}

// gxKeyed restarts the batch's safety timer; gx wrote to the child.
func (f *frameHub) gxKeyed() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.batch {
		f.armBatchLocked()
	}
}

func (f *frameHub) armBatchLocked() {
	if f.batchTimer != nil {
		f.batchTimer.Stop()
	}
	f.batchGen++
	gen := f.batchGen
	f.batchTimer = time.AfterFunc(batchTimeout, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.batch && f.batchGen == gen {
			_ = f.endBatchLocked()
		}
	})
}

// endBatch returns the input to the attach it came from, which the pty then
// takes the size of. Gx keeps it when that attach left. The first end also
// ends the launch hold.
func (f *frameHub) endBatch() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.endBatchLocked()
}

func (f *frameHub) endBatchLocked() error {
	if f.batchTimer != nil {
		f.batchTimer.Stop()
		f.batchTimer = nil
	}
	f.batchGen++
	f.batch, f.launchHold = false, false
	c := f.handBack
	f.handBack = nil
	if c == nil {
		return nil
	}
	f.setOwnerLocked(c)
	return f.ownLocked(c)
}

// takeOver makes c the owner, so its keys reach the child and the pty takes
// its size. Focus and typing never call it.
func (f *frameHub) takeOver(c *attachClient) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.held() {
		return nil
	}
	f.setOwnerLocked(c)
	return f.ownLocked(c)
}

// isOwner reports whether c's keys reach the child.
func (f *frameHub) isOwner(c *attachClient) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owner == c
}

// gxOwns reports whether no attach owns the session.
func (f *frameHub) gxOwns() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owner == nil
}

// setOwnerLocked moves the owner, nil for gx, and tells every attach.
func (f *frameHub) setOwnerLocked(owner *attachClient) {
	if f.owner == owner {
		return
	}
	f.owner = owner
	for s := range f.subs {
		select {
		case s.ownerChanged <- struct{}{}:
		default:
		}
	}
}
