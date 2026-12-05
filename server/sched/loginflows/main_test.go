package loginflows_test

import (
	"os"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
)

// The servertest harness runs this test binary as its session holder;
// without the call the binary re-runs the suite in every child and forks
// without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	// The headless runner runs this test binary as its claude.
	if os.Getenv(agentfake.ClaudeEnv) == "1" {
		agentfake.Claude()
	}
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}
