package livereads

import (
	"cmp"
	"slices"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/server/wire/costwire"
)

// claudeBreakdown merges the main file's cost figures with each subagent's into
// new values: the files' own figures are cached and must stay as read.
func claudeBreakdown(main metrics.TranscriptFileUsage, subs []metrics.TranscriptFileUsage) *costwire.Breakdown {
	kinds := main.Kinds
	write1h := main.Write1h
	long := main.LongReplies
	byName := map[string]*costwire.Model{}
	addModels := func(models []metrics.ModelUsage, role string) {
		for _, m := range models {
			e := byName[m.Name]
			if e == nil {
				e = &costwire.Model{Name: m.Name, Role: role, FallbackRow: m.Row}
				byName[m.Name] = e
			} else if e.Role != role {
				e.Role = costwire.RoleBoth
			}
			e.Dollars += m.Dollars
			e.Tokens += m.Tokens
		}
	}
	addModels(main.Models, costwire.RoleMain)
	subDollars := 0.0
	for _, sub := range subs {
		kinds.Merge(sub.Kinds)
		write1h += sub.Write1h
		long += sub.LongReplies
		subDollars += sub.Cost
		addModels(sub.Models, costwire.RoleSubagent)
	}
	models := make([]costwire.Model, 0, len(byName))
	for _, m := range byName {
		models = append(models, *m)
	}
	sortModels(models)
	single := len(models) == 1
	// The one-hour line only explains a row that mixes two write prices.
	if write1h >= kinds.CacheWrite.Tokens {
		write1h = 0
	}
	return &costwire.Breakdown{
		Input: claudeKind(kinds.Input, single), CacheRead: claudeKind(kinds.CacheRead, single),
		CacheWrite: claudeKind(kinds.CacheWrite, single), Output: claudeKind(kinds.Output, single),
		Write1hTokens: write1h, LongPromptReplies: long, Models: models,
		MainDollars: main.Cost, SubagentDollars: subDollars,
		PricesRead: metrics.ClaudePricesRead(),
	}
}

// codexCostBreakdown is the thread's breakdown, nil when no request was priced.
func codexCostBreakdown(u codexsession.ContextUsage) *costwire.Breakdown {
	f := u.Cost
	models := make([]costwire.Model, 0, len(f.Models))
	for _, m := range f.Models {
		models = append(models, costwire.Model{Name: m.Name, Dollars: m.Dollars, Tokens: m.Tokens, FallbackRow: m.Row})
	}
	sortModels(models)
	single := len(models) == 1
	kind := func(k codexsession.KindFigure) costwire.Kind {
		return priceKind(k.Tokens, k.Dollars, k.Rate, k.Set, k.Mixed, single)
	}
	return &costwire.Breakdown{
		Input: kind(f.Input), CacheRead: kind(f.CacheRead),
		CacheWrite: kind(f.CacheWrite), Output: kind(f.Output),
		ReasoningTokens: clonePtr(u.Total.Reasoning), LongPromptReplies: f.Long,
		Models: models, PricesRead: metrics.CodexPricesRead(),
	}
}

func claudeKind(k metrics.KindUsage, singleModel bool) costwire.Kind {
	return priceKind(k.Tokens, k.Dollars, k.Rate.Rate, k.Rate.Set, k.Rate.Mixed, singleModel)
}

// priceKind carries a price only when one model priced every token at one rate.
func priceKind(tokens int64, dollars, rate float64, set, mixed, singleModel bool) costwire.Kind {
	result := costwire.Kind{Tokens: tokens, Dollars: dollars}
	if singleModel && tokens > 0 && set && !mixed {
		result.PricePerMillion = &rate
	}
	return result
}

// sortModels orders models by dollars, highest first, then by name.
func sortModels(models []costwire.Model) {
	slices.SortFunc(models, func(a, b costwire.Model) int {
		return cmp.Or(cmp.Compare(b.Dollars, a.Dollars), cmp.Compare(a.Name, b.Name))
	})
}
