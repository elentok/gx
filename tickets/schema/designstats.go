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
	// Chart is the time before the first ticket was resolved. Tickets is the
	// rest of the time before the spec, and TicketTypes splits it by ticket
	// type (research, prototype, grilling) from each ticket's claimed_at to
	// done_at, so it is an estimate. SpecGrilling and FindingsGrilling are the
	// Person's answers to the spec writer's questions and to the review's
	// findings.
	Chart            *DesignStepStat            `yaml:"chart,omitempty" json:"chart,omitempty"`
	Tickets          *DesignStepStat            `yaml:"tickets,omitempty" json:"tickets,omitempty"`
	TicketTypes      map[string]*DesignStepStat `yaml:"ticket_types,omitempty" json:"ticket_types,omitempty"`
	SpecGrilling     *DesignStepStat            `yaml:"spec_grilling,omitempty" json:"spec_grilling,omitempty"`
	FindingsGrilling *DesignStepStat            `yaml:"findings_grilling,omitempty" json:"findings_grilling,omitempty"`
	Spec             *DesignStepStat            `yaml:"spec,omitempty" json:"spec,omitempty"`
	ClaimCheck       *DesignStepStat            `yaml:"claim_check,omitempty" json:"claim_check,omitempty"`
	Review           *DesignStepStat            `yaml:"review,omitempty" json:"review,omitempty"`
	TicketWriting    *DesignStepStat            `yaml:"ticket_writing,omitempty" json:"ticket_writing,omitempty"`
}

// IsZero reports whether no step was measured.
func (s DesignStepStats) IsZero() bool {
	return s.Chart == nil && s.Tickets == nil && len(s.TicketTypes) == 0 && s.SpecGrilling == nil &&
		s.FindingsGrilling == nil && s.Spec == nil && s.ClaimCheck == nil && s.Review == nil && s.TicketWriting == nil
}

// DesignStepStat is one step's numbers.
type DesignStepStat struct {
	// Seconds is the step's active time, nil when the step has no bounds.
	Seconds *int    `yaml:"seconds,omitempty" json:"seconds,omitempty"`
	Cost    float64 `yaml:"cost" json:"cost"`
	// Tokens counts input, output, cache read and cache write. A Codex input
	// already includes both cache counts.
	Tokens int `yaml:"tokens" json:"tokens"`
	// Models splits Cost by model.
	Models ModelCosts `yaml:"models,omitempty" json:"models,omitempty"`
}

// Over is s laid over saved: what s measured replaces the saved value, and what
// it could not measure keeps it, as the transcripts may be gone by now.
func (s DesignStepStats) Over(saved DesignStepStats) DesignStepStats {
	types := map[string]*DesignStepStat{}
	for k, v := range saved.TicketTypes {
		types[k] = v
	}
	for k, v := range s.TicketTypes {
		types[k] = v.over(saved.TicketTypes[k])
	}
	if len(types) == 0 {
		types = nil
	}
	return DesignStepStats{
		Chart:            s.Chart.over(saved.Chart),
		Tickets:          s.Tickets.over(saved.Tickets),
		TicketTypes:      types,
		SpecGrilling:     s.SpecGrilling.over(saved.SpecGrilling),
		FindingsGrilling: s.FindingsGrilling.over(saved.FindingsGrilling),
		Spec:             s.Spec.over(saved.Spec),
		ClaimCheck:       s.ClaimCheck.over(saved.ClaimCheck),
		Review:           s.Review.over(saved.Review),
		TicketWriting:    s.TicketWriting.over(saved.TicketWriting),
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
