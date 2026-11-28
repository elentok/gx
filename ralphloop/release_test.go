package ralphloop

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// reportBlock does what `gx tickets block` records for ticket 01.
func reportBlock(path string) error {
	_, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventIterationBlocked, Blocker: "gx:epic/02"})
	if err != nil {
		return err
	}
	return schema.UpdateTicket(path, func(tk *schema.Ticket) {
		tk.IterationStatus = schema.IterationStatusBlocked
	})
}

func TestFinishIteration_BlockReport(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		commits []string
		dirty   []git.Change
		// reason is what a pause must name; "" means the claim is released.
		reason string
	}{
		{name: "nothing built releases the claim"},
		{name: "a commit pauses", commits: []string{"epic/01: half done"}, reason: "epic/01: half done"},
		{name: "a dirty file pauses", dirty: []git.Change{{Path: "stray.txt"}}, reason: "stray.txt"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			scratchDir := fixture.WriteEpic(t, "epic", map[string]string{
				"01-a.md": "---\nid: \"01\"\nstatus: claimed\ntype: implement\n---\n# A\n",
				"02-b.md": "---\nid: \"02\"\nstatus: open\ntype: implement\n---\n# B\n",
			})
			path := filepath.Join(scratchDir, "epic", "issues", "01-a.md")

			d, prompts, removed := fakes.FakeDeps()
			d.CommitsAhead = func(string, string, string) (int, error) { return len(tc.commits), nil }
			d.CommitSubjects = func(string, string, string) ([]string, error) { return tc.commits, nil }
			d.UncommittedChanges = func(string) ([]git.Change, error) { return tc.dirty, nil }
			var deleted []string
			d.DeleteBranch = func(_, branch string) error {
				deleted = append(deleted, branch)
				return nil
			}
			stops := 0
			fakes.OnRunnerStop(d, func(agentrunner.Session) { stops++ })
			fakes.OnRunnerPrompt(d, func(agentrunner.Session, string) error { return reportBlock(path) })

			out := driveIteration(t, d, scratchDir, path, runlog.NoopEventSink{}, func(o *OneIteration) {
				o.StallNudgeDelay = time.Nanosecond
			})

			if len(*prompts) != 1 {
				t.Errorf("prompts = %v, want the launch only: no stall nudge", *prompts)
			}
			got := fixture.MustParse(t, path)
			logged, _, err := runlog.ReadEvents(scratchDir, "epic")
			if err != nil {
				t.Fatal(err)
			}
			released := slices.ContainsFunc(logged, func(e runlog.Event) bool {
				return e.Type == string(events.ClaimReleased) && strings.Contains(e.Reason, "gx:epic/02")
			})
			if tc.reason == "" {
				if !out.Released || out.Merged {
					t.Errorf("outcome = %+v, want released", out)
				}
				if got.Status != schema.StatusOpen || got.IterationStatus != "" || got.PauseReason != "" ||
					!slices.Equal(got.BlockedBy, []schema.TicketID{"02"}) {
					t.Errorf("status %q, iteration_status %q, pause %q, blocked_by %v", got.Status, got.IterationStatus, got.PauseReason, got.BlockedBy)
				}
				if len(*removed) != 1 || len(deleted) != 1 || stops != 1 || !released {
					t.Errorf("removed %v, deleted %v, stops %d, released logged %v", *removed, deleted, stops, released)
				}
				return
			}
			if out.Released || out.Status == "" || !strings.Contains(out.Reason, tc.reason) {
				t.Errorf("outcome = %+v, want a pause naming %q", out, tc.reason)
			}
			if got.Status != schema.StatusPaused || len(got.BlockedBy) != 0 {
				t.Errorf("status %q, blocked_by %v, want paused and unchanged", got.Status, got.BlockedBy)
			}
			if len(*removed) != 0 || len(deleted) != 0 || stops != 0 || released {
				t.Errorf("removed %v, deleted %v, stops %d, released logged %v; want nothing", *removed, deleted, stops, released)
			}
		})
	}
}

// A report made after the corrective retry is adopted like one made before it.
func TestFinishIteration_BlockReportAfterRetryReleases(t *testing.T) {
	t.Parallel()
	scratchDir, path := finishFixture(t)
	d, _, _ := fakes.FakeDeps()
	d.CommitsAhead = func(string, string, string) (int, error) { return 0, nil }
	d.ReadUnexecutedToolCall = func(string, string) (bool, error) { return true, nil }
	prompts := 0
	fakes.OnRunnerPrompt(d, func(agentrunner.Session, string) error {
		if prompts++; prompts < 2 {
			return nil
		}
		return reportBlock(path)
	})

	if out := driveIteration(t, d, scratchDir, path, runlog.NoopEventSink{}); !out.Released {
		t.Errorf("outcome = %+v, want released", out)
	}
}
