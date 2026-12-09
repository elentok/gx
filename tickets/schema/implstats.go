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
}

// IsZero reports whether no part has a ticket.
func (s ImplStepStats) IsZero() bool { return s == ImplStepStats{} }

// add counts one done ticket into s, allocating it when nil.
func (s *ImplStepStat) add(seconds int, cost float64, tokens int64) *ImplStepStat {
	if s == nil {
		s = &ImplStepStat{}
	}
	s.Tickets++
	s.Seconds += seconds
	s.Cost += cost
	s.Tokens += tokens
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

// Add counts one done ticket into part.
func (s *ImplStepStats) Add(part ImplPart, seconds int, cost float64, tokens int64) {
	dst := map[ImplPart]**ImplStepStat{
		PartImplementation:     &s.Implementation,
		PartCodeReview:         &s.CodeReview,
		PartCodeReviewFixes:    &s.CodeReviewFixes,
		PartVerify:             &s.Verify,
		PartVerifyFixes:        &s.VerifyFixes,
		PartMerge:              &s.Merge,
		PartConflictResolution: &s.ConflictResolution,
		PartCIFix:              &s.CIFix,
	}[part]
	*dst = (*dst).add(seconds, cost, tokens)
}
