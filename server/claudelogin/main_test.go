package claudelogin_test

import (
	"os"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/claudefake"
)

// The servertest harness runs this test binary as its session holder;
// without the call the binary re-runs the suite in every child and forks
// without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	claudefake.Warm()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}
