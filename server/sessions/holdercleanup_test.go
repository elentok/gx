package sessions_test

import (
	"os/exec"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/holderstop"
)

// A test that ends while its holder is still starting leaves no holder behind:
// the harness cleanup finds it in the process table and waits for it to go.
// Large: a starting holder could leak, which needs a real holder mid-start.
func TestHarnessCleanup_StopsAHolderStillStarting(t *testing.T) {
	t.Parallel()
	var conv string
	t.Run("session", func(t *testing.T) {
		_, _, _, _, conv = startFakeSession(t, servertest.WithEnv(holderstop.StartDelayEnv+"=1s"))
	})
	// The subtest's cleanups have run: nothing may be left to find.
	if exec.Command("pgrep", "-f", conv).Run() == nil {
		_ = exec.Command("pkill", "-f", conv).Run()
		t.Fatal("the session's holder outlived the harness cleanup")
	}
}
