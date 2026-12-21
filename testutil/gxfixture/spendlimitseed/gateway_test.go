package spendlimitseed

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	wire "github.com/elentok/gx/server/wire/spendlimit"
)

func TestGatewayResetShapesSeedRecords(t *testing.T) {
	now := time.Date(2026, time.June, 10, 10, 30, 0, 0, time.UTC)
	later := now.AddDate(1, 0, 0)
	for _, shape := range []string{
		"gateway-early-reset", "gateway-last-sample-before-reset", "gateway-moved-reset-late-sample",
		"gateway-reset-31st", "gateway-dst-month",
	} {
		if !HasRecords(shape) {
			t.Errorf("%s: HasRecords = false, want true", shape)
			continue
		}
		if seed := gateways[shape].records(now); seed.Claude == nil || len(seed.Claude.Transcripts) == 0 {
			t.Errorf("%s: no Claude records", shape)
		}
	}

	for shape, reset := range map[string]time.Time{"gateway-reset-31st": reset31st, "gateway-dst-month": resetDST} {
		start := spendlimit.PeriodStart(wire.SpendPeriodMonthly, reset)
		var before, inside, after int
		usage := gateways[shape].records(now).Claude
		for _, tr := range usage.Transcripts {
			for _, turn := range tr.Turns {
				switch {
				case turn.At.Before(start):
					before++
				case turn.At.Before(reset):
					inside++
				default:
					after++
				}
			}
		}
		if before == 0 || inside == 0 || after == 0 {
			t.Errorf("%s: turns before/inside/after = %d/%d/%d, want all > 0", shape, before, inside, after)
		}
		moved := gateways[shape].records(later).Claude
		if len(moved.Transcripts) != len(usage.Transcripts) {
			t.Fatalf("%s: transcript count moves with now", shape)
		}
		for i, tr := range usage.Transcripts {
			for j, turn := range tr.Turns {
				if !turn.At.Equal(moved.Transcripts[i].Turns[j].At) {
					t.Errorf("%s: turn date moves with now: %v vs %v", shape, turn.At, moved.Transcripts[i].Turns[j].At)
				}
			}
		}
	}
}
