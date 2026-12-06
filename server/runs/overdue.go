package runs

import "time"

// MarkRateLimitWait marks the run at address as held and waiting to send
// "continue", in one step: no reader sees the new hold with the time of an
// earlier one. A restart re-derives the hold with MarkRateLimit, which keeps
// the saved time.
func (r *Registry) MarkRateLimitWait(address string, resetAt time.Time) {
	spend := holdNumbers(r, true)
	r.mu.Lock()
	defer r.mu.Unlock()
	if t, ok := r.runs[address]; ok {
		t.captureHold(true, spend)
		t.RateLimited, t.RateLimitReset = true, resetAt
		t.RateLimitResumedAt = time.Time{}
		r.runs[address] = t
		r.save()
	}
}

// MarkRateLimitResumed saves when the hold of the run at address stopped
// waiting to send "continue".
func (r *Registry) MarkRateLimitResumed(address string, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t, ok := r.runs[address]; ok {
		t.RateLimitResumedAt = at
		r.runs[address] = t
		r.save()
	}
}

// MarkStopIfCurrent marks t stopped for stop, but only while the registry still
// holds the session t was read with and that session is not waiting for a
// person. It reports true for a run already marked, so a failed stop is retried.
func (r *Registry) MarkStopIfCurrent(t TrackedRun, stop Stop) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.runs[t.Address]
	if !ok || cur.Session.ID != t.Session.ID || !cur.LaunchedAt.Equal(t.LaunchedAt) || !cur.WaitingSince.IsZero() {
		return false
	}
	r.stops.add(t.Address, stop)
	return true
}

// StopMarked reports whether the run at address is marked stopped, without
// claiming the mark as ClaimStop does.
func (r *Registry) StopMarked(address string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.stops[address]
	return ok
}
