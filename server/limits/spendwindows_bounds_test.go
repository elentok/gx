package limits

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
)

func TestPastSpendBounds_NoSpendQueryUntilFilled_NoWindowEndsAtFirstSpend(t *testing.T) {
	id := wire.LimitIDClaude5h
	r1, r2 := winNow.Add(-2*time.Hour), winNow.Add(-30*time.Hour)
	r := fakeReadings{id: {smp(id, 10, r2, r2.Add(-time.Hour)), smp(id, 20, r1, r1.Add(-time.Hour))}}
	first := r2.Add(time.Hour) // the older real window ends before the first spend day
	ws := PastSpendBounds(r, id, spanStart(limitFiveHourSpan), time.Hour, first, winNow)
	if len(ws) == 0 || len(ws[0].Segments) != 0 || ws[0].ShowDollars {
		t.Fatalf("bounds carry no line: %+v", ws)
	}
	for _, w := range ws {
		if !w.End.After(first) {
			t.Errorf("window %v-%v ends at or before the first spend day %v", w.Start, w.End, first)
		}
	}
	queries := 0
	if err := ws[0].FillPast(func(_, _ time.Time) (float64, error) { queries++; return 4, nil }); err != nil {
		t.Fatal(err)
	}
	if queries != 1 || !ws[0].ShowDollars || len(ws[0].Segments) == 0 {
		t.Fatalf("picked window: %d queries, %+v", queries, ws[0])
	}
}
