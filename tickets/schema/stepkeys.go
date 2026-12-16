package schema

// Step keys are the stable names of the steps Epic costs and Spend report.
const (
	KeyChart              = "chart"
	KeyTickets            = "tickets"
	KeySpec               = "spec"
	KeySpecGrilling       = "spec_grilling"
	KeyClaimCheck         = "claim_check"
	KeyReview             = "review"
	KeyFindingsGrilling   = "findings_grilling"
	KeyTicketWriting      = "ticket_writing"
	KeyImplementation     = "implementation"
	KeyCodeReview         = "code_review"
	KeyCodeReviewFixes    = "code_review_fixes"
	KeyVerify             = "verify"
	KeyVerifyFixes        = "verify_fixes"
	KeyMerge              = "merge"
	KeyConflictResolution = "conflict_resolution"
	KeyCIFix              = "ci_fix"
	KeyRetro              = "retro"
)

// DesignStepKeys lists the Design steps, in Epic costs order.
var DesignStepKeys = []string{
	KeyChart, KeyTickets, KeySpec, KeySpecGrilling, KeyClaimCheck,
	KeyReview, KeyFindingsGrilling, KeyTicketWriting,
}

// SliceStepKeys lists the Slice steps, in Epic costs order.
var SliceStepKeys = []string{
	KeyImplementation, KeyCodeReview, KeyCodeReviewFixes, KeyVerify,
	KeyVerifyFixes, KeyMerge, KeyConflictResolution, KeyCIFix,
}

var stepLabels = map[string]string{
	KeyChart: "Charting", KeyTickets: "Tickets by type", KeySpec: "Spec",
	KeySpecGrilling: "Spec grilling", KeyClaimCheck: "Claim check", KeyReview: "Spec review",
	KeyFindingsGrilling: "Findings grilling", KeyTicketWriting: "Creating tickets",
	KeyImplementation: "Implementation", KeyCodeReview: "Code review",
	KeyCodeReviewFixes: "Code review fixes", KeyVerify: "Verify", KeyVerifyFixes: "Verify fixes",
	KeyMerge: "Merge", KeyConflictResolution: "Conflict resolution", KeyCIFix: "CI fix",
	KeyRetro: "Retro",
}

// StepLabel returns the Epic costs label of a step key, or "" for an unknown key.
func StepLabel(key string) string { return stepLabels[key] }

// IsStepLabel reports whether name is the label of a step.
func IsStepLabel(name string) bool {
	for _, l := range stepLabels {
		if l == name {
			return true
		}
	}
	return false
}

// StepKeyOfReported maps a value `gx agent step` reports to its step key. The
// plain Design group (branch, done, unknown values) has no key: ok is false.
func StepKeyOfReported(step DesignStep) (key string, ok bool) {
	switch step {
	case StepChart:
		return KeyChart, true
	case StepResolveTickets:
		return KeyTickets, true
	case StepSpec:
		return KeySpec, true
	case StepReview:
		return KeyReview, true
	case StepGrillFindings:
		return KeyFindingsGrilling, true
	case StepCreateTickets:
		return KeyTicketWriting, true
	}
	return "", false
}
