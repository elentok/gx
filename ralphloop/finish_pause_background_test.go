package ralphloop

import (
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/transcript"
)

// A report written during any re-wait is adopted as one written during the
// first wait is.
func TestFinishIteration_ReportDuringReWait(t *testing.T) {
	t.Parallel()
	asking := func(tk *schema.Ticket) { tk.IterationStatus = schema.IterationStatusAsking }
	finished := func(tk *schema.Ticket) { tk.IterationStatus = schema.IterationStatusFinished }
	commitless := func(tk *schema.Ticket) {
		tk.IterationStatus, tk.Commitless = schema.IterationStatusFinished, true
	}
	const (
		retry      = "retry"
		background = "background wait"
		block      = "finish block"
	)
	tests := []struct {
		name, reWait string
		report       func(*schema.Ticket) // nil writes a block report
		commits      int                  // seen once the report is written
		blocks       int
		check        func(t *testing.T, out FinishOutcome, raw string)
	}{
		{name: "commits after background wait", reWait: background, report: finished, commits: 1, check: wantMerged},
		{name: "asking after background wait", reWait: background, report: asking, commits: 1, check: wantAsked},
		{name: "asking after finish block", reWait: block, report: asking, commits: 1, blocks: 1, check: wantAsked},
		{name: "unchecked units after retry", reWait: retry, report: finished, commits: 1, blocks: 1, check: wantMerged},
		{name: "unchecked units after background wait", reWait: background, report: finished, commits: 1, blocks: 1, check: wantMerged},
		{name: "commitless after background wait", reWait: background, report: commitless, check: wantMerged},
		{name: "blocked after finish block", reWait: block, blocks: 1, check: func(t *testing.T, out FinishOutcome, _ string) {
			if !out.Released {
				t.Errorf("outcome = %+v, want released", out)
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			typ := "implement"
			if tc.blocks > 0 {
				typ = "verify"
			}
			scratchDir, path := blockFixture(t, typ, "## Stories\n\n- Story 1\n")
			d, _, _ := fakes.FakeDeps()
			fakes.FakeRunner(d).PromptState = agentrunner.StateIdle
			var written atomic.Bool
			write := func() {
				written.Store(true)
				var err error
				if tc.report == nil {
					err = reportBlock(path)
				} else {
					err = ticketops.UpdateTicket(path, tc.report)
				}
				if err != nil {
					t.Errorf("writing report: %v", err)
				}
			}
			d.CommitsAhead = func(string, string, string) (int, error) {
				if written.Load() {
					return tc.commits, nil
				}
				return 0, nil
			}
			d.ReadUnexecutedToolCall = func(string, string) (bool, error) { return tc.reWait == retry, nil }
			var reads atomic.Int32
			if tc.reWait == background {
				// Live on the first read after the finish counts, resolved after.
				var counted atomic.Bool
				count := d.CommitsAhead
				d.CommitsAhead = func(a, b, c string) (int, error) { counted.Store(true); return count(a, b, c) }
				d.ReadBackgroundTasks = func(string, string) (transcript.BackgroundTaskReading, error) {
					status := transcript.BackgroundTaskResolved
					if counted.Load() {
						switch reads.Add(1) {
						case 1:
							status = transcript.BackgroundTaskOutstandingFresh
						case 2:
							write()
						}
					}
					return transcript.BackgroundTaskReading{Markers: []transcript.BackgroundTaskMarker{{TaskID: "task-1", Status: status}}}, nil
				}
			}
			fakes.OnRunnerPrompt(d, func(_ agentrunner.Session, text string) error {
				switch {
				case text == unexecutedToolCallCorrection:
					write()
				case strings.Contains(text, "no ## Verified entry"):
					if tc.reWait == block {
						write()
						return nil
					}
					verifyAll(path)
					return ticketops.UpdateTicket(path, finished)
				case tc.reWait == block:
					return ticketops.UpdateTicket(path, finished)
				}
				return nil
			})

			out := driveIteration(t, d, scratchDir, path, &fakes.RecordingSink{})

			if !written.Load() {
				t.Fatalf("the %s never happened", tc.reWait)
			}
			if n := countEvents(t, scratchDir, "finish-blocked"); n != tc.blocks {
				t.Errorf("finish-blocked events = %d, want %d", n, tc.blocks)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			tc.check(t, out, string(raw))
		})
	}
}

func wantAsked(t *testing.T, out FinishOutcome, raw string) {
	t.Helper()
	if out.Merged {
		t.Errorf("outcome = %+v, want paused with nothing picked", out)
	}
	fakes.AssertRawPaused(t, raw, schema.PauseClassAnswer, schema.PauseSelfReported)
}

func wantMerged(t *testing.T, out FinishOutcome, raw string) {
	t.Helper()
	if !out.Merged || !strings.Contains(raw, "status: done") {
		t.Errorf("outcome = %+v, want done:\n%s", out, raw)
	}
}
