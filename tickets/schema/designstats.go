package schema

// DesignStats is what a measurement of a Design's transcripts and map found.
type DesignStats struct {
	// Timed says whether the transcripts show where the Design's spec and ticket
	// writing started and, by a publish or branch mark, that it ended after the
	// spec.
	Timed   bool
	Steps   DesignStepStats
	Writers DesignWriterStats
	Faults  DesignFaults
}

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
	// Tokens counts input, output, cache read and cache write. A Codex input
	// already includes both cache counts.
	Tokens int `yaml:"tokens" json:"tokens"`
}

// Over is s laid over saved: what s measured replaces the saved value, and what
// it could not measure keeps it, as the transcripts may be gone by now.
func (s DesignStepStats) Over(saved DesignStepStats) DesignStepStats {
	return DesignStepStats{
		Spec:          s.Spec.over(saved.Spec),
		ClaimCheck:    s.ClaimCheck.over(saved.ClaimCheck),
		Review:        s.Review.over(saved.Review),
		TicketWriting: s.TicketWriting.over(saved.TicketWriting),
	}
}

func (s *DesignStepStat) over(saved *DesignStepStat) *DesignStepStat {
	if s == nil {
		return saved
	}
	out := *s
	if out.Seconds == nil && saved != nil {
		out.Seconds = saved.Seconds
	}
	return &out
}
