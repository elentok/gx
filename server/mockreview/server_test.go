package mockreview_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
)

const checkSection = "## Mock check\n\n- mock.html, open, 390px, parts: header\n"

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

func reviews(t *testing.T, store, epic string) int {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(store, "proj", epic, "issues", "*-mock-review.md"))
	if err != nil {
		t.Fatal(err)
	}
	return len(found)
}

// commitFixture gives repo the gx fixture, without which its project gets no
// mock review.
func commitFixture(t *testing.T, repo string) string {
	t.Helper()
	testutil.WriteFile(t, repo, "testutil/gxfixture/f.go", "package gxfixture")
	testutil.GitOutput(t, repo, "add", "testutil")
	testutil.GitOutput(t, repo, "commit", "-m", "fixture")
	return repo
}

func TestServer_AddsTheMockReviewAsSoonAsATicketListsStates(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "plain", "01", "t", servertest.TicketOpts{})
	servertest.WriteTicketWith(t, store, "proj", "mocked", "01", "t", servertest.TicketOpts{Sections: checkSection})
	servertest.SetProjectRepo(t, store, "proj", commitFixture(t, testutil.TempRepo(t)))

	servertest.StartWithStore(t, store, func(c *server.Config) { c.AddMockReviews = true })

	servertest.WaitFor(t, 20*time.Second, "the mock review ticket", func() bool { return reviews(t, store, "mocked") > 0 })
	if got := reviews(t, store, "mocked"); got != 1 {
		t.Errorf("mock review tickets = %d, want 1", got)
	}
	if got := reviews(t, store, "plain"); got != 0 {
		t.Errorf("mock review tickets of the epic with no mock check = %d, want 0", got)
	}
}

// The rescan step is off here, so only the check before completion adds the ticket.
func TestServer_AFinishedEpicWaitsForItsMockReview(t *testing.T) {
	t.Parallel()
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
		"01": {Status: "done", Sections: checkSection},
		"02": {},
	}, func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
		servertest.CommitWork(t, p, id)
	}, func(c *server.Config) {
		// The review stays paused, and no real browser starts.
		c.CheckMocks = func(context.Context, tickets.Epic, mockcapture.Browser, io.Writer, mockrun.Deps) mockreview.Result {
			return mockreview.Result{Outcome: mockreview.NeedsReview}
		}
	})
	commitFixture(t, f.Repo)
	before := f.Git(t, "rev-parse", "main")
	epicMD := filepath.Join(f.Store, "proj", servertest.SchedEpic, "ticket.md")
	completed := func() bool {
		data, _ := os.ReadFile(epicMD)
		return strings.Contains(string(data), "\ncompleted_at:")
	}

	f.QueueEpic(t.Context(), t, "02")

	servertest.WaitFor(t, 20*time.Second, "the mock review ticket or the epic's completion", func() bool {
		return completed() || reviews(t, f.Store, servertest.SchedEpic) > 0
	})
	res, err := f.H.Client.Tickets.EpicMerge(t.Context(), "proj:"+servertest.SchedEpic)
	if err != nil || !res.Refused || res.Reason != wire.ReasonNotComplete {
		t.Errorf("merge = %+v, %v, want refusal %s", res, err, wire.ReasonNotComplete)
	}
	if completed() {
		t.Error("the epic completed before its mock review")
	}
	if got := f.Git(t, "rev-parse", "main"); got != before {
		t.Error("main moved before the mock review")
	}
	if got := f.Turns(); !slices.Equal(got, []string{"02"}) {
		t.Errorf("agent turns = %v, want only 02", got)
	}
}

func TestServer_ACleanMockReviewLetsTheEpicMerge(t *testing.T) {
	t.Parallel()
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
		"01": {Status: "done", Sections: checkSection},
		"02": {},
	}, func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
		servertest.CommitWork(t, p, id)
	}, func(c *server.Config) {
		c.CheckMocks = func(context.Context, tickets.Epic, mockcapture.Browser, io.Writer, mockrun.Deps) mockreview.Result {
			return mockreview.Result{Outcome: mockreview.Clean}
		}
	})
	commitFixture(t, f.Repo)
	before := f.Git(t, "rev-parse", "main")

	f.QueueEpic(t.Context(), t, "02")

	servertest.WaitFor(t, 20*time.Second, "the epic to merge into main", func() bool {
		return f.Git(t, "rev-parse", "main") != before
	})
	if got := reviews(t, f.Store, servertest.SchedEpic); got != 1 {
		t.Errorf("mock review tickets = %d, want 1", got)
	}
}

func TestServer_ChecksTheMocksOfAFreeMockReviewWithNoAgent(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		result mockreview.Result
		want   []string
		retry  bool
	}{
		{name: "clean", result: mockreview.Result{Outcome: mockreview.Clean}, want: []string{"\nstatus: done"}},
		{name: "needs review", result: mockreview.Result{Outcome: mockreview.NeedsReview},
			want: []string{"\nstatus: paused", "\npause_reason: mock-review"}, retry: true},
		{name: "cannot run", result: mockreview.Result{Outcome: mockreview.CannotRun, Cause: errors.New("no chromium here")},
			want: []string{"\nstatus: paused", "\npause_reason: iteration-error", "no chromium here"}, retry: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var checked []string
			calls := func() []string {
				mu.Lock()
				defer mu.Unlock()
				return slices.Clone(checked)
			}
			fake := func(_ context.Context, e tickets.Epic, _ mockcapture.Browser, _ io.Writer, _ mockrun.Deps) mockreview.Result {
				mu.Lock()
				defer mu.Unlock()
				checked = append(checked, filepath.Base(e.Path))
				return tc.result
			}
			f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
				"01": {Status: "done", Sections: checkSection},
				"02": {},
			}, func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
				servertest.CommitWork(t, p, id)
			}, func(c *server.Config) { c.CheckMocks = fake })
			commitFixture(t, f.Repo)
			review := func() string {
				found, _ := filepath.Glob(filepath.Join(f.Issues, "*-mock-review.md"))
				if len(found) != 1 {
					return ""
				}
				data, _ := os.ReadFile(found[0])
				return string(data)
			}
			settled := func() bool {
				return !slices.ContainsFunc(tc.want, func(w string) bool { return !strings.Contains(review(), w) })
			}

			f.QueueEpic(t.Context(), t, "02")
			servertest.WaitFor(t, 20*time.Second, "the mock review ticket's outcome", settled)

			if got := calls(); !slices.Equal(got, []string{servertest.SchedEpic}) {
				t.Errorf("checked = %v, want the epic once", got)
			}
			if got := f.Turns(); !slices.Equal(got, []string{"02"}) {
				t.Errorf("agent turns = %v, want only 02", got)
			}
			if strings.Contains(review(), "pause.question") {
				t.Errorf("the mock review ticket asks a question:\n%s", review())
			}
			if !tc.retry {
				return
			}
			found, _ := filepath.Glob(filepath.Join(f.Issues, "*-mock-review.md"))
			id, _, _ := strings.Cut(filepath.Base(found[0]), "-")
			// The pause is written a moment before the server releases the claim.
			servertest.WaitFor(t, 20*time.Second, "an accepted retry", func() bool {
				res, err := f.H.Client.Tickets.Retry(t.Context(), "proj:"+servertest.SchedEpic+"/"+id, false)
				if err != nil {
					t.Fatalf("retry: %v", err)
				}
				return !res.Refused
			})
			servertest.WaitFor(t, 20*time.Second, "the second check", func() bool { return len(calls()) == 2 && settled() })
		})
	}
}

func TestServer_AMockReviewsTicketSaysItChecksTheScreens(t *testing.T) {
	t.Parallel()
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
		"01": {Status: "done", Sections: checkSection},
		"02": {},
	}, func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
		servertest.CommitWork(t, p, id)
	}, func(c *server.Config) {
		// Runs until the server stops.
		c.CheckMocks = func(ctx context.Context, _ tickets.Epic, _ mockcapture.Browser, _ io.Writer, _ mockrun.Deps) mockreview.Result {
			<-ctx.Done()
			return mockreview.Result{}
		}
	})
	commitFixture(t, f.Repo)
	f.QueueEpic(t.Context(), t, "02")

	want := wire.LaunchStep{Label: "checking mock screens"}
	servertest.WaitFor(t, 20*time.Second, "a ticket that says it checks the screens", func() bool {
		snap, err := f.H.Client.Snapshot(t.Context())
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		return slices.ContainsFunc(snap.Tickets, func(tk wire.TicketInfo) bool { return tk.LaunchStep == want })
	})
}

// openReview is an epic whose check leaves something open, so an Agent starts on
// the mock review ticket; review is that Agent's turn.
func openReview(t *testing.T, checks *atomic.Int32, review func(p *servertest.Turn, path string)) (*servertest.SchedFixture, func() string) {
	t.Helper()
	var issues atomic.Value
	path := func() string {
		dir, _ := issues.Load().(string)
		found, _ := filepath.Glob(filepath.Join(dir, "*-mock-review.md"))
		if len(found) != 1 {
			return ""
		}
		return found[0]
	}
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
		"01": {Status: "done", Sections: checkSection},
		"02": {},
	}, func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
		if id == "02" {
			servertest.CommitWork(t, p, id)
			return
		}
		review(p, path())
	}, func(c *server.Config) {
		c.CheckMocks = func(_ context.Context, e tickets.Epic, _ mockcapture.Browser, _ io.Writer, _ mockrun.Deps) mockreview.Result {
			checks.Add(1)
			if err := reviewdata.Update(e.Path, func(d *reviewdata.Data) error {
				d.Rounds = []reviewdata.Round{{Number: 1, Groups: []reviewdata.Group{{ID: "g1", Title: "open"}}}}
				return nil
			}); err != nil {
				t.Errorf("store the round: %v", err)
			}
			return mockreview.Result{Outcome: mockreview.NeedsReview, Open: true}
		}
	})
	issues.Store(f.Issues)
	commitFixture(t, f.Repo)
	f.QueueEpic(t.Context(), t, "02")
	return f, path
}

func TestServer_AMockReviewWithNothingLeftIsDoneOnItsAgentsReport(t *testing.T) {
	t.Parallel()
	var checks atomic.Int32
	_, path := openReview(t, &checks, func(p *servertest.Turn, path string) {
		// The Agent left nothing to answer.
		if err := reviewdata.Update(filepath.Dir(filepath.Dir(path)), func(d *reviewdata.Data) error {
			d.Rounds[0].Groups = nil
			return nil
		}); err != nil {
			t.Errorf("empty the round: %v", err)
		}
		servertest.ReportIteration(t, path, "finished")
	})

	var data []byte
	servertest.WaitFor(t, 20*time.Second, "the mock review to be done", func() bool {
		data, _ = os.ReadFile(path())
		return strings.Contains(string(data), "\nstatus: done")
	})
	if strings.Contains(string(data), "pause") {
		t.Errorf("the mock review paused:\n%s", data)
	}
}

func TestServer_AnOpenMockReviewStartsItsAgentAndPausesOnItsReport(t *testing.T) {
	t.Parallel()
	var checks atomic.Int32
	prompts := make(chan servertest.Turn, 4)
	f, path := openReview(t, &checks, func(p *servertest.Turn, path string) {
		prompts <- *p
		servertest.ReportIteration(t, path, "finished")
	})

	var turn servertest.Turn
	select {
	case turn = <-prompts:
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for the mock review's agent")
	}
	servertest.WaitFor(t, 20*time.Second, "the mock review's pause and its worktree's removal", func() bool {
		data, _ := os.ReadFile(path())
		_, err := os.Stat(turn.Cwd)
		return strings.Contains(string(data), "\nstatus: paused") &&
			strings.Contains(string(data), "\npause_reason: mock-review") && errors.Is(err, os.ErrNotExist)
	})
	if !strings.Contains(turn.Text, "gx-mock-review") {
		t.Errorf("prompt = %q, want the gx-mock-review skill", turn.Text)
	}
	if got := f.Turns(); len(got) != 2 {
		t.Errorf("agent turns = %v, want 02 and the mock review", got)
	}
}

func TestServer_ARestartKeepsTheMockReviewsAgent(t *testing.T) {
	t.Parallel()
	var checks atomic.Int32
	started := make(chan struct{}, 4)
	f, path := openReview(t, &checks, func(p *servertest.Turn, _ string) {
		p.Stall()
		started <- struct{}{}
	})
	select {
	case <-started:
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for the mock review's agent")
	}
	runsPath := filepath.Join(f.H.StateDir, "runs.json")
	servertest.WaitFor(t, 20*time.Second, "the agent's saved session", func() bool {
		data, _ := os.ReadFile(runsPath)
		return strings.Contains(string(data), `"session"`) && !strings.Contains(string(data), `"id":""`)
	})

	claimed, saved := servertest.ReadFile(t, path()), servertest.ReadFile(t, runsPath)

	// The stop hands the claim back, so put the killed server's state back.
	f.H.RestartAfter(t, func() {
		testutil.WriteFile(t, filepath.Dir(path()), filepath.Base(path()), claimed)
		testutil.WriteFile(t, f.H.StateDir, "runs.json", saved)
	})

	servertest.Poll(2*time.Second, func() bool { return checks.Load() > 1 })
	if got := checks.Load(); got != 1 {
		t.Errorf("checks = %d, want the first one only", got)
	}
	if data := servertest.ReadFile(t, path()); !strings.Contains(data, "\nstatus: claimed") {
		t.Errorf("the restart took the claim from the agent:\n%s", data)
	}
}

// A killed server leaves the claim and the check's worktree, with or without
// the saved run.
func TestServer_ARestartRunsAKilledMockCheckAgain(t *testing.T) {
	t.Parallel()
	for _, savedRun := range []bool{true, false} {
		t.Run(fmt.Sprintf("saved run %v", savedRun), func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			dirs := make(chan string, 1)
			f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
				"01": {Status: "done", Sections: checkSection},
				"02": {},
			}, func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
				servertest.CommitWork(t, p, id)
			}, func(c *server.Config) {
				c.CheckMocks = func(ctx context.Context, _ tickets.Epic, b mockcapture.Browser, _ io.Writer, _ mockrun.Deps) mockreview.Result {
					if calls.Add(1) > 1 {
						return mockreview.Result{Outcome: mockreview.Clean}
					}
					dirs <- b.Dir
					<-ctx.Done()
					return mockreview.Result{Outcome: mockreview.CannotRun, Cause: ctx.Err()}
				}
			})
			commitFixture(t, f.Repo)

			f.QueueEpic(t.Context(), t, "02")
			var worktree string
			select {
			case worktree = <-dirs:
			case <-time.After(20 * time.Second):
				t.Fatal("timed out waiting for the first mock check")
			}
			found, err := filepath.Glob(filepath.Join(f.Issues, "*-mock-review.md"))
			if err != nil || len(found) != 1 {
				t.Fatalf("mock review files = %v, %v", found, err)
			}
			claimed := servertest.ReadFile(t, found[0])
			runsPath := filepath.Join(f.H.StateDir, "runs.json")
			saved := servertest.ReadFile(t, runsPath)

			// The stop hands the claim back, so put the killed server's state back.
			f.H.RestartAfter(t, func() {
				testutil.WriteFile(t, f.Issues, filepath.Base(found[0]), claimed)
				if savedRun {
					testutil.WriteFile(t, f.H.StateDir, "runs.json", saved)
				} else if err := os.Remove(runsPath); err != nil {
					t.Fatal(err)
				}
				f.Git(t, "worktree", "add", "--detach", worktree, "main")
			})

			servertest.WaitFor(t, 20*time.Second, "the second check to finish the mock review", func() bool {
				data, _ := os.ReadFile(found[0])
				return strings.Contains(string(data), "\nstatus: done")
			})
			if got := calls.Load(); got != 2 {
				t.Errorf("checks = %d, want 2", got)
			}
		})
	}
}

// The Merge button is the first thing to look at this epic, so it adds the ticket.
func TestServer_TheMergeButtonAddsAMissingMockReviewAndRefuses(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "epic", "01", "t",
		servertest.TicketOpts{Status: "done", Commitless: true, Sections: checkSection})
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", commitFixture(t, testutil.TempRepo(t)))
	h := servertest.StartWithStore(t, store)

	res, err := h.Client.Tickets.EpicMerge(t.Context(), "proj:epic")

	if err != nil || !res.Refused || res.Reason != wire.ReasonNotComplete {
		t.Errorf("merge = %+v, %v, want refusal %s", res, err, wire.ReasonNotComplete)
	}
	if got := reviews(t, store, "epic"); got != 1 {
		t.Errorf("mock review tickets = %d, want 1", got)
	}
}
