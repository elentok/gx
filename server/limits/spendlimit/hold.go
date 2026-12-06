package spendlimit

import (
	"time"

	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// HoldOn is whether the spend hold is on at now: a stored limit that is reached
// and not yet past its reset time. It reuses the marks Block sets, so the
// comparison lives in one place. The block is a copy, nil when the hold is off.
func (s *Store) HoldOn(now time.Time) (*wire.SpendLimit, bool) {
	b := s.Block(now, 0)
	if b == nil || !b.Reached || b.Waiting {
		return nil, false
	}
	return b, true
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
