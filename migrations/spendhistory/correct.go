// Package spendhistory fills in spend that was saved before the current counter.
package spendhistory

import "math"

// Correct adjusts an October cost and token count for the old counter's
// overcount and old prices. The formulas are fitted numbers: see
// docs/specs/spend-missing-data.md, "The October correction". cost must be above
// zero. Zero tokens means none were saved, and none are returned.
func Correct(cost float64, tokens int64) (float64, int64) {
	if tokens == 0 {
		return cost / 4.04, 0
	}
	t := float64(tokens) / 1e6
	r := cost / t

	sonnetCost := 0.2572 * math.Pow(cost, 0.3532) * math.Pow(t, 0.3706)
	sonnetTokens := 0.4454 * math.Pow(t, 1.3526) * math.Pow(cost, -0.5195)

	// The share of Opus: 0 is all Sonnet, 1 is all Opus, between is mixed.
	s := min(max((r-0.9)/0.9, 0), 1)
	correctedCost := s*cost/9.5 + (1-s)*sonnetCost
	correctedTokens := s*t/1.9 + (1-s)*sonnetTokens

	return correctedCost, int64(math.Round(correctedTokens * 1e6))
}
