package limits_test

import (
	"context"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

func limitsHarness(t *testing.T) *servertest.Harness {
	t.Helper()
	return servertest.StartWithStore(t, t.TempDir(), servertest.WithTestHolder())
}

func sendLimits(t *testing.T, h *servertest.Harness, r wire.LimitsReport) wire.LimitsReportResult {
	t.Helper()
	res, err := h.Client.Admin.ReportLimits(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func limitWin(pct float64, resets int64) *wire.LimitWindow {
	return &wire.LimitWindow{UsedPercentage: pct, ResetsAt: resets}
}

// seedLimits stores windows the way a server that takes no reports can have
// them, and restarts it on them.
func seedLimits(t *testing.T, h *servertest.Harness, r wire.LimitsReport) {
	t.Helper()
	for _, w := range []*wire.LimitWindow{r.FiveHour, r.SevenDay} {
		if w != nil {
			w.ReceivedAt = time.Now().Unix()
		}
	}
	if err := limits.SeedState(h.StateDir, r); err != nil {
		t.Fatal(err)
	}
	h.Restart(t)
}

func TestLimitsReport_IsANoOp(t *testing.T) {
	h := limitsHarness(t)
	if got := sendLimits(t, h, wire.LimitsReport{FiveHour: limitWin(34, 4_000_000_000)}); got.Refused || got.FiveHour != nil || got.SevenDay != nil {
		t.Fatalf("report to an empty store = %+v, want nothing stored", got)
	}

	seeded := limitWin(50, 4_000_000_000)
	seedLimits(t, h, wire.LimitsReport{FiveHour: seeded})
	check := func(name string, r wire.LimitsReport) {
		t.Helper()
		got := sendLimits(t, h, r)
		if got.Refused || got.SevenDay != nil || got.FiveHour == nil || *got.FiveHour != *seeded {
			t.Errorf("%s: res = %+v, five_hour = %+v, want only the seeded %+v", name, got, got.FiveHour, *seeded)
		}
	}
	for name, r := range map[string]wire.LimitsReport{
		"higher":              {FiveHour: limitWin(60, 4_000_000_000), SevenDay: limitWin(5, 4_000_100_000)},
		"lower":               {FiveHour: limitWin(40, 4_000_000_000)},
		"earlier reset":       {FiveHour: limitWin(60, 3_999_999_000)},
		"percentage over 100": {FiveHour: limitWin(101, 4_000_000_000)},
		"negative percentage": {SevenDay: limitWin(-1, 4_000_000_000)},
		"resets_at zero":      {FiveHour: limitWin(10, 0)},
	} {
		check(name, r)
	}

	h.Restart(t)
	check("after restart", wire.LimitsReport{})
}
