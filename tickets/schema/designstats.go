package schema

// DesignStepStats is the time, cost and tokens of each step of a Design, as the
// map's design_step_stats holds them. A step that cannot be measured is nil.
type DesignStepStats struct {
	Spec          *DesignStepStat `yaml:"spec,omitempty" json:"spec,omitempty"`
	ClaimCheck    *DesignStepStat `yaml:"claim_check,omitempty" json:"claim_check,omitempty"`
	Review        *DesignStepStat `yaml:"review,omitempty" json:"review,omitempty"`
	TicketWriting *DesignStepStat `yaml:"ticket_writing,omitempty" json:"ticket_writing,omitempty"`
}

// DesignStepStat is one step's numbers.
type DesignStepStat struct {
	// Seconds is the step's active time, nil when the step has no bounds.
	Seconds *int    `yaml:"seconds,omitempty" json:"seconds,omitempty"`
	Cost    float64 `yaml:"cost" json:"cost"`
	Tokens  int     `yaml:"tokens" json:"tokens"`
}
