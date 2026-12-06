package metrics

import (
	"math"
	"testing"

	"github.com/elentok/gx/transcript"
)

// A million tokens of every kind would put every Haiku 5.5 case over its
// long-prompt limit, so each case prices a thousand of each.
func oneOfEach(model string) transcript.Usage {
	return transcript.Usage{Model: model, InputTokens: 1000, CacheCreationInputTokens: 1000, CacheReadInputTokens: 1000, OutputTokens: 1000}
}

// Not parallel: AllocsPerRun counts every goroutine's allocations.
func TestTurnCost_RepeatedModelAllocatesNothing(t *testing.T) {
	u := oneOfEach("claude-sonnet-4-5-20250929")
	TurnCost(u)
	if got := testing.AllocsPerRun(100, func() { TurnCost(u) }); got != 0 {
		t.Fatalf("allocs per repeated TurnCost = %v, want 0", got)
	}
}

func TestTurnCost_PricesByModelVersion(t *testing.T) {
	// perK is the USD per million tokens of input, 5m write, cache read and
	// output added up.
	cases := []struct {
		model string
		perK  float64
	}{
		{"claude-fable-5-2", 8 + 10 + 0.20 + 40},
		{"claude-mythos-5-2", 8 + 10 + 0.20 + 40},
		{"claude-fable-5-1", 10 + 12.50 + 0.25 + 50},
		{"claude-mythos-5-1", 10 + 12.50 + 0.25 + 50},
		{"claude-fable-5", 10 + 12.50 + 1 + 50},
		{"claude-mythos-5", 10 + 12.50 + 1 + 50},
		{"claude-opus-5-5", 4 + 5 + 0.20 + 20},
		{"claude-opus-5", 5 + 6.25 + 0.50 + 25},
		{"claude-opus-4-8", 5 + 6.25 + 0.50 + 25},
		{"claude-opus-4-7", 5 + 6.25 + 0.50 + 25},
		{"claude-opus-4-6", 5 + 6.25 + 0.50 + 25},
		{"claude-opus-4-5", 5 + 6.25 + 0.50 + 25},
		{"claude-opus-4-1", 15 + 18.75 + 1.50 + 75},
		{"claude-opus-4", 15 + 18.75 + 1.50 + 75},
		{"claude-sonnet-5-5", 2 + 2.50 + 0.10 + 10},
		{"claude-sonnet-5", 2 + 2.50 + 0.20 + 10},
		{"claude-sonnet-4-6", 3 + 3.75 + 0.30 + 15},
		{"claude-sonnet-4-5", 3 + 3.75 + 0.30 + 15},
		{"claude-sonnet-4", 3 + 3.75 + 0.30 + 15},
		{"claude-haiku-5-5", 0.10 + 0.125 + 0.01 + 0.50},
		{"claude-haiku-4-5", 1 + 1.25 + 0.10 + 5},
		// dated and decorated ids
		{"claude-sonnet-4-5-20250929", 3 + 3.75 + 0.30 + 15},
		{"claude-sonnet-4-20250514", 3 + 3.75 + 0.30 + 15},
		{"claude-opus-4-1-20250805", 15 + 18.75 + 1.50 + 75},
		{"Claude-Opus-5-5[1m]", 4 + 5 + 0.20 + 20},
		// unknown version: the newest price of its tier
		{"claude-opus-4-9", 4 + 5 + 0.20 + 20},
		{"claude-sonnet-6", 2 + 2.50 + 0.10 + 10},
		{"claude-fable-6", 8 + 10 + 0.20 + 40},
		// unknown tier: the newest Sonnet price
		{"claude-nova-1", 2 + 2.50 + 0.10 + 10},
		{"", 2 + 2.50 + 0.10 + 10},
	}
	for _, tc := range cases {
		if got, want := TurnCost(oneOfEach(tc.model)), tc.perK/1000; math.Abs(got-want) > 1e-12 {
			t.Errorf("turnCost(%q) = %v, want %v", tc.model, got, want)
		}
	}
}

func TestTurnCost_PricesOneHourCacheWritesApart(t *testing.T) {
	cases := []struct {
		model              string
		write5m, write1h   int
		price5m, price1hPM float64
	}{
		{"claude-opus-5-5", 1000, 3000, 5, 8},
		{"claude-sonnet-4-5", 0, 4000, 3.75, 6},
		{"claude-haiku-5-5", 4000, 0, 0.125, 0.20},
	}
	for _, tc := range cases {
		u := transcript.Usage{Model: tc.model, CacheCreationInputTokens: tc.write5m + tc.write1h,
			CacheCreation5mInputTokens: tc.write5m, CacheCreation1hInputTokens: tc.write1h}
		want := (float64(tc.write5m)*tc.price5m + float64(tc.write1h)*tc.price1hPM) / 1e6
		if got := TurnCost(u); math.Abs(got-want) > 1e-12 {
			t.Errorf("turnCost(%+v) = %v, want %v", u, got, want)
		}
	}
}

func TestTurnCost_HaikuLongPromptPaysTheHigherRow(t *testing.T) {
	cases := []struct {
		name string
		u    transcript.Usage
		want float64
	}{
		{
			"at the limit",
			transcript.Usage{InputTokens: 50000, CacheReadInputTokens: 40000, CacheCreationInputTokens: 10000, CacheCreation1hInputTokens: 10000, OutputTokens: 1000},
			(50000*0.10 + 40000*0.01 + 10000*0.20 + 1000*0.50) / 1e6,
		},
		{
			"over the limit",
			transcript.Usage{InputTokens: 50001, CacheReadInputTokens: 40000, CacheCreationInputTokens: 10000, CacheCreation1hInputTokens: 10000, OutputTokens: 1000},
			(50001*0.50 + 40000*0.05 + 10000*1 + 1000*2.50) / 1e6,
		},
	}
	for _, tc := range cases {
		tc.u.Model = "claude-haiku-5-5"
		if got := TurnCost(tc.u); math.Abs(got-tc.want) > 1e-12 {
			t.Errorf("%s: turnCost = %v, want %v", tc.name, got, tc.want)
		}
	}
}
