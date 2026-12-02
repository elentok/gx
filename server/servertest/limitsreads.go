package servertest

import (
	"time"

	"github.com/elentok/gx/server"
)

// LimitsReads are the knobs of the limits reading timer; a zero field means the
// server's default.
type LimitsReads struct {
	Interval, Timeout time.Duration
	Now               func() time.Time
	After             func(time.Duration) <-chan time.Time
}

// WithLimitsReads turns on the reading timer, which is off in a test server. Add
// WithReadingPrograms or a LookPath of fakes too: a reading runs what the
// server's lookup finds.
func WithLimitsReads(k LimitsReads) func(*server.Config) {
	return func(c *server.Config) {
		c.LimitsReadInterval, c.LimitsReadTimeout = k.Interval, k.Timeout
		c.LimitsReadNow, c.LimitsReadAfter = k.Now, k.After
	}
}
