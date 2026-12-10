package wire

// CostStep is one part of a Design or of a Slice. A number is absent when the
// part could not be measured, never zero by default.
type CostStep struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Tickets counts the part's done tickets; absent for a Design part other
	// than the Retro.
	Tickets *int `json:"tickets,omitempty"`
	// Seconds is agent time.
	Seconds *int     `json:"seconds,omitempty"`
	Cost    *float64 `json:"cost,omitempty"`
	Tokens  *int64   `json:"tokens,omitempty"`
	// Estimate marks a number taken from a time window, not from a stamp.
	Estimate bool `json:"estimate,omitempty"`
	// Models splits Cost by model, the biggest first. Their sum can be below
	// Cost: a recorded conversation, or a ticket with no split, is in none.
	Models []ModelCost `json:"models,omitempty"`
}

// ModelCost is one model's part of a step's cost.
type ModelCost struct {
	Model string  `json:"model"`
	Cost  float64 `json:"cost"`
}

// DesignCosts is the Design half of an epic's costs page.
type DesignCosts struct {
	Address string     `json:"address"`
	Steps   []CostStep `json:"steps"`
	// AgentTime and Cost add up the measured steps; Partial is set when a step
	// is missing, so they undercount.
	AgentTime int     `json:"agent_time"`
	Cost      float64 `json:"cost"`
	Partial   bool    `json:"partial,omitempty"`
	// WallClock runs from design_started_at to completed_at, or to now.
	WallClock int `json:"wall_clock,omitempty"`
	// Faults holds the Design's fault counts that are saved.
	Faults map[string]int `json:"faults,omitempty"`
}

// SliceCosts is one implementation epic's costs.
type SliceCosts struct {
	Address   string     `json:"address"`
	Title     string     `json:"title,omitempty"`
	Steps     []CostStep `json:"steps"`
	AgentTime int        `json:"agent_time"`
	Cost      float64    `json:"cost"`
	Tokens    *int64     `json:"tokens,omitempty"`
	// WallClock runs from queued_at to merged_at, or to now while it runs.
	WallClock    int  `json:"wall_clock,omitempty"`
	LinesChanged *int `json:"lines_changed,omitempty"`
	// CostPer1kLines is absent without a line count.
	CostPer1kLines *float64 `json:"cost_per_1k_lines,omitempty"`
	// ReworkRatio is fix cost over implementation cost; absent without both.
	ReworkRatio *float64 `json:"rework_ratio,omitempty"`
	// HadCodex means Codex subagents are not in Cost.
	HadCodex bool `json:"had_codex,omitempty"`
	Merged   bool `json:"merged,omitempty"`
}

// EpicCosts is the /v1/epics/costs payload.
type EpicCosts struct {
	Address string       `json:"address"`
	Design  *DesignCosts `json:"design,omitempty"`
	Slices  []SliceCosts `json:"slices"`
	// Total adds the Design and every Slice.
	TotalCost      float64 `json:"total_cost"`
	TotalAgentTime int     `json:"total_agent_time"`
	TotalWallClock int     `json:"total_wall_clock,omitempty"`
	HadCodex       bool    `json:"had_codex,omitempty"`
	// Partial is set when any Design step is missing or any Slice lacks stamps.
	Partial bool `json:"partial,omitempty"`
}
