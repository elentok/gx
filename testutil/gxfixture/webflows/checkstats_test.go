package webflows

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/check"
)

func TestCheckStatsScenarios_StartWritesTheRecords(t *testing.T) {
	t.Parallel()
	for scenario, want := range map[string]bool{"check-stats": true, "check-stats-empty": false} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			r := start(t, scenario)
			path := check.RecordPath(filepath.Join(r.Root(), "data", "gx"), "demo")
			_, err := os.Stat(path)
			if want && err != nil {
				t.Errorf("no record file: %v", err)
			}
			if !want && !errors.Is(err, os.ErrNotExist) {
				t.Errorf("stat %s: %v, want not exist", path, err)
			}
		})
	}
}
