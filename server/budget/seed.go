package budget

import (
	"os"
	"time"
)

// SeedLedger writes the budget ledger a server loads at start, holding the
// given totals per budget day (keyed 2006-01-02). It is for fixtures.
func SeedLedger(stateDir string, days map[string]float64) error {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	l, err := openLedger(stateDir, 0, 0)
	if err != nil {
		return err
	}
	l.Days = days
	return l.save(time.Now())
}
