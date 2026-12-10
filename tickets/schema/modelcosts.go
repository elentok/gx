package schema

// ModelCosts is a USD cost split by the model that spent it, keyed by the
// model id the transcript reports. A cost the split does not cover (a recorded
// conversation, say) is in no entry, so the entries can sum to less than the
// cost they split.
type ModelCosts map[string]float64

// Add counts cost against model, allocating m when nil. An empty model or a
// zero cost changes nothing.
func (m ModelCosts) Add(model string, cost float64) ModelCosts {
	if model == "" || cost == 0 {
		return m
	}
	if m == nil {
		m = ModelCosts{}
	}
	m[model] += cost
	return m
}

// Merge adds every entry of other to m, allocating m when nil.
func (m ModelCosts) Merge(other ModelCosts) ModelCosts {
	for model, cost := range other {
		m = m.Add(model, cost)
	}
	return m
}
