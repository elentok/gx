package launchtest_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

// Seam 1: a run waiting for its answer explains as waiting inside the grace
// period, as released once the grace passed, and as held when the release cap
// keeps its slot. Each names the pause the ticket sits in.
func TestExplain_WaitingRunVerdicts(t *testing.T) {
	t.Parallel()
	const gateText = "epic-a-iter-01 still waited on background task bg-7 after 1h0m0s"
	const named = "background-task-gate: " + gateText
	cases := []struct {
		name       string
		waitedFor  time.Duration
		maxFree    int
		pause      pauseStage
		want       string
		wantReason string
	}{
		{"within grace", time.Second, 5, pauseLogged, wire.VerdictWaitingOnAnswer, named},
		{"past grace", 10 * time.Minute, 5, pauseLogged, wire.VerdictWaitingReleased, named},
		{"past grace at the release cap", 10 * time.Minute, 0, pauseLogged, wire.VerdictWaitingReleaseCapd, named},
		{"pause with no logged event", 10 * time.Minute, 5, pauseUnlogged, wire.VerdictWaitingReleased, "background-task-gate"},
		{"no pause reason", 10 * time.Minute, 5, pauseNone, wire.VerdictWaitingReleased, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, repo := t.TempDir(), testutil.TempRepo(t)
			servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
			servertest.SetProjectRepo(t, store, "proj", repo)
			fake := servertest.NewHeadlessFake(nativerunner.VerdictLive)
			h := servertest.StartWithStore(t, store, servertest.WithRunner(fake), func(c *server.Config) {
				c.BudgetPollInterval = time.Hour
				c.MaxAgents = 1
				c.WaitingSlotGrace = time.Minute
				c.MaxReleasedAgents = tc.maxFree
			})
			wtPath, ticketPath := leaveIteration(t, h, store, repo, "fake")
			if _, err := fake.Start(agentrunner.StartOptions{Label: "epic-a-iter-01", Cwd: wtPath}); err != nil {
				t.Fatal(err)
			}
			asHeadlessRun(t, h)
			markWaiting(t, h, time.Now().Add(-tc.waitedFor))
			h.Restart(t)
			waitFor(t, func() bool { return len(h.Server.Runs()) == 1 })

			stagePause(t, tc.pause, ticketPath, gateText)

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			servertest.WaitState(t, 15*time.Second, "the waiting verdict and reason", func() (bool, string) {
				ex, err := h.Client.Reads.Explain(ctx, "proj:epic-a/01")
				return err == nil && ex.Verdict == tc.want && ex.Reason == tc.wantReason,
					fmt.Sprintf("verdict %q, reason %q, err %v", ex.Verdict, ex.Reason, err)
			})
		})
	}
}

type pauseStage int

const (
	pauseNone pauseStage = iota
	pauseLogged
	pauseUnlogged
)

// stagePause pauses the ticket at the background-task gate. A logged pause is
// followed by one of another kind in the run log, which must not be named.
func stagePause(t *testing.T, stage pauseStage, ticketPath, reason string) {
	t.Helper()
	if stage == pauseNone {
		return
	}
	logDir := filepath.Dir(filepath.Dir(filepath.Dir(ticketPath)))
	if stage == pauseUnlogged {
		logDir = t.TempDir()
	}
	if err := ticketops.Pause(logDir, "epic-a", "01", ticketPath, events.BackgroundTaskGate, reason, runlog.Event{}, ticketops.PauseOpts{}); err != nil {
		t.Fatal(err)
	}
	if stage == pauseLogged {
		other := runlog.Event{Type: string(events.Paused), Ticket: "01", Kind: string(events.BlockedPane), Reason: "another pause"}
		if err := runlog.AppendEvent(logDir, "epic-a", other); err != nil {
			t.Fatal(err)
		}
	}
}
