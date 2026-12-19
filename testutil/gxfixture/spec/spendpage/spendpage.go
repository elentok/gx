// Package spendpage builds the spend-page scenario.
package spendpage

import (
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// Scenario is a server whose Spend page reads seeded limit readings and
// Claude transcripts through the real startup fill. --shape picks the readings
// (see limitseed.SpendPageShapes).
func Scenario() spec.Scenario {
	return spec.Scenario{
		// The import step runs once per project, so one project must exist.
		Projects:   []string{limitseed.Project},
		LimitBurn:  true,
		LimitShape: "desktop",
		ClaudePoll: true,
		// The named Chat session of the desktop shape's bar dialog.
		Conversations: limitseed.SessionsConversations,
		// The seeded transcripts go through the real import and fill at start.
		PendingMigrations: []string{"spend-store-import"},
		Restart:           &spec.RestartSpec{StartsUp: true},
	}
}
