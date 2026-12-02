package runs

import (
	"log/slog"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
)

func TestRunRegistry_LoginHoldMarkSetsClearsAndReportsChange(t *testing.T) {
	t.Parallel()
	r, _, err := Open(t.TempDir(), slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	const addr = "p:e/01"
	r.runs[addr] = TrackedRun{Run: Run{Address: addr}}
	hold := claudeauth.LoginHold{Error: "authentication_failed", Status: 401, Since: time.Now()}
	held := func() *claudeauth.LoginHold {
		run, _ := r.Tracked(addr)
		return run.LoginHold
	}
	mark := func(what, address string, h *claudeauth.LoginHold, changed bool) {
		t.Helper()
		if got := r.MarkLoginHold(address, h); got != changed {
			t.Errorf("%s: changed = %v, want %v", what, got, changed)
		}
	}

	mark("set", addr, &hold, true)
	if got := held(); got == nil || *got != hold {
		t.Fatalf("hold = %+v, want %+v", got, hold)
	}
	same := hold
	mark("same hold again", addr, &same, false)
	other := hold
	other.Status = 403
	mark("another error", addr, &other, true)
	mark("clear", addr, nil, true)
	if got := held(); got != nil {
		t.Errorf("hold after clear = %+v, want none", got)
	}
	mark("clear again", addr, nil, false)
	mark("untracked run", "p:e/02", &hold, false)
}
