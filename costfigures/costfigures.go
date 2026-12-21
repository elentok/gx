// Package costfigures holds the cost shapes shared by the Claude and Codex
// usage code: per-kind tokens, dollars and rates, a model's share, and one
// priced reply. It imports nothing from gx, so both sides can use it.
package costfigures

// RateTrack follows the rates applied to the tokens of one kind: Rate is the
// one rate every token had, unless Mixed.
type RateTrack struct {
	Set, Mixed bool
	Rate       float64
}

// Add records one more rate.
func (r *RateTrack) Add(rate float64) {
	switch {
	case !r.Set:
		r.Set, r.Rate = true, rate
	case r.Rate != rate:
		r.Mixed = true
	}
}

// Merge folds o into r.
func (r *RateTrack) Merge(o RateTrack) {
	if o.Set {
		r.Add(o.Rate)
	}
	r.Mixed = r.Mixed || o.Mixed
}

// KindUsage is one token kind's tokens, dollars and rates.
type KindUsage struct {
	Tokens  int64
	Dollars float64
	Rate    RateTrack
}

// Merge folds o into k.
func (k *KindUsage) Merge(o KindUsage) {
	k.Tokens += o.Tokens
	k.Dollars += o.Dollars
	k.Rate.Merge(o.Rate)
}

// Add records tokens priced at rate for dollars. No tokens records nothing.
func (k *KindUsage) Add(tokens int64, dollars, rate float64) {
	if tokens <= 0 {
		return
	}
	k.Tokens += tokens
	k.Dollars += dollars
	k.Rate.Add(rate)
}

// CostKinds is the per-kind figures of a file.
type CostKinds struct {
	Input, CacheRead, CacheWrite, Output KindUsage
}

// Merge folds o into k.
func (k *CostKinds) Merge(o CostKinds) {
	k.Input.Merge(o.Input)
	k.CacheRead.Merge(o.CacheRead)
	k.CacheWrite.Merge(o.CacheWrite)
	k.Output.Merge(o.Output)
}

// ModelUsage is one model's share of a file. Row names the fallback price row,
// empty for an exact model.
type ModelUsage struct {
	Name    string
	Dollars float64
	Tokens  int64
	Row     string
}

// KindRates is the USD per million tokens applied to each token kind.
// CacheWrite1h is zero where a provider has no one-hour write price.
type KindRates struct {
	Input, CacheRead, CacheWrite5m, CacheWrite1h, Output float64
}

// KindCosts is a reply's USD cost split by token kind.
type KindCosts struct {
	Input, CacheRead, CacheWrite, Output float64
}

// Total is the reply's cost: the sum of its kinds.
func (k KindCosts) Total() float64 {
	return k.Input + k.CacheRead + k.CacheWrite + k.Output
}

// ReplyCost is one priced reply: its cost per kind and the facts it was priced by.
type ReplyCost struct {
	Costs KindCosts
	Rates KindRates
	// Write1hTokens are the cache-write tokens priced at the one-hour rate.
	Write1hTokens int
	// LongPrompt is set when the long-prompt row priced the reply.
	LongPrompt bool
	// Fallback is set when the price table has no row for the model's own version.
	Fallback bool
	// Row names the model whose row priced the reply.
	Row string
}
