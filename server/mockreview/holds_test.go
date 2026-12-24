package mockreview_test

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
)

// reportUsage puts Claude at percent of its 5-hour limit.
func reportUsage(t *testing.T, f *servertest.SchedFixture, percent float64) {
	t.Helper()
	dir := filepath.Join(nativerunner.AgentsRoot(f.H.StateDir, "proj"), "usage")
	now := time.Now()
	data, err := json.Marshal(nativerunner.UsageRecord{
		SeenAt:   now,
		FiveHour: &nativerunner.UsageWindow{UsedPercentage: percent, ResetsAt: now.Add(time.Hour).Unix()},
	})
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, nativerunner.UsageFile), data, 0o644)
	}
	if err != nil {
		t.Errorf("report usage: %v", err)
	}
	f.H.Server.Limits().ScanUsage()
}

// heldReview is an epic whose mock review is claimed while Claude is at its
// usage limit, with a check that gives result.
func heldReview(t *testing.T, checks *atomic.Int32, result mockreview.Result) (*servertest.SchedFixture, func() string) {
	t.Helper()
	var f *servertest.SchedFixture
	review := func() string {
		found, _ := filepath.Glob(filepath.Join(f.Issues, "*-mock-review.md"))
		if len(found) != 1 {
			return ""
		}
		data, _ := os.ReadFile(found[0])
		return string(data)
	}
	ready := make(chan struct{})
	f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
		"01": {Status: "done", Sections: checkSection},
		"02": {},
	}, func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
		<-ready
		if id == "02" {
			// Before the report, so the review's claim already meets the hold.
			reportUsage(t, f, 99)
			servertest.CommitWork(t, p, id)
			return
		}
		found, _ := filepath.Glob(filepath.Join(f.Issues, "*-mock-review.md"))
		if err := reviewdata.Update(filepath.Dir(f.Issues), func(d *reviewdata.Data) error {
			d.Rounds[0].Groups = nil
			return nil
		}); err != nil {
			t.Errorf("empty the round: %v", err)
		}
		servertest.ReportIteration(t, found[0], "finished")
	}, func(c *server.Config) {
		c.CheckMocks = func(_ context.Context, e tickets.Epic, _ mockcapture.Browser, _ io.Writer, _ mockrun.Deps) mockreview.Result {
			checks.Add(1)
			if err := reviewdata.Update(e.Path, func(d *reviewdata.Data) error {
				d.Rounds = []reviewdata.Round{{Number: 1, Groups: []reviewdata.Group{{ID: "g1", Title: "open"}}}}
				return nil
			}); err != nil {
				t.Errorf("store the round: %v", err)
			}
			return result
		}
	})
	close(ready)
	commitFixture(t, f.Repo)
	f.QueueEpic(t.Context(), t, "02")
	return f, review
}

func TestServer_AHeldMockReviewStartsItsAgentWhenTheHoldEnds(t *testing.T) {
	t.Parallel()
	var checks atomic.Int32
	f, review := heldReview(t, &checks, mockreview.Result{Outcome: mockreview.NeedsReview, Open: true})

	servertest.WaitFor(t, 20*time.Second, "the claim given back, or an Agent on the review", func() bool {
		return len(f.Turns()) > 1 || (checks.Load() > 0 && strings.Contains(review(), "\nstatus: open"))
	})
	time.Sleep(10 * 50 * time.Millisecond) // negative wait: a wrong check or Agent would come within a few claim passes

	if got := f.Turns(); !slices.Equal(got, []string{"02"}) {
		t.Fatalf("agent turns during the hold = %v, want only 02", got)
	}
	if got := checks.Load(); got != 1 {
		t.Errorf("checks during the hold = %d, want 1", got)
	}

	reportUsage(t, f, 1)

	servertest.WaitFor(t, 20*time.Second, "the Agent's review to be done", func() bool {
		return strings.Contains(review(), "\nstatus: done")
	})
	if got := f.Turns(); len(got) != 2 {
		t.Errorf("agent turns = %v, want 02 and the review", got)
	}
}

func TestServer_AHeldMockReviewWithACleanCheckIsDone(t *testing.T) {
	t.Parallel()
	var checks atomic.Int32
	f, review := heldReview(t, &checks, mockreview.Result{Outcome: mockreview.Clean})

	servertest.WaitFor(t, 20*time.Second, "the mock review to be done", func() bool {
		return strings.Contains(review(), "\nstatus: done")
	})
	if got := f.Turns(); !slices.Equal(got, []string{"02"}) {
		t.Errorf("agent turns = %v, want only 02", got)
	}
}
