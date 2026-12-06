package spendlimit

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/elentok/gx/fsutil"
	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// storeFile keeps the last Spend limit, beside the Claude limits file.
const storeFile = "claude-spend-limit.json"

// saved is the file: the limit, and what the new-period rule remembers. A clear
// drops Limit and keeps the rest, so a limit that returns is judged by the same
// rule.
type saved struct {
	Limit *wire.SpendLimit `json:"limit,omitempty"`
	// Key is 0 until the first limit.
	Key int `json:"key"`
	// Reset is the last readable reset time, only for the comparison.
	Reset int64   `json:"reset,omitempty"`
	Used  float64 `json:"used"`
	// Override is the lift of the spend hold. Apply drops it for good once the
	// limit amount or the period key differs from what it covers.
	Override *override `json:"override,omitempty"`
}

// override is the limit amount and period key a lift covers.
type override struct {
	Limit float64 `json:"limit"`
	Key   int     `json:"key"`
}

// Store holds the last Spend limit and persists it in the state dir.
type Store struct {
	path string

	mu    sync.Mutex
	state saved
}

// OpenStore loads the state file; a missing or corrupt file means empty.
func OpenStore(stateDir string) *Store {
	s := &Store{path: filepath.Join(stateDir, storeFile)}
	if data, err := os.ReadFile(s.path); err == nil {
		var got saved
		if json.Unmarshal(data, &got) == nil {
			s.state = got
		}
	}
	return s
}

// Apply makes l the stored Spend limit, taken at receivedAt in epoch seconds;
// nil clears it. changed is whether what a person sees differs from before.
func (s *Store) Apply(l *Limit, receivedAt int64) (changed bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.Limit = nil
	if l != nil {
		next.Limit = &wire.SpendLimit{Used: l.Used, Limit: l.Limit, Symbol: l.Symbol, Percent: l.Percent,
			Period: l.Period, ReceivedAt: receivedAt}
		var reset int64
		if !l.ResetsAt.IsZero() {
			reset = l.ResetsAt.Unix()
			next.Limit.ResetsAt = reset
		}
		switch {
		case next.Key == 0:
			next.Key = 1
		case newPeriod(next.Reset, next.Used, reset, l.Used):
			next.Key++
		}
		if reset != 0 {
			next.Reset = reset
		}
		next.Used = l.Used
	}
	if o := next.Override; o != nil && (l == nil || o.Limit != l.Limit || o.Key != next.Key) {
		next.Override = nil
	}
	if next.Limit == nil && s.state.Limit == nil {
		return false, nil
	}
	changed = next.Limit == nil || s.state.Limit == nil || next.Key != s.state.Key ||
		(next.Override == nil) != (s.state.Override == nil) ||
		withoutReceived(*next.Limit) != withoutReceived(*s.state.Limit)
	data, err := json.Marshal(next)
	if err == nil {
		err = fsutil.WriteFilePrivateAtomic(s.path, data)
	}
	if err != nil {
		return false, err
	}
	s.state = next
	return changed, nil
}

// resetTolerance is how far a printed reset time may wobble and still be the
// same period.
const resetTolerance = 60 // seconds

// resetMove compares two unix reset times: -1 earlier, +1 later, 0 within the
// tolerance. Callers check both are readable (non-zero).
func resetMove(last, next int64) int {
	switch d := next - last; {
	case d > resetTolerance:
		return 1
	case d < -resetTolerance:
		return -1
	}
	return 0
}

// newPeriod is the new-period rule: a readable reset time that moved from the
// last readable one, or a lower used amount than the last reading.
func newPeriod(lastReset int64, lastUsed float64, reset int64, used float64) bool {
	return reset != 0 && lastReset != 0 && resetMove(lastReset, reset) != 0 || used < lastUsed
}

func withoutReceived(l wire.SpendLimit) wire.SpendLimit {
	l.ReceivedAt = 0
	return l
}

// Block is a copy of the stored Spend limit with its period key and marks as of
// now, or nil when there is none. warnBelow is the left-over amount under which
// Warning is set; 0 turns it off.
func (s *Store) Block(now time.Time, warnBelow float64) *wire.SpendLimit {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.blockLocked(now, warnBelow)
}

// blockLocked is Block's body; the caller holds s.mu.
func (s *Store) blockLocked(now time.Time, warnBelow float64) *wire.SpendLimit {
	if s.state.Limit == nil {
		return nil
	}
	c := *s.state.Limit
	c.PeriodKey = s.state.Key
	c.Waiting = c.ResetsAt != 0 && now.Unix() >= c.ResetsAt
	c.Reached = !c.Waiting && c.Used >= c.Limit
	c.Overridden = c.Reached && s.state.Override != nil
	// Whole cents: float amounts like 100.10 - 50.10 land a hair under 50.
	left := cents(c.Limit) - cents(c.Used)
	c.Warning = warnBelow > 0 && !c.Waiting && !c.Reached && left < cents(warnBelow)
	return &c
}

func cents(amount float64) int64 { return int64(math.Round(amount * 100)) }
