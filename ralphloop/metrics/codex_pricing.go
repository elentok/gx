package metrics

import (
	"slices"
	"strings"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/tickets/schema"
)

// codexRate is USD per million tokens.
type codexRate struct{ input, cached, output float64 }

type codexPrice struct {
	model string
	// long prices a request whose prompt is over codexLongPromptOver.
	normal, long codexRate
}

const codexLongPromptOver = 272_000

// A cache write costs this many times the input price of its column.
const codexCacheWriteFactor = 1.25

// codexPrices is the standard tier of
// https://developers.openai.com/api/docs/pricing, read 2026-12-02. Within a
// family (astra, sol, terra, luna) the newest version comes first. The page says
// its promotional prices hold at least through 2026-12-31. Regional endpoints
// cost 10% more and are not priced apart.
var codexPrices = []codexPrice{
	{"gpt-6.2-astra", codexRate{8, 0.40, 40}, codexRate{16, 0.80, 60}},
	{"gpt-6.2-sol", codexRate{2, 0.10, 10}, codexRate{4, 0.20, 15}},
	{"gpt-6.1-sol", codexRate{2, 0.10, 10}, codexRate{4, 0.20, 15}},
	{"gpt-6.1-terra", codexRate{1, 0.05, 5}, codexRate{2, 0.10, 7.50}},
	{"gpt-6-astra", codexRate{10, 1, 50}, codexRate{20, 2, 75}},
	{"gpt-6-sol", codexRate{2, 0.20, 10}, codexRate{4, 0.40, 15}},
	{"gpt-6-luna", codexRate{0.10, 0.01, 0.50}, codexRate{0.20, 0.02, 0.75}},
	{"gpt-5.6-sol", codexRate{5, 0.50, 30}, codexRate{10, 1, 45}},
	{"gpt-5.6-terra", codexRate{2, 0.20, 12}, codexRate{4, 0.40, 18}},
	{"gpt-5.6-luna", codexRate{0.20, 0.02, 1.20}, codexRate{0.40, 0.04, 1.80}},
	{"gpt-5.5", codexRate{5, 0.50, 30}, codexRate{10, 1, 45}},
	{"gpt-5.4", codexRate{2.50, 0.25, 15}, codexRate{5, 0.50, 22.50}},
	{"gpt-5.4-mini", codexRate{0.75, 0.075, 4.50}, codexRate{0.75, 0.075, 4.50}},
	{"gpt-5.3-codex", codexRate{1.75, 0.175, 14}, codexRate{1.75, 0.175, 14}},
}

// A price row change must change this date and the fingerprint beside it.
const (
	codexPricesReadDate    = "2026-12-02"
	codexPricesFingerprint = "ce8c723e3afe85e1"
)

// codexPriceFor returns model's own row, else the newest row of its family, else
// the newest sol row, so an unknown model never costs zero. It also reports
// whether the row is a fallback.
func codexPriceFor(model string) (price codexPrice, fallback bool) {
	if i := slices.IndexFunc(codexPrices, func(p codexPrice) bool { return p.model == model }); i >= 0 {
		return codexPrices[i], false
	}
	family := "sol"
	for part := range strings.SplitSeq(model, "-") {
		if part == "astra" || part == "terra" || part == "luna" {
			family = part
		}
	}
	i := slices.IndexFunc(codexPrices, func(p codexPrice) bool { return strings.HasSuffix(p.model, "-"+family) })
	return codexPrices[i], true
}

// CodexCost is the USD cost of a Codex session's requests, each priced by its
// own model and prompt size.
func CodexCost(requests []codexsession.Request) float64 {
	var cost float64
	for _, r := range requests {
		cost += CodexRequestCost(r)
	}
	return cost
}

// CodexModelCosts is CodexCost split by each request's model.
func CodexModelCosts(requests []codexsession.Request) schema.ModelCosts {
	var models schema.ModelCosts
	for _, r := range requests {
		models = models.Add(r.Model, CodexRequestCost(r))
	}
	return models
}

// CodexRequestCost is the USD cost of one Codex request.
func CodexRequestCost(r codexsession.Request) float64 {
	return CodexRequestCostKinds(r).Costs.Total()
}

// CodexPricesRead is the date the Codex price rows were read.
func CodexPricesRead() string { return codexPricesReadDate }

// CodexRequestPrice is CodexRequestCostKinds in the type the usage follower of
// codexsession takes.
func CodexRequestPrice(r codexsession.Request) codexsession.RequestCost {
	c := CodexRequestCostKinds(r)
	cost := codexsession.RequestCost{
		Input:      codexsession.KindPrice{Dollars: c.Costs.Input, Rate: c.Rates.Input},
		CacheRead:  codexsession.KindPrice{Dollars: c.Costs.CacheRead, Rate: c.Rates.CacheRead},
		CacheWrite: codexsession.KindPrice{Dollars: c.Costs.CacheWrite, Rate: c.Rates.CacheWrite5m},
		Output:     codexsession.KindPrice{Dollars: c.Costs.Output, Rate: c.Rates.Output},
		Long:       c.LongPrompt,
	}
	if c.Fallback {
		cost.Row = c.Row
	}
	return cost
}

// CodexRequestCostKinds prices one Codex request per token kind.
func CodexRequestCostKinds(r codexsession.Request) ReplyCost {
	const perMTok = 1_000_000.0
	price, fallback := codexPriceFor(r.Model)
	rate := price.normal
	long := r.Prompt > codexLongPromptOver
	if long {
		rate = price.long
	}
	write := rate.input * codexCacheWriteFactor
	// Codex input includes the cached and written tokens.
	uncached := max(r.Input-r.Cached-r.Written, 0)
	return ReplyCost{
		Costs: KindCosts{
			Input:      float64(uncached) * rate.input / perMTok,
			CacheRead:  float64(r.Cached) * rate.cached / perMTok,
			CacheWrite: float64(r.Written) * write / perMTok,
			Output:     float64(r.Output) * rate.output / perMTok,
		},
		Rates:      KindRates{Input: rate.input, CacheRead: rate.cached, CacheWrite5m: write, Output: rate.output},
		LongPrompt: long,
		Fallback:   fallback,
		Row:        price.model,
	}
}
