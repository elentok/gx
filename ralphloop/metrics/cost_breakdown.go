package metrics

import (
	"slices"
	"strings"

	"github.com/elentok/gx/costfigures"
	"github.com/elentok/gx/transcript"
)

// ClaudePricesRead is the date the Claude price rows were read.
func ClaudePricesRead() string { return claudePricesReadDate }

// addReply adds one priced reply to the file's cost figures.
func (f *TranscriptFileUsage) addReply(u transcript.Usage, c costfigures.ReplyCost, models map[string]*costfigures.ModelUsage) {
	f.Kinds.Input.Add(int64(u.InputTokens), c.Costs.Input, c.Rates.Input)
	f.Kinds.CacheRead.Add(int64(u.CacheReadInputTokens), c.Costs.CacheRead, c.Rates.CacheRead)
	f.Kinds.Output.Add(int64(u.OutputTokens), c.Costs.Output, c.Rates.Output)
	// A reply's write rate is the 5-minute one, the 1-hour one, or both when it
	// mixes them.
	write := &f.Kinds.CacheWrite
	if u.CacheCreationInputTokens > 0 {
		write.Tokens += int64(u.CacheCreationInputTokens)
		write.Dollars += c.Costs.CacheWrite
		if u.CacheCreationInputTokens > u.CacheCreation1hInputTokens {
			write.Rate.Add(c.Rates.CacheWrite5m)
		}
		if u.CacheCreation1hInputTokens > 0 {
			write.Rate.Add(c.Rates.CacheWrite1h)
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
		m = &costfigures.ModelUsage{Name: u.Model}
		if c.Fallback {
			m.Row = c.Row
		}
		models[u.Model] = m
	}
	m.Dollars += c.Costs.Total()
	m.Tokens += int64(tokens)
}

// sortedModels returns the models by name, so that equal files give equal figures.
func sortedModels(models map[string]*costfigures.ModelUsage) []costfigures.ModelUsage {
	result := make([]costfigures.ModelUsage, 0, len(models))
	for _, m := range models {
		result = append(result, *m)
	}
	slices.SortFunc(result, func(a, b costfigures.ModelUsage) int { return strings.Compare(a.Name, b.Name) })
	return result
}
