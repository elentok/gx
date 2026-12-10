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

// codexPriceFor returns model's own row, else the newest row of its family, else
// the newest sol row, so an unknown model never costs zero.
func codexPriceFor(model string) codexPrice {
	if i := slices.IndexFunc(codexPrices, func(p codexPrice) bool { return p.model == model }); i >= 0 {
		return codexPrices[i]
	}
	family := "sol"
	for part := range strings.SplitSeq(model, "-") {
		if part == "astra" || part == "terra" || part == "luna" {
			family = part
		}
	}
	i := slices.IndexFunc(codexPrices, func(p codexPrice) bool { return strings.HasSuffix(p.model, "-"+family) })
	return codexPrices[i]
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
	price := codexPriceFor(r.Model)
	rate := price.normal
	if r.Prompt > codexLongPromptOver {
		rate = price.long
	}
	// Codex input includes the cached and written tokens.
	uncached := max(r.Input-r.Cached-r.Written, 0)
	return (float64(uncached)*rate.input +
		float64(r.Cached)*rate.cached +
		float64(r.Written)*rate.input*codexCacheWriteFactor +
		float64(r.Output)*rate.output) / 1_000_000
}
