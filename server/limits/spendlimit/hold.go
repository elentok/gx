package spendlimit

import (
	"encoding/json"
	"time"

	"github.com/elentok/gx/fsutil"
	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// HoldOn is whether the spend hold is on at now: a stored limit that is reached
// and not yet past its reset time. It reuses the marks Block sets, so the
// comparison lives in one place, and an override that covers it turns the hold
// off. The block is a copy, nil when the hold is off.
func (s *Store) HoldOn(now time.Time) (*wire.SpendLimit, bool) {
	b := s.Block(now, 0)
	if b == nil || !b.Reached || b.Waiting || b.Overridden {
		return nil, false
	}
	return b, true
}

// Lift saves an override for the hold when it is on. lifted is whether it did;
// until is the block's reset time, zero when it has none.
func (s *Store) Lift(now time.Time) (lifted bool, until time.Time, err error) {
	// One lock section for the read and the write: a refresh Apply in between
	// would leave an override carrying the old limit or period key.
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.blockLocked(now, 0)
	if b == nil || !b.Reached || b.Waiting || b.Overridden {
		return false, time.Time{}, nil
	}
	next := s.state
	next.Override = &override{Limit: b.Limit, Key: b.PeriodKey}
	data, err := json.Marshal(next)
	if err == nil {
		err = fsutil.WriteFilePrivateAtomic(s.path, data)
	}
	if err != nil {
		return false, time.Time{}, err
	}
	s.state = next
	if b.ResetsAt != 0 {
		until = time.Unix(b.ResetsAt, 0)
	}
	return true, until, nil
}

// HoldVerdict is the whole verdict phrase of the spend hold. The 100% is fixed
// text, also when the printed percent is higher.
func HoldVerdict(prefix string, b *wire.SpendLimit) string {
	v := prefix + "100% of the spend limit"
	if b.ResetsAt != 0 {
		v += ", resets " + time.Unix(b.ResetsAt, 0).UTC().Format(time.RFC3339)
	}
	return v
}
