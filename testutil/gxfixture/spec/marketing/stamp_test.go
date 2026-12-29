package marketing

import (
	"testing"
	"time"
)

func TestStampAt(t *testing.T) {
	t.Parallel()
	utc := time.Date(2026, 3, 4, 12, 30, 0, 0, time.UTC)
	tests := []struct {
		name   string
		now    time.Time
		offset time.Duration
		want   string
	}{
		{name: "zero offset", now: utc, want: "2026-03-04T12:30:00Z"},
		{name: "negative offset", now: utc, offset: -13 * time.Hour, want: "2026-03-03T23:30:00Z"},
		{name: "non-UTC now", now: utc.In(time.FixedZone("plus2", 2*60*60)), want: "2026-03-04T12:30:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := stampAt(tt.now, tt.offset); got != tt.want {
				t.Errorf("stampAt(%v, %v) = %q, want %q", tt.now, tt.offset, got, tt.want)
			}
		})
	}
}
