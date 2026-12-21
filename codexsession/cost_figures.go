package codexsession

import "github.com/elentok/gx/costfigures"

// CostFigures is the cost split of a rollout's priced requests.
type CostFigures struct {
	Input, CacheRead, CacheWrite, Output costfigures.KindUsage
	// Models is shared with snapshots: add replaces it, never edits it.
	Models []costfigures.ModelUsage
	// Long counts the requests priced at the long-prompt rate.
	Long int
}

func (f *CostFigures) add(r Request, c costfigures.ReplyCost) {
	f.Input.Add(max(r.Input-r.Cached-r.Written, 0), c.Costs.Input, c.Rates.Input)
	f.CacheRead.Add(r.Cached, c.Costs.CacheRead, c.Rates.CacheRead)
	f.CacheWrite.Add(r.Written, c.Costs.CacheWrite, c.Rates.CacheWrite5m)
	f.Output.Add(r.Output, c.Costs.Output, c.Rates.Output)
	if c.LongPrompt {
		f.Long++
	}
	tokens := r.Input + r.Output
	if tokens <= 0 {
		return
	}
	models := append([]costfigures.ModelUsage(nil), f.Models...)
	i := 0
	for i < len(models) && models[i].Name != r.Model {
		i++
	}
	if i == len(models) {
		m := costfigures.ModelUsage{Name: r.Model}
		if c.Fallback {
			m.Row = c.Row
		}
		models = append(models, m)
	}
	models[i].Dollars += c.Costs.Total()
	models[i].Tokens += tokens
	f.Models = models
}
