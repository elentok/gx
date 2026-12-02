package sched

import (
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
)

const heldAddr = "proj:epic-a/01"

// heldLauncher is a Launcher with one tracked run and no writer or merger, so a
// settle that tries to pause or finish cannot pass.
func heldLauncher(t *testing.T) (*Launcher, *runs.Registry, <-chan wire.Event) {
	t.Helper()
	reg, _, err := runs.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	reg.Put(runs.TrackedRun{Run: runs.Run{Address: heldAddr}})
	b := broker.New(0)
	evs, cancel, err := b.Subscribe(b.CurrentSeq())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cancel)
	return NewLauncher(LauncherDeps{Registry: reg, Events: b, Guards: runs.NewGuards()}), reg, evs
}

func TestClaudeLoginHoldPublishesOneTicketChangedPerChange(t *testing.T) {
	t.Parallel()
	l, _, evs := heldLauncher(t)
	hold := &claudeauth.LoginHold{Error: "authentication_failed", Status: 401, Since: time.Unix(1, 0)}

	l.markLoginHold(heldAddr, hold)
	l.markLoginHold(heldAddr, hold)
	l.markLoginHold(heldAddr, nil)

	if got := len(evs); got != 2 {
		t.Fatalf("events = %d, want 2", got)
	}
	for range 2 {
		if ev := <-evs; ev.Type != wire.EventTicketChanged {
			t.Errorf("event = %s, want %s", ev.Type, wire.EventTicketChanged)
		}
	}
}

func TestClaudeLoginSettleOfAStoppingServerWritesNothing(t *testing.T) {
	t.Parallel()
	l, reg, evs := heldLauncher(t)

	l.settleRun(runContext{ticketAddr: heldAddr}, supervise.ErrServerStopping)

	run, ok := reg.Tracked(heldAddr)
	if !ok {
		t.Fatal("run is no longer tracked")
	}
	if run.Settling {
		t.Error("run is marked as settling")
	}
	if got := len(evs); got != 0 {
		t.Errorf("events = %d, want none", got)
	}
}
