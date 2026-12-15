package spendlimit_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// Large: a settings reload could skip re-evaluating the warn mark or its publish, which needs the live server.
func TestReloadingTheWarnThresholdFlipsTheMarkAndPublishes(t *testing.T) {
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	g := startGatewayAt(t, store, servertest.WithConfigFile(path))
	write := func(warn float64) {
		servertest.WriteConfig(t, path, store, map[string]any{"budget": map[string]any{"claude-spend-warn-below": warn}})
	}
	write(50)
	servertest.Reload(t, g.Harness)
	g.say(t, noReport, "Spend limit: $215.13 / $250.00 spent (86%)")
	g.refresh(t)
	if !g.summary(t).SpendLimit.Warning {
		t.Fatal("no warning at $34.87 left and threshold 50")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	snap, err := g.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := g.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	write(20)
	servertest.Reload(t, g.Harness)
	servertest.WaitForEvent(ctx, t, evs, wire.EventLimitsChanged, "")
	if g.summary(t).SpendLimit.Warning {
		t.Error("warning at $34.87 left and threshold 20")
	}
}

func TestWarningMarks(t *testing.T) {
	tests := []struct {
		name        string
		used, limit float64
		below       float64
		reset       time.Time
		now         time.Time
		warning     bool
	}{
		{"under the threshold", 215.13, 250, 50, time.Time{}, t0, true},
		{"over the threshold", 215.13, 250, 20, time.Time{}, t0, false},
		{"exactly the threshold", 200, 250, 50, time.Time{}, t0, false},
		{"float hair under the threshold", 50.10, 100.10, 50, time.Time{}, t0, false},
		{"threshold 0 is off", 249, 250, 0, time.Time{}, t0, false},
		{"reached has no warning", 250, 250, 0, time.Time{}, t0, false},
		{"reached has no warning even with a threshold", 250, 250, 50, time.Time{}, t0, false},
		{"passed reset has no warning", 215.13, 250, 50, reset1, reset1.Add(time.Second), false},
		{"before the reset warns", 215.13, 250, 50, reset1, t0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := spendlimit.OpenStore(t.TempDir())
			apply(t, s, lim(tc.used, tc.limit, tc.reset))
			b := s.Block(tc.now, tc.below)
			if b.Warning != tc.warning {
				t.Errorf("warning = %v, want %v", b.Warning, tc.warning)
			}
			if tc.used >= tc.limit && !b.Reached {
				t.Error("full limit is not marked reached")
			}
		})
	}
}
