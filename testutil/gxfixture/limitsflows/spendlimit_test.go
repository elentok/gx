package limitsflows

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
	"github.com/elentok/gx/testutil/readfake"
)

// gateway is the control file for one gateway text.
func gateway(text string) readfake.Control {
	return readfake.Control{Claude: readfake.Provider{Mode: readfake.ModeGateway, Text: text}}
}

// Large: a shape could seed a summary unlike its name, so flows test the wrong state; only a started server computes it.
func TestSpendLimit_ShapesSeedTheSummary(t *testing.T) {
	for _, tc := range []struct {
		shape         string
		used, limit   float64
		percent       int
		period        spendlimit.SpendPeriod
		reset         string // "future", "past" or "none"
		reached, wait bool
	}{
		{"", 215.13, 250, 86, spendlimit.SpendPeriodMonthly, "future", false, false},
		{"low", 215.13, 250, 86, spendlimit.SpendPeriodMonthly, "future", false, false},
		{"hold", 250, 250, 100, spendlimit.SpendPeriodMonthly, "future", true, false},
		{"past-reset", 215.13, 250, 86, spendlimit.SpendPeriodMonthly, "past", false, true},
		{"no-period", 215.13, 250, 86, "", "none", false, false},
		{"no-limit", 0, 0, 0, "", "", false, false},
	} {
		t.Run(tc.shape, func(t *testing.T) {
			t.Parallel()
			var flags []string
			if tc.shape != "" {
				flags = []string{"--shape", tc.shape}
			}
			sum := startReading(t, "spend-limit", flags...).summary(t)
			if sum.Spend.Today != spendlimitseed.GxSpendToday {
				t.Errorf("spend today %v, want %v", sum.Spend.Today, spendlimitseed.GxSpendToday)
			}
			if sum.Codex != nil {
				t.Errorf("codex block %+v, want none", sum.Codex)
			}
			if tc.shape == "no-limit" {
				if sum.SpendLimit != nil || sum.Mode != wire.UsageModeSpending {
					t.Errorf("spend limit %+v, mode %q, want no block and spending", sum.SpendLimit, sum.Mode)
				}
				return
			}
			if age := time.Since(time.Unix(sum.Limits.ReadAt, 0)); age < 0 || age > time.Minute {
				t.Errorf("read %v ago, want within a minute", age)
			}
			s := sum.SpendLimit
			if s == nil {
				t.Fatalf("no spend limit block; summary %+v", sum)
			}
			if s.Used != tc.used || s.Limit != tc.limit || s.Percent != tc.percent || s.Period != tc.period {
				t.Errorf("block %+v, want %v/%v (%d%%) %q", s, tc.used, tc.limit, tc.percent, tc.period)
			}
			if s.Reached != tc.reached || s.Waiting != tc.wait {
				t.Errorf("reached %v waiting %v, want %v and %v", s.Reached, s.Waiting, tc.reached, tc.wait)
			}
			switch now := time.Now().Unix(); tc.reset {
			case "future":
				if s.ResetsAt <= now {
					t.Errorf("reset %d is not in the future", s.ResetsAt)
				}
			case "past":
				if s.ResetsAt == 0 || s.ResetsAt >= now {
					t.Errorf("reset %d is not in the past", s.ResetsAt)
				}
			default:
				if s.ResetsAt != 0 {
					t.Errorf("reset %d, want none", s.ResetsAt)
				}
			}
		})
	}
}

// Large: a below-limit spend could still hold the queue; only the whole server connects the usage read to the queue gate.
func TestSpendLimit_QueuedTicketRuns(t *testing.T) {
	t.Parallel()
	f := startReading(t, "spend-limit")
	f.Gx(t, "server", "queue", "add", "demo:ready-epic")
	f.WaitStatus(t, "demo:ready-epic/01", "done")
}
