package mergeflows_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
)

// stackOnSquashedEpic adds to the epic's branch a commit of an epic gx squashed,
// and returns it: the branch's starting point.
func stackOnSquashedEpic(t *testing.T, f *schedFixture) string {
	t.Helper()
	sha := strings.TrimSpace(f.Git(t, "commit-tree", schedEpic+"^{tree}", "-p", schedEpic, "-m", "first epic\n\nRalph-Loop-Ticket: first/01"))
	f.Git(t, "update-ref", "refs/heads/"+schedEpic, sha)
	f.Git(t, "update-ref", "refs/gx/squashed/first", sha)
	return sha
}

func assertStartingPoint(t *testing.T, path, point string) {
	t.Helper()
	body := servertest.ReadFile(t, path)
	if n := strings.Count(body, "\nStarting point: "+point+"\n"); n != 1 {
		t.Errorf("Starting point lines = %d, want 1 of %s:\n%s", n, point, body)
	}
	if want := "git rebase --onto main " + point; !strings.Contains(body, want) {
		t.Errorf("ticket lacks %q:\n%s", want, body)
	}
}

// Large: the forked ticket could miss the starting point of a stacked epic, which needs a real squashed commit and a real fork.
func TestEpicMerge_AStackedEpicsForkedTicketNamesTheStartingPoint(t *testing.T) {
	t.Parallel()
	var point string
	f := newForkFixture(t, func(f *forkFixture, _ int) {
		assertStartingPoint(t, f.TicketFile(t, "02"), point)
	})
	f.Git(t, "branch", schedEpic, "main")
	point = stackOnSquashedEpic(t, f.schedFixture)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := completedUnmerged(ctx, t, f.schedFixture)

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	f.assertManualTicket(t, res, "02")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)
}

func TestMergeTicket_APersonsTicketOfAStackedEpicGetsTheStartingPointOnce(t *testing.T) {
	t.Parallel()
	fake := runnerfake.NewRunner()
	label := schedEpic + "-iter-01"
	fake.SetStartErr(label, errors.New("start refused"))
	f, _ := newMergeFixtureWith(t, nil, servertest.WithRunner(fake))
	point := stackOnSquashedEpic(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	addr := "proj:" + schedEpic + "/01"
	// The line is written before the agent starts, so a refused start has it.
	servertest.WaitForEvent(ctx, t, evs, wire.EventIterationLaunchFailed, addr)
	assertStartingPoint(t, f.TicketFile(t, "01"), point)

	fake.SetStartErr(label, nil)
	if res, err := f.H.Client.Tickets.Retry(ctx, addr, false); err != nil || res.Refused {
		t.Fatalf("retry: %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventIterationStarted, addr)
	assertStartingPoint(t, f.TicketFile(t, "01"), point)
}
