package limits

import (
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statspage"
)

func TestStatsQuotaReadingsKeepIntradayDrops(t *testing.T) {
	withLocalZone(t, time.UTC)
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	reset := day.AddDate(0, 0, 4).Add(14 * time.Hour)
	samples := []wire.LimitSample{
		ls(85, reset, 2026, 11, 30, 23, 0),
		ls(100, reset, 2026, 12, 1, 12, 0),
		ls(1, reset, 2026, 12, 1, 18, 0),
	}
	got := buildLimitBurn(samples, nil, NewStatsWindow(1, day), day).Readings
	want := []statspage.StatsQuotaReading{
		{DayOffset: 0.5, UsedPercentage: 100},
		{DayOffset: 0.75, UsedPercentage: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("readings = %+v, want %+v", got, want)
	}
}
