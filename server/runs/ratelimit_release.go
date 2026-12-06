package runs

// These are functions, not Registry methods: Registry sits at its method limit.

// ReleaseRateLimit asks the run loop to end the rate-limit hold of the run at
// address. It reports whether the request was taken: a run that is not held,
// or unknown, refuses it, so a request never ends a later hold.
func ReleaseRateLimit(r *Registry, address string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.runs[address]
	if !ok || !t.RateLimited {
		return false
	}
	t.rateLimitRelease = true
	r.runs[address] = t
	return true
}

// TakeRateLimitRelease returns the hook the run loop polls: it reports a
// pending release of the run at address and consumes it.
func TakeRateLimitRelease(r *Registry, address string) func() bool {
	return func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		t, ok := r.runs[address]
		if !ok || !t.rateLimitRelease {
			return false
		}
		t.rateLimitRelease = false
		r.runs[address] = t
		return true
	}
}
