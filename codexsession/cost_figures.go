package codexsession

// KindPrice is the dollars of one token kind of a request and the USD per
// million tokens it was priced at.
type KindPrice struct{ Dollars, Rate float64 }

// RequestCost is one priced request, as the price function of NewUsageFollower
// returns it. codexsession cannot import metrics, so it names its own type.
type RequestCost struct {
	Input, CacheRead, CacheWrite, Output KindPrice
	// Long is set when the long-prompt row priced the request.
	Long bool
	// Row names the fallback price row, empty when the model has its own row.
	Row string
}

// Total is the request's dollars.
func (c RequestCost) Total() float64 {
	return c.Input.Dollars + c.CacheRead.Dollars + c.CacheWrite.Dollars + c.Output.Dollars
}

// KindFigure is one token kind over a rollout. Rate is the one rate every token
// had, unless Mixed.
type KindFigure struct {
	Tokens     int64
	Dollars    float64
	Rate       float64
	Set, Mixed bool
}

func (k *KindFigure) add(tokens int64, p KindPrice) {
	if tokens <= 0 {
		return
	}
	k.Tokens += tokens
	k.Dollars += p.Dollars
	switch {
	case !k.Set:
		k.Set, k.Rate = true, p.Rate
	case k.Rate != p.Rate:
		k.Mixed = true
	}
}

// ModelFigure is one model's share of a rollout.
type ModelFigure struct {
	Name    string
	Dollars float64
	Tokens  int64
	Row     string
}

// CostFigures is the cost split of a rollout's priced requests.
type CostFigures struct {
	Input, CacheRead, CacheWrite, Output KindFigure
	// Models is shared with snapshots: add replaces it, never edits it.
	Models []ModelFigure
	// Long counts the requests priced at the long-prompt rate.
	Long int
}

func (f *CostFigures) add(r Request, c RequestCost) {
	f.Input.add(max(r.Input-r.Cached-r.Written, 0), c.Input)
	f.CacheRead.add(r.Cached, c.CacheRead)
	f.CacheWrite.add(r.Written, c.CacheWrite)
	f.Output.add(r.Output, c.Output)
	if c.Long {
		f.Long++
	}
	tokens := r.Input + r.Output
	if tokens <= 0 {
		return
	}
	models := append([]ModelFigure(nil), f.Models...)
	i := 0
	for i < len(models) && models[i].Name != r.Model {
		i++
	}
	if i == len(models) {
		models = append(models, ModelFigure{Name: r.Model, Row: c.Row})
	}
	models[i].Dollars += c.Total()
	models[i].Tokens += tokens
	f.Models = models
}
