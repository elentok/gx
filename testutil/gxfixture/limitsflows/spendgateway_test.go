package limitsflows

import (
	"os"
	"strings"
	"testing"
	"time"

	wire "github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
)

// gatewayWant is what one shape's current gateway window must read.
type gatewayWant struct {
	period, symbol string
	used, limit    float64
	bar            int
	closed         bool // the period has ended: no open period yet
	older          int  // windows stepping back from the current one
	early          bool // the share span starts at an early reset
	resetMarks     int
	gap            bool
	share          bool
	gxTotal        bool
	start, end     string // fixed-date shapes only, UTC
	prevUsed       float64
	prevEndsAtCur  bool
}

var gatewayCases = map[string]gatewayWant{
	"gateway-weekly":                {period: "weekly", symbol: "$", used: 20, limit: 50, bar: 60, gap: true, share: true},
	"gateway-daily":                 {period: "daily", symbol: "$", used: 5, limit: 10, bar: 15, gap: true, share: true},
	"gateway-euro":                  {period: "daily", symbol: "€", used: 5, limit: 10, bar: 15, gap: true},
	"gateway-used-zero":             {period: "weekly", symbol: "$", used: 0, limit: 50, bar: 60},
	"gateway-past-reset-no-reading": {period: "weekly", symbol: "$", used: 40, limit: 50, bar: 60, closed: true, share: true},
	"gateway-limit-raised":          {period: "weekly", symbol: "$", used: 60, limit: 100, bar: 60, gap: true, share: true},
	"gateway-early-reset":           {period: "weekly", symbol: "$", used: 20, limit: 50, bar: 60, early: true, resetMarks: 1, gap: true, share: true},
	"gateway-last-sample-before-reset": {period: "weekly", symbol: "$", used: 6, limit: 50, bar: 60, older: 1, share: true,
		prevUsed: 30},
	"gateway-moved-reset-late-sample": {period: "weekly", symbol: "$", used: 6, limit: 50, bar: 60, gap: true, share: true},
	"gateway-reset-31st": {period: "monthly", symbol: "$", used: 100, limit: 250, bar: 1440, closed: true, share: true,
		start: "2026-02-28T00:00", end: "2026-03-31T00:00"},
	"gateway-dst-month": {period: "monthly", symbol: "$", used: 90, limit: 250, bar: 1440, closed: true, share: true,
		start: "2026-10-01T00:00", end: "2026-11-01T00:00"},
	"gateway-mixed-symbol":                {period: "weekly", symbol: "$", used: 20, limit: 50, bar: 60, gap: true, share: true},
	"gateway-monthly":                     {period: "monthly", symbol: "$", used: 215.13, limit: 250, bar: 1440, gap: true, share: true},
	"gateway-monthly-past":                {period: "monthly", symbol: "$", used: 215.13, limit: 250, bar: 1440, older: 1, gap: true, share: true, prevUsed: 240},
	"gateway-monthly-gap":                 {period: "monthly", symbol: "$", used: 215.13, limit: 250, bar: 1440, older: 1, gap: true, share: true, prevUsed: 200},
	"gateway-monthly-cut-short":           {period: "monthly", symbol: "$", used: 215.13, limit: 250, bar: 1440, older: 1, gap: true, share: true, prevUsed: 160, prevEndsAtCur: true},
	"gateway-monthly-before-first-sample": {period: "monthly", symbol: "$", used: 215.13, limit: 250, bar: 1440, gap: true, share: true},
	"gateway-monthly-to-weekly":           {period: "weekly", symbol: "$", used: 20, limit: 50, bar: 60, older: 1, gap: true, share: true},
	"gateway-monthly-partial-days":        {period: "monthly", symbol: "$", used: 215.13, limit: 250, bar: 1440, older: 1, gap: true, share: true, gxTotal: true},
	"gateway-groups":                      {period: "weekly", symbol: "$", used: 20, limit: 50, bar: 60, older: 4, gap: true, share: true, gxTotal: true},
	"gateway-codex":                       {period: "weekly", symbol: "$", used: 20, limit: 50, bar: 60, older: 4, gap: true, share: true, gxTotal: true},
}

// The shapes that make no card.
var noGatewayCard = []string{"gateway-period-no-reset", "gateway-reset-no-period", "gateway-no-limit", "no-period"}

func TestSpendGateway_ShapeReadsWhatItsNamePromises(t *testing.T) {
	for _, name := range spendlimitseed.GatewayShapes {
		want, ok := gatewayCases[name]
		if !ok {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startWith(t, "spend-limit", nil, "--shape", name)
			defer r.Stop(t)
			if spendlimitseed.HasRecords(name) {
				r.waitMigrated(t)
			}
			ws := stepBack(t, r, wire.LimitIDClaudeGateway)
			w := ws[0]
			if !w.Gateway || w.GatewayPeriod != want.period || w.GatewaySymbol != want.symbol || w.BarMinutes != want.bar {
				t.Errorf("gateway %v period %q symbol %q bar %d, want %q %q %d", w.Gateway, w.GatewayPeriod, w.GatewaySymbol, w.BarMinutes, want.period, want.symbol, want.bar)
			}
			if !near(w.GatewayUsed, want.used) || w.GatewayLimit != want.limit {
				t.Errorf("amount %v of %v, want %v of %v", w.GatewayUsed, w.GatewayLimit, want.used, want.limit)
			}
			if w.Open == want.closed || w.GatewayEarly != want.early || len(w.ResetEarly) != want.resetMarks || w.GapMark != want.gap || w.HasShare != want.share {
				t.Errorf("open=%v early=%v reset marks=%d gap=%v share=%v, want closed=%v early=%v marks=%d gap=%v share=%v",
					w.Open, w.GatewayEarly, len(w.ResetEarly), w.GapMark, w.HasShare, want.closed, want.early, want.resetMarks, want.gap, want.share)
			}
			if len(ws)-1 != want.older {
				t.Errorf("%d older windows, want %d", len(ws)-1, want.older)
			}
			if want.gxTotal && w.GxTotal <= 0 {
				t.Errorf("gx total %v, want the records' spend", w.GxTotal)
			}
			if want.start != "" {
				const layout = "2006-01-02T15:04"
				if got := w.Start.UTC().Format(layout); got != want.start {
					t.Errorf("start %s, want %s", got, want.start)
				}
				if got := w.End.UTC().Format(layout); got != want.end {
					t.Errorf("end %s, want %s", got, want.end)
				}
			}
			if want.prevUsed != 0 {
				if p := ws[1]; !near(p.GatewayUsed, want.prevUsed) {
					t.Errorf("older window used %v, want its last sample %v", p.GatewayUsed, want.prevUsed)
				} else if want.prevEndsAtCur && !p.End.Equal(w.Start) {
					t.Errorf("cut period ends %v, want the current start %v", p.End, w.Start)
				}
			}
		})
	}
}

func TestSpendGateway_CodexDoesNotCount(t *testing.T) {
	t.Parallel()
	total := func(name string) float64 {
		r := startWith(t, "spend-limit", nil, "--shape", name)
		defer r.Stop(t)
		r.waitMigrated(t)
		return window(t, r.spend(t), wire.LimitIDClaudeGateway).GxTotal
	}
	if g, c := total("gateway-groups"), total("gateway-codex"); g <= 0 || !near(g, c) {
		t.Errorf("gx total %v with Codex records, %v without: want the same", c, g)
	}
}

func TestSpendGateway_MonthlyToWeeklyKeepsBothPeriods(t *testing.T) {
	t.Parallel()
	r := startWith(t, "spend-limit", nil, "--shape", "gateway-monthly-to-weekly")
	defer r.Stop(t)
	ws := stepBack(t, r, wire.LimitIDClaudeGateway)
	if len(ws) != 2 {
		t.Fatalf("got %d windows, want the weekly one and the monthly one", len(ws))
	}
	cur, old := ws[0], ws[1]
	if got := cur.End.Sub(cur.Start); got != 7*24*time.Hour {
		t.Errorf("current period %v long, want a week", got)
	}
	if got := old.End.Sub(old.Start); got < 28*24*time.Hour || !old.End.Before(cur.Start) {
		t.Errorf("older period %v long, ends %v: want a month before the weekly one", got, old.End)
	}
	if old.GatewayPeriod != "monthly" || old.BarMinutes != 1440 {
		t.Errorf("older period %q with %d-minute bars, want monthly and 1440", old.GatewayPeriod, old.BarMinutes)
	}
}

func TestSpendGateway_NoCardShapes(t *testing.T) {
	for _, name := range noGatewayCard {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startWith(t, "spend-limit", nil, "--shape", name)
			defer r.Stop(t)
			s := r.spend(t)
			for _, w := range s.Windows {
				if w.LimitID == wire.LimitIDClaudeGateway {
					t.Errorf("shape %s has a gateway window: %+v", name, statsspend.Window{LimitID: w.LimitID, Start: w.Start})
				}
			}
		})
	}
}

func TestSpendGateway_EveryShapeIsInTheCatalog(t *testing.T) {
	b, err := os.ReadFile("../../../webui/e2e/CATALOG.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, name := range spendlimitseed.GatewayShapes {
		if !strings.Contains(text, "`"+name+"`") {
			t.Errorf("webui/e2e/CATALOG.md has no entry for the shape %s", name)
		}
	}
}
