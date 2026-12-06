// Package holderattach is the test helpers that attach to a session's holder
// and wait for the input. It lives apart from servertest to stay under its size
// guard.
package holderattach

import (
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner/holder"
)

// OwnerWait bounds a wait for the holder to hand over or report a state.
const OwnerWait = 10 * time.Second

// WaitForOwnInput reads owner reports until the attach has the input. It closes
// the attach after a while, so a hold nobody ends fails rather than hangs.
func WaitForOwnInput(t *testing.T, a *holder.HolderAttach, owner holder.AttachOwner) {
	t.Helper()
	watchdog := time.AfterFunc(OwnerWait, func() { _ = a.Close() })
	defer watchdog.Stop()
	for !owner.Self {
		owner = NextOwner(t, a)
	}
}

// AttachToSession attaches to the session's holder and returns the owner
// report that comes with it.
func AttachToSession(t *testing.T, dir string) (*holder.HolderAttach, holder.AttachOwner) {
	t.Helper()
	c, err := holder.DialHolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.Attach()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a, NextOwner(t, a)
}

// NextOwner reads attach messages until an owner report.
func NextOwner(t *testing.T, a *holder.HolderAttach) holder.AttachOwner {
	t.Helper()
	for {
		m, err := a.Next()
		if err != nil {
			t.Fatalf("waiting for an owner report: %v", err)
		}
		if m.Type == holder.StreamOwner {
			return m.Owner
		}
	}
}
