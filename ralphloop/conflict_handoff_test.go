package ralphloop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"

	"github.com/elentok/gx/ralphloop/ticketops"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets/schema"
)

// TestConflictResolutionHandoff covers what gx does with the conflict-resolution
// child once its agent exits, for both a fresh resolver (resolveCherryPickConflict)
// and one reattached after a restart (cherryPickWithConflictResolution).
func TestConflictResolutionHandoff(t *testing.T) {
	t.Parallel()

	const childFile = "03a-conflict-resolution.md"
	const childFrontmatter = "---\nid: \"03a\"\nstatus: claimed\ntype: conflict-resolution\nparent: \"03\"\n---\n# Conflict resolution for 03\n"

	cases := []struct {
		name string
		// edit is the agent's own change to the child ticket while it works.
		edit            func(t *testing.T, path string)
		stillConflicted bool
		wantChild       schema.Status
		wantFreshErr    func(error) bool
	}{
		{
			name: "invalid child status with a clean pick ends done",
			edit: func(t *testing.T, path string) {
				raw := fixture.MustRead(t, path)
				if err := os.WriteFile(path, []byte(strings.Replace(raw, "status: claimed", "status: resolved", 1)), 0644); err != nil {
					t.Fatalf("WriteFile: %v", err)
				}
			},
			wantChild: schema.StatusDone,
		},
		{
			name:      "valid claimed child with a clean pick closes done",
			edit:      func(*testing.T, string) {},
			wantChild: schema.StatusDone,
		},
		{
			name:            "pick still conflicted is not closed done",
			edit:            func(*testing.T, string) {},
			stillConflicted: true,
			// A fresh resolver pauses its child paused (repair); a reattached one
			// leaves the child claimed and just fails the iteration.
			wantChild:    schema.StatusClaimed,
			wantFreshErr: func(err error) bool { return errors.Is(err, errConflictResolutionUnresolved) },
		},
	}

	for _, tc := range cases {
		for _, path := range []string{"fresh", "reattached"} {
			for _, readable := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%s/transcript=%v", path, tc.name, readable), func(t *testing.T) {
					t.Parallel()
					d, _, _ := fakes.FakeDeps()
					p := conflictParams(t, t.TempDir())
					home := t.TempDir()
					d.SessionHomes = metrics.SessionHomes{Claude: home}
					if readable {
						fixture.WriteFakeTranscript(t, home, p.FeatureWorktree, "sess-pane-"+worktree.ConflictLabel("03a"), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
							[3]any{"claude-sonnet-5", 1000, 49000},
							[3]any{"claude-sonnet-5", 1000, 59000},
						)
					}
					label := worktree.ConflictLabel("03a")
					issuesDir := filepath.Join(p.ScratchDir, "main", "issues")
					childPath := filepath.Join(issuesDir, childFile)
					if err := os.MkdirAll(issuesDir, 0755); err != nil {
						t.Fatalf("MkdirAll: %v", err)
					}
					parent := "---\nid: \"03\"\nstatus: claimed\ntype: implement\n---\n# C\n"
					if err := os.WriteFile(filepath.Join(issuesDir, "03-c.md"), []byte(parent), 0644); err != nil {
						t.Fatalf("WriteFile: %v", err)
					}

					inProgress := true
					d.CherryPickInProgress = func(string) (bool, error) { return inProgress, nil }
					worked := false
					agentWorks := func() {
						if worked {
							return
						}
						worked = true
						child, found, err := ClaimedConflictChild(p.ScratchDir, p.FeatureBranch, p.Ticket.Identifier)
						if err != nil || !found {
							t.Errorf("finding child: found %v, err %v", found, err)
							return
						}
						tc.edit(t, child.Path)
						inProgress = tc.stillConflicted
					}

					var err error
					if path == "fresh" {
						fakes.OnRunnerPrompt(d, func(agentrunner.Session, string) error {
							agentWorks()
							return nil
						})
						_, err = resolveCherryPickConflict(d, p, nil, nil)
						var loadErr error
						if childPath, loadErr = loadChild(p); loadErr != nil {
							t.Fatal(loadErr)
						}
					} else {
						if err := os.WriteFile(childPath, []byte(childFrontmatter), 0644); err != nil {
							t.Fatalf("WriteFile: %v", err)
						}
						fakes.HostLiveAgent(t, d, label)
						fakes.FakeRunner(d).SetState(label, agentrunner.StateWorking, "")
						fakes.OnRunnerWait(d, func(s agentrunner.Session) {
							if s.Label == label {
								agentWorks()
								fakes.FakeRunner(d).SetState(label, agentrunner.StateIdle, "")
							}
						})
						p.logTicketEventSHA(string(events.ConflictHit), "", "", "", "", "pre")
						_, _, err = cherryPickWithConflictResolution(d, p, "base", "branch", "", "")
					}

					if tc.stillConflicted {
						if err == nil {
							t.Fatal("handoff succeeded with the cherry-pick still conflicted")
						}
						if path == "fresh" && !tc.wantFreshErr(err) {
							t.Errorf("err = %v, want the unresolved sentinel", err)
						}
					} else if err != nil {
						t.Fatalf("handoff: %v", err)
					}

					child := fixture.MustParse(t, childPath)
					if tc.stillConflicted && path == "fresh" {
						fakes.AssertPaused(t, child, schema.PauseClassRepair, "")
					} else if child.Status != tc.wantChild {
						t.Errorf("child status = %q, want %q", child.Status, tc.wantChild)
					}
					if tc.wantChild == schema.StatusDone && len(child.SessionIDs) != 1 {
						t.Errorf("child session_ids = %v, want the resolver's session", child.SessionIDs)
					}
					stamped := child.ElapsedTime > 0 && child.ActualContextWindow > 0 && child.TotalTokens != nil && *child.TotalTokens > 0
					if want := tc.wantChild == schema.StatusDone && readable; stamped != want {
						t.Errorf("child stamped = %v (elapsed_time=%d actual_context_window=%d total_tokens=%v), want %v",
							stamped, child.ElapsedTime, child.ActualContextWindow, child.TotalTokens, want)
					}
				})
			}
		}
	}
}

// loadChild returns the path of the single conflict-resolution child file under
// the test epic, whatever its status.
func loadChild(p iterationParams) (string, error) {
	matches, err := filepath.Glob(filepath.Join(p.ScratchDir, p.FeatureBranch, "issues", "*-conflict-resolution.md"))
	if err != nil || len(matches) != 1 {
		return "", errors.New("want exactly one conflict-resolution child ticket on disk")
	}
	return matches[0], nil
}

// TestFinishIteration_CommitlessFork_WithExplicitBase_IsAdoptedDoneWithoutPausing covers a
// fork's placeholder authored with `base:` that the agent then closes as
// `--iteration-status finished --commitless true`: the CLI drops base on that
// transition (cmd's tickets set tests), so adoption must read it as a valid
// commitless ticket and write done rather than pausing on validation.
func TestFinishIteration_CommitlessFork_WithExplicitBase_IsAdoptedDoneWithoutPausing(t *testing.T) {
	t.Parallel()
	scratchDir := fixture.WriteEpic(t, "epic", map[string]string{
		"01-a.md": "---\nid: \"01\"\nstatus: claimed\ntype: implement\nbase: main\n---\n# A\n",
	})
	ticketPath := filepath.Join(scratchDir, "epic", "issues", "01-a.md")

	d, _, _ := fakes.FakeDeps()
	d.CommitsAhead = func(dir, fromExclusive, toRef string) (int, error) { return 0, nil }
	fakes.OnRunnerPrompt(d, func(agentrunner.Session, string) error {
		return ticketops.UpdateTicket(ticketPath, func(tk *schema.Ticket) {
			tk.IterationStatus = schema.IterationStatusFinished
			tk.Commitless = true
			tk.Base = ""
		})
	})

	if out := driveIteration(t, d, scratchDir, ticketPath, runlog.NoopEventSink{}); !out.Merged {
		t.Errorf("outcome = %+v, want merged", out)
	}

	got := fixture.MustParse(t, ticketPath)
	if got.Status != schema.StatusDone || !got.Commitless {
		t.Errorf("ticket status = %q commitless = %v, want done and commitless", got.Status, got.Commitless)
	}
	if got.PauseReason != "" {
		t.Errorf("pause reason = %q, want none", got.PauseReason)
	}
}
