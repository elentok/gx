package scenariogoldens_test

import (
	"os"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
)

// TestMain pins the zone: the stats-page day builder writes local noon or
// midnight, so its bytes change by zone.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	time.Local = time.UTC
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}
