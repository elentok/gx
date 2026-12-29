package checkssection_test

import (
	"os"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
)

// The servertest harness runs this test binary as its session holder;
// without the call the binary re-runs the suite in every child and forks
// without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	// Away from UTC, so a UTC-day bucket disagrees with the local one.
	time.Local = time.FixedZone("test", 3*60*60)
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}
