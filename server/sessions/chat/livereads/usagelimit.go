package livereads

import (
	"sync"
	"time"

	"github.com/elentok/gx/server/wire"
)

// usageRefresh is how long a running turn is served the last usage figures.
const usageRefresh = 10 * time.Second

// keptUsage is the last figures of one transcript. mu is held while they are
// computed, so concurrent reads of it compute once.
type keptUsage struct {
	mu    sync.Mutex
	at    time.Time
	usage *wire.SessionUsage
}

// limitUsage computes the figures of the transcript at path. The limit holds
// only while a turn runs: a quiet session sends no more events, so a stale
// answer after the turn would stay on the page for good.
func (l *Reads) limitUsage(path string, status wire.SessionStatus, compute func() *wire.SessionUsage) *wire.SessionUsage {
	entry, _ := l.keptUsage.LoadOrStore(path, &keptUsage{})
	kept := entry.(*keptUsage)
	kept.mu.Lock()
	defer kept.mu.Unlock()
	now := time.Now
	if l.clock != nil {
		now = l.clock
	}
	at := now()
	running := status.State == wire.SessionWorking && !status.Background
	if running && kept.usage != nil && at.Sub(kept.at) < usageRefresh {
		return cloneUsage(kept.usage)
	}
	usage := compute()
	if usage != nil {
		kept.at, kept.usage = at, cloneUsage(usage)
	}
	return usage
}

func cloneUsage(u *wire.SessionUsage) *wire.SessionUsage {
	c := *u
	c.EstimatedCost = clonePtr(u.EstimatedCost)
	c.MainTokens, c.SubagentTokens = clonePtr(u.MainTokens), clonePtr(u.SubagentTokens)
	if t := u.Totals; t != nil {
		c.Totals = &wire.SessionTokenTotals{
			InputTokens: clonePtr(t.InputTokens), CacheReadTokens: clonePtr(t.CacheReadTokens),
			CacheCreationTokens: clonePtr(t.CacheCreationTokens), OutputTokens: clonePtr(t.OutputTokens),
			ReasoningTokens: clonePtr(t.ReasoningTokens),
		}
	}
	return &c
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
