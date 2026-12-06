package limits

import (
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
)

func TestPrintUsageOverride(t *testing.T) {
	until := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		res  wire.UsageOverrideResult
		want string
	}{
		{"spend with a reset", wire.UsageOverrideResult{Spend: true, SpendUntil: until},
			"usage gate lifted for the spend limit until 2099-01-01T00:00:00Z\n"},
		{"spend with no reset", wire.UsageOverrideResult{Spend: true},
			"usage gate lifted for the spend limit\n"},
		{"windows only", wire.UsageOverrideResult{Windows: []string{"5-hour", "weekly"}, Until: until},
			"usage gate lifted for the 5-hour and weekly window until 2099-01-01T00:00:00Z\n"},
		{"both", wire.UsageOverrideResult{Windows: []string{"5-hour"}, Until: until, Spend: true, SpendUntil: until},
			"usage gate lifted for the 5-hour window until 2099-01-01T00:00:00Z\n" +
				"usage gate lifted for the spend limit until 2099-01-01T00:00:00Z\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			if err := printUsageOverride(&b, tc.res); err != nil {
				t.Fatal(err)
			}
			if b.String() != tc.want {
				t.Errorf("output = %q, want %q", b.String(), tc.want)
			}
		})
	}
}
