package candidates_test

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
)

func TestRecordableSource(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "ordinary"))
	backlog := filepath.Join(project, "later")
	testutil.Mkdir(t, backlog)
	testutil.WriteFile(t, backlog, "ticket.md", "---\nkind: backlog\n---\n")

	for _, tc := range []struct {
		name, dir, epic string
		want            bool
	}{
		{"one-offs", project, tickets.OneOffsEpic, false},
		{"archived one-offs", project, tickets.ArchivedOneOffsEpic, false},
		{"follow-ups", project, tickets.FollowUpsEpic, false},
		{"archived follow-ups", project, tickets.ArchivedFollowUpsEpic, false},
		{"backlog", project, "later", false},
		{"ordinary epic", project, "ordinary", true},
		{"unresolved project", "", "later", true},
		{"unresolved project, skipped name", "", tickets.OneOffsEpic, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := candidates.RecordableSource(tc.dir, tc.epic); got != tc.want {
				t.Errorf("RecordableSource(%q) = %v, want %v", tc.epic, got, tc.want)
			}
		})
	}
}
