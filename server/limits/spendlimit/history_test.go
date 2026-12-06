package spendlimit

import (
	"slices"
	"testing"
	"time"

	wire "github.com/elentok/gx/server/wire/spendlimit"
)

func limit(used float64) *Limit {
	return &Limit{Used: used, Limit: 100, Symbol: "$", Period: wire.SpendPeriodMonthly}
}

func record(t *testing.T, h *History, l *Limit, now int64) bool {
	t.Helper()
	kept, err := h.Record(l, now)
	if err != nil {
		t.Fatal(err)
	}
	return kept
}

func TestHistoryRecordRule(t *testing.T) {
	reset := time.Unix(5000, 0)
	base := func() *Limit { l := limit(10); l.ResetsAt = reset; return l }
	tests := []struct {
		name string
		next func() *Limit
		at   int64
		want bool
	}{
		{"unchanged under an hour", base, 1000 + 3599, false},
		{"unchanged an hour old", base, 1000 + 3600, true},
		{"amount used", func() *Limit { l := base(); l.Used = 11; return l }, 1001, true},
		{"limit", func() *Limit { l := base(); l.Limit = 200; return l }, 1001, true},
		{"reset time", func() *Limit { l := base(); l.ResetsAt = reset.Add(time.Hour); return l }, 1001, true},
		{"symbol", func() *Limit { l := base(); l.Symbol = "€"; return l }, 1001, true},
		{"period", func() *Limit { l := base(); l.Period = wire.SpendPeriodDaily; return l }, 1001, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := OpenHistory(t.TempDir())
			if !record(t, h, base(), 1000) {
				t.Fatal("first reading kept no sample")
			}
			if got := record(t, h, tc.next(), tc.at); got != tc.want {
				t.Errorf("kept = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHistoryNoReadableResetStoresNone(t *testing.T) {
	h := OpenHistory(t.TempDir())
	record(t, h, limit(10), 1000)
	if got := h.Samples()[0].ResetsAt; got != 0 {
		t.Errorf("resets_at = %d, want 0", got)
	}
}

func TestHistorySurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	h := OpenHistory(dir)
	l := limit(10)
	l.ResetsAt = time.Unix(5000, 0)
	record(t, h, l, 1000)
	record(t, h, limit(12), 1100)
	want := []Sample{
		{Used: 10, Limit: 100, Symbol: "$", Period: wire.SpendPeriodMonthly, ResetsAt: 5000, ReceivedAt: 1000},
		{Used: 12, Limit: 100, Symbol: "$", Period: wire.SpendPeriodMonthly, ReceivedAt: 1100},
	}
	if got := OpenHistory(dir).Samples(); !slices.Equal(got, want) {
		t.Errorf("samples = %+v, want %+v", got, want)
	}
}

func TestSeedHistoryReadsBack(t *testing.T) {
	dir := t.TempDir()
	want := []Sample{{Used: 3, Limit: 9, Symbol: "€", Period: wire.SpendPeriodWeekly, ResetsAt: 77, ReceivedAt: 5}}
	if err := SeedHistory(dir, want); err != nil {
		t.Fatal(err)
	}
	if got := OpenHistory(dir).Samples(); !slices.Equal(got, want) {
		t.Errorf("samples = %+v, want %+v", got, want)
	}
}

func TestDailyAmounts(t *testing.T) {
	day := func(d int) int64 { return time.Date(2026, 3, d, 12, 0, 0, 0, time.Local).Unix() }
	key := func(d int) string { return time.Unix(day(d), 0).In(time.Local).Format(dayLayout) }
	s := func(used float64, reset int64, d int) Sample {
		return Sample{Used: used, Limit: 100, Symbol: "$", ResetsAt: reset, ReceivedAt: day(d)}
	}
	tests := []struct {
		name    string
		samples []Sample
		want    map[string]float64
	}{
		{"first sample adds nothing", []Sample{s(5, 100, 1)}, map[string]float64{}},
		{"a rise counts for the later day", []Sample{s(5, 100, 1), s(8, 100, 2)}, map[string]float64{key(2): 3}},
		{"a drop adds nothing and is the baseline", []Sample{s(8, 100, 1), s(2, 100, 2), s(5, 100, 3)},
			map[string]float64{key(3): 3}},
		{"a later reset counts the whole amount", []Sample{s(8, 100, 1), s(4, 200, 2)}, map[string]float64{key(2): 4}},
		{"a reset 30 seconds later is the same period", []Sample{s(8, 100, 1), s(10, 130, 2)}, map[string]float64{key(2): 2}},
		{"a reset 30 seconds earlier is the same period", []Sample{s(8, 130, 1), s(10, 100, 2)}, map[string]float64{key(2): 2}},
		{"an earlier reset adds nothing", []Sample{s(8, 200, 1), s(20, 100, 2)}, map[string]float64{}},
		{"no reset counts only a rise", []Sample{s(8, 100, 1), s(10, 0, 2), s(3, 0, 3), s(4, 0, 4)},
			map[string]float64{key(2): 2, key(4): 1}},
		{"next readable reset is compared with the last readable", []Sample{s(8, 100, 1), s(9, 0, 2), s(2, 200, 3)},
			map[string]float64{key(2): 1, key(3): 2}},
		{"the first readable reset after unreadable ones is no move", []Sample{s(8, 0, 1), s(9, 0, 2), s(10, 100, 3)},
			map[string]float64{key(2): 1, key(3): 1}},
		{"a changed limit has no effect", []Sample{s(5, 100, 1), {Used: 7, Limit: 500, Symbol: "$", ResetsAt: 100, ReceivedAt: day(2)}},
			map[string]float64{key(2): 2}},
		{"other currencies are left out", []Sample{
			{Used: 50, Limit: 100, Symbol: "€", ResetsAt: 100, ReceivedAt: day(1)}, s(5, 100, 2), s(9, 100, 3)},
			map[string]float64{key(3): 4}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := DailyAmounts(tc.samples)
			if len(got) != len(tc.want) {
				t.Fatalf("days = %v, want %v", got, tc.want)
			}
			for k, v := range tc.want {
				if got[k] != v {
					t.Errorf("day %s = %v, want %v (all %v)", k, got[k], v, got)
				}
			}
		})
	}
}

func TestDailyAmountsFirstSampleIsOfTheNewestCurrency(t *testing.T) {
	_, first := DailyAmounts([]Sample{
		{Symbol: "€", ReceivedAt: 10}, {Symbol: "$", ReceivedAt: 20}, {Symbol: "$", ReceivedAt: 30}})
	if first != 20 {
		t.Errorf("first = %d, want 20", first)
	}
}
