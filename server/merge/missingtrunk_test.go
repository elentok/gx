package merge_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// Large: claims could continue on a missing trunk, which needs the scheduler and a project file.
func TestMissingTrunk_UnknownBranchStopsClaimsUntilCreated(t *testing.T) {
	t.Parallel()
	missingTrunkCase(t, `trunk "develop" from project.json is not a local branch`,
		func(f *schedFixture) { servertest.SetProjectTrunk(t, f.Store, "proj", f.Repo, "develop") },
		func(f *schedFixture) { f.Git(t, "branch", "develop") })
}

// Large: claims could continue on an unreadable project file, which needs the scheduler and a project file.
func TestMissingTrunk_UnreadableProjectFileStopsClaimsUntilFixed(t *testing.T) {
	t.Parallel()
	projectFile := func(f *schedFixture) string { return filepath.Join(f.Store, "proj", "project.json") }
	missingTrunkCase(t, "unreadable project.json",
		func(f *schedFixture) {
			if err := os.WriteFile(projectFile(f), []byte("{"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		func(f *schedFixture) { servertest.SetProjectTrunk(t, f.Store, "proj", f.Repo, "main") })
}

// missingTrunkCase queues a one-ticket epic with its trunk broken, checks the
// project announces Missing trunk once while claiming nothing, then fixes it
// and checks the epic runs to completion after one recovery announcement.
func missingTrunkCase(t *testing.T, wantReason string, breakTrunk, fixTrunk func(f *schedFixture)) {
	t.Helper()
	var mu sync.Mutex
	var sent strings.Builder
	chat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		sent.Write(b)
		mu.Unlock()
	}))
	defer chat.Close()
	chatCount := func(s string) int {
		mu.Lock()
		defer mu.Unlock()
		return strings.Count(sent.String(), s)
	}
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(_ *schedFixture, p *servertest.Turn, id string) { commitWork(t, p, id) },
		func(c *server.Config) {
			c.Chat = notify.ServerChatConfig{SlackWebhookURL: chat.URL, GateStatePath: filepath.Join(t.TempDir(), "gate.json"), FlushInterval: testFlushInterval}
		})
	breakTrunk(f)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	evs := f.QueueEpic(ctx, t, "01")
	counts := map[string]int{}
	next := func(want string) { t.Helper(); countUntil(ctx, t, evs, counts, want) }
	next(wire.EventTrunkMissing)
	servertest.Poll(10*time.Second, func() bool { return chatCount("proj: trunk missing") > 0 })
	time.Sleep(300 * time.Millisecond) // many polls pass; the state must stay announced once

	snap, err := f.H.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Pending) != 1 || snap.Pending[0].Verdict != wire.VerdictTrunkMissing || !strings.Contains(snap.Pending[0].Reason, wantReason) {
		t.Fatalf("queue rows = %+v, want one %q naming %q", snap.Pending, wire.VerdictTrunkMissing, wantReason)
	}
	if body := servertest.ReadFile(t, f.TicketFile(t, "01")); !strings.Contains(body, "status: open") {
		t.Fatalf("ticket claimed or paused while trunk missing:\n%s", body)
	}
	if n := chatCount("proj: trunk missing"); n != 1 {
		t.Fatalf("trunk-missing chat notices = %d, want 1", n)
	}

	fixTrunk(f)
	next(wire.EventTrunkFound)
	next(wire.EventRootCompleted)
	if counts[wire.EventTrunkMissing] != 1 || counts[wire.EventTrunkFound] != 1 {
		t.Fatalf("events = %v, want one trunk-missing and one trunk-found", counts)
	}
	servertest.Poll(10*time.Second, func() bool { return chatCount("proj: trunk found") > 0 })
	if n := chatCount("proj: trunk found"); n != 1 {
		t.Fatalf("trunk-found chat notices = %d, want 1", n)
	}
	if n := chatCount("proj: trunk missing"); n != 1 {
		t.Fatalf("trunk-missing chat notices = %d, want 1", n)
	}
}

// countUntil reads evs, counting each type, until one of type want arrives.
func countUntil(ctx context.Context, t *testing.T, evs <-chan wire.Event, counts map[string]int, want string) {
	t.Helper()
	for {
		select {
		case ev, ok := <-evs:
			if !ok {
				t.Fatalf("event stream closed waiting for %s", want)
			}
			counts[ev.Type]++
			if ev.Type == want {
				return
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s; saw %v", want, counts)
		}
	}
}

// Large: a stale missing-trunk state could outlive the queue, which needs the scheduler run.
func TestMissingTrunk_EmptiedQueueForgetsTheStateSilently(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(_ *schedFixture, p *servertest.Turn, id string) { commitWork(t, p, id) })
	servertest.SetProjectTrunk(t, f.Store, "proj", f.Repo, "develop")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	evs := f.QueueEpic(ctx, t, "01")
	counts := map[string]int{}
	countUntil(ctx, t, evs, counts, wire.EventTrunkMissing)
	if res, err := f.H.Client.Queue.Remove(ctx, "proj:"+schedEpic+"/01"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	time.Sleep(300 * time.Millisecond) // many polls pass with nothing queued

	f.Git(t, "branch", "develop")
	if res, err := f.H.Client.Queue.Add(ctx, "proj:"+schedEpic+"/01", "claude"); err != nil || res.Refused {
		t.Fatalf("re-add: %+v, %v", res, err)
	}
	countUntil(ctx, t, evs, counts, wire.EventRootCompleted)
	if counts[wire.EventTrunkFound] != 0 {
		t.Fatalf("events = %v, want no stale trunk-found", counts)
	}
}
