package spendlimit

import (
	"sync"
	"testing"
	"time"
)

// Probabilistic on the old code: Lift read the hold and wrote the override in
// two lock sections, so an Apply between them could leave a stale override.
// With one lock section the invariant always holds.
func TestSpendOverride_LiftRacingApplyKeepsTheOverrideCurrent(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	reset := now.Add(24 * time.Hour)
	for i := range 300 {
		s := OpenStore(t.TempDir())
		if _, err := s.Apply(&Limit{Used: 250, Limit: 250, Symbol: "$", Percent: 100, ResetsAt: reset}, now.Unix()); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, _, err := s.Lift(now); err != nil {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := s.Apply(&Limit{Used: 250, Limit: 200, Symbol: "$", Percent: 100, ResetsAt: reset.Add(31 * 24 * time.Hour)}, now.Unix()); err != nil {
				t.Error(err)
			}
		}()
		wg.Wait()
		s.mu.Lock()
		o, st := s.state.Override, s.state
		s.mu.Unlock()
		if o != nil && (st.Limit == nil || o.Limit != st.Limit.Limit || o.Key != st.Key) {
			t.Fatalf("iteration %d: override %+v does not match limit %+v key %d", i, *o, st.Limit, st.Key)
		}
	}
}
