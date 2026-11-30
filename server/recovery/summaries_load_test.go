package recovery

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/runlog"
)

func TestCountGxEvents_CountsOnlyAfterLatestStartOver(t *testing.T) {
	// The ticket-reset line is the legacy name of a start-over.
	for _, startOver := range []string{"ticket-started-over", "ticket-reset"} {
		t.Run(startOver, func(t *testing.T) {
			scratch := t.TempDir()
			path := runlog.RunLogPath(scratch, "epic")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			log := `{"time":"2026-01-01T00:00:00Z","type":"human-relaunch","ticket":"01"}
{"time":"2026-01-02T00:00:00Z","type":"` + startOver + `","ticket":"01"}
{"time":"2026-01-03T00:00:00Z","type":"stale-pane-closed","ticket":"01"}
{"time":"2026-01-04T00:00:00Z","type":"` + startOver + `","ticket":"01"}
{"time":"2026-01-05T00:00:00Z","type":"prompt-nudged","ticket":"01"}
{"time":"2026-01-06T00:00:00Z","type":"` + startOver + `","ticket":"02"}
`
			if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
				t.Fatal(err)
			}
			evs, _, err := runlog.ReadEvents(scratch, "epic")
			if err != nil {
				t.Fatal(err)
			}
			if got, want := countGxEvents(evs, "01", time.Time{}), (gxCounts{resends: 1}); got != want {
				t.Errorf("counts = %+v, want %+v", got, want)
			}
			since := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
			if got := countGxEvents(evs, "01", since); got != (gxCounts{}) {
				t.Errorf("counts after the previous gx entry = %+v, want zero", got)
			}
		})
	}
}

// A run log written before finish-blocked, skills-refreshed and launch-retried
// existed still reads, and its counts for the new events are zero.
func TestCountGxEvents_RunLogWithoutNewEventsLoadsUnchanged(t *testing.T) {
	scratch := t.TempDir()
	path := runlog.RunLogPath(scratch, "epic")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const old = `{"time":"2026-01-02T03:04:05Z","type":"iteration-started","ticket":"01"}
{"time":"2026-01-02T03:05:05Z","type":"prompt-nudged","ticket":"01"}
{"time":"2026-01-02T03:06:05Z","type":"launch-failed","ticket":"01","reason":"boom"}
`
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	evs, ok, err := runlog.ReadEvents(scratch, "epic")
	if err != nil || !ok || len(evs) != 3 {
		t.Fatalf("ReadEvents = %d events, ok=%v, err=%v", len(evs), ok, err)
	}
	c := countGxEvents(evs, "01", time.Time{})
	if c.resends != 1 || c.launchFailures != 1 {
		t.Errorf("counts = %+v, want one resend and one launch failure", c)
	}
	if c.finishBlocks != 0 || c.refreshes != 0 || c.retries != 0 {
		t.Errorf("new-event counts = %+v, want zero", c)
	}
	if got := gxWentWrong(c); got != "1 prompt resend, 1 launch failure" {
		t.Errorf("went wrong = %q", got)
	}
}
