package catalog

import "github.com/elentok/gx/testutil/gxfixture/checkseed"

// Scenarios for checks:
//   - check-stats*: the Checks section of the Stats page, one per mock state.
//   - checks-missing-logged-out: checks-missing with Claude logged out. It copies
//     checks-missing, which scenarios.go builds before any init runs.
func init() {
	loggedOut := Scenarios["checks-missing"]
	loggedOut.UseLoggedOutClaude()
	Scenarios["checks-missing-logged-out"] = loggedOut

	for name, shape := range map[string]string{
		"check-stats":         checkseed.Normal,
		"check-stats-gaps":    checkseed.Gaps,
		"check-stats-new":     checkseed.New,
		"check-stats-empty":   checkseed.Empty,
		"check-stats-notests": checkseed.NoTests,
	} {
		sc := Scenarios["ready"]
		sc.CheckRecords = shape
		Scenarios[name] = sc
	}
}
