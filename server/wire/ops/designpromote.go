package ops

// Refusal reasons of designs promote, beside the unknown, not-map, not-uncharted
// and empty-prompt ones.
const (
	// ReasonPromoteMilestone: the map belongs to a Milestone.
	ReasonPromoteMilestone = "promote-milestone-map"
	// ReasonPromoteNameTaken: the Initiative cannot take the Design's name.
	ReasonPromoteNameTaken = "promote-name-taken"
	// ReasonPromoteCopyUnwritable: the saved copy of the inputs cannot be written.
	ReasonPromoteCopyUnwritable = "promote-copy-unwritable"
	// ReasonPromoteDesignDeleted is not a refusal: the Design was deleted and
	// the Initiative was not created, so asking again cannot work.
	ReasonPromoteDesignDeleted = "promote-design-deleted"
	// ReasonPromoteUnfinished: a map with an unfinished promote cannot be
	// deleted, and its design sessions cannot be resumed or switched.
	ReasonPromoteUnfinished = "promote-unfinished"
	// ReasonPromoteNothingToRetry: the address has no unfinished promote.
	ReasonPromoteNothingToRetry = "promote-nothing-to-retry"
)

// DesignRetryPromoteRequest is the body of POST /v1/designs/promote-retry. Epic
// is the address of an unfinished promote. The answer is a wire.SessionResult.
type DesignRetryPromoteRequest struct {
	Epic string `json:"epic"`
}

// DesignPromoteRequest is the body of POST /v1/designs/promote. Epic is the map
// epic's address ("project:epic"). The answer is a wire.SessionResult.
type DesignPromoteRequest struct {
	Epic     string `json:"epic"`
	Findings string `json:"findings"`
}
