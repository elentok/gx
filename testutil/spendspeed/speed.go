// Package spendspeed times the Spend reads and one poll pass on a seeded
// machine. It is run by hand (`go run ./testutil/spendspeed/cmd`), never by the
// test phase or `gx check`.
package spendspeed

import (
	"fmt"
	"io"
	"slices"
	"time"
)

const (
	// Runs is how many times each measure is timed.
	Runs = 5
	// ReadLimit and PollLimit are the medians at which a measure fails.
	ReadLimit = 250 * time.Millisecond
	PollLimit = 500 * time.Millisecond
)

// Measure is one timed operation. Run returns how long one run took.
type Measure struct {
	Name  string
	Limit time.Duration
	Run   func() (time.Duration, error)
}

// Median is the middle of the durations (the upper one for an even count).
func Median(d []time.Duration) time.Duration {
	s := slices.Sorted(slices.Values(d))
	return s[len(s)/2]
}

// Check runs each measure Runs times, prints its median and returns the names
// of the measures whose median is at or over the limit.
func Check(w io.Writer, ms []Measure) ([]string, error) {
	var failed []string
	for _, m := range ms {
		var ds []time.Duration
		for range Runs {
			d, err := m.Run()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", m.Name, err)
			}
			ds = append(ds, d)
		}
		med := Median(ds)
		verdict := "ok"
		if med >= m.Limit {
			verdict = "FAIL"
			failed = append(failed, m.Name)
		}
		fmt.Fprintf(w, "%-40s median %8s  limit %6s  %s\n", m.Name, med.Round(time.Millisecond), m.Limit, verdict)
	}
	return failed, nil
}
