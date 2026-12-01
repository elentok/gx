package judges_test

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

type storeProjects string

func (s storeProjects) Dir(project string) (string, error) {
	return filepath.Join(string(s), project), nil
}

func (s storeProjects) ProjectFile(string) (config.ProjectFile, error) {
	return config.ProjectFile{}, nil
}

func failure(t *testing.T, store, currentJudge string) (string, bool) {
	t.Helper()
	reason, failed, err := judges.New(judges.Deps{Projects: storeProjects(store)}).Failure(currentJudge)
	if err != nil {
		t.Fatal(err)
	}
	return reason, failed
}

func TestFailure_IsReadFromTheCurrentJudge(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		opts   servertest.TicketOpts
		reason string
		failed bool
	}{
		"retries used up": {servertest.TicketOpts{PauseReason: "retry-exhausted"}, "the judge saved no result", true},
		"cancelled":       {servertest.TicketOpts{Status: "cancelled"}, "cancelled", true},
		"another pause":   {servertest.TicketOpts{PauseReason: "blocked-pane"}, "", false},
		"running":         {servertest.TicketOpts{Status: "claimed"}, "", false},
		"done":            {servertest.TicketOpts{Status: "done"}, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			c.opts.Type = "judge"
			write(t, store, tickets.OneOffsEpic, "01", "judge", c.opts)
			path := filepath.Join(store, "proj", tickets.OneOffsEpic, "issues", "01-judge.md")
			if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{
				Type: ticketlog.EventPauseRepair, By: "gx", Reason: "the judge saved no result",
			}); err != nil {
				t.Fatal(err)
			}

			reason, failed := failure(t, store, judge.String())
			if reason != c.reason || failed != c.failed {
				t.Errorf("failure = %q, %v; want %q, %v", reason, failed, c.reason, c.failed)
			}
		})
	}
}

func TestFailure_WithoutACurrentJudgeIsNotFailed(t *testing.T) {
	t.Parallel()
	if reason, failed := failure(t, t.TempDir(), ""); failed || reason != "" {
		t.Errorf("failure = %q, %v; want none", reason, failed)
	}
}
