package sched_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

func TestRemoval_AfterARestartTheRunningTicketFinishesAndNoOtherTicketStarts(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	own := newRenamedFake("a", nativerunner.VerdictFinished)
	configured := newRenamedFake("b", nativerunner.VerdictFinished)
	h := servertest.StartWithStore(t, store, servertest.WithRunnerFor(configured, func(name, _ string) agentrunner.Runner {
		if name == configured.Name() {
			return configured
		}
		if name == own.Name() {
			return own
		}
		return nil
	}), func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	h.DropAgentsAtCleanup(configured, own)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:epic-a", ""); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	servertest.LeaveIteration(t, h, store, repo, "herdr")
	servertest.AsHeadlessRun(t, h)
	servertest.StampRun(t, h, own.Name(), agentrunner.Session{Label: "epic-a-iter-01", ID: "p1", SessionID: "sess-1"})
	h.Restart(t)

	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Client.Queue.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventTicketDone, "proj:epic-a/01")
	h.Server.Scheduler().ClaimNext()
	if got, err := h.Client.Queue.Items(ctx); err != nil || len(got) != 0 {
		t.Errorf("queue items = %v, %v, want none", got, err)
	}
	second := servertest.ReadFile(t, store+"/proj/epic-a/issues/02-second.md")
	if !strings.Contains(second, "status: open") {
		t.Errorf("ticket 02 left open? got:\n%s", second)
	}
}
