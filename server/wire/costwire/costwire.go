// Package costwire is the cost breakdown of a session's usage.
package costwire

// Roles of a model in a conversation.
const (
	RoleMain     = "main"
	RoleSubagent = "subagent"
	RoleBoth     = "both"
)

// Kind is one token kind's tokens and dollars. PricePerMillion is set only
// when one model priced every token of the kind at one rate.
type Kind struct {
	Tokens          int64    `json:"tokens"`
	Dollars         float64  `json:"dollars"`
	PricePerMillion *float64 `json:"price_per_million,omitempty"`
}

// Model is one model a session used.
type Model struct {
	// Name is the model as the transcript gives it.
	Name    string  `json:"name"`
	Dollars float64 `json:"dollars"`
	Tokens  int64   `json:"tokens"`
	Role    string  `json:"role"`
	// FallbackRow names the price row used when the table has none for the model.
	FallbackRow string `json:"fallback_row,omitempty"`
}

// Breakdown is where a session's estimated cost came from. Its kinds, its
// models and the main plus subagent dollars each add up to the total.
type Breakdown struct {
	Input      Kind `json:"input"`
	CacheRead  Kind `json:"cache_read"`
	CacheWrite Kind `json:"cache_write"`
	Output     Kind `json:"output"`
	// Write1hTokens are the cache-write tokens priced at the one-hour rate. They
	// are sent only when the write row mixes one-hour and other writes.
	Write1hTokens int64 `json:"write_1h_tokens,omitempty"`
	// LongPromptReplies counts replies priced at the long-prompt rate.
	LongPromptReplies int `json:"long_prompt_replies,omitempty"`
	// ReasoningTokens is how many output tokens were reasoning, a subset of
	// output. Only Codex reports it.
	ReasoningTokens *int64 `json:"reasoning_tokens,omitempty"`
	// Models are the models used, biggest dollars first.
	Models          []Model `json:"models"`
	MainDollars     float64 `json:"main_dollars"`
	SubagentDollars float64 `json:"subagent_dollars"`
	PricesRead      string  `json:"prices_read"`
}
