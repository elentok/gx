package judges

import (
	"sync"
	"time"

	"github.com/elentok/gx/tickets"
)

// FollowUps is what the Server and the person do with follow-ups: it starts and
// retries their judges, and applies the person's actions. Take scanMu after
// takeMu or retryMu, and take no cancel and no rescan while it is held: both run
// Scan, which takes it.
type FollowUps struct {
	d       Deps
	records *Records
	pub     *publisher

	retryMu sync.Mutex // makes Retry's check, cancel and create one step

	// takeMu is held by a take-over pass. Its cancels rescan, and the nested Scan
	// skips the pass.
	takeMu sync.Mutex

	scanMu sync.Mutex // makes a check of a follow-up and its new judge one step
	// failed is when a follow-up's judge last failed to start, under scanMu.
	failed map[tickets.Address]time.Time
}
