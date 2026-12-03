package runs

import "github.com/elentok/gx/claudeauth"

// MarkLoginHold sets (nil clears) the Login hold of the run at address. A hold
// that stops waiting takes the slot back at once, even over the limit. It
// reports whether the hold changed.
func (r *Registry) MarkLoginHold(address string, hold *claudeauth.LoginHold) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.runs[address]
	if !ok || sameHold(t.LoginHold, hold) {
		return false
	}
	if hold != nil {
		// A copy, so the caller cannot change a tracked run's hold.
		own := *hold
		hold = &own
	}
	t.LoginHold = hold
	// A run that also waits for an answer stays released until the answer.
	retake := t.SlotReleased && t.WaitingSince.IsZero() && (hold == nil || hold.Working)
	if retake {
		t.SlotReleased = false
	}
	r.runs[address] = t
	r.save()
	return true
}

// LoginWaiting reports a run in a Login hold that is waiting. While the hold is
// Working the agent runs its "continue" turn and waits for nothing.
func (t TrackedRun) LoginWaiting() bool {
	return t.LoginHold != nil && !t.LoginHold.Working
}

func sameHold(a, b *claudeauth.LoginHold) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
