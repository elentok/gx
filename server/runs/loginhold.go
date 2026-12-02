package runs

import "github.com/elentok/gx/claudeauth"

// MarkLoginHold sets (nil clears) the Login hold of the run at address. It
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
	r.runs[address] = t
	return true
}

func sameHold(a, b *claudeauth.LoginHold) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
