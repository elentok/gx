package claudelogin

import (
	"os"
	"strings"
	"sync"
	"time"
)

// clockFilePoll is how often a pending delay re-reads the clock file.
const clockFilePoll = 100 * time.Millisecond

// Clock is the login clock: every login interval and delay is measured on it.
// With a clock file it runs ahead of real time by the Go duration written
// there, so a test makes a delay due by writing the file.
type Clock struct {
	file string

	mu     sync.Mutex
	offset time.Duration
}

// Now is real time plus the offset in the clock file.
func (c *Clock) Now() time.Time {
	if c.file == "" {
		return time.Now()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// A missing or half-written file keeps the last offset.
	if data, err := os.ReadFile(c.file); err == nil {
		if d, err := time.ParseDuration(strings.TrimSpace(string(data))); err == nil {
			c.offset = d
		}
	}
	return time.Now().Add(c.offset)
}

// After returns a channel closed once d has passed on this clock, and a func
// that drops the wait.
func (c *Clock) After(d time.Duration) (<-chan struct{}, func()) {
	fired := make(chan struct{})
	if c.file == "" {
		t := time.AfterFunc(d, func() { close(fired) })
		return fired, func() { t.Stop() }
	}
	due := c.Now().Add(d)
	stop := make(chan struct{})
	go func() {
		tick := time.NewTicker(clockFilePoll)
		defer tick.Stop()
		for c.Now().Before(due) {
			select {
			case <-stop:
				return
			case <-tick.C:
			}
		}
		close(fired)
	}()
	return fired, sync.OnceFunc(func() { close(stop) })
}
