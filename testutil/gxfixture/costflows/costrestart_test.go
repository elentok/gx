package costflows

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// Large: the fixture ends when a server it did not expect to exit does; only a real fixture shows it.
func TestCostPerSessionFixture_ServerRestartKeepsTheFixture(t *testing.T) {
	for _, shape := range []string{"live", "rest"} {
		t.Run(shape, func(t *testing.T) {
			t.Parallel()
			r := fixturetest.StartWith(t, "cost-per-session", nil, "--shape", shape)
			if r.MigrateDir == "" {
				t.Fatal("the output has no migrate_dir, so the fixture has no server control script")
			}
			for _, verb := range []string{"kill", "start"} {
				if out, err := exec.Command(filepath.Join(r.MigrateDir, "server"), verb).CombinedOutput(); err != nil {
					t.Fatalf("server %s: %v\n%s", verb, err, out)
				}
			}
			if !testutil.Poll(r.BudgetLeft(), 100*time.Millisecond, func() bool {
				_, err := r.TrySnapshot()
				return err == nil
			}) {
				t.Fatal("the server did not serve a snapshot after the restart")
			}
			// A fixture that ended with its first server fails to stop cleanly.
			r.Stop(t)
		})
	}
}
