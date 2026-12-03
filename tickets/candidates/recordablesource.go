package candidates

import (
	"path/filepath"

	"github.com/elentok/gx/tickets"
)

// RecordableSource reports whether a follow-up records epic, of the project at
// projectDir, as a source epic. The one-offs and follow-ups epics, archived or
// not, and backlogs are not recorded: they never block (BlocksSourced). With no
// projectDir only the name can tell, so a backlog is recorded.
func RecordableSource(projectDir, epic string) bool {
	switch epic {
	case tickets.OneOffsEpic, tickets.ArchivedOneOffsEpic, tickets.FollowUpsEpic, tickets.ArchivedFollowUpsEpic:
		return false
	}
	return projectDir == "" || !tickets.IsBacklogEpic(filepath.Join(projectDir, epic))
}
