package prompt

import (
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
)

// startHeldHolder runs a holder in-process with the launch hold, over a session
// dir whose first prompt is still pending.
func startHeldHolder(t *testing.T) (string, *holder.HolderClient) {
	t.Helper()
	// Not t.TempDir: its path is too long for a unix socket.
	dir, err := os.MkdirTemp("", "gxl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := sessions.WriteMeta(dir, sessions.Meta{FirstPrompt: "fix the bug"}); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() {
		finished <- holder.RunHarnessHolder(dir, harness.Claude, holder.HolderOptions{HoldInput: true}, []string{"sleep", "60"})
	}()
	var c *holder.HolderClient
	deadline := time.After(10 * time.Second)
	for {
		if c, err = holder.DialHolder(dir); err == nil {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("holder.sock never answered: %v", err)
		case <-time.After(holderPollInterval):
		}
	}
	t.Cleanup(func() {
		_ = c.Stop()
		<-finished
	})
	return dir, c
}

func TestLaunchHold_BlockDuringATypingBatchDoesNotEndIt(t *testing.T) {
	dir, c := startHeldHolder(t)
	p := New(Deps{Log: slog.New(slog.DiscardHandler)})
	p.GiveSessions(&sessions.Manager{Watches: sessions.NewSessionWatches()})
	t.Cleanup(p.sessions.Watches.Close)
	a, err := c.Attach()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	owners := make(chan holder.AttachOwner, 8)
	go func() {
		for {
			m, err := a.Next()
			if err != nil {
				return
			}
			if m.Type == holder.StreamOwner {
				owners <- m.Owner
			}
		}
	}()
	if o := <-owners; !o.GX {
		t.Fatalf("owner at attach = %+v; want gx", o)
	}
	unlock, err := lockTyping(p, "s1", nil)
	if err != nil {
		t.Fatal(err)
	}
	endBatch, err := deliver.HoldInput(c, unlock)
	if err != nil {
		t.Fatal(err)
	}

	first := p.NewFirstPrompt(dir, "s1", 0)
	t.Cleanup(first.Stop)
	first.Observe(wire.SessionBlocked, "")
	// Negative wait: a release that skipped the lock would end the batch at once.
	select {
	case o := <-owners:
		t.Fatalf("owner during gx's batch = %+v; want no change", o)
	case <-time.After(300 * time.Millisecond):
	}

	endBatch()
	select {
	case o := <-owners:
		if !o.Self {
			t.Errorf("owner after gx's batch = %+v; want the viewer", o)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no owner report after gx's batch")
	}
}
