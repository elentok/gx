package ticketspec

import "github.com/elentok/gx/tickets"

// SplitLimitTokens is the most work one implement ticket should hold. It is an
// experiment: retune it after 2 or 3 epics.
const SplitLimitTokens = 60_000

// VerifySplitLimitTokens is the most work one verify part should hold. It is
// below SplitLimitTokens because a verify session cannot fork: it is stopped at
// the context cap and leaves the rest to new tickets.
const VerifySplitLimitTokens = 45_000

// Per-item estimates for a verify part. A part's expected tokens are
// VerifyPartBaseTokens plus its items; verify-plan packs parts under
// VerifySplitLimitTokens. The ensure-verify stub window is a separate value.
const (
	WebFlowTokens        = 10_000
	CLICheckTokens       = 3_000
	GoTestRunTokens      = 4_000
	SkillQuoteTokens     = 2_000
	MockStateTokens      = 14_000 // includes seeding, fixture start and web-build for the state
	VerifyPartBaseTokens = 25_000 // fixture start and the ticket read

	// The collect ticket reads every part's report: a base plus a cost per part.
	VerifyCollectBaseTokens = 35_000
	VerifyCollectPartTokens = 3_500
)

func collectTokens(parts int) int {
	return VerifyCollectBaseTokens + parts*VerifyCollectPartTokens
}

// FallbackPrefixTokens stands in for a ticket's prefix when none was stamped.
const FallbackPrefixTokens = 48_000

// IsOverrun reports whether work used far more than a ticket's budget: above
// twice the expected context window. A ticket without a budget never is.
func IsOverrun(work, expected int) bool {
	return expected > 0 && work > 2*expected
}

// Work returns the ticket's own work: its actual context window minus the
// prefix every session starts with. A ticket without a stamped prefix uses
// FallbackPrefixTokens, and approximate reports that. Work is never negative.
func Work(t tickets.Ticket) (work int, approximate bool) {
	prefix := t.PrefixTokens
	if prefix <= 0 {
		prefix = FallbackPrefixTokens
		approximate = true
	}
	return max(t.ActualContextWindow-prefix, 0), approximate
}
