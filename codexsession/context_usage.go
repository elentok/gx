package codexsession

import (
	"encoding/json"

	"github.com/elentok/gx/costfigures"
)

// TokenBreakdown is Codex's reported usage. Cached input and cache writes are
// subsets of input, and reasoning is a subset of output. Never add them twice.
type TokenBreakdown struct {
	Input     *int64 `json:"input_tokens"`
	Cached    *int64 `json:"cached_input_tokens"`
	Written   *int64 `json:"cache_write_input_tokens"`
	Output    *int64 `json:"output_tokens"`
	Reasoning *int64 `json:"reasoning_output_tokens"`
	Total     int64  `json:"total_tokens"`
}

// ContextUsage describes only the selected rollout. It does not sum child threads.
type ContextUsage struct {
	First, Peak, Compactions int
	Stale                    bool
	Capacity                 int
	Latest, Total            TokenBreakdown
	EstimatedCost            float64
	// Cost splits EstimatedCost, from the same pass.
	Cost CostFigures
}

type usageLine struct {
	Type    string `json:"type"`
	Payload struct {
		Type  string `json:"type"`
		Model string `json:"model"`
		Info  *struct {
			Latest   TokenBreakdown `json:"last_token_usage"`
			Total    TokenBreakdown `json:"total_token_usage"`
			Capacity int            `json:"model_context_window"`
		} `json:"info"`
	} `json:"payload"`
}

// ReadContextUsage reads cumulative snapshots, never sums token_count events.
// gx measures request input, which differs from Codex's input+output context display.
func ReadContextUsage(path string) (ContextUsage, error) {
	var state usageState
	err := scanLines(path, state.add)
	return state.result, err
}

// usageState builds a ContextUsage one rollout line at a time.
type usageState struct {
	result       ContextUsage
	priceRequest func(Request) costfigures.ReplyCost
	requests     requestCounter
	// previous is the signature of the last request reading.
	previous string
}

func (s *usageState) add(line usageLine) {
	if line.Type == "turn_context" {
		s.requests.model = line.Payload.Model
		return
	}
	if line.Type == "compacted" {
		s.result.Compactions++
		s.result.Stale = true
		return
	}
	info := line.Payload.Info
	if line.Type != "event_msg" || line.Payload.Type != "token_count" || info == nil {
		return
	}
	if info.Capacity > 0 {
		s.result.Capacity = info.Capacity
	}
	if info.Total.Total > 0 {
		s.result.Total = info.Total
	}
	if s.priceRequest != nil {
		var prompt int
		if info.Latest.Input != nil {
			prompt = int(*info.Latest.Input)
		}
		if r, grew := s.requests.advance(info.Total, prompt); grew {
			cost := s.priceRequest(r)
			s.result.EstimatedCost += cost.Costs.Total()
			s.result.Cost.add(r, cost)
		}
	}
	// Codex can emit a local estimate with input=0 after compaction. Keep the
	// last request reading and its stale marker until a fresh request arrives.
	if info.Latest.Input == nil || *info.Latest.Input <= 0 {
		return
	}
	// Spending-only updates can change totals while retaining the old request.
	// They must not clear a compaction's stale marker.
	signature, _ := json.Marshal(info.Latest)
	if string(signature) == s.previous {
		return
	}
	s.previous = string(signature)
	input := int(*info.Latest.Input)
	if s.result.First == 0 {
		s.result.First = input
	}
	s.result.Peak = max(s.result.Peak, input)
	s.result.Latest = info.Latest
	s.result.Stale = false
}
