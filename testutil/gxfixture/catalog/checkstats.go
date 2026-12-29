package catalog

import "github.com/elentok/gx/testutil/gxfixture/checkseed"

// check-stats*: the Checks section of the Stats page, one scenario per mock state.
func init() {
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
