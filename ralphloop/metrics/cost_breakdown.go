package metrics

import (
	"slices"
	"strings"

	"github.com/elentok/gx/transcript"
)

// ClaudePricesRead is the date the Claude price rows were read.
func ClaudePricesRead() string { return claudePricesReadDate }

// RateTrack follows the rates applied to the tokens of one kind: Rate is the
// one rate every token had, unless Mixed.
type RateTrack struct {
	Set, Mixed bool
	Rate       float64
}

func (r *RateTrack) add(rate float64) {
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
		r.add(o.Rate)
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

func (k *KindUsage) add(tokens int, dollars, rate float64) {
	if tokens == 0 {
		return
	}
	k.Tokens += int64(tokens)
	k.Dollars += dollars
	k.Rate.add(rate)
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

// addReply adds one priced reply to the file's cost figures.
func (f *TranscriptFileUsage) addReply(u transcript.Usage, c ReplyCost, models map[string]*ModelUsage) {
	f.Kinds.Input.add(u.InputTokens, c.Costs.Input, c.Rates.Input)
	f.Kinds.CacheRead.add(u.CacheReadInputTokens, c.Costs.CacheRead, c.Rates.CacheRead)
	f.Kinds.Output.add(u.OutputTokens, c.Costs.Output, c.Rates.Output)
	// A reply's write rate is the 5-minute one, the 1-hour one, or both when it
	// mixes them.
	write := &f.Kinds.CacheWrite
	if u.CacheCreationInputTokens > 0 {
		write.Tokens += int64(u.CacheCreationInputTokens)
		write.Dollars += c.Costs.CacheWrite
		if u.CacheCreationInputTokens > u.CacheCreation1hInputTokens {
			write.Rate.add(c.Rates.CacheWrite5m)
		}
		if u.CacheCreation1hInputTokens > 0 {
			write.Rate.add(c.Rates.CacheWrite1h)
		}
	}
	f.Write1h += int64(c.Write1hTokens)
	if c.LongPrompt {
		f.LongReplies++
	}
	tokens := turnTokens(u)
	if tokens == 0 {
		return
	}
	m := models[u.Model]
	if m == nil {
		m = &ModelUsage{Name: u.Model}
		if c.Fallback {
			m.Row = c.Row
		}
		models[u.Model] = m
	}
	m.Dollars += c.Costs.Total()
	m.Tokens += int64(tokens)
}

// sortedModels returns the models by name, so that equal files give equal figures.
func sortedModels(models map[string]*ModelUsage) []ModelUsage {
	result := make([]ModelUsage, 0, len(models))
	for _, m := range models {
		result = append(result, *m)
	}
	slices.SortFunc(result, func(a, b ModelUsage) int { return strings.Compare(a.Name, b.Name) })
	return result
}
