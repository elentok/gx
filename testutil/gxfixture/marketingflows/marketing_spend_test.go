package marketingflows

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/tokenledger"
)

// Large: the imported transcripts could give the Spend page wrong totals or gaps; only a live server imports and serves them.
func TestMarketingWeeklyGatewaySpend(t *testing.T) {
	// Coverage is seeded through the next local midnight. Run the read on the fixture's start day.
	now := time.Now()
	r := start(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	spend, err := r.client.Reads.StatsSpend(ctx, apiclient.SpendQuery{})
	if err != nil {
		t.Fatalf("read marketing Spend: %v", err)
	}
	if len(spend.Windows) == 0 {
		t.Fatalf("marketing Spend has no windows, want a weekly Claude gateway window (lines: %v)", spend.Lines)
	}
	window := spend.Windows[0]
	gw := window.Gateway
	if gw == nil || !window.Open || window.Harness != "Claude" ||
		gw.Period != string(spendlimit.SpendPeriodWeekly) || gw.Symbol != "$" ||
		gw.Used != 20 || gw.Limit != 50 || window.Percent != 40 || window.BarMinutes != 60 {
		t.Fatalf("marketing Spend first window: gateway=%+v open=%t harness=%q percent=%g bar minutes=%d; want open Claude weekly gateway, $20.00 of $50.00, 40%% and hourly bars",
			gw, window.Open, window.Harness, window.Percent, window.BarMinutes)
	}
	totals := make(map[string]float64)
	for _, bar := range window.Bars {
		for group, dollars := range bar.Groups {
			totals[group] += dollars
		}
	}
	design, judge, other := totals[tokenledger.GroupDesign], totals[tokenledger.GroupJudge], totals[tokenledger.GroupOther]
	if len(totals) != 3 || design <= 0 || judge <= 0 || other <= 0 || math.Abs(design+judge+other-20) > 1e-6 {
		t.Errorf("marketing Spend bar totals = %v, want Design, Judge and Other adding to $20.00", totals)
	}

	if window.GapMark || len(window.Outages) != 0 || len(window.Segments) != 1 {
		t.Fatalf("marketing Spend limit line: gap=%t outages=%v segments=%d, want one continuous segment",
			window.GapMark, window.Outages, len(window.Segments))
	}
	segment := window.Segments[0]
	points := segment.Points
	next := window.Start
	for _, point := range points {
		if !point.At.Equal(next) {
			t.Fatalf("marketing Spend limit sample at %s, want hourly sample at %s", point.At, next)
		}
		next = next.Add(time.Hour)
	}
	if len(points) == 0 {
		t.Fatal("marketing Spend limit line has no points, want hourly samples")
	}
	last := points[len(points)-1]
	if !last.At.Equal(gw.SampleAt) || last.Percent != 40 || next.Before(now) || segment.End.Before(now.Truncate(time.Second)) {
		t.Errorf("marketing Spend last limit point = %+v, sample time = %s, line end = %s, want a current 40%% sample and line through %s",
			last, gw.SampleAt, segment.End, now)
	}

	for _, day := range spend.Coverage {
		if day.Claude != "observed" {
			t.Errorf("marketing Spend coverage on %s = %q, want observed", day.Day, day.Claude)
		}
	}
	if today := now.Format(time.DateOnly); len(spend.Coverage) == 0 || spend.Coverage[len(spend.Coverage)-1].Day != today {
		t.Errorf("marketing Spend coverage = %+v, want it to end on %s", spend.Coverage, today)
	}
	if window.AtLeast {
		t.Error("marketing Spend total is marked at least, want full coverage")
	}
}
