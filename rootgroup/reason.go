package rootgroup

// Reason says why an identifiable contribution is counted under Other.
type Reason string

const (
	// ReasonNone is for a contribution that has an assigned group.
	ReasonNone Reason = ""
	// ReasonLineage is a response whose root is missing or conflicting.
	ReasonLineage Reason = "missing or conflicting lineage"
	// ReasonMissingOpening is a known root with no meaningful opening.
	ReasonMissingOpening Reason = "missing opening"
	// ReasonUnmarkedAutomation is an unrecognized SDK launch or an
	// ordinary-text CLI opening in the queue workspace.
	ReasonUnmarkedAutomation Reason = "unmarked automation"
	// ReasonUnknownLaunch is every other unresolved root.
	ReasonUnknownLaunch Reason = "unknown launch"
)

// OtherReason is the one reason for a contribution counted under Other.
// Unresolved lineage wins; otherwise the root's evidence decides.
func OtherReason(lineageResolved bool, ev Evidence) Reason {
	switch {
	case !lineageResolved:
		return ReasonLineage
	case !ev.HasOpening:
		return ReasonMissingOpening
	case ev.SDK, ev.Command == "" && ev.InQueueWorktree:
		return ReasonUnmarkedAutomation
	}
	return ReasonUnknownLaunch
}
