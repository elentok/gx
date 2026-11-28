package servertest

import (
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/testutil/runnerfake"
)

func TestWithRunner_AppliesToAnyConfig(t *testing.T) {
	t.Parallel()
	fake := runnerfake.NewRunner()
	var c server.Config

	WithRunner(fake)(&c)

	if c.Runner != fake || c.RunnerFor("pty", "proj") != fake {
		t.Errorf("Runner = %v, want the given runner for the configured one and every pair", c.Runner)
	}
}
