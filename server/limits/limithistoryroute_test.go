package limits_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/wire"
)

func TestLimitHistory_ReportAddsNoSample(t *testing.T) {
	h := limitsHarness(t)
	noClaudeSample := func(when string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(h.StateDir, "limit-history.json"))
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		var f struct {
			Samples map[string][]wire.LimitSample `json:"samples"`
		}
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly} {
			if s := f.Samples[id]; len(s) != 0 {
				t.Errorf("%s: %s samples = %+v, want none", when, id, s)
			}
		}
	}

	sendLimits(t, h, wire.LimitsReport{FiveHour: limitWin(10, 4_000_000_000), SevenDay: limitWin(3, 4_000_000_001)})
	sendLimits(t, h, wire.LimitsReport{FiveHour: limitWin(25.5, 4_000_000_000)})
	noClaudeSample("after reports")
	h.Restart(t)
	sendLimits(t, h, wire.LimitsReport{FiveHour: limitWin(40, 4_000_000_000)})
	noClaudeSample("after restart")
}
