package sched_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

var removalRoot = queue.RootRef{Project: "proj", Epic: "epic"}

// pausedWithTicket is a harness with ticket 01 of proj:epic queued behind a paused queue.
func pausedWithTicket(t *testing.T) (*servertest.Harness, string) {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic", "01", "root", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	servertest.RegisterTurn(h)
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:epic/01", ""); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	return h, store
}

// returns reports whether done closes within wait.
func returns(done <-chan struct{}, wait time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(wait):
		return false
	}
}

func TestClaimLock_AClaimHeldAtTheLockStartsNothingOnceTheEpicIsRemoved(t *testing.T) {
	t.Parallel()
	h, store := pausedWithTicket(t)
	ctx := context.Background()
	unlock := h.Server.Queue().LockClaims()
	if _, err := h.Client.Queue.Resume(ctx); err != nil {
		unlock()
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.Server.Scheduler().ClaimNext()
	}()
	if returns(done, 300*time.Millisecond) {
		unlock()
		t.Fatal("the claim pass finished while the claim lock was held")
	}
	if _, err := h.Server.Queue().RemoveRoot(removalRoot); err != nil {
		unlock()
		t.Fatal(err)
	}
	unlock()
	if !returns(done, 10*time.Second) {
		t.Fatal("the claim pass never returned after the unlock")
	}
	files, err := filepath.Glob(filepath.Join(store, "proj", "epic", "issues", "01-*.md"))
	if err != nil || len(files) != 1 {
		t.Fatalf("ticket files = %v, %v", files, err)
	}
	body, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "status: open") {
		t.Fatalf("ticket 01 was claimed after the removal:\n%s", body)
	}
}

func TestClaimLock_QueueAddRemoveAndReplaceWaitForIt(t *testing.T) {
	t.Parallel()
	h, _ := pausedWithTicket(t)
	ctx := context.Background()
	for name, verb := range map[string]func() error{
		"add":    func() error { _, err := h.Client.Queue.Add(ctx, "proj:epic/01", ""); return err },
		"remove": func() error { _, err := h.Client.Queue.Remove(ctx, "proj:epic/01"); return err },
		"replace": func() error {
			_, err := h.Client.Queue.Replace(ctx, "proj", nil)
			return err
		},
	} {
		unlock := h.Server.Queue().LockClaims()
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = verb()
		}()
		if returns(done, 200*time.Millisecond) {
			unlock()
			t.Fatalf("%s returned while the claim lock was held", name)
		}
		unlock()
		if !returns(done, 10*time.Second) {
			t.Fatalf("%s never returned after the unlock", name)
		}
	}
}

func TestRemoval_ARunningTicketFinishesAndNoOtherTicketStarts(t *testing.T) {
	t.Parallel()
	started, release := make(chan struct{}), make(chan struct{})
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}, "02": {}}, func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
		if id == "01" {
			close(started)
			<-release
		}
		servertest.CommitWork(t, p, id)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	<-started
	if res, err := f.H.Client.Queue.Remove(ctx, "proj:"+servertest.SchedEpic); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	close(release)
	servertest.WaitForEvent(ctx, t, evs, wire.EventTicketDone, "proj:"+servertest.SchedEpic+"/01")
	f.H.Server.Scheduler().ClaimNext()
	f.AssertMerged(t, "01")
	if got := f.Turns(); len(got) != 1 || got[0] != "01" {
		t.Errorf("turns = %v, want only 01", got)
	}
	if body := servertest.ReadFile(t, f.TicketFile(t, "02")); !strings.Contains(body, "status: open") {
		t.Errorf("ticket 02 left open? got:\n%s", body)
	}
}
