package scenariogoldens_test

import (
	"os"
	"testing"
	"time"
)

// TestMain pins the zone: the stats-page day builder writes local noon or
// midnight, so its bytes change by zone.
func TestMain(m *testing.M) {
	time.Local = time.UTC
	os.Exit(m.Run())
}
