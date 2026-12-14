package spendlimit

import (
	"reflect"
	"slices"
	"testing"
	"time"

	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// stDays is the range's local days: n days ending today (fcNow).
func stDays(n int) []time.Time {
	var out []time.Time
	for i := n - 1; i >= 0; i-- {
		out = append(out, dayStart(fcNow, i))
	}
	return out
}

func stSample(daysAgo int, used float64, period wire.SpendPeriod, reset int64) Sample {
	return Sample{Used: used, Limit: 100, Symbol: "$", Period: period, ResetsAt: reset,
		ReceivedAt: dayStart(fcNow, daysAgo).Add(2 * time.Hour).Unix()}
}

func stBlock(period wire.SpendPeriod, reset int64) *wire.SpendLimit {
	return &wire.SpendLimit{Used: 40, Limit: 100, Symbol: "$", Percent: 40, Period: period, ResetsAt: reset}
}

func TestDecorate_SetsTheChipAndForecastThatTheirFunctionsGive(t *testing.T) {
	reset := fcNow.Add(48 * time.Hour).Unix()
	samples := []Sample{stSample(4, 0, "", 0), stSample(3, 10, "", 0), stSample(0, 30, wire.SpendPeriodMonthly, reset)}
	block := stBlock(wire.SpendPeriodMonthly, reset)
	amounts, firstAt := DailyAmounts(samples)

	gotAmounts, gotFirstAt, gotForecast := Decorate(block, samples, fcNow)

	if !reflect.DeepEqual(block.Chip, Chip(amounts, firstAt, fcNow)) {
		t.Errorf("chip = %+v, want %+v", block.Chip, Chip(amounts, firstAt, fcNow))
	}
	want := Forecast(amounts, firstAt, *block, fcNow)
	if block.Forecast == nil || gotForecast == nil || !reflect.DeepEqual(*block.Forecast, want) || !reflect.DeepEqual(*gotForecast, want) {
		t.Errorf("forecast = %+v, returned %+v, want %+v", block.Forecast, gotForecast, want)
	}
	if gotFirstAt != firstAt || !reflect.DeepEqual(gotAmounts, amounts) {
		t.Errorf("returned amounts %v at %d, want %v at %d", gotAmounts, gotFirstAt, amounts, firstAt)
	}
}

func TestBuildStats_NoSamples(t *testing.T) {
	got := BuildStats(nil, nil, stDays(3), fcNow)
	if got.HasSamples || got.Currency != "" || got.Days == nil || len(got.Days) != 0 || got.Limit != nil {
		t.Errorf("block = %+v, want empty with a non-nil empty days list", got)
	}
}

func TestBuildStats_HistoryFields(t *testing.T) {
	reset := fcNow.Add(10 * 24 * time.Hour).Unix()
	samples := []Sample{
		{Used: 1, Limit: 100, Symbol: "€", ReceivedAt: stSample(6, 0, "", 0).ReceivedAt},
		stSample(4, 10, wire.SpendPeriodMonthly, reset),
		stSample(3, 20, wire.SpendPeriodMonthly, reset),
		stSample(2, 30, wire.SpendPeriodMonthly, reset),
		stSample(0, 40, wire.SpendPeriodMonthly, reset),
	}
	got := BuildStats(samples, nil, stDays(7), fcNow)
	if !got.HasSamples || got.Currency != "$" {
		t.Errorf("has_samples/currency = %v/%q, want true/$", got.HasSamples, got.Currency)
	}
	// The euro sample is another currency: the first dollar sample is 4 days ago.
	noData := []bool{true, true, false, false, false, false, false}
	for i, d := range got.Days {
		if d.NoData != noData[i] {
			t.Errorf("day %d no_data = %v, want %v", i, d.NoData, noData[i])
		}
	}
	if got.Sum != 30 || got.Average != 6 || got.StartDay != fcDay(4) {
		t.Errorf("sum/average/start_day = %v/%v/%q, want 30/6/%s", got.Sum, got.Average, got.StartDay, fcDay(4))
	}
	if short := BuildStats(samples[3:], nil, stDays(7), fcNow); short.WeekAverage != nil {
		t.Errorf("week_average = %v, want none below 3 full days", *short.WeekAverage)
	}
	if got.Limit != nil || got.Forecast != nil || got.Samples != nil || got.AxisStart != 0 || got.AxisEnd != 0 {
		t.Errorf("limit fields set without a stored limit: %+v", got)
	}
	if full := BuildStats(samples, nil, stDays(4), fcNow); full.StartDay != "" {
		t.Errorf("start_day = %q, want none when the range starts at the data", full.StartDay)
	}
}

func TestBuildStats_WeekAverageNeedsThreeFullDays(t *testing.T) {
	// First sample 4 days ago: days 3, 2 and 1 ago are full.
	samples := []Sample{
		stSample(4, 0, "", 0), stSample(3, 3, "", 0), stSample(2, 9, "", 0), stSample(1, 18, "", 0),
	}
	got := BuildStats(samples, nil, stDays(7), fcNow)
	if got.WeekAverage == nil || *got.WeekAverage != 6 {
		t.Errorf("week_average = %v, want 6", got.WeekAverage)
	}
	if got.Limit != nil {
		t.Errorf("limit = %+v, want none", got.Limit)
	}
}

func TestBuildStats_AxisByPeriod(t *testing.T) {
	reset := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	samples := []Sample{stSample(3, 5, "", reset.Unix()), stSample(0, 40, "", reset.Unix())}
	tests := []struct {
		period wire.SpendPeriod
		start  time.Time
	}{
		{wire.SpendPeriodDaily, time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)},
		{wire.SpendPeriodWeekly, time.Date(2026, 6, 24, 0, 0, 0, 0, time.UTC)},
		{wire.SpendPeriodMonthly, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range tests {
		t.Run(string(tc.period), func(t *testing.T) {
			got := BuildStats(samples, stBlock(tc.period, reset.Unix()), stDays(7), fcNow)
			if got.AxisStart != tc.start.Unix() || got.AxisEnd != reset.Unix() {
				t.Errorf("axis = %d..%d, want %d..%d", got.AxisStart, got.AxisEnd, tc.start.Unix(), reset.Unix())
			}
			if got.Limit == nil || got.Forecast == nil || len(got.Samples) != 2 {
				t.Errorf("limit/forecast/samples = %v/%v/%d, want set/set/2", got.Limit, got.Forecast, len(got.Samples))
			}
		})
	}
}

func withNewYorkLocal(t *testing.T) {
	t.Helper()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	old := time.Local
	time.Local = ny
	t.Cleanup(func() { time.Local = old })
}

func TestBuildStats_AxisStartIsTheUTCBoundaryInADaylightSavingZone(t *testing.T) {
	withNewYorkLocal(t)
	reset := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	samples := []Sample{stSample(3, 5, "", reset.Unix()), stSample(0, 40, "", reset.Unix())}

	got := BuildStats(samples, stBlock(wire.SpendPeriodMonthly, reset.Unix()), stDays(7), fcNow)

	want := time.Date(2026, 2, 15, 12, 0, 0, 0, time.UTC).Unix()
	if got.AxisStart != want {
		t.Errorf("axis start = %d, want %d", got.AxisStart, want)
	}
}

func TestPeriodStart(t *testing.T) {
	withNewYorkLocal(t)
	utc := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 9, 30, 15, 0, time.UTC) }
	tests := []struct {
		name   string
		period wire.SpendPeriod
		reset  time.Time
		want   time.Time
	}{
		{"daily", wire.SpendPeriodDaily, utc(2026, 3, 9), utc(2026, 3, 8)},
		{"default is daily", "", utc(2026, 3, 9), utc(2026, 3, 8)},
		{"weekly", wire.SpendPeriodWeekly, utc(2026, 3, 15), utc(2026, 3, 8)},
		{"monthly", wire.SpendPeriodMonthly, utc(2026, 3, 15), utc(2026, 2, 15)},
		{"Mar 31 non-leap", wire.SpendPeriodMonthly, utc(2027, 3, 31), utc(2027, 2, 28)},
		{"Mar 31 leap", wire.SpendPeriodMonthly, utc(2028, 3, 31), utc(2028, 2, 29)},
		{"May 31", wire.SpendPeriodMonthly, utc(2027, 5, 31), utc(2027, 4, 30)},
		{"Jan 31", wire.SpendPeriodMonthly, utc(2027, 1, 31), utc(2026, 12, 31)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := PeriodStart(tc.period, tc.reset)
			if !got.Equal(tc.want) || got.Location() != time.UTC {
				t.Errorf("PeriodStart = %v, want %v in UTC", got, tc.want)
			}
		})
	}
}

func TestBuildStats_MonthlyAxisClampsToTheShorterMonth(t *testing.T) {
	tests := []struct {
		name         string
		reset, start time.Time
	}{
		{"Mar 31 non-leap", time.Date(2027, 3, 31, 9, 30, 0, 0, time.UTC), time.Date(2027, 2, 28, 9, 30, 0, 0, time.UTC)},
		{"Mar 31 leap", time.Date(2028, 3, 31, 9, 30, 0, 0, time.UTC), time.Date(2028, 2, 29, 9, 30, 0, 0, time.UTC)},
		{"May 31", time.Date(2027, 5, 31, 9, 30, 0, 0, time.UTC), time.Date(2027, 4, 30, 9, 30, 0, 0, time.UTC)},
		{"Mar 29 non-leap", time.Date(2027, 3, 29, 9, 30, 0, 0, time.UTC), time.Date(2027, 2, 28, 9, 30, 0, 0, time.UTC)},
		{"Jul 1", time.Date(2027, 7, 1, 9, 30, 0, 0, time.UTC), time.Date(2027, 6, 1, 9, 30, 0, 0, time.UTC)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			samples := []Sample{stSample(3, 5, "", tc.reset.Unix()), stSample(0, 40, "", tc.reset.Unix())}
			got := BuildStats(samples, stBlock(wire.SpendPeriodMonthly, tc.reset.Unix()), stDays(7), fcNow)
			if got.AxisStart != tc.start.Unix() || got.AxisEnd != tc.reset.Unix() {
				t.Errorf("axis = %d..%d, want %d..%d", got.AxisStart, got.AxisEnd, tc.start.Unix(), tc.reset.Unix())
			}
		})
	}
}

func TestBuildStats_NoPeriodOrResetStartsAtFirstSample(t *testing.T) {
	reset := fcNow.Add(24 * time.Hour).Unix()
	samples := []Sample{stSample(3, 5, "", 0), stSample(0, 40, "", 0)}
	for name, block := range map[string]*wire.SpendLimit{
		"neither": stBlock("", 0), "period only": stBlock(wire.SpendPeriodWeekly, 0), "reset only": stBlock("", reset),
	} {
		got := BuildStats(samples, block, stDays(7), fcNow)
		if got.AxisStart != samples[0].ReceivedAt || got.AxisEnd != 0 {
			t.Errorf("%s: axis = %d..%d, want %d..none", name, got.AxisStart, got.AxisEnd, samples[0].ReceivedAt)
		}
	}
}

func TestBuildStats_SamplesAreTheCurrentPeriodInTheCurrentCurrency(t *testing.T) {
	r1 := fcNow.Add(-5 * 24 * time.Hour).Unix()
	r2 := fcNow.Add(25 * 24 * time.Hour).Unix()
	samples := []Sample{
		{Used: 90, Limit: 100, Symbol: "€", ReceivedAt: stSample(8, 0, "", 0).ReceivedAt},
		stSample(7, 50, wire.SpendPeriodMonthly, r1),
		stSample(6, 80, wire.SpendPeriodMonthly, r1),
		stSample(3, 10, wire.SpendPeriodMonthly, r2), // new period: later reset time
		stSample(2, 20, wire.SpendPeriodMonthly, r2),
		stSample(1, 5, wire.SpendPeriodMonthly, r2), // new period: lower used amount
		stSample(0, 15, wire.SpendPeriodMonthly, r2),
	}
	got := BuildStats(samples, stBlock(wire.SpendPeriodMonthly, r2), stDays(7), fcNow)
	var used []float64
	for _, s := range got.Samples {
		used = append(used, s.Used)
	}
	if !slices.Equal(used, []float64{5, 15}) {
		t.Errorf("samples used = %v, want [5 15]", used)
	}
}

func TestBuildStats_PastResetKeepsHistoryAndForecastIsNone(t *testing.T) {
	reset := fcNow.Add(-time.Hour).Unix()
	samples := []Sample{stSample(4, 0, "", 0), stSample(3, 10, "", 0), stSample(0, 30, wire.SpendPeriodMonthly, reset)}
	b := stBlock(wire.SpendPeriodMonthly, reset)
	b.Waiting = true
	got := BuildStats(samples, b, stDays(7), fcNow)
	if got.Forecast == nil || got.Forecast.Status != wire.ForecastStatusNone {
		t.Errorf("forecast = %+v, want none", got.Forecast)
	}
	if !got.HasSamples || got.Sum == 0 {
		t.Errorf("history dropped: %+v", got)
	}
}
