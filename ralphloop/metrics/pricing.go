package metrics

import (
	"regexp"
	"strings"
	"sync"

	"github.com/elentok/gx/transcript"
)

// pricing is per-million-token USD pricing for one Claude model.
type pricing struct {
	input, cacheWrite5m, cacheWrite1h, cacheRead, output float64
}

type modelPrice struct {
	tier, version string
	pricing
	// long, when set, prices a request whose prompt is over longPromptOver.
	long *pricing
}

const longPromptOver = 100_000

// modelPrices is read from
// https://platform.claude.com/docs/en/about-claude/pricing. Within a tier the
// newest version comes first. scripts/authoring-cost.py keeps a copy.
var modelPrices = []modelPrice{
	{tier: "fable", version: "5-2", pricing: pricing{8, 10, 16, 0.20, 40}},
	{tier: "fable", version: "5-1", pricing: pricing{10, 12.50, 20, 0.25, 50}},
	{tier: "fable", version: "5", pricing: pricing{10, 12.50, 20, 1, 50}},
	{tier: "mythos", version: "5-2", pricing: pricing{8, 10, 16, 0.20, 40}},
	{tier: "mythos", version: "5-1", pricing: pricing{10, 12.50, 20, 0.25, 50}},
	{tier: "mythos", version: "5", pricing: pricing{10, 12.50, 20, 1, 50}},
	{tier: "opus", version: "5-5", pricing: pricing{4, 5, 8, 0.20, 20}},
	{tier: "opus", version: "5", pricing: pricing{5, 6.25, 10, 0.50, 25}},
	{tier: "opus", version: "4-8", pricing: pricing{5, 6.25, 10, 0.50, 25}},
	{tier: "opus", version: "4-7", pricing: pricing{5, 6.25, 10, 0.50, 25}},
	{tier: "opus", version: "4-6", pricing: pricing{5, 6.25, 10, 0.50, 25}},
	{tier: "opus", version: "4-5", pricing: pricing{5, 6.25, 10, 0.50, 25}},
	{tier: "opus", version: "4-1", pricing: pricing{15, 18.75, 30, 1.50, 75}},
	{tier: "opus", version: "4", pricing: pricing{15, 18.75, 30, 1.50, 75}},
	{tier: "sonnet", version: "5-5", pricing: pricing{2, 2.50, 4, 0.10, 10}},
	{tier: "sonnet", version: "5", pricing: pricing{2, 2.50, 4, 0.20, 10}},
	{tier: "sonnet", version: "4-6", pricing: pricing{3, 3.75, 6, 0.30, 15}},
	{tier: "sonnet", version: "4-5", pricing: pricing{3, 3.75, 6, 0.30, 15}},
	{tier: "sonnet", version: "4", pricing: pricing{3, 3.75, 6, 0.30, 15}},
	{tier: "haiku", version: "5-5", pricing: pricing{0.10, 0.125, 0.20, 0.01, 0.50}, long: &pricing{0.50, 0.625, 1, 0.05, 2.50}},
	{tier: "haiku", version: "4-5", pricing: pricing{1, 1.25, 2, 0.10, 5}},
}

var modelIDPattern = regexp.MustCompile(`(fable|mythos|opus|sonnet|haiku)((?:-\d+)*)`)

// modelVersion splits a model id into its tier and version, so that
// "claude-sonnet-4-20250514" is ("sonnet", "4"). A number as long as a date is
// not part of the version.
func modelVersion(model string) (tier, version string) {
	match := modelIDPattern.FindStringSubmatch(strings.ToLower(model))
	if match == nil {
		return "", ""
	}
	var parts []string
	for part := range strings.SplitSeq(match[2], "-") {
		if part != "" && len(part) < len("20060102") {
			parts = append(parts, part)
		}
	}
	return match[1], strings.Join(parts, "-")
}

// priceForModel returns model's own row, else the newest row of its tier, else
// the newest Sonnet row, so an unknown model never costs zero.
func priceForModel(model string) modelPrice {
	priceMemo.RLock()
	p, ok := priceMemo.byModel[model]
	priceMemo.RUnlock()
	if ok {
		return p
	}
	p = lookupPrice(model)
	priceMemo.Lock()
	priceMemo.byModel[model] = p
	priceMemo.Unlock()
	return p
}

// priceMemo remembers each model name's row, so the name is parsed once. A
// plain map keeps a hit free of allocation.
var priceMemo = struct {
	sync.RWMutex
	byModel map[string]modelPrice
}{byModel: map[string]modelPrice{}}

func lookupPrice(model string) modelPrice {
	tier, version := modelVersion(model)
	if tier == "" {
		tier = "sonnet"
	}
	var newest modelPrice
	for _, p := range modelPrices {
		if p.tier != tier {
			continue
		}
		if p.version == version {
			return p
		}
		if newest.tier == "" {
			newest = p
		}
	}
	return newest
}

// TurnCost returns one assistant turn's USD cost, priced by its own model.
func TurnCost(u transcript.Usage) float64 {
	const perMTok = 1_000_000.0
	row := priceForModel(u.Model)
	p := row.pricing
	if row.long != nil && u.Occupancy() > longPromptOver {
		p = *row.long
	}
	// Whatever the split does not call a 1-hour write is a 5-minute one, which
	// covers old lines that have no split at all.
	write5m := u.CacheCreationInputTokens - u.CacheCreation1hInputTokens
	return (float64(u.InputTokens)*p.input +
		float64(write5m)*p.cacheWrite5m +
		float64(u.CacheCreation1hInputTokens)*p.cacheWrite1h +
		float64(u.CacheReadInputTokens)*p.cacheRead +
		float64(u.OutputTokens)*p.output) / perMTok
}
