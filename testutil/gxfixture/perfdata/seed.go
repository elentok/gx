package perfdata

import (
	"fmt"
	"time"

	"github.com/elentok/gx/webperf"
)

// Seed writes the samples through the store, each day's batch received at noon of that past day.
func Seed(stateDir string, days []WebPerfDay, now time.Time) error {
	store, err := webperf.Open(stateDir, func() time.Time { return now })
	if err != nil {
		return err
	}
	defer store.Close()
	for _, d := range days {
		received := time.Date(now.Year(), now.Month(), now.Day()-d.DaysAgo, 12, 0, 0, 0, time.Local)
		for i := range d.Samples {
			d.Samples[i].Timestamp = received.UnixMilli()
		}
		_, dropped, err := store.Append(received, d.Samples)
		if err != nil {
			return err
		}
		if dropped > 0 {
			return fmt.Errorf("day %d: the store dropped %d samples", d.DaysAgo, dropped)
		}
	}
	return nil
}
