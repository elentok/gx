package runs

import "github.com/elentok/gx/server/wire/spendlimit"

// These are functions, not Registry methods: Registry sits at its method limit.

// SetSpendLimitSource sets where a new hold reads the stored Spend limit. Call
// it before runs are marked.
func SetSpendLimitSource(r *Registry, source func() *spendlimit.SpendLimit) { r.spendNow = source }

// HoldSpend is the Spend limit stored when the hold began, nil when there was
// none.
func (t TrackedRun) HoldSpend() *spendlimit.SpendLimit { return t.holdSpend }

// holdNumbers reads the stored limit for a new hold, before the registry lock.
func holdNumbers(r *Registry, limited bool) *spendlimit.SpendLimit {
	if !limited || r.spendNow == nil {
		return nil
	}
	return r.spendNow()
}

// captureHold keeps the numbers of the first mark of a hold: a repeat keeps
// them, and clearing the mark drops them.
func (t *TrackedRun) captureHold(limited bool, spend *spendlimit.SpendLimit) {
	switch {
	case !limited:
		t.holdSpend = nil
	case !t.RateLimited:
		t.holdSpend = spend
	}
}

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
