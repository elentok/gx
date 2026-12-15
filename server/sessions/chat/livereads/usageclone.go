package livereads

import (
	"slices"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/costwire"
)

// cloneUsage returns a deep copy of u, which must not be nil.
func cloneUsage(u *wire.SessionUsage) *wire.SessionUsage {
	c := *u
	c.EstimatedCost = clonePtr(u.EstimatedCost)
	if b := u.Cost; b != nil {
		cost := *b
		for _, k := range []*costwire.Kind{&cost.Input, &cost.CacheRead, &cost.CacheWrite, &cost.Output} {
			k.PricePerMillion = clonePtr(k.PricePerMillion)
		}
		cost.ReasoningTokens = clonePtr(b.ReasoningTokens)
		cost.Models = slices.Clone(b.Models)
		c.Cost = &cost
	}
	return &c
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	return new(*p)
}
