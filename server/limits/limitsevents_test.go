package limits_test

import (
	"github.com/elentok/gx/server/servertest/rigs"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

const limitsEventInterval = 50 * time.Millisecond

func limitsEventHarness(t *testing.T) *servertest.Harness {
	t.Helper()
	return servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder(),
		func(c *server.Config) { c.LimitsEventInterval = limitsEventInterval })
}

// limitsEvents counts the limits-changed events on ch until it is quiet.
func limitsEvents(ch <-chan wire.Event) int {
	n := 0
	for {
		select {
		case ev := <-ch:
			if ev.Type == wire.EventLimitsChanged {
				n++
			}
		case <-time.After(10 * limitsEventInterval):
			return n
		}
	}
}

func wantLimitsEvents(t *testing.T, ch <-chan wire.Event, want int) {
	t.Helper()
	if got := limitsEvents(ch); got != want {
		t.Fatalf("limits-changed events = %d, want %d", got, want)
	}
}

func TestLimitsEvent_ReportPublishesNothing(t *testing.T) {
	h := limitsEventHarness(t)
	ch := rigs.EventStream(t, h)
	sendLimits(t, h, wire.LimitsReport{FiveHour: limitWin(34, 4_000_000_000), SevenDay: limitWin(5, 4_000_100_000)})
	sendLimits(t, h, wire.LimitsReport{FiveHour: limitWin(40, 4_000_000_000)})
	wantLimitsEvents(t, ch, 0)
}
