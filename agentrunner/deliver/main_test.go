package deliver_test

import (
	"os"
	"testing"

	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/tuiclaude"
)

// The test binary doubles as the fake programs the held-program tests launch;
// without these hooks it would fork without end.
func TestMain(m *testing.M) {
	if os.Getenv(agentfake.TUIEnv) == "1" {
		tuiclaude.TUIClaude()
	}
	if os.Getenv(agentfake.ProgramEnv) == "1" {
		agentfake.Program()
	}
	agentfake.RegisterHarness()
	os.Exit(m.Run())
}
