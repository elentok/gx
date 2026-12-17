package statspage_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/spec/statspage"
)

func TestBuilderAt(t *testing.T) {
	old := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = old })

	tests := []struct {
		name string
		now  time.Time
		ago  int
		want string
	}{
		{"noon of N days ago", time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC), 3, "2026-12-14T12:00:00Z"},
		{"noon already passed today", time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC), 0, "2026-12-17T12:00:00Z"},
		{"midnight when noon is ahead", time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC), 0, "2026-12-17T00:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := statspage.NewBuilder(tt.now).At(tt.ago); got != tt.want {
				t.Errorf("At(%d) = %q, want %q", tt.ago, got, tt.want)
			}
		})
	}
}
