package livereads

import "github.com/elentok/gx/server/wire"

// cloneUsage returns a deep copy of u, which must not be nil.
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
	return new(*p)
}
