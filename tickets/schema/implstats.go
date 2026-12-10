package schema

// ImplStepStats is the time, cost and tokens of each part of an
// implementation epic, as the epic's impl_step_stats holds them. A part with no
// done ticket is nil.
type ImplStepStats struct {
	Implementation     *ImplStepStat `yaml:"implementation,omitempty" json:"implementation,omitempty"`
	CodeReview         *ImplStepStat `yaml:"code_review,omitempty" json:"code_review,omitempty"`
	CodeReviewFixes    *ImplStepStat `yaml:"code_review_fixes,omitempty" json:"code_review_fixes,omitempty"`
	Verify             *ImplStepStat `yaml:"verify,omitempty" json:"verify,omitempty"`
	VerifyFixes        *ImplStepStat `yaml:"verify_fixes,omitempty" json:"verify_fixes,omitempty"`
	Merge              *ImplStepStat `yaml:"merge,omitempty" json:"merge,omitempty"`
	ConflictResolution *ImplStepStat `yaml:"conflict_resolution,omitempty" json:"conflict_resolution,omitempty"`
	CIFix              *ImplStepStat `yaml:"ci_fix,omitempty" json:"ci_fix,omitempty"`
}

// ImplStepStat is one part's numbers, summed over its done tickets.
type ImplStepStat struct {
	Tickets int `yaml:"tickets" json:"tickets"`
	// Seconds is the agent time of the part's tickets.
	Seconds int     `yaml:"seconds" json:"seconds"`
	Cost    float64 `yaml:"cost" json:"cost"`
	Tokens  int64   `yaml:"tokens" json:"tokens"`
	// Models splits Cost by model, over the tickets that stamped a split.
	Models ModelCosts `yaml:"models,omitempty" json:"models,omitempty"`
}

// IsZero reports whether no part has a ticket.
func (s ImplStepStats) IsZero() bool {
	for _, p := range s.Parts() {
		if *p != nil {
			return false
		}
	}
	return true
}

// HasModels reports whether any part has a model split.
func (s ImplStepStats) HasModels() bool {
	for _, p := range s.Parts() {
		if *p != nil && len((*p).Models) > 0 {
			return true
		}
	}
	return false
}

// Parts points at each part, in ImplPart order.
func (s *ImplStepStats) Parts() []**ImplStepStat {
	return []**ImplStepStat{
		&s.Implementation, &s.CodeReview, &s.CodeReviewFixes, &s.Verify,
		&s.VerifyFixes, &s.Merge, &s.ConflictResolution, &s.CIFix,
	}
}

// add counts one done ticket into s, allocating it when nil.
func (s *ImplStepStat) add(seconds int, cost float64, tokens int64, models ModelCosts) *ImplStepStat {
	if s == nil {
		s = &ImplStepStat{}
	}
	s.Tickets++
	s.Seconds += seconds
	s.Cost += cost
	s.Tokens += tokens
	s.Models = s.Models.Merge(models)
	return s
}

// Part names an implementation part for Add.
type ImplPart int

const (
	PartImplementation ImplPart = iota
	PartCodeReview
	PartCodeReviewFixes
	PartVerify
	PartVerifyFixes
	PartMerge
	PartConflictResolution
	PartCIFix
)

// Add counts one done ticket into part. The parts list in ImplPart order.
func (s *ImplStepStats) Add(part ImplPart, seconds int, cost float64, tokens int64, models ModelCosts) {
	dst := s.Parts()[part]
	*dst = (*dst).add(seconds, cost, tokens, models)
}
